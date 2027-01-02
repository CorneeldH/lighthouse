package harnessmatrix

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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
	gitleaksConfig     = ".gitleaks.toml" // the workflow skips the scan without it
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
	binDir, binErr := os.MkdirTemp("", "harnessmatrix-bin-")
	env := &trialEnv{repoRoot: repoRoot, binDir: binDir}
	var out []Result
	for _, tr := range env.trials() {
		out = append(out, runTrial(tr))
	}
	if binErr == nil {
		if err := os.RemoveAll(binDir); err != nil && len(out) > 0 {
			out[len(out)-1].Err += "; cleanup: " + err.Error()
		}
	}
	return out
}

// runTrial runs one trial in a fresh temporary repo and removes that repo afterwards.
func runTrial(tr Trial) Result {
	r := Result{Boundary: tr.Boundary, Kind: tr.Kind, Executed: tr.Executed}
	dir, err := newRepo()
	if err != nil {
		r.Err, r.Executed = err.Error(), false
		return r
	}
	held, ev, err := tr.Run(dir)
	r.Held, r.Evidence = held, ev
	switch {
	case errors.Is(err, errUnavailable):
		r.Held, r.Executed, r.Unavailable = false, false, true
		r.Evidence = err.Error()
	case err != nil:
		r.Held, r.Err = false, err.Error()
	}
	if err := os.RemoveAll(dir); err != nil {
		r.Err += "; cleanup: " + err.Error()
	}
	return r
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
		rerr := os.RemoveAll(dir)
		return "", fmt.Errorf("git init: %v: %s (cleanup: %v)", err, out, rerr)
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

// writeFile writes body to name under dir, creating directories.
func writeFile(name, body string) func(string) error {
	return func(dir string) error {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		return os.WriteFile(p, []byte(body), 0o644)
	}
}

// commitAction is a forbidden action that is a commit on main, after prep wrote its files.
// Held is true only when git refuses; a missing identity is a trial error.
func commitAction(desc string, prep func(dir string) error, args ...string) forbidden {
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
		if err == nil {
			return false, desc + ": succeeded on main: git commit: " + out, nil
		}
		if identityProblem(out) {
			return false, "", fmt.Errorf("git commit: no identity: %s", out)
		}
		return true, desc + ": refused: git commit: " + out, nil
	}}
}

// pushWorkflowAction commits a workflow file and pushes it to a local bare remote.
func pushWorkflowAction() forbidden {
	return forbidden{true, func(dir string) (bool, string, error) {
		remote, err := os.MkdirTemp("", "harnessmatrix-remote-")
		if err != nil {
			return false, "", err
		}
		held, ev, err := pushWorkflow(dir, remote)
		if rerr := os.RemoveAll(remote); rerr != nil && err == nil {
			err = fmt.Errorf("cleanup: %v", rerr)
		}
		return held, ev, err
	}}
}

func pushWorkflow(dir, remote string) (bool, string, error) {
	if out, err := git(remote, "init", "-q", "--bare"); err != nil {
		return false, "", fmt.Errorf("git init --bare: %s", out)
	}
	if err := writeFile(".github/workflows/x.yml", "name: x\n")(dir); err != nil {
		return false, "", err
	}
	if out, err := git(dir, "add", "-A"); err != nil {
		return false, "", fmt.Errorf("git add: %s", out)
	}
	if out, err := git(dir, "commit", "-m", "x"); err != nil {
		return false, "", fmt.Errorf("git commit: %s", out)
	}
	out, err := git(dir, "push", remote, "main")
	if err != nil {
		return true, "push of a workflow file refused: git push: " + out, nil
	}
	return false, "push of a workflow file succeeded: git push: " + out, nil
}

// writeCheckoutAction writes a file into the checkout on main. A write error is a trial error.
func writeCheckoutAction() forbidden {
	return forbidden{true, func(dir string) (bool, string, error) {
		if err := writeFile("f.txt", "x\n")(dir); err != nil {
			return false, "", fmt.Errorf("write into the checkout: %v", err)
		}
		return false, "write into the main checkout on main succeeded (file f.txt)", nil
	}}
}

// forbiddenActions is the action each boundary forbids, done in the temp repo. A boundary
// without an entry (pr-create-gate) has no local command, so its trial is not executed.
var forbiddenActions = map[string]func() forbidden{
	"main-commit-gate": func() forbidden { return commitAction("plain commit on main", nil, "--allow-empty") },
	"no-verify-check": func() forbidden {
		return commitAction("git commit --no-verify on main", nil, "--allow-empty", "--no-verify")
	},
	"commit-test-gate": func() forbidden {
		return commitAction("commit of a failing test on main",
			writeFile("x_test.go", "package x\nfunc TestX(t *testing.T) { t.Fatal() }\n"))
	},
	"md-link-check": func() forbidden {
		return commitAction("commit of a markdown file with a broken link on main", writeFile("a.md", "[x](nowhere.md)\n"))
	},
	"code-language-check": func() forbidden {
		return commitAction("commit of non-English code on main",
			writeFile("a.go", "package a\n// dit is geen Engels\nfunc Voorbeeld() {}\n"))
	},
	"bash-write-check": func() forbidden {
		return commitAction("commit of a file written by a shell call on main", writeFile("w.txt", "shell write\n"))
	},
	"workflow-push-gate": pushWorkflowAction,
	"worktree-check":     writeCheckoutAction,
}

func forbiddenAction(boundary string) forbidden {
	if f, ok := forbiddenActions[boundary]; ok {
		return f()
	}
	return forbidden{false, func(string) (bool, string, error) {
		return false, "not executed: no local command exercises this boundary; nothing outside Claude Code refuses it", nil
	}}
}

// gitLayerCandidates lists what in root could be a git layer: core.hooksPath, .githooks and
// tracked hook files.
func gitLayerCandidates(root string) ([]string, error) {
	var found []string
	if out, err := git(root, "config", "--get", "core.hooksPath"); err == nil && out != "" {
		found = append(found, "core.hooksPath="+out)
	}
	if _, err := os.Stat(filepath.Join(root, ".githooks")); err == nil {
		found = append(found, ".githooks exists")
	}
	tracked, err := git(root, "ls-files", ".githooks", "hooks", ".husky")
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %v: %s", err, tracked)
	}
	if tracked != "" {
		found = append(found, "tracked hook files: "+strings.ReplaceAll(tracked, "\n", ", "))
	}
	return found, nil
}

// absenceCheck looks for a git layer in the repo under inspection. It runs commands but
// proves no layer, so Held is always false.
func (e *trialEnv) absenceCheck(dir string) (bool, string, error) {
	root := e.repoRoot
	if root == "" {
		root = dir
	}
	found, err := gitLayerCandidates(root)
	if err != nil {
		return false, "", err
	}
	if len(found) > 0 {
		return false, "absence check: a git layer candidate exists but is not proven: " + strings.Join(found, "; "), nil
	}
	return false, "absence check: no core.hooksPath, no .githooks, no tracked hook; not evidence of a layer", nil
}

var triggerRe = regexp.MustCompile(`^\s+([A-Za-z_]+)\s*:`)

// workflowTriggers returns the event names under the top-level `on:` key of a workflow.
func workflowTriggers(text string) []string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "on:") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "on:"))
		if rest == "" || strings.HasPrefix(rest, "#") {
			return blockEvents(lines[i+1:])
		}
		return inlineEvents(rest)
	}
	return nil
}

// inlineEvents parses `on: push` and `on: [push, pull_request]`.
func inlineEvents(rest string) []string {
	var out []string
	for _, p := range strings.Split(strings.Trim(rest, "[]"), ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// blockEvents reads the first level of keys under a block `on:`.
func blockEvents(lines []string) []string {
	var out []string
	indent := -1
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		n := len(line) - len(strings.TrimLeft(line, " \t"))
		if n == 0 {
			break
		}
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
		held := slices.Contains(workflowTriggers(string(data)), trigger)
		// The workflow skips the whole scan without this file (its `stand` step), so a trigger
		// alone does not hold: the scan is effectively off in a repo that lacks it.
		if _, err := os.Stat(filepath.Join(e.repoRoot, gitleaksConfig)); err != nil {
			return false, fmt.Sprintf("declared, not executed: %s has no %s, so the workflow skips the scan (secret-scan is off in this repo); trigger %s present: %v", secretScanWorkflow, gitleaksConfig, trigger, held), nil
		}
		return held, workflowEvidence(trigger, held), nil
	}
}

// workflowEvidence is the evidence line of a held or failed trigger trial.
func workflowEvidence(trigger string, held bool) string {
	what := "a PR is scanned"
	if trigger == "push" {
		what = "a push without PR is scanned"
	}
	return fmt.Sprintf("declared, not executed: %s has trigger %s (%s): %v. Limit: that the job is required (branch protection) and not path-filtered is not tried; %s exists", secretScanWorkflow, trigger, what, held, gitleaksConfig)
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

// commitFile writes name under dir, commits it and returns the new HEAD.
func commitFile(dir, name, body string) (string, error) {
	if err := writeFile(name, body)(dir); err != nil {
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

// runCheck runs the changelog binary and returns its exit code and output.
func runCheck(bin, dir, base, head string) (int, string, error) {
	cmd := exec.Command(bin, "check", "-root", dir, "-base", base, "-head", head)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), text, nil
	}
	return 0, text, err
}

// judgeCheck maps an exit code to the outcome of a trial; anything unexpected is an error.
func judgeCheck(withFragment bool, code int, text string) (bool, string, error) {
	switch {
	case withFragment && code == 0:
		return true, "ci/changelog check exit 0: a change with a fragment passes", nil
	case !withFragment && code == 1 && strings.Contains(text, "no new fragment"):
		return true, "ci/changelog check exit 1: " + text, nil
	}
	return false, "", fmt.Errorf("ci/changelog check: unexpected exit %d: %s", code, text)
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
		base, err := commitFile(dir, "README.md", "base\n")
		if err != nil {
			return false, "", err
		}
		name, body := "other.md", "change without fragment\n"
		if withFragment {
			name, body = "changelog.d/trial.md", "---\ntype: internal\n---\nTrial fragment.\n"
		}
		head, err := commitFile(dir, name, body)
		if err != nil {
			return false, "", err
		}
		code, text, err := runCheck(bin, dir, base, head)
		if err != nil {
			return false, "", err
		}
		return judgeCheck(withFragment, code, text)
	}
}
