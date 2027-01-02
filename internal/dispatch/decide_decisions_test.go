package dispatch

import (
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
)

// decisionPaths are the routes that plan a KindPush: each builds an input in which a push starts
// when [decisions] reads, and names the point whose decider the push carries.
func decisionPaths() []struct {
	name  string
	point string
	build func(*testing.T) Input
} {
	t1 := time.Date(2026, 10, 31, 11, 5, 0, 0, time.UTC)
	return []struct {
		name  string
		point string
		build func(*testing.T) Input
	}{
		{"handoff push", decision.PointWorkflowPush, func(t *testing.T) Input { return pushHandoff(t, "when: now") }},
		{"pushAgain", decision.PointWorkflowPush, func(t *testing.T) Input {
			in := pushHandoff(t, "when: now")
			addRows(&in, failedPush(9, "push:63", t1))
			return in
		}},
		{"pushRestart", decision.PointWorkflowPush, func(t *testing.T) Input {
			in := pushHandoff(t, "when: now")
			handsAnswered(&in, "reason_pusher_off", "push:63", "gedaan")
			return in
		}},
		{"pushAnswer", decision.PointWorkflowPush, func(t *testing.T) Input { return pushQuestion(t, "push") }},
		{"answerPushAnswer", decision.PointWorkflowPush, func(t *testing.T) Input {
			in := pushQuestion(t, "push")
			handsAnswered(&in, "reason_pusher_off", "pushanswer:71", "gedaan")
			return in
		}},
		{"answerMerge", decision.PointWorkflowMerge, func(t *testing.T) Input {
			in := pushHandoff(t, "when: now")
			addPR(&in, forge.PR{Number: 12, HeadSHA: "abc123", HeadRef: "issue-7-bouw-de-keten", State: "OPEN"})
			handsAnswered(&in, "reason_pusher_off", "merge:12:abc123", "gedaan")
			return in
		}},
		{"pushedByHand", decision.PointWorkflowPush, pushedInput},
	}
}

// While [decisions] cannot be read no route plans a push, closes a run or gives the issue back:
// the run stays open until the next tick. Red when the gate of that route (pushOrWait,
// pushAgain, pushRestart, pushAnswer, answerPushAnswer, answerMerge or pushedByHand) is removed.
func TestDecisionsErrHoldsEveryPushRoute(t *testing.T) {
	t.Parallel()
	for _, p := range decisionPaths() {
		t.Run(p.name, func(t *testing.T) {
			if got := onePush(t, p.build(t)); got.Kind != KindPush {
				t.Fatalf("baseline %+v, want a push", got)
			}
			in := p.build(t)
			in.Repos[0].DecisionsErr = "decisions: origin/main does not resolve"
			for _, a := range withoutRocket(Decide(in)) {
				switch a.Kind {
				case KindPush, KindClose, KindReturn, KindMerge, KindHandsQuestion, KindPushRecover:
					t.Errorf("action %+v, want none while [decisions] cannot be read", a)
				}
			}
		})
	}
}

// Every push route copies the effective decider of its point into the action. Red when the route
// stops setting Action.Decider from RepoInput.Deciders (push, pushAgain, pushRestart, pushAnswer,
// pushedByHand, mergePush); without Deciders the field stays empty.
func TestPushRoutesCarryDecider(t *testing.T) {
	t.Parallel()
	for _, p := range decisionPaths() {
		t.Run(p.name, func(t *testing.T) {
			if got := onePush(t, p.build(t)); got.Decider != "" {
				t.Errorf("without [decisions] Decider = %q, want empty", got.Decider)
			}
			in := p.build(t)
			in.Repos[0].Deciders = map[string]decision.DeciderKind{p.point: decision.KindHuman}
			if got := onePush(t, in); got.Decider != "human" {
				t.Errorf("Decider = %q, want human", got.Decider)
			}
		})
	}
}
