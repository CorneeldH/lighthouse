package packcontract

import (
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/CorneeldH/lighthouse/internal/secretscan"
)

// The pack workflow pack/core/workflows/sensitive-refs.yml: `lighthouse sensitive-refs check` over
// the tracked files, with the name list from the secret LIGHTHOUSE_SENSITIVE_REFS. The gitleaks
// version is the pin of internal/secretscan.

const (
	sensitiveRefsWorkflow  = "core/workflows/sensitive-refs.yml"
	sensitiveRefsCheckRun  = "lighthouse sensitive-refs check"
	sensitiveRefsSecretEnv = "LIGHTHOUSE_SENSITIVE_REFS"
	installGitleaksStep    = "install gitleaks"
	sha256Env              = "SHA256"
)

type sensitiveRefsFile struct {
	On   map[string]any `yaml:"on"`
	Jobs map[string]struct {
		Steps []complexityStep `yaml:"steps"`
	} `yaml:"jobs"`
}

func sensitiveRefsSteps(t *testing.T) []complexityStep {
	t.Helper()
	var f sensitiveRefsFile
	if err := yaml.Unmarshal([]byte(readPack(t, sensitiveRefsWorkflow)), &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Jobs) != 1 {
		t.Fatalf("jobs %v, want one", f.Jobs)
	}
	for _, j := range f.Jobs {
		return j.Steps
	}
	return nil
}

// sensitiveRefsStepIndex returns the index of the first step for which match holds, or -1.
func sensitiveRefsStepIndex(steps []complexityStep, match func(complexityStep) bool) int {
	for i, s := range steps {
		if match(s) {
			return i
		}
	}
	return -1
}

func isSensitiveRefsCheck(s complexityStep) bool { return s.Run == sensitiveRefsCheckRun }

// Classification: fails when the gitleaks VERSION drifts from internal/secretscan, the archive is no
// longer checked against a sha256, or its sha256 differs from the one secret-scan.yml checks.
func TestSensitiveRefsWorkflowPinMatchesBinary(t *testing.T) {
	steps := sensitiveRefsSteps(t)
	i := sensitiveRefsStepIndex(steps, func(s complexityStep) bool { return s.Name == installGitleaksStep })
	if i < 0 {
		t.Fatalf("no step %q", installGitleaksStep)
	}
	step := steps[i]
	if got := step.Env["VERSION"]; got != secretscan.GitleaksVersion {
		t.Errorf("workflow VERSION %q, secretscan.GitleaksVersion %q", got, secretscan.GitleaksVersion)
	}
	sha := step.Env[sha256Env]
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(sha) {
		t.Errorf("SHA256 %q is no 64 hex characters", sha)
	}
	if want := secretScanStepNamed(t, installGitleaksStep).Env[sha256Env]; sha != want {
		t.Errorf("SHA256 %q, secret-scan.yml checks %q", sha, want)
	}
	wantAll(t, step.Run, "sha256sum -c", `>> "$GITHUB_PATH"`)
}

// Classification: fails when no earlier step puts lighthouse and gitleaks on the PATH, or the check
// step runs another command or can go green on a failure (an if, continue-on-error).
func TestSensitiveRefsWorkflowPutsLighthouseOnPathBeforeCheck(t *testing.T) {
	steps := sensitiveRefsSteps(t)
	check := sensitiveRefsStepIndex(steps, isSensitiveRefsCheck)
	if check < 0 {
		t.Fatalf("no step that runs exactly %q", sensitiveRefsCheckRun)
	}
	if s := steps[check]; s.If != "" || s.ContinueOnError != nil {
		t.Errorf("check step masks a failure: if %q, continue-on-error %v", s.If, s.ContinueOnError)
	}
	lighthouse := sensitiveRefsStepIndex(steps, func(s complexityStep) bool {
		return strings.Contains(s.Run, `echo "$RUNNER_TEMP/bin" >> "$GITHUB_PATH"`)
	})
	gitleaks := sensitiveRefsStepIndex(steps, func(s complexityStep) bool { return s.Name == installGitleaksStep })
	if lighthouse < 0 || lighthouse > check {
		t.Errorf("step that puts lighthouse on the PATH at %d, check at %d", lighthouse, check)
	}
	if gitleaks < 0 || gitleaks > check {
		t.Errorf("step %q at %d, check at %d", installGitleaksStep, gitleaks, check)
	}
}

// Classification: fails when the name list does not reach the check as env, another step gets a
// secret, a run script names the secret or takes a pasted `${{ }}` (which would print or leak it), or
// `set -x` traces the scripts.
func TestSensitiveRefsWorkflowPassesSecretOnlyThroughEnv(t *testing.T) {
	steps := sensitiveRefsSteps(t)
	check := sensitiveRefsStepIndex(steps, isSensitiveRefsCheck)
	if check < 0 {
		t.Fatalf("no step that runs exactly %q", sensitiveRefsCheckRun)
	}
	if got, want := steps[check].Env[sensitiveRefsSecretEnv], "${{ secrets.LIGHTHOUSE_SENSITIVE_REFS }}"; got != want {
		t.Errorf("check env %s = %q, want %q", sensitiveRefsSecretEnv, got, want)
	}
	for i, s := range steps {
		wantNone(t, s.Run, "${{", sensitiveRefsSecretEnv, "set -x")
		if i == check {
			continue
		}
		for k, v := range s.Env {
			if strings.Contains(v, "secrets.") {
				t.Errorf("step %q env %s gets a secret", s.Name, k)
			}
		}
	}
	wantNone(t, readPack(t, sensitiveRefsWorkflow), "set -x", "ACTIONS_STEP_DEBUG")
}

// Classification: fails when the pull_request or push trigger goes, or an action is not pinned by SHA.
func TestSensitiveRefsWorkflowTriggersAndPins(t *testing.T) {
	var f sensitiveRefsFile
	raw := readPack(t, sensitiveRefsWorkflow)
	if err := yaml.Unmarshal([]byte(raw), &f); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []string{"pull_request", "push"} {
		if _, ok := f.On[ev]; !ok {
			t.Errorf("no %s trigger in %v", ev, f.On)
		}
	}
	if got, n := pinnedAnyUses.FindAllString(raw, -1), strings.Count(raw, "uses:"); len(got) != n || n == 0 {
		t.Errorf("%d of %d uses are pinned by a 40-hex SHA with a # vN comment", len(got), n)
	}
	wantNone(t, raw, "@@")
}
