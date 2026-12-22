package dispatch

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
)

// noFixAction is the fix-pr start decide plans for a human no on the merge Question.
func noFixAction() Action {
	a := fixPRAction(1)
	a.Reason, a.ReasonArg, a.Cause = "reason_decision_no", mergeNoReason, "reason_decision_no: "+mergeNoReason
	a.Decision = humanMerge(decision.AnswerNo)
	return a
}

// The fix-pr start of a human no posts the no as a 🤖 Decision before it claims and spawns, and
// the claimed row records it without the request. Red when start posts no Decision, posts it after
// the spawn, or the claim does not record it.
func TestDecisionNoFixPostsDecisionBeforeClaim(t *testing.T) {
	h := newHarness(t)
	a := noFixAction()
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	calls := h.log.all()
	if post, spawn := slices.Index(calls, "CreateComment"), slices.Index(calls, "Spawn"); post < 0 || spawn < post {
		t.Errorf("calls %q, want the Decision posted before the spawn", calls)
	}
	if d := postedDecision(t, h.poster(applyRepo).bodies); d != commentView(a.Decision) {
		t.Errorf("Decision %+v, want %+v", d, commentView(a.Decision))
	}
	want := *a.Decision
	want.Request = ""
	if rows := h.history(t); len(rows) != 1 || rowRecord(t, rows[0]) != want {
		t.Errorf("rows %+v, want one row recording %+v", rows, want)
	}
}

// A Decision the forge refuses starts nothing: no claim, no spawn, and an error, so the next tick
// plans the no again. Red when start claims or spawns before the post, or ignores its failure.
func TestDecisionNoFixPostFailsClaimsNothing(t *testing.T) {
	h := newHarness(t)
	h.poster(applyRepo).postErr = errors.New("forge down")
	if _, err := Apply(context.Background(), h.env, []Action{noFixAction()}); err == nil {
		t.Error("Apply: nil error, want the failed Decision post")
	}
	if rows := h.history(t); len(rows) != 0 || len(h.wp.spawned) != 0 {
		t.Errorf("rows %+v, spawned %d; want nothing claimed or started", rows, len(h.wp.spawned))
	}
}

// A no that gives the issue back (a spent fix-pr key, the ceiling) posts the no as a 🤖 Decision
// before the Returned. Red when applyReturn drops the Decision or posts it after the Returned.
func TestDecisionNoReturnPostsDecision(t *testing.T) {
	h := newHarness(t)
	a := Action{Kind: KindReturn, Repo: applyRepo, Issue: 7, Reason: "reason_decision_no", ReasonArg: mergeNoReason,
		Language: "nl", Decision: humanMerge(decision.AnswerNo)}
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	bodies := h.poster(applyRepo).bodies
	if len(bodies) != 2 || !strings.HasPrefix(bodies[1], "🤖 Teruggegeven") {
		t.Fatalf("posted %q, want the Decision, then the Returned", bodies)
	}
	if d := postedDecision(t, bodies[:1]); d != commentView(a.Decision) {
		t.Errorf("Decision %+v, want %+v", d, commentView(a.Decision))
	}
}
