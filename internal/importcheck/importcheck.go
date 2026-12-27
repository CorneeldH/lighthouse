// Package importcheck is the gate on undeclared direct imports: it finds the projects of a
// repository per language, hands each to a Checker and combines the results into one exit code.
package importcheck

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"path"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/gate"
	"github.com/CorneeldH/lighthouse/internal/manifest"
)

// Lang is a language of the gate: "python", "go" or "node".
type Lang string // lighthouse: allow-language — name fixed by the spec

// Finding is one undeclared import. File is relative to the repo root, slash-separated.
type Finding struct {
	File   string
	Line   int
	ID     string
	Import string
	Reason string
}

// Project is one project of a language. Dir is relative to the repo root, "." for the root.
type Project struct {
	Lang Lang // lighthouse: allow-language
	Dir  string
}

// Checker checks one project.
type Checker interface {
	// Check returns the findings of one project, or an UncheckedError.
	Check(p Project, env Env) ([]Finding, error)
}

// UncheckedError means a project could not be checked; the text is the reason after
// "COULD NOT CHECK — ".
type UncheckedError string

func (e UncheckedError) Error() string { return string(e) }

// Env is what a checker reads besides the project.
type Env struct {
	Root           string
	Stdout, Stderr io.Writer
	// Exec runs argv in dir with extraEnv added; err is set only when the process cannot start.
	Exec      func(dir string, argv []string, extraEnv []string) (stdout, stderr []byte, code int, err error)
	LookPath  func(string) (string, error)
	GoVersion func() (string, error)
}

// Options is what Run needs.
type Options struct {
	Root string
	// Langs empty: the packs of .lighthouse/manifest.toml (expo gives node). // lighthouse: allow-language
	Langs []Lang // lighthouse: allow-language
	// Files empty: everything.
	Files []string
	// Checkers has a checker per language; a language without one is unchecked, never a pass.
	Checkers map[Lang]Checker

	// record, set by Record, collects every finding instead of printing it.
	record *[]Recorded
}

// couldNotCheckFormat is the stderr line of a run that could not check.
const couldNotCheckFormat = "COULD NOT CHECK — %v\n"

// Labels of a finding when the repository has a baseline.
const (
	LabelNew      = "[new]"
	LabelBaseline = "[baseline]"
)

// FormatFinding is the stdout line of a finding.
func FormatFinding(f Finding) string {
	return fmt.Sprintf("%s:%d: %s %s — %s", f.File, f.Line, f.ID, f.Import, f.Reason)
}

// Event is one line of a run in the order it is reported: a finding with its label, or the reason
// a project could not be checked (Reason set, the finding unused).
type Event struct {
	Finding Finding
	Label   string
	Reason  string
}

// Result is what Check found. New are the blocking findings (all of them without a baseline),
// Baseline the findings the baseline already holds, Unchecked the reasons something could not be
// checked and Events everything in the order Print replays it.
type Result struct {
	New, Baseline []Finding
	Unchecked     []string
	Events        []Event
}

func (r *Result) addFinding(f Finding, label string) {
	r.Events = append(r.Events, Event{Finding: f, Label: label})
}

func (r *Result) addUnchecked(err error) {
	r.Unchecked = append(r.Unchecked, err.Error())
	r.Events = append(r.Events, Event{Reason: err.Error()})
}

// Code is the exit code of the run: 1 for a new finding, gate.Unchecked when something could not
// be checked and nothing new was found, else 0.
func (r Result) Code() int {
	switch {
	case len(r.New) > 0:
		return 1
	case len(r.Unchecked) > 0:
		return gate.Unchecked
	}
	return 0
}

// Print writes the findings to stdout and the reasons that something could not be checked to
// stderr, in the order they were found.
func (r Result) Print(stdout, stderr io.Writer) {
	for _, e := range r.Events {
		if e.Reason != "" {
			_, _ = fmt.Fprintf(stderr, couldNotCheckFormat, e.Reason)
			continue
		}
		line := FormatFinding(e.Finding)
		if e.Label != "" {
			line += " " + e.Label
		}
		_, _ = fmt.Fprintln(stdout, line)
	}
}

// PrintCouldNotCheck writes the stderr line of a run that could not start.
func PrintCouldNotCheck(w io.Writer, err error) {
	_, _ = fmt.Fprintf(w, couldNotCheckFormat, err)
}

// Run checks every project in scope. It returns 0 (clean, or only findings of the baseline),
// 1 (a new finding) or gate.Unchecked (something could not be checked and nothing new was found);
// new findings win over unchecked. With a baseline file every printed finding ends in [new] or
// [baseline]; a finding of the baseline is reported and never blocks.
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

// Check is Run without the printing: it returns what was found. The error means the run could
// not start (the manifest or the baseline is unreadable); a project that cannot be checked is
// in Result.Unchecked.
func Check(o Options, env Env) (Result, error) {
	env = withDefaults(env, o.Root)
	languages := o.Langs
	if len(languages) == 0 {
		var err error
		if languages, err = manifestLanguages(o.Root); err != nil {
			return Result{}, err
		}
	}
	// Recording never reads the baseline: a broken one must be replaceable.
	var baseline Baseline
	if o.record == nil {
		var err error
		if baseline, err = LoadBaseline(o.Root); err != nil {
			return Result{}, err
		}
	}
	var res Result
	for _, l := range languages {
		runLanguage(o, l, env, baseline, &res)
	}
	return res, nil
}

// runLanguage checks every project of one language into res.
func runLanguage(o Options, l Lang, env Env, baseline Baseline, res *Result) {
	projects, err := Discover(o.Root, l)
	if err != nil {
		res.addUnchecked(err)
		return
	}
	for _, p := range projects {
		runProject(o, l, p, projects, env, baseline, res)
	}
}

// runProject checks one project in scope into res.
func runProject(o Options, l Lang, p Project, projects []Project, env Env, baseline Baseline, res *Result) {
	all, touched := InScope(p, ownFiles(p, projects, o.Files))
	if len(o.Files) > 0 && !all && !touched {
		return
	}
	findings, err := checkOne(o.Checkers[l], l, p, env)
	if err != nil {
		res.addUnchecked(err)
		return
	}
	if len(o.Files) > 0 && !all {
		findings = onlyFiles(findings, o.Files)
	}
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].File != findings[j].File {
			return findings[i].File < findings[j].File
		}
		return findings[i].Line < findings[j].Line
	})
	report(o, l, findings, baseline, res)
}

// report records the findings of one project into res, or into the record of a baseline run.
func report(o Options, l Lang, findings []Finding, baseline Baseline, res *Result) {
	for _, f := range findings {
		switch {
		case o.record != nil:
			*o.record = append(*o.record, Recorded{Lang: l, Finding: f})
		case baseline == nil:
			res.New = append(res.New, f)
			res.addFinding(f, "")
		case baseline.Has(f):
			res.Baseline = append(res.Baseline, f)
			res.addFinding(f, LabelBaseline)
		default:
			res.New = append(res.New, f)
			res.addFinding(f, LabelNew)
		}
	}
}

func checkOne(c Checker, l Lang, p Project, env Env) ([]Finding, error) {
	if c == nil {
		return nil, UncheckedError(fmt.Sprintf("no checker for %s (%s)", l, p.Dir))
	}
	findings, err := c.Check(p, env)
	if err != nil {
		var u UncheckedError
		if errors.As(err, &u) {
			return nil, u
		}
		// Any other error is also a project that could not be checked, never a pass.
		return nil, UncheckedError(err.Error())
	}
	return findings, nil
}

func onlyFiles(findings []Finding, files []string) []Finding {
	keep := map[string]bool{}
	for _, f := range files {
		keep[path.Clean(f)] = true
	}
	var out []Finding
	for _, f := range findings {
		if keep[f.File] {
			out = append(out, f)
		}
	}
	return out
}

// ManifestLanguages are the languages of the packs of root's manifest that the gate checks.
func ManifestLanguages(root string) ([]Lang, error) { return manifestLanguages(root) } // lighthouse: allow-language

func manifestLanguages(root string) ([]Lang, error) {
	m, err := manifest.Read(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	seen := map[Lang]bool{}
	var languages []Lang
	for _, pk := range m.Packages {
		var l Lang
		switch pk {
		case "python", "go":
			l = Lang(pk)
		case "node", "expo":
			l = "node"
		default:
			continue
		}
		if !seen[l] {
			seen[l] = true
			languages = append(languages, l)
		}
	}
	return languages, nil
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
	if env.Exec == nil {
		env.Exec = defaultExec
	}
	if env.LookPath == nil {
		env.LookPath = exec.LookPath
	}
	if env.GoVersion == nil {
		env.GoVersion = func() (string, error) {
			out, err := exec.Command("go", "env", "GOVERSION").Output()
			return string(bytes.TrimSpace(out)), err
		}
	}
	return env
}

func defaultExec(dir string, argv []string, extraEnv []string) ([]byte, []byte, int, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), extraEnv...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return out.Bytes(), errb.Bytes(), ee.ExitCode(), nil
	}
	if err != nil {
		return nil, nil, 0, err
	}
	return out.Bytes(), errb.Bytes(), 0, nil
}

// ownFiles leaves out the files that belong to a project nested deeper than p: a file is
// checked with the project closest to it.
func ownFiles(p Project, projects []Project, files []string) []string {
	var out []string
	for _, f := range files {
		f = path.Clean(f)
		nested := false
		for _, q := range projects {
			if q.Dir != p.Dir && q.Dir != "." && (p.Dir == "." || strings.HasPrefix(q.Dir, p.Dir+"/")) &&
				strings.HasPrefix(f, q.Dir+"/") {
				nested = true
			}
		}
		if !nested {
			out = append(out, f)
		}
	}
	return out
}
