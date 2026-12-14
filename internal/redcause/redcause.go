package redcause

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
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
// set, restricts it to that check name. The module path is read from go.mod in
// the working directory.
func Analyse(ctx context.Context, src Source, pr int, only, defaultBranch string) ([]Result, error) {
	module := ""
	if b, err := os.ReadFile("go.mod"); err == nil {
		module, _ = parseModule(string(b))
	}
	return AnalyseModule(ctx, src, pr, only, defaultBranch, module)
}

// AnalyseModule is Analyse with the module path given; an empty module means
// no failed package can be mapped to a directory.
func AnalyseModule(ctx context.Context, src Source, pr int, only, defaultBranch, module string) ([]Result, error) {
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
	a := analyser{src: src, branch: defaultBranch, module: module, files: files, filesErr: filesErr}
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
	src      Source
	branch   string
	module   string
	files    []string
	filesErr error
}

func (a *analyser) check(ctx context.Context, c forge.Check) (Result, error) {
	r := Result{Check: c.Name}
	if err := a.redOnMain(ctx, c, &r); err != nil {
		return r, err
	}
	log, ok, err := a.log(ctx, c, &r)
	if err != nil {
		return r, err
	}
	if ok {
		a.diffTouches(log, &r)
		if p := MatchPattern(log); p != "" {
			r.EnvPattern = &p
		} else {
			r.Reasons = append(r.Reasons, "no known environment pattern in the log")
		}
	}
	r.Conclusion = conclude(r.RedOnMain, r.DiffTouches, r.EnvPattern)
	return r, nil
}

// redOnMain is question 1: is the same check red on the default branch?
func (a *analyser) redOnMain(ctx context.Context, c forge.Check, r *Result) error {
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
		v := true
		r.RedOnMain = &v
	case "pass":
		v := false
		r.RedOnMain = &v
	default:
		r.Reasons = append(r.Reasons, fmt.Sprintf("check %q on %s is %q, neither red nor green", c.Name, a.branch, m.Bucket))
	}
	return nil
}

// log fetches the job log; ok is false, with a reason, when there is none.
func (a *analyser) log(ctx context.Context, c forge.Check, r *Result) (string, bool, error) {
	if c.Job == 0 {
		r.Reasons = append(r.Reasons, "check has no job: no log to read")
		return "", false, nil
	}
	log, err := a.src.JobLog(ctx, c.Job)
	if errors.Is(err, forge.ErrNoJobLog) {
		r.Reasons = append(r.Reasons, fmt.Sprintf("no log for job %d", c.Job))
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("log of job %d: %w", c.Job, err)
	}
	return log, true, nil
}

// diffTouches is question 2: does the PR diff touch a package that failed?
func (a *analyser) diffTouches(log string, r *Result) {
	if a.filesErr != nil {
		r.Reasons = append(r.Reasons, fmt.Sprintf("changed files unavailable: %v", a.filesErr))
		return
	}
	if a.module == "" {
		r.Reasons = append(r.Reasons, "module path unknown (go.mod unreadable): cannot map failed packages to directories")
		return
	}
	dirs := failedDirs(log, a.module)
	if len(dirs) == 0 {
		r.Reasons = append(r.Reasons, "no failed Go package derivable from the log")
		return
	}
	v := touches(a.files, dirs)
	r.DiffTouches = &v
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
// the module are ignored.
func failedDirs(log, module string) []string {
	seen := map[string]bool{}
	for _, line := range strings.Split(log, "\n") {
		line = stampPrefix.ReplaceAllString(strings.TrimRight(line, "\r"), "")
		m := failLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if dir, ok := moduleDir(m[1], module); ok {
			seen[dir] = true
		}
	}
	dirs := make([]string, 0, len(seen))
	for d := range seen {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	return dirs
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
		if f := strings.Fields(line); len(f) == 2 && f[0] == "module" {
			return strings.Trim(f[1], `"`), nil
		}
	}
	return "", errors.New("no module line in go.mod")
}
