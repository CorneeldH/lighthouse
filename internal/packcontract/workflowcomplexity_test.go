package packcontract

import (
	"regexp"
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
}

var complexityWorkflows = []complexityWorkflow{
	{name: "go", file: "go/workflows/go-complexity.yml", measure: "lighthouse complexity check --lang go"},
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

// Classification: fails when a trigger, the runner or the timeout of a complexity workflow goes.
func TestComplexityWorkflowsTrigger(t *testing.T) {
	for _, w := range complexityWorkflows {
		t.Run(w.name, func(t *testing.T) {
			lane := complexityFilled(t, w.file)
			for _, ev := range []string{"pull_request", "push"} {
				if _, ok := lane.On[ev]; !ok {
					t.Errorf("no %s trigger in %v", ev, lane.On)
				}
			}
			job := lane.Jobs["complexity"]
			if job.RunsOn != "ubuntu-latest" || job.TimeoutMinutes != 10 {
				t.Errorf("runs-on %q, timeout %d", job.RunsOn, job.TimeoutMinutes)
			}
			if leftoverPlaceholder.MatchString(lane.raw) {
				t.Errorf("a placeholder stays")
			}
		})
	}
}

// Classification: fails when the Measure (or Install) step can go green on a failure: a
// continue-on-error, an if, or `|| true`. Only those steps, not the whole file: the copied
// `Get lighthouse` run has `| head -n 1 || true` on purpose, caught by its `-z "$version"` check.
func TestComplexityWorkflowsNeverMaskFailure(t *testing.T) {
	for _, w := range complexityWorkflows {
		t.Run(w.name, func(t *testing.T) {
			lane := complexityFilled(t, w.file)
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
}

// Classification: fails when the lighthouse pin drifts from the one in unblock-dependents.yml.
func TestComplexityWorkflowsPinLighthouse(t *testing.T) {
	want := ""
	for _, s := range complexityFilled2(t, unblockDependentsWorkflow) {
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

// complexityFilled2 returns the steps of the first job of a workflow with other placeholders
// filled with a dummy.
func complexityFilled2(t *testing.T, file string) []complexityStep {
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
	for _, w := range complexityWorkflows {
		t.Run(w.name, func(t *testing.T) {
			lane := complexityFilled(t, w.file)
			if len(lane.Permissions) != 1 || lane.Permissions["contents"] != "read" {
				t.Errorf("permissions %v, want only contents: read", lane.Permissions)
			}
			n := 0
			for _, s := range lane.Jobs["complexity"].Steps {
				if strings.HasPrefix(s.Uses, "actions/checkout@") {
					n++
					if s.With["persist-credentials"] != false {
						t.Errorf("checkout without persist-credentials: false")
					}
				}
			}
			if n == 0 {
				t.Errorf("no checkout step")
			}
		})
	}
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
