package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

const (
	flagBodyF     = "--body-file"
	verbIssue     = "issue"
	verbPR        = "pr"
	verbMilestone = "milestone"
	goldenDir     = "testdata/golden"
	goldenIssue   = 7
)

// fullIssue is an issue with every field set to a distinguishable value.
func fullIssue() forge.Issue {
	at := time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)
	return forge.Issue{
		Number: goldenIssue, Title: "the title", Body: "the body", State: "open", Labels: []string{"bug", "ready"},
		Milestone: &forge.Milestone{Number: 3, Title: "M3", Description: "third"},
		URL:       "https://x/issues/7", CreatedAt: at, Author: "someone",
	}
}

// issueWriteCases are the five issue write commands; text is their stdout without --json.
func issueWriteCases(t *testing.T) []struct {
	golden, text string
	args         []string
} {
	body := bodyFile(t, "the body\n")
	return []struct {
		golden, text string
		args         []string
	}{
		{"forge_issue_create", "7\nhttps://x/issues/7\n", []string{verbIssue, "create", "--title", "T", flagBodyF, body}},
		{"forge_issue_edit", "", []string{verbIssue, "edit", "7", "--title", "T"}},
		{"forge_issue_close", "", []string{verbIssue, "close", "7"}},
		{"forge_issue_reopen", "", []string{verbIssue, "reopen", "7"}},
		{"forge_issue_block", "", []string{verbIssue, "block", "7", "--by", "3"}},
	}
}

// checkGolden compares got with the golden file, which -update rewrites first.
func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	golden := filepath.Join(goldenDir, name+".json")
	if *update {
		if err := os.MkdirAll(goldenDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run with -update)", err)
	}
	if got != string(want) {
		t.Errorf("output differs from %s:\n%s", golden, got)
	}
}

func TestIssueWriteJSONGolden(t *testing.T) {
	for _, c := range issueWriteCases(t) {
		t.Run(c.golden, func(t *testing.T) {
			code, out, errOut := runForgeEnv(writeEnv(&writeForge{issue: fullIssue()}), append(c.args, flagJSON)...)
			if code != 0 || errOut != "" {
				t.Fatalf("code %d err %q", code, errOut)
			}
			checkGolden(t, c.golden, out)
		})
	}
}

func TestIssueWriteTextUnchanged(t *testing.T) {
	for _, c := range issueWriteCases(t) {
		t.Run(c.golden, func(t *testing.T) {
			code, out, errOut := runForgeEnv(writeEnv(&writeForge{issue: fullIssue()}), c.args...)
			if code != 0 || errOut != "" || out != c.text {
				t.Errorf("code %d out %q err %q, want out %q", code, out, errOut, c.text)
			}
		})
	}
}

// postedComment is a comment with every field set to a distinguishable value.
func postedComment() protocol.Comment {
	return protocol.Comment{
		ID: 55, Author: "someone", Body: "the body", URL: "https://x/c/55",
		CreatedAt: "2026-05-04T03:02:01Z",
	}
}

func TestCommentJSONGolden(t *testing.T) {
	for _, verb := range []string{verbIssue, verbPR} {
		t.Run(verb, func(t *testing.T) {
			args := []string{verb, "comment", "7", flagBodyF, bodyFile(t, "the body\n"), flagJSON}
			code, out, errOut := runForgeEnv(writeEnv(&writeForge{posted: postedComment()}), args...)
			if code != 0 || errOut != "" {
				t.Fatalf("code %d err %q", code, errOut)
			}
			checkGolden(t, "forge_"+verb+"_comment", out)
		})
	}
}

func TestCommentTextUnchanged(t *testing.T) {
	for _, verb := range []string{verbIssue, verbPR} {
		code, out, errOut := runForgeEnv(writeEnv(&writeForge{posted: postedComment()}), verb, "comment", "7", flagBodyF, bodyFile(t, "x\n"))
		if code != 0 || errOut != "" || out != "https://x/c/55\n" {
			t.Errorf("%s: code %d out %q err %q", verb, code, out, errOut)
		}
	}
}

// With --json a failed post keeps stdout empty and the error on stderr, as without it.
func TestIssueCommentJSONPostFailed(t *testing.T) {
	args := []string{verbIssue, "comment", "121", flagBodyF, bodyFile(t, "hand\n")}
	dir := t.TempDir()
	codeText, outText, errText := runForgeEnv(commentEnv(&writeForge{err: errors.New("rate limit")}, dir), args...)
	codeJSON, outJSON, errJSON := runForgeEnv(commentEnv(&writeForge{err: errors.New("rate limit")}, t.TempDir()), append(args, flagJSON)...)
	if codeJSON != 1 || codeJSON != codeText || outJSON != "" || outText != "" || errJSON != errText || errJSON == "" {
		t.Errorf("json: code %d out %q err %q; text: code %d out %q err %q", codeJSON, outJSON, errJSON, codeText, outText, errText)
	}
}

// fullChange is a change with every field set to a distinguishable value.
func fullChange() forge.Change {
	at := time.Date(2026, 5, 4, 3, 2, 1, 0, time.UTC)
	return forge.Change{
		Number: 12, Title: "the title", Body: "the body", State: "open", Labels: []string{"bug"},
		Milestone: &forge.Milestone{Number: 3, Title: "M3"}, URL: "https://x/pull/12", CreatedAt: at,
		Author: "someone", Draft: true, Mergeable: "mergeable", HeadRef: "issue-9-x", BaseRef: "main",
	}
}

func prCreateArgs(t *testing.T, extra ...string) []string {
	return append([]string{verbPR, "create", "--title", "T", flagBodyF, bodyFile(t, "pb")}, extra...)
}

func TestPRCreateJSONGolden(t *testing.T) {
	code, out, errOut := runForgeEnv(writeEnv(&writeForge{change: fullChange()}), prCreateArgs(t, flagJSON)...)
	if code != 0 || !strings.Contains(errOut, "created PR #12") {
		t.Fatalf("code %d err %q", code, errOut)
	}
	checkGolden(t, "forge_pr_create", out)
}

// After a partial failure the created change is still the object on stdout, and the exit stays 1.
func TestPRCreateJSONPartialFailure(t *testing.T) {
	failure := errors.New("PR #12 created, but setting the milestone failed: boom")
	newForge := func() *writeForge { return &writeForge{change: fullChange(), changeErr: failure} }
	codeText, _, errText := runForgeEnv(writeEnv(newForge()), prCreateArgs(t)...)
	code, out, errOut := runForgeEnv(writeEnv(newForge()), prCreateArgs(t, flagJSON)...)
	_, want, _ := runForgeEnv(writeEnv(&writeForge{change: fullChange()}), prCreateArgs(t, flagJSON)...)
	if code != 1 || code != codeText || out != want {
		t.Errorf("code %d (text %d), out %q, want %q", code, codeText, out, want)
	}
	if errOut != errText || !strings.Contains(errOut, "created PR #12") || !strings.Contains(errOut, "boom") {
		t.Errorf("stderr %q, text mode %q", errOut, errText)
	}
}

// With --json a forge error before anything exists keeps stdout empty.
func TestPRCreateJSONNothingCreated(t *testing.T) {
	code, out, errOut := runForgeEnv(writeEnv(&writeForge{err: errors.New("down"), change: forge.Change{}}), prCreateArgs(t, flagJSON)...)
	if code != 1 || out != "" || errOut == "" {
		t.Errorf("code %d out %q err %q", code, out, errOut)
	}
}

// fullMilestone is a milestone with every field set to a distinguishable value.
func fullMilestone() forge.Milestone {
	return forge.Milestone{Number: 4, Title: "M4", Description: "fourth", State: "open",
		OpenIssues: 2, ClosedIssues: 5, URL: "https://x/milestone/4"}
}

func TestMilestoneWriteJSONGolden(t *testing.T) {
	cases := []struct {
		golden string
		args   []string
	}{
		{"forge_milestone_create", []string{verbMilestone, "create", "--title", "M4"}},
		{"forge_milestone_edit", []string{verbMilestone, "edit", "M4", "--description-file", bodyFile(t, "new")}},
	}
	for _, c := range cases {
		t.Run(c.golden, func(t *testing.T) {
			w := &writeForge{milestone: fullMilestone(), milestones: []forge.Milestone{{Number: 4, Title: "M4"}}}
			code, out, errOut := runForgeEnv(writeEnv(w), append(c.args, flagJSON)...)
			if code != 0 || errOut != "" {
				t.Fatalf("code %d err %q", code, errOut)
			}
			checkGolden(t, c.golden, out)
		})
	}
}

// Without --json the milestone commands print what they always did: create the number, edit nothing.
func TestMilestoneWriteTextUnchanged(t *testing.T) {
	w := &writeForge{milestone: fullMilestone(), milestones: []forge.Milestone{{Number: 4, Title: "M4"}}}
	code, out, _ := runForgeEnv(writeEnv(w), verbMilestone, "create", "--title", "M4")
	if code != 0 || out != "4\n" {
		t.Errorf("create: code %d out %q", code, out)
	}
	code, out, _ = runForgeEnv(writeEnv(w), verbMilestone, "edit", "M4", "--state", "closed")
	if code != 0 || out != "" {
		t.Errorf("edit: code %d out %q", code, out)
	}
}

func TestMilestoneEditJSONAmbiguous(t *testing.T) {
	dup := &writeForge{milestones: []forge.Milestone{{Number: 3, Title: "M"}, {Number: 8, Title: "M"}}}
	code, out, errOut := runForgeEnv(writeEnv(dup), verbMilestone, "edit", "M", "--title", "N", flagJSON)
	if code != 2 || out != "" || !strings.Contains(errOut, "3 and 8") || len(dup.msEdits) != 0 {
		t.Errorf("code %d out %q err %q edits %v", code, out, errOut, dup.msEdits)
	}
}

// With --json a forge error keeps stdout empty and the error on stderr.
func TestMilestoneWriteJSONForgeError(t *testing.T) {
	w := &writeForge{err: errors.New("down"), milestones: []forge.Milestone{{Number: 4, Title: "M4"}}}
	for _, args := range [][]string{{"create", "--title", "M4"}, {"edit", "M4", "--state", "closed"}} {
		code, out, errOut := runForgeEnv(writeEnv(w), append([]string{verbMilestone}, append(args, flagJSON)...)...)
		if code != 1 || out != "" || !strings.Contains(errOut, "down") {
			t.Errorf("%v: code %d out %q err %q", args, code, out, errOut)
		}
	}
}

// miscWriteCases are label create, advisory create and visibility: text is their stdout without --json.
func miscWriteCases(t *testing.T) []struct {
	golden, text string
	args         []string
	forge        func() forge.Forge
} {
	adv := func() forge.Forge {
		return &advisoryForge{advisory: forge.Advisory{ID: "GHSA-1", URL: "https://x/advisories/GHSA-1"}, visibility: "internal"}
	}
	return []struct {
		golden, text string
		args         []string
		forge        func() forge.Forge
	}{
		{"forge_label_create", "created ready\n", []string{"label", "create", "ready", "--color", "0E8A16"},
			func() forge.Forge { return &labelCreateForge{} }},
		{"forge_advisory_create", "GHSA-1\nhttps://x/advisories/GHSA-1\n",
			[]string{"advisory", "create", "--title", "T", flagBodyF, bodyFile(t, "b\n"), "--severity", "high"}, adv},
		{"forge_visibility", "internal\n", []string{"visibility"}, adv},
	}
}

func TestMiscWriteJSONGolden(t *testing.T) {
	for _, c := range miscWriteCases(t) {
		t.Run(c.golden, func(t *testing.T) {
			code, out, errOut := runForgeEnv(writeEnv(c.forge()), append(c.args, flagJSON)...)
			if code != 0 || errOut != "" {
				t.Fatalf("code %d err %q", code, errOut)
			}
			checkGolden(t, c.golden, out)
		})
	}
}

func TestMiscWriteTextUnchanged(t *testing.T) {
	for _, c := range miscWriteCases(t) {
		t.Run(c.golden, func(t *testing.T) {
			code, out, errOut := runForgeEnv(writeEnv(c.forge()), c.args...)
			if code != 0 || errOut != "" || out != c.text {
				t.Errorf("code %d out %q err %q, want out %q", code, out, errOut, c.text)
			}
		})
	}
}

// With --json a forge error keeps stdout empty and the error on stderr.
func TestMiscWriteJSONForgeError(t *testing.T) {
	for _, c := range miscWriteCases(t) {
		t.Run(c.golden, func(t *testing.T) {
			f := c.forge()
			switch v := f.(type) {
			case *labelCreateForge:
				v.err = errors.New("down")
			case *advisoryForge:
				v.err = errors.New("down")
			}
			code, out, errOut := runForgeEnv(writeEnv(f), append(c.args, flagJSON)...)
			if code != 1 || out != "" || !strings.Contains(errOut, "down") {
				t.Errorf("code %d out %q err %q", code, out, errOut)
			}
		})
	}
}
