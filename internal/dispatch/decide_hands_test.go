package dispatch

import (
	"strconv"
	"testing"
	"time"
)

// handsOf is the one KindHandsQuestion of actions, and fails when there is not exactly one.
func handsOf(t *testing.T, actions []Action) Action {
	t.Helper()
	var out []Action
	for _, a := range actions {
		if a.Kind == KindHandsQuestion {
			out = append(out, a)
		}
	}
	if len(out) != 1 {
		t.Fatalf("want one hands question, got %d in %+v", len(out), summary(actions))
	}
	return out[0]
}

// Every reason of spec A2 gives a hands question with what begins again: the session of the run
// where there is one to resume, else the trigger key (never a command) of the handoff, the
// answer, the push row or the merge. Only a permission stops the session, and only a run's
// question carries a RunID.
func TestDecideHandsQuestionRestartAndSession(t *testing.T) {
	const session = "11111111-2222-4333-8444-555555555555"
	pushOff := func(in *Input) { in.Repos[0].WorkflowPush = false }
	tests := []struct {
		name  string
		input func(t *testing.T) Input
		want  Action
	}{
		{"permission", func(t *testing.T) Input { return loadInput(t, "permission-wait") },
			Action{Reason: "reason_permission", SessionID: session, RunID: 5, Stop: true}},
		{"draft pr", func(t *testing.T) Input {
			in := loadInput(t, "settle-green-pr-done")
			pr12(&in).Draft = true
			return in
		}, Action{Reason: "reason_pr_draft", SessionID: session, RunID: 5}},
		{"skill missing", func(t *testing.T) Input { return loadInput(t, "handoff-skill-missing") },
			Action{Reason: "reason_skill_missing", Restart: "handoff:63"}},
		{"pusher off at a push handoff", func(t *testing.T) Input {
			in := pushHandoff(t, "when: now")
			pushOff(&in)
			return in
		}, Action{Reason: "reason_pusher_off", Restart: "handoff:63"}},
		{"pusher off at an answer push", func(t *testing.T) Input {
			in := pushQuestion(t, "push")
			pushOff(&in)
			return in
		}, Action{Reason: "reason_pusher_off", Restart: "pushanswer:71"}},
		{"pusher off at a second push", func(t *testing.T) Input {
			in := pushHandoff(t, "when: now")
			item7(&in).Comments[1].Rocket = true
			addRowsForPush(&in)
			pushOff(&in)
			return in
		}, Action{Reason: "reason_pusher_off", Restart: "push:63"}},
		{"pusher off at the merge", func(t *testing.T) Input {
			in := loadInput(t, "settle-green-pr-done")
			pushedPR(&in)
			pushOff(&in)
			return in
		}, Action{Reason: "reason_pusher_off", Restart: mergeKey12, RunID: 5}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := handsOf(t, Decide(tt.input(t)))
			if got.Reason != tt.want.Reason || got.Restart != tt.want.Restart || got.SessionID != tt.want.SessionID ||
				got.RunID != tt.want.RunID || got.Stop != tt.want.Stop {
				t.Errorf("hands question = reason %q restart %q session %q run %d stop %v, want %+v",
					got.Reason, got.Restart, got.SessionID, got.RunID, got.Stop, tt.want)
			}
		})
	}
}

// addRowsForPush adds the push row of "push:63" that failed to start, the row pushAgain reads.
func addRowsForPush(in *Input) {
	addRows(in, failedPush(9, "push:63", time.Date(2026, 10, 31, 11, 5, 0, 0, time.UTC)))
}

// A hands question of the controller stands for the second attempt of a push row: the next tick
// does not ask again.
func TestDecideHandsQuestionStandsForPushRow(t *testing.T) {
	in := pushHandoff(t, "when: now")
	item7(&in).Comments[1].Rocket = true
	addRowsForPush(&in)
	in.Repos[0].WorkflowPush = false
	item7(&in).Comments = append(item7(&in).Comments, Comment{
		ID: 80, Author: "lh-bot", CreatedAt: "2026-10-31T11:06:00Z",
		Body: "🤖 Vraag · #7 t ([link](u)) · fase ?\nneed: hands\nreason: reason_pusher_off\nrestart: push:63\n\n" +
			"**Waar het staat:** w\n**Wat er speelt:** x\n**Vraag:** v\n- **a)** gedaan\n- **b)** geef terug\n\n**Max 1 comment als reactie.**",
	})
	for _, a := range Decide(in) {
		if a.Kind == KindHandsQuestion || a.Kind == KindReturn {
			t.Fatalf("a standing hands question must stop the retry, got %+v", a)
		}
	}
}

// The Question of a draft PR names the PR (spec §A2), so a human sees which one to open.
func TestDecideDraftQuestionNamesThePR(t *testing.T) {
	in := loadInput(t, "settle-green-pr-done")
	pr12(&in).Draft = true
	got := handsOf(t, Decide(in))
	if want := "#" + strconv.Itoa(pr12(&in).Number); got.Reason != "reason_pr_draft" || got.ReasonArg != want {
		t.Errorf("hands question = reason %q arg %q, want reason_pr_draft with %q", got.Reason, got.ReasonArg, want)
	}
}
