//go:build canary

package canary

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/stubbin"
	"github.com/CorneeldH/lighthouse/internal/vulnscan"
)

const (
	vsManifest = "version = \"dev\"\npackages = [\"core\", \"go\"]\n"
	// vsFinding makes the stub report an advisory on a lockfile that carries it.
	vsFinding = "//vuln p v1 GO-1\n"
	// vsAcceptNoReason is an accept rule that cannot be read: it has no reason.
	vsAcceptNoReason = "[[vuln_scan.accept]]\nid = \"GO-1\"\nuntil = \"2027-03-01\"\n"
	vsFindingJSON    = `{"results":[{"source":{"path":"'"$L"'"},"packages":[{"package":{"name":"p","version":"v1","ecosystem":"Go"},"groups":[{"ids":["GO-1"]}]}]}]}`
)

// vsGit runs git in dir and returns its trimmed output.
func vsGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// vsCommit writes files in dir, commits them and returns the commit.
func vsCommit(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	for name, text := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	vsGit(t, dir, "add", "-A")
	vsGit(t, dir, "commit", "-q", "--allow-empty", "-m", "x")
	return vsGit(t, dir, "rev-parse", "HEAD")
}

// vsStub is an osv-scanner on disk: it answers --version with version and scans with body, a shell
// script that sees the lockfile in $L.
func vsStub(t *testing.T, version, body string) vulnscan.Deps {
	t.Helper()
	script := "case \"$1\" in --version) echo 'osv-scanner version: " + version + "'; exit 0;; esac\n" +
		"for a in \"$@\"; do case $a in --lockfile=*) L=${a#--lockfile=};; esac; done\n" + body
	bin := stubbin.MakeScript(t, t.TempDir(), "osv-scanner", script)
	return vulnscan.Deps{
		LookPath: func(string) (string, error) { return bin, nil },
		Run:      vulnscan.DefaultDeps().Run,
	}
}

// vsPush runs a push that changes go.mod from clean to head, with the given accept ref content in
// lighthouse.toml of the base, and returns the exit code and stderr of Run.
func vsPush(t *testing.T, deps vulnscan.Deps, head, baseToml string) (int, string) {
	t.Helper()
	return vsPushWith(t, deps, map[string]string{"go.mod": head}, baseToml)
}

// vsPushWith is vsPush where the pushed commit changes the given files.
func vsPushWith(t *testing.T, deps vulnscan.Deps, tipFiles map[string]string, baseToml string) (int, string) {
	t.Helper()
	dir := t.TempDir()
	vsGit(t, dir, "init", "-q")
	base := vsCommit(t, dir, map[string]string{
		".lighthouse/manifest.toml": vsManifest, "go.mod": "module a\n", "lighthouse.toml": baseToml,
	})
	tip := vsCommit(t, dir, tipFiles)
	var errOut bytes.Buffer
	today := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	code := vulnscan.Run(context.Background(), deps, dir, []vulnscan.Range{{Base: base, Head: tip}}, base, today, "pre-push", &errOut)
	return code, errOut.String()
}

// vsScanExit is the canary of a reason that osv-scanner causes by how its scan ends.
func vsScanExit(body string) func(t *testing.T) (int, string) {
	return func(t *testing.T) (int, string) {
		return vsPush(t, vsStub(t, vulnscan.OSVScannerVersion, body), "module a\n"+vsFinding, "")
	}
}

// canaries has one case per blocking reason: it sets the situation up and returns the exit code and
// stderr of the scan.
var canaries = map[string]func(t *testing.T) (int, string){
	vulnscan.ReasonNewAdvisory: vsScanExit(
		"if grep -q '^//vuln' \"$L\"; then printf '" + vsFindingJSON + "'; exit 1; fi\necho '{\"results\":[]}'\n"),
	vulnscan.ReasonNoScanner: func(t *testing.T) (int, string) {
		deps := vulnscan.Deps{
			LookPath: func(string) (string, error) { return "", errors.New("executable file not found in $PATH") },
			Run: func(context.Context, string, []string, string) ([]byte, int, error) {
				return nil, 0, errors.New("nothing to run")
			},
		}
		return vsPush(t, deps, "module a\n"+vsFinding, "")
	},
	vulnscan.ReasonWrongVersion: func(t *testing.T) (int, string) {
		return vsPush(t, vsStub(t, "0.0.1", "exit 0\n"), "module a\n"+vsFinding, "")
	},
	vulnscan.ReasonDatabaseUnreachable: vsScanExit("exit 129\n"),
	vulnscan.ReasonScanFailed:          vsScanExit("echo '{nope'\nexit 1\n"),
	vulnscan.ReasonLockfileUnread:      vsScanExit("exit 127\n"),
	vulnscan.ReasonBadAccept: func(t *testing.T) (int, string) {
		return vsPush(t, vsStub(t, vulnscan.OSVScannerVersion, "echo '{\"results\":[]}'\n"), "module a\n"+vsFinding, vsAcceptNoReason)
	},
}

// TestEveryReasonHasACanary keeps canaries and vulnscan.Reasons equal in both directions.
func TestEveryReasonHasACanary(t *testing.T) {
	have := slices.Sorted(maps.Keys(canaries))
	want := slices.Sorted(slices.Values(vulnscan.Reasons))
	if !slices.Equal(have, want) {
		t.Errorf("canaries %v, vulnscan.Reasons %v: a reason without a canary, or a canary without a reason", have, want)
	}
}

// TestCanaries runs every canary: the push is blocked with exit 10 and the message carries the tag.
func TestCanaries(t *testing.T) {
	for reason, canary := range canaries {
		t.Run(reason, func(t *testing.T) {
			exit, stderr := canary(t)
			tag := "[vuln-scan/" + reason + "]"
			if exit != vulnscan.Blocked || !strings.Contains(stderr, tag) {
				t.Errorf("exit %d, want %d; stderr must contain %s:\n%s", exit, vulnscan.Blocked, tag, stderr)
			}
		})
	}
}

// TestCanaryAcceptOnlyInPushBlocks: an accept rule that the push itself adds does not count; the
// accept list comes from the default branch only.
func TestCanaryAcceptOnlyInPushBlocks(t *testing.T) {
	body := "if grep -q '^//vuln' \"$L\"; then printf '" + vsFindingJSON + "'; exit 1; fi\necho '{\"results\":[]}'\n"
	rule := "[[vuln_scan.accept]]\nid = \"GO-1\"\nreason = \"r\"\nuntil = \"2099-01-01\"\n"
	exit, stderr := vsPushWith(t, vsStub(t, vulnscan.OSVScannerVersion, body),
		map[string]string{"go.mod": "module a\n" + vsFinding, "lighthouse.toml": rule}, "")
	tag := "[vuln-scan/" + vulnscan.ReasonNewAdvisory + "]"
	if exit != vulnscan.Blocked || !strings.Contains(stderr, tag) {
		t.Errorf("exit %d, want %d; stderr must contain %s:\n%s", exit, vulnscan.Blocked, tag, stderr)
	}
}
