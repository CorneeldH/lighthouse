// Package designmetrics measures design axes of a repository over time (duplication, imports,
// change amplification, hotspots) and writes the scores to lighthouse.db. config.go is the only
// strict reader of the [design_metrics] table: config.Load ignores it (see ownedTables in
// internal/config/unknown.go), so a config error fails one measurement, never the repo load.
package designmetrics

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

// MinDelta is the absolute lower bound per axis, next to the relative threshold.
type MinDelta struct{ Duplication, Imports, ChangeAmp, Hotspots float64 }

// Config is the validated [design_metrics] table, defaults filled in.
type Config struct {
	Threshold         float64 // relative shift that stands out
	StableRounds      int     // rounds within the threshold before a ratchet proposal
	MinDelta          MinDelta
	DupWindow         int // lines per duplication window
	DupMinChars       int // minimum characters of a window
	HotspotWindowDays int
	HotspotMinShared  int
	Contracts         []Contract // [[design_metrics.contracts]]; paths are repo-relative, without trailing slash
}

// Contract is one import rule. Kind "layers": a layer imports only layers below it (Layers, top
// first). Kind "forbidden": nothing under a From directory imports anything under a To directory.
type Contract struct {
	Name, Kind       string
	Layers, From, To []string
}

// DefaultConfig returns the defaults of a repo without [design_metrics].
func DefaultConfig() Config {
	return Config{
		Threshold: 0.20, StableRounds: 4,
		MinDelta:  MinDelta{Duplication: 0.005, Imports: 2, ChangeAmp: 2, Hotspots: 500},
		DupWindow: 6, DupMinChars: 40, HotspotWindowDays: 90, HotspotMinShared: 5,
	}
}

type rawFile struct {
	DesignMetrics *rawConfig `toml:"design_metrics"`
}

type rawConfig struct {
	Threshold    *float64 `toml:"threshold"`
	StableRounds *int     `toml:"stable_rounds"`
	MinDelta     struct {
		Duplication *float64 `toml:"duplication"`
		Imports     *float64 `toml:"imports"`
		ChangeAmp   *float64 `toml:"change_amp"`
		Hotspots    *float64 `toml:"hotspots"`
	} `toml:"min_delta"`
	Duplication struct {
		Window   *int `toml:"window"`
		MinChars *int `toml:"min_chars"`
	} `toml:"duplication"`
	Hotspots struct {
		WindowDays *int `toml:"window_days"`
		MinShared  *int `toml:"min_shared"`
	} `toml:"hotspots"`
	Contracts []rawContract `toml:"contracts"`
}

type rawContract struct {
	Name   string   `toml:"name"`
	Kind   string   `toml:"kind"`
	Layers []string `toml:"layers"`
	From   []string `toml:"from"`
	To     []string `toml:"to"`
}

// LoadConfig reads [design_metrics] from dir/lighthouse.toml. A missing file or table gives the
// defaults; an unknown key or an invalid value is an error that names the key, all joined.
func LoadConfig(dir string) (Config, error) {
	path := filepath.Join(dir, "lighthouse.toml")
	var raw rawFile
	md, err := toml.DecodeFile(path, &raw)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultConfig(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("design_metrics: %s: %w", path, err)
	}
	if raw.DesignMetrics == nil {
		return DefaultConfig(), nil
	}
	errs := unknownKeys(md)
	cfg := raw.DesignMetrics.apply(DefaultConfig())
	errs = append(errs, cfg.validate()...)
	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return cfg, nil
}

// unknownKeys lists the undecoded keys under design_metrics; other tables are not ours.
func unknownKeys(md toml.MetaData) []error {
	var errs []error
	for _, k := range md.Undecoded() {
		if len(k) > 0 && k[0] == "design_metrics" {
			errs = append(errs, fmt.Errorf("design_metrics: unknown key %q", strings.Join(k, ".")))
		}
	}
	return errs
}

func setF(dst *float64, v *float64) {
	if v != nil {
		*dst = *v
	}
}

func setI(dst *int, v *int) {
	if v != nil {
		*dst = *v
	}
}

func (r *rawConfig) apply(c Config) Config {
	setF(&c.Threshold, r.Threshold)
	setI(&c.StableRounds, r.StableRounds)
	setF(&c.MinDelta.Duplication, r.MinDelta.Duplication)
	setF(&c.MinDelta.Imports, r.MinDelta.Imports)
	setF(&c.MinDelta.ChangeAmp, r.MinDelta.ChangeAmp)
	setF(&c.MinDelta.Hotspots, r.MinDelta.Hotspots)
	setI(&c.DupWindow, r.Duplication.Window)
	setI(&c.DupMinChars, r.Duplication.MinChars)
	setI(&c.HotspotWindowDays, r.Hotspots.WindowDays)
	setI(&c.HotspotMinShared, r.Hotspots.MinShared)
	for _, rc := range r.Contracts {
		c.Contracts = append(c.Contracts, Contract{
			Name: rc.Name, Kind: rc.Kind,
			Layers: cleanPaths(rc.Layers), From: cleanPaths(rc.From), To: cleanPaths(rc.To),
		})
	}
	return c
}

// cleanPaths cleans each path (path.Clean, so no trailing slash); an empty entry stays empty so
// validation sees it.
func cleanPaths(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	for i, p := range in {
		if p != "" {
			out[i] = path.Clean(p)
		}
	}
	return out
}

func (m MinDelta) hasNegative() bool {
	return min(m.Duplication, m.Imports, m.ChangeAmp, m.Hotspots) < 0
}

func (c Config) validate() []error {
	var errs []error
	bad := func(key, rule string) { errs = append(errs, fmt.Errorf("design_metrics.%s %s", key, rule)) }
	if c.Threshold < 0 {
		bad("threshold", "must not be negative")
	}
	if c.StableRounds < 2 {
		bad("stable_rounds", "must be at least 2")
	}
	if c.MinDelta.hasNegative() {
		bad("min_delta", "values must not be negative")
	}
	if c.DupWindow < 1 {
		bad("duplication.window", "must be at least 1")
	}
	if c.DupMinChars < 1 {
		bad("duplication.min_chars", "must be at least 1")
	}
	if c.HotspotWindowDays < 1 {
		bad("hotspots.window_days", "must be at least 1")
	}
	if c.HotspotMinShared < 1 {
		bad("hotspots.min_shared", "must be at least 1")
	}
	return append(errs, validateContracts(c.Contracts)...)
}

// validateContracts checks every contract and reports all problems, each naming its key.
func validateContracts(contracts []Contract) []error {
	var errs []error
	seen := map[string]bool{}
	for i, ct := range contracts {
		at := func(key, rule string) {
			errs = append(errs, fmt.Errorf("design_metrics.contracts[%d].%s %s", i, key, rule))
		}
		switch {
		case ct.Name == "":
			at("name", "is required")
		case seen[ct.Name]:
			at("name", fmt.Sprintf("is a duplicate: %q", ct.Name))
		}
		seen[ct.Name] = true
		switch ct.Kind {
		case "layers":
			requirePaths(at, "layers", ct.Layers, true)
			requirePaths(at, "from", ct.From, false)
			requirePaths(at, "to", ct.To, false)
		case "forbidden":
			requirePaths(at, "from", ct.From, true)
			requirePaths(at, "to", ct.To, true)
			requirePaths(at, "layers", ct.Layers, false)
			disjoint(at, ct.From, ct.To)
		default:
			at("kind", fmt.Sprintf("must be \"layers\" or \"forbidden\", got %q", ct.Kind))
		}
	}
	return errs
}

// requirePaths reports a missing or empty list when need is set, or a list that does not belong
// to the kind when it is not; an empty entry is always an error.
func requirePaths(at func(key, rule string), key string, paths []string, need bool) {
	switch {
	case need && len(paths) == 0:
		at(key, "must list at least one directory")
	case !need && len(paths) > 0:
		at(key, "is not allowed for this kind")
	}
	if slices.Contains(paths, "") {
		at(key, "must not contain an empty path")
	}
	for _, p := range paths {
		if outsideRepo(p) {
			at(key, fmt.Sprintf("must be a directory inside the repo, got %q", p))
		}
	}
}

// outsideRepo reports whether the cleaned path p is the repo root itself, absolute, or above the root.
func outsideRepo(p string) bool {
	return p == "." || path.IsAbs(p) || p == ".." || strings.HasPrefix(p, "../")
}

// disjoint reports each directory of to that is also in from: such a contract forbids a directory
// to import itself.
func disjoint(at func(key, rule string), from, to []string) {
	for _, p := range to {
		if p != "" && slices.Contains(from, p) {
			at("to", fmt.Sprintf("shares a directory with from: %q", p))
		}
	}
}
