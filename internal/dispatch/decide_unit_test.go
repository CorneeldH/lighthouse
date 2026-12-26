package dispatch

import (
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
