package importcheck

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/gate"
)

// BaselinePath is the file that records the findings a repository already had when the gate was
// adopted. A finding in it is reported but never blocks; one that is not in it is new.
const BaselinePath = ".lighthouse/imports-baseline.toml"

const baselineHeader = "# The undeclared imports this repository had when the imports gate was adopted.\n" +
	"# They are reported, never blocking. Declare the dependency in its manifest and run\n" +
	"# `lighthouse imports baseline` again to shrink this file; a finding that is not listed is new\n" +
	"# and blocks.\n"

type baselineEntry struct {
	Lang   string `toml:"lang"` // lighthouse: allow-language
	File   string `toml:"file"`
	ID     string `toml:"id"`
	Import string `toml:"import"`
}

type baselineFile struct {
	Finding []baselineEntry `toml:"finding"`
}

// Baseline is the set of known findings. A nil Baseline means the repository has no baseline
// file: every finding is blocking and none is labelled.
type Baseline map[string]bool

// key leaves the line out on purpose: a line moves with every edit, the file, rule and import do not.
func key(f Finding) string { return f.File + "\x00" + f.ID + "\x00" + f.Import }

// Has reports whether f is in the baseline.
func (b Baseline) Has(f Finding) bool { return b[key(f)] }

// LoadBaseline reads root/BaselinePath. A missing file is a nil Baseline and no error; an
// unreadable or invalid one is an error, because a baseline that is ignored would read as new debt.
func LoadBaseline(root string) (Baseline, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(BaselinePath)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", BaselinePath, err)
	}
	var raw baselineFile
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, fmt.Errorf("parse %s: %w", BaselinePath, err)
	}
	b := Baseline{}
	for _, e := range raw.Finding {
		b[key(Finding{File: e.File, ID: e.ID, Import: e.Import})] = true
	}
	return b, nil
}

// Recorded is a finding together with the language whose checker found it.
type Recorded struct {
	Lang    Lang // lighthouse: allow-language
	Finding Finding
}

// WriteBaseline writes the recorded findings as the baseline of the languages in langs, sorted and
// without duplicates. Entries of other languages already in the file stay, so recording one language
// never makes the debt of another language new again.
func WriteBaseline(root string, langs []Lang, recorded []Recorded) error { // lighthouse: allow-language
	var entries []baselineEntry
	path := filepath.Join(root, filepath.FromSlash(BaselinePath))
	if data, err := os.ReadFile(path); err == nil {
		var raw baselineFile
		if _, err := toml.Decode(string(data), &raw); err != nil {
			return fmt.Errorf("parse %s: %w", BaselinePath, err)
		}
		for _, e := range raw.Finding {
			if !slices.Contains(langs, Lang(e.Lang)) && e.Lang != "" {
				entries = append(entries, e)
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read %s: %w", BaselinePath, err)
	}
	for _, r := range recorded {
		entries = append(entries, baselineEntry{Lang: string(r.Lang), File: r.Finding.File, ID: r.Finding.ID, Import: r.Finding.Import})
	}
	seen := map[string]bool{}
	var unique []baselineEntry
	for _, e := range entries {
		if k := e.File + "\x00" + e.ID + "\x00" + e.Import; !seen[k] {
			seen[k] = true
			unique = append(unique, e)
		}
	}
	sort.Slice(unique, func(i, j int) bool {
		a, b := unique[i], unique[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Import < b.Import
	})
	var sb strings.Builder
	sb.WriteString(baselineHeader)
	for _, e := range unique {
		fmt.Fprintf(&sb, "\n[[finding]]\nlang = %q\nfile = %q\nid = %q\nimport = %q\n", e.Lang, e.File, e.ID, e.Import)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(sb.String()), 0o644)
}

// Record runs the check over everything in langs (empty: the packs of the manifest) and returns
// every finding with its language instead of printing it, plus the languages that were checked; the
// baseline of the repository does not apply. The int is 0, or gate.Unchecked when a project could
// not be checked (then nothing may be recorded: a partial baseline hides debt).
func Record(o Options, env Env) ([]Recorded, []Lang, int) { // lighthouse: allow-language
	if len(o.Langs) == 0 {
		var err error
		if o.Langs, err = manifestLanguages(o.Root); err != nil {
			_, _ = fmt.Fprintf(withDefaults(env, o.Root).Stderr, "COULD NOT CHECK — %v\n", err)
			return nil, nil, gate.Unchecked
		}
	}
	var all []Recorded
	o.Files = nil
	o.record = &all
	rc := Run(o, env)
	if rc == 1 {
		rc = 0
	}
	return all, o.Langs, rc
}
