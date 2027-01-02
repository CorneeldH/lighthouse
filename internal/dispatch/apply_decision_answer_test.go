package dispatch

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// noFixAction is the fix-pr start decide plans for a human no on the merge Question.
func noFixAction() Action {
	a := fixPRAction(1)
	a.Reason, a.ReasonArg, a.Cause = "reason_decision_no", mergeNoReason, "reason_decision_no: "+mergeNoReason
	a.Decision = humanMerge(decision.AnswerNo)
	return a
}

// The fix-pr start of a human no posts the no as a 🤖 Decision before it claims and spawns: no
// row exists when the post happens. The claimed row records it without the request. Red when
// start posts no Decision, posts it after the claim, or the claim does not record it.
func TestDecisionNoFixPostsDecisionBeforeClaim(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	a := noFixAction()
	rowsAtPost := -1
	h.poster(applyRepo).onPost = func() {
		if rowsAtPost < 0 {
			rowsAtPost = len(h.history(t))
		}
	}
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if rowsAtPost != 0 {
		t.Errorf("rows at the first post = %d, want 0: the Decision before the claim", rowsAtPost)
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
	t.Parallel()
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
	t.Parallel()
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

// A first fix-pr start for a human no that apply turns away before its claim (a busy workplace, a
// Prepare that fails) still posts the no as a 🤖 Decision, before the Returned returnFixPR posts:
// that Returned consumes the no. Red when start posts the Decision only after prepareStart.
func TestDecisionNoFixTurnedAwayPostsDecision(t *testing.T) {
	t.Parallel()
	for name, setup := range map[string]func(*harness){
		"busy": func(h *harness) {
			h.wp.sessions = []workplace.Session{{Key: "other", WorkspaceID: "ws-issue-7-x", State: "working", SessionID: "x"}}
		},
		"prepare fails": func(h *harness) { h.wp.prepareErr = errors.New("no forge") },
	} {
		h := newHarness(t)
		setup(h)
		a := noFixAction()
		_, _ = Apply(context.Background(), h.env, []Action{a})
		bodies := h.poster(applyRepo).bodies
		if len(bodies) != 2 || !strings.HasPrefix(bodies[1], "🤖 Teruggegeven") {
			t.Errorf("%s: posted %q, want the Decision, then the Returned", name, bodies)
			continue
		}
		if d := postedDecision(t, bodies[:1]); d != commentView(a.Decision) {
			t.Errorf("%s: Decision %+v, want %+v", name, d, commentView(a.Decision))
		}
	}
}
