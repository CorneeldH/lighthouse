//go:build unix

package sensitiverefs

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// testPatterns is a pattern config as the seed will hold: IPv4 and home paths, with the
// documentation range 192.0.2.x allowed.
const testPatterns = `title = "sensitive-refs test"

[[rules]]
id = "ipv4"
description = "IPv4 address"
regex = '''\b(?:\d{1,3}\.){3}\d{1,3}\b'''

[[rules.allowlists]]
regexes = ['''^192\.0\.2\.\d{1,3}$''']

[[rules]]
id = "home-path"
description = "Home directory path"
regex = '''/home/[a-z][a-z0-9_-]*'''
`

// realRepo is a git repository with files committed and the test pattern config, scanned
// with the real gitleaks. Without gitleaks it skips, unless LIGHTHOUSE_REQUIRE_GITLEAKS is
// set: then it fails.
func realRepo(t *testing.T, files map[string]string) (root, cfg string) {
	t.Helper()
	if _, err := exec.LookPath("gitleaks"); err != nil {
		if os.Getenv("LIGHTHOUSE_REQUIRE_GITLEAKS") != "" {
			t.Fatal("gitleaks is not installed but LIGHTHOUSE_REQUIRE_GITLEAKS is set")
		}
		t.Skip("gitleaks is not installed")
	}
	root = t.TempDir()
	cfg = filepath.Join(root, ".sensitive-refs.toml")
	writeFile(t, cfg, testPatterns)
	for rel, content := range files {
		writeFile(t, filepath.Join(root, rel), content)
	}
	gitRun(t, root, "init", "-q")
	gitRun(t, root, "add", ".")
	gitRun(t, root, "commit", "-q", "-m", "fixture")
	return root, cfg
}

func TestRealGitleaks_IPv4InTrackedFileIsHit(t *testing.T) {
	root, cfg := realRepo(t, map[string]string{"docs/net.md": "intro\nserver at 10.20.30.40\n"})
	writeFile(t, filepath.Join(root, "untracked.md"), "also 10.9.9.9\n")
	got, err := Check(DefaultDeps(), root, cfg, []string{"."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantFindings(t, got, "docs/net.md:2: ipv4")
}

func TestCheck_AllowedExampleValue(t *testing.T) {
	root, cfg := realRepo(t, map[string]string{"docs/net.md": "example host 192.0.2.10\n"})
	got, err := Check(DefaultDeps(), root, cfg, []string{"."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantFindings(t, got)
}

func TestRealGitleaks_HomePathIsHit(t *testing.T) {
	root, cfg := realRepo(t, map[string]string{"notes.md": "a\nb\nlook in /home/someone/src\n"})
	got, err := Check(DefaultDeps(), root, cfg, []string{"."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantFindings(t, got, "notes.md:3: home-path")
}
