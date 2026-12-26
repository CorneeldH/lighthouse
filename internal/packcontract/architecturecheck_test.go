package packcontract

import (
	"fmt"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/CorneeldH/lighthouse/internal/packs"
)

const architectureCheckWorkflow = "core/workflows/architecture-check.yml"

type architectureLane struct {
	On   map[string]any           `yaml:"on"`
	Jobs map[string]complexityJob `yaml:"jobs"`
	raw  string
}

func architectureFilled(t *testing.T) architectureLane {
	t.Helper()
	out, missing, err := packs.Fill([]byte(readPack(t, architectureCheckWorkflow)), func(key string) (string, bool, error) {
		switch key {
		case "forge.default_branch":
			return "main", true, nil
		case "ci.runs_on":
			return "ubuntu-latest", true, nil
		}
		return "", false, nil
	})
	if err != nil || len(missing) > 0 {
		t.Fatalf("fill: missing %v, err %v", missing, err)
	}
	var lane architectureLane
	if err := yaml.Unmarshal(out, &lane); err != nil {
		t.Fatal(err)
	}
	lane.raw = string(out)
	if len(lane.Jobs) != 1 {
		t.Fatalf("jobs %v, want one", lane.Jobs)
	}
	return lane
}

func (l architectureLane) steps() []complexityStep {
	for _, j := range l.Jobs {
		return j.Steps
	}
	return nil
}

// checkArchitectureTriggers fails when the pull_request or push trigger goes, or a job masks a failure.
func checkArchitectureTriggers(t *testing.T, lane architectureLane) {
	t.Helper()
	for _, ev := range []string{"pull_request", "push"} {
		if _, ok := lane.On[ev]; !ok {
			t.Errorf("no %s trigger in %v", ev, lane.On)
		}
	}
	if got := fmt.Sprint(lane.On["push"]); got != "map[branches:[main]]" {
		t.Errorf("push trigger %s, want branches [main]", got)
	}
	for _, j := range lane.Jobs {
		if j.ContinueOnError != nil {
			t.Errorf("the job has continue-on-error")
		}
	}
}

// checkArchitectureStep fails when no step runs exactly the check, or that step can mask a failure.
func checkArchitectureStep(t *testing.T, lane architectureLane) {
	t.Helper()
	found := false
	for _, s := range lane.steps() {
		if s.Run == "lighthouse architecture check" {
			found = true
			if s.ContinueOnError != nil || s.If != "" {
				t.Errorf("check step masks a failure: %+v", s)
			}
		}
	}
	if !found {
		t.Errorf("no step that runs exactly `lighthouse architecture check`")
	}
}

// Classification: fails when the check step can go green on a failure (continue-on-error, an if,
// `|| true`, `set +e`), runs another command, or a trigger, a pin or a placeholder goes.
func TestArchitectureCheckWorkflowRunsCheckAndKeepsExitCodes(t *testing.T) {
	lane := architectureFilled(t)
	checkArchitectureTriggers(t, lane)
	checkArchitectureStep(t, lane)
	if strings.Contains(lane.raw, "set +e") {
		t.Errorf("set +e in the workflow")
	}
	if strings.Contains(lane.raw, "architecture check ||") {
		t.Errorf("`|| true` after the check")
	}
	if leftoverPlaceholder.MatchString(lane.raw) {
		t.Errorf("a placeholder stays")
	}
	raw := readPack(t, architectureCheckWorkflow)
	if got, n := pinnedAnyUses.FindAllString(raw, -1), strings.Count(raw, "uses:"); len(got) != n || n == 0 {
		t.Errorf("%d of %d uses are pinned by a 40-hex SHA with a # vN comment", len(got), n)
	}
}

// Classification: fails when Go is not set up for a repo with a go.mod: `architecture check` runs
// `go list` there, and a release-binary repo would use the runner's Go by chance.
func TestArchitectureCheckWorkflowSetsUpGoForGoMod(t *testing.T) {
	var cond string
	for _, s := range architectureFilled(t).steps() {
		if s.Name == "Set up Go" {
			cond = s.If
		}
	}
	if !strings.Contains(cond, "hashFiles('go.mod') != ''") || !strings.Contains(cond, "steps.lighthouse.outputs.build == 'true'") {
		t.Errorf("Set up Go if %q", cond)
	}
}
