package dispatch

import (
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// softwareInput is unitInput for a run of the software profile: its unit is measured but shared
// (claude runs in the devcontainer), so only a unit that is not running together with a forge that
// names no running session proves the agent gone (#1207).
func softwareInput(t *testing.T, u *workplace.UnitState, noSession bool) Input {
	t.Helper()
	in := unitInput(t, u, workplace.Waiting)
	repo := &in.Repos[0]
	rs := repo.Runs[5]
	rs.NoSession = noSession
	repo.Runs[5] = rs
	return in
}

// withEndingHandoff adds a Handoff that ends the chain, posted after the start of run 5.
func withEndingHandoff(in Input) Input {
	it := &in.Repos[0].Snapshot.Items[0]
	it.Comments = append(it.Comments, Comment{
		ID: 63, Author: "owner", CreatedAt: "2026-10-31T11:30:00Z",
		URL: "https://github.com/o/r/issues/7#issuecomment-63",
		Body: "\U0001F916 Handoff\nissue: #7\nworktree: /home/u/r/.claude/worktrees/issue-7-bouw-de-keten\n" +
			"branch: issue-7-bouw-de-keten\nanchor: 3f2a1bc\nnext: /lighthouse-close-issue 7\nwhen: now\n\n" +
			"```\nWorktree: /home/u/r/.claude/worktrees/issue-7-bouw-de-keten\nBranch: issue-7-bouw-de-keten\n" +
			"Doel: de keten afmaken.\nEerste stap: /lighthouse-close-issue 7\n```",
	})
	return in
}

// A software run whose unit is not running, while kenn-forge names no running session, is dead:
// it comes back in the tick that measures both, so its slot is free after it (#1207). Removing
// the NoSession branch of the unit rule leaves the run open and fails this test.
func TestSoftwareUnitGoneWithoutSessionReturnsRun(t *testing.T) {
	t.Parallel()
	got := returnsOf(Decide(softwareInput(t, &workplace.UnitState{Shared: true, Result: "exit-code"}, true)))
	if len(got) != 1 {
		t.Fatalf("want one return, got %+v", got)
	}
	a := got[0]
	if a.RunID != 5 || a.Reason != "reason_unit_gone" || a.ReasonArg != "result exit-code" || !a.Stop {
		t.Errorf("return = run %d reason %q arg %q stop %v", a.RunID, a.Reason, a.ReasonArg, a.Stop)
	}
}

// The same run with a Handoff that ends the chain closes as handoff, and that Handoff starts.
func TestSoftwareUnitGoneWithEndingHandoffClosesAsHandoff(t *testing.T) {
	t.Parallel()
	got := Decide(withEndingHandoff(softwareInput(t, &workplace.UnitState{Shared: true}, true)))
	var closed, started bool
	for _, a := range got {
		switch {
		case a.Kind == KindClose && a.RunID == 5 && a.Outcome == runs.Handoff:
			closed = true
		case a.Kind == KindStart && a.Command == "/lighthouse-close-issue 7":
			started = true
		case a.Kind == KindReturn:
			t.Errorf("a run with an ending handoff must not be returned: %+v", a)
		}
	}
	if !closed || !started {
		t.Fatalf("want close handoff and start of the handoff, got %+v", got)
	}
}

// A software run stays open on every sign of life or of an unreadable measure: the unit runs, the
// forge still names a session, one of the two reads failed (nil unit, NoSession false), or the run
// is younger than the grace. One of the two alone is never enough.
func TestSoftwareRunStaysOpen(t *testing.T) {
	t.Parallel()
	cases := map[string]Input{
		"unit active":       softwareInput(t, &workplace.UnitState{Shared: true, Active: true}, true),
		"forge has session": softwareInput(t, &workplace.UnitState{Shared: true}, false),
		"unit unreadable":   softwareInput(t, nil, true),
		"too young":         youngSoftwareInput(t),
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			requireOpen(t, Decide(withEndingHandoff(in)))
			requireOpen(t, Decide(in))
		})
	}
}

// requireOpen fails on any action that closes or returns a run.
func requireOpen(t *testing.T, got []Action) {
	t.Helper()
	for _, a := range got {
		if a.Kind == KindClose || a.Kind == KindReturn {
			t.Fatalf("run must stay open: %+v", a)
		}
	}
}

// The other profiles do not change: their unit alone still ends the run, whatever NoSession says.
func TestUnitGoneOtherProfileIgnoresSessions(t *testing.T) {
	t.Parallel()
	got := returnsOf(Decide(softwareInput(t, &workplace.UnitState{Result: "exit-code"}, false)))
	if len(got) != 1 || got[0].Reason != "reason_unit_gone" {
		t.Fatalf("want one reason_unit_gone return, got %+v", got)
	}
}

// A shared unit that stopped changes nothing for the tick until the forge also names no session,
// so the fingerprint keeps hashing it like a running one; only the pair wakes the tick.
func TestSoftwareUnitStopWakesTickOnlyWithNoSession(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	open := []runs.OpenRun{{ID: 5, Issue: 7, StartedAt: started}}
	pre := func(u *workplace.UnitState, none bool) Pre {
		return Pre{OpenRuns: open, Stands: map[int64]workplace.Stand{5: workplace.Waiting},
			Runs: map[int64]RunState{5: {Unit: u, NoSession: none}}}
	}
	stopped := &workplace.UnitState{Shared: true}
	if Fingerprint(pre(stopped, false)) != Fingerprint(pre(&workplace.UnitState{Shared: true, Active: true}, false)) {
		t.Error("a stopped shared unit with sessions must hash like a running one")
	}
	if Fingerprint(pre(stopped, true)) == Fingerprint(pre(stopped, false)) {
		t.Error("fingerprint unchanged after the forge named no session")
	}
}

// youngSoftwareInput is a software run with a stopped unit and no session, 30 seconds after its
// start: younger than unitGraceAge.
func youngSoftwareInput(t *testing.T) Input {
	t.Helper()
	in := softwareInput(t, &workplace.UnitState{Shared: true}, true)
	in.Now = in.Repos[0].History[0].StartedAt.Add(30 * time.Second)
	rs := in.Repos[0].Runs[5]
	rs.SessionAt = in.Now
	in.Repos[0].Runs[5] = rs
	return in
}
