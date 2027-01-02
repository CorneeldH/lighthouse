package dispatch

import (
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// decisionKey12 is the key of the merge pusher's row for PR #12 on abc123 after a human yes.
var decisionKey12 = decision.Key(decision.PointWorkflowMerge, decision.ObjectPR(12, "abc123"))

// mergeRowKey reads the PR and head of both forms of a merge pusher key, and only the decision
// form of workflow-merge is approved. Red when mergeRowKey stops reading the decision form, sets
// approved for a merge: key, or accepts a decision key of another point.
func TestMergeRowKeyBothForms(t *testing.T) {
	t.Parallel()
	type got struct {
		pr           int
		head         string
		approved, ok bool
	}
	for _, tt := range []struct {
		key  string
		want got
	}{
		{"merge:57:h", got{57, "h", false, true}},
		{"decision:workflow-merge:pr:57@h", got{57, "h", true, true}},
		{"decision:decisions-change:pr:57@h", got{}},
		{"decision:workflow-push:pr:57@h", got{}},
		{"decision:workflow-merge:pr:0@h", got{}},
		{"decision:workflow-merge:pr:57@", got{}},
		{"merge:57:", got{}},
		{"push:63", got{}},
	} {
		pr, head, approved, ok := mergeRowKey(tt.key)
		if g := (got{pr, head, approved, ok}); g != tt.want {
			t.Errorf("mergeRowKey(%q) = %+v, want %+v", tt.key, g, tt.want)
		}
	}
}

// The merge pusher's row under a decision key closes done when its PR merged since its start, as
// a row under a merge: key does. Red when pushOutcome checks only the merge: prefix (the row then
// waits for the push timeout).
func TestPushOutcomeDecisionMergeRowMerged(t *testing.T) {
	t.Parallel()
	in := mergeRow(t, 5*time.Minute)
	for i := range in.Repos[0].History {
		if r := &in.Repos[0].History[i]; r.ID == 5 {
			r.TriggerKey = decisionKey12
		}
	}
	pr12(&in).State, pr12(&in).MergedAt = "MERGED", in.Now.Add(-time.Minute)
	got := Decide(in)
	if s := summary(got); !reflect.DeepEqual(s, []string{"close::"}) {
		t.Fatalf("summary = %q, want the close of the merge row", s)
	}
	if got[0].RunID != 5 || got[0].Outcome != runs.Done {
		t.Errorf("close = %+v, want run 5 closed done", got[0])
	}
}

// decisionRetryInput is run 5 handed to the merge pusher, the merge pusher's row of PR #12 closed
// on its merge Question, and the decision row of a human yes that failed to start once.
func decisionRetryInput(t *testing.T) Input {
	t.Helper()
	in := loadInput(t, "settle-green-pr-done")
	pushedPR(&in)
	closed := *row5(&in)
	closed.Open, closed.Outcome, closed.Reason = false, runs.Handoff, mergeKey12
	asked := failedPush(6, mergeKey12, in.Now.Add(-2*time.Minute))
	asked.Outcome, asked.Reason = runs.Question, "merge: "+decision.PointWorkflowMerge
	in.Repos[0].History = []runs.Row{closed, asked, failedPush(7, decisionKey12, in.Now.Add(-time.Minute))}
	return in
}

// A decision row that failed to start starts the merge pusher once more under the same key, still
// approved and decided by the human whose yes the key stands for, so the pusher merges without
// asking again. Red when pushAgain reads only merge: keys (the issue then goes back start_failed),
// drops the approval of the decision form, or takes the configured decider of workflow-merge.
func TestPushAgainDecisionMergeRow(t *testing.T) {
	t.Parallel()
	in := decisionRetryInput(t)
	in.Repos[0].Deciders = map[string]decision.DeciderKind{decision.PointWorkflowMerge: decision.KindAgent}
	got := Decide(in)
	if len(got) != 1 {
		t.Fatalf("got %+v, want one push", got)
	}
	a := got[0]
	want := Action{Kind: KindPush, Attempt: 2, Trigger: triggerDecision, TriggerKey: decisionKey12, PR: 12,
		HeadSHA: "abc123", Branch: "issue-7-bouw-de-keten", Command: cmdPush, Approved: true, Decider: string(decision.KindHuman)}
	view := Action{Kind: a.Kind, Attempt: a.Attempt, Trigger: a.Trigger, TriggerKey: a.TriggerKey, PR: a.PR,
		HeadSHA: a.HeadSHA, Branch: a.Branch, Command: a.Command, Worktree: a.Worktree, Approved: a.Approved, Decider: a.Decider}
	if !reflect.DeepEqual(view, want) {
		t.Errorf("push = %+v, want the approved second start of the merge pusher of PR 12 on abc123", a)
	}
}

// With the pusher off a decision row that failed to start gives the issue back: a hands Question
// would carry a restart key with an @, which restartKey refuses. Red when pushAgain asks the hands
// Question for a decision key, or treats the key as an unreadable target (reason_start_failed).
func TestPushAgainDecisionKeyPusherOffReturns(t *testing.T) {
	t.Parallel()
	in := decisionRetryInput(t)
	in.Repos[0].WorkflowPush = false
	got := Decide(in)
	if s := summary(got); !reflect.DeepEqual(s, []string{"return:reason_pusher_off:"}) {
		t.Fatalf("summary = %q, want the issue back with reason_pusher_off", s)
	}
}

// The hand-over of a close to a start in the same tick knows only fixpr: and merge: keys: a
// decisions: argument or a decision key is no hand-over to the merge pusher. Red when handsOver or
// HandsToPusher starts to match decision: or decisions: arguments.
func TestHandsOverIgnoresDecisionKeys(t *testing.T) {
	t.Parallel()
	for _, arg := range []string{"decisions:57:h", decision.Key(decision.PointWorkflowMerge, decision.ObjectPR(57, "h"))} {
		a := Action{Kind: KindClose, Outcome: runs.Handoff, ReasonArg: arg}
		if handsOver(planned{Action: a}) || HandsToPusher(a) {
			t.Errorf("%s: handsOver %v, HandsToPusher %v; want both false", arg, handsOver(planned{Action: a}), HandsToPusher(a))
		}
	}
	// Control: the merge: form is a hand-over, so the false above is not a dead check.
	a := Action{Kind: KindClose, Outcome: runs.Handoff, ReasonArg: mergeKey12}
	if !handsOver(planned{Action: a}) || !HandsToPusher(a) {
		t.Errorf("%s: want a hand-over to the merge pusher", mergeKey12)
	}
}
