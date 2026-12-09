package packcontract

import (
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/CorneeldH/lighthouse/internal/vulnscan"
)

// The pack workflow pack/core/workflows/vuln-scan.yml: osv-scanner over the range of a PR or a push, through
// `lighthouse vuln-scan range`. The version is the pin of internal/vulnscan.

const vulnScanWorkflow = "core/workflows/vuln-scan.yml"

type vulnScanFile struct {
	Jobs map[string]struct {
		Steps []secretScanStep `yaml:"steps"`
	} `yaml:"jobs"`
}

func vulnScanSteps(t *testing.T) []secretScanStep {
	t.Helper()
	var f vulnScanFile
	if err := yaml.Unmarshal([]byte(readPack(t, vulnScanWorkflow)), &f); err != nil {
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

// Classification: fails when the VERSION in the workflow drifts from the pin in internal/vulnscan.
func TestVulnScanWorkflowPinMatchesBinary(t *testing.T) {
	for _, s := range vulnScanSteps(t) {
		if v, ok := s.Env["VERSION"]; ok {
			if v != vulnscan.OSVScannerVersion {
				t.Errorf("workflow VERSION %q, vulnscan.OSVScannerVersion %q", v, vulnscan.OSVScannerVersion)
			}
			if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(s.Env["SHA256"]) {
				t.Errorf("SHA256 %q is no 64 hex characters", s.Env["SHA256"])
			}
			wantAll(t, s.Run, "sha256sum -c")
			return
		}
	}
	t.Fatal("no step with VERSION")
}

var exprInRun = regexp.MustCompile(`\$\{\{`)

// Classification: fails when a GitHub expression is pasted into a run line, or the scan loses --accept-ref.
func TestVulnScanWorkflowPassesValuesThroughEnv(t *testing.T) {
	var scan bool
	for _, s := range vulnScanSteps(t) {
		if exprInRun.MatchString(s.Run) {
			t.Errorf("step %q has ${{ }} in run:\n%s", s.Name, s.Run)
		}
		for _, line := range strings.Split(s.Run, "\n") {
			if strings.Contains(line, "vuln-scan range") {
				scan = true
				wantAll(t, line, `"$BASE" "$HEAD"`, `--accept-ref "origin/$DEFAULT"`)
			}
		}
	}
	if !scan {
		t.Error("no run line calls vuln-scan range")
	}
}
