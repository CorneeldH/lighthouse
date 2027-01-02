package dispatch

import (
	"context"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// The second start of a merge pusher carries the decision of the row it retries, so the attempt-2
// row records it as the first did. Red when mergeAgain drops row.Decision (RowDecision empty).
func TestMergeRetryCarriesRowDecision(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	pushedPR(&in)
	closed := *row5(&in)
	closed.Open, closed.Outcome, closed.Reason = false, runs.Handoff, mergeKey12
	failed := failedPush(6, mergeKey12, in.Now.Add(-time.Minute))
	failed.Decision = decision.Decision{Point: decision.PointWorkflowMerge, Object: decision.ObjectPR(12, "abc123"),
		Answer: decision.AnswerYes, Decider: decision.KindRule}.JSON()
	in.Repos[0].History = []runs.Row{closed, failed}
	got := Decide(in)
	if len(got) != 1 || got[0].Attempt != 2 || got[0].RowDecision != failed.Decision || got[0].Decision != nil {
		t.Fatalf("got %+v, want attempt 2 with the row's decision and nothing to post", got)
	}
}

// The second start of a push a human permitted carries the human yes of its row. Red when
// pushAgainNow drops row.Decision.
func TestPushAnswerRetryCarriesRowDecision(t *testing.T) {
	t.Parallel()
	in := pushQuestion(t, "push")
	item7(&in).Comments[2].Rocket = true
	yes := withAnswer(decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(pushSHA),
		Decider: decision.KindHuman, By: "owner"}, decision.AnswerYes).JSON()
	addRows(&in, runs.Row{ID: 9, Issue: 7, TriggerKey: "pushanswer:71", Command: "push-workflows",
		Outcome: runs.StartFailed, Decision: yes})
	got := Decide(in)
	if len(got) != 1 || got[0].Kind != KindPush || got[0].Attempt != 2 || got[0].RowDecision != yes || got[0].Decision != nil {
		t.Fatalf("got %+v, want attempt 2 with the row's yes and nothing to post", got)
	}
}

// apply records RowDecision on the claimed row of a retry and posts nothing for it. Red when push
// claims the row with rowJSON(a.Decision) only (the attempt-2 row would have no decision).
func TestApplyPushRetryRecordsRowDecision(t *testing.T) {
	t.Parallel()
	h, specs := pushHarness(t)
	a := pushAction()
	a.Attempt = 2
	a.RowDecision = decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(pushSHA),
		Answer: decision.AnswerYes, Decider: decision.KindHuman, By: "owner"}.JSON()
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	rows := h.history(t)
	if len(rows) != 1 || rows[0].Decision != a.RowDecision || len(*specs) != 1 {
		t.Fatalf("rows %+v, specs %+v; want one started row with the retried decision", rows, *specs)
	}
	if bodies := h.poster(applyRepo).bodies; len(bodies) != 0 {
		t.Errorf("posted %q, want nothing for a retry", bodies)
	}
}
