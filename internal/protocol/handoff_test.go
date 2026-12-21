package protocol

import (
	"errors"
	"strings"
	"testing"
)

func TestParseHandoff(t *testing.T) {
	valid := func() map[string]string {
		return map[string]string{
			"issue": "#12", "worktree": "/w/x/", "branch": "issue-12-x", "anchor": "plan.md",
			"next": "/lighthouse-start-issue 12", "when": "now", "lane": "native",
		}
	}
	without := func(key string) map[string]string {
		f := valid()
		delete(f, key)
		return f
	}
	with := func(key, value string) map[string]string {
		f := valid()
		f[key] = value
		return f
	}
	tests := []struct {
		name    string
		fields  map[string]string
		want    Handoff
		wantErr string
	}{
		{"all fields", valid(), Handoff{Issue: 12, Worktree: "/w/x", Branch: "issue-12-x", Anchor: "plan.md",
			Next: "/lighthouse-start-issue 12", When: "now", Lane: "native"}, ""},
		{"bare issue number", with("issue", "7"), Handoff{Issue: 7, Worktree: "/w/x", Branch: "issue-12-x",
			Anchor: "plan.md", Next: "/lighthouse-start-issue 12", When: "now", Lane: "native"}, ""},
		{"legacy night", with("when", "night"), Handoff{Issue: 12, Worktree: "/w/x", Branch: "issue-12-x",
			Anchor: "plan.md", Next: "/lighthouse-start-issue 12", When: "night", Lane: "native"}, ""},
		{"missing issue", without("issue"), Handoff{}, "fields missing: issue"},
		{"missing worktree", without("worktree"), Handoff{}, "fields missing: worktree"},
		{"missing branch", without("branch"), Handoff{}, "fields missing: branch"},
		{"missing next", without("next"), Handoff{}, "fields missing: next"},
		{"missing when", without("when"), Handoff{}, "fields missing: when"},
		{"issue unreadable", with("issue", "abc"), Handoff{}, "issue unreadable: abc"},
		{"when unknown", with("when", "later"), Handoff{}, "when must be now or night, not later"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseHandoff(Header{Kind: KindHandoff, Fields: tt.fields})
			if tt.wantErr != "" {
				if !errors.Is(err, ErrHandoff) || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want ErrHandoff containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseHandoffLegacyNight(t *testing.T) {
	header, ok := ParseHeader("🤖 Handoff\nissue: 3\nworktree: /w\nbranch: b\nvolgende: /x\nwanneer: nacht")
	if !ok {
		t.Fatal("no header")
	}
	got, err := ParseHandoff(header)
	if err != nil || got.When != "night" {
		t.Fatalf("got %+v, %v; want When night", got, err)
	}
}

func TestParseHandoffWrongKind(t *testing.T) {
	_, err := ParseHandoff(Header{Kind: KindDone})
	if !errors.Is(err, ErrHandoff) {
		t.Fatalf("err = %v, want ErrHandoff", err)
	}
}

func TestParseHandoffAfterAndRoborev(t *testing.T) {
	got, err := ParseHandoff(Header{Kind: KindHandoff, Fields: map[string]string{
		"issue": "#396", "worktree": "/w", "branch": "issue-396-x", "next": "push-workflows",
		"when": "now", "after": "/lighthouse-write-pr 396", "roborev": "done abc123",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got.After != "/lighthouse-write-pr 396" || got.Roborev != "done abc123" {
		t.Errorf("After, Roborev = %q, %q", got.After, got.Roborev)
	}
}

// The pushed handoff parses with the lane it carries on, none or native.
func TestPushedHandoffParses(t *testing.T) {
	for _, tc := range []struct{ language, lane string }{{"nl", ""}, {"en", ""}, {"nl", "native"}} {
		language := tc.language
		body := RenderPushed(396, "/w/x", "issue-396-x", "aaa..bbb", ".github/workflows/ci.yml", "/lighthouse-write-pr 396", tc.lane, language)
		h, ok := ParseHeader(body)
		if !ok {
			t.Fatalf("%s: no header in %q", language, body)
		}
		got, err := ParseHandoff(h)
		if err != nil {
			t.Fatalf("%s: %v", language, err)
		}
		want := Handoff{Issue: 396, Worktree: "/w/x", Branch: "issue-396-x", Next: "/lighthouse-write-pr 396", When: "now", Lane: tc.lane}
		if got != want {
			t.Errorf("%s: got %+v, want %+v", language, got, want)
		}
		if h.Fields["range"] != "aaa..bbb" || h.Fields["workflows"] != ".github/workflows/ci.yml" {
			t.Errorf("%s: fields = %v", language, h.Fields)
		}
	}
}

func TestRenderPushNote(t *testing.T) {
	got := RenderPushNote("issue-396-x", "aaa..bbb", ".github/workflows/ci.yml", "nl")
	want := "🤖 Workflow-bestanden gepusht door de pusher\nbranch: issue-396-x\nrange: aaa..bbb\nworkflows: .github/workflows/ci.yml"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
	if _, ok := ParseHeader(got); ok {
		t.Error("a push note must not parse as a protocol kind")
	}
}

// A decided push carries point, object, answer and decider after the workflows, and still
// parses as the same push; without a decision both bodies stay as they were. Fails when
// decisionLines drops or reorders a field, or when the block breaks ParsePushed or ParseHandoff.
func TestPushCommentsCarryDecision(t *testing.T) {
	sha := strings.Repeat("b", 40)
	d := PushDecision{Point: "workflow-push", Object: "sha:" + sha, Answer: "yes", Decider: "rule"}
	block := "\npoint: workflow-push\nobject: sha:" + sha + "\nanswer: yes\ndecider: rule"
	note := RenderPushNote("issue-396-x", "aaa.."+sha, "w", "nl", d)
	if want := RenderPushNote("issue-396-x", "aaa.."+sha, "w", "nl") + block; note != want {
		t.Errorf("note = %q, want %q", note, want)
	}
	handoff := RenderPushed(396, "/w/x", "issue-396-x", "aaa.."+sha, "w", "/lighthouse-write-pr 396", "", "nl", d)
	if want := RenderPushed(396, "/w/x", "issue-396-x", "aaa.."+sha, "w", "/lighthouse-write-pr 396", "", "nl") + block; handoff != want {
		t.Errorf("handoff = %q, want %q", handoff, want)
	}
	for name, body := range map[string]string{"note": note, "handoff": handoff} {
		if got, ok := ParsePushed(body); !ok || got.SHA != sha {
			t.Errorf("%s: ParsePushed = %+v, %v", name, got, ok)
		}
	}
	h, _ := ParseHeader(handoff)
	if _, err := ParseHandoff(h); err != nil || h.Fields["decider"] != "rule" {
		t.Errorf("ParseHandoff = %v, decider %q", err, h.Fields["decider"])
	}
}

// ParsePushed reads the branch and the pushed SHA (the end of range) of both pusher comments, in
// either language, and nothing else: a run's handoff carries a session footer, a range that does
// not end in a full SHA names no push, and a comment without a branch scopes to no PR.
func TestParsePushed(t *testing.T) {
	sha := strings.Repeat("b", 40)
	old := strings.Repeat("a", 40)
	for _, language := range []string{"nl", "en"} {
		for name, body := range map[string]string{
			"build route":  RenderPushed(396, "/w/x", "issue-396-x", old+".."+sha, ".github/workflows/ci.yml", "/lighthouse-write-pr 396", "", language),
			"fix-pr route": RenderPushNote("issue-396-x", old+".."+sha, ".github/workflows/ci.yml", language),
		} {
			got, ok := ParsePushed(body)
			if !ok || got.Branch != "issue-396-x" || got.SHA != sha {
				t.Errorf("%s/%s: ParsePushed = %+v, %v; want branch issue-396-x, sha %s", language, name, got, ok, sha)
			}
		}
	}
	for name, body := range map[string]string{
		"a run's handoff": RenderPushed(396, "/w/x", "issue-396-x", old+".."+sha, "w", "/lighthouse-write-pr 396", "", "nl") +
			"\n\n" + Footer("11111111-2222-4333-8444-555555555555"),
		"short sha":     RenderPushNote("issue-396-x", old+"..bbbbbbb", "w", "nl"),
		"no range end":  RenderPushNote("issue-396-x", old, "w", "nl"),
		"no branch":     RenderPushNote("", old+".."+sha, "w", "nl"),
		"plain handoff": "🤖 Handoff\nissue: #396\nworktree: /w/x\nbranch: issue-396-x\nnext: /lighthouse-write-pr 396\nwhen: now",
		"other kind":    "🤖 Vraag\nbranch: issue-396-x\nrange: " + old + ".." + sha,
		"no robot":      "Workflow-bestanden gepusht door de pusher\nbranch: issue-396-x\nrange: " + old + ".." + sha,
	} {
		if got, ok := ParsePushed(body); ok {
			t.Errorf("%s: ParsePushed = %+v, want no pusher comment", name, got)
		}
	}
}

// The Done of a merge decided by rule carries point, object, answer and decider under the pr, in
// the header; without a decision it is the Done of before. Fails when RenderPusherDone drops the
// decision, puts it after the note, or changes the Done without one.
func TestPusherDoneCarriesDecision(t *testing.T) {
	d := PushDecision{Point: "workflow-merge", Object: "pr:12@" + strings.Repeat("b", 40), Answer: "yes", Decider: "rule"}
	plain := RenderPusherDone("https://github.com/o/r/pull/12", "merged", "nl")
	if want := Robot + " " + Heading("kind_done", "nl") + "\npr: https://github.com/o/r/pull/12\n\nmerged"; plain != want {
		t.Errorf("Done = %q, want %q", plain, want)
	}
	decided := RenderPusherDone("https://github.com/o/r/pull/12", "merged", "nl", d)
	want := Robot + " " + Heading("kind_done", "nl") + "\npr: https://github.com/o/r/pull/12\npoint: workflow-merge\nobject: " + d.Object +
		"\nanswer: yes\ndecider: rule\n\nmerged"
	if h, ok := ParseHeader(decided); decided != want || !ok || h.Kind != KindDone {
		t.Errorf("decided Done = %q, want %q", decided, want)
	}
}
