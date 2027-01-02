package repopins

import (
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/secretscan"
)

// A production change that fails this test: a new job in ci.yml stays outside `needs` of ci-ok, so
// a red run of it does not block a merge; or ci-ok loses `if: always()`, and GitHub counts the
// skipped job as passed.
func TestCIOKNeedsEveryJob(t *testing.T) {
	job := ciJob(t, "ci-ok")
	m := regexp.MustCompile(`(?m)^    needs: \[([^\]]*)\]$`).FindStringSubmatch(job)
	if m == nil {
		t.Fatal("ci-ok has no one-line `needs: [...]`")
	}
	got := strings.Split(m[1], ", ")
	slices.Sort(got)
	var want []string
	for name := range ciJobs(t) {
		if name != "ci-ok" {
			want = append(want, name)
		}
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("ci-ok needs %q, want every other job of ci.yml %q", got, want)
	}
	mustMatch(t, "ci-ok", job, `^    if: always\(\)$`)
	mustContain(t, "ci-ok", job, "NEEDS: ${{ toJSON(needs) }}")
}

// A production change that fails this test: a manual run of ci.yml, which skips the jobs that only
// a PR has, reports a green `ci-ok` on the same commit and can hide the red one of the PR; or the
// secret scan gets another condition and is skipped on a PR.
func TestCIOKOfAManualRunHasAnotherName(t *testing.T) {
	mustMatch(t, "ci-ok", ciJob(t, "ci-ok"),
		`^    name: \$\{\{ github\.event_name == 'pull_request' && 'ci-ok' \|\| 'ci-ok-manual' \}\}$`)
	mustMatch(t, "secret-scan-pr", ciJob(t, "secret-scan-pr"), `^    if: github\.event_name == 'pull_request'$`)
}

// runScript runs a run block with bash, as the runner does, and returns its output and exit code.
func runScript(t *testing.T, dir, script string, env ...string) (string, int) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}
	cmd := exec.Command(bash, "-e", "-c", script)
	cmd.Dir = dir
	cmd.Env = append(uiEnv(dir), env...)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("run script: %v", err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

// A production change that fails this test: ci-ok turns green on a failed or cancelled job, on
// jobs that were skipped because `changes` failed, or on input it cannot read.
func TestCIOKVerdict(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not found")
	}
	blocks := runBlocks(ciJob(t, "ci-ok"))
	if len(blocks) != 1 {
		t.Fatalf("ci-ok has %d run blocks, want 1", len(blocks))
	}
	cases := []struct {
		name, needs string
		code        int
		want        string
	}{
		{"all green", `{"changes":{"result":"success"},"go":{"result":"success"}}`, 0, ""},
		{"skipped on purpose", `{"changes":{"result":"success"},"go":{"result":"skipped"}}`, 0, ""},
		{"changes failed, the rest skipped", `{"changes":{"result":"failure"},"go":{"result":"skipped"}}`, 1, "changes: failure"},
		{"changes skipped", `{"changes":{"result":"skipped"},"go":{"result":"skipped"}}`, 1, "changes: skipped"},
		{"one job failed", `{"changes":{"result":"success"},"web":{"result":"failure"}}`, 1, "web: failure"},
		{"one job cancelled", `{"changes":{"result":"success"},"web":{"result":"cancelled"}}`, 1, "web: cancelled"},
		{"no input", ``, 1, ""},
		{"no JSON", `not json`, 1, ""},
		{"without changes", `{"go":{"result":"success"}}`, 1, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, code := runScript(t, t.TempDir(), blocks[0], "NEEDS="+c.needs)
			if code != c.code || !strings.Contains(out, c.want) {
				t.Errorf("exit %d, output %q; want exit %d with %q", code, out, c.code, c.want)
			}
		})
	}
}

// A production change that fails this test: the job scans only the last commit of the PR, or lets
// a revision the checkout lacks through to gitleaks, which exits 0 on it.
func TestSecretScanPRScansTheWholeRange(t *testing.T) {
	var scan string
	for _, block := range runBlocks(ciJob(t, "secret-scan-pr")) {
		if strings.Contains(block, "gitleaks git") {
			scan = block
		}
	}
	if scan == "" {
		t.Fatal("secret-scan-pr has no run block that calls `gitleaks git`")
	}
	needTools(t)
	repo := t.TempDir()
	uiGit(t, repo, "init", "-q", "-b", "main")
	uiGit(t, repo, "config", "user.name", "test")
	uiGit(t, repo, "config", "user.email", "test@example.com")
	var commits []string
	for _, name := range []string{"one", "two", "three"} {
		uiWrite(t, filepath.Join(repo, name), name)
		uiGit(t, repo, "add", name)
		uiGit(t, repo, "commit", "-q", "-m", name)
		commits = append(commits, uiGit(t, repo, "rev-parse", "HEAD"))
	}
	script := "gitleaks() { printf 'GITLEAKS %s\\n' \"$*\"; }\n" + scan

	out, code := runScript(t, repo, script, "BASE="+commits[0], "HEAD="+commits[2])
	if want := "--log-opts=" + commits[0] + ".." + commits[2]; code != 0 || !strings.Contains(out, want) {
		t.Errorf("whole range: exit %d, output %q; want exit 0 with %q", code, out, want)
	}
	unknown := strings.Repeat("d", 40)
	for _, c := range []struct{ name, base, head string }{
		{"unknown base", unknown, commits[2]},
		{"unknown head", commits[0], unknown},
	} {
		out, code = runScript(t, repo, script, "BASE="+c.base, "HEAD="+c.head)
		if code != 1 || strings.Contains(out, "GITLEAKS") {
			t.Errorf("%s: exit %d, output %q; want exit 1 without a gitleaks call", c.name, code, out)
		}
	}
}

// A production change that fails this test: one of the two gitleaks installs in ci.yml moves to
// another version than the binary pins, so the PR scan judges by other rules.
func TestCIGitleaksPinsMatchBinary(t *testing.T) {
	pins := regexp.MustCompile(`(?m)^\s+VERSION: (\S+)$`)
	found := 0
	for name, body := range ciJobs(t) {
		for _, step := range stepsWith(body, "gitleaks/releases/download") {
			m := pins.FindStringSubmatch(step)
			if m == nil {
				t.Errorf("job %s installs gitleaks without a VERSION", name)
				continue
			}
			found++
			if m[1] != secretscan.GitleaksVersion {
				t.Errorf("job %s installs gitleaks %s, secretscan.GitleaksVersion pins %s", name, m[1], secretscan.GitleaksVersion)
			}
		}
	}
	if found < 2 {
		t.Errorf("%d gitleaks installs in ci.yml, want at least 2 (secret-scan and secret-scan-pr)", found)
	}
}

// A production change that fails this test: a required job starts to need a secret. A PR from a
// fork gets none, so it could never merge.
func TestRequiredCIJobsUseNoSecrets(t *testing.T) {
	for _, name := range []string{"ci-ok", "secret-scan-pr"} {
		mustNotContain(t, name, ciJob(t, name), "secrets.")
	}
}
