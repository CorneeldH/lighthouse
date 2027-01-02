package dispatch

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

func review(sha, verdict string) string {
	return "<!-- roborev-pr-comment -->\n## roborev: Review Complete (`" + sha + "`)\n\n" + verdict + "\n\n### 1. high\n- a.go:3: x"
}

func marker(sha string) string { return "<!-- roborev-verwerkt: " + sha + " -->\nverwerkt" }

type rc struct{ author, body string }

func TestRoborevState(t *testing.T) {
	t.Parallel()
	const bot = "github-actions[bot]"
	const fix = "Changes require fixes"
	combined := "<!-- roborev-pr-comment -->\n## roborev: Combined Review (`abc1234def`)\n\n" + fix
	passed := "<!-- roborev-pr-comment -->\n## roborev: Review Passed (`abc1234def`)\n\n" + fix
	cases := []struct {
		name string
		in   []rc
		want string
	}{
		{"no review", []rc{{"owner", "hallo"}}, ""},
		{"review without marker", []rc{{bot, review("abc1234def", fix)}}, forge.RoborevOpen},
		{"github-actions counts too", []rc{{"github-actions", review("abc1234def", fix)}}, forge.RoborevOpen},
		{"review with marker", []rc{{bot, review("abc1234def", fix)}, {"owner", marker("abc1234def")}}, forge.RoborevProcessed},
		{"short marker prefix", []rc{{bot, review("abc1234def", fix)}, {"owner", marker("abc1234")}}, forge.RoborevProcessed},
		{"marker shorter than 7", []rc{{bot, review("abc1234def", fix)}, {"owner", marker("abc123")}}, forge.RoborevOpen},
		{"empty marker", []rc{{bot, review("abc1234def", fix)}, {"owner", "<!-- roborev-verwerkt:  -->"}}, forge.RoborevOpen},
		{"untrusted marker", []rc{{bot, review("abc1234def", fix)}, {"stranger", marker("abc1234def")}}, forge.RoborevOpen},
		{"review by another author", []rc{{"owner", review("abc1234def", fix)}}, ""},
		{"combined review", []rc{{bot, combined}}, forge.RoborevOpen},
		{"review passed", []rc{{bot, passed}}, ""},
		{"other verdict", []rc{{bot, review("abc1234def", "Looks good")}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, c := client(t)
			srv.Roles = map[string]string{"owner": "admin", "stranger": "read"}
			var cs []map[string]any
			for i, x := range tc.in {
				cs = append(cs, comment(int64(i+1), x.author, x.body))
			}
			srv.Comments = map[int][]map[string]any{12: cs}
			got, err := c.Comments(context.Background(), 12)
			if err != nil {
				t.Fatal(err)
			}
			state, err := roborevState(context.Background(), got, NewTrust(c, defaultAllowed))
			if err != nil {
				t.Fatal(err)
			}
			if state != tc.want {
				t.Errorf("roborevState = %q, want %q", state, tc.want)
			}
		})
	}
}

func TestRoborevStaleMarkerStaysOpen(t *testing.T) {
	t.Parallel()
	srv, c := client(t)
	srv.Roles = map[string]string{"owner": "admin"}
	srv.Comments = map[int][]map[string]any{12: {
		comment(1, "github-actions[bot]", review("aaa1111", "Changes require fixes")),
		comment(2, "owner", marker("aaa1111")),
		comment(3, "github-actions[bot]", review("bbb2222", "Changes require fixes")),
	}}
	got, _ := c.Comments(context.Background(), 12)
	state, err := roborevState(context.Background(), got, NewTrust(c, defaultAllowed))
	if err != nil {
		t.Fatal(err)
	}
	if state != forge.RoborevOpen {
		t.Errorf("roborevState = %q, want open: the marker is for an older review", state)
	}
}

func TestRoborevStateRoleErrorFails(t *testing.T) {
	t.Parallel()
	srv, c := client(t)
	srv.RoleStatus = http.StatusInternalServerError
	srv.Comments = map[int][]map[string]any{12: {
		comment(1, "github-actions[bot]", review("abc1234def", "Changes require fixes")),
		comment(2, "owner", marker("abc1234def")),
	}}
	got, _ := c.Comments(context.Background(), 12)
	if _, err := roborevState(context.Background(), got, NewTrust(c, defaultAllowed)); err == nil {
		t.Fatal("roborevState with a failing role request gave no error")
	}
}

// ciReview is a CI-form review of the given SHA with one finding per path: "- <path>:<line>: <text>".
func ciReview(sha string, findings ...string) string {
	body := "<!-- roborev-pr-comment -->\n## roborev: Review Complete (`" + sha + "`)\n\nChanges require fixes\n\n### High\n"
	for _, f := range findings {
		body += "- " + f + "\n"
	}
	return body
}

func botComments(bodies ...string) []protocol.Comment {
	var out []protocol.Comment
	for _, b := range bodies {
		out = append(out, protocol.Comment{Author: "github-actions[bot]", Body: b})
	}
	return out
}

func TestRoborevRoundsParsesEachReview(t *testing.T) {
	t.Parallel()
	rounds, readable := roborevRounds(append(
		[]protocol.Comment{{Author: "owner", Body: "hallo"}},
		botComments(ciReview("aaa1111", "a.go:3: x", "b.go:4: y"), ciReview("bbb2222", "a.go:9: z"))...))
	if !readable || len(rounds) != 2 {
		t.Fatalf("readable %v, rounds %+v", readable, rounds)
	}
	if rounds[0].SHA != "aaa1111" || len(rounds[0].Findings) != 2 ||
		rounds[0].Findings[0] != (forge.RoborevFinding{Path: "a.go", Severity: "high", Text: "x"}) {
		t.Errorf("round 0 = %+v", rounds[0])
	}
	if rounds[1].SHA != "bbb2222" || len(rounds[1].Findings) != 1 {
		t.Errorf("round 1 = %+v", rounds[1])
	}
}

func TestRoborevRoundsSameSHAIsOneRound(t *testing.T) {
	t.Parallel()
	rounds, readable := roborevRounds(botComments(ciReview("aaa1111", "a.go:3: x"), ciReview("aaa1111", "a.go:3: x")))
	if !readable || len(rounds) != 1 {
		t.Errorf("readable %v, rounds %+v, want one round", readable, rounds)
	}
}

func TestRoborevRoundsShortAndLongSHAIsOneRound(t *testing.T) {
	t.Parallel()
	rounds, readable := roborevRounds(botComments(ciReview("aaa1111", "a.go:3: x"), ciReview("aaa1111222233334444", "a.go:3: x")))
	if !readable || len(rounds) != 1 {
		t.Errorf("readable %v, rounds %+v, want one round for a short and a full SHA of one commit", readable, rounds)
	}
}

func TestRoborevRoundsUnrecognisedReviewIsUnreadable(t *testing.T) {
	t.Parallel()
	bad := "<!-- roborev-pr-comment -->\nGeen koptekst hier"
	rounds, readable := roborevRounds(botComments(ciReview("aaa1111", "a.go:3: x"), bad))
	if readable {
		t.Error("readable, want unreadable for a review Classify does not recognise")
	}
	if len(rounds) != 1 {
		t.Errorf("rounds = %+v, want the readable one kept", rounds)
	}
}

func round(sha string, findings ...forge.RoborevFinding) forge.RoborevRound {
	return forge.RoborevRound{SHA: sha, Findings: findings}
}

func rf(path, text string) forge.RoborevFinding {
	return forge.RoborevFinding{Path: path, Severity: "high", Text: text}
}

func TestRepeatedFindingsCountsRoundsWithFindingInFile(t *testing.T) {
	t.Parallel()
	rounds := []forge.RoborevRound{
		round("1", rf("a.go", "eerste")), round("2", rf("a.go", "tweede"), rf("b.go", "alleen")),
		round("3", rf("b.go", "b3")), round("4", rf("a.go", "vierde")),
	}
	lines, unreadable := repeatedFindings(rounds, "nl")
	want := "a.go (3 rondes): high — vierde\nb.go (2 rondes): high — b3"
	if unreadable || lines != want {
		t.Errorf("lines %q unreadable %v, want %q", lines, unreadable, want)
	}
	// Two findings of one file in one round count that round once; first of the last round shows.
	lines, _ = repeatedFindings([]forge.RoborevRound{
		round("1", rf("a.go", "x"), rf("a.go", "y")), round("2", rf("a.go", "eerste"), rf("a.go", "tweede")),
	}, "nl")
	if lines != "a.go (2 rondes): high — eerste" {
		t.Errorf("lines = %q", lines)
	}
}

func TestRepeatedFindingsIgnoresTextAndLine(t *testing.T) {
	t.Parallel()
	rounds := []forge.RoborevRound{round("1", rf("a.go", "heel anders")), round("2", rf("a.go", "niets gemeen"))}
	if lines, _ := repeatedFindings(rounds, "nl"); lines != "a.go (2 rondes): high — niets gemeen" {
		t.Errorf("lines = %q", lines)
	}
}

func TestRepeatedFindingsIgnoresPathless(t *testing.T) {
	t.Parallel()
	rounds := []forge.RoborevRound{round("1", rf("", "x")), round("2", rf("", "x"))}
	if lines, unreadable := repeatedFindings(rounds, "nl"); lines != "" || unreadable {
		t.Errorf("lines %q unreadable %v, want none", lines, unreadable)
	}
}

func TestRepeatedFindingsMoreThanFit(t *testing.T) {
	t.Parallel()
	var rounds []forge.RoborevRound
	for r := 1; r <= 2; r++ {
		var fs []forge.RoborevFinding
		for i := 0; i < 5; i++ {
			fs = append(fs, rf(fmt.Sprintf("internal/pkg/file%d.go", i), strings.Repeat("woord ", 30)))
		}
		rounds = append(rounds, round(fmt.Sprint(r), fs...))
	}
	lines, _ := repeatedFindings(rounds, "nl")
	if !strings.HasSuffix(lines, "… en 2 meer") || strings.Count(lines, "\n") != 3 {
		t.Errorf("lines = %q, want three files and … en 2 meer", lines)
	}
	if n := utf8.RuneCountInString(lines); n > detailRoborevRunes+20 {
		t.Errorf("%d runes", n)
	}
	// One single long line is capped with an ellipsis.
	long := []forge.RoborevRound{round("1", rf("a.go", strings.Repeat("x ", 700))), round("2", rf("a.go", strings.Repeat("x ", 700)))}
	if lines, _ := repeatedFindings(long, "nl"); utf8.RuneCountInString(lines) > detailRoborevRunes+1 || !strings.HasSuffix(lines, "…") {
		t.Errorf("long line not capped: %d runes", utf8.RuneCountInString(lines))
	}
}

func TestGatherFillsRoborevRounds(t *testing.T) {
	t.Parallel()
	srv, c := client(t)
	srv.Roles = map[string]string{"owner": "admin"}
	pending := readyPR(13)
	pending.Checks = "PENDING"
	srv.Comments = map[int][]map[string]any{
		12: {comment(1, "github-actions[bot]", ciReview("aaa1111", "a.go:3: x")), comment(2, "github-actions[bot]", ciReview("bbb2222", "a.go:3: y"))},
		13: {comment(3, "github-actions[bot]", ciReview("aaa1111", "a.go:3: x"))},
	}
	snap, err := Complete(context.Background(), c, preWithRun(readyPR(12), pending), NewTrust(c, defaultAllowed), "lh-bot", &bytes.Buffer{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	prs := snap.Items[0].PRs
	if len(prs[0].RoborevRounds) != 2 || prs[0].RoborevUnreadable {
		t.Errorf("PR 12 = %+v, want two rounds", prs[0])
	}
	if len(prs[1].RoborevRounds) != 0 {
		t.Errorf("PR 13 (pending) got rounds: %+v", prs[1])
	}
	if n := srv.Count("/repos/o/r/issues/12/comments"); n != 1 {
		t.Errorf("PR 12 comment requests = %d, want 1", n)
	}

	srv.Comments[12] = []map[string]any{comment(1, "github-actions[bot]", "<!-- roborev-pr-comment -->\nraar")}
	snap, err = Complete(context.Background(), c, preWithRun(readyPR(12)), NewTrust(c, defaultAllowed), "lh-bot", &bytes.Buffer{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !snap.Items[0].PRs[0].RoborevUnreadable {
		t.Error("unrecognised review did not set RoborevUnreadable")
	}
}
