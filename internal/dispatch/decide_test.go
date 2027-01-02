package dispatch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/CorneeldH/lighthouse/internal/stubbin"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// fixture is one file of testdata/decide: an input and the actions Decide must return.
type fixture struct {
	Input Input    `json:"input"`
	Want  []Action `json:"want"`
}

// decideFixtures reads every file of testdata/decide, by name without .json.
func decideFixtures(t *testing.T) map[string]fixture {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("testdata", "decide", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no fixtures in testdata/decide")
	}
	out := make(map[string]fixture, len(paths))
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		var f fixture
		if err := dec.Decode(&f); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		if f.Want == nil {
			t.Fatalf("%s has no want", path)
		}
		out[strings.TrimSuffix(filepath.Base(path), ".json")] = f
	}
	return out
}

func TestDecideFixtures(t *testing.T) {
	t.Parallel()
	for name, f := range decideFixtures(t) {
		t.Run(name, func(t *testing.T) {
			got := Decide(f.Input)
			if !reflect.DeepEqual(got, f.Want) {
				gotJSON, _ := json.MarshalIndent(got, "", "  ")
				wantJSON, _ := json.MarshalIndent(f.Want, "", "  ")
				t.Errorf("Decide:\ngot  %s\nwant %s", gotJSON, wantJSON)
			}
		})
	}
}

// idleFixtures are the fixtures whose want got the idle mark when the idle rule came (#545), each
// with why the issue has no next step: every run closed, the issue in Controller, nothing it waits
// for. Only these may expect a KindIdle.
var idleFixtures = map[string]string{
	"handoff-rocket-no-row":          "the handoff's trigger is spent by the closed start:7 row",
	"answer-row-exists-no-rocket":    "the answer is spent by its closed answer:64 row",
	"dedup-row-not-failed-no-rocket": "the handoff's run ended Done without a next turn",
	"dedup-row-not-failed":           "the handoff's run ended Done without a next turn",
	"handoff-row-exists":             "the handoff's run was returned, no new turn since",
	"repair-rocket":                  "the second attempt of the handoff ended Done without a next turn",
	"new-issue-row-exists":           "start:7 is spent and no protocol comment followed",
	"orphan-known-session":           "the Started's run is known and closed, no turn followed",
	"closecheck-started-after-merge": "the merged PR came before any Started, so no close-check",
	"closecheck-closes-merged":       "the merged PR closes the issue, but the issue is still open",
	"handoff-end-pr-merged-after":    "the PR merged after the end handoff and its close check ran done, the issue still open",
	"permission-resume-spent":        "the permission resume of run 5 ran and ended Done without a next turn",
}

func TestDecideFixturesIdleOnlyWhereListed(t *testing.T) {
	t.Parallel()
	for name, f := range decideFixtures(t) {
		idle := slices.ContainsFunc(f.Want, func(a Action) bool { return a.Kind == KindIdle })
		if _, listed := idleFixtures[name]; idle != listed {
			t.Errorf("%s: want has idle = %v, listed in idleFixtures = %v", name, idle, listed)
		}
	}
}

// Apply posts Reason, Skip and Hands through protocol.Heading, which panics on an unknown key. Every
// key a fixture expects must be in the headings table, in nl and en. A defer carries the
// literal night, which apply never looks up.
func TestDecideKeysAreHeadings(t *testing.T) {
	t.Parallel()
	keys := map[string]bool{}
	for _, f := range decideFixtures(t) {
		for _, a := range f.Want {
			for _, key := range headingKeys(a) {
				keys[key] = true
			}
		}
	}
	if len(keys) == 0 {
		t.Fatal("no Reason or Skip in any fixture")
	}
	for key := range keys {
		for _, language := range []string{"nl", "en"} {
			if problem := headingProblem(key, language); problem != "" {
				t.Error(problem)
			}
		}
	}
}

// headingKeys gives the keys of a that apply looks up through protocol.Heading: Reason (except
// for a defer, whose Reason is the literal night), Skip and Hands, each only when set.
func headingKeys(a Action) []string {
	var keys []string
	if a.Reason != "" && a.Kind != KindDefer {
		keys = append(keys, a.Reason)
	}
	if a.Skip != "" {
		keys = append(keys, a.Skip)
	}
	if a.Hands != "" {
		keys = append(keys, a.Hands)
	}
	return keys
}

// headingProblem says why protocol.Heading(key, language) is unusable, a panic or an empty
// heading, or gives "" when it is usable.
func headingProblem(key, language string) (problem string) {
	defer func() {
		if r := recover(); r != nil {
			problem = fmt.Sprintf("Heading(%q, %q) panics: %v", key, language, r)
		}
	}()
	if protocol.Heading(key, language) == "" {
		return fmt.Sprintf("Heading(%q, %q) is empty", key, language)
	}
	return ""
}

// A handoff branch reaches git as an argument: only a plain ref name passes.
func TestValidBranch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		branch string
		want   bool
	}{
		{"issue-7-bouw-de-keten", true},
		{"feature/a.b_c-1", true},
		{"", false},
		{"-x", false},
		{"--upload-pack=x", false},
		{"a..b", false},
		{"a b", false},
		{"a;b", false},
		{"$(x)", false},
		{"a`b`", false},
		{"a\nb", false},
	}
	for _, tt := range tests {
		if got := validBranch(tt.branch); got != tt.want {
			t.Errorf("validBranch(%q) = %v, want %v", tt.branch, got, tt.want)
		}
	}
}

// fixPRRuns counts the fix-pr runs of one PR towards the ceiling: an open run counts, a failed
// start does not, nor a run of another PR or another issue.
func TestFixPRRuns(t *testing.T) {
	t.Parallel()
	fix := func(issue int, command string, open bool, o runs.Outcome) runs.Row {
		return runs.Row{Issue: issue, Command: command, Open: open, Outcome: o}
	}
	tests := []struct {
		name    string
		history []runs.Row
		want    int
	}{
		{"none", nil, 0},
		{"closed handoff and done", []runs.Row{
			fix(7, "/lighthouse-fix-pr 12", false, runs.Handoff), fix(7, "/lighthouse-fix-pr 12", false, runs.Done),
		}, 2},
		{"open row counts", []runs.Row{
			fix(7, "/lighthouse-fix-pr 12", false, runs.Returned), fix(7, "/lighthouse-fix-pr 12", true, ""),
		}, 2},
		{"start_failed does not count", []runs.Row{
			fix(7, "/lighthouse-fix-pr 12", false, runs.StartFailed), fix(7, "/lighthouse-fix-pr 12", false, runs.Done),
		}, 1},
		{"other PR does not count", []runs.Row{
			fix(7, "/lighthouse-fix-pr 13", false, runs.Done), fix(7, "/lighthouse-fix-pr 120", false, runs.Done),
		}, 0},
		{"other issue does not count", []runs.Row{fix(8, "/lighthouse-fix-pr 12", false, runs.Done)}, 0},
		{"other command does not count", []runs.Row{fix(7, "/lighthouse-start-issue 7", false, runs.Done)}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fixPRRuns(tt.history, 7, 12); got != tt.want {
				t.Errorf("fixPRRuns = %d, want %d", got, tt.want)
			}
		})
	}
}

// Only a fix-pr start of the same repo and issue keeps a fix-pr close a handoff; any other
// close passes untouched.
func TestSettleUnstartedFixPR(t *testing.T) {
	t.Parallel()
	const session = "11111111-2222-4333-8444-555555555555"
	fixClose := Action{Kind: KindClose, Repo: "o/r", Issue: 7, RunID: 5, Outcome: runs.Handoff,
		SessionID: session, ReasonArg: "fixpr:12:abc123", Language: "nl"}
	returned := Action{Kind: KindReturn, Repo: "o/r", Issue: 7, RunID: 5, SessionID: session,
		Reason: "reason_pr_red", Language: "nl"}
	fixStart := Action{Kind: KindStart, Repo: "o/r", Issue: 7, Trigger: "fixpr", TriggerKey: "fixpr:12:abc123"}
	tests := []struct {
		name string
		in   []Action
		want []Action
	}{
		{"own fix-pr start keeps the close", []Action{fixClose, fixStart}, []Action{fixClose, fixStart}},
		{"no start returns", []Action{fixClose}, []Action{returned}},
		{"other trigger returns",
			[]Action{fixClose, {Kind: KindStart, Repo: "o/r", Issue: 7, Trigger: "handoff", TriggerKey: "handoff:50"}},
			[]Action{returned, {Kind: KindStart, Repo: "o/r", Issue: 7, Trigger: "handoff", TriggerKey: "handoff:50"}}},
		{"fix-pr start of another issue returns",
			[]Action{fixClose, {Kind: KindStart, Repo: "o/r", Issue: 8, Trigger: "fixpr"}},
			[]Action{returned, {Kind: KindStart, Repo: "o/r", Issue: 8, Trigger: "fixpr"}}},
		{"fix-pr start of another repo returns",
			[]Action{fixClose, {Kind: KindStart, Repo: "o/s", Issue: 7, Trigger: "fixpr"}},
			[]Action{returned, {Kind: KindStart, Repo: "o/s", Issue: 7, Trigger: "fixpr"}}},
		{"plain handoff close passes",
			[]Action{{Kind: KindClose, Repo: "o/r", Issue: 7, RunID: 5, Outcome: runs.Handoff}},
			[]Action{{Kind: KindClose, Repo: "o/r", Issue: 7, RunID: 5, Outcome: runs.Handoff}}},
		{"start_failed close with a fixpr arg passes",
			[]Action{{Kind: KindClose, Repo: "o/r", Issue: 7, RunID: 5, Outcome: runs.StartFailed, ReasonArg: "fixpr:x"}},
			[]Action{{Kind: KindClose, Repo: "o/r", Issue: 7, RunID: 5, Outcome: runs.StartFailed, ReasonArg: "fixpr:x"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ps []planned
			for _, a := range tt.in {
				ps = append(ps, planned{Action: a})
			}
			var got []Action
			for _, p := range settleUnstartedFixPR(ps, nil) {
				got = append(got, p.Action)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got  %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

// A fix-pr close without a planned start hands the issue back with the cause of the fix-pr
// start, not always "PR red".
func TestSettleUnstartedFixPRCarriesCause(t *testing.T) {
	t.Parallel()
	fixClose := Action{Kind: KindClose, Repo: "o/r", Issue: 7, RunID: 5, Outcome: runs.Handoff,
		ReasonArg: "fixpr:12:abc123", Language: "nl"}
	ps := []planned{{Action: fixClose, fixReason: "reason_merge_failed", fixReasonArg: "x"}}
	got := settleUnstartedFixPR(ps, nil)
	want := Action{Kind: KindReturn, Repo: "o/r", Issue: 7, RunID: 5, Reason: "reason_merge_failed",
		ReasonArg: "x", Language: "nl"}
	if len(got) != 1 || !reflect.DeepEqual(got[0].Action, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// A fix-pr start decideIssue planned that the brake deferred or dropped leaves its run open:
// the close is dropped, no Returned follows, and the defer stays.
func TestSettleUnstartedFixPRKeepsRunOpenWhenBraked(t *testing.T) {
	t.Parallel()
	fixClose := Action{Kind: KindClose, Repo: "o/r", Issue: 7, RunID: 5, Outcome: runs.Handoff,
		ReasonArg: "fixpr:12:abc123", Language: "nl"}
	deferred := Action{Kind: KindDefer, Repo: "o/r", Issue: 7, Reason: "slots: 4 of 4 in use"}
	other := Action{Kind: KindClose, Repo: "o/r", Issue: 8, RunID: 6, Outcome: runs.Handoff, ReasonArg: "fixpr:3:def"}
	wanted := map[issueKey]bool{{"o/r", 7}: true}
	ps := []planned{{Action: fixClose}, {Action: deferred}, {Action: other}}
	var got []Action
	for _, p := range settleUnstartedFixPR(ps, wanted) {
		got = append(got, p.Action)
	}
	want := []Action{deferred, {Kind: KindReturn, Repo: "o/r", Issue: 8, RunID: 6, Reason: "reason_pr_red"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

const (
	pushWorktree = "/home/u/r/.claude/worktrees/issue-7-bouw-de-keten"
	pushSession  = "11111111-2222-4333-8444-555555555555"
	pushSHA      = "3f2a1bcd4e5f60718293a4b5c6d7e8f901234567"
)

// pushHandoff is the base of the push tests: handoff-start with comment 63 replaced by a
// `next: push-workflows` handoff of run 5, and the pusher configured.
func pushHandoff(t *testing.T, fields string) Input {
	t.Helper()
	in := loadInput(t, "handoff-start")
	item7(&in).Comments[1].Body = "🤖 Handoff\nissue: #7\nworktree: " + pushWorktree +
		"\nbranch: issue-7-bouw-de-keten\nnext: push-workflows\n" + fields +
		"\n\n<sub>session " + pushSession + "</sub>"
	in.Repos[0].WorkflowPush = true
	in.Repos[0].Installed["lighthouse-write-pr"] = true
	in.Repos[0].PushTimeout = 30 * time.Minute
	return in
}

// pushQuestion is a pusher 🤖 Vraag (no session, a sha field) followed by the answer, and the
// push row 6 that asked it: closed as question, its record naming the Vraag's SHA.
func pushQuestion(t *testing.T, answer string) Input {
	t.Helper()
	in := pushHandoff(t, "when: now")
	item7(&in).Comments = append(item7(&in).Comments[:1],
		Comment{ID: 70, Author: "lh-bot", CreatedAt: "2026-10-31T11:10:00Z",
			Body: "🤖 Vraag\nsha: " + pushSHA + "\nworktree: " + pushWorktree + "\nbranch: issue-7-bouw-de-keten\n\n" +
				"Rode stap: actionlint\n\ncd " + pushWorktree + " && git push -u origin HEAD"},
		Comment{ID: 71, Author: "owner", CreatedAt: "2026-10-31T11:30:00Z", Body: answer})
	in.Repos[0].History = append(in.Repos[0].History, askingRow(6, onDay(11, 5), askedRecord(pushSHA)))
	return in
}

// askingRow is push row id of issue 7 for the handoff in comment 63, started at and closed as
// question two minutes later, with record as its runs.decision.
func askingRow(id int64, at time.Time, record string) runs.Row {
	r := closedPushRow(id, 63, at, runs.Question, "")
	r.EndedAt, r.Decision = at.Add(2*time.Minute), record
	return r
}

// askedRecord is the record of a pusher Question on sha: workflow-push, by a human, no answer.
func askedRecord(sha string) string {
	return decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(sha), Decider: decision.KindHuman}.JSON()
}

func TestDecidePushHandoff(t *testing.T) {
	t.Parallel()
	const pushCommand = "cd " + pushWorktree + " && git push -u origin HEAD"
	tests := []struct {
		name   string
		mutate func(*Input)
		fields string
		want   []string
	}{
		{"configured", func(*Input) {}, "when: now", []string{"push::"}},
		{"no config", func(in *Input) { in.Repos[0].WorkflowPush = false }, "when: now",
			[]string{"hands_question:reason_pusher_off:" + pushCommand}},
		{"run on another node", func(in *Input) { row5(in).Node = "n1" }, "when: now",
			[]string{"return:reason_pusher_node:" + pushCommand}},
		{"run of an unknown session", func(in *Input) { in.Repos[0].History = nil }, "when: now", []string{"push::"}},
		{"after that starts", func(*Input) {}, "after: /lighthouse-write-pr 7\nwhen: now", []string{"push::"}},
		{"after that is rejected", func(*Input) {}, "after: rm -rf /\nwhen: now", []string{"return:reason_bad_handoff:rm -rf /"}},
		{"after that is a push", func(*Input) {}, "after: push-workflows\nwhen: now",
			[]string{"return:reason_bad_handoff:push-workflows"}},
		{"push to the default branch", func(in *Input) {
			item7(in).Comments[1].Body = strings.Replace(item7(in).Comments[1].Body, "branch: issue-7-bouw-de-keten", "branch: main", 1)
		}, "when: now", []string{"return:reason_bad_handoff:branch main"}},
		{"night outside the window", func(in *Input) { in.Night = "22:00-06:00" }, "when: night", []string{"defer:night:"}},
		{"active blocker parks", func(in *Input) {
			item7(in).BlockedBy = []forge.Blocker{{Repo: "o/r", Issue: 3, State: "OPEN"}}
		}, "when: now", []string{"park::"}},
		{"trigger spent", func(in *Input) {
			item7(in).Comments[1].Rocket = true
			addRows(in, runs.Row{ID: 9, Issue: 7, TriggerKey: "push:63", Command: "push-workflows", Outcome: runs.Handoff})
		}, "when: now", []string{"idle::"}}, // the push ran and nothing followed: the idle mark of #545
		{"handoff trigger spent", func(in *Input) {
			item7(in).Comments[1].Rocket = true
			addRows(in, runs.Row{ID: 9, Issue: 7, TriggerKey: "handoff:63", Command: "push-workflows", Outcome: runs.Handoff})
		}, "when: now", []string{"idle::"}}, // the push ran and nothing followed: the idle mark of #545
		{"paused brake", func(in *Input) { in.Brake = &Brake{Paused: true} }, "when: now", []string{}},
		{"usage brake closed", func(in *Input) { in.Brake = &Brake{} }, "when: now", []string{"defer:usage: not measured:"}},
		{"slots full does not close a push", func(in *Input) {
			in.Brake = &Brake{UsageMeasured: true, HaltPctSession: 100, HaltPctWeek: 100, Slots: 1, InUse: 1}
		}, "when: now", []string{"push::"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := pushHandoff(t, tt.fields)
			tt.mutate(&in)
			got := Decide(in)
			if s := summary(got); !reflect.DeepEqual(s, tt.want) {
				t.Fatalf("summary = %q, want %q", s, tt.want)
			}
		})
	}
}

func TestDecidePushActionFields(t *testing.T) {
	t.Parallel()
	got := Decide(pushHandoff(t, "when: now"))
	if len(got) != 1 {
		t.Fatalf("got %d actions, want 1: %+v", len(got), got)
	}
	want := Action{Kind: KindPush, Repo: "o/r", Issue: 7, Trigger: "push", TriggerKey: "push:63", Attempt: 1,
		Command: "push-workflows", Worktree: pushWorktree, Branch: "issue-7-bouw-de-keten", CommentID: 63, Language: "nl"}
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("got  %+v\nwant %+v", got[0], want)
	}
}

// A push row whose handoff lost its 🚀 gets it back, like any handoff trigger.
func TestDecidePushRocketRepair(t *testing.T) {
	t.Parallel()
	in := pushHandoff(t, "when: now")
	addRows(&in, runs.Row{ID: 9, Issue: 7, TriggerKey: "push:63", Command: "push-workflows", Outcome: runs.Handoff})
	got := Decide(in)
	// The push ran and nothing followed, so the idle mark of #545 comes after the rocket.
	if s := summary(got); !reflect.DeepEqual(s, []string{"rocket::", "idle::"}) || got[0].CommentID != 63 {
		t.Errorf("got %+v, want a rocket on 63", got)
	}
}

// A push row that failed to start has no session to retry: retry must not start the literal
// push-workflows command.
func TestDecidePushRowIsNoSessionRetry(t *testing.T) {
	t.Parallel()
	in := pushHandoff(t, "when: now")
	addRows(&in, runs.Row{ID: 9, Issue: 7, TriggerKey: "push:63", Command: "push-workflows", Outcome: runs.StartFailed})
	for _, a := range Decide(in) {
		if a.Kind == KindStart || a.Kind == KindResume {
			t.Errorf("got %+v, want no session start for a push row", a)
		}
	}
}

// After a recovered answer (rocketed, its row Returned) and a Teruggegeven, a later `push` does
// not start the pusher: the Teruggegeven is the last turn.
func TestDecidePushAnswerAfterReturned(t *testing.T) {
	t.Parallel()
	in := pushQuestion(t, "gepushed")
	withAfter(&in)
	c := item7(&in).Comments
	c[2].Rocket = true
	item7(&in).Comments = append(c,
		Comment{ID: 7172, Author: "lh-bot", CreatedAt: "2026-10-31T11:35:00Z", Body: "🤖 Teruggegeven\nreason: x"},
		Comment{ID: 72, Author: "owner", CreatedAt: "2026-10-31T11:40:00Z", Body: "push"})
	addRows(&in, runs.Row{ID: 9, Issue: 7, TriggerKey: "pushanswer:71", Command: "push-workflows", Outcome: runs.Returned})
	item7(&in).Labels, in.Repos[0].Labels, item7(&in).Status = []string{"needs_action"}, testLabels, "To do"
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{}) {
		t.Fatalf("summary = %q, want no action", s)
	}
}

// A pushanswer row the classifier permitted carries {"answer":"permit"}: its failed start is
// tried again as a push of the Vraag's SHA. Without that note, or with another one, a row of an
// answer other than `push` or `yes` (permitsPush) never becomes a push.
func TestPushTargetOfAcceptsPermitNote(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, verdict string
		want          []string
	}{
		{"permit note", `{"answer":"permit"}`, []string{"push::"}},
		{"no note", "", []string{"return:reason_start_failed:"}},
		{"other note", `{"answer":"other"}`, []string{"return:reason_start_failed:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := pushQuestion(t, "prima, push maar")
			item7(&in).Comments[2].Rocket = true
			addRows(&in, runs.Row{ID: 9, Issue: 7, TriggerKey: "pushanswer:71", Command: "push-workflows",
				Outcome: runs.StartFailed, Verdict: tt.verdict})
			got := Decide(in)
			if s := summary(got); !reflect.DeepEqual(s, tt.want) {
				t.Fatalf("summary = %q, want %q", s, tt.want)
			}
			if tt.want[0] != "push::" {
				return
			}
			if a := got[0]; a.PermitSHA != pushSHA || a.Attempt != 2 || a.TriggerKey != "pushanswer:71" ||
				a.Worktree != pushWorktree || a.Branch != "issue-7-bouw-de-keten" {
				t.Errorf("action = %+v, want attempt 2 of pushanswer:71 with the Vraag's SHA", a)
			}
		})
	}
}

// The note counts only on a row of the same trigger key: a permit on another answer's row
// permits nothing here.
func TestPushTargetOfPermitNoteOfAnotherKey(t *testing.T) {
	t.Parallel()
	in := pushQuestion(t, "prima, push maar")
	item7(&in).Comments[2].Rocket = true
	addRows(&in,
		runs.Row{ID: 8, Issue: 7, TriggerKey: "pushanswer:69", Command: "push-workflows", Outcome: runs.Handoff,
			Verdict: `{"answer":"permit"}`},
		runs.Row{ID: 9, Issue: 7, TriggerKey: "pushanswer:71", Command: "push-workflows", Outcome: runs.StartFailed})
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"return:reason_start_failed:"}) {
		t.Fatalf("summary = %q, want the issue back", s)
	}
}

// withAfter adds the after: field to the pusher Vraag, which is Comments[1] in pushQuestion.
func withAfter(in *Input) {
	c := &item7(in).Comments[1]
	c.Body = strings.Replace(c.Body, "\nbranch: issue-7-bouw-de-keten\n", "\nbranch: issue-7-bouw-de-keten\nafter: /lighthouse-write-pr 7\nlane: docs\n", 1)
}

func TestDecidePushAnswer(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		answer string
		mutate func(*Input)
		want   []string
	}{
		{"push", "push", func(*Input) {}, []string{"push::"}},
		{"push with case and a full stop", " Push. ", func(*Input) {}, []string{"push::"}},
		{"other answer", "gepushed", func(in *Input) { withAfter(in) }, []string{"push_recover::"}},
		{"other answer without after", "gepushed", func(*Input) {}, []string{"push_recover::"}},
		{"push after other answer", "push", func(in *Input) {
			withAfter(in)
			c := item7(in).Comments
			item7(in).Comments = append(c[:2], Comment{ID: 71, Author: "owner", CreatedAt: "2026-10-31T11:20:00Z", Body: "gepushed"}, Comment{ID: 72, Author: "owner", CreatedAt: "2026-10-31T11:40:00Z", Body: "push"})
		}, []string{"push::"}},
		{"other answer, workflow push off", "gepushed", func(in *Input) {
			withAfter(in)
			in.Repos[0].WorkflowPush = false
		}, []string{"hands_question:reason_pusher_off:cd " + pushWorktree + " && git push -u origin HEAD"}},
		{"spent key", "gepushed", func(in *Input) {
			withAfter(in)
			item7(in).Comments[2].Rocket = true
			addRows(in, runs.Row{ID: 9, Issue: 7, TriggerKey: "pushanswer:71", Command: "push-workflows", Outcome: runs.Handoff})
		}, []string{}},
		// A recovery row whose post failed must never become a push: the user did not answer
		// `push`, so the Vraag's sha has no permit. The issue goes back instead.
		{"spent key, start failed", "gepushed", func(in *Input) {
			withAfter(in)
			item7(in).Comments[2].Rocket = true
			addRows(in, runs.Row{ID: 9, Issue: 7, TriggerKey: "pushanswer:71", Command: "push-workflows", Outcome: runs.StartFailed})
		}, []string{"return:reason_start_failed:"}},
		{"no config", "push", func(in *Input) { in.Repos[0].WorkflowPush = false },
			[]string{"hands_question:reason_pusher_off:cd " + pushWorktree + " && git push -u origin HEAD"}},
		{"answer spent", "push", func(in *Input) {
			item7(in).Comments[2].Rocket = true
			addRows(in, runs.Row{ID: 9, Issue: 7, TriggerKey: "pushanswer:71", Command: "push-workflows", Outcome: runs.Handoff})
		}, []string{}},
		{"unreadable sha", "push", func(in *Input) {
			c := &item7(in).Comments[1]
			c.Body = strings.Replace(c.Body, pushSHA, "not-a-sha", 1)
		}, []string{"idle::"}}, // an answer no rule can act on: the idle mark of #545 counts it
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := pushQuestion(t, tt.answer)
			tt.mutate(&in)
			// The mutation of "unreadable sha" targets the Vraag, which is Comments[1] here.
			got := Decide(in)
			if s := summary(got); !reflect.DeepEqual(s, tt.want) {
				t.Fatalf("summary = %q, want %q", s, tt.want)
			}
			if tt.name == "other answer" {
				a := got[0]
				if a.PermitSHA != pushSHA || a.AnswerText != "gepushed" || a.After != "/lighthouse-write-pr 7" || a.Lane != "docs" ||
					a.Worktree != pushWorktree || a.Branch != "issue-7-bouw-de-keten" || a.CommentID != 71 ||
					a.TriggerKey != "pushanswer:71" {
					t.Errorf("action = %+v, want the Vraag's sha, worktree, branch and after, the answer text and id 71", a)
				}
			}
		})
	}
}

// Red when protocol.IsAnswer (used by Classify and answerTo) takes a map-planned job comment
// after an open 🤖 Vraag for the human's answer: the question would read as answered and the
// session would resume on the job's text.
func TestAJobCommentDoesNotAnswerAProtocolQuestion(t *testing.T) {
	t.Parallel()
	const jobComment = "🗺 Kaart · map-planned\n" +
		"<!-- lighthouse:map-planned kind=question topic=place off=c -->\n\n" +
		"Waar hoort #7 op de kaart?\n\n- **a)** onder intake\n- **b)** nieuw onderdeel op de kaart\n- **c)** niet op de kaart"
	tests := []struct {
		name       string
		jobComment string
		wantState  protocol.State
		wantResume bool
	}{
		{"job comment", jobComment, protocol.StateQuestion, false},
		// The same position with a human answer resumes: the setup can produce a resume.
		{"human answer", "Links.", protocol.StateOther, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := decideFixtures(t)["answer-resume"].Input
			// Keep Gestart (62) and the Vraag (63); the only comment after the Vraag is ours.
			item7(&in).Comments = append(item7(&in).Comments[:2],
				Comment{ID: 64, Author: "lh-bot", CreatedAt: "2026-10-31T11:10:00Z", Body: tt.jobComment})
			if st := protocol.Classify(item7(&in).ProtocolComments()).State; st != tt.wantState {
				t.Errorf("Classify state = %v, want %v", st, tt.wantState)
			}
			resumed := false
			for _, a := range Decide(in) {
				resumed = resumed || a.Kind == KindResume
			}
			if resumed != tt.wantResume {
				t.Errorf("resume planned = %v, want %v", resumed, tt.wantResume)
			}
		})
	}
}

func TestPushAnswerWithoutAfterIsRecover(t *testing.T) {
	t.Parallel()
	got := Decide(pushQuestion(t, "gepusht"))
	if len(got) != 1 || got[0].Kind != KindPushRecover || got[0].After != "" {
		t.Fatalf("got %+v, want one push_recover with an empty After", got)
	}
}

func TestPushAnswerExactPushStaysKindPush(t *testing.T) {
	t.Parallel()
	for _, ans := range []string{"push", "Push!", " PUSH. "} {
		got := Decide(pushQuestion(t, ans))
		if len(got) != 1 || got[0].Kind != KindPush || got[0].PermitSHA != pushSHA {
			t.Errorf("answer %q: got %+v, want one push with the permit sha", ans, got)
		}
	}
}

// pushReply is a tick reaction (a pusher Vraag header, no session, sha) after the first answer,
// followed by a second answer.
func pushReply(t *testing.T) Input {
	t.Helper()
	in := pushQuestion(t, "gepusht")
	item7(&in).Comments[2].Rocket = true
	item7(&in).Comments = append(item7(&in).Comments,
		Comment{ID: 72, Author: "lh-bot", URL: "https://example.test/c/72", CreatedAt: "2026-10-31T11:35:00Z",
			Body: "🤖 Vraag\nsha: " + pushSHA + "\nworktree: " + pushWorktree + "\nbranch: issue-7-bouw-de-keten\nvraag: https://example.test/c/70\n\nNog niet gepusht."},
		Comment{ID: 73, Author: "owner", CreatedAt: "2026-10-31T11:40:00Z", Body: "nu wel"})
	return in
}

func TestPushReplyIsOpenQuestion(t *testing.T) {
	t.Parallel()
	got := Decide(pushReply(t))
	if len(got) != 1 || got[0].Kind != KindPushRecover || got[0].TriggerKey != "pushanswer:73" {
		t.Fatalf("got %+v, want one push_recover with trigger key pushanswer:73", got)
	}
}

func TestPushRecoverCarriesStepAndQuestionURL(t *testing.T) {
	t.Parallel()
	in := pushQuestion(t, "gepusht")
	c := &item7(&in).Comments[1]
	c.URL = "https://example.test/c/70"
	c.Body = strings.Replace(c.Body, "\nbranch:", "\nstep: actionlint\nbranch:", 1)
	got := Decide(in)
	if len(got) != 1 || got[0].Step != "actionlint" || got[0].QuestionURL != "https://example.test/c/70" {
		t.Fatalf("got %+v, want Step actionlint and the Vraag URL", got)
	}
	in = pushReply(t)
	item7(&in).Comments[3].Body = strings.Replace(item7(&in).Comments[3].Body, "\nbranch:", "\nstep: actionlint\nbranch:", 1)
	got = Decide(in)
	if len(got) != 1 || got[0].Step != "actionlint" || got[0].QuestionURL != "https://example.test/c/70" {
		t.Fatalf("reply: got %+v, want the original Vraag URL from the vraag field", got)
	}
}

func TestDecidePushAnswerFields(t *testing.T) {
	t.Parallel()
	got := Decide(pushQuestion(t, "push"))
	if len(got) != 1 {
		t.Fatalf("got %d actions, want 1: %+v", len(got), got)
	}
	want := Action{Kind: KindPush, Repo: "o/r", Issue: 7, Trigger: "pushanswer", TriggerKey: "pushanswer:71", Attempt: 1,
		Command: "push-workflows", Worktree: pushWorktree, Branch: "issue-7-bouw-de-keten", CommentID: 71,
		PermitSHA: pushSHA, Language: "nl", EventRef: "70", EventAt: time.Date(2026, 10, 31, 11, 30, 0, 0, time.UTC),
		Decision: &decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(pushSHA),
			Answer: decision.AnswerYes, Decider: decision.KindHuman, By: "owner"}}
	if !reflect.DeepEqual(got[0], want) {
		t.Errorf("got  %+v\nwant %+v", got[0], want)
	}
}

// pushRow is the base of the push-row tests: settle-green-pr-done with run 5 turned into an
// open push row on the branch of PR #12, started age before now, without a session or a stand,
// pushed at pushed ("" while the push phase runs); run 4 is the closed run of the Gestart that
// handed over to it. PR #12 is green; the pusher is configured.
func pushRow(t *testing.T, pushed string, age time.Duration) Input {
	t.Helper()
	in := loadInput(t, "settle-green-pr-done")
	prev := *row5(&in)
	prev.ID, prev.Open, prev.Outcome = 4, false, runs.Handoff
	r := row5(&in)
	r.SessionID, r.Command, r.Prompt, r.TriggerKey, r.PushedSHA = "", "push-workflows", "", "push:63", pushed
	r.StartedAt = in.Now.Add(-age)
	in.Repos[0].Stands = nil
	in.Repos[0].WorkflowPush, in.Repos[0].PushTimeout = true, 30*time.Minute
	addRows(&in, prev)
	return in
}

// measuredNoSession makes the session rules ready to fire on run 5 if they were asked: max_wait
// and max_runtime long past, and the run measured without a workplace session.
func measuredNoSession(in *Input) {
	in.MaxWait, in.MaxRuntime = Duration(5*time.Minute), Duration(10*time.Minute)
	in.Repos[0].Runs = map[int64]RunState{5: {}}
}

// An open push row without a pushed SHA goes back at the push timeout as "pusher did not
// respond", and before it nothing closes it: no merge of the green PR, no rule on a session,
// transcript or workplace. A timeout of zero is the default of 30 minutes.
func TestPushRowTimesOutWithoutMarker(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		age    time.Duration
		mutate func(*Input)
		want   []string
	}{
		{"past the timeout", 31 * time.Minute, func(*Input) {}, []string{"return:reason_pusher_silent:"}},
		{"before the timeout", 29 * time.Minute, func(*Input) {}, []string{}},
		{"session rules do not hold", 29 * time.Minute, measuredNoSession, []string{}},
		{"zero timeout is the default, before", 29 * time.Minute, func(in *Input) { in.Repos[0].PushTimeout = 0 }, []string{}},
		{"zero timeout is the default, past", 31 * time.Minute, func(in *Input) { in.Repos[0].PushTimeout = 0 },
			[]string{"return:reason_pusher_silent:"}},
		{"own timeout", 11 * time.Minute, func(in *Input) { in.Repos[0].PushTimeout = 10 * time.Minute },
			[]string{"return:reason_pusher_silent:"}},
		{"the pusher's Vraag closes it", 31 * time.Minute, func(in *Input) {
			item7(in).Comments = append(item7(in).Comments, Comment{ID: 70, Author: "lh-bot", CreatedAt: "2026-10-31T11:50:00Z",
				Body: "🤖 Vraag\nsha: " + pushSHA + "\nworktree: " + pushWorktree + "\nbranch: issue-7-bouw-de-keten\n\nRode stap: actionlint"})
		}, []string{"close::"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := pushRow(t, "", tt.age)
			tt.mutate(&in)
			got := Decide(in)
			if s := summary(got); !reflect.DeepEqual(s, tt.want) {
				t.Fatalf("summary = %q, want %q", s, tt.want)
			}
			for _, a := range got {
				if a.RunID != 5 || a.Stop || a.End || a.Discard || a.SessionID != "" {
					t.Errorf("action %+v must close run 5 without touching a session", a)
				}
				if a.Kind == KindClose && a.Outcome != runs.Question {
					t.Errorf("close outcome = %q, want question", a.Outcome)
				}
			}
		})
	}
}

// pusherReturned is the pusher's 🤖 Teruggegeven for a red step without a SHA, posted at.
func pusherReturned(at time.Time) Comment {
	return Comment{ID: 70, Author: "lh-bot", CreatedAt: at.Format(time.RFC3339),
		Body: "🤖 Teruggegeven\nreason: workflow-pusher rood: policy\nworktree: " + pushWorktree +
			"\nbranch: issue-7-bouw-de-keten\nstep: policy\n\n**Rode stap:** policy"}
}

// The pusher's own Returned closes its open push row as returned, before the push timeout, when
// the pusher died between the post and the close: without a session to stop and without a
// workplace to discard. The tick after it gives the issue back, labelled by reason_pusher_red.
func TestPushRowClosesOnThePushersReturned(t *testing.T) {
	t.Parallel()
	in := pushRow(t, "", 5*time.Minute)
	item7(&in).Comments = append(item7(&in).Comments, pusherReturned(in.Now.Add(-time.Minute)))
	got := Decide(in)
	if s := summary(got); !reflect.DeepEqual(s, []string{"close::"}) {
		t.Fatalf("summary = %q, want one close", s)
	}
	if a := got[0]; a.RunID != 5 || a.Outcome != runs.Returned || a.Stop || a.End || a.Discard || a.SessionID != "" {
		t.Errorf("action %+v, want run 5 closed as returned without touching a session or workplace", a)
	}

	for i := range in.Repos[0].History {
		if r := &in.Repos[0].History[i]; r.ID == 5 {
			r.Open, r.Outcome = false, runs.Returned
		}
	}
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"finish_return:reason_pusher_red:"}) {
		t.Errorf("summary after the close = %q, want the give-back of reason_pusher_red", s)
	}
}

// pusherRepairComment is the pusher's 🤖 Herstel for a red policy step, posted by author at.
func pusherRepairComment(author string, at time.Time) Comment {
	return Comment{ID: 71, Author: author, CreatedAt: at.Format(time.RFC3339),
		Body: "🤖 Herstel\nworktree: " + pushWorktree + "\nbranch: issue-7-bouw-de-keten\nstep: policy\n\n**Rode stap:** policy"}
}

// The pusher's own Herstel closes its open push row as a handoff: the chain goes on with the
// repair run, not with the give-back of a Teruggegeven.
func TestSettleClosesPushRowOnRepair(t *testing.T) {
	t.Parallel()
	in := pushRow(t, "", 5*time.Minute)
	in.Repos[0].Snapshot.TokenLogin = "lh-bot"
	item7(&in).Comments = append(item7(&in).Comments, pusherRepairComment("lh-bot", in.Now.Add(-time.Minute)))
	got := Decide(in)
	if s := summary(got); !reflect.DeepEqual(s, []string{"close::"}) {
		t.Fatalf("summary = %q, want one close", s)
	}
	if a := got[0]; a.RunID != 5 || a.Outcome != runs.Handoff || a.Stop || a.End || a.Discard || a.SessionID != "" {
		t.Errorf("action %+v, want run 5 closed as handoff without touching a session or workplace", a)
	}
}

// A Herstel of another author is no pusher's Herstel: the push row stays open.
func TestSettleIgnoresRepairOfOtherAuthor(t *testing.T) {
	t.Parallel()
	in := pushRow(t, "", 5*time.Minute)
	in.Repos[0].Snapshot.TokenLogin = "lh-bot"
	item7(&in).Comments = append(item7(&in).Comments, pusherRepairComment("someone-else", in.Now.Add(-time.Minute)))
	for _, a := range Decide(in) {
		if a.Kind == KindClose && a.RunID == 5 {
			t.Fatalf("action %+v closes run 5 on a Herstel of another author", a)
		}
	}
}

func TestTriggerCommentRepairPrefix(t *testing.T) {
	t.Parallel()
	if id, ok := triggerComment("repair:123"); !ok || id != 123 {
		t.Errorf("triggerComment(repair:123) = %d, %v; want 123, true", id, ok)
	}
	if _, ok := triggerComment("repair:x"); ok {
		t.Error("triggerComment(repair:x) ok, want false")
	}
}

const (
	repairWhy  = "ci.yml: geen permissions: op workflowniveau"
	repairURL  = "https://github.com/o/r/issues/7#issuecomment-71"
	repairDiff = "+permissions: {}"
)

// repairPost is the pusher's 🤖 Herstel of a red policy step as renderRepair writes it, with
// the reason fenced and the diff folded, posted by author at 11:05.
func repairPost(author string) Comment {
	return Comment{ID: 71, Author: author, CreatedAt: "2026-10-31T11:05:00Z", URL: repairURL,
		Body: "🤖 Herstel\nworktree: " + pushWorktree + "\nbranch: issue-7-bouw-de-keten\nstep: policy\n\n" +
			"**Rode stap:** policy\n```text\n" + repairWhy + "\n```\n\n<details><summary>Workflow-diff</summary>\n\n" +
			"```diff\n" + repairDiff + "\n```\n\n</details>"}
}

// closedPushRow is a closed push row of issue 7 for the handoff in comment handoff.
func closedPushRow(id int64, handoff int, at time.Time, outcome runs.Outcome, pushed string) runs.Row {
	return runs.Row{ID: id, Issue: 7, Trigger: triggerPush, TriggerKey: "push:" + strconv.Itoa(handoff), Attempt: 1,
		Command: cmdPush, Branch: "issue-7-bouw-de-keten", StartedAt: at, Outcome: outcome, PushedSHA: pushed}
}

// onDay is 2026-10-31 at h:m UTC, the day of the decide fixtures.
func onDay(h, m int) time.Time { return time.Date(2026, 10, 31, h, m, 0, 0, time.UTC) }

// repairInput is the base of the repair tests: run 5 (session pushSession) wrote the push handoff
// in comment 63 at 11:00 (without a session footer, as the skill writes it) and closed as
// handoff; push row 6 for it closed as handoff on the pusher's Herstel in comment 71 at 11:05, by
// the token login.
func repairInput(t *testing.T) Input {
	t.Helper()
	in := loadInput(t, "settle-green-pr-done")
	item7(&in).PRs = nil
	in.Repos[0].Stands = nil
	in.Repos[0].WorkflowPush, in.Repos[0].PushTimeout = true, 30*time.Minute
	r := row5(&in)
	r.Open, r.Outcome = false, runs.Handoff
	item7(&in).Comments = append(item7(&in).Comments,
		Comment{ID: 63, Author: "lh-bot", CreatedAt: "2026-10-31T11:00:00Z", Rocket: true,
			Body: "🤖 Handoff\nissue: #7\nworktree: " + pushWorktree + "\nbranch: issue-7-bouw-de-keten\nnext: push-workflows\nwhen: now"},
		repairPost("lh-bot"))
	in.Repos[0].History = append(in.Repos[0].History, closedPushRow(6, 63, onDay(11, 1), runs.Handoff, ""))
	return in
}

// startsOrReturns keeps the resumes, starts and returns of got.
func startsOrReturns(got []Action) []Action {
	var out []Action
	for _, a := range got {
		if a.Kind == KindResume || a.Kind == KindStart || a.Kind == KindReturn || a.Kind == KindFinishReturn {
			out = append(out, a)
		}
	}
	return out
}

// The pusher's Herstel as the last turn resumes the session of the run that wrote the push
// handoff, once under repair:<id>, with the red step, the reason and the comment's URL in the
// prompt and without the diff.
func TestRepairResumesHandoffSession(t *testing.T) {
	t.Parallel()
	in := repairInput(t)
	got := startsOrReturns(Decide(in))
	if len(got) != 1 {
		t.Fatalf("actions %+v, want one resume", got)
	}
	a := got[0]
	if a.Kind != KindResume || a.Mode != modeResume || a.Trigger != "repair" || a.TriggerKey != "repair:71" || a.Attempt != 1 {
		t.Errorf("action %+v, want a first resume under repair:71", a)
	}
	if a.SessionID != pushSession || a.Command != "/lighthouse-start-issue 7" || a.Branch != "issue-7-bouw-de-keten" || a.CommentID != 71 {
		t.Errorf("action %+v, want the session, command and branch of run 5 and the Herstel's id", a)
	}
	for _, want := range []string{protocol.Heading("prompt_pusher_repair", "nl"), "policy", repairWhy, repairURL} {
		if !strings.Contains(a.Prompt, want) {
			t.Errorf("prompt %q lacks %q", a.Prompt, want)
		}
	}
	if strings.Contains(a.Prompt, repairDiff) {
		t.Errorf("prompt %q carries the diff", a.Prompt)
	}
	if strings.Contains(a.Prompt, protocol.Heading("prompt_pusher_repair_roborev", "nl")) {
		t.Errorf("prompt %q of a policy Herstel tells the run to run roborev", a.Prompt)
	}
}

// A Herstel that carries after and lane makes the prompt ask for both, literally, in the new
// handoff: without them the pusher goes red at route when no PR exists yet (#740).
func TestRepairPromptCarriesAfterAndLane(t *testing.T) {
	t.Parallel()
	in := repairInput(t)
	post := &item7(&in).Comments[len(item7(&in).Comments)-1]
	post.Body = strings.Replace(post.Body, "step: policy", "after: /lighthouse-write-pr 7\nlane: native\nstep: policy", 1)
	got := startsOrReturns(Decide(in))
	if len(got) != 1 || got[0].Kind != KindResume {
		t.Fatalf("actions %+v, want one resume", got)
	}
	for _, want := range []string{protocol.Heading("prompt_pusher_repair_carry", "nl"),
		"`after: /lighthouse-write-pr 7`", "`lane: native`"} {
		if !strings.Contains(got[0].Prompt, want) {
			t.Errorf("prompt %q lacks %q", got[0].Prompt, want)
		}
	}
}

// A Herstel without after and lane adds no carry line to the prompt.
func TestRepairPromptWithoutAfterHasNoCarry(t *testing.T) {
	t.Parallel()
	got := startsOrReturns(Decide(repairInput(t)))
	if len(got) != 1 {
		t.Fatalf("actions %+v, want one resume", got)
	}
	if strings.Contains(got[0].Prompt, protocol.Heading("prompt_pusher_repair_carry", "nl")) {
		t.Errorf("prompt %q carries a line for fields the Herstel lacks", got[0].Prompt)
	}
}

// A Herstel on a red roborev step (a skip, or no record) tells the resumed run to review the
// range with roborev before its new handoff: committing alone mends nothing there (#551).
func TestRepairOnRoborevTellsTheRunToReview(t *testing.T) {
	t.Parallel()
	in := repairInput(t)
	post := &item7(&in).Comments[len(item7(&in).Comments)-1]
	post.Body = strings.Replace(post.Body, "step: policy", "step: roborev", 1)
	got := startsOrReturns(Decide(in))
	if len(got) != 1 || got[0].Kind != KindResume {
		t.Fatalf("actions %+v, want one resume", got)
	}
	if want := protocol.Heading("prompt_pusher_repair_roborev", "nl"); !strings.Contains(got[0].Prompt, want) {
		t.Errorf("prompt %q lacks %q", got[0].Prompt, want)
	}
}

// A Herstel whose key a run already has resumes nothing and returns nothing.
func TestRepairKeySpentDoesNothing(t *testing.T) {
	t.Parallel()
	in := repairInput(t)
	in.Repos[0].History = append(in.Repos[0].History, runs.Row{ID: 7, Issue: 7, SessionID: pushSession, Mode: modeResume,
		Trigger: triggerAnswer, TriggerKey: "repair:71", Attempt: 1, Command: "/lighthouse-start-issue 7",
		Branch: "issue-7-bouw-de-keten", StartedAt: onDay(11, 10), Outcome: runs.Done})
	if got := startsOrReturns(Decide(in)); len(got) != 0 {
		t.Errorf("actions %+v, want none for a spent repair key", got)
	}
}

// In the tick in which settle closes the push row on the Herstel, the row is still open in the
// history: repair waits, so the tick only closes. The tick after it resumes.
func TestRepairWaitsWhilePushRowOpen(t *testing.T) {
	t.Parallel()
	in := repairInput(t)
	r := &in.Repos[0].History[len(in.Repos[0].History)-1]
	r.Open, r.Outcome = true, ""
	in.Now = onDay(11, 10)
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"close::"}) {
		t.Fatalf("summary = %q, want only the close of the push row", s)
	}
	r.Open, r.Outcome = false, runs.Handoff
	if s := summary(startsOrReturns(Decide(in))); !reflect.DeepEqual(s, []string{"resume::"}) {
		t.Errorf("summary after the close = %q, want the resume", s)
	}
}

// One and two closed Herstel push rows in a row, the current one counted, resume the run; the
// third goes back with reason_pusher_red_ceiling and the push command of the Herstel's worktree.
func TestRepairCeiling(t *testing.T) {
	t.Parallel()
	tests := []struct {
		earlier int
		want    []string
	}{
		{0, []string{"resume::"}},
		{1, []string{"resume::"}},
		{2, []string{"return:reason_pusher_red_ceiling:" + pushCommand(pushWorktree)}},
	}
	for _, tt := range tests {
		in := repairInput(t)
		var rows []runs.Row
		for i := range tt.earlier {
			rows = append(rows, closedPushRow(int64(i+1), 50+i, onDay(10, 10+10*i), runs.Handoff, ""))
		}
		addRows(&in, rows...)
		if s := summary(startsOrReturns(Decide(in))); !reflect.DeepEqual(s, tt.want) {
			t.Errorf("%d earlier Herstel rows: summary = %q, want %q", tt.earlier, s, tt.want)
		}
	}
}

// A pushed push row, a push row closed on a question, or a Returned of the token login between
// the Herstels starts the count again: two earlier Herstel rows before it no longer reach the
// ceiling. A Returned of another author resets nothing.
func TestRepairCountResets(t *testing.T) {
	t.Parallel()
	ceiling := []string{"return:reason_pusher_red_ceiling:" + pushCommand(pushWorktree)}
	tests := []struct {
		name   string
		mutate func(*Input)
		want   []string
	}{
		{"pushed push row", func(in *Input) {
			addRows(in, closedPushRow(3, 52, onDay(10, 30), runs.Handoff, pushSHA))
		}, []string{"resume::"}},
		{"question push row", func(in *Input) {
			addRows(in, closedPushRow(3, 52, onDay(10, 30), runs.Question, ""))
		}, []string{"resume::"}},
		{"returned of the token login", func(in *Input) {
			returnedBefore(in, "lh-bot")
		}, []string{"resume::"}},
		{"returned of another author", func(in *Input) {
			returnedBefore(in, "someone-else")
		}, ceiling},
		{"no reset", func(*Input) {}, ceiling},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := repairInput(t)
			tt.mutate(&in)
			addRows(&in, closedPushRow(1, 50, onDay(10, 10), runs.Handoff, ""), closedPushRow(2, 51, onDay(10, 20), runs.Handoff, ""))
			if s := summary(startsOrReturns(Decide(in))); !reflect.DeepEqual(s, tt.want) {
				t.Errorf("summary = %q, want %q", s, tt.want)
			}
		})
	}
}

// returnedBefore puts a Returned of author at 10:30, before the Handoff in comment 63.
func returnedBefore(in *Input, author string) {
	cs := item7(in).Comments
	ret := Comment{ID: 60, Author: author, CreatedAt: "2026-10-31T10:30:00Z",
		Body: "🤖 Teruggegeven\nreason: workflow-pusher rood: policy"}
	item7(in).Comments = append([]Comment{cs[0], ret}, cs[1:]...)
}

// A Herstel of another author than the token login resumes nothing and returns nothing.
func TestRepairIgnoresOtherAuthor(t *testing.T) {
	t.Parallel()
	in := repairInput(t)
	cs := item7(&in).Comments
	cs[len(cs)-1] = repairPost("someone-else")
	if got := startsOrReturns(Decide(in)); len(got) != 0 {
		t.Errorf("actions %+v, want none for a Herstel of another author", got)
	}
}

// The run found is the one that wrote the handoff: not a push row (it closes as handoff too), not
// a run on another node, and not a handoff run that started after the Handoff comment.
func TestRepairFindsHandoffRunNotPushRow(t *testing.T) {
	t.Parallel()
	in := repairInput(t)
	h := in.Repos[0].History
	other := runs.Row{ID: 8, Issue: 7, SessionID: "99999999-2222-4333-8444-555555555555", Mode: modeStart, Trigger: triggerHandoff,
		TriggerKey: "handoff:40", Attempt: 1, Command: "/lighthouse-other 7", Branch: "issue-7-elders", Node: "node-b",
		StartedAt: onDay(10, 30), Outcome: runs.Handoff}
	later := other
	later.ID, later.SessionID, later.Node, later.Command, later.StartedAt = 9, "88888888-2222-4333-8444-555555555555", "", "/lighthouse-later 7", onDay(11, 2)
	earlier := closedPushRow(7, 50, onDay(10, 40), runs.Handoff, "")
	in.Repos[0].History = append([]runs.Row{h[0], other, earlier}, append(h[1:], later)...)
	got := startsOrReturns(Decide(in))
	if len(got) != 1 || got[0].Kind != KindResume || got[0].SessionID != pushSession || got[0].Command != "/lighthouse-start-issue 7" {
		t.Errorf("actions %+v, want the resume of run 5", got)
	}
	run, ok := issueCtxOf(in).handoffRunBefore(onDay(11, 5))
	if !ok || run.ID != 5 {
		t.Errorf("handoffRunBefore = %+v, %v; want run 5", run, ok)
	}
}

// issueCtxOf is the issueCtx of issue 7 in in.
func issueCtxOf(in Input) issueCtx {
	it := *item7(&in)
	return issueCtx{repo: in.Repos[0], it: it, hs: headers(it), base: Action{Repo: "o/r", Issue: 7}, now: in.Now}
}

// Without a handoff run before the Handoff comment, or with one without a session, the issue goes
// back with reason_pusher_red and the push command of the Herstel's worktree.
func TestRepairWithoutRunOrSessionReturns(t *testing.T) {
	t.Parallel()
	want := []string{"return:reason_pusher_red:" + pushCommand(pushWorktree)}
	tests := []struct {
		name   string
		mutate func(*Input)
	}{
		{"no handoff run", func(in *Input) { row5(in).Outcome = runs.Done }},
		{"run without session", func(in *Input) { row5(in).SessionID = "" }},
		{"run after the handoff", func(in *Input) { row5(in).StartedAt = onDay(11, 0) }},
		{"handoff comment gone", func(in *Input) {
			cs := item7(in).Comments
			item7(in).Comments = append([]Comment{cs[0]}, cs[2:]...)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := repairInput(t)
			tt.mutate(&in)
			if s := summary(startsOrReturns(Decide(in))); !reflect.DeepEqual(s, want) {
				t.Errorf("summary = %q, want %q", s, want)
			}
		})
	}
}

// A resumed repair run (its row under repair:<id>, with trigger answer) that closed without a new
// push row is no round: repairRounds walks the push rows only.
func TestRepairRoundWithoutHandoffNotCounted(t *testing.T) {
	t.Parallel()
	for _, outcome := range []runs.Outcome{runs.Done, runs.Handoff, runs.Question} {
		in := repairInput(t)
		resumed := runs.Row{ID: 2, Issue: 7, SessionID: pushSession, Mode: modeResume, Trigger: triggerAnswer,
			TriggerKey: "repair:51", Attempt: 1, Command: "/lighthouse-start-issue 7", Branch: "issue-7-bouw-de-keten",
			StartedAt: onDay(10, 15), Outcome: outcome}
		addRows(&in, closedPushRow(1, 50, onDay(10, 10), runs.Handoff, ""), resumed)
		if n := issueCtxOf(in).repairRounds(); n != 2 {
			t.Errorf("resumed run closed as %s: repairRounds = %d, want 2", outcome, n)
		}
	}
}

// The open push row and a push row that failed to start are no rounds and stop nothing.
func TestRepairRoundsSkipsOpenAndStartFailed(t *testing.T) {
	t.Parallel()
	in := repairInput(t)
	open := closedPushRow(9, 72, onDay(11, 30), "", "")
	open.Open = true
	failed := closedPushRow(2, 51, onDay(10, 20), runs.StartFailed, "")
	addRows(&in, closedPushRow(1, 50, onDay(10, 10), runs.Handoff, ""), failed)
	in.Repos[0].History = append(in.Repos[0].History, open)
	if n := issueCtxOf(in).repairRounds(); n != 2 {
		t.Errorf("repairRounds = %d, want 2", n)
	}
}

// Once the pusher pushed, the push row owns the PR of its branch: a green PR merges through the
// merge pusher (the row's PushedSHA routes it there, with or without a push note), a red one
// gets a fix-pr start, a merged one closes the row as done. max_runtime, max_wait and the push
// timeout no longer hold, so a pending PR keeps the row open however old it is.
func TestPushRowAfterPushOwnsPR(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(*Input)
		want   []string
	}{
		{"green merges through the merge pusher", func(*Input) {}, []string{"close::merge:12:abc123", "push::"}},
		{"red starts fix-pr", red, []string{fixClose12, "start:reason_pr_red:"}},
		{"merged closes done", func(in *Input) {
			pr12(in).State, pr12(in).MergedAt = "MERGED", in.Now.Add(-time.Minute)
		}, []string{"close::"}},
		{"pending stays open", func(in *Input) { pr12(in).Checks = "PENDING" }, []string{}},
		{"PR closed unmerged goes back", func(in *Input) {
			pr12(in).State, pr12(in).ClosedAt = "CLOSED", in.Now.Add(-time.Minute)
		}, []string{"return:reason_pr_closed:"}},
		{"issue closed by hand closes done", func(in *Input) {
			pr12(in).Checks = "PENDING"
			item7(in).State = "CLOSED"
		}, []string{"close::"}},
		{"no PR of the branch at the timeout goes back", func(in *Input) { item7(in).PRs = nil },
			[]string{"return:reason_pusher_no_handoff:" + pushSHA}},
		{"another branch's pending PR does not count", func(in *Input) { pr12(in).HeadRef, pr12(in).Checks = "issue-7-ander", "PENDING" },
			[]string{"return:reason_pusher_no_handoff:" + pushSHA}},
		{"red with full slots defers the fix-pr start", func(in *Input) {
			red(in)
			in.Brake = openBrake()
			in.Brake.InUse = 4
		}, []string{"defer:slots: 4 of 4 in use:"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := pushRow(t, pushSHA, 2*time.Hour)
			measuredNoSession(&in)
			tt.mutate(&in)
			got := Decide(in)
			if s := summary(got); !reflect.DeepEqual(s, tt.want) {
				t.Fatalf("summary = %q, want %q", s, tt.want)
			}
			for _, a := range got {
				if a.Kind == KindStart || a.Kind == KindDefer || a.Kind == KindPush {
					continue
				}
				if a.RunID != 5 || a.Stop || a.End || a.Discard {
					t.Errorf("action %+v must close run 5 without touching a session", a)
				}
				if a.Kind == KindClose && a.ReasonArg == "" && a.Outcome != runs.Done {
					t.Errorf("close outcome = %q, want done", a.Outcome)
				}
			}
		})
	}
}

// The close of a push row frees no slot: the row was never counted (CountRun), so a waiting
// start of another repo still defers on full slots. Freeing it gives o/t#7 a slot nobody held.
// A pushed row without a PR waits for the push timeout from its start before it goes back.
func TestPushedRowWithoutPRWaitsForTheTimeout(t *testing.T) {
	t.Parallel()
	in := pushRow(t, pushSHA, 29*time.Minute)
	item7(&in).PRs = nil
	if got := summary(Decide(in)); len(got) != 0 {
		t.Fatalf("summary = %q before the timeout, want nothing", got)
	}
}

func TestPushRowCloseFreesNoSlot(t *testing.T) {
	t.Parallel()
	in := pushRow(t, "", 31*time.Minute)
	in.Brake = openBrake()
	in.Brake.InUse = 4
	withWaitingRepo(t, &in)
	want := []string{"return:reason_pusher_silent:", "defer:slots: 4 of 4 in use:"}
	if got := summary(Decide(in)); !reflect.DeepEqual(got, want) {
		t.Fatalf("summary = %q, want %q", got, want)
	}
}

// failedPush is a push row of trigger key that failed to start at started.
func failedPush(id int64, key string, started time.Time) runs.Row {
	return runs.Row{ID: id, Issue: 7, Trigger: "handoff", TriggerKey: key, Attempt: 1, Command: "push-workflows",
		Mode: "start", Branch: "issue-7-bouw-de-keten", StartedAt: started, Outcome: runs.StartFailed,
		Reason: "exec: lighthouse: not found"}
}

// A push that failed to start starts the pusher once more with the worktree and branch of its
// handoff; after the second failure the issue goes back with the push command, once.
func TestPushStartFailedGetsOneRetryThenQuestion(t *testing.T) {
	t.Parallel()
	const back = "return:reason_start_failed:exec: lighthouse: not found; cd " + pushWorktree + " && git push -u origin HEAD"
	t1 := time.Date(2026, 10, 31, 11, 5, 0, 0, time.UTC)
	t2 := time.Date(2026, 10, 31, 11, 10, 0, 0, time.UTC)
	returned := func(id int64, at string) Comment {
		return Comment{ID: id, Author: "lh-bot", CreatedAt: at, Body: "🤖 Teruggegeven\n\nstart mislukt"}
	}
	// given is a Returned that stands with its give-back done: the label is on the issue and the
	// board says To do (a needs_* label on Controller would get a todo).
	given := func(in *Input, at string) {
		item7(in).Comments = append(item7(in).Comments, returned(80, at))
		item7(in).Labels, in.Repos[0].Labels = []string{"needs_action"}, testLabels
		item7(in).Status = "To do"
	}
	tests := []struct {
		name   string
		mutate func(*Input)
		want   []string
	}{
		{"one failure retries", func(in *Input) { addRows(in, failedPush(9, "push:63", t1)) }, []string{"push::"}},
		{"two failures go back", func(in *Input) {
			addRows(in, failedPush(9, "push:63", t1), failedPush(10, "push:63", t2))
		}, []string{back}},
		{"a Returned after the second failure stands", func(in *Input) {
			addRows(in, failedPush(9, "push:63", t1), failedPush(10, "push:63", t2))
			given(in, "2026-10-31T11:11:00Z")
		}, []string{}},
		{"one failure without the pusher goes back", func(in *Input) {
			addRows(in, failedPush(9, "push:63", t1))
			in.Repos[0].WorkflowPush = false
		}, []string{"hands_question:reason_pusher_off:cd " + pushWorktree + " && git push -u origin HEAD"}},
		{"one failure on an unreadable handoff goes back", func(in *Input) {
			addRows(in, failedPush(9, "push:63", t1))
			item7(in).Comments[1].Body = "🤖 Handoff\nkapot"
		}, []string{"return:reason_start_failed:exec: lighthouse: not found"}},
		{"a Returned after one failure stands", func(in *Input) {
			addRows(in, failedPush(9, "push:63", t1))
			in.Repos[0].WorkflowPush = false
			given(in, "2026-10-31T11:06:00Z")
		}, []string{}},
		{"an older Returned does not count", func(in *Input) {
			addRows(in, failedPush(9, "push:63", t1), failedPush(10, "push:63", t2))
			item7(in).Comments = append(item7(in).Comments, returned(80, "2026-10-31T11:06:00Z"))
		}, []string{back}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := pushHandoff(t, "when: now")
			item7(&in).Comments[1].Rocket = true
			tt.mutate(&in)
			got := Decide(in)
			if s := summary(got); !reflect.DeepEqual(s, tt.want) {
				t.Fatalf("summary = %q, want %q", s, tt.want)
			}
			if len(got) == 1 && got[0].Kind == KindPush {
				want := Action{Kind: KindPush, Repo: "o/r", Issue: 7, Trigger: "push", TriggerKey: "push:63", Attempt: 2,
					Command: "push-workflows", Worktree: pushWorktree, Branch: "issue-7-bouw-de-keten", CommentID: 63, Language: "nl"}
				if !reflect.DeepEqual(got[0], want) {
					t.Errorf("got  %+v\nwant %+v", got[0], want)
				}
			}
		})
	}
}

// The second attempt of an answer `push` takes the worktree, the branch and the permitted SHA
// from the pusher's Vraag the answer replies to: the answer itself carries none of them. A later
// pusher Vraag, on another SHA, is not the one the user answered: the permit waives the review,
// so it must never move to a SHA the user did not see.
func TestPushAnswerRowRetryKeepsWorktreeAndPermit(t *testing.T) {
	t.Parallel()
	const laterSHA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	tests := []struct {
		name   string
		mutate func(*Input)
	}{
		{"the Vraag before the answer", func(*Input) {}},
		{"a later Vraag does not count", func(in *Input) {
			item7(in).Comments = append(item7(in).Comments, Comment{ID: 72, Author: "lh-bot", CreatedAt: "2026-10-31T11:40:00Z",
				Body: "🤖 Vraag\nsha: " + laterSHA + "\nworktree: /elders\nbranch: issue-7-ander\n\nRode stap: zizmor"})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := pushQuestion(t, "push")
			item7(&in).Comments[2].Rocket = true
			row := failedPush(9, "pushanswer:71", time.Date(2026, 10, 31, 11, 31, 0, 0, time.UTC))
			row.Trigger, row.Branch = "answer", ""
			addRows(&in, row)
			tt.mutate(&in)
			got := Decide(in)
			want := []Action{{Kind: KindPush, Repo: "o/r", Issue: 7, Trigger: "pushanswer", TriggerKey: "pushanswer:71",
				Attempt: 2, Command: "push-workflows", Worktree: pushWorktree, Branch: "issue-7-bouw-de-keten", CommentID: 71,
				PermitSHA: pushSHA, Language: "nl"}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

// Every reason_* heading has the label of the spec table; a reason added to headings.toml without
// a row here turns the test red, so its label is a decision. A dynamic key such as a
// cause+"_ceiling" that no heading names falls to needs_action.
func TestReturnLabelKeyTable(t *testing.T) {
	t.Parallel()
	want := map[string]string{
		"reason_needs_brainstorm": "needs_session", "reason_interactive": "needs_session",
		"reason_skill_missing": "needs_action", "reason_not_allowed": "needs_action", "reason_bad_handoff": "needs_action",
		"reason_state_lost": "needs_action", "reason_start_failed": "needs_action", "reason_own_work": "needs_action", "reason_handoff_outside": "needs_action",
		"reason_workplace_gone": "needs_action", "reason_pr_closed": "needs_action", "reason_pr_draft": "needs_action",
		"reason_pr_red": "needs_action", "reason_pr_red_ceiling": "needs_action", "reason_pr_conflict": "needs_action",
		"reason_pr_conflict_ceiling": "needs_action", "reason_pr_roborev": "needs_action", "reason_pr_order": "needs_action",
		"reason_pr_roborev_ceiling": "needs_action", "reason_merge_failed": "needs_action",
		"reason_merge_failed_ceiling": "needs_action", "reason_no_handoff": "needs_action", "reason_closecheck_open": "needs_action",
		"reason_park_marker_unreadable": "needs_action", "reason_sensitive_refs": "needs_action", "reason_post_failed": "needs_action", "reason_post_failed_unreadable": "needs_action",
		"reason_start_uncertain": "needs_action", "reason_permission": "needs_action", "reason_silent": "needs_action",
		"reason_silent_forge": "needs_action", "reason_unit_gone": "needs_action", "reason_unit_oom": "needs_action", "reason_timeout": "needs_action", "reason_pusher_off": "needs_action",
		"reason_pusher_answer_unknown": "needs_action", "reason_pusher_answer_moved": "needs_action", "reason_pusher_no_after": "needs_action", "reason_pusher_git_failed": "needs_action",
		"reason_pusher_node": "needs_action", "reason_pusher_silent": "needs_action",
		"reason_pusher_no_handoff": "needs_action", "reason_pusher_red": "needs_action", "reason_pusher_red_ceiling": "needs_action", "reason_repeat_handoff": "needs_action",
		"reason_answer_no_session": "needs_action", "reason_answer_no_run": "needs_action", "reason_pr_closed_unmerged": "needs_action", "reason_park_marker_gone": "needs_action", "reason_no_rule": "needs_action", "reason_investigate_wrote": "needs_action",
		"reason_answer_no_object": "needs_action", "reason_decision_no": "needs_action", "reason_decision_no_ceiling": "needs_action",
		"reason_ci_rerun_red": "needs_action", "reason_ci_rerun_red_ceiling": "needs_action", "reason_ci_rerun_ceiling": "needs_action", "reason_ci_rerun_failed": "needs_action",
		"reason_ci_rerun_stale": "needs_action", "reason_ci_rerun_judge": "needs_action", "reason_ci_rerun_ceilings": "needs_action", "reason_ci_rerun_fix_ceiling": "needs_action", "reason_ci_rerun_withheld": "needs_action",
	}
	var headings map[string]map[string]string
	if _, err := toml.DecodeFile(filepath.Join("..", "..", "pack", "core", "headings.toml"), &headings); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for key := range headings {
		if !strings.HasPrefix(key, "reason_") {
			continue
		}
		seen++
		label, ok := want[key]
		if !ok {
			t.Errorf("%s has no row in the label table", key)
			continue
		}
		if got := ReturnLabelKey(key, false); got != label {
			t.Errorf("ReturnLabelKey(%q, false) = %q, want %q", key, got, label)
		}
	}
	if seen != len(want) {
		t.Errorf("headings.toml has %d reason keys, the table %d", seen, len(want))
	}
	if got := ReturnLabelKey("reason_pr_red", true); got != "blocked_issue" {
		t.Errorf("ReturnLabelKey(reason_pr_red, blocked) = %q, want blocked_issue", got)
	}
	if got := ReturnLabelKey("", false); got != "needs_action" {
		t.Errorf("ReturnLabelKey(\"\", false) = %q, want needs_action", got)
	}
}

// Rule 13 with an active blocker hands the run back as blocked (label blocked_issue); a fix-pr
// close that started nothing for another cause (the item is On hold) is not.
func TestSettleUnstartedFixPRMarksBlocked(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{"fixpr-blocker": true, "fixpr-on-hold": false} {
		got := withoutNoteDone(Decide(loadInput(t, name)))
		if len(got) != 1 || got[0].Kind != KindReturn || got[0].Blocked != want {
			t.Errorf("%s: Decide = %+v, want one return with Blocked %v", name, got, want)
		}
	}
}

// needsAction marks item 7 of in with the needs_action label and gives the repo its label names.
func needsAction(in *Input) {
	item7(in).Labels, in.Repos[0].Labels = []string{"needs_action"}, testLabels
}

// A Controller issue with a needs_* label and no open run goes to To do and starts nothing, not
// even the start of a new issue or the fix-pr start of a red PR. Dropping the needs_* check in
// decideIssue gives the start back; dropping KindToDo gives no action.
func TestDecideNeedsLabelNoRunMovesToToDo(t *testing.T) {
	t.Parallel()
	for _, label := range []string{"needs_session", "needs_action"} {
		t.Run(label, func(t *testing.T) {
			in := loadInput(t, "new-issue-start")
			item7(&in).Labels, in.Repos[0].Labels = []string{label}, testLabels
			got := Decide(in)
			if len(got) != 1 || got[0].Kind != KindToDo || got[0].ItemID != "I7" || got[0].Issue != 7 || got[0].RunID != 0 ||
				got[0].Stop || got[0].End || got[0].Discard || got[0].Reason != "" {
				t.Fatalf("Decide = %+v, want one bare todo on item I7", got)
			}
		})
	}
}

// A needs_* label with a red PR and a closing run: the fix-pr start is not made. The label
// check before the fix-pr start in decideIssue is what turns this red (the start comes back).
func TestDecideNeedsLabelNoFixPRStart(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-red-pr")
	needsAction(&in)
	for _, a := range Decide(in) {
		if a.Kind == KindStart || a.Kind == KindToDo {
			t.Errorf("action %+v: a needs_action issue must not start a fix-pr", a)
		}
	}
}

// With an open run the run goes on: no todo, and the settle actions stay as they are. Emitting
// the todo before the run is looked at turns the first case red.
func TestDecideNeedsLabelOpenRunKeepsRunning(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "open-run-blocks-start")
	want := summary(Decide(in))
	needsAction(&in)
	if got := summary(Decide(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("with needs_action: %q, want the unlabelled %q", got, want)
	}
	for _, a := range Decide(in) {
		if a.Kind == KindToDo {
			t.Errorf("open run: got %+v, want no todo", a)
		}
	}
}

// A Handoff on a needs_* issue starts no run either.
func TestDecideNeedsLabelNoNewStart(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "handoff-start")
	if got := kinds(Decide(in)); !reflect.DeepEqual(got, []Kind{KindStart}) {
		t.Fatalf("unlabelled: %v, want a start (fixture premise)", got)
	}
	item7(&in).Labels, in.Repos[0].Labels = []string{"needs_session"}, testLabels
	if got := kinds(Decide(in)); !reflect.DeepEqual(got, []Kind{KindToDo}) {
		t.Errorf("needs_session: %v, want one todo and no start", got)
	}
}

// unparkInput is the fixture unpark (To do, own Geparkeerd last, blocker o/r#5 closed without a
// merged PR, no open run) with the label names of the repo.
func unparkInput(t *testing.T) Input {
	t.Helper()
	in := loadInput(t, "unpark")
	in.Repos[0].Labels = testLabels
	return in
}

// A To do item whose last protocol comment is the tick's own Geparkeerd and that has no active
// blocker is unparked: a blocker that closed, and a blocker in another repo that is still open
// but has a merged PR. Dropping the statusToDo branch in decideIssue turns every case red.
func TestDecideUnparksToDoWhenPredecessorGone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		blocker forge.Blocker
	}{
		{"closed in this repo", forge.Blocker{Repo: "o/r", Issue: 5, State: "CLOSED"}},
		{"merged PR in another repo", forge.Blocker{Repo: "x/y", Issue: 9, State: "OPEN", MergedPR: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := unparkInput(t)
			item7(&in).BlockedBy = []forge.Blocker{tc.blocker}
			got := Decide(in)
			if len(got) != 1 || got[0].Kind != KindUnpark || got[0].ItemID != "I7" || got[0].Issue != 7 {
				t.Fatalf("Decide = %+v, want one unpark of item I7", got)
			}
		})
	}
	in := unparkInput(t)
	item7(&in).BlockedBy = []forge.Blocker{{Repo: "x/y", Issue: 9, State: "OPEN"}}
	if got := Decide(in); len(got) != 0 {
		t.Errorf("blocker still active: Decide = %+v, want nothing", got)
	}
}

// The unblock lane may take blocked_issue off before the tick looks: the item is unparked all
// the same, and with the label still on as well.
func TestDecideUnparkWithoutLabel(t *testing.T) {
	t.Parallel()
	for _, labels := range [][]string{nil, {"blocked_issue"}} {
		in := unparkInput(t)
		item7(&in).Labels = labels
		if got := kinds(Decide(in)); !reflect.DeepEqual(got, []Kind{KindUnpark}) {
			t.Errorf("labels %q: Decide = %v, want one unpark", labels, got)
		}
	}
}

// A To do item a human holds with a needs_* or blocked_external label is never unparked: the
// todo of Task 4 would move it back, every tick. Dropping heldByHuman in unparkToDo turns this red.
func TestDecideUnparkSkipsNeedsLabel(t *testing.T) {
	t.Parallel()
	for _, label := range []string{"needs_session", "needs_action", "blocked_external"} {
		in := unparkInput(t)
		item7(&in).Labels = []string{"blocked_issue", label}
		if got := Decide(in); len(got) != 0 {
			t.Errorf("%s: Decide = %+v, want nothing", label, got)
		}
	}
}

// A To do item without the tick's own Geparkeerd as last protocol comment is left alone, also
// when its blocker is closed: a human's To do item, a Geparkeerd of another author, and an
// issue a human picked up interactively (a Started of a session no run knows). The last one
// shows that neither orphan nor repair runs for a To do item without an open run: orphan would
// hand it back with reason_state_lost.
func TestDecideToDoWithoutOwnParkedUntouched(t *testing.T) {
	t.Parallel()
	started := "🤖 Gestart\nsession: 99999999-2222-4333-8444-555555555555\nworktree: /home/u/r/.claude/worktrees/issue-7-x\n" +
		"command: /lighthouse-start-issue 7\nstart: 2026-10-31T11:40:00Z\nbranch: issue-7-x\nrunner: forge\n"
	for _, tc := range []struct {
		name   string
		mutate func(it *Item)
	}{
		{"no Geparkeerd", func(it *Item) { it.Comments = it.Comments[:2] }},
		{"Geparkeerd of another author", func(it *Item) { it.Comments[2].Author = "owner" }},
		{"foreign Started after the Geparkeerd", func(it *Item) {
			it.Comments = append(it.Comments, Comment{ID: 65, Author: "owner", Body: started, CreatedAt: "2026-10-31T11:40:00Z"})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := unparkInput(t)
			tc.mutate(item7(&in))
			if got := Decide(in); len(got) != 0 {
				t.Errorf("Decide = %+v, want nothing", got)
			}
			// The same item in Controller is not left alone: the case is not vacuous.
			item7(&in).Status = statusController
			if got := Decide(in); len(got) == 0 {
				t.Errorf("in Controller: Decide = [], want an action (fixture premise)")
			}
		})
	}
}

// The On hold remnant: an issue the old tick parked on On hold is still unparked to Controller,
// although no code sets On hold any more.
func TestDecideOnHoldRemnantStillUnparks(t *testing.T) {
	t.Parallel()
	in := unparkInput(t)
	item7(&in).Status = statusOnHold
	if got := kinds(Decide(in)); !reflect.DeepEqual(got, []Kind{KindUnpark}) {
		t.Errorf("Decide = %v, want one unpark", got)
	}
}

// Round 2: the first Herstel resumed run 5 (row 7, trigger answer, key repair:71), which closed as
// handoff with a new Handoff in comment 80; the pusher's second Herstel (comment 91) answers that
// one. handoffRunBefore goes through push:80 to the resumed row, not to run 5, and the resume
// carries the same session under repair:91.
func TestRepairRoundTwoResumesResumedRow(t *testing.T) {
	t.Parallel()
	in := repairInput(t)
	resumed := runs.Row{ID: 7, Issue: 7, SessionID: pushSession, Mode: modeResume, Trigger: triggerAnswer,
		TriggerKey: "repair:71", Attempt: 1, Command: "/lighthouse-start-issue 7", Branch: "issue-7-bouw-de-keten",
		StartedAt: onDay(11, 10), Outcome: runs.Handoff}
	push2 := closedPushRow(8, 80, onDay(11, 21), runs.Handoff, "")
	second := repairPost("lh-bot")
	second.ID, second.CreatedAt = 91, "2026-10-31T11:30:00Z"
	item7(&in).Comments = append(item7(&in).Comments,
		Comment{ID: 80, Author: "lh-bot", CreatedAt: "2026-10-31T11:20:00Z", Rocket: true,
			Body: "🤖 Handoff\nissue: #7\nworktree: " + pushWorktree + "\nbranch: issue-7-bouw-de-keten\nnext: push-workflows\nwhen: now"},
		second)
	in.Repos[0].History = append(in.Repos[0].History, resumed, push2)
	run, ok := issueCtxOf(in).handoffRunBefore(onDay(11, 30))
	if !ok || run.ID != 7 {
		t.Fatalf("handoffRunBefore = %+v, %v; want the resumed row 7", run, ok)
	}
	got := startsOrReturns(Decide(in))
	if len(got) != 1 {
		t.Fatalf("actions %+v, want one resume", got)
	}
	a := got[0]
	if a.Kind != KindResume || a.Trigger != "repair" || a.TriggerKey != "repair:91" || a.Attempt != 1 || a.SessionID != pushSession || a.CommentID != 91 {
		t.Errorf("action %+v, want a first resume of the same session under repair:91", a)
	}
}

// returnedComment is a Returned comment of the bot at the given id, after the comments of the
// answer fixtures.
func returnedComment(id int64, at string) Comment {
	return Comment{ID: id, Author: "lh-bot", CreatedAt: at, Body: "🤖 Teruggegeven\nreason: x"}
}

// An answered Question whose session no run of this issue has goes back once: the Teruggegeven
// is the next last turn, so the second tick does nothing.
func TestDecideAnswerNoRun(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "answer-question-unknown-session")
	want := []string{"return:reason_answer_no_run:99999999-8888-4777-8666-555555555555"}
	if got := summary(Decide(in)); !reflect.DeepEqual(got, want) {
		t.Fatalf("first tick = %q, want %q", got, want)
	}
	item7(&in).Comments = append(item7(&in).Comments, returnedComment(65, "2026-10-31T11:40:00Z"))
	item7(&in).Labels, in.Repos[0].Labels, item7(&in).Status = []string{"needs_action"}, testLabels, "To do"
	if got := summary(Decide(in)); len(got) != 0 {
		t.Errorf("second tick = %q, want nothing", got)
	}
}

// An answered Question with neither a session nor a sha goes back once.
func TestDecideAnswerNoSession(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "answer-question-without-session")
	want := []string{"return:reason_answer_no_session:"}
	if got := summary(Decide(in)); !reflect.DeepEqual(got, want) {
		t.Fatalf("first tick = %q, want %q", got, want)
	}
	item7(&in).Comments = append(item7(&in).Comments, returnedComment(65, "2026-10-31T11:40:00Z"))
	item7(&in).Labels, in.Repos[0].Labels, item7(&in).Status = []string{"needs_action"}, testLabels, "To do"
	if got := summary(Decide(in)); len(got) != 0 {
		t.Errorf("second tick = %q, want nothing", got)
	}
}

// An end handoff (/lighthouse-close-issue) whose PR closed without a merge from the handoff on
// goes back; an open PR keeps waiting and a merged one whose close check ran is idle.
func TestDecideEndHandoffClosedPRWithoutMerge(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(*forge.PR)
		want   []string
	}{
		{"closed without merge", func(pr *forge.PR) { pr.State, pr.MergedAt = "CLOSED", time.Time{} },
			[]string{"return:reason_pr_closed_unmerged:12"}},
		{"open", func(pr *forge.PR) { pr.State, pr.MergedAt, pr.ClosedAt = "OPEN", time.Time{}, time.Time{} }, []string{}},
		// Merged, and its close check (closecheck:12) ran: nothing waits, so the idle net counts it.
		{"merged", func(*forge.PR) {}, []string{"idle::"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := loadInput(t, "handoff-end-pr-merged-after")
			tc.mutate(&item7(&in).PRs[0])
			if got := summary(Decide(in)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// One closed PR gives one Returned per tick. With the end handoff's run still open, its close
// (rule 11, reason_pr_closed) already gives the issue back; next must not add handoff's
// reason_pr_closed_unmerged for the same PR on top of it.
func TestDecideEndHandoffOpenRunClosedPRReturnsOnce(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		push bool
		want []string
	}{
		{"session run", false, []string{"return:reason_pr_closed:"}},
		{"push row", true, []string{"return:reason_pr_closed:"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := loadInput(t, "handoff-end-pr-merged-after")
			pr := &item7(&in).PRs[0]
			pr.State, pr.MergedAt = "CLOSED", time.Time{}
			row := row5(&in)
			row.Open, row.Outcome = true, ""
			if tc.push {
				// A pushed row owns the PR (fix-pr route): its closed PR settles it like rule 11.
				row.Command, row.SessionID, row.PushedSHA = cmdPush, "", pr.HeadSHA
			}
			if got := summary(Decide(in)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// Why the code did nothing before: usageResume walks RepoInput.Markers, so a closed parked row
// whose marker is gone never enters its loop, and no other rule reads such a row: the issue
// stayed in Controller without a run for ever. A marker, an unreadable marker file or a node
// whose markers could not be read this tick is not a gone marker: those keep waiting.
func TestDecideUsageParkMarkerGone(t *testing.T) {
	t.Parallel()
	const session = "s1"
	tests := []struct {
		name   string
		mutate func(*RepoInput)
		want   []string
	}{
		{"marker gone", func(r *RepoInput) { r.Markers = nil }, []string{"return:reason_park_marker_gone:" + session}},
		{"marker present resumes", func(r *RepoInput) {}, []string{"resume::"}},
		{"marker not due waits", func(r *RepoInput) { r.Markers[0].ResetAt = "2026-10-31T13:00:00Z" }, []string{}},
		{"marker file unreadable", func(r *RepoInput) { r.Markers, r.Unreadable = nil, []string{session} }, []string{}},
		{"markers incomplete", func(r *RepoInput) { r.Markers, r.MarkersIncomplete = nil, true }, []string{}},
		{"marker of another session", func(r *RepoInput) { r.Markers[0].SessionID = "other" },
			[]string{"return:reason_park_marker_gone:" + session}},
		{"open run", func(r *RepoInput) { r.Markers, r.History[0].Open = nil, true }, []string{}},
		// No rule moves a run that ended as a handoff without one: the idle mark of #545.
		{"closed other outcome", func(r *RepoInput) { r.Markers, r.History[0].Outcome = nil, runs.Handoff }, []string{"idle::"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := loadInput(t, "usage-resume")
			tt.mutate(&in.Repos[0])
			if got := summary(Decide(in)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Decide = %q, want %q", got, tt.want)
			}
		})
	}
}

// A resumed run keeps the cause of the run it continues: the resume of a fix-pr run parked on the
// usage limit must still say why the run was started.
func TestDecideUsageResumeKeepsCause(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "usage-resume")
	in.Repos[0].History[0].Cause = "reason_pr_conflict"
	var resume []Action
	for _, a := range Decide(in) {
		if a.Kind == KindResume {
			resume = append(resume, a)
		}
	}
	if len(resume) != 1 || resume[0].Cause != "reason_pr_conflict" {
		t.Errorf("resume = %+v, want one resume with Cause reason_pr_conflict", resume)
	}
}

// pushedInput is the base of the tests of a manual push (spec §4): the pusher's Vraag 70 is the
// last turn, nobody answered it, push row 9 of the handoff in comment 63 closed on it as a
// question, and Prepare found origin holding the Vraag's sha (PushedQuestion 70).
func pushedInput(t *testing.T) Input {
	t.Helper()
	in := pushQuestion(t, "")
	item7(&in).Comments = item7(&in).Comments[:2]
	in.Repos[0].History = append(in.Repos[0].History, closedPushRow(9, 63, onDay(11, 5), runs.Question, ""))
	item7(&in).PushedQuestion = 70
	return in
}

// hasPushedKey reports whether an action of got carries a pushed:<id> trigger key.
func hasPushedKey(got []Action) bool {
	return slices.ContainsFunc(got, func(a Action) bool { return strings.HasPrefix(a.TriggerKey, "pushed:") })
}

// A Vraag whose sha origin holds starts the pusher once under pushed:<id>, with the worktree and
// branch of the Vraag and without a permit: the tick never gives the permission a human answer
// gives. Without PushedQuestion the same issue starts nothing.
func TestPushedQuestionStartsPusherWithoutPermit(t *testing.T) {
	t.Parallel()
	got := Decide(pushedInput(t))
	want := []Action{{Kind: KindPush, Repo: "o/r", Issue: 7, Trigger: "pushed", TriggerKey: "pushed:70", Attempt: 1,
		Command: "push-workflows", Worktree: pushWorktree, Branch: "issue-7-bouw-de-keten", CommentID: 70, Language: "nl"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	in := pushedInput(t)
	item7(&in).PushedQuestion = 0
	if got := Decide(in); hasPushedKey(got) || slices.ContainsFunc(got, func(a Action) bool { return a.Kind == KindPush }) {
		t.Errorf("without PushedQuestion: %+v, want no push", got)
	}
}

// The start holds only for the open Vraag origin holds: a spent key (no loop), an answer of a
// human after the Vraag, an open run, the pusher off, a later turn or another Vraag start nothing.
func TestPushedNothingWhen(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(*Input)
	}{
		{"key spent", func(in *Input) {
			in.Repos[0].History = append(in.Repos[0].History, runs.Row{ID: 10, Issue: 7, Trigger: "answer",
				TriggerKey: "pushed:70", Attempt: 1, Command: cmdPush, StartedAt: onDay(11, 20), Outcome: runs.Handoff})
		}},
		{"answer of a human after the Vraag", func(in *Input) {
			item7(in).Comments = append(item7(in).Comments,
				Comment{ID: 71, Author: "owner", CreatedAt: "2026-10-31T11:30:00Z", Body: "even wachten"})
		}},
		{"open run", func(in *Input) {
			in.Repos[0].History = append(in.Repos[0].History, runs.Row{ID: 10, Issue: 7, SessionID: "s2", Mode: modeStart,
				Trigger: triggerHandoff, TriggerKey: "handoff:99", Attempt: 1, Command: "/lighthouse-start-issue 7",
				StartedAt: onDay(11, 40), Open: true})
		}},
		// settle closes this push row in the same tick (its PR merged), so next still runs and sees
		// it open in the history.
		{"run that settle closes in this tick", func(in *Input) {
			row := closedPushRow(10, 63, onDay(11, 40), "", pushSHA)
			row.Open = true
			in.Repos[0].History = append(in.Repos[0].History, row)
			addPR(in, forge.PR{Number: 12, State: "MERGED", HeadRef: "issue-7-bouw-de-keten", MergedAt: onDay(11, 50)})
		}},
		{"workflow push off", func(in *Input) { in.Repos[0].WorkflowPush = false }},
		{"Vraag not the last turn", func(in *Input) {
			item7(in).Comments = append(item7(in).Comments,
				Comment{ID: 72, Author: "lh-bot", CreatedAt: "2026-10-31T11:40:00Z", Body: "🤖 Teruggegeven\nreason: x"})
		}},
		{"another Vraag", func(in *Input) { item7(in).PushedQuestion = 69 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := pushedInput(t)
			tt.mutate(&in)
			if got := Decide(in); hasPushedKey(got) {
				t.Errorf("got %+v, want no pushed: start", got)
			}
		})
	}
}

// eventTime is an RFC 3339 time of the fixtures, for the EventAt of an action.
func eventTime(t *testing.T, s string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// The close of a run on its Vraag carries that Vraag: its id as EventRef and its created_at as
// EventAt, so apply can store the question event. Red when settle drops either.
func TestDecideQuestionCloseCarriesQuestionComment(t *testing.T) {
	t.Parallel()
	got := Decide(loadInput(t, "settle-question"))
	if len(got) != 1 || got[0].Kind != KindClose || got[0].Outcome != runs.Question {
		t.Fatalf("got %+v, want one question close", got)
	}
	if got[0].EventRef != "63" || !got[0].EventAt.Equal(eventTime(t, "2026-10-31T11:00:00Z")) {
		t.Errorf("EventRef, EventAt = %q, %v; want 63, the Vraag's created_at", got[0].EventRef, got[0].EventAt)
	}
}

// A resume on an answer:<id> and a push on a pushanswer:<id> carry the id of the Vraag they
// answer as EventRef and the answer's created_at as EventAt; CommentID stays the answer.
func TestDecideAnswerCarriesEventFields(t *testing.T) {
	t.Parallel()
	got := Decide(loadInput(t, "answer-resume"))
	if len(got) != 1 || got[0].Kind != KindResume {
		t.Fatalf("got %+v, want one resume", got)
	}
	if a := got[0]; a.EventRef != "63" || a.CommentID != 65 || !a.EventAt.Equal(eventTime(t, "2026-10-31T11:30:00Z")) {
		t.Errorf("resume EventRef, CommentID, EventAt = %q, %d, %v; want 63, 65, the answer's created_at", a.EventRef, a.CommentID, a.EventAt)
	}
	got = Decide(pushQuestion(t, "push"))
	if len(got) != 1 || got[0].Kind != KindPush {
		t.Fatalf("got %+v, want one push", got)
	}
	if a := got[0]; a.EventRef != "70" || a.CommentID != 71 || !a.EventAt.Equal(eventTime(t, "2026-10-31T11:30:00Z")) {
		t.Errorf("push EventRef, CommentID, EventAt = %q, %d, %v; want 70, 71, the answer's created_at", a.EventRef, a.CommentID, a.EventAt)
	}
}

// A recovery answer to a pusher Vraag answers a human question too: the push_recover carries it.
func TestDecideAnswerToPusherQuestionCarriesEventFields(t *testing.T) {
	t.Parallel()
	in := pushQuestion(t, "gepushed")
	withAfter(&in)
	got := Decide(in)
	if len(got) != 1 || got[0].Kind != KindPushRecover {
		t.Fatalf("got %+v, want one push_recover", got)
	}
	if a := got[0]; a.EventRef != "70" || !a.EventAt.Equal(eventTime(t, "2026-10-31T11:30:00Z")) {
		t.Errorf("EventRef, EventAt = %q, %v; want 70, the answer's created_at", a.EventRef, a.EventAt)
	}
}

// A repair resume answers no human: it carries no event fields.
func TestDecideRepairCarriesNoEventRef(t *testing.T) {
	t.Parallel()
	for _, a := range Decide(repairInput(t)) {
		if a.EventRef != "" || !a.EventAt.IsZero() {
			t.Errorf("action %+v carries event fields, want none for a repair", a)
		}
	}
}

// noteDones keeps the note_done actions of got.
func noteDones(got []Action) []Action {
	var out []Action
	for _, a := range got {
		if a.Kind == KindNoteDone {
			out = append(out, a)
		}
	}
	return out
}

// withoutNoteDone drops the note_done actions of got, for a test of what else a tick decides.
func withoutNoteDone(got []Action) []Action {
	out := []Action{}
	for _, a := range got {
		if a.Kind != KindNoteDone {
			out = append(out, a)
		}
	}
	return out
}

// An open agent run whose session is Done gets one note_done, also on the tick that closes it on
// its Done comment: that tick is the first that sees Done (spec, Done). One without the Done
// stand and one with work after its Stop get none.
func TestDecideNoteDoneForOpenDoneRun(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(*Input)
		want   int
	}{
		{"done, PR pending", func(*Input) {}, 1},
		{"no done stand", func(in *Input) { in.Repos[0].Stands = nil }, 0},
		{"work after the stop", func(in *Input) {
			st := in.Repos[0].Runs[5]
			st.Transcript.Background = 1
			in.Repos[0].Runs[5] = st
		}, 0},
		{"closes on its Done comment", func(in *Input) {
			item7(in).Comments = append(item7(in).Comments, Comment{ID: 90, Author: "lh-bot", CreatedAt: "2026-10-31T11:50:00Z",
				Body: "🤖 Klaar\n\n<sub>session 11111111-2222-4333-8444-555555555555</sub>"})
		}, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := loadInput(t, "done-pr-pending")
			tt.mutate(&in)
			got := noteDones(Decide(in))
			if len(got) != tt.want {
				t.Fatalf("note_done = %+v, want %d", got, tt.want)
			}
			if tt.want == 1 && (got[0].RunID != 5 || got[0].Repo != "o/r" || got[0].Issue != 7) {
				t.Errorf("note_done = %+v, want run 5 of o/r#7", got[0])
			}
		})
	}
}

// A pushed:<id> row is a push row like push:<id>: a failed start gets its second attempt from the
// Vraag (pushAgain), not a reason_start_failed, and still without a permit; a Herstel round after
// it counts toward maxRepairRuns (repairRounds), and the Herstel finds the run that wrote the
// handoff through it (handoffRunBefore).
func TestPushedKeysKnownEverywhere(t *testing.T) {
	t.Parallel()
	t.Run("second attempt", func(t *testing.T) {
		in := pushedInput(t)
		item7(&in).PushedQuestion = 0 // the last row is the failed start, so Prepare reads nothing
		item7(&in).Comments[1].Rocket = true
		row := failedPush(10, "pushed:70", onDay(11, 31))
		row.Trigger = "answer"
		in.Repos[0].History = append(in.Repos[0].History, row)
		got := Decide(in)
		want := []Action{{Kind: KindPush, Repo: "o/r", Issue: 7, Trigger: "pushed", TriggerKey: "pushed:70", Attempt: 2,
			Command: "push-workflows", Worktree: pushWorktree, Branch: "issue-7-bouw-de-keten", CommentID: 70, Language: "nl"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got  %+v\nwant %+v", got, want)
		}
	})
	t.Run("repair rounds", func(t *testing.T) {
		in := repairInput(t)
		pushed := closedPushRow(3, 70, onDay(10, 50), runs.Handoff, "")
		pushed.TriggerKey = "pushed:70"
		addRows(&in, closedPushRow(1, 50, onDay(10, 10), runs.Handoff, ""), pushed)
		want := []string{"return:reason_pusher_red_ceiling:" + pushCommand(pushWorktree)}
		if s := summary(startsOrReturns(Decide(in))); !reflect.DeepEqual(s, want) {
			t.Errorf("summary = %q, want %q", s, want)
		}
	})
	t.Run("handoff run", func(t *testing.T) {
		in := repairInput(t)
		cs := item7(&in).Comments
		question := Comment{ID: 70, Author: "lh-bot", CreatedAt: "2026-10-31T11:02:00Z",
			Body: "🤖 Vraag\nsha: " + pushSHA + "\nworktree: " + pushWorktree + "\nbranch: issue-7-bouw-de-keten\n\nRode stap: zizmor"}
		item7(&in).Comments = append(cs[:len(cs)-1:len(cs)-1], question, cs[len(cs)-1])
		h := in.Repos[0].History
		h[len(h)-1].TriggerKey = "pushed:70"
		if s := summary(startsOrReturns(Decide(in))); !reflect.DeepEqual(s, []string{"resume::"}) {
			t.Errorf("summary = %q, want the resume of the handoff run", s)
		}
	})
}

// A push row runs no session: an open push-workflows or merge: row never gets a note_done.
func TestDecideNoNoteDoneForPushRow(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"push:63", "merge:12:abc123"} {
		in := pushRow(t, "", time.Minute)
		row5(&in).TriggerKey = key
		if got := noteDones(Decide(in)); len(got) != 0 {
			t.Errorf("%s: note_done = %+v, want none for a push row", key, got)
		}
	}
}

// heldByHuman looks at needs_session, needs_action and blocked_external; blocked_issue alone is the
// tick's own label and no human holds it.
func TestHeldByHuman(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		labels []string
		want   bool
	}{
		{[]string{"needs_session"}, true},
		{[]string{"needs_action"}, true},
		{[]string{"blocked_external"}, true},
		{[]string{"blocked_issue"}, false},
		{nil, false},
	} {
		if got := heldByHuman(tt.labels, testLabels); got != tt.want {
			t.Errorf("heldByHuman(%v) = %v, want %v", tt.labels, got, tt.want)
		}
	}
}

// "geef terug" is the letter b or the text of option b, in any case and with any whitespace;
// everything else is "done".
func TestIsGiveBack(t *testing.T) {
	t.Parallel()
	for answer, want := range map[string]bool{
		"b": true, " B ": true, "geef terug": true, "  GEEF \n Terug ": true,
		"a": false, "gedaan": false, "": false, "bb": false, "geef terug, maar": false, "ja, b": false,
	} {
		if got := isGiveBack(answer, "geef terug"); got != want {
			t.Errorf("isGiveBack(%q) = %v, want %v", answer, got, want)
		}
	}
}

// The answer "done" to a hands Question whose Handoff skill is still missing judges the Handoff
// again: the Question comes back with the same restart and nothing starts, so the answer cannot
// run what Judge refuses. A restart that is no trigger key (a free command) carries nothing out.
func TestDecideAnswerControllerRestartIsJudgedAgain(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "answer-controller-restart-handoff")
	delete(in.Repos[0].Installed, "lighthouse-fix-pr")
	want := []string{"hands_question:reason_skill_missing:lighthouse-fix-pr"}
	if got := summary(Decide(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("skill still missing = %q, want %q", got, want)
	}
	in = loadInput(t, "answer-controller-restart-handoff")
	item7(&in).Comments[2].Body = strings.Replace(item7(&in).Comments[2].Body, "handoff:63", "/lighthouse-close-issue 7", 1)
	want = []string{"return:reason_answer_no_session:"}
	if got := summary(Decide(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("free command as restart = %q, want %q", got, want)
	}
}

// handsAnswered appends a hands Question of the controller (no session, the given reason and
// restart) as comment 80 and the answer as comment 81 to in.
func handsAnswered(in *Input, reason, restart, answer string) {
	body := "🤖 Vraag\nneed: do\nreason: " + reason + "\nrestart: " + restart +
		"\n\n**Vraag 1.** Gedaan?\n\n- a: gedaan\n- b: geef terug"
	item7(in).Comments = append(item7(in).Comments,
		Comment{ID: 80, Author: "lh-bot", CreatedAt: "2026-10-31T12:10:00Z", Body: body},
		Comment{ID: 81, Author: "owner", CreatedAt: "2026-10-31T12:20:00Z", Body: answer})
	in.Now = time.Date(2026, 10, 31, 12, 30, 0, 0, time.UTC)
}

func withoutRocket(got []Action) []Action {
	return slices.DeleteFunc(got, func(a Action) bool { return a.Kind == KindRocket })
}

func onePush(t *testing.T, in Input) Action {
	t.Helper()
	got := withoutRocket(Decide(in))
	if len(got) != 1 || got[0].Kind != KindPush {
		t.Fatalf("actions %+v, want one push", got)
	}
	return got[0]
}

// "done" to a hands Question of a push Handoff plans the push under the Handoff's own push key,
// never answer:<id>, which the pusher cannot read a target from. The pusher is on by now.
func TestDecideAnswerControllerHandoffPush(t *testing.T) {
	t.Parallel()
	in := pushHandoff(t, "when: now")
	handsAnswered(&in, "reason_pusher_off", "handoff:63", "gedaan")
	a := onePush(t, in)
	if a.TriggerKey != "push:63" || a.Trigger != triggerPush || a.Attempt != 1 || a.Worktree != pushWorktree || a.CommentID != 63 {
		t.Errorf("action %+v, want attempt 1 of push:63 on the Handoff's worktree", a)
	}
	// The pusher still off: the Question comes back with the same restart.
	in.Repos[0].WorkflowPush = false
	if got := Decide(in); len(got) != 1 || got[0].Kind != KindHandsQuestion || got[0].Restart != "handoff:63" {
		t.Errorf("pusher off: %+v, want the hands Question again", got)
	}
}

// "done" to a hands Question of the merge pusher plans the merge push from the PR on the issue:
// no run row claimed the key before the Question.
func TestDecideAnswerControllerMerge(t *testing.T) {
	t.Parallel()
	in := pushHandoff(t, "when: now")
	addPR(&in, forge.PR{Number: 12, HeadSHA: "abc123", HeadRef: "issue-7-bouw-de-keten", State: "OPEN"})
	handsAnswered(&in, "reason_pusher_off", "merge:12:abc123", "gedaan")
	a := onePush(t, in)
	if a.TriggerKey != "merge:12:abc123" || a.PR != 12 || a.HeadSHA != "abc123" || a.Branch != "issue-7-bouw-de-keten" || a.Attempt != 1 {
		t.Errorf("action %+v, want attempt 1 of the merge push of PR 12", a)
	}
	// The head moved on: nothing of that key exists any more.
	pr12 := &item7(&in).PRs[0]
	pr12.HeadSHA = "def456"
	if got := summary(Decide(in)); !reflect.DeepEqual(got, []string{"return:reason_answer_no_run:merge:12:abc123"}) {
		t.Errorf("moved head = %q, want reason_answer_no_run", got)
	}
}

// "done" after a push row that failed to start is the next attempt of the same key, for a push
// of a Handoff and for a pushanswer row; a row that started from the answer on is not planned
// again.
func TestDecideAnswerControllerPushRow(t *testing.T) {
	t.Parallel()
	failed := func(key string) runs.Row {
		return runs.Row{ID: 9, Issue: 7, Mode: modeStart, Trigger: strings.SplitN(key, ":", 2)[0], TriggerKey: key,
			Attempt: 1, Command: cmdPush, StartedAt: time.Date(2026, 10, 31, 12, 5, 0, 0, time.UTC), Outcome: runs.StartFailed}
	}
	in := pushHandoff(t, "when: now")
	in.Repos[0].History = append(in.Repos[0].History, failed("push:63"))
	handsAnswered(&in, "reason_pusher_off", "push:63", "gedaan")
	if a := onePush(t, in); a.TriggerKey != "push:63" || a.Attempt != 2 {
		t.Errorf("push row: %+v, want attempt 2 of push:63", a)
	}
	later := failed("push:63")
	later.StartedAt, later.Outcome = time.Date(2026, 10, 31, 12, 25, 0, 0, time.UTC), runs.Handoff
	in.Repos[0].History[len(in.Repos[0].History)-1] = later
	if got := Decide(in); slices.ContainsFunc(got, func(a Action) bool { return a.Kind == KindPush }) {
		t.Errorf("row started from the answer on: %+v, want no push", got)
	}

	in = pushQuestion(t, "push")
	in.Repos[0].History = append(in.Repos[0].History, failed("pushanswer:71"))
	handsAnswered(&in, "reason_pusher_off", "pushanswer:71", "gedaan")
	a := onePush(t, in)
	if a.TriggerKey != "pushanswer:71" || a.Attempt != 2 || a.PermitSHA != pushSHA {
		t.Errorf("pushanswer row: %+v, want attempt 2 of pushanswer:71 with the permit", a)
	}
}

// "done" to a hands Question of a claimed action without a Handoff (own work) starts the row's
// command again, judged again, under answer:<id>; a second attempt of that start keeps the
// Handoff's comment and skip key.
func TestDecideAnswerControllerOwnWorkAndSecondAttempt(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "answer-controller-restart-handoff")
	item7(&in).Comments = item7(&in).Comments[:2]
	handsAnswered(&in, "reason_own_work", "start:7", "gedaan")
	got := Decide(in)
	if len(got) != 1 || got[0].Kind != KindStart || got[0].TriggerKey != "answer:81" || got[0].Command != "/lighthouse-start-issue 7" {
		t.Fatalf("own work: %+v, want a start of the row's command under answer:81", got)
	}
	in = loadInput(t, "answer-controller-restart-handoff")
	in.Repos[0].History = append(in.Repos[0].History, runs.Row{ID: 9, Issue: 7, Mode: modeStart, Trigger: triggerHandoff,
		TriggerKey: "answer:65", Attempt: 1, Command: "/lighthouse-fix-pr 12", Branch: "issue-7-bouw-de-keten",
		StartedAt: time.Date(2026, 10, 31, 11, 40, 0, 0, time.UTC), Outcome: runs.StartFailed})
	got = withoutRocket(Decide(in))
	if len(got) != 1 || got[0].Attempt != 2 || got[0].CommentID != 63 || got[0].TriggerKey != "answer:65" {
		t.Errorf("second attempt: %+v, want attempt 2 with comment 63", got)
	}
}

// Fails when pushCommand pastes the worktree into the shell line unquoted: a path with a space,
// a backslash or a quote then runs as another command.
func TestPushCommandQuotesTheWorktree(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), stubbin.HostileName())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSuffix(pushCommand(dir), " && git push -u origin HEAD") + ` && basename "$PWD"`
	out, err := exec.Command("bash", "-c", line).Output()
	if err != nil {
		t.Fatalf("%q: %v", line, err)
	}
	if got := strings.TrimSpace(string(out)); got != stubbin.HostileName() {
		t.Errorf("cd landed in %q, want %q", got, stubbin.HostileName())
	}
}

// shellWord keeps a backslash and a double quote intact. The name is spelled out here and is not
// stubbin.HostileName(), which has neither on Windows, so this holds on every OS and needs no
// file system.
func TestShellWordHostileRoundTrip(t *testing.T) {
	t.Parallel()
	name := `lh link\x "q" it's`
	out, err := exec.Command("bash", "-c", "printf %s "+shellWord(name)).Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out); got != name {
		t.Errorf("shellWord round trip = %q, want %q", got, name)
	}
}

// Red when lastTurn stops skipping KindDecision: a Decision then hides the Question it answers.
func TestLastTurnSkipsDecision(t *testing.T) {
	t.Parallel()
	q := parsed{Header: protocol.Header{Kind: protocol.KindQuestion}}
	hs := []parsed{q, {Header: protocol.Header{Kind: protocol.KindDecision}}}
	if got := lastTurn(hs); got == nil || got.Header.Kind != protocol.KindQuestion {
		t.Errorf("lastTurn = %+v, want the Question", got)
	}
}

// Red when lastProtocol stops skipping KindDecision: a Decision then hides the Returned.
func TestLastProtocolSkipsDecision(t *testing.T) {
	t.Parallel()
	hs := []parsed{{Header: protocol.Header{Kind: protocol.KindReturned}}, {Header: protocol.Header{Kind: protocol.KindDecision}}}
	if got := lastProtocol(hs); got == nil || got.Header.Kind != protocol.KindReturned {
		t.Errorf("lastProtocol = %+v, want the Returned", got)
	}
}

// decisionPostFailedInput is run 5's push handoff in comment 63, and push row 6 for it closed as
// returned with the pusher's reason after a 🤖 Decision it could not post; returnedBody is the
// pusher's 🤖 Returned for that, "" when that post failed too.
func decisionPostFailedInput(t *testing.T, returnedBody string) Input {
	t.Helper()
	in := loadInput(t, "settle-green-pr-done")
	item7(&in).PRs = nil
	in.Repos[0].Stands = nil
	in.Repos[0].WorkflowPush, in.Repos[0].PushTimeout = true, 30*time.Minute
	r := row5(&in)
	r.Open, r.Outcome = false, runs.Handoff
	item7(&in).Comments = append(item7(&in).Comments,
		Comment{ID: 63, Author: "lh-bot", CreatedAt: "2026-10-31T11:00:00Z", Rocket: true,
			Body: "🤖 Handoff\nissue: #7\nworktree: " + pushWorktree + "\nbranch: issue-7-bouw-de-keten\nnext: push-workflows\nwhen: now"})
	if returnedBody != "" {
		item7(&in).Comments = append(item7(&in).Comments,
			Comment{ID: 64, Author: "lh-bot", CreatedAt: "2026-10-31T11:05:00Z", Body: returnedBody})
	}
	row := closedPushRow(6, 63, onDay(11, 1), runs.Returned, "")
	row.Reason = "decision post failed"
	in.Repos[0].History = append(in.Repos[0].History, row)
	return in
}

// After a 🤖 Decision the pusher could not post, its 🤖 Returned gives the issue back on the next
// tick; without it (that post failed too) the push handoff is not run again and only the idle net
// gives the issue back. Fails when finishReturn stops taking the pusher's Returned of the step
// decision, or when a closed push row with this reason makes tick start the pusher again.
func TestDecisionPostFailedHandsBack(t *testing.T) {
	t.Parallel()
	body := "🤖 " + protocol.Heading("kind_returned", "nl") + "\nreason: " + protocol.Heading("reason_pusher_red", "nl") +
		": decision\nworktree: " + pushWorktree + "\nbranch: issue-7-bouw-de-keten\nstep: decision"
	got := Decide(decisionPostFailedInput(t, body))
	if a := startsOrReturns(got); len(a) != 1 || a[0].Kind != KindFinishReturn {
		t.Errorf("actions %q, want one finish_return", summary(got))
	}
	if s := summary(Decide(decisionPostFailedInput(t, ""))); !reflect.DeepEqual(s, []string{"idle::"}) {
		t.Errorf("without the Returned: %q, want only the idle count", s)
	}
}

func TestActiveBlockersMatchesDispatch(t *testing.T) {
	t.Parallel()
	bs := []forge.Blocker{
		{Repo: "o/r", Issue: 1, State: "OPEN", Status: "Todo"},
		{Repo: "o/r", Issue: 2, State: "OPEN", MergedPR: true},
		{Repo: "o/r", Issue: 3, State: "CLOSED"},
		{Repo: "o/r", Issue: 4, State: "OPEN"},
	}
	var want []string
	for _, b := range issuestate.ActiveBlockers(bs) {
		name := b.Repo + "#" + strconv.Itoa(b.Issue)
		if b.Status != "" {
			name += " (" + b.Status + ")"
		}
		want = append(want, name)
	}
	if got := activeBlockers(Item{BlockedBy: bs}); !reflect.DeepEqual(got, want) {
		t.Errorf("activeBlockers = %v, want the set of issuestate.ActiveBlockers %v", got, want)
	}
	if want[0] != "o/r#1 (Todo)" || len(want) != 2 {
		t.Errorf("unexpected set %v", want)
	}
}

// Classification: pure-logic. Fails when reservesSlot reserves for milestone work, a P0, a
// weighted item, a fix-pr start, a usage resume or a resume, or stops reserving for a plain
// start in a repo with milestones (also on a handoff trigger, P1 and P2).
func TestPlannedReserve(t *testing.T) {
	t.Parallel()
	base := Item{RepoMilestones: true}
	with := func(f func(*Item)) Item { it := base; f(&it); return it }
	tests := []struct {
		name string
		it   Item
		a    Action
		hold bool
		want bool
	}{
		{"plain start", base, Action{Kind: KindStart}, false, true},
		{"handoff trigger", base, Action{Kind: KindStart, Trigger: triggerHandoff}, false, true},
		{"P1", with(func(i *Item) { i.Priority = "P1" }), Action{Kind: KindStart}, false, true},
		{"P2", with(func(i *Item) { i.Priority = "P2" }), Action{Kind: KindStart}, false, true},
		{"open milestone", with(func(i *Item) { i.OpenMilestone = true }), Action{Kind: KindStart}, false, false},
		{"prio weight", with(func(i *Item) { i.PrioWeight = 2 }), Action{Kind: KindStart}, false, false},
		{"P0", with(func(i *Item) { i.Priority = "P0" }), Action{Kind: KindStart}, false, false},
		{"repo without milestones", Item{}, Action{Kind: KindStart}, false, false},
		{"fix-pr trigger", base, Action{Kind: KindStart, Trigger: triggerFixPR}, false, false},
		{"usage holds slot", base, Action{Kind: KindStart, Trigger: triggerUsage}, true, false},
		{"resume", base, Action{Kind: KindResume}, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (issueCtx{it: tt.it}).reservesSlot(tt.a, tt.hold); got != tt.want {
				t.Errorf("reservesSlot = %v, want %v", got, tt.want)
			}
		})
	}
}

// Classification: pure-logic. Fails when planned stops carrying reservesSlot into planned.reserve.
func TestPlannedCarriesReserve(t *testing.T) {
	t.Parallel()
	c := placementCtx(nil, nil)
	c.base = Action{Repo: "o/r", Issue: 7}
	c.it.RepoMilestones = true
	if p := c.planned(Action{Kind: KindStart, Repo: "o/r", Issue: 7}, c.now); p.Kind != KindStart || !p.reserve {
		t.Errorf("planned = %+v, want a start with reserve", p)
	}
	c.it.OpenMilestone = true
	if p := c.planned(Action{Kind: KindStart, Repo: "o/r", Issue: 7}, c.now); p.reserve {
		t.Errorf("planned = %+v, want no reserve for milestone work", p)
	}
}

// A merge pusher row that failed to start gets one new merge row under the same key; after two
// StartFailed in a row the issue goes back with the cause as reason. Red when retry skips a merge:
// key (no second start, or a third) or drops the cause.
func TestTickRetriesStartFailedMergeRowOnce(t *testing.T) {
	t.Parallel()
	base := func(rows ...runs.Row) Input {
		in := loadInput(t, "settle-green-pr-done")
		pushedPR(&in)
		closed := *row5(&in)
		closed.Open, closed.Outcome, closed.Reason = false, runs.Handoff, mergeKey12
		in.Repos[0].History = append([]runs.Row{closed}, rows...)
		return in
	}
	t.Run("one failure starts one new merge row", func(t *testing.T) {
		a := only(t, Decide(base(failedPush(6, mergeKey12, onDay(11, 5)))))
		if a.Kind != KindPush || a.TriggerKey != mergeKey12 || a.Attempt != 2 {
			t.Errorf("got %+v, want the second merge push under %s", a, mergeKey12)
		}
	})
	t.Run("two failures go back with the cause", func(t *testing.T) {
		got := Decide(base(failedPush(6, mergeKey12, onDay(11, 5)), failedPush(7, mergeKey12, onDay(11, 10))))
		want := []string{"return:reason_start_failed:exec: lighthouse: not found"}
		if s := summary(got); !reflect.DeepEqual(s, want) {
			t.Errorf("summary = %q, want %q", s, want)
		}
	})
}
