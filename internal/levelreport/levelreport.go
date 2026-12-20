// Package levelreport builds the report behind `lighthouse level`: the level of the repo, the
// stand of every component and how often the components on `log` would have reported. The CLI
// renders it as text and the server as JSON; it only reads.
package levelreport

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/initcmd"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/version"
	"github.com/CorneeldH/lighthouse/pack"
)

// Component is one component with its stand.
type Component struct {
	Name  string       `json:"name"`
	Stand levels.Stand `json:"stand"`
	Base  bool         `json:"base"`            // a base component is no choice
	Count *int         `json:"count,omitempty"` // only for stand log
}

// Flag is one flag of the level with its value.
type Flag struct {
	Name  string `json:"name"`
	Value bool   `json:"value"`
}

// LevelReport is what a repo installed and what the log stands counted.
type LevelReport struct {
	Installed        bool        `json:"installed"`
	Level            string      `json:"level"`
	LevelSource      string      `json:"level_source"`  // "installed" for an installed repo (Level is the installed level), else "toml" or "default"
	Since            string      `json:"since"`         // RFC3339 from components.toml; "" when not installed
	CountedSince     string      `json:"counted_since"` // RFC3339 the counts start at; "" when not installed
	Components       []Component `json:"components"`    // sorted by name; [] when not installed
	ComponentsOn     int         `json:"components_on"`
	Unmeasured       []string    `json:"unmeasured"`
	CoreGateWarnings []string    `json:"core_gate_warnings"`
	Flags            []Flag      `json:"flags"` // sorted by name; [] when not installed

	// Prevents is what each component prevents, merged over the files; no part of the JSON.
	Prevents map[string]string `json:"-"`
}

// Build reads the repo at root. A zero since counts from the Since of components.toml.
func Build(root string, since time.Time) (LevelReport, error) {
	tomlLevel, over, err := levelConfig(root)
	if err != nil {
		return LevelReport{}, err
	}
	installed, found, err := levels.ReadInstalled(root)
	if err != nil {
		return LevelReport{}, err
	}
	level, source := pickLevel(tomlLevel, installed.Level)
	files, err := initcmd.CheckLevel(pack.Files, version.String(), level, over, installedPackages(root))
	if err != nil {
		return LevelReport{}, err
	}
	rep := LevelReport{
		Level: level, LevelSource: source,
		Components: []Component{}, Unmeasured: []string{}, CoreGateWarnings: []string{}, Flags: []Flag{},
	}
	if !found {
		return rep, nil
	}
	return fill(rep, root, installed, files, since)
}

// pickLevel is the level to check: the one lighthouse.toml sets, else the installed one, else
// strict. The source it reports is the one of a repo that is not installed; fill overrides it.
func pickLevel(toml, installed string) (level, source string) {
	source = "default"
	if toml != "" {
		source = "toml"
	}
	for _, l := range []string{toml, installed, "strict"} {
		if l != "" {
			return l, source
		}
	}
	return "", source
}

// fill completes rep for an installed repo.
func fill(rep LevelReport, root string, in levels.Installed, files []levels.File, since time.Time) (LevelReport, error) {
	installedAt, err := time.Parse(time.RFC3339, in.Since)
	if err != nil {
		return LevelReport{}, fmt.Errorf("%s: since %q: %w", levels.InstalledPath, in.Since, err)
	}
	if since.IsZero() {
		since = installedAt
	}
	counts := map[string]int{}
	if anyLog(in) {
		var err error
		if counts, err = levellog.Count(root, since); err != nil {
			return LevelReport{}, err
		}
	}
	rep.Installed = true
	rep.Level = in.Level
	rep.LevelSource = "installed"
	rep.Since = installedAt.Format(time.RFC3339)
	rep.CountedSince = since.Format(time.RFC3339)
	rep.Components = components(in, files, counts)
	rep.ComponentsOn = countOn(in, files)
	rep.Unmeasured = unmeasured(in, files)
	rep.Flags = flags(in, files)
	rep.Prevents = prevents(files)
	for _, g := range levels.CoreGates {
		if st := in.Stand(g); st != levels.StandOn {
			rep.CoreGateWarnings = append(rep.CoreGateWarnings, levels.CoreGateWarning(g, st))
		}
	}
	return rep, nil
}

// anyLog reports whether some component of in is on stand log: only then the logbook is read.
func anyLog(in levels.Installed) bool {
	for _, st := range in.Components {
		if st == levels.StandLog {
			return true
		}
	}
	return false
}

// components is the union of what the level resolves to and what components.toml lists, by name.
func components(in levels.Installed, files []levels.File, counts map[string]int) []Component {
	names := map[string]bool{}
	if r, err := levels.Resolve(files, in.Level, nil); err == nil {
		for _, n := range r.Names() {
			names[n] = true
		}
	}
	for n := range in.Components {
		names[n] = true
	}
	out := make([]Component, 0, len(names))
	for _, n := range slices.Sorted(maps.Keys(names)) {
		c := Component{Name: n, Stand: in.Stand(n), Base: isBase(files, n)}
		if c.Stand == levels.StandLog {
			count := counts[n]
			c.Count = &count
		}
		out = append(out, c)
	}
	return out
}

// installedPackages are the packages of the manifest; nil (every package of the binary) when
// the repo has no readable manifest yet.
func installedPackages(root string) []string {
	m, err := manifest.Read(root)
	if err != nil {
		return nil
	}
	return m.Packages
}

// levelConfig reads `level` and the [components] overrides of lighthouse.toml; both are empty
// when the file is absent.
func levelConfig(root string) (string, map[string]levels.Stand, error) {
	over := map[string]levels.Stand{}
	path := filepath.Join(root, "lighthouse.toml")
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return "", over, nil
	} else if err != nil {
		return "", nil, err
	}
	cfg, err := config.Load(path)
	if err != nil {
		return "", nil, err
	}
	for name, s := range cfg.Components {
		stand := levels.Stand(s)
		if err := stand.UnmarshalText([]byte(s)); err != nil {
			return "", nil, fmt.Errorf("[components] %s: %w", name, err)
		}
		over[name] = stand
	}
	return cfg.Level, over, nil
}

// countOn is the number of switchable components that are on; a base component is no choice.
func countOn(in levels.Installed, files []levels.File) int {
	r, err := levels.Resolve(files, in.Level, nil)
	if err != nil {
		return 0
	}
	n := 0
	for _, name := range r.Names() {
		if !isBase(files, name) && in.Stand(name) == levels.StandOn {
			n++
		}
	}
	return n
}

func isBase(files []levels.File, name string) bool {
	for _, f := range files {
		if slices.Contains(f.Base, name) {
			return true
		}
	}
	return false
}

// unmeasured lists the components that are off here and not off at the next level of the order.
// A skill measures nothing, so only hooks count. Never nil.
func unmeasured(in levels.Installed, files []levels.File) []string {
	names := []string{}
	var order []string
	for _, f := range files {
		if len(f.Order) > 0 {
			order = f.Order
		}
	}
	i := slices.Index(order, in.Level)
	if i < 0 || i+1 >= len(order) {
		return names
	}
	next, err := levels.Resolve(files, order[i+1], nil)
	if err != nil {
		return names
	}
	for name, st := range in.Components {
		if st == levels.StandOff && !strings.HasPrefix(name, "skill:") && next.Stand(name) != levels.StandOff {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// flags are the flags the installed level resolves to, sorted by name. Never nil.
func flags(in levels.Installed, files []levels.File) []Flag {
	out := []Flag{}
	r, err := levels.Resolve(files, in.Level, nil)
	if err != nil {
		return out
	}
	for _, name := range slices.Sorted(maps.Keys(r.Flags)) {
		out = append(out, Flag{Name: name, Value: r.Flags[name]})
	}
	return out
}

// prevents merges the [prevents] tables of all files.
func prevents(files []levels.File) map[string]string {
	out := map[string]string{}
	for _, f := range files {
		maps.Copy(out, f.Prevents)
	}
	return out
}
