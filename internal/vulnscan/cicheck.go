package vulnscan

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/CorneeldH/lighthouse/internal/levels"
)

// CIWorkflowPath is the workflow `init` installs for the vuln-scan component, repo-relative.
const CIWorkflowPath = ".github/workflows/lighthouse-vuln-scan.yml"

var workflowVersion = regexp.MustCompile(`(?m)^\s*(?:-\s+)?VERSION:\s*["']?([^\s"'#]+)`)

// CheckCI proves that vuln-scan runs in CI: it returns a finding when the component is on and the
// workflow is missing, or pins another osv-scanner version than OSVScannerVersion. It returns none
// when the component is off or the forge is GitLab (init installs no workflows there). An error means
// the check could not run.
func CheckCI(root, forgeKind string) (findings []string, err error) {
	if forgeKind == "gitlab" {
		return nil, nil
	}
	installed, _, err := levels.ReadInstalled(root)
	if err != nil {
		return nil, err
	}
	if installed.Stand("vuln-scan") == levels.StandOff {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(CIWorkflowPath)))
	if errors.Is(err, fs.ErrNotExist) {
		return []string{CIWorkflowPath + " is missing: vuln-scan does not run in CI"}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", CIWorkflowPath, err)
	}
	m := workflowVersion.FindSubmatch(data)
	if m == nil {
		return []string{CIWorkflowPath + " has no VERSION: it cannot be compared with the pin " + OSVScannerVersion}, nil
	}
	if got := string(m[1]); got != OSVScannerVersion {
		return []string{fmt.Sprintf("%s pins osv-scanner %s, the binary pins %s", CIWorkflowPath, got, OSVScannerVersion)}, nil
	}
	return nil, nil
}
