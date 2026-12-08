package vulnscan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Classification: these tests fail when CheckCI ignores the off stand of vuln-scan, checks a GitLab
// repo (init installs no workflows there), accepts a missing workflow, or skips the VERSION compare.

const ciWorkflowPath = ".github/workflows/lighthouse-vuln-scan.yml"

func ciRepo(t *testing.T, components, workflow string) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, body string) {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if components != "" {
		write(".lighthouse/components.toml", components)
	}
	if workflow != "" {
		write(ciWorkflowPath, workflow)
	}
	return root
}

const ciOff = "level = \"light\"\n[components]\nvuln-scan = \"off\"\n"

func ciWorkflow(version string) string {
	return "jobs:\n  scan:\n    steps:\n      - env:\n          VERSION: " + version + "\n          SHA256: abc\n        run: true\n"
}

func TestCheckCIOffIsEmpty(t *testing.T) {
	findings, err := CheckCI(ciRepo(t, ciOff, ""), "github")
	if err != nil || len(findings) != 0 {
		t.Errorf("findings %v, err %v, want none", findings, err)
	}
}

func TestCheckCIGitLabIsEmpty(t *testing.T) {
	findings, err := CheckCI(ciRepo(t, "", ""), "gitlab")
	if err != nil || len(findings) != 0 {
		t.Errorf("findings %v, err %v, want none", findings, err)
	}
}

func TestCheckCIMissingWorkflow(t *testing.T) {
	findings, err := CheckCI(ciRepo(t, "", ""), "github")
	if err != nil || len(findings) != 1 || !strings.Contains(findings[0], ciWorkflowPath) {
		t.Errorf("findings %v, err %v, want one naming %s", findings, err, ciWorkflowPath)
	}
}

func TestCheckCIVersionMismatch(t *testing.T) {
	findings, err := CheckCI(ciRepo(t, "", ciWorkflow("1.0.0")), "github")
	if err != nil || len(findings) != 1 || !strings.Contains(findings[0], "1.0.0") || !strings.Contains(findings[0], OSVScannerVersion) {
		t.Errorf("findings %v, err %v, want one naming both versions", findings, err)
	}
}

func TestCheckCINoVersionIsFinding(t *testing.T) {
	findings, err := CheckCI(ciRepo(t, "", "jobs: {}\n"), "github")
	if err != nil || len(findings) != 1 {
		t.Errorf("findings %v, err %v, want one", findings, err)
	}
}

func TestCheckCIMatchingVersionIsEmpty(t *testing.T) {
	for _, forge := range []string{"github", ""} {
		findings, err := CheckCI(ciRepo(t, "", ciWorkflow(OSVScannerVersion)), forge)
		if err != nil || len(findings) != 0 {
			t.Errorf("forge %q: findings %v, err %v, want none", forge, findings, err)
		}
	}
}

func TestCheckCIBrokenComponentsIsError(t *testing.T) {
	if _, err := CheckCI(ciRepo(t, "level = [", ""), "github"); err == nil {
		t.Error("want an error for an unreadable components.toml")
	}
}
