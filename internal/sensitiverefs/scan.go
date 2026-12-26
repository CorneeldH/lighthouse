package sensitiverefs

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/secretscan"
)

// Deps is what Check reaches outside the process for; tests pass fakes.
type Deps struct {
	LookGitleaks       func() (string, error)
	RunGitleaksVersion func() (string, error)
	// RunGitleaks runs argv with its output discarded. Exit 0 and 1 (findings) are nil.
	RunGitleaks func(argv []string) error
	// ListFiles returns the tracked files under paths, relative to root in slash form.
	ListFiles func(root string, paths []string) ([]string, error)
	ReadFile  func(string) ([]byte, error)
}

// DefaultDeps runs the real gitleaks and git.
func DefaultDeps() Deps {
	return Deps{
		LookGitleaks: func() (string, error) { return exec.LookPath("gitleaks") },
		RunGitleaksVersion: func() (string, error) {
			out, err := exec.Command("gitleaks", "version").Output()
			return string(out), err
		},
		RunGitleaks: runDiscarded,
		ListFiles:   gitLsFiles,
		ReadFile:    os.ReadFile,
	}
}

// runDiscarded runs argv with stdout and stderr to io.Discard: gitleaks prints what it found.
func runDiscarded(argv []string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return nil
	case errors.As(err, &exit):
		return fmt.Errorf("gitleaks exited with %d", exit.ExitCode())
	default:
		return fmt.Errorf("gitleaks did not run: %w", err)
	}
}

func gitLsFiles(root string, paths []string) ([]string, error) {
	args := append([]string{"-C", root, "ls-files", "-z", "--"}, paths...)
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		// An ExitError prints only its status, never git's stderr.
		return nil, fmt.Errorf("git ls-files failed: %v", err)
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

// matcher is a name with its whole-word pattern compiled once, for content, and its lower
// case value, for paths.
type matcher struct {
	kind  string
	re    *regexp.Regexp
	lower string
}

// inPath reports whether rel holds the name anywhere, ignoring case. Unlike content it is a
// substring match: acme_contract.md and AcmeReport.md must hide their path too.
func (m matcher) inPath(rel string) bool {
	return strings.Contains(strings.ToLower(rel), m.lower)
}

func compileNames(names []Name) ([]matcher, error) {
	ms := make([]matcher, 0, len(names))
	for i, n := range names {
		re, err := n.matcher()
		if err != nil {
			// Neither the value nor the compile error, which would quote it.
			return nil, fmt.Errorf("name list: entry %d cannot be used", i+1)
		}
		ms = append(ms, matcher{kind: n.Kind, re: re, lower: strings.ToLower(n.Value)})
	}
	return ms, nil
}

// Check scans the tracked files under paths in root: the patterns of cfg through gitleaks,
// and names line by line and on the path. A finding in a path that holds a name has
// PathHidden set. No error holds a name, a line or a path that holds a name.
func Check(d Deps, root, cfg string, paths []string, names []Name) ([]Finding, error) {
	ms, err := compileNames(names)
	if err != nil {
		return nil, err
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve the repository root: %w", err)
	}
	rules, err := checkConfig(absRoot, cfg)
	if err != nil {
		return nil, err
	}
	bin, err := checkGitleaks(d)
	if err != nil {
		return nil, err
	}
	entries, err := runScan(d, bin, absRoot, cfg)
	if err != nil {
		return nil, err
	}
	tracked, err := d.ListFiles(absRoot, paths)
	if err != nil {
		return nil, err
	}
	s := &scan{d: d, root: absRoot, names: ms, rules: rules, hidden: map[string]bool{}}
	if err := s.addPatterns(entries, tracked); err != nil {
		return nil, err
	}
	s.addPaths(tracked)
	if err := s.addNames(tracked); err != nil {
		return nil, err
	}
	return s.result(), nil
}

// pathRule is a rule of the pattern config, applied by lighthouse to each tracked path.
type pathRule struct {
	id string
	re *regexp.Regexp
}

// checkConfig requires cfg, compiles its rule regexes for the paths, and refuses a
// <root>/.gitleaksignore entry for one of its rules: gitleaks 8.30.1 always reads that file,
// whatever --gitleaks-ignore-path says, so such an entry would let the repository silence its
// own hits.
func checkConfig(root, cfg string) ([]pathRule, error) {
	var c struct {
		Rules []struct {
			ID    string `toml:"id"`
			Regex string `toml:"regex"`
		} `toml:"rules"`
	}
	if _, err := os.Stat(cfg); err != nil {
		return nil, fmt.Errorf("pattern config %s not found", filepath.Base(cfg))
	}
	if _, err := toml.DecodeFile(cfg, &c); err != nil {
		// The decode error quotes the config; the config may hold an allowed value.
		return nil, fmt.Errorf("pattern config %s is not valid TOML", filepath.Base(cfg))
	}
	ids := make(map[string]bool, len(c.Rules))
	var rules []pathRule
	for _, r := range c.Rules {
		ids[r.ID] = true
		if r.Regex == "" {
			continue
		}
		re, err := regexp.Compile(r.Regex)
		if err != nil {
			// Fail safe: a path this rule would hide cannot be judged. The error never quotes the regex.
			return nil, fmt.Errorf("pattern config: the regex of rule %q does not compile in Go", r.ID)
		}
		rules = append(rules, pathRule{id: r.ID, re: re})
	}
	return rules, checkIgnoreFile(filepath.Join(root, ".gitleaksignore"), ids)
}

// checkIgnoreFile fails on an entry of the ignore file at path whose rule is in ids. An entry
// is a fingerprint, "file:rule:line" or "commit:file:rule:line"; the error names the line
// number and the rule, never the file, which may hold a name.
func checkIgnoreFile(path string, ids map[string]bool) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.New(".gitleaksignore is unreadable")
	}
	for i, line := range strings.Split(string(raw), "\n") {
		parts := strings.Split(strings.TrimSpace(line), ":")
		if len(parts) >= 3 && ids[parts[len(parts)-2]] {
			return fmt.Errorf(".gitleaksignore line %d silences rule %q; sensitive-refs accepts no ignore entry for its rules", i+1, parts[len(parts)-2])
		}
	}
	return nil
}

// checkGitleaks returns the gitleaks binary once it is installed at the pinned version.
func checkGitleaks(d Deps) (string, error) {
	bin, err := d.LookGitleaks()
	if err != nil {
		return "", fmt.Errorf("gitleaks is not installed (%s is pinned): https://github.com/gitleaks/gitleaks#installing", secretscan.GitleaksVersion)
	}
	version, err := d.RunGitleaksVersion()
	if err != nil {
		return "", fmt.Errorf("'gitleaks version' failed: %v; %s is pinned", err, secretscan.GitleaksVersion)
	}
	if err := secretscan.CheckVersion(version); err != nil {
		return "", err
	}
	return bin, nil
}

// runScan runs gitleaks over root with a JSON report in a temp dir it removes afterwards.
func runScan(d Deps, bin, root, cfg string) ([]reportEntry, error) {
	dir, err := os.MkdirTemp("", "sensitive-refs-")
	if err != nil {
		return nil, fmt.Errorf("cannot create a temp dir for the report: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	report := filepath.Join(dir, "report.json")
	// An empty ignore dir, so a .gitleaksignore in the working directory has no effect.
	ignore := filepath.Join(dir, "ignore")
	if err := os.Mkdir(ignore, 0o700); err != nil {
		return nil, fmt.Errorf("cannot create an empty ignore dir: %w", err)
	}
	argv := []string{bin, "dir", root, "--config", cfg, "--no-banner", "--gitleaks-ignore-path", ignore,
		"--report-format", "json", "--report-path", report, "--exit-code", "1"}
	if err := d.RunGitleaks(argv); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(report)
	if err != nil {
		return nil, errors.New("gitleaks wrote no report")
	}
	return parseReport(raw)
}

// scan collects the findings of one Check.
type scan struct {
	d        Deps
	root     string
	names    []matcher
	rules    []pathRule
	findings []Finding
	hidden   map[string]bool
}

// addPatterns keeps the gitleaks findings in tracked files.
func (s *scan) addPatterns(entries []reportEntry, tracked []string) error {
	set := make(map[string]bool, len(tracked))
	for _, f := range tracked {
		set[f] = true
	}
	for _, e := range entries {
		rel, err := s.rel(e.File)
		if err != nil {
			return err
		}
		if set[rel] {
			s.findings = append(s.findings, Finding{Path: rel, Line: e.StartLine, Kind: e.RuleID})
		}
	}
	return nil
}

// rel makes a report path relative to root in slash form; gitleaks reports an absolute path
// for an absolute root. The error leaves the path out: it may hold a name.
func (s *scan) rel(file string) (string, error) {
	if !filepath.IsAbs(file) {
		file = filepath.Join(s.root, file)
	}
	rel, err := filepath.Rel(s.root, file)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("gitleaks reported a file outside the repository root")
	}
	return filepath.ToSlash(rel), nil
}

// addNames matches every name on each line of the content of each tracked file.
func (s *scan) addNames(tracked []string) error {
	if len(s.names) == 0 {
		return nil
	}
	for _, rel := range tracked {
		if err := s.addContentNames(rel); err != nil {
			return err
		}
	}
	return nil
}

// addPaths makes a path-hidden finding at line 0 for each name and each config rule that the
// tracked path holds. Rule allowlists do not count here: hiding too much is the safe side.
func (s *scan) addPaths(tracked []string) {
	for _, rel := range tracked {
		for _, kind := range s.pathKinds(rel) {
			s.hidden[rel] = true
			s.findings = append(s.findings, Finding{Path: rel, Kind: kind})
		}
	}
}

// pathKinds is the kinds of the names and the rules that rel holds.
func (s *scan) pathKinds(rel string) []string {
	var kinds []string
	for _, m := range s.names {
		if m.inPath(rel) {
			kinds = append(kinds, m.kind)
		}
	}
	for _, r := range s.rules {
		if r.re.MatchString(rel) {
			kinds = append(kinds, r.id)
		}
	}
	return kinds
}

func (s *scan) addContentNames(rel string) error {
	path := filepath.Join(s.root, filepath.FromSlash(rel))
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return nil // a submodule
	}
	raw, err := s.d.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // deleted in the worktree, or a submodule not checked out
	}
	if err != nil {
		return fmt.Errorf("cannot read %s: %v", s.shown(rel), cause(err))
	}
	for i, line := range bytes.Split(raw, []byte("\n")) {
		for _, m := range s.names {
			if m.re.Match(line) {
				s.findings = append(s.findings, Finding{Path: rel, Line: i + 1, Kind: m.kind})
			}
		}
	}
	return nil
}

// shown is rel, or "(path hidden)" when rel holds a name or a rule match.
func (s *scan) shown(rel string) string {
	if len(s.pathKinds(rel)) > 0 {
		return "(path hidden)"
	}
	return rel
}

// cause strips the path from a *fs.PathError.
func cause(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// result sets PathHidden on every finding of a hidden path, sorts by path, line and kind, and
// drops duplicates.
func (s *scan) result() []Finding {
	for i := range s.findings {
		s.findings[i].PathHidden = s.hidden[s.findings[i].Path]
	}
	sort.Slice(s.findings, func(i, j int) bool {
		a, b := s.findings[i], s.findings[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Kind < b.Kind
	})
	return dedupe(s.findings)
}

// dedupe drops a sorted finding equal to the one before it: a duplicate list entry or report
// entry gives the same path, line and kind twice. PathHidden follows the path, so it is equal too.
func dedupe(fs []Finding) []Finding {
	out := fs[:0]
	for _, f := range fs {
		if len(out) == 0 || f != out[len(out)-1] {
			out = append(out, f)
		}
	}
	return out
}
