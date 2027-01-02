package dispatch

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// investigateSummary is kind:trigger_key per action: an investigation start shows its key, a
// finish_return an empty one.
func investigateSummary(got []Action) []string {
	out := []string{}
	for _, a := range got {
		out = append(out, string(a.Kind)+":"+a.TriggerKey)
	}
	return out
}

// AC5, both sides of the window: a Handoff posted between the start and the end of the
// investigation run (bounds included) is the investigation's, so the return after it goes to the
// human; one posted just before its start or just after its end is another Handoff, and the
// return is investigated. Reading the window as open on either side turns a boundary case red;
// dropping it turns the inside case red.
func TestInvestigateHandoffWindowBothSides(t *testing.T) {
	t.Parallel()
	handoffAt := time.Date(2026, 10, 31, 9, 50, 0, 0, time.UTC)
	cases := []struct {
		name       string
		start, end time.Time
		want       []string
	}{
		{"inside", handoffAt.Add(-10 * time.Minute), handoffAt.Add(5 * time.Minute), []string{"finish_return:"}},
		{"at start", handoffAt, handoffAt.Add(5 * time.Minute), []string{"finish_return:"}},
		{"at end", handoffAt.Add(-10 * time.Minute), handoffAt, []string{"finish_return:"}},
		{"open run row", handoffAt.Add(-10 * time.Minute), time.Time{}, []string{"finish_return:"}},
		{"before start", handoffAt.Add(time.Second), handoffAt.Add(5 * time.Minute), []string{"start:investigate:67"}},
		{"after end", handoffAt.Add(-10 * time.Minute), handoffAt.Add(-time.Second), []string{"start:investigate:67"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := loadInput(t, "investigate-after-investigation-handoff")
			row := &in.Repos[0].History[1]
			if row.Trigger != triggerInvestigate {
				t.Fatalf("row 6 = %+v, want the investigation run", row)
			}
			row.StartedAt, row.EndedAt = c.start, c.end
			if got := investigateSummary(Decide(in)); !reflect.DeepEqual(got, c.want) {
				t.Errorf("Decide = %q, want %q", got, c.want)
			}
		})
	}
}

// Review Focus 5: a closed brake (usage, slots, pause) holds the investigation back without a
// label or a finish_return, the next tick with the brake open starts it exactly once, and once
// its run is claimed no rule starts it again. A finishReturn before investigate turns the first
// tick red; a key that is not spent by the claim turns the last tick red.
func TestInvestigateWaitsForTheBrakeThenStartsOnce(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"investigate-brake-usage", "investigate-brake-slots", "investigate-brake-paused"} {
		t.Run(name, func(t *testing.T) {
			in := loadInput(t, name)
			for _, a := range Decide(in) {
				if a.Kind != KindDefer {
					t.Fatalf("closed brake: action %+v, want only a defer (or nothing for a pause)", a)
				}
			}
			in.Brake = nil
			got := Decide(in)
			if s := investigateSummary(got); !reflect.DeepEqual(s, []string{"start:investigate:63"}) {
				t.Fatalf("open brake: Decide = %q, want one investigation start", s)
			}
			// The claim spends investigate:63, and announce puts the 🚀 on the Returned.
			item7(&in).Comments[1].Rocket = true
			r := &in.Repos[0]
			r.History = append(r.History, runs.Row{ID: 6, Issue: 7, SessionID: "66666666-2222-4333-8444-555555555555",
				Mode: modeStart, Trigger: triggerInvestigate, TriggerKey: "investigate:63", Attempt: 1,
				Branch: got[0].Branch, StartedAt: in.Now, Open: true})
			if s := investigateSummary(Decide(in)); len(s) != 0 {
				t.Errorf("after the claim: Decide = %q, want nothing (run open)", s)
			}
		})
	}
}

// The returns apply posts and gives back itself are no tick Returned (§B1): when their label
// write failed, finishReturn finishes them as before and no investigation starts. A give-back
// a human chose on a hands Question is not investigated either.
func TestInvestigateSkipsReturnsApplyPosts(t *testing.T) {
	t.Parallel()
	text := func(key, arg string) string { return reasonText(Action{Reason: key, ReasonArg: arg, Language: "nl"}) }
	cases := []struct {
		name   string
		body   string
		rows   []runs.Row
		reason string
	}{
		{"own work", protocol.RenderReturned(text("reason_own_work", "x"), noAnswerSession, "", "", "nl", false), nil, "reason_own_work"},
		{"start failed", protocol.RenderReturned(text("reason_start_failed", "x"), noAnswerSession, "", "", "nl", false), nil, "reason_start_failed"},
		{"recover", protocol.RenderReturned(text("reason_pusher_no_after", "cd x && git push"), "", "", "", "nl", false), nil, "reason_pusher_no_after"},
		{"human no", protocol.RenderReturned(text("reason_decision_no", "geen secrets"), "", "", "", "nl", false), nil, "reason_decision_no"},
		{"human no at the ceiling", protocol.RenderReturned(text("reason_decision_no_ceiling", "geen secrets"), "", "", "", "nl", false), nil,
			"reason_decision_no_ceiling"},
		{"pusher red", "🤖 Teruggegeven\nreason: " + text("reason_pusher_red", "policy") + "\nbranch: issue-7-bouw-de-keten\nstep: policy", nil, "reason_pusher_red"},
		{"fix-pr start never claimed", protocol.RenderReturned(text("reason_pr_red", ""), "", "", "", "nl", false),
			[]runs.Row{{ID: 5, Issue: 7, SessionID: noAnswerSession, Trigger: triggerHandoff, TriggerKey: "start:7",
				Branch: "issue-7-bouw-de-keten", Outcome: runs.Handoff, Reason: "fixpr:12:abc123"}}, "reason_pr_red"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := loadInput(t, "investigate-bad-handoff-no-row")
			it := item7(&in)
			it.Comments = []Comment{{ID: 63, Author: "lh-bot", Body: c.body, CreatedAt: "2026-10-31T10:05:00Z"}}
			in.Repos[0].History = c.rows
			got := Decide(in)
			if len(got) != 1 || got[0].Kind != KindFinishReturn || got[0].Reason != c.reason {
				t.Errorf("Decide = %+v, want one finish_return of %s", got, c.reason)
			}
		})
	}
	// The give-back of a hands Question, re-read after its label write failed.
	in := loadInput(t, "answer-controller-giveback-b")
	it := item7(&in)
	it.Comments = append(it.Comments, Comment{ID: 99, Author: "lh-bot", CreatedAt: "2026-10-31T11:59:00Z",
		Body: protocol.RenderReturned(text("reason_permission", ""), "", "", "", "nl", false)})
	got := Decide(in)
	if len(got) != 1 || got[0].Kind != KindFinishReturn {
		t.Errorf("give-back re-read: Decide = %+v, want one finish_return", got)
	}
}

// noAnswerSession is a session no run of the fixture has.
const noAnswerSession = "99999999-2222-4333-8444-555555555555"

// The Returned decide posts carries AwaitInvestigation exactly when it meets §B1: the give-back a
// human chose on a hands Question never does.
func TestInvestigateGiveBackDoesNotAwait(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"answer-controller-giveback-b", "answer-controller-giveback-text"} {
		for _, a := range Decide(loadInput(t, name)) {
			if a.Kind == KindReturn && a.AwaitInvestigation {
				t.Errorf("%s: %+v awaits an investigation, want the give-back of now", name, a)
			}
		}
	}
}

// A tick's own 🤖 Onderzocht as the last protocol comment waits for its label like a Returned:
// the idle net does not count it. Dropping the check gives an idle mark. idle is asked directly:
// in Decide, finishInvestigated comes before it and gives this issue its label.
func TestIdleLeavesOwnInvestigatedAlone(t *testing.T) {
	t.Parallel()
	in := idleInput(t, 0)
	item7(&in).Comments = []Comment{started, {ID: 62, Author: "lh-bot", CreatedAt: "2026-10-31T11:00:00Z",
		Body: protocol.RenderInvestigated("needs_action", "secret ontbreekt", "Zet de secret.", "", "nl")}}
	repo := in.Repos[0]
	it := repo.Snapshot.Items[0]
	c := issueCtx{repo: repo, it: it, hs: headers(it), base: Action{Repo: repo.Snapshot.Repo, Issue: it.Issue, Language: "nl"}, now: in.Now}
	if p, ok := c.idle(); ok {
		t.Errorf("idle = %+v, want nothing", p.Action)
	}
}

func TestTriggerCommentInvestigatePrefix(t *testing.T) {
	t.Parallel()
	if id, ok := triggerComment("investigate:63"); !ok || id != 63 {
		t.Errorf("triggerComment(investigate:63) = %d, %v; want 63, true", id, ok)
	}
}

// A Returned that waits for its investigation posts the comment and closes the run, but sets no
// label and leaves the board status alone; without the flag the give-back of now holds.
func TestApplyReturnAwaitingInvestigationSetsNothing(t *testing.T) {
	t.Parallel()
	for _, await := range []bool{true, false} {
		h := newHarness(t)
		a := returnRun(h.seed(t, 7, oldSession, "start:7", ""))
		a.AwaitInvestigation = await
		if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
			t.Fatalf("await %v: Apply: %v", await, err)
		}
		p := h.poster(applyRepo)
		if len(p.bodies) != 1 {
			t.Errorf("await %v: posted %d, want the Returned", await, len(p.bodies))
		}
		if await {
			if p.labels != nil || p.sets != nil {
				t.Errorf("await: labels %q, board %q; want neither", p.labels, p.sets)
			}
		} else {
			wantGivenBack(t, p, "needs_action")
		}
		if rows := h.history(t); rows[0].Open || rows[0].Outcome != runs.Returned {
			t.Errorf("await %v: row = %+v, want closed as returned", await, rows[0])
		}
	}
}
