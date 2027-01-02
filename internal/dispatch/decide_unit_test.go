package dispatch

import (
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// unitInput is silent-forge-fallback with a unit measured on run 5, which stands Working and has
// run for 2 hours with a session only 5 minutes silent: no time rule holds, only the unit can
// end it.
func unitInput(t *testing.T, u *workplace.UnitState, stand workplace.Stand) Input {
	t.Helper()
	in := loadInput(t, "silent-forge-fallback")
	in.Now = time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	repo := &in.Repos[0]
	repo.Stands[5] = stand
	repo.Runs[5] = RunState{SessionAt: in.Now.Add(-5 * time.Minute), Unit: u}
	return in
}

func returnsOf(got []Action) []Action {
	var out []Action
	for _, a := range got {
		if a.Kind == KindReturn {
			out = append(out, a)
		}
	}
	return out
}

// A run whose unit is gone comes back in the tick that measures it, without waiting for max_wait
// (#1159). Removing the unitGone rule leaves the run open and fails this test.
func TestUnitGoneReturnsRun(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		unit   workplace.UnitState
		reason string
		arg    string
	}{
		{"oom with limit", workplace.UnitState{Result: "oom-kill", MemoryMax: 8 << 30}, "reason_unit_oom", "MemoryMax=8G"},
		{"oom without limit", workplace.UnitState{Result: "oom-kill"}, "reason_unit_oom", ""},
		{"exit code", workplace.UnitState{Result: "exit-code"}, "reason_unit_gone", "result exit-code"},
		{"not found", workplace.UnitState{}, "reason_unit_gone", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := c.unit
			got := returnsOf(Decide(unitInput(t, &u, workplace.Working)))
			if len(got) != 1 {
				t.Fatalf("want one return, got %+v", got)
			}
			a := got[0]
			if a.RunID != 5 || a.Reason != c.reason || a.ReasonArg != c.arg || !a.Stop {
				t.Errorf("return = run %d reason %q arg %q stop %v, want run 5 %q %q stop", a.RunID, a.Reason, a.ReasonArg, a.Stop, c.reason, c.arg)
			}
		})
	}
}

// A run that is only long busy or waits on a human has a running unit: it never counts as dead.
// An unmeasured unit (nil) says nothing either. Both stay open.
func TestUnitAliveOrUnmeasuredKeepsRun(t *testing.T) {
	t.Parallel()
	for name, u := range map[string]*workplace.UnitState{
		"active":     {Active: true},
		"unmeasured": nil,
	} {
		for _, stand := range []workplace.Stand{workplace.Working, workplace.Waiting} {
			t.Run(name+"/"+stand.String(), func(t *testing.T) {
				if got := returnsOf(Decide(unitInput(t, u, stand))); len(got) != 0 {
					t.Fatalf("a live or unmeasured run must stay open: %+v", got)
				}
			})
		}
	}
}

// A unit that is not running yet in the first minute after the start, or that stopped after the
// agent finished (stand Done), is the normal course of a run, not a death.
func TestUnitInactiveNormalCourse(t *testing.T) {
	t.Parallel()
	t.Run("just started", func(t *testing.T) {
		in := unitInput(t, &workplace.UnitState{}, workplace.Working)
		in.Now = in.Repos[0].History[0].StartedAt.Add(30 * time.Second)
		in.Repos[0].Runs[5] = RunState{SessionAt: in.Now, Unit: &workplace.UnitState{}}
		for _, a := range returnsOf(Decide(in)) {
			if a.Reason == "reason_unit_gone" || a.Reason == "reason_unit_oom" {
				t.Fatalf("a run younger than the grace must stay: %+v", a)
			}
		}
	})
	t.Run("agent done", func(t *testing.T) {
		for _, a := range returnsOf(Decide(unitInput(t, &workplace.UnitState{Result: "success"}, workplace.Done))) {
			if a.Reason == "reason_unit_gone" || a.Reason == "reason_unit_oom" {
				t.Fatalf("a Done run is judged by the handoff rules: %+v", a)
			}
		}
	})
}

// A unit that stops changes no stand, so the fingerprint must see it, else the tick does not
// gather and Decide never runs; the first minute after the start is a boundary the tick wakes at.
func TestUnitStopWakesTick(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	open := []runs.OpenRun{{ID: 5, Issue: 7, StartedAt: started}}
	pre := func(u *workplace.UnitState) Pre {
		return Pre{OpenRuns: open, Stands: map[int64]workplace.Stand{5: workplace.Working},
			Runs: map[int64]RunState{5: {Unit: u}}}
	}
	if Fingerprint(pre(&workplace.UnitState{Active: true})) == Fingerprint(pre(&workplace.UnitState{})) {
		t.Error("fingerprint unchanged after the unit stopped")
	}
	if Fingerprint(pre(nil)) != Fingerprint(pre(&workplace.UnitState{Active: true})) {
		t.Error("an active or unmeasured unit must hash alike")
	}
	d := hostconfig.Dispatch{MaxWait: time.Hour}
	got := Boundaries(d, open, map[int64]RunState{5: {Unit: &workplace.UnitState{}}}, nil, started.Add(time.Second))
	if !containsTime(got, started.Add(unitGraceAge)) {
		t.Errorf("no boundary at the end of the unit grace in %v", got)
	}
}
