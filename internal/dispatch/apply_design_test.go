package dispatch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// designDecideAction is the design_decide decide plans for the brainstorm Handoff 63 of issue 7.
func designDecideAction() Action {
	return Action{Kind: KindDesignDecide, Repo: applyRepo, Issue: 7, Mode: modeStart, Trigger: triggerHandoff,
		TriggerKey: designKey7, Attempt: 1, Command: cmdBrainstorm, Prompt: cmdBrainstorm + " (issue #7, controller-run)",
		Branch: "issue-7-x", CommentID: 63, Language: "nl", Profile: "writing", Decider: string(decision.KindAgent)}
}

// designJudgeCalls is a fake design judge: it records every input and answers verdict, err.
type designJudgeCalls struct{ inputs []DesignInput }

func (j *designJudgeCalls) judge(verdict DesignVerdict, err error) func(context.Context, DesignInput) (DesignVerdict, error) {
	return func(_ context.Context, in DesignInput) (DesignVerdict, error) {
		j.inputs = append(j.inputs, in)
		return verdict, err
	}
}

// designHarness is a harness on issue 7 in Controller with a design judge that answers verdict, err.
func designHarness(t *testing.T, verdict DesignVerdict, err error) (*harness, *designJudgeCalls) {
	t.Helper()
	h, j := newHarness(t), &designJudgeCalls{}
	h.env.JudgeDesign = j.judge(verdict, err)
	h.poster(applyRepo).issueBody = "the issue body"
	return h, j
}

// wantDesignDecision is the agent's Besluit on issue 7 with answer.
func wantDesignDecision(answer string) decision.Decision {
	return decision.Decision{Point: decision.PointDesign, Object: designObject7, Answer: answer, Decider: decision.KindAgent}
}

// brainstormInstructions is run.md followed by brainstorm_headless.md.
func brainstormInstructions(t *testing.T) string {
	t.Helper()
	var out string
	for _, name := range []string{"run.md", "brainstorm_headless.md"} {
		b, err := instructionsFS.ReadFile("instructions/" + name)
		if err != nil {
			t.Fatal(err)
		}
		out += string(b)
	}
	return out
}

// A headless verdict posts the agent's Besluit before anything runs, then claims a fresh session
// under the design key with the Besluit on the row and launches it with the brainstorm
// instructions. The judge reads the issue's title and body. Red when apply starts without the
// Besluit, posts it after the claim, or launches with plain run.md.
func TestVerdictBrainstormAgentHeadlessApplies(t *testing.T) {
	t.Parallel()
	h, j := designHarness(t, DesignVerdict{Answer: decision.AnswerHeadless, Reason: "clear enough"}, nil)
	rowsAtPost := -1
	h.poster(applyRepo).onPost = func() {
		if rowsAtPost < 0 {
			rowsAtPost = len(h.history(t))
		}
	}
	res, err := Apply(context.Background(), h.env, []Action{designDecideAction()})
	if err != nil || res.Started != 1 || len(h.wp.spawned) != 1 {
		t.Fatalf("Apply = %+v, %v, spawned %d; want one start", res, err, len(h.wp.spawned))
	}
	want := wantDesignDecision(decision.AnswerHeadless)
	if first := firstDecision(t, h.poster(applyRepo).bodies); first != want || rowsAtPost != 0 {
		t.Errorf("first post %+v with %d rows, want the Besluit before the claim", first, rowsAtPost)
	}
	checkBrainstormStarted(t, h, want)
	if len(j.inputs) != 1 || !reflect.DeepEqual(j.inputs[0], DesignInput{Repo: applyRepo, Issue: 7, Title: "Bouw de keten", Body: "the issue body"}) {
		t.Errorf("judge inputs %+v", j.inputs)
	}
}

// checkBrainstormStarted fails unless h posted before its spawn, holds one open brainstorm row
// under the design key with record want, and wrote the brainstorm instructions.
func checkBrainstormStarted(t *testing.T, h *harness, want decision.Decision) {
	t.Helper()
	if calls := h.log.all(); slices.Index(calls, "CreateComment") > slices.Index(calls, "Spawn") {
		t.Errorf("calls %q: Besluit after the spawn", calls)
	}
	rows := h.history(t)
	if len(rows) != 1 || !rows[0].Open || rows[0].TriggerKey != designKey7 || rows[0].Command != cmdBrainstorm ||
		rowRecord(t, rows[0]) != want {
		t.Fatalf("rows %+v, want one open brainstorm row under %s with the Besluit", rows, designKey7)
	}
	got, err := os.ReadFile(filepath.Join(h.env.StateDir, "runs", freshSession, "instructions.md"))
	if err != nil || string(got) != brainstormInstructions(t) {
		t.Errorf("instructions %v: not run.md + brainstorm_headless.md", err)
	}
}

// checkGivenBack fails unless h posted one human Besluit with prose as its last paragraph, then the
// Returned of today (reason_needs_brainstorm, no argument), set needs_session and To do, and started
// nothing.
func checkGivenBack(t *testing.T, h *harness, prose string) {
	t.Helper()
	p := h.poster(applyRepo)
	if len(p.bodies) != 2 {
		t.Fatalf("posted %q, want the Besluit and the Returned", p.bodies)
	}
	if got := firstDecision(t, p.bodies); got != wantDesignDecision(decision.AnswerHuman) ||
		!strings.HasSuffix(p.bodies[0], "\n\n"+prose) {
		t.Errorf("Besluit %q, want human with prose %q", p.bodies[0], prose)
	}
	if returned := todayReturned(t); p.bodies[1] != returned {
		t.Errorf("Returned %q, want %q", p.bodies[1], returned)
	}
	if !slices.Contains(p.labels, "needs_session") || p.status != issuestate.ToDo {
		t.Errorf("labels %q, status %q; want needs_session on To do", p.labels, p.status)
	}
	if len(h.wp.spawned) != 0 || len(h.history(t)) != 0 {
		t.Errorf("spawned %d, rows %d; want none", len(h.wp.spawned), len(h.history(t)))
	}
}

// todayReturned is the Returned apply posts today for the brainstorm Handoff of issue 7.
func todayReturned(t *testing.T) string {
	t.Helper()
	h := newHarness(t)
	a := Action{Kind: KindReturn, Repo: applyRepo, Issue: 7, Reason: "reason_needs_brainstorm", Language: "nl"}
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	return h.poster(applyRepo).bodies[0]
}

// AC4: a human verdict gives the issue back as today, with the verdict as advice in the Besluit.
// Red when apply starts on human or drops the advice.
func TestDesignHumanVerdictAdvises(t *testing.T) {
	t.Parallel()
	h, _ := designHarness(t, DesignVerdict{Answer: decision.AnswerHuman, Reason: "the trade-offs need the owner"}, nil)
	if _, err := Apply(context.Background(), h.env, []Action{designDecideAction()}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	checkGivenBack(t, h, "the trade-offs need the owner")
}

// A judge that fails, times out, answers something else or is missing counts as human: the issue
// goes back as today with DesignJudgeUnavailable as advice, the fault only in the log. Red when a
// broken judge starts a run.
func TestDesignJudgeErrorFallsBack(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		verdict DesignVerdict
		err     error
		noJudge bool
		fault   string
	}{
		{"error", DesignVerdict{Answer: decision.AnswerHeadless}, errors.New("judge down"), false, "judge down"},
		{"timeout", DesignVerdict{}, fmt.Errorf("judge: %w", context.DeadlineExceeded), false, "judge: context deadline exceeded"},
		{"unknown", DesignVerdict{Answer: "maybe"}, nil, false, `unknown answer "maybe"`},
		{"no judge", DesignVerdict{}, nil, true, "no judge"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, _ := designHarness(t, c.verdict, c.err)
			if c.noJudge {
				h.env.JudgeDesign = nil
			}
			if _, err := Apply(context.Background(), h.env, []Action{designDecideAction()}); err != nil {
				t.Fatalf("Apply: %v", err)
			}
			checkGivenBack(t, h, DesignJudgeUnavailable)
			if line := "COULD NOT CHECK: design judge: " + c.fault; !strings.Contains(h.out.String(), line) {
				t.Errorf("log %q, want %q", h.out.String(), line)
			}
		})
	}
}

// The ceiling's human Decision is posted with the ceiling as prose and the issue goes back, without
// a judge call. Red when the ceiling still asks the judge or starts.
func TestDesignCeilingApplies(t *testing.T) {
	t.Parallel()
	h, j := designHarness(t, DesignVerdict{Answer: decision.AnswerHeadless}, nil)
	a := designDecideAction()
	d := wantDesignDecision(decision.AnswerHuman)
	a.Decision = &d
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(j.inputs) != 0 {
		t.Errorf("judge called %d times, want none", len(j.inputs))
	}
	checkGivenBack(t, h, designCeilingReached)
}

// A headless Decision of triage is executed as is: no judge, no second Besluit, the Decision on the
// row. Red when the tick judges again (a human verdict could undo triage) or posts it twice.
func TestDesignTriageDecisionApplies(t *testing.T) {
	t.Parallel()
	h, j := designHarness(t, DesignVerdict{Answer: decision.AnswerHuman}, nil)
	a := designDecideAction()
	d := wantDesignDecision(decision.AnswerHeadless)
	a.Decision = &d
	res, err := Apply(context.Background(), h.env, []Action{a})
	if err != nil || res.Started != 1 {
		t.Fatalf("Apply = %+v, %v; want one start", res, err)
	}
	if len(j.inputs) != 0 {
		t.Errorf("judge called %d times, want none", len(j.inputs))
	}
	for _, b := range h.poster(applyRepo).bodies {
		if hd, ok := protocol.ParseHeader(b); ok && hd.Kind == protocol.KindDecision {
			t.Errorf("posted a second Besluit %q", b)
		}
	}
	if rows := h.history(t); len(rows) != 1 || rowRecord(t, rows[0]) != d || rows[0].TriggerKey != designKey7 {
		t.Errorf("rows %+v, want one under %s with the triage Decision", rows, designKey7)
	}
}

// A Besluit the forge refuses starts nothing and gives nothing back.
func TestDesignPostFailureStartsNothing(t *testing.T) {
	t.Parallel()
	for _, answer := range []string{decision.AnswerHeadless, decision.AnswerHuman} {
		t.Run(answer, func(t *testing.T) {
			h, _ := designHarness(t, DesignVerdict{Answer: answer}, nil)
			p := h.poster(applyRepo)
			p.postErr = errors.New("forge down")
			if _, err := Apply(context.Background(), h.env, []Action{designDecideAction()}); err == nil {
				t.Error("Apply: nil error, want the failed Besluit post")
			}
			if len(h.history(t)) != 0 || len(h.wp.spawned) != 0 || len(p.labels) != 0 || p.status != "" {
				t.Errorf("rows %d, spawned %d, labels %q, status %q; want the issue untouched",
					len(h.history(t)), len(h.wp.spawned), p.labels, p.status)
			}
		})
	}
}

// The human Decision for two failed starts posts the prose decide put in ReasonArg.
func TestDesignStartsFailedApplies(t *testing.T) {
	t.Parallel()
	h, _ := designHarness(t, DesignVerdict{Answer: decision.AnswerHeadless}, nil)
	a := designDecideAction()
	d := wantDesignDecision(decision.AnswerHuman)
	a.Decision, a.ReasonArg = &d, designStartsFailed
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	checkGivenBack(t, h, designStartsFailed)
}
