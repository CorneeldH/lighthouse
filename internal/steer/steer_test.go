package steer

import (
	"fmt"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hubsync"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	repo     = "r"
	own      = "me"
	compA    = "a"
	compB    = "b"
	compBase = "run.sh"
)

var now = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func level() levelreport.LevelReport {
	return levelreport.LevelReport{
		Installed: true, Level: "standard", LevelSource: "installed",
		Components: []levelreport.Component{
			{Name: compA, Stand: levels.StandLog},
			{Name: compBase, Stand: levels.StandOn, Base: true},
			{Name: compB, Stand: levels.StandOn},
		},
		Flags:    []levelreport.Flag{{Name: "f", Value: true}},
		Prevents: map[string]string{compA: "pa", compBase: "pr", "f": "pf"},
	}
}

func row(t *testing.T, r SteerReport, name string) SteerRow {
	t.Helper()
	for _, x := range r.Rows {
		if x.Name == name {
			return x
		}
	}
	t.Fatalf("no row %s", name)
	return SteerRow{}
}

func TestBuildRowOrderAndKinds(t *testing.T) {
	r := Build(Input{Repo: repo, Level: level(), Scope: ScopeLocal, Now: now, OwnName: own})
	var got []string
	for _, x := range r.Rows {
		got = append(got, x.Kind+":"+x.Name+":"+x.Stand)
	}
	want := []string{"component:a:log", "component:b:on", "flag:f:true", "base:run.sh:base"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	b := row(t, r, compBase)
	if b.Catches != nil || b.Prevents != "pr" {
		t.Fatalf("base row %+v", b)
	}
}

func TestBuildKeepsOtherMachineWhenStandIsOn(t *testing.T) {
	r := Build(Input{Repo: repo, Level: level(), Scope: ScopeHub, Now: now, OwnName: own,
		HubCounts: map[string]map[string]int{compB: {"other": 4}}})
	b := row(t, r, compB)
	if len(b.Log) != 1 || b.Log[0].Machine != "other" || *b.Log[0].Count != 4 || b.EntriesTotal != 4 {
		t.Fatalf("%+v", b)
	}
}

func TestBuildNoLinesIsNilCount(t *testing.T) {
	r := Build(Input{Repo: repo, Level: level(), Scope: ScopeHub, Now: now, OwnName: own,
		HubCounts: map[string]map[string]int{compA: {"B": 2}}})
	bRow := row(t, r, compB)
	if len(bRow.Log) != 1 || bRow.Log[0].Machine != "B" || bRow.Log[0].Count != nil {
		t.Fatalf("%+v", bRow.Log)
	}
	if c := row(t, r, compA).Log[0].Count; c == nil || *c != 2 {
		t.Fatal("count a")
	}
}

func TestBuildNeverSent(t *testing.T) {
	r := Build(Input{Repo: repo, Level: level(), Scope: ScopeHub, Now: now, OwnName: own,
		ConfiguredMachines: []string{"ghost"}})
	var found bool
	for _, m := range r.Machines {
		if m.Name == "ghost" {
			found = true
			if m.LastSent != nil || m.Own || m.Stale {
				t.Fatalf("%+v", m)
			}
		}
	}
	if !found {
		t.Fatal("ghost missing")
	}
}

func TestBuildStale(t *testing.T) {
	old, fresh := now.Add(-25*time.Hour), now.Add(-23*time.Hour)
	r := Build(Input{Repo: repo, Level: level(), Scope: ScopeHub, Now: now, OwnName: own,
		HubMachines: []store.MachineSeen{{Machine: "old", LastSent: &old}, {Machine: "fresh", LastSent: &fresh}}})
	st := map[string]bool{}
	for _, m := range r.Machines {
		st[m.Name] = m.Stale
	}
	if !st["old"] || st["fresh"] {
		t.Fatalf("%v", st)
	}
}

func TestBuildOwnMachineNeverStale(t *testing.T) {
	old := now.Add(-72 * time.Hour)
	r := Build(Input{Repo: repo, Level: level(), Scope: ScopeHub, Now: now, OwnName: own,
		HubMachines: []store.MachineSeen{{Machine: own, LastSent: &old}}})
	n := 0
	for _, m := range r.Machines {
		if m.Name == own {
			n++
			if !m.Own || m.Stale || m.LastSent != nil {
				t.Fatalf("%+v", m)
			}
		}
	}
	if n != 1 {
		t.Fatalf("own machine %d times", n)
	}
}

func TestBuildCatchesNil(t *testing.T) {
	r := Build(Input{Repo: repo, Level: level(), Scope: ScopeLocal, Now: now, OwnName: own})
	for _, x := range r.Rows {
		if x.Catches != nil {
			t.Fatal(x.Name)
		}
	}
}

func TestBuildEntriesCapped(t *testing.T) {
	var es []levellog.Entry
	for i := range 60 {
		es = append(es, levellog.Entry{Component: compA, At: now.Add(-time.Duration(i) * time.Minute), Line: fmt.Sprint(i)})
	}
	r := Build(Input{Repo: repo, Level: level(), Scope: ScopeLocal, Now: now, OwnName: own,
		OwnCounts: map[string]int{compA: 60}, OwnEntries: map[string][]levellog.Entry{compA: es}})
	a := row(t, r, compA)
	if len(a.Entries) != MaxEntries || a.EntriesTotal != 60 || a.Entries[0].Line != "0" || a.Entries[0].Machine != own {
		t.Fatalf("%d %d", len(a.Entries), a.EntriesTotal)
	}
}

func TestBuildWorkScopeOwnOnly(t *testing.T) {
	r := Build(Input{Repo: repo, Level: level(), Scope: ScopeWork, Hub: "https://h", Now: now, OwnName: own,
		OwnCounts: map[string]int{compA: 1}})
	if r.Hub != "https://h" || len(r.Machines) != 1 || !r.Machines[0].Own {
		t.Fatalf("%+v", r)
	}
}

func TestBuildNotInstalled(t *testing.T) {
	r := Build(Input{Repo: repo, Scope: ScopeLocal, Now: now, OwnName: own})
	if r.Installed || r.Rows == nil || len(r.Rows) != 0 || r.Machines == nil || r.Notes == nil {
		t.Fatalf("%+v", r)
	}
}

func TestBuildOwnMachineInHubScope(t *testing.T) {
	r := Build(Input{Repo: repo, Level: level(), Scope: ScopeHub, Now: now, OwnName: own,
		OwnCounts:  map[string]int{compA: 3},
		HubCounts:  map[string]map[string]int{compA: {own: 3, "x": 1}},
		HubEntries: map[string][]hubsync.HubEntry{compA: {{Component: compA, Machine: own, At: now, Line: "dup"}}},
		OwnEntries: map[string][]levellog.Entry{compA: {{Component: compA, At: now, Line: "mine"}}}})
	a := row(t, r, compA)
	if len(a.Log) != 2 || a.Log[0].Machine != own || a.EntriesTotal != 4 || len(a.Entries) != 1 {
		t.Fatalf("%+v", a)
	}
}

func TestBuildEntriesInterleaveAcrossMachines(t *testing.T) {
	at := func(m int) time.Time { return now.Add(-time.Duration(m) * time.Minute) }
	r := Build(Input{Repo: repo, Level: level(), Scope: ScopeHub, Now: now, OwnName: own,
		OwnCounts: map[string]int{compA: 2}, HubCounts: map[string]map[string]int{compA: {"x": 2}},
		OwnEntries: map[string][]levellog.Entry{compA: {{At: at(1), Line: "o1"}, {At: at(3), Line: "o3"}}},
		HubEntries: map[string][]hubsync.HubEntry{compA: {{Machine: "x", At: at(2), Line: "x2"}, {Machine: "x", At: at(4), Line: "x4"}}}})
	var got []string
	for _, e := range row(t, r, compA).Entries {
		got = append(got, e.Line)
	}
	if fmt.Sprint(got) != "[o1 x2 o3 x4]" {
		t.Fatalf("got %v", got)
	}
}

func TestBuildZeroCountIsNotASender(t *testing.T) {
	r := Build(Input{Repo: repo, Level: level(), Scope: ScopeHub, Now: now, OwnName: own,
		OwnCounts: map[string]int{compA: 0}, HubCounts: map[string]map[string]int{compA: {"z": 0, "y": 1}}})
	a := row(t, r, compA)
	if len(a.Log) != 1 || a.Log[0].Machine != "y" {
		t.Fatalf("%+v", a.Log)
	}
	if len(row(t, r, compB).Log) != 1 || row(t, r, compB).Log[0].Count != nil {
		t.Fatal("count must be nil")
	}
}

func TestBuildCountOnlyMachineIsNeverSent(t *testing.T) {
	in := Input{Repo: repo, Level: level(), Scope: ScopeHub, Now: now, OwnName: own,
		HubCounts: map[string]map[string]int{compA: {"w": 1}}}
	var w *SteerMachine
	for _, m := range Build(in).Machines {
		if m.Name == "w" {
			w = &m
		}
	}
	if w == nil || w.LastSent != nil || w.Own {
		t.Fatalf("%+v", w)
	}
	in.Scope = ScopeWork
	if n := len(Build(in).Machines); n != 1 {
		t.Fatalf("work scope machines %d", n)
	}
}
