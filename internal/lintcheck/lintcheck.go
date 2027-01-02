// Package lintcheck is the gate on a repository whose linter is not wired: per language it asks a
// Checker whether the linter, its pin and the CI step are in place, and combines the answers into
// one exit code.
package lintcheck

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"sort"

	"github.com/CorneeldH/lighthouse/internal/gate"
	"github.com/CorneeldH/lighthouse/internal/importcheck"
	"github.com/CorneeldH/lighthouse/internal/manifest"
)

// Lang is a language of the gate: "python", "go", "node", "shell" or "powershell".
type Lang string // lighthouse: allow-language — name fixed by the spec

// Finding is one missing part of the wiring. File is relative to the repo root, slash-separated;
// Line 0 means no line.
type Finding struct {
	File        string
	Line        int
	Linter, Msg string
}

// FormatFinding is the stdout line of a finding: File[:Line]: Linter — Msg.
func FormatFinding(f Finding) string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d: %s — %s", f.File, f.Line, f.Linter, f.Msg)
	}
	return fmt.Sprintf("%s: %s — %s", f.File, f.Linter, f.Msg)
}

// UncheckedError means the wiring could not be checked; the text is the reason after
// "COULD NOT CHECK — ".
type UncheckedError string

func (e UncheckedError) Error() string { return string(e) }

// Env is what a checker reads besides the directory.
type Env struct {
	Root           string
	Stdout, Stderr io.Writer
	ForgeKind      string
}

// Checker checks one directory: "." or a Node root. wired lists the linters that are fully wired.
type Checker interface {
	Check(dir string, env Env) (findings []Finding, wired []string, err error)
}

// Options is what Run needs.
type Options struct {
	Root string
	// Langs empty: the packs of .lighthouse/manifest.toml. // lighthouse: allow-language
	Langs []Lang // lighthouse: allow-language
	// Dirs overrides the discovery of Node roots; empty: importcheck.Discover.
	Dirs []string
	// Checkers has a checker per language; a language without one is unchecked, never a pass.
	Checkers map[Lang]Checker
}

// Event is one line of a run in the order it is reported: a stdout line (a finding or a wired
// linter), or the stderr line of something that could not be checked (Err set).
type Event struct {
	Line string
	Err  bool
}

// Result is what Check found: the findings, the linters that are fully wired ("go", or
// "node (web)" for a Node root), the reasons something could not be checked, and the lines in the
// order Print writes them.
type Result struct {
	Findings  []Finding
	Wired     []string
	Unchecked []string
	Events    []Event
}

func (r *Result) addUnchecked(err error) {
	r.Unchecked = append(r.Unchecked, err.Error())
	r.Events = append(r.Events, Event{Line: uncheckedLine(err), Err: true})
}

// Code is the exit code of the run: 1 for a finding, gate.Unchecked when something could not be
// checked and nothing was found, else 0.
func (r Result) Code() int {
	switch {
	case len(r.Findings) > 0:
		return 1
	case len(r.Unchecked) > 0:
		return gate.Unchecked
	}
	return 0
}

// Print writes the lines of the run: stdout lines to stdout, the unchecked lines to stderr.
func (r Result) Print(stdout, stderr io.Writer) {
	for _, e := range r.Events {
		w := stdout
		if e.Err {
			w = stderr
		}
		_, _ = fmt.Fprintln(w, e.Line)
	}
}

// PrintCouldNotCheck writes the stderr line of a run that could not start.
func PrintCouldNotCheck(w io.Writer, err error) {
	_, _ = fmt.Fprintln(w, uncheckedLine(err))
}

func uncheckedLine(err error) string {
	return fmt.Sprintf("lint check: COULD NOT CHECK — %v", err)
}

// Run checks every language in scope. It returns 0 (all wired), 1 (a finding) or gate.Unchecked
// (something could not be checked and nothing was found); 1 wins over 3, 3 over 0.
func Run(o Options, env Env) int {
	env = withDefaults(env, o.Root)
	res, err := Check(o, env)
	if err != nil {
		PrintCouldNotCheck(env.Stderr, err)
		return gate.Unchecked
	}
	res.Print(env.Stdout, env.Stderr)
	return res.Code()
}

func withDefaults(env Env, root string) Env {
	if env.Root == "" {
		env.Root = root
	}
	if env.Stdout == nil {
		env.Stdout = io.Discard
	}
	if env.Stderr == nil {
		env.Stderr = io.Discard
	}
	return env
}

// Check is Run without the printing. The error means the run could not start (the manifest is
// unreadable); a directory that cannot be checked is in Result.Unchecked.
func Check(o Options, env Env) (Result, error) {
	env = withDefaults(env, o.Root)
	languages := o.Langs
	var res Result
	if len(languages) == 0 {
		var unknown []string
		var err error
		if languages, unknown, err = manifestLanguages(o.Root); err != nil {
			return Result{}, err
		}
		for _, pk := range unknown {
			res.addUnchecked(UncheckedError("no lint checker for pack " + pk))
		}
	}
	for _, l := range languages {
		checkLanguage(o, env, l, &res)
	}
	return res, nil
}

// checkLanguage checks every directory of one language into res.
func checkLanguage(o Options, env Env, l Lang, res *Result) {
	dirs, err := dirsOf(o, l)
	if err != nil {
		res.addUnchecked(err)
		return
	}
	for _, d := range dirs {
		findings, wired, err := checkOne(o.Checkers[l], l, d, env)
		if err != nil {
			res.addUnchecked(err)
			continue
		}
		addDir(res, d, findings, wired)
	}
}

// addDir adds the findings of one directory in file and line order, then the linters wired there.
func addDir(res *Result, d string, findings []Finding, wired []string) {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].File != findings[j].File {
			return findings[i].File < findings[j].File
		}
		return findings[i].Line < findings[j].Line
	})
	missing := map[string]bool{}
	for _, f := range findings {
		res.Findings = append(res.Findings, f)
		res.Events = append(res.Events, Event{Line: FormatFinding(f)})
		missing[f.Linter] = true
	}
	for _, w := range wired {
		if missing[w] {
			continue // a linter with a finding in this directory is not wired here
		}
		addWired(res, w, path.Clean(filepath.ToSlash(d)))
	}
}

func addWired(res *Result, linter, dir string) {
	if dir == "." {
		res.Wired = append(res.Wired, linter)
		res.Events = append(res.Events, Event{Line: linter + ": wired"})
		return
	}
	res.Wired = append(res.Wired, fmt.Sprintf("%s (%s)", linter, dir))
	res.Events = append(res.Events, Event{Line: fmt.Sprintf("%s: wired (%s)", linter, dir)})
}

func dirsOf(o Options, l Lang) ([]string, error) {
	if l != "node" {
		return []string{"."}, nil
	}
	if len(o.Dirs) > 0 {
		return o.Dirs, nil
	}
	projects, err := importcheck.Discover(o.Root, "node")
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, p := range projects {
		dirs = append(dirs, p.Dir)
	}
	return dirs, nil
}

func checkOne(c Checker, l Lang, dir string, env Env) ([]Finding, []string, error) {
	if c == nil {
		return nil, nil, UncheckedError(fmt.Sprintf("no checker for %s (%s)", l, dir))
	}
	findings, wired, err := c.Check(dir, env)
	if err != nil {
		var u UncheckedError
		if errors.As(err, &u) {
			return nil, nil, u
		}
		// Any other error is also a directory that could not be checked, never a pass.
		return nil, nil, UncheckedError(err.Error())
	}
	return findings, wired, nil
}

// packsWithoutLanguage are the packs that have no linter to wire; any other pack without a
// language is reported by Check.
var packsWithoutLanguage = []string{"core", "demo-video"}

// languagePacks are the packs that map to a language.
var languagePacks = []string{"python", "go", "shell", "node", "expo", "powershell"}

// manifestLanguages maps the packs of the manifest to languages; python, go, shell and powershell
// stay, node and expo give node. The second value is the packs that are no language and not in
// packsWithoutLanguage. A missing manifest is no languages. importcheck's own list lacks shell,
// so this is a separate switch.
func manifestLanguages(root string) ([]Lang, []string, error) {
	m, err := manifest.Read(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	seen := map[Lang]bool{}
	var languages []Lang
	var unknown []string
	for _, pk := range m.Packages {
		l := packLang(pk)
		switch {
		case l != "":
			if !seen[l] {
				seen[l] = true
				languages = append(languages, l)
			}
		case !slices.Contains(packsWithoutLanguage, pk):
			unknown = append(unknown, pk)
		}
	}
	return languages, unknown, nil
}

// packLang is the language of a pack, "" for a pack that has none.
func packLang(pk string) Lang {
	switch {
	case pk == "node" || pk == "expo":
		return "node"
	case slices.Contains(languagePacks, pk):
		return Lang(pk)
	}
	return ""
}
