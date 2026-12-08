package packcontract

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/CorneeldH/lighthouse/internal/packs"
	"github.com/CorneeldH/lighthouse/internal/secretscan"
)

// The pack workflow pack/core/workflows/secret-scan.yml: gitleaks over the commits of a PR or a
// push, with the .gitleaks.toml of the repo. The version is the pin of internal/secretscan.

const secretScanWorkflow = "core/workflows/secret-scan.yml"

const secretScanDefaultBranch = "release'candidate"

type secretScanStep struct {
	Name string            `yaml:"name"`
	ID   string            `yaml:"id"`
	If   string            `yaml:"if"`
	Uses string            `yaml:"uses"`
	Env  map[string]string `yaml:"env"`
	Run  string            `yaml:"run"`
}

type secretScanLane struct {
	On   map[string]any `yaml:"on"`
	Jobs map[string]struct {
		Steps []secretScanStep `yaml:"steps"`
	} `yaml:"jobs"`
	raw string
}

// secretScanFilled fills the workflow the way init does and parses it.
func secretScanFilled(t *testing.T) secretScanLane {
	t.Helper()
	out, missing, err := packs.Fill([]byte(readPack(t, secretScanWorkflow)), func(key string) (string, bool, error) {
		if key == "forge.default_branch" {
			return secretScanDefaultBranch, true, nil
		}
		return "", false, nil
	})
	if err != nil || len(missing) > 0 {
		t.Fatalf("fill: missing %v, err %v", missing, err)
	}
	var lane secretScanLane
	if err := yaml.Unmarshal(out, &lane); err != nil {
		t.Fatal(err)
	}
	lane.raw = string(out)
	if len(lane.Jobs) != 1 || len(lane.Jobs["gitleaks"].Steps) == 0 {
		t.Fatalf("jobs %v, want only gitleaks", lane.Jobs)
	}
	return lane
}

func secretScanStepNamed(t *testing.T, name string) secretScanStep {
	t.Helper()
	for _, s := range secretScanFilled(t).Jobs["gitleaks"].Steps {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no step %q", name)
	return secretScanStep{}
}

// Classification: fails when the VERSION in the workflow drifts from the pin in internal/secretscan.
func TestSecretScanWorkflowPinMatchesBinary(t *testing.T) {
	got := secretScanStepNamed(t, "install gitleaks").Env["VERSION"]
	if got != secretscan.GitleaksVersion {
		t.Errorf("workflow VERSION %q, secretscan.GitleaksVersion %q", got, secretscan.GitleaksVersion)
	}
}

// Classification: fails when the archive is no longer checked against a sha256.
func TestSecretScanWorkflowChecksSha256(t *testing.T) {
	step := secretScanStepNamed(t, "install gitleaks")
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(step.Env["SHA256"]) {
		t.Errorf("SHA256 %q is no 64 hex characters", step.Env["SHA256"])
	}
	wantAll(t, step.Run, "sha256sum -c")
	ci, err := os.ReadFile(filepath.Join(packRoot, "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, string(ci), "SHA256: "+step.Env["SHA256"])
}

// Classification: fails when a trigger or a range of the scan changes, or a placeholder stays.
func TestSecretScanWorkflowScansPRAndPushRange(t *testing.T) {
	lane := secretScanFilled(t)
	for _, ev := range []string{"pull_request", "push"} {
		if _, ok := lane.On[ev]; !ok {
			t.Errorf("no %s trigger in %v", ev, lane.On)
		}
	}
	pr := secretScanStepNamed(t, "scan the commits of this PR")
	wantAll(t, pr.Env["BASE"]+pr.Env["HEAD"], "github.event.pull_request.base.sha", "github.event.pull_request.head.sha")
	wantAll(t, pr.Run, `"$BASE..$HEAD"`, "--config .gitleaks.toml")
	push := secretScanStepNamed(t, "scan the commits of this push")
	wantAll(t, push.Env["BEFORE"]+push.Env["AFTER"], "github.event.before", "github.sha")
	wantAll(t, push.Env["DEFAULT_BRANCH"], "github.event.repository.default_branch")
	wantAll(t, push.Run, "--config .gitleaks.toml", `"$DEFAULT_BRANCH"`)
	wantNone(t, lane.raw, "@@")
}

// Classification: fails when a value is pasted into a run script, by init (`@@key@@`) or by
// Actions (`${{ }}`): a default branch with a quote, such as release'candidate, then breaks the
// shell. The values reach the scripts only through env.
func TestSecretScanWorkflowRunScriptsTakeNoPastedValues(t *testing.T) {
	raw := readPack(t, secretScanWorkflow)
	var lane secretScanLane
	if err := yaml.Unmarshal([]byte(raw), &lane); err != nil {
		t.Fatal(err)
	}
	for _, s := range lane.Jobs["gitleaks"].Steps {
		wantNone(t, s.Run, "@@", "${{")
	}
}

// runStand runs the `stand` step with bash -e in dir and returns the GITHUB_OUTPUT text.
func runStand(t *testing.T, dir string) string {
	t.Helper()
	bash := needTool(t, "bash")
	out := filepath.Join(t.TempDir(), "output")
	writeFile(t, out, "")
	c := exec.Command(bash, "-e", "-c", secretScanStepNamed(t, "stand").Run)
	c.Dir = dir
	c.Env = []string{"PATH=" + os.Getenv("PATH"), "GITHUB_OUTPUT=" + out}
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatalf("stand: %v\n%s", err, b)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Classification: fails when the scan runs without .gitleaks.toml, or a later step ignores the stand.
func TestSecretScanWorkflowSkipsWithoutGitleaksToml(t *testing.T) {
	if got := secretScanStepNamed(t, "stand").ID; got != "stand" {
		t.Fatalf("stand id %q", got)
	}
	without := t.TempDir()
	if got := runStand(t, without); !strings.Contains(got, "scan=false") {
		t.Errorf("without .gitleaks.toml: output %q, want scan=false", got)
	}
	with := t.TempDir()
	writeFile(t, filepath.Join(with, ".gitleaks.toml"), "title = \"x\"\n")
	if got := runStand(t, with); !strings.Contains(got, "scan=true") {
		t.Errorf("with .gitleaks.toml: output %q, want scan=true", got)
	}
	steps := secretScanFilled(t).Jobs["gitleaks"].Steps
	for _, s := range steps {
		if s.Name == "stand" || strings.HasPrefix(s.Uses, "actions/checkout@") {
			continue
		}
		if !strings.Contains(s.If, "steps.stand.outputs.scan == 'true'") {
			t.Errorf("step %q if: %q does not wait for the stand", s.Name, s.If)
		}
	}
}

// pushRange runs the push step in a repo (bare origin ref origin/<originBranch> when set) with a
// fake gitleaks and returns what gitleaks got as --log-opts and the exit error of the step.
func pushRange(t *testing.T, originBranch, refName, before string) (string, error) {
	t.Helper()
	bash := needTool(t, "bash")
	git := needTool(t, "git")
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		c := exec.Command(git, args...)
		c.Dir = dir
		c.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t"}
		b, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, b)
		}
		return strings.TrimSpace(string(b))
	}
	run("init", "-q", "-b", "work")
	run("commit", "-q", "--allow-empty", "-m", "one")
	first := run("rev-parse", "HEAD")
	run("commit", "-q", "--allow-empty", "-m", "two")
	after := run("rev-parse", "HEAD")
	if originBranch != "" {
		run("update-ref", "refs/remotes/origin/"+originBranch, first)
	}
	switch before {
	case "FIRST":
		before = first
	case "ZEROS":
		before = strings.Repeat("0", 40)
	}
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	writeFile(t, filepath.Join(bin, "gitleaks"), "#!"+bash+"\nfor a in \"$@\"; do case \"$a\" in --log-opts=*) echo \"${a#--log-opts=}\" > '"+strings.ReplaceAll(calls, "'", `'\''`)+"' ;; esac; done\n")
	if err := os.Chmod(filepath.Join(bin, "gitleaks"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := exec.Command(bash, "-e", "-c", secretScanStepNamed(t, "scan the commits of this push").Run)
	c.Dir = dir
	c.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "HOME=" + dir,
		"BEFORE=" + before, "AFTER=" + after, "REF_NAME=" + refName, "DEFAULT_BRANCH=" + secretScanDefaultBranch}
	_, err := c.CombinedOutput()
	got, _ := os.ReadFile(calls)
	return strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(string(got), after, "<after>"), first, "<first>")), err
}

// Classification: fails when a new branch or an unknown before is scanned against the wrong base,
// the default branch gets no single-revision range (what gitleaks scans from it is its own
// matter, the test only checks the range handed over), or an invalid range lets the step go green (gitleaks
// itself exits 0 on `fatal: Invalid revision range`).
func TestSecretScanWorkflowPushRangeFallsBack(t *testing.T) {
	d := secretScanDefaultBranch
	cases := []struct {
		name, origin, ref, before, want string
		wantErr                         bool
	}{
		{"known before", d, "feature", "FIRST", "<first>..<after>", false},
		{"zeros on a branch", d, "feature", "ZEROS", "origin/" + d + "..<after>", false},
		{"unknown before on a branch", d, "feature", strings.Repeat("1", 40), "origin/" + d + "..<after>", false},
		{"zeros on the default branch", d, d, "ZEROS", "<after>", false},
		{"unknown before on the default branch", d, d, strings.Repeat("1", 40), "<after>", false},
		{"origin default branch missing", "", "feature", "ZEROS", "", true},
		{"unknown before, origin default branch missing", "other", "feature", strings.Repeat("1", 40), "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := pushRange(t, tc.origin, tc.ref, tc.before)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err %v, want error %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("log-opts %q, want %q", got, tc.want)
			}
		})
	}
}

// Classification: fails when an action is no longer pinned by a full SHA with a version comment.
func TestSecretScanWorkflowPinsActionsBySHA(t *testing.T) {
	raw := readPack(t, secretScanWorkflow)
	if got, n := pinnedUses.FindAllString(raw, -1), strings.Count(raw, "uses:"); len(got) != n || n == 0 {
		t.Fatalf("%d of %d uses are pinned by a 40-hex SHA with a # vN comment", len(got), n)
	}
}
