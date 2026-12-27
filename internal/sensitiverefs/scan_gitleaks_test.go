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
	return realRepoWith(t, testPatterns, files)
}

// realRepoWith is realRepo with patterns as the pattern config.
func realRepoWith(t *testing.T, patterns string, files map[string]string) (root, cfg string) {
	t.Helper()
	if _, err := exec.LookPath("gitleaks"); err != nil {
		if os.Getenv("LIGHTHOUSE_REQUIRE_GITLEAKS") != "" {
			t.Fatal("gitleaks is not installed but LIGHTHOUSE_REQUIRE_GITLEAKS is set")
		}
		t.Skip("gitleaks is not installed")
	}
	root = t.TempDir()
	cfg = filepath.Join(root, ".sensitive-refs.toml")
	writeFile(t, cfg, patterns)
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

// gitleaks 8.30.1 always reads <source>/.gitleaksignore, whatever --gitleaks-ignore-path says;
// an entry for a sensitive-refs rule would silence a hit, so Check refuses to scan.
func TestRealGitleaks_IgnoreFileCannotSilenceHit(t *testing.T) {
	root, cfg := realRepo(t, map[string]string{ipFile: "host 10.1.2.3\n"})
	writeFile(t, filepath.Join(root, ".gitleaksignore"), filepath.Join(root, "a.txt")+":ipv4:1\n")
	got, err := Check(DefaultDeps(), root, cfg, []string{"."}, nil)
	if err == nil {
		t.Fatalf("a .gitleaksignore entry for a sensitive-refs rule must be an error, got %q", strs(got))
	}
}

func TestRealGitleaks_IgnoreFileForOtherRulesIsFine(t *testing.T) {
	root, cfg := realRepo(t, map[string]string{
		ipFile:            "host 10.1.2.3\n",
		".gitleaksignore": "# secrets\nconfig/x.env:generic-api-key:3\n",
	})
	got, err := Check(DefaultDeps(), root, cfg, []string{"."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantFindings(t, got, "a.txt:1: ipv4")
}

// An inline gitleaks:allow comment still silences the line; docs/sensitive-refs.md says so.
func TestRealGitleaks_InlineAllowStillApplies(t *testing.T) {
	root, cfg := realRepo(t, map[string]string{ipFile: "host 10.1.2.3 # gitleaks:allow\n"})
	got, err := Check(DefaultDeps(), root, cfg, []string{"."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantFindings(t, got)
}

// gitleaks also reads the .gitleaksignore of its working directory unless
// --gitleaks-ignore-path points elsewhere; Check points it at an empty dir.
func TestRealGitleaks_WorkingDirIgnoreFileHasNoEffect(t *testing.T) {
	root, cfg := realRepo(t, map[string]string{ipFile: "host 10.1.2.3\n"})
	cwd := t.TempDir()
	writeFile(t, filepath.Join(cwd, ".gitleaksignore"), filepath.Join(root, "a.txt")+":ipv4:1\n")
	t.Chdir(cwd)
	got, err := Check(DefaultDeps(), root, cfg, []string{"."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantFindings(t, got, "a.txt:1: ipv4")
}

// ipFile is the tracked file with an IPv4 in the ignore tests.
const ipFile = "a.txt"

// Red when the seed init writes misses an IPv4, a tailnet name or a home path, flags a documentation or
// loopback address, or flags itself.
func TestRealGitleaks_SeedFlagsWhatItShould(t *testing.T) {
	root, cfg := realRepoWith(t, SeedConfig, map[string]string{
		"hit.md": "host 10.1.2.3\nnode build-01.tail1234.ts.net\nsee /home/alice/src\n",
		"doc.md": "examples 192.0.2.10 198.51.100.7 203.0.113.5\nlocal 127.0.0.1\nopen app/home/page.tsx\n",
		"abs.md": "/home/someone/x\n",
	})
	got, err := Check(DefaultDeps(), root, cfg, []string{"."}, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantFindings(t, got, "abs.md:1: home-path", "hit.md:1: ipv4", "hit.md:2: tailnet-name", "hit.md:3: home-path")
}
