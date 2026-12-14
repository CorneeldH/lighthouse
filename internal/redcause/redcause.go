package redcause

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/gitpath"
)

// Source is what the analysis needs from a forge.
type Source interface {
	Checks(ctx context.Context, number int) ([]forge.Check, error)
	JobLog(ctx context.Context, job int64) (string, error)
	ChangeFiles(ctx context.Context, number int) ([]string, error)
	RefChecks(ctx context.Context, ref, name string) (*forge.Check, error)
}

// Conclusions of one red check.
const (
	ConclusionEnvironment = "omgeving"
	ConclusionCode        = "code"
	ConclusionUnknown     = "onbekend"
)

// Result is the three answers and the conclusion for one red check. A nil
// answer means "could not be determined"; Reasons says why.
type Result struct {
	Check       string   `json:"check"`
	RedOnMain   *bool    `json:"red_on_main"`
	DiffTouches *bool    `json:"diff_touches"`
	EnvPattern  *string  `json:"env_pattern"`
	Conclusion  string   `json:"conclusion"`
	Reasons     []string `json:"reasons,omitempty"`
}

// conclude is the only place that turns the answers into a conclusion.
// "omgeving" needs all three answers positive; every doubt is "onbekend".
func conclude(redOnMain, diffTouches *bool, envPattern *string) string {
	switch {
	case redOnMain != nil && *redOnMain && diffTouches != nil && !*diffTouches && envPattern != nil:
		return ConclusionEnvironment
	case diffTouches != nil && *diffTouches && redOnMain != nil && !*redOnMain:
		return ConclusionCode
	}
	return ConclusionUnknown
}

// Analyse answers the three questions for each red check of a PR. only, when
// set, restricts it to that check name; a named check that is not red gives an
// empty result. The module path is read from the go.mod at the repository root
// (diff paths are relative to that root), not from the working directory.
func Analyse(ctx context.Context, src Source, pr int, only, defaultBranch string) ([]Result, error) {
	out, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return nil, fmt.Errorf("repository root: %w", err)
	}
	return AnalyseIn(ctx, src, pr, only, defaultBranch, gitpath.Native(strings.TrimSpace(string(out))))
}

// AnalyseIn is Analyse with the repository root given.
func AnalyseIn(ctx context.Context, src Source, pr int, only, defaultBranch, root string) ([]Result, error) {
	b, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return analyse(ctx, src, pr, only, defaultBranch, "", fmt.Sprintf("go.mod unreadable: %v", err))
	}
	module, err := parseModule(string(b))
	if err != nil {
		return analyse(ctx, src, pr, only, defaultBranch, "", err.Error())
	}
	return analyse(ctx, src, pr, only, defaultBranch, module, "")
}

// AnalyseModule is Analyse with the module path given; an empty module means
// no failed package can be mapped to a directory.
func AnalyseModule(ctx context.Context, src Source, pr int, only, defaultBranch, module string) ([]Result, error) {
	return analyse(ctx, src, pr, only, defaultBranch, module, "module path unknown")
}

func analyse(ctx context.Context, src Source, pr int, only, defaultBranch, module, moduleReason string) ([]Result, error) {
	checks, err := src.Checks(ctx, pr)
	if err != nil {
		return nil, fmt.Errorf("checks of PR %d: %w", pr, err)
	}
	red, err := selectRed(checks, only)
	if err != nil {
		return nil, err
	}
	results := []Result{}
	if len(red) == 0 {
		return results, nil
	}
	files, filesErr := src.ChangeFiles(ctx, pr)
	a := analyser{src: src, branch: defaultBranch, module: module, moduleReason: moduleReason, files: files, filesErr: filesErr}
	for _, c := range red {
		r, err := a.check(ctx, c)
		if err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return results, nil
}

// selectRed returns the red checks, or only the one named; an unknown name is an error.
func selectRed(checks []forge.Check, only string) ([]forge.Check, error) {
	var red []forge.Check
	found := false
	for _, c := range checks {
		if c.Name == only {
			found = true
		}
		if c.Bucket == "fail" && (only == "" || c.Name == only) {
			red = append(red, c)
		}
	}
	if only != "" && !found {
		return nil, fmt.Errorf("no check named %q on this PR", only)
	}
	return red, nil
}

type analyser struct {
	src          Source
	branch       string
	module       string
	moduleReason string
	files        []string
	filesErr     error
}

func (a *analyser) check(ctx context.Context, c forge.Check) (Result, error) {
	r := Result{Check: c.Name}
	log, ok, err := a.log(ctx, c, "check", &r)
	if err != nil {
		return r, err
	}
	if ok {
		a.fromLog(log, &r)
	} else if a.filesErr != nil {
		r.Reasons = append(r.Reasons, fmt.Sprintf("changed files unavailable: %v", a.filesErr))
	}
	if err := a.redOnMain(ctx, c, log, ok, &r); err != nil {
		return r, err
	}
	r.Conclusion = conclude(r.RedOnMain, r.DiffTouches, r.EnvPattern)
	return r, nil
}

// fromLog answers questions 2 and 3 from the log of the red check.
func (a *analyser) fromLog(log string, r *Result) {
	a.diffTouches(log, r)
	if p := MatchPattern(log); p != "" {
		r.EnvPattern = &p
	} else {
		r.Reasons = append(r.Reasons, "no known environment pattern in the log")
	}
}

// redOnMain is question 1: does the same check fail on the default branch in
// the same way? A red bucket alone is not enough: main may be red for another
// reason while the PR breaks something else.
func (a *analyser) redOnMain(ctx context.Context, c forge.Check, prLog string, haveLog bool, r *Result) error {
	m, err := a.src.RefChecks(ctx, a.branch, c.Name)
	if err != nil {
		return fmt.Errorf("check %q on %s: %w", c.Name, a.branch, err)
	}
	if m == nil {
		r.Reasons = append(r.Reasons, fmt.Sprintf("no finished check %q on %s", c.Name, a.branch))
		return nil
	}
	switch m.Bucket {
	case "fail":
		return a.sameFailure(ctx, *m, prLog, haveLog, r)
	case "pass":
		v := false
		r.RedOnMain = &v
	default:
		r.Reasons = append(r.Reasons, fmt.Sprintf("check %q on %s is %q, neither red nor green", c.Name, a.branch, m.Bucket))
	}
	return nil
}

// sameFailure sets red_on_main true only when the PR log fails no package that
// main's log does not, and main's log shows the environment pattern of the PR.
func (a *analyser) sameFailure(ctx context.Context, m forge.Check, prLog string, haveLog bool, r *Result) error {
	if !haveLog {
		r.Reasons = append(r.Reasons, "no log of the PR check: cannot compare with "+a.branch)
		return nil
	}
	mainLog, ok, err := a.log(ctx, m, a.branch+" check", r)
	if err != nil || !ok {
		return err
	}
	if reason := a.compareFailures(prLog, mainLog); reason != "" {
		r.Reasons = append(r.Reasons, reason)
		return nil
	}
	v := true
	r.RedOnMain = &v
	return nil
}

// compareFailures returns why the PR failure is not main's failure, or "".
func (a *analyser) compareFailures(prLog, mainLog string) string {
	if a.module == "" {
		return a.moduleReason + ": cannot compare failed packages with " + a.branch
	}
	pr, unmapped := failedDirs(prLog, a.module)
	if len(unmapped) > 0 {
		return "failed package outside the module: " + strings.Join(unmapped, ", ")
	}
	if len(pr) == 0 {
		return "no failed Go package derivable from the log of the PR check"
	}
	onMain, _ := failedDirs(mainLog, a.module)
	if extra := missingFrom(pr, onMain); len(extra) > 0 {
		return "PR fails packages that " + a.branch + " does not: " + strings.Join(extra, ", ")
	}
	if p := MatchPattern(prLog); p != "" && !patternMatches(p, mainLog) {
		return a.branch + " log shows no such environment pattern: " + p
	}
	return ""
}

// missingFrom returns the elements of want that are not in have.
func missingFrom(want, have []string) []string {
	in := map[string]bool{}
	for _, h := range have {
		in[h] = true
	}
	var out []string
	for _, w := range want {
		if !in[w] {
			out = append(out, w)
		}
	}
	return out
}

// patternMatches reports whether the named pattern matches log.
func patternMatches(name, log string) bool {
	for _, p := range Patterns {
		if p.Name == name {
			return p.Re.MatchString(log)
		}
	}
	return false
}

// log fetches the job log of c, called who in reasons; ok is false, with a
// reason, when there is none.
func (a *analyser) log(ctx context.Context, c forge.Check, who string, r *Result) (string, bool, error) {
	if c.Job == 0 {
		r.Reasons = append(r.Reasons, who+" has no job: no log to read")
		return "", false, nil
	}
	log, err := a.src.JobLog(ctx, c.Job)
	if errors.Is(err, forge.ErrNoJobLog) {
		r.Reasons = append(r.Reasons, fmt.Sprintf("no log for job %d of the %s", c.Job, who))
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("log of job %d: %w", c.Job, err)
	}
	return log, true, nil
}

// diffTouches is question 2: does the PR diff touch a package that failed?
// A diff outside the failed packages that can still break them (go.mod,
// go.sum, non-test Go code) leaves the answer open.
func (a *analyser) diffTouches(log string, r *Result) {
	if a.filesErr != nil {
		r.Reasons = append(r.Reasons, fmt.Sprintf("changed files unavailable: %v", a.filesErr))
		return
	}
	if a.module == "" {
		r.Reasons = append(r.Reasons, a.moduleReason+": cannot map failed packages to directories")
		return
	}
	dirs, unmapped := failedDirs(log, a.module)
	if len(unmapped) > 0 {
		r.Reasons = append(r.Reasons, "failed package outside the module: "+strings.Join(unmapped, ", "))
		return
	}
	if len(dirs) == 0 {
		r.Reasons = append(r.Reasons, "no failed Go package derivable from the log")
		return
	}
	v := touches(a.files, dirs)
	if !v && changesOutside(a.files) {
		r.Reasons = append(r.Reasons, "diff changes code outside the failed packages")
		return
	}
	r.DiffTouches = &v
}

// changesOutside reports a change that can break any package: go.mod, go.sum
// or a non-test Go file.
func changesOutside(files []string) bool {
	for _, f := range files {
		base := path.Base(f)
		if base == "go.mod" || base == "go.sum" || (strings.HasSuffix(base, ".go") && !strings.HasSuffix(base, "_test.go")) {
			return true
		}
	}
	return false
}

func touches(files, dirs []string) bool {
	for _, f := range files {
		for _, d := range dirs {
			if d == "." || f == d || strings.HasPrefix(f, d+"/") {
				return true
			}
		}
	}
	return false
}

var (
	stampPrefix = regexp.MustCompile(`^\d{4}-\d\d-\d\dT[\d:.]+Z\s?`)
	failLine    = regexp.MustCompile(`^FAIL\t(\S+)`)
)

// failedDirs lists the directories of the packages the log reports as failed,
// sorted, from "FAIL\t<importpath>" lines only: never from "ok" lines. A file
// named in the log (foo_test.go:12:) belongs to the failed package whose FAIL
// line follows it, so it adds no directory of its own. Import paths outside
// the module are returned as unmapped: the picture is then incomplete.
func failedDirs(log, module string) (dirs, unmapped []string) {
	seen := map[string]bool{}
	for _, line := range strings.Split(log, "\n") {
		line = stampPrefix.ReplaceAllString(strings.TrimRight(line, "\r"), "")
		m := failLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if dir, ok := moduleDir(m[1], module); ok {
			seen[dir] = true
		} else {
			unmapped = append(unmapped, m[1])
		}
	}
	dirs = make([]string, 0, len(seen))
	for d := range seen {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	return dirs, unmapped
}

// moduleDir strips the module path from an import path.
func moduleDir(importPath, module string) (string, bool) {
	switch {
	case module == "":
		return "", false
	case importPath == module:
		return ".", true
	case strings.HasPrefix(importPath, module+"/"):
		return path.Clean(strings.TrimPrefix(importPath, module+"/")), true
	}
	return "", false
}

// parseModule reads the module path from go.mod text.
func parseModule(goMod string) (string, error) {
	for _, line := range strings.Split(goMod, "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "module" && !strings.HasPrefix(f[1], "//") {
			return strings.Trim(f[1], "\"`"), nil
		}
	}
	return "", errors.New("go.mod has no module line")
}
