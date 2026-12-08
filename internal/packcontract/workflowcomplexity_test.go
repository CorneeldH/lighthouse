package packcontract

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/CorneeldH/lighthouse/internal/packs"
)

// The complexity workflows of the language packs (pack/go/workflows/go-complexity.yml, and the
// node one): each fetches the pinned lighthouse binary and runs `lighthouse complexity check`.
// The table below is the one place to add a workflow to.

type complexityWorkflow struct {
	name string
	file string
	// measure is the Run of the Measure step.
	measure string
	// install is true when the workflow has an Install step that must not mask a failure.
	install bool
	// timeout is the timeout-minutes of the job.
	timeout int
}

var complexityWorkflows = []complexityWorkflow{
	{name: "go", file: "go/workflows/go-complexity.yml", measure: "lighthouse complexity check --lang go", timeout: 10},
	{name: "node", file: "node/workflows/node-complexity.yml", measure: "lighthouse complexity check --lang node", install: true, timeout: 15},
}

var leftoverPlaceholder = regexp.MustCompile(`@@[a-z_.]+@@`)

// pinnedAnyUses matches a uses: line, also after `name:` and `if:` lines, pinned by SHA and version.
var pinnedAnyUses = regexp.MustCompile(`(?m)^\s*(- )?uses: [\w./-]+@[0-9a-f]{40} # v\d+(\.\d+)*\s*$`)

const unblockDependentsWorkflow = "core/workflows/unblock-dependents.yml"

type complexityStep struct {
	Name string            `yaml:"name"`
	ID   string            `yaml:"id"`
	If   string            `yaml:"if"`
	Uses string            `yaml:"uses"`
	With map[string]any    `yaml:"with"`
	Env  map[string]string `yaml:"env"`
	Run  string            `yaml:"run"`
	// ContinueOnError is a string or a bool in YAML.
	ContinueOnError any `yaml:"continue-on-error"`
}

type complexityJob struct {
	RunsOn          string           `yaml:"runs-on"`
	TimeoutMinutes  int              `yaml:"timeout-minutes"`
	ContinueOnError any              `yaml:"continue-on-error"`
	Steps           []complexityStep `yaml:"steps"`
}

type complexityLane struct {
	On          map[string]any           `yaml:"on"`
	Permissions map[string]string        `yaml:"permissions"`
	Jobs        map[string]complexityJob `yaml:"jobs"`
	raw         string
}

// complexityFilled fills a workflow the way init does and parses it. The branch is a plain name:
// a quote in it would make `branches: ['…']` unparseable.
func complexityFilled(t *testing.T, file string) complexityLane {
	t.Helper()
	out, missing, err := packs.Fill([]byte(readPack(t, file)), func(key string) (string, bool, error) {
		switch key {
		case "forge.default_branch":
			return "main", true, nil
		case "ci.runs_on":
			return "ubuntu-latest", true, nil
		}
		return "", false, nil
	})
	if err != nil || len(missing) > 0 {
		t.Fatalf("%s: fill: missing %v, err %v", file, missing, err)
	}
	var lane complexityLane
	if err := yaml.Unmarshal(out, &lane); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	lane.raw = string(out)
	if len(lane.Jobs) != 1 || len(lane.Jobs["complexity"].Steps) == 0 {
		t.Fatalf("%s: jobs %v, want only complexity", file, lane.Jobs)
	}
	return lane
}

func complexityStepNamed(t *testing.T, lane complexityLane, name string) complexityStep {
	t.Helper()
	for _, s := range lane.Jobs["complexity"].Steps {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no step %q", name)
	return complexityStep{}
}

// Classification: fails when the Go workflow measures something other than Go, or not through
// `lighthouse complexity check`.
func TestGoComplexityWorkflowMeasuresGo(t *testing.T) {
	lane := complexityFilled(t, "go/workflows/go-complexity.yml")
	if got := complexityStepNamed(t, lane, "Measure").Run; got != "lighthouse complexity check --lang go" {
		t.Errorf("Measure run %q", got)
	}
}

// eachComplexityWorkflow runs check as a subtest per workflow of the table, on the filled workflow.
func eachComplexityWorkflow(t *testing.T, check func(t *testing.T, w complexityWorkflow, lane complexityLane)) {
	t.Helper()
	for _, w := range complexityWorkflows {
		t.Run(w.name, func(t *testing.T) { check(t, w, complexityFilled(t, w.file)) })
	}
}

// Classification: fails when a trigger, the runner or the timeout of a complexity workflow goes.
func TestComplexityWorkflowsTrigger(t *testing.T) {
	eachComplexityWorkflow(t, func(t *testing.T, w complexityWorkflow, lane complexityLane) {
		for _, ev := range []string{"pull_request", "push"} {
			if _, ok := lane.On[ev]; !ok {
				t.Errorf("no %s trigger in %v", ev, lane.On)
			}
		}
		job := lane.Jobs["complexity"]
		if job.RunsOn != "ubuntu-latest" || job.TimeoutMinutes != w.timeout {
			t.Errorf("runs-on %q, timeout %d, want %d", job.RunsOn, job.TimeoutMinutes, w.timeout)
		}
		if got := fmt.Sprint(lane.On["push"]); got != "map[branches:[main]]" {
			t.Errorf("push trigger %s, want branches [main]", got)
		}
		checkGoSetupCondition(t, w, lane)
		if leftoverPlaceholder.MatchString(lane.raw) {
			t.Errorf("a placeholder stays")
		}
	})
}

// checkGoSetupCondition asserts that the Go workflow keeps `Set up Go` behind the build output.
func checkGoSetupCondition(t *testing.T, w complexityWorkflow, lane complexityLane) {
	t.Helper()
	if w.name != "go" {
		return
	}
	if got := complexityStepNamed(t, lane, "Set up Go").If; got != "steps.lighthouse.outputs.build == 'true'" {
		t.Errorf("Set up Go if %q", got)
	}
}

// Classification: fails when the Measure (or Install) step can go green on a failure: a
// continue-on-error, an if, or `|| true`. Only those steps, not the whole file: the copied
// `Get lighthouse` run has `| head -n 1 || true` on purpose, caught by its `-z "$version"` check.
func TestComplexityWorkflowsNeverMaskFailure(t *testing.T) {
	eachComplexityWorkflow(t, func(t *testing.T, w complexityWorkflow, lane complexityLane) {
		if lane.Jobs["complexity"].ContinueOnError != nil {
			t.Errorf("the job has continue-on-error")
		}
		names := []string{"Measure"}
		if w.install {
			names = append(names, "Install")
		}
		for _, n := range names {
			s := complexityStepNamed(t, lane, n)
			if s.ContinueOnError != nil || s.If != "" || strings.Contains(s.Run, "|| true") {
				t.Errorf("step %s masks a failure: %+v", n, s)
			}
		}
		if got := complexityStepNamed(t, lane, "Measure").Run; got != w.measure {
			t.Errorf("Measure run %q, want %q", got, w.measure)
		}
	})
}

// Classification: fails when the lighthouse pin drifts from the one in unblock-dependents.yml.
func TestComplexityWorkflowsPinLighthouse(t *testing.T) {
	want := ""
	for _, s := range complexityDummyFilledSteps(t, unblockDependentsWorkflow) {
		if s.Name == "Get lighthouse" {
			want = s.Run
		}
	}
	if want == "" {
		t.Fatalf("no Get lighthouse step in %s", unblockDependentsWorkflow)
	}
	for _, w := range complexityWorkflows {
		t.Run(w.name, func(t *testing.T) {
			got := complexityStepNamed(t, complexityFilled(t, w.file), "Get lighthouse").Run
			if got != want {
				t.Errorf("Get lighthouse run differs from %s", unblockDependentsWorkflow)
			}
		})
	}
}

// complexityDummyFilledSteps returns the steps of the first job of a workflow with other placeholders
// filled with a dummy.
func complexityDummyFilledSteps(t *testing.T, file string) []complexityStep {
	t.Helper()
	out, _, err := packs.Fill([]byte(readPack(t, file)), func(key string) (string, bool, error) {
		return "x", true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var lane complexityLane
	if err := yaml.Unmarshal(out, &lane); err != nil {
		t.Fatal(err)
	}
	for _, j := range lane.Jobs {
		return j.Steps
	}
	return nil
}

// Classification: fails when the token gets more than read access, or a checkout keeps its credentials.
func TestComplexityWorkflowsPermissions(t *testing.T) {
	eachComplexityWorkflow(t, func(t *testing.T, _ complexityWorkflow, lane complexityLane) {
		if len(lane.Permissions) != 1 || lane.Permissions["contents"] != "read" {
			t.Errorf("permissions %v, want only contents: read", lane.Permissions)
		}
		checkouts := 0
		for _, s := range lane.Jobs["complexity"].Steps {
			if strings.HasPrefix(s.Uses, "actions/checkout@") {
				checkouts++
				if s.With["persist-credentials"] != false {
					t.Errorf("checkout without persist-credentials: false")
				}
			}
		}
		if checkouts == 0 {
			t.Errorf("no checkout step")
		}
	})
}

// Classification: fails when an action is no longer pinned by a full SHA with a version comment.
func TestComplexityWorkflowsPinActionsBySHA(t *testing.T) {
	for _, w := range complexityWorkflows {
		raw := readPack(t, w.file)
		if got, n := pinnedAnyUses.FindAllString(raw, -1), strings.Count(raw, "uses:"); len(got) != n || n == 0 {
			t.Errorf("%s: %d of %d uses are pinned by a 40-hex SHA with a # vN comment", w.name, len(got), n)
		}
	}
}

// Classification: fails when the Node workflow's steps run in another order: the binary first,
// then Node, then the install, then the measurement.
func TestNodeComplexityWorkflowOrder(t *testing.T) {
	lane := complexityFilled(t, "node/workflows/node-complexity.yml")
	setup := complexityStepIndex(lane, func(s complexityStep) bool { return strings.HasPrefix(s.Uses, "actions/setup-node@") })
	get := complexityStepIndex(lane, func(s complexityStep) bool { return s.Name == "Get lighthouse" })
	install := complexityStepIndex(lane, func(s complexityStep) bool { return s.Name == "Install" })
	measure := complexityStepIndex(lane, func(s complexityStep) bool { return s.Name == "Measure" })
	if !ascending(get, setup, install, measure) {
		t.Fatalf("order get %d, setup-node %d, install %d, measure %d", get, setup, install, measure)
	}
	if got := lane.Jobs["complexity"].Steps[setup].With["node-version"]; got != "lts/*" {
		t.Errorf("node-version %v", got)
	}
	if got := complexityStepNamed(t, lane, "Measure").Run; got != "lighthouse complexity check --lang node" {
		t.Errorf("Measure run %q", got)
	}
}

// complexityStepIndex is the index of the first step that match accepts, or -1.
func complexityStepIndex(lane complexityLane, match func(complexityStep) bool) int {
	for i, s := range lane.Jobs["complexity"].Steps {
		if match(s) {
			return i
		}
	}
	return -1
}

// ascending is true when every index is found (not -1) and they strictly increase.
func ascending(idx ...int) bool {
	for i, v := range idx {
		if v < 0 || (i > 0 && v <= idx[i-1]) {
			return false
		}
	}
	return true
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

// lighthouseRootsStub is a lighthouse that prints roots, or exits with rootsExit when not 0.
func lighthouseRootsStub(roots []string, rootsExit int) string {
	if rootsExit != 0 {
		return fmt.Sprintf("#!/bin/sh\nexit %d\n", rootsExit)
	}
	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	for _, r := range roots {
		fmt.Fprintf(&b, "echo '%s'\n", r)
	}
	return b.String()
}

// runNodeInstall runs the Install step of the Node workflow in a temporary directory with stubs
// for lighthouse and npm in front of PATH. The lighthouse stub prints roots (one per line), or
// exits with rootsExit when that is not 0. lockfiles lists the roots that get a package-lock.json.
// It returns the directory, the combined output, the exit error, and the directories npm ran in
// (one line each, with the arguments).
func runNodeInstall(t *testing.T, roots []string, rootsExit int, lockfiles []string) (dir, out, npmLog string, err error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the step is a bash script")
	}
	tmp, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	bin, work, log := filepath.Join(tmp, "stubbin"), filepath.Join(tmp, "work"), filepath.Join(tmp, "npm.log")
	mustMkdir(t, bin)
	mustMkdir(t, work)
	for _, r := range roots {
		mustMkdir(t, filepath.Join(work, r))
	}
	for _, r := range lockfiles {
		mustWrite(t, filepath.Join(work, r, "package-lock.json"), "{}", 0o644)
	}
	mustWrite(t, filepath.Join(bin, "lighthouse"), lighthouseRootsStub(roots, rootsExit), 0o755)
	mustWrite(t, filepath.Join(bin, "npm"), "#!/bin/sh\necho \"$PWD $*\" >> '"+log+"'\n", 0o755)
	lane := complexityFilled(t, "node/workflows/node-complexity.yml")
	cmd := exec.Command("bash", "-c", complexityStepNamed(t, lane, "Install").Run)
	cmd.Dir = work
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	o, err := cmd.CombinedOutput()
	b, _ := os.ReadFile(log)
	return work, string(o), string(b), err
}

// Classification: fails when the Install step skips a root, runs npm in the wrong directory
// (a root with a space included) or in another order than `lighthouse complexity roots`.
func TestNodeComplexityInstallRunsNpmCiPerRoot(t *testing.T) {
	work, out, log, err := runNodeInstall(t, []string{"web app", "tools"}, 0, []string{"web app", "tools"})
	if err != nil {
		t.Fatalf("exit: %v\n%s", err, out)
	}
	want := filepath.Join(work, "web app") + " ci\n" + filepath.Join(work, "tools") + " ci\n"
	if log != want {
		t.Errorf("npm log %q, want %q", log, want)
	}
}

// Classification: fails when a root without package-lock.json no longer stops the Install step.
func TestNodeComplexityInstallFailsWithoutLockfile(t *testing.T) {
	_, out, log, err := runNodeInstall(t, []string{"web"}, 0, nil)
	if err == nil {
		t.Errorf("exit 0, want a failure\n%s", out)
	}
	if !strings.Contains(out, "::error::web: no package-lock.json") {
		t.Errorf("output %q", out)
	}
	if log != "" {
		t.Errorf("npm ran: %q", log)
	}
}

// Classification: fails when an empty root list makes the Install step fail or run npm.
func TestNodeComplexityInstallNoRoots(t *testing.T) {
	_, out, log, err := runNodeInstall(t, nil, 0, nil)
	if err != nil || log != "" {
		t.Errorf("err %v, npm log %q\n%s", err, log, out)
	}
}

// Classification: fails when an exit 3 of `lighthouse complexity roots` (it could not list) no
// longer stops the Install step, as it does when the call sits in the loop's process substitution.
func TestNodeComplexityInstallStopsWhenRootsFails(t *testing.T) {
	_, out, log, err := runNodeInstall(t, []string{"web"}, 3, []string{"web"})
	if err == nil {
		t.Errorf("exit 0, want a failure\n%s", out)
	}
	if log != "" {
		t.Errorf("npm ran: %q", log)
	}
}
