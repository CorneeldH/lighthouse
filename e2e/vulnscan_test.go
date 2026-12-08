//go:build e2e

package e2e

// The vulnerable-dependency scan (#615) against the real osv-scanner and osv.dev. The unit tests and
// canaries use a stub; this is the one test that shows the pinned osv-scanner and the database agree
// with what `lighthouse vuln-scan range` expects. It skips without the pinned osv-scanner on PATH or
// without a connection to osv.dev. Its assertions are properties, never counts: osv.dev changes.

import (
	"bytes"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/vulnscan"
)

// needOSVScanner skips without the pinned osv-scanner on PATH or without a route to osv.dev.
func needOSVScanner(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("osv-scanner"); err != nil {
		t.Skip("osv-scanner is not installed")
	}
	out, err := exec.Command("osv-scanner", "--version").Output()
	if err != nil {
		t.Skip("osv-scanner --version: " + err.Error())
	}
	if err := vulnscan.CheckVersion(string(out)); err != nil {
		t.Skip(err.Error())
	}
	conn, err := net.DialTimeout("tcp", "api.osv.dev:443", 5*time.Second)
	if err != nil {
		t.Skip("no network to osv.dev: " + err.Error())
	}
	_ = conn.Close()
}

func writeRepoFile(t *testing.T, repo, rel, content string) {
	t.Helper()
	p := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// packageLock is a package-lock.json (v3) of project name with one dependency.
func packageLock(name, dep, version string) string {
	return `{
  "name": "` + name + `",
  "version": "1.0.0",
  "lockfileVersion": 3,
  "requires": true,
  "packages": {
    "": {"name": "` + name + `", "version": "1.0.0", "dependencies": {"` + dep + `": "` + version + `"}},
    "node_modules/` + dep + `": {"version": "` + version + `", "resolved": "https://registry.npmjs.org/` + dep + `/-/` + dep + `-` + version + `.tgz"}
  }
}
`
}

var existingLine = regexp.MustCompile(`(?m)^vuln-scan: (\d+) existing advisory\(ies\) not blocking`)

// A production change that fails this test: a scan that counts the debt already on main as new (a
// package-lock.json line, or no existing count), that misses the vulnerable module the branch adds to
// go.mod (exit 0), or that cannot read a lockfile osv-scanner 2.7.1 reads (lockfile-unread).
func TestVulnScanRealOSVScannerBlocksOnlyWhatTheBranchAdds(t *testing.T) {
	needOSVScanner(t)
	bin := buildLighthouse(t)
	repo := vulnScanRepo(t)

	cmd := exec.Command(bin, "vuln-scan", "range", "main", "feature", "--accept-ref", "main")
	cmd.Dir = repo
	cmd.Env = append(cleanEnv(), gitEnv...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	got := stderr.String()

	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != vulnscan.Blocked {
		t.Fatalf("vuln-scan range: %v, want exit %d\n%s", err, vulnscan.Blocked, got)
	}
	checkNewAdvisoryLines(t, got)
	if strings.Contains(got, vulnscan.ReasonLockfileUnread) {
		t.Errorf("a lockfile was not read\n%s", got)
	}
	m := existingLine.FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("no measurement line\n%s", got)
	}
	if n, _ := strconv.Atoi(m[1]); n < 1 {
		t.Errorf("measurement line counts %d existing, want at least 1 (lodash on main)\n%s", n, got)
	}
}

// vulnScanRepo is a repo whose main has a clean go.mod and a package-lock.json with a vulnerable
// lodash (the existing debt), and whose branch feature adds a vulnerable module to go.mod and a
// second, clean package-lock.json.
func vulnScanRepo(t *testing.T) string {
	t.Helper()
	repo := freshRepo(t)
	writeRepoFile(t, repo, ".lighthouse/manifest.toml", "version = \"dev\"\npackages = [\"core\", \"go\", \"node\"]\n")
	writeRepoFile(t, repo, "go.mod", "module example.com/realscan\n\ngo 1.22\n")
	writeRepoFile(t, repo, "web/package-lock.json", packageLock("web", "lodash", "4.17.15"))
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-qm", "base")

	git(t, repo, "checkout", "-qb", "feature")
	writeRepoFile(t, repo, "go.mod", "module example.com/realscan\n\ngo 1.22\n\nrequire golang.org/x/text v0.3.0\n")
	writeRepoFile(t, repo, "tools/package-lock.json", packageLock("tools", "is-number", "7.0.0"))
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-qm", "feature")
	return repo
}

// checkNewAdvisoryLines wants at least one new-advisory line, each naming go.mod and
// golang.org/x/text, and no line at all naming a package-lock.json.
func checkNewAdvisoryLines(t *testing.T, stderr string) {
	t.Helper()
	newLines := 0
	for _, line := range strings.Split(stderr, "\n") {
		if strings.Contains(line, "package-lock.json") {
			t.Errorf("a line names a package-lock.json, the debt of main or a clean file: %q", line)
		}
		if !strings.Contains(line, "[vuln-scan/"+vulnscan.ReasonNewAdvisory+"]") {
			continue
		}
		newLines++
		if !strings.Contains(line, "go.mod") || !strings.Contains(line, "golang.org/x/text") {
			t.Errorf("a new-advisory line that does not name go.mod and golang.org/x/text: %q", line)
		}
	}
	if newLines == 0 {
		t.Errorf("no new-advisory line\n%s", stderr)
	}
}
