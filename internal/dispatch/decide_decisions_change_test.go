package dispatch

import (
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

const (
	session5   = "11111111-2222-4333-8444-555555555555"
	decArg12   = "decisions:12:abc123"
	decKey12   = "decision:decisions-change:pr:12@abc123"
	decRowID   = int64(6)
	decRowAsks = "decision_question::" + decArg12
)

// widening marks PR #12 as making [decisions] wider.
func widening(in *Input) { pr12(in).WidensDecisions = true }

// askedChange is the record of a decisions-change Question about PR #12 on head, asked of the run
// of session5.
func askedChange(head, answer string) decision.Decision {
	d := decision.Decision{Point: decision.PointDecisionsChange, Object: decision.ObjectPR(12, head),
		Answer: answer, Decider: decision.KindHuman, Session: session5}
	if answer != "" {
		d.By = "owner"
	}
	return d
}

// decisionRowInput is settle-green-pr-done with PR #12 widening: run 5 closed on the
// decisions-change Question about PR #12 on head, and the decision row 6 the human yes to it
// opened age ago, open, with the session of run 5 and no workspace.
func decisionRowInput(t *testing.T, head string, age time.Duration) Input {
	t.Helper()
	in := loadInput(t, "settle-green-pr-done")
	widening(&in)
	asked := *row5(&in)
	asked.Open, asked.Outcome, asked.Reason, asked.EndedAt = false, runs.Question, "decisions:12:"+head, onDay(11, 0)
	asked.Decision = askedChange(head, "").JSON()
	row := runs.Row{ID: decRowID, Issue: 7, SessionID: session5, Mode: "start", Trigger: "handoff",
		TriggerKey: decision.Key(decision.PointDecisionsChange, decision.ObjectPR(12, head)), Attempt: 1,
		Command: cmdDecision, Branch: "issue-7-bouw-de-keten", StartedAt: in.Now.Add(-age), Open: true,
		Decision: askedChange(head, decision.AnswerYes).JSON()}
	in.Repos[0].History = []runs.Row{asked, row}
	in.Repos[0].Stands = nil
	return in
}

// The Done run's own green PR that widens [decisions] does not merge: the run closes on the
// decisions-change Question about the PR on its head, ending its claude, with the asked record and
// the run's session. Red when mergeReady merges a widening PR (no decisionsWait), or when the
// Question loses its reason, PR, head or session.
func TestMergeReadyWaitsOnWidening(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	widening(&in)
	got := Decide(in)
	if s := summary(got); !reflect.DeepEqual(s, []string{decRowAsks}) {
		t.Fatalf("summary = %q, want only the decisions-change Question", s)
	}
	a := got[len(got)-1]
	if a.RunID != 5 || a.PR != 12 || a.HeadSHA != "abc123" || !a.End || a.Stop || a.SessionID != "" {
		t.Errorf("question = %+v, want run 5 closed on PR 12 at abc123, its claude ended, no session", a)
	}
	if want := askedChange("abc123", ""); a.Decision == nil || *a.Decision != want {
		t.Errorf("Decision = %+v, want %+v", a.Decision, want)
	}
}

// A widening PR the workflow pusher pushed to waits as well: no handoff to the merge pusher. Red
// when the widening check sits after the choice of mergeByPusher.
func TestMergeByPusherWaitsOnWidening(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	pushedPR(&in)
	widening(&in)
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{decRowAsks}) {
		t.Errorf("summary = %q, want only the decisions-change Question", s)
	}
}

// The decision row merges the green PR by the tick route once its head is decided, with the
// row's session for the 🤖 Done and no claude to end; it notes no Done of a session. Red when a
// decision row reaches the session rules or mergeReady does not see the yes (decided).
func TestDecisionRowMergesThroughGates(t *testing.T) {
	t.Parallel()
	got := Decide(decisionRowInput(t, "abc123", 5*time.Minute))
	if len(got) != 1 || got[0].Kind != KindMerge {
		t.Fatalf("got %+v, want one merge", got)
	}
	a := got[0]
	if a.RunID != decRowID || a.SessionID != session5 || a.PR != 12 || a.HeadSHA != "abc123" || a.End || a.Stop {
		t.Errorf("merge = %+v, want PR 12 at abc123 by row 6 with session %s, no End", a, session5)
	}
}

// A decided widening PR the pusher pushed to goes to the merge pusher. Red when the decision row
// skips mergeByPusher.
func TestDecisionRowPushedGoesToMergePusher(t *testing.T) {
	t.Parallel()
	in := decisionRowInput(t, "abc123", 5*time.Minute)
	pushedPR(&in)
	got := Decide(in)
	wantMergePush(t, got)
	if s := summary(got); !reflect.DeepEqual(s, []string{"close::" + mergeKey12, "push::"}) {
		t.Errorf("summary = %q, want the handoff close of row 6 and the merge pusher", s)
	}
}

// A decision row whose PR moved to a head no human decided asks again for the new head, with the
// row's session and no claude to end. Red when decided ignores the head, or the moved head merges.
func TestDecisionRowMovedHeadAsksAgain(t *testing.T) {
	t.Parallel()
	got := Decide(decisionRowInput(t, "old111", 5*time.Minute))
	if s := summary(got); !reflect.DeepEqual(s, []string{decRowAsks}) {
		t.Fatalf("summary = %q, want the Question for abc123", s)
	}
	a := got[0]
	if a.RunID != decRowID || a.End || a.Decision == nil || a.Decision.Session != session5 {
		t.Errorf("question = %+v, want row 6 closed, no End, session %s kept", a, session5)
	}
}

// A decision row whose PR never merges (a draft) goes back at MaxRuntime, without stopping a
// session it does not run. Red when decisionOutcome drops the timeout or keeps its Stop.
func TestDecisionRowTimesOut(t *testing.T) {
	t.Parallel()
	in := decisionRowInput(t, "abc123", 3*time.Hour)
	in.MaxRuntime = Duration(2 * time.Hour)
	pr12(&in).Draft = true
	got := Decide(in)
	if s := summary(got); !reflect.DeepEqual(s, []string{"return:reason_timeout:"}) {
		t.Fatalf("summary = %q, want the timeout", s)
	}
	if a := got[0]; a.RunID != decRowID || a.Stop || a.End {
		t.Errorf("return = %+v, want row 6 back without Stop or End", a)
	}
}

// The rules that judge a living session or workplace never hold for a decision row: a gone
// workspace, no transcript, no stand, a draft PR, long silence. Red when outcome sends a decision
// row through the session rules (gone, prDraft, silent, noHandoff).
func TestDecisionRowSkipsSessionRules(t *testing.T) {
	t.Parallel()
	in := decisionRowInput(t, "abc123", 90*time.Minute)
	in.MaxWait, in.MaxRuntime = Duration(10*time.Minute), Duration(8*time.Hour)
	in.Repos[0].Runs = map[int64]RunState{decRowID: {Gone: true}}
	pr12(&in).Draft = true
	if s := summary(Decide(in)); len(s) != 0 {
		t.Errorf("summary = %q, want nothing for a decision row that waits", s)
	}
}

// The close of a decision row frees no slot (CountRun never counted it) and notes no Done. Red when
// settleRow treats a decision row like an agent run (isPush instead of processless).
func TestDecisionRowFreesNoSlot(t *testing.T) {
	t.Parallel()
	in := decisionRowInput(t, "abc123", 3*time.Hour)
	in.MaxRuntime = Duration(2 * time.Hour)
	pr12(&in).Draft = true
	ps := decideIssue(in, in.Repos[0], *item7(&in))
	if len(ps) != 1 || ps[0].Kind != KindReturn {
		t.Fatalf("planned %+v, want only the timeout return", ps)
	}
	if ps[0].frees {
		t.Error("the close of a decision row frees a slot, want none")
	}
}

// A merge GitHub refused on a decision row starts a fix-pr run that takes a slot of its own: the
// decision row held none. Red when fixPRStartPlanned lets the start inherit the row's slot.
func TestFixPRAfterDecisionRowTakesSlot(t *testing.T) {
	t.Parallel()
	in := decisionRowInput(t, "abc123", 5*time.Minute)
	in.Repos[0].History[1].MergeSHA, in.Repos[0].History[1].MergeError = "abc123", "Pull Request is not mergeable"
	var start *planned
	ps := decideIssue(in, in.Repos[0], *item7(&in))
	for i := range ps {
		if ps[i].Kind == KindStart {
			start = &ps[i]
		}
	}
	if start == nil || start.TriggerKey != "fixpr:12:abc123" {
		t.Fatalf("planned %+v, want the fix-pr start of PR 12", ps)
	}
	if start.holdsSlot {
		t.Error("the fix-pr start after a decision row holds its slot, want a new one")
	}
}

// A decision row runs no session: it takes no slot and no software slot. Red when CountRun counts
// the command decision.
func TestCountRunSkipsDecisionRow(t *testing.T) {
	t.Parallel()
	b := Brake{}
	b.CountRun("", ProfileSoftware, cmdDecision)
	if b.InUse != 0 || b.SoftwareInUse != 0 {
		t.Errorf("brake = %+v, want nothing counted", b)
	}
}

// The one boundary of a decision row is the end of its time limit: no MaxWait boundaries, as it
// has no session to fall silent. Red when Boundaries treats it as an agent run or a push row.
func TestBoundariesDecisionRow(t *testing.T) {
	t.Parallel()
	d := hostconfig.Dispatch{MaxRuntime: 8 * time.Hour, MaxWait: time.Hour}
	started := onDay(10, 0)
	open := []runs.OpenRun{{ID: 6, Issue: 7, Command: cmdDecision, StartedAt: started}}
	got := Boundaries(d, open, nil, nil, onDay(12, 0))
	if want := []time.Time{started.Add(8 * time.Hour)}; !reflect.DeepEqual(got, want) {
		t.Errorf("boundaries = %v, want %v", got, want)
	}
}

// The decisions-change Question closes an agent run, so its slot frees in this tick, as for a hands
// Question. Red when freesSlot does not know the kind decision_question.
func TestDecisionsQuestionFreesSlot(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	widening(&in)
	for _, p := range decideIssue(in, in.Repos[0], *item7(&in)) {
		if p.Kind == KindDecisionQuestion && !p.frees {
			t.Errorf("question %+v frees no slot, want its run's slot freed", p.Action)
		}
	}
}

// A close of a decision row that settle decides before the outcome rules (a 🤖 Done of its session)
// ends no claude: the row runs none, and its session's claude may belong to no workspace of it.
// Red when closed() sets End for a decision row.
func TestDecisionRowCloseEndsNoClaude(t *testing.T) {
	t.Parallel()
	in := decisionRowInput(t, "abc123", 5*time.Minute)
	pr12(&in).Draft = true
	item7(&in).Comments = append(item7(&in).Comments, Comment{ID: 90, Author: "lh-bot",
		CreatedAt: in.Now.Add(-time.Minute).Format(time.RFC3339), Body: protocol.RenderDone(session5, "", "", "nl")})
	got := Decide(in)
	if len(got) != 1 || got[0].Kind != KindClose || got[0].Outcome != runs.Done {
		t.Fatalf("got %+v, want the done close of row 6", got)
	}
	if got[0].End {
		t.Error("the close of a decision row ends a claude, want none")
	}
}

// A green PR whose widening the tick could not measure holds its merge this tick: no merge, no
// decisions-change Question, no handoff to the merge pusher; the run stays open. Once a human said
// yes on its head, the unknown measurement no longer matters. Red when wideningGate lets an
// unknown PR merge, asks about it, or holds a PR a human already decided.
func TestMergeReadyHoldsOnUnknownWidening(t *testing.T) {
	t.Parallel()
	for name, pushed := range map[string]bool{"tick": false, "pusher": true} {
		in := loadInput(t, "settle-green-pr-done")
		if pushed {
			pushedPR(&in)
		}
		pr12(&in).WideningUnknown = true
		if s := summary(Decide(in)); len(s) != 0 {
			t.Errorf("%s: summary = %q, want nothing while the widening is unknown", name, s)
		}
	}
	in := decisionRowInput(t, "abc123", 5*time.Minute)
	pr12(&in).WidensDecisions, pr12(&in).WideningUnknown = false, true
	if got := Decide(in); len(got) != 1 || got[0].Kind != KindMerge {
		t.Errorf("decided head: got %+v, want one merge", got)
	}
}
