package dispatch

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
)

// adoptInput is o/r with the adopt point decided by the agent over the job reflect, no issues.
func adoptInput(b *Brake) Input {
	in := Input{Now: scheduledNow, Brake: b, Repos: []RepoInput{{
		Snapshot: Snapshot{Version: SnapshotVersion, Repo: "o/r", GatheredAt: scheduledNow},
		Language: "nl", DefaultBranch: "main",
		Deciders:   map[string]decision.DeciderKind{decision.PointAdopt: decision.KindAgent},
		AdoptKinds: []string{"reflect"},
	}}}
	return in
}

// Without `adopt` in [decisions], or with human, nothing is planned: the behaviour of before the
// point. Red when the rule plans on a missing entry.
func TestAdoptDecideDefaultHuman(t *testing.T) {
	t.Parallel()
	for name, deciders := range map[string]map[string]decision.DeciderKind{
		"no entry": nil,
		"human":    {decision.PointAdopt: decision.KindHuman},
	} {
		t.Run(name, func(t *testing.T) {
			in := adoptInput(nil)
			in.Repos[0].Deciders = deciders
			if got := Decide(in); len(got) != 0 {
				t.Errorf("Decide = %+v, want nothing", got)
			}
		})
	}
}

// The agent over reflect plans one adopt_decide that carries the set and the language, and takes
// no slot (group 0). Red when the set is not copied or the language is missing.
func TestAdoptDecideAgent(t *testing.T) {
	t.Parallel()
	a := only(t, Decide(adoptInput(openBrakeWith(0, 0))))
	want := Action{Kind: KindAdoptDecide, Repo: "o/r", Language: "nl", Decider: "agent", AdoptKinds: []string{"reflect"}}
	if !reflect.DeepEqual(a, want) {
		t.Errorf("got %+v, want %+v (with zero slots: it takes none)", a, want)
	}
	if g := (planned{Action: a}).group(); g != 0 {
		t.Errorf("group = %d, want 0", g)
	}
}

// A repo whose [decisions] could not be read, or with no job that has a candidate form, plans none.
func TestAdoptDecideDecisionsDown(t *testing.T) {
	t.Parallel()
	in := adoptInput(nil)
	in.Repos[0].DecisionsErr = "decisions.toml: broken"
	if got := Decide(in); len(got) != 0 {
		t.Errorf("Decide = %+v, want nothing while [decisions] is down", got)
	}
}

func TestAdoptDecideNoKinds(t *testing.T) {
	t.Parallel()
	in := adoptInput(nil)
	in.Repos[0].AdoptKinds = nil
	if got := Decide(in); len(got) != 0 {
		t.Errorf("Decide = %+v, want nothing without kinds", got)
	}
}

// The pause and a closed usage brake drop adopt_decide, an open brake keeps it without counting a
// slot, and a scheduled finish of the same tick stays as it is. Red when apply lets it through a
// pause or a usage halt, or counts it as a start.
func TestBrakeHoldsAdoptDecide(t *testing.T) {
	t.Parallel()
	adopt := planned{Action: Action{Kind: KindAdoptDecide, Repo: "o/r"}}
	finish := planned{Action: Action{Kind: KindScheduledFinish, Repo: "o/r", Schedule: "codebase-map"}}
	start := planned{Action: Action{Kind: KindStart, Repo: "o/r", Issue: 1}}
	cases := []struct {
		name  string
		brake func(*Brake)
		want  []Kind
	}{
		{"open", func(*Brake) {}, []Kind{KindScheduledFinish, KindAdoptDecide, KindStart}},
		{"paused", func(b *Brake) { b.Paused = true }, []Kind{KindScheduledFinish}},
		{"usage halt", func(b *Brake) { b.SessionPct = 90 }, []Kind{KindScheduledFinish, KindDefer}},
		{"usage not measured", func(b *Brake) { b.UsageMeasured = false }, []Kind{KindScheduledFinish, KindDefer}},
		{"one slot left: the start still fits", func(b *Brake) { b.Slots, b.InUse = 1, 0 },
			[]Kind{KindScheduledFinish, KindAdoptDecide, KindStart}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := openBrake()
			c.brake(b)
			var got []Kind
			for _, p := range b.apply([]planned{finish, adopt, start}) {
				got = append(got, p.Kind)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("kinds = %v, want %v", got, c.want)
			}
		})
	}
}

// The adopt action comes after every scheduled finish of its repo, whatever the schedule name
// sorts as. Red when comparePlanned sorts it by schedule: "" goes before "codebase-map".
func TestAdoptDecideAfterScheduledFinish(t *testing.T) {
	t.Parallel()
	in := finishInput(30*time.Minute, 90*time.Minute)
	done(&in)
	r := finishRepo(&in)
	r.Deciders = map[string]decision.DeciderKind{decision.PointAdopt: decision.KindAgent}
	r.AdoptKinds = []string{"reflect"}
	if got, want := kinds(Decide(in)), []Kind{KindScheduledFinish, KindAdoptDecide}; !slices.Equal(got, want) {
		t.Errorf("kinds = %v, want %v", got, want)
	}
}
