package dispatch

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
)

// settleSummary is kind:reason:label per action, without the note_done of a Done run.
func settleSummary(got []Action) []string {
	out := []string{}
	for _, a := range got {
		if a.Kind != KindNoteDone {
			out = append(out, string(a.Kind)+":"+a.Reason+":"+a.Label)
		}
	}
	return out
}

const investigationSession = "22222222-2222-4333-8444-555555555555"

// investigatedBody is a 🤖 Onderzocht of session with label.
func investigatedBody(label, session string) string {
	return "🤖 Onderzocht\nlabel: " + label + "\ncause: x\nsession: " + session + "\n\nDoe y.\n\n<sub>session " + session + "</sub>"
}

// The label of an Onderzocht decides the label of the issue: needs_session stays needs_session, and a
// value the protocol does not know is needs_action, the label that asks a human to act. A label
// read from the wrong field, or passed on unchecked, turns a case red.
func TestInvestigateSettleInvestigatedLabel(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ field, want string }{
		{"needs_session", "needs_session"}, {"needs_action", "needs_action"}, {"needs_session", "needs_session"}, {"needs_action", "needs_action"},
		{"blocked_issue", "needs_action"}, {"", "needs_action"},
	} {
		in := loadInput(t, "investigate-settle-investigated")
		item7(&in).Comments[3].Body = investigatedBody(c.field, investigationSession)
		want := []string{"finish_investigated::" + c.want}
		if got := settleSummary(Decide(in)); !reflect.DeepEqual(got, want) {
			t.Errorf("label %q: Decide = %q, want %q", c.field, got, want)
		}
	}
}

// Only the run's own Onderzocht closes it: one with another session footer is not its verdict,
// and the run that is Done without its own ends as no handoff.
func TestInvestigateSettleInvestigatedOfOtherSession(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "investigate-settle-investigated")
	item7(&in).Comments[3].Body = investigatedBody("needs_action", "33333333-2222-4333-8444-555555555555")
	want := []string{"return:reason_no_handoff:"}
	if got := settleSummary(Decide(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("Decide = %q, want %q", got, want)
	}
}

// A run that posts both a Handoff and an Onderzocht gives the issue to the human: "a human has to
// act" is the safe reading of two verdicts that disagree.
func TestInvestigateSettleInvestigatedWinsOverHandoff(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "investigate-settle-handoff")
	ho := item7(&in).Comments[3]
	ho.ID, ho.CreatedAt = 66, "2026-10-31T11:10:00Z"
	item7(&in).Comments[3].Body = investigatedBody("needs_session", investigationSession)
	item7(&in).Comments = append(item7(&in).Comments, ho)
	want := []string{"finish_investigated::needs_session"}
	if got := settleSummary(Decide(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("Decide = %q, want %q", got, want)
	}
}

// The run's own Returned stands (an earlier tick posted it, its close failed): settle closes the
// run on it and posts no second Returned.
func TestInvestigateSettleOwnReturnedCloses(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "investigate-settle-no-handoff")
	item7(&in).Comments = append(item7(&in).Comments, Comment{ID: 65, Author: "lh-bot", CreatedAt: "2026-10-31T11:00:00Z",
		Body: "🤖 Teruggegeven\nreason: geen handoff of vraag\nsession: " + investigationSession + "\n\n<sub>session " + investigationSession + "</sub>"})
	got := Decide(in)
	i := slices.IndexFunc(got, func(a Action) bool { return a.Kind != KindNoteDone })
	if i < 0 || got[i].Kind != KindClose || got[i].Outcome != runs.Returned || got[i].RunID != 6 || len(got) != i+1 {
		t.Errorf("Decide = %+v, want only the close of run 6 as returned", got)
	}
}

// AC2 and Review Focus 3: without a measure of this tick (the node did not answer at all, so the
// run has no RunState), even a valid Handoff does not count.
func TestInvestigateSettleNoRunStateIsWrote(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "investigate-settle-handoff")
	delete(in.Repos[0].Runs, 6)
	want := []string{"return:reason_investigate_wrote:"}
	if got := settleSummary(Decide(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("Decide = %q, want %q", got, want)
	}
}

// A branch origin did not have at the start and still does not have is a measured value: an
// empty remote sha on both sides with the git measure set is no change, and the Handoff counts.
func TestInvestigateSettleBranchNotOnOriginIsMeasured(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "investigate-settle-handoff")
	row6(&in).MeasureRemoteSHA = ""
	st := in.Repos[0].Runs[6]
	st.After.RemoteSHA = ""
	in.Repos[0].Runs[6] = st
	want := []string{"close::", "start::"}
	if got := settleSummary(Decide(in)); !reflect.DeepEqual(got, want) {
		t.Errorf("Decide = %q, want %q", got, want)
	}
}

// Each of the three start columns must be known: one NULL is no measure of the start.
func TestInvestigateSettleOneStartColumnUnknownIsWrote(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"dirty", "unpushed"} {
		in := loadInput(t, "investigate-settle-handoff")
		if name == "dirty" {
			row6(&in).MeasureDirty = nil
		} else {
			row6(&in).MeasureUnpushed = nil
		}
		want := []string{"return:reason_investigate_wrote:"}
		if got := settleSummary(Decide(in)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s NULL: Decide = %q, want %q", name, got, want)
		}
	}
}

// The return of an investigation run never waits for an investigation of its own (§B4), and
// takes needs_action.
func TestInvestigateSettleReturnDoesNotAwait(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"investigate-settle-no-handoff", "investigate-settle-wrote-dirty"} {
		for _, a := range Decide(loadInput(t, name)) {
			if a.Kind == KindReturn && (a.AwaitInvestigation || ReturnLabelKey(a.Reason, a.Blocked) != "needs_action") {
				t.Errorf("%s: return %+v awaits or does not take needs_action", name, a)
			}
		}
	}
}

// finishInvestigated holds only for the token's own Onderzocht as the last protocol comment, with
// no open run and no blocking label: an Onderzocht of someone else is no verdict, and an issue
// that carries its needs_* label already only moves to To do.
func TestFinishInvestigatedOnlyOwnUnlabelled(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		mut  func(*Input)
		want []string
	}{
		{"own", func(*Input) {}, []string{"finish_investigated::needs_action"}},
		{"other author", func(in *Input) { item7(in).Comments[3].Author = "someone" }, []string{"idle::"}},
		{"labelled", func(in *Input) { item7(in).Labels = []string{"needs_action"} }, []string{"todo::"}},
		{"blocked external", func(in *Input) { item7(in).Labels = []string{"blocked_external"} }, []string{}},
		// settle decides an open run (here unmeasured); finishInvestigated adds nothing to it.
		{"open run", func(in *Input) { row6(in).Open, row6(in).EndedAt = true, time.Time{} }, []string{"return:reason_investigate_wrote:"}},
	}
	for _, c := range cases {
		in := loadInput(t, "investigate-settle-finish-investigated")
		c.mut(&in)
		if got := settleSummary(Decide(in)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: Decide = %q, want %q", c.name, got, c.want)
		}
	}
}

// row6 is the investigation run of the investigate-settle fixtures.
func row6(in *Input) *runs.Row { return &in.Repos[0].History[1] }

// A finish_investigated with its run labels the issue with Label, moves it to To do, ends the
// claude and closes the run as returned, in that order: a failed label leaves the run open, so
// settle reads its Onderzocht again.
func TestApplyFinishInvestigatedLabelsThenCloses(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	id := h.seedWorkplace(t, "ws-1", "key-1")
	a := Action{Kind: KindFinishInvestigated, Repo: applyRepo, Issue: 7, RunID: id, Label: "needs_session", End: true, Language: "nl"}
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got, want := h.log.all(), append(slices.Clone(giveBackCalls), "Kill"); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
	wantGivenBack(t, h.poster(applyRepo), "needs_session")
	if rows := h.history(t); rows[0].Open || rows[0].Outcome != runs.Returned {
		t.Errorf("row = %+v, want closed as returned", rows[0])
	}
}

func TestApplyFinishInvestigatedLabelFailsKeepsRunOpen(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	id := h.seedWorkplace(t, "ws-1", "key-1")
	h.poster(applyRepo).editErr = errors.New("label refused")
	a := Action{Kind: KindFinishInvestigated, Repo: applyRepo, Issue: 7, RunID: id, Label: "needs_action", End: true, Language: "nl"}
	if _, err := Apply(context.Background(), h.env, []Action{a}); err == nil {
		t.Fatal("Apply = nil, want the label error")
	}
	if rows := h.history(t); !rows[0].Open {
		t.Errorf("row = %+v, want still open", rows[0])
	}
}

// Without a run, finish_investigated only labels and moves the issue to To do: it posts nothing.
func TestApplyFinishInvestigatedWithoutRun(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	a := Action{Kind: KindFinishInvestigated, Repo: applyRepo, Issue: 7, Label: "needs_action", Language: "nl"}
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := h.log.all(); !reflect.DeepEqual(got, needsActionGiveBackCalls) {
		t.Errorf("calls = %q, want %q", got, needsActionGiveBackCalls)
	}
	wantGivenBack(t, h.poster(applyRepo), "needs_action")
}
