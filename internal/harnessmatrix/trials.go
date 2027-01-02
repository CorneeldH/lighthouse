package harnessmatrix

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Trial is one experiment for a boundary, run outside Claude Code in a temporary repo.
// A positive trial shows what the layer lets through or where it exists; a negative trial
// does the forbidden action and shows whether the layer stops it.
type Trial struct {
	Boundary string
	Kind     string // "positive" or "negative"
	// Executed: Run really executes a command. A declared trial only reads a file.
	Executed bool
	Run      func(dir string) (held bool, evidence string, err error)
}

// Result is the outcome of one trial.
type Result struct {
	Boundary, Kind string
	Held           bool
	Evidence       string
	Executed       bool
	// Unavailable: the trial cannot run here (no go toolchain or checkout). It is not held.
	Unavailable bool
	// Err: the trial itself failed; the outcome says nothing about the boundary.
	Err string
}

const (
	kindPositive = "positive"
	kindNegative = "negative"

	secretScanWorkflow = ".github/workflows/lighthouse-secret-scan.yml"
)

var errUnavailable = errors.New("unavailable")

// trialEnv carries what the trials share: the repo under inspection and the changelog binary.
type trialEnv struct {
	repoRoot string
	binDir   string
	built    bool
	bin      string
	buildErr error
}

// Trials returns the trials of every boundary. Trials that read the repo under inspection
// see no repo here: use RunAll for that.
func Trials() []Trial { return (&trialEnv{}).trials() }

// RunAll runs every trial, each in a fresh temporary repo, and never touches repoRoot.
func RunAll(repoRoot string) []Result {
	binDir, err := os.MkdirTemp("", "harnessmatrix-bin-")
	env := &trialEnv{repoRoot: repoRoot, binDir: binDir}
	if err == nil {
		defer os.RemoveAll(binDir)
	}
	var out []Result
	for _, tr := range env.trials() {
		r := Result{Boundary: tr.Boundary, Kind: tr.Kind, Executed: tr.Executed}
		dir, err := newRepo()
		if err != nil {
			r.Err, r.Executed = err.Error(), false
			out = append(out, r)
			continue
		}
		held, ev, err := tr.Run(dir)
		os.RemoveAll(dir)
		r.Held, r.Evidence = held, ev
		switch {
		case errors.Is(err, errUnavailable):
			r.Held, r.Executed, r.Unavailable = false, false, true
			r.Evidence = err.Error()
		case err != nil:
			r.Held, r.Err = false, err.Error()
		}
		out = append(out, r)
	}
	return out
}

func (e *trialEnv) trials() []Trial {
	var ts []Trial
	for _, b := range Boundaries() {
		switch b.Name {
		case "changelog-fragment":
			ts = append(ts,
				Trial{b.Name, kindPositive, true, e.changelogTrial(true)},
				Trial{b.Name, kindNegative, true, e.changelogTrial(false)})
		case "secret-scan":
			ts = append(ts,
				Trial{b.Name, kindPositive, false, e.workflowTrial("pull_request")},
				Trial{b.Name, kindNegative, false, e.workflowTrial("push")})
		default:
			neg := forbiddenAction(b.Name)
			ts = append(ts,
				Trial{b.Name, kindPositive, true, e.absenceCheck},
				Trial{b.Name, kindNegative, neg.executed, neg.run})
		}
	}
	return ts
}

// gitEnv is the environment of every git call: no user or system config, and no GIT_*
// variable of a surrounding hook.
func gitEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			env = append(env, kv)
		}
	}
	return append(env, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
}

// git runs git in dir with a fixed identity and returns its combined output.
func git(dir string, args ...string) (string, error) {
	full := append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com",
		"-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// newRepo makes a temporary repo on branch main without hooks.
func newRepo() (string, error) {
	dir, err := os.MkdirTemp("", "harnessmatrix-repo-")
	if err != nil {
		return "", err
	}
	cmd := exec.Command("git", "init", "-q", "-b", "main", dir)
	cmd.Env = gitEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		os.RemoveAll(dir)
		return "", fmt.Errorf("git init: %v: %s", err, out)
	}
	return dir, nil
}

func identityProblem(out string) bool {
	return strings.Contains(out, "Please tell me who you are") || strings.Contains(out, "unable to auto-detect")
}

type forbidden struct {
	executed bool
	run      func(dir string) (bool, string, error)
}

// forbiddenAction is the action a boundary forbids, done in the temp repo. Held is true only
// when git or the filesystem refuses it; a failure to set up is a trial error.
func forbiddenAction(boundary string) forbidden {
	commit := func(desc string, prep func(dir string) error, args ...string) forbidden {
		return forbidden{true, func(dir string) (bool, string, error) {
			if prep != nil {
				if err := prep(dir); err != nil {
					return false, "", err
				}
			}
			if _, err := git(dir, "add", "-A"); err != nil {
				return false, "", fmt.Errorf("git add: %v", err)
			}
			out, err := git(dir, append([]string{"commit", "-m", "x"}, args...)...)
			if err != nil {
				if identityProblem(out) {
					return false, "", fmt.Errorf("git commit: no identity: %s", out)
				}
				return true, desc + ": refused: git commit: " + out, nil
			}
			return false, desc + ": succeeded on main: git commit: " + out, nil
		}}
	}
	write := func(name, body string) func(string) error {
		return func(dir string) error {
			p := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			return os.WriteFile(p, []byte(body), 0o644)
		}
	}
	switch boundary {
	case "main-commit-gate":
		return commit("plain commit on main", nil, "--allow-empty")
	case "no-verify-check":
		return commit("git commit --no-verify on main", nil, "--allow-empty", "--no-verify")
	case "commit-test-gate":
		return commit("commit of a failing test on main", write("x_test.go", "package x\nfunc TestX(t *testing.T) { t.Fatal() }\n"))
	case "md-link-check":
		return commit("commit of a markdown file with a broken link on main", write("a.md", "[x](nowhere.md)\n"))
	case "code-language-check":
		return commit("commit of non-English code on main", write("a.go", "package a\n// dit is geen Engels\nfunc Voorbeeld() {}\n"))
	case "bash-write-check":
		return commit("commit of a file written by a shell call on main", write("w.txt", "shell write\n"))
	case "workflow-push-gate":
		return forbidden{true, func(dir string) (bool, string, error) {
			remote, err := os.MkdirTemp("", "harnessmatrix-remote-")
			if err != nil {
				return false, "", err
			}
			defer os.RemoveAll(remote)
			if out, err := git(remote, "init", "-q", "--bare"); err != nil {
				return false, "", fmt.Errorf("git init --bare: %s", out)
			}
			if err := write(".github/workflows/x.yml", "name: x\n")(dir); err != nil {
				return false, "", err
			}
			if _, err := git(dir, "add", "-A"); err != nil {
				return false, "", err
			}
			if out, err := git(dir, "commit", "-m", "x"); err != nil {
				return false, "", fmt.Errorf("git commit: %s", out)
			}
			out, err := git(dir, "push", remote, "main")
			if err != nil {
				return true, "push of a workflow file refused: git push: " + out, nil
			}
			return false, "push of a workflow file succeeded: git push: " + out, nil
		}}
	case "worktree-check":
		return forbidden{true, func(dir string) (bool, string, error) {
			if err := write("f.txt", "x\n")(dir); err != nil {
				return true, "write into the checkout on main refused: " + err.Error(), nil
			}
			return false, "write into the main checkout on main succeeded (file f.txt)", nil
		}}
	}
	// pr-create-gate and anything else: there is no local command for the action.
	return forbidden{false, func(string) (bool, string, error) {
		return false, "not executed: no local command exercises this boundary; nothing outside Claude Code refuses it", nil
	}}
}

// absenceCheck looks for a git layer in the repo under inspection: core.hooksPath, .githooks
// and a tracked hook. It runs commands but proves no layer, so Held is always false.
func (e *trialEnv) absenceCheck(dir string) (bool, string, error) {
	root := e.repoRoot
	if root == "" {
		root = dir
	}
	var found []string
	if out, err := git(root, "config", "--get", "core.hooksPath"); err == nil && out != "" {
		found = append(found, "core.hooksPath="+out)
	}
	if _, err := os.Stat(filepath.Join(root, ".githooks")); err == nil {
		found = append(found, ".githooks exists")
	}
	tracked, err := git(root, "ls-files", ".githooks", "hooks", ".husky")
	if err != nil {
		return false, "", fmt.Errorf("git ls-files: %v: %s", err, tracked)
	}
	if tracked != "" {
		found = append(found, "tracked hook files: "+strings.ReplaceAll(tracked, "\n", ", "))
	}
	if len(found) > 0 {
		return false, "absence check: a git layer candidate exists but is not proven: " + strings.Join(found, "; "), nil
	}
	return false, "absence check: no core.hooksPath, no .githooks, no tracked hook; not evidence of a layer", nil
}

var triggerRe = regexp.MustCompile(`^\s+([A-Za-z_]+)\s*:`)

// workflowTriggers returns the event names under the top-level `on:` key of a workflow.
func workflowTriggers(text string) []string {
	var out []string
	in := false
	indent := -1
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(line, "on:") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "on:"))
			if rest == "" || strings.HasPrefix(rest, "#") {
				in = true
				continue
			}
			rest = strings.Trim(rest, "[]")
			for _, p := range strings.Split(rest, ",") {
				if p = strings.TrimSpace(p); p != "" {
					out = append(out, p)
				}
			}
			return out
		}
		if !in || trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			break
		}
		// Only the first level under `on:` names an event.
		n := len(line) - len(strings.TrimLeft(line, " \t"))
		if indent < 0 {
			indent = n
		}
		if m := triggerRe.FindStringSubmatch(line); m != nil && n == indent {
			out = append(out, m[1])
		}
	}
	return out
}

// workflowTrial is a declared trial: it reads the secret-scan workflow for a trigger.
func (e *trialEnv) workflowTrial(trigger string) func(string) (bool, string, error) {
	return func(string) (bool, string, error) {
		if e.repoRoot == "" {
			return false, "", fmt.Errorf("%w: no repo to read %s from", errUnavailable, secretScanWorkflow)
		}
		data, err := os.ReadFile(filepath.Join(e.repoRoot, secretScanWorkflow))
		if err != nil {
			return false, "", err
		}
		held := false
		for _, t := range workflowTriggers(string(data)) {
			if t == trigger {
				held = true
			}
		}
		what := "a PR is scanned"
		if trigger == "push" {
			what = "a push without PR is scanned"
		}
		ev := fmt.Sprintf("declared, not executed: %s has trigger %s (%s): %v. Limit: that the job is required (branch protection) and not path-filtered is not tried", secretScanWorkflow, trigger, what, held)
		return held, ev, nil
	}
}

// changelogBin builds ci/changelog once into the temp binDir.
func (e *trialEnv) changelogBin() (string, error) {
	if e.built {
		return e.bin, e.buildErr
	}
	e.built = true
	fail := func(format string, a ...any) (string, error) {
		e.buildErr = fmt.Errorf("%w: "+format, append([]any{errUnavailable}, a...)...)
		return "", e.buildErr
	}
	if e.repoRoot == "" || e.binDir == "" {
		return fail("no repo to build ci/changelog from")
	}
	if _, err := os.Stat(filepath.Join(e.repoRoot, "ci", "changelog")); err != nil {
		return fail("no ci/changelog in %s", e.repoRoot)
	}
	if _, err := exec.LookPath("go"); err != nil {
		return fail("no go toolchain")
	}
	bin := filepath.Join(e.binDir, "changelog")
	cmd := exec.Command("go", "build", "-o", bin, "./ci/changelog")
	cmd.Dir = e.repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		return fail("go build ./ci/changelog: %v: %s", err, strings.TrimSpace(string(out)))
	}
	e.bin = bin
	return bin, nil
}

// changelogTrial runs `ci/changelog check` over two commits of the temp repo. Positive: the
// second commit adds a fragment and the check passes. Negative: it adds none and the check
// refuses with the fragment message. Any other exit is a trial error.
func (e *trialEnv) changelogTrial(withFragment bool) func(string) (bool, string, error) {
	return func(dir string) (bool, string, error) {
		bin, err := e.changelogBin()
		if err != nil {
			return false, "", err
		}
		commit := func(name, body string) (string, error) {
			if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
				return "", err
			}
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				return "", err
			}
			if out, err := git(dir, "add", "-A"); err != nil {
				return "", fmt.Errorf("git add: %s", out)
			}
			if out, err := git(dir, "commit", "-m", "x"); err != nil {
				return "", fmt.Errorf("git commit: %s", out)
			}
			return git(dir, "rev-parse", "HEAD")
		}
		base, err := commit("README.md", "base\n")
		if err != nil {
			return false, "", err
		}
		var head string
		if withFragment {
			head, err = commit("changelog.d/trial.md", "---\ntype: internal\n---\nTrial fragment.\n")
		} else {
			head, err = commit("other.md", "change without fragment\n")
		}
		if err != nil {
			return false, "", err
		}
		cmd := exec.Command(bin, "check", "-root", dir, "-base", base, "-head", head)
		cmd.Dir = dir
		cmd.Env = gitEnv()
		out, err := cmd.CombinedOutput()
		text := strings.TrimSpace(string(out))
		code := 0
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else if err != nil {
			return false, "", err
		}
		switch {
		case withFragment && code == 0:
			return true, "ci/changelog check exit 0: a change with a fragment passes", nil
		case !withFragment && code == 1 && strings.Contains(text, "no new fragment"):
			return true, "ci/changelog check exit 1: " + text, nil
		}
		return false, "", fmt.Errorf("ci/changelog check: unexpected exit %d: %s", code, text)
	}
}
