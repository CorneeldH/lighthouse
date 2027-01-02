package dispatch

import (
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

const (
	greenFixture  = "settle-green-pr-done"
	seenHead      = "abc123"
	mergePointArg = "ask-merge:12:abc123"
	mergePointKey = "decision:merge:pr:12@abc123"
)

// humanMergePoint is the Deciders of a repo whose merge point is decided by a human.
func humanMergePoint(in *Input) {
	in.Repos[0].Deciders = map[string]decision.DeciderKind{decision.PointMerge: decision.KindHuman}
}

// askedMerge is the record of a merge Question about PR #12 on head, asked of the run of session5.
func askedMerge(head, answer string) decision.Decision {
	d := askedChange(head, answer)
	d.Point = decision.PointMerge
	return d
}

// mergePointRows is settle-green-pr-done with a human merge decider: run 5 closed on the merge
// Question about PR #12 on head, and, when decided, the open decision row 6 the human yes opened.
func mergePointRows(t *testing.T, head string, decided bool) Input {
	t.Helper()
	in := loadInput(t, greenFixture)
	humanMergePoint(&in)
	asked := *row5(&in)
	asked.Open, asked.Outcome, asked.Reason, asked.EndedAt = false, runs.Question, askArg(decision.PointMerge, 12, head), onDay(11, 0)
	asked.Decision = askedMerge(head, "").JSON()
	in.Repos[0].History = []runs.Row{asked}
	if decided {
		in.Repos[0].History = append(in.Repos[0].History, runs.Row{ID: decRowID, Issue: 7, SessionID: session5, Mode: "start",
			Trigger: "handoff", TriggerKey: decision.Key(decision.PointMerge, decision.ObjectPR(12, head)), Attempt: 1,
			Command: cmdDecision, Branch: "issue-7-bouw-de-keten", StartedAt: in.Now.Add(-5 * time.Minute), Open: true,
			Decision: askedMerge(head, decision.AnswerYes).JSON()})
	}
	in.Repos[0].Stands = nil
	return in
}

// Without [decisions.merge] (no decider) and with decider rule the green own PR merges exactly as
// before the point existed: one KindMerge of PR 12 on abc123, the same Action either way. Red when
// mergeReady asks or holds for a point that is not human.
func TestMergeReadyDefaultMergesLikeToday(t *testing.T) {
	t.Parallel()
	plain := Decide(loadInput(t, greenFixture))
	ruled := loadInput(t, greenFixture)
	ruled.Repos[0].Deciders = map[string]decision.DeciderKind{decision.PointMerge: decision.KindRule}
	if m := plain[len(plain)-1]; m.Kind != KindMerge || m.PR != 12 || m.HeadSHA != seenHead {
		t.Fatalf("plain = %+v, want a merge of PR 12 on abc123 last", plain)
	}
	if got := Decide(ruled); !reflect.DeepEqual(got, plain) {
		t.Errorf("rule = %+v, want the Action of the default %+v", got, plain)
	}
}

// With decider human the run closes on the merge Question about the PR on its head instead of
// merging. Red when mergeReady ignores the decider, or the Question loses its point, reason,
// head or session.
func TestMergeReadyHumanAsksQuestion(t *testing.T) {
	t.Parallel()
	in := loadInput(t, greenFixture)
	humanMergePoint(&in)
	got := Decide(in)
	if s := summary(got); !reflect.DeepEqual(s, []string{"decision_question::" + mergePointArg}) {
		t.Fatalf("summary = %q, want only the merge Question", s)
	}
	a := got[len(got)-1]
	if want := askedMerge(seenHead, ""); a.RunID != 5 || a.PR != 12 || a.HeadSHA != seenHead || a.Decision == nil || *a.Decision != want {
		t.Errorf("question = %+v, want run 5 asking %+v", a, want)
	}
}

// After a human yes on the seen head the decision row merges that head. Red when mergeReady does
// not see the yes (decided) for the merge point.
func TestMergeAfterHumanYesOnSeenHead(t *testing.T) {
	t.Parallel()
	got := Decide(mergePointRows(t, seenHead, true))
	if len(got) != 1 || got[0].Kind != KindMerge || got[0].PR != 12 || got[0].HeadSHA != seenHead || got[0].RunID != decRowID {
		t.Fatalf("got %+v, want one merge of PR 12 on abc123 by row %d", got, decRowID)
	}
}

// A yes to an older head does not count: the PR moved, so it is a new decision and the run asks
// again for the new head. Red when decided ignores the head.
func TestMergeAfterYesHeadMovedIsNewDecision(t *testing.T) {
	t.Parallel()
	got := Decide(mergePointRows(t, "old111", true))
	if s := summary(got); !reflect.DeepEqual(s, []string{"decision_question::" + mergePointArg}) {
		t.Fatalf("summary = %q, want the merge Question for abc123", s)
	}
}

// The human yes to the merge Question opens the decision row under the merge decision key.
// Red when the answer does not bind to a merge Question (askingRow, decisionsQuestion).
func TestMergeQuestionYesClaimsDecision(t *testing.T) {
	t.Parallel()
	in := mergePointRows(t, seenHead, false)
	q := Action{Decision: &decision.Decision{Point: decision.PointMerge}, PR: 12, HeadSHA: seenHead,
		PRURL: "https://github.com/o/r/pull/12", Language: "nl"}
	item7(&in).Comments = append(item7(&in).Comments,
		Comment{ID: 80, Author: "lh-bot", CreatedAt: "2026-10-31T11:00:00Z", URL: decisionsQuestionURL, Body: renderDecisionsQuestion(q)},
		Comment{ID: 81, Author: "owner", CreatedAt: onDay(11, 30).Format(time.RFC3339), Body: "ja"})
	a := only(t, Decide(in))
	if a.Kind != KindClaimDecision || a.TriggerKey != mergePointKey || a.Decision == nil || a.Decision.Point != decision.PointMerge {
		t.Errorf("got %+v, want the claim of %s", a, mergePointKey)
	}
}

// While [decisions] cannot be read mergeReady plans nothing, with no decider set: the deliberate
// change of the default path during an outage. Red when the default path merges on DecisionsErr.
func TestMergeReadyDecisionsDownPlansNothing(t *testing.T) {
	t.Parallel()
	in := loadInput(t, greenFixture)
	in.Repos[0].DecisionsErr = "decisions: origin/main does not resolve"
	for _, a := range Decide(in) {
		switch a.Kind {
		case KindMerge, KindDecisionQuestion, KindClose, KindReturn:
			t.Errorf("action %+v, want none while [decisions] is unreadable", a)
		}
	}
}

// A human no to the merge Question of an own PR does not leave the PR open: it starts the fix-pr
// run on the asked head with reason_decision_no and the human reason, carrying the no, as a no to
// workflow-merge does, with the session of the run that asked. Red when the merge Question is not
// routed through decisionsAnswer, or the no starts under other reasons or not at all.
func TestMergePointNoStartsFixPR(t *testing.T) {
	t.Parallel()
	in := mergePointRows(t, seenHead, false)
	q := Action{Decision: &decision.Decision{Point: decision.PointMerge}, PR: 12, HeadSHA: seenHead,
		PRURL: "https://github.com/o/r/pull/12", Language: "nl"}
	item7(&in).Comments = append(item7(&in).Comments,
		Comment{ID: 80, Author: "lh-bot", CreatedAt: "2026-10-31T11:00:00Z", URL: decisionsQuestionURL, Body: renderDecisionsQuestion(q)},
		Comment{ID: 81, Author: "owner", CreatedAt: onDay(11, 30).Format(time.RFC3339), Body: mergeNoAnswer})
	a := only(t, Decide(in))
	if a.Kind != KindStart || a.Trigger != triggerFixPR || a.TriggerKey != "fixpr:12:abc123" ||
		a.Reason != "reason_decision_no" || a.ReasonArg != mergeNoReason || a.SessionID != session5 {
		t.Fatalf("got %+v, want the fix-pr start of PR 12 on abc123 with reason_decision_no and session %s", a, session5)
	}
	if a.Decision == nil || a.Decision.Point != decision.PointMerge || a.Decision.Answer != decision.AnswerNo {
		t.Errorf("Decision %+v, want the human no on merge", a.Decision)
	}
}
