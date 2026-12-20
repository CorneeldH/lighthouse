// Package steer builds the Steer report: per component the stand, the log of every machine and what it
// prevents. It is pure: the caller reads the files and the hub database and passes them in.
package steer

import (
	"cmp"
	"slices"
	"strconv"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hubsync"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// Scopes of a report.
const (
	ScopeHub   = "hub"   // [hub.machines] set: all machines
	ScopeWork  = "work"  // [hub] url set: this machine only, hub named
	ScopeLocal = "local" // no hub
)

// StaleAfter is the age of a last sent from which a machine counts as stale.
const StaleAfter = 24 * time.Hour

// MaxEntries is the number of entries kept per component.
const MaxEntries = 50

// Kinds and stands of a row.
const (
	KindComponent = "component"
	KindFlag      = "flag"
	KindBase      = "base"
	standBase     = "base"
)

// SteerMachine is one machine of the machine line.
type SteerMachine struct {
	Name     string     `json:"name"`
	Own      bool       `json:"own"`       // this machine: no last sent
	LastSent *time.Time `json:"last_sent"` // nil and !Own: never sent
	Stale    bool       `json:"stale"`     // LastSent older than StaleAfter at Now
}

// SteerMachineCount is the line count of one machine for one component.
type SteerMachineCount struct {
	Machine string `json:"machine"`
	Count   *int   `json:"count"` // nil: no lines for this component
}

// SteerEntry is one log line of one machine.
type SteerEntry struct {
	Machine   string    `json:"machine"`
	Component string    `json:"component"`
	At        time.Time `json:"at"`
	Line      string    `json:"line"`
}

// SteerRow is one component, flag or base component.
type SteerRow struct {
	Name         string              `json:"name"`
	Kind         string              `json:"kind"`  // component | flag | base
	Stand        string              `json:"stand"` // off/log/on, true/false for a flag, base
	Log          []SteerMachineCount `json:"log"`   // machines that sent lines for this repo, by name; [] when none sent
	Catches      *int                `json:"catches"`
	Prevents     string              `json:"prevents"`
	Entries      []SteerEntry        `json:"entries"` // newest MaxEntries, newest first
	EntriesTotal int                 `json:"entries_total"`
}

// SteerReport is the whole report of one repo.
type SteerReport struct {
	Repo        string         `json:"repo"`
	Level       string         `json:"level"`
	LevelSource string         `json:"level_source"`
	Installed   bool           `json:"installed"`
	Scope       string         `json:"scope"`
	Hub         string         `json:"hub"` // url, scope work only
	Machines    []SteerMachine `json:"machines"`
	Notes       []string       `json:"notes"`
	Rows        []SteerRow     `json:"rows"` // components, flags, base, each sorted by name
}

// Input is everything Build reads.
type Input struct {
	Repo               string
	Level              levelreport.LevelReport
	Scope, Hub         string
	Now                time.Time
	OwnName            string
	OwnCounts          map[string]int
	OwnEntries         map[string][]levellog.Entry   // all lines, newest first, per component
	HubMachines        []store.MachineSeen           // table hub_machines (scope hub)
	ConfiguredMachines []string                      // names under [hub.machines] (scope hub)
	HubCounts          map[string]map[string]int     // component -> machine -> count, without the own machine
	HubEntries         map[string][]hubsync.HubEntry // per component
	Notes              []string
}

// Build makes the report. It never returns a nil slice.
func Build(in Input) SteerReport {
	rep := SteerReport{
		Repo: in.Repo, Level: in.Level.Level, LevelSource: in.Level.LevelSource, Installed: in.Level.Installed,
		Scope: in.Scope, Hub: in.Hub, Machines: machines(in), Notes: append([]string{}, in.Notes...), Rows: []SteerRow{},
	}
	if !in.Level.Installed {
		return rep
	}
	counts := allCounts(in)
	senders := senderNames(counts)
	for _, d := range rowDefs(in.Level) {
		rep.Rows = append(rep.Rows, buildRow(in, d, counts, senders))
	}
	return rep
}

type rowDef struct{ name, kind, stand string }

// rowDefs lists components, flags and base components, each sorted by name.
func rowDefs(l levelreport.LevelReport) []rowDef {
	var comps, flags, base []rowDef
	for _, c := range l.Components {
		if c.Base {
			base = append(base, rowDef{c.Name, KindBase, standBase})
		} else {
			comps = append(comps, rowDef{c.Name, KindComponent, string(c.Stand)})
		}
	}
	for _, f := range l.Flags {
		flags = append(flags, rowDef{f.Name, KindFlag, strconv.FormatBool(f.Value)})
	}
	var out []rowDef
	for _, g := range [][]rowDef{comps, flags, base} {
		slices.SortFunc(g, func(a, b rowDef) int { return cmp.Compare(a.name, b.name) })
		out = append(out, g...)
	}
	return out
}

func buildRow(in Input, d rowDef, counts map[string]map[string]int, senders []string) SteerRow {
	row := SteerRow{Name: d.name, Kind: d.kind, Stand: d.stand, Prevents: in.Level.Prevents[d.name],
		Log: []SteerMachineCount{}, Entries: entries(in, d.name)}
	for _, m := range senders {
		mc := SteerMachineCount{Machine: m}
		if n := counts[d.name][m]; n > 0 {
			mc.Count = &n
			row.EntriesTotal += n
		}
		row.Log = append(row.Log, mc)
	}
	return row
}

// allCounts is component -> machine -> count, the own machine once under OwnName.
func allCounts(in Input) map[string]map[string]int {
	out := map[string]map[string]int{}
	add := func(comp, machine string, n int) {
		if n <= 0 {
			return
		}
		if out[comp] == nil {
			out[comp] = map[string]int{}
		}
		out[comp][machine] = n
	}
	for comp, byMachine := range in.HubCounts {
		for m, n := range byMachine {
			if m != in.OwnName {
				add(comp, m, n)
			}
		}
	}
	for comp, n := range in.OwnCounts {
		add(comp, in.OwnName, n)
	}
	return out
}

// senderNames are the machines with lines in any component, by name.
func senderNames(counts map[string]map[string]int) []string {
	set := map[string]bool{}
	for _, byMachine := range counts {
		for m := range byMachine {
			set[m] = true
		}
	}
	out := make([]string, 0, len(set))
	for m := range set {
		out = append(out, m)
	}
	slices.Sort(out)
	return out
}

// entries merges the own and the hub lines of one component, newest first, cut at MaxEntries.
func entries(in Input, comp string) []SteerEntry {
	out := []SteerEntry{}
	for _, e := range in.OwnEntries[comp] {
		out = append(out, SteerEntry{Machine: in.OwnName, Component: comp, At: e.At, Line: e.Line})
	}
	for _, e := range in.HubEntries[comp] {
		if e.Machine != in.OwnName {
			out = append(out, SteerEntry{Machine: e.Machine, Component: comp, At: e.At, Line: e.Line})
		}
	}
	slices.SortStableFunc(out, func(a, b SteerEntry) int { return b.At.Compare(a.At) })
	if len(out) > MaxEntries {
		out = out[:MaxEntries]
	}
	return out
}

// machines is the machine line: the own machine first, then the others by name.
func machines(in Input) []SteerMachine {
	out := []SteerMachine{{Name: in.OwnName, Own: true}}
	if in.Scope != ScopeHub {
		return out
	}
	seen := map[string]*time.Time{}
	for _, n := range in.ConfiguredMachines {
		seen[n] = nil
	}
	for _, m := range in.HubMachines {
		seen[m.Machine] = m.LastSent
	}
	for _, byMachine := range in.HubCounts {
		for n := range byMachine {
			if _, ok := seen[n]; !ok {
				seen[n] = nil
			}
		}
	}
	delete(seen, in.OwnName)
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		m := SteerMachine{Name: n, LastSent: seen[n]}
		m.Stale = m.LastSent != nil && in.Now.Sub(*m.LastSent) > StaleAfter
		out = append(out, m)
	}
	return out
}
