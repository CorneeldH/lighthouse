//go:build unix

package initcmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const (
	blockedLine     = "BLOCKED — sensitive-refs found"
	couldNotCheck   = "COULD NOT CHECK"
	hitSecretValue  = "hitsecretvalue"
	forgeConfig     = "[forge]\nkind = \"github\"\nrepo = \"example/widgets\"\n"
	sensitiveRefsOn = forgeConfig + "[components]\nsensitive-refs = \"on\"\n"
)

var (
	lhBuildOnce sync.Once
	lhBuildPath string
	lhBuildErr  error
)

// lighthouseBin builds the lighthouse binary once per test run, for the `_lh_bin` lookup on the PATH.
func lighthouseBin(t *testing.T) string {
	t.Helper()
	lhBuildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "lh-bin-")
		if err != nil {
			lhBuildErr = err
			return
		}
		lhBuildPath = filepath.Join(dir, "lighthouse")
		if out, err := exec.Command("go", "build", "-o", lhBuildPath, "github.com/CorneeldH/lighthouse/cmd/lighthouse").CombinedOutput(); err != nil {
			lhBuildErr = &buildError{err, string(out)}
		}
	})
	if lhBuildErr != nil {
		t.Fatalf("go build: %v", lhBuildErr)
	}
	return lhBuildPath
}

type buildError struct {
	err error
	out string
}

func (e *buildError) Error() string { return e.err.Error() + "\n" + e.out }

// requireGitleaks skips without gitleaks, unless LIGHTHOUSE_REQUIRE_GITLEAKS is set: then it fails.
func requireGitleaks(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("gitleaks")
	if err != nil {
		if os.Getenv("LIGHTHOUSE_REQUIRE_GITLEAKS") != "" {
			t.Fatal("gitleaks is not installed but LIGHTHOUSE_REQUIRE_GITLEAKS is set")
		}
		t.Skip("gitleaks is not installed")
	}
	return p
}

// pushRepo is a repository with the pre-push block installed by init under config, and a committed
// file that holds a home path (a sensitive-refs hit).
func pushRepo(t *testing.T, config string) string {
	t.Helper()
	root := newRepo(t)
	gitIn(t, root, "config", "user.email", "t@example.com")
	gitIn(t, root, "config", "user.name", "t")
	write(t, root, "lighthouse.toml", config)
	if r := run(t, root, "", all(realCore, yes, level("standard"))); r.code != 0 {
		t.Fatalf("init rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	write(t, root, "docs/setup.md", "intro\nclone into /home/"+hitSecretValue+"/src\n")
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "fixture")
	return root
}

// runPrePush runs the installed pre-push hook with no ref lines and the given extra PATH dirs first.
func runPrePush(t *testing.T, root string, pathDirs ...string) (int, string) {
	t.Helper()
	cmd := exec.Command("sh", prePushPath(root), "origin", "git@example.com:o/r.git")
	cmd.Dir = root
	cmd.Stdin = strings.NewReader("")
	cmd.Env = append(os.Environ(),
		"PATH="+strings.Join(append(pathDirs, os.Getenv("PATH")), ":"),
		"LIGHTHOUSE_HOST_TOML="+filepath.Join(t.TempDir(), "host.toml"),
		"LIGHTHOUSE_SENSITIVE_REFS=client: Zyxcorp",
	)
	out, err := cmd.CombinedOutput()
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), string(out)
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0, string(out)
}

// Class: hook/gate. At risk: a push that carries a sensitive reference goes through, or is refused
// without the BLOCKED line (confusable with COULD NOT CHECK), or prints the value.
// Red when the sensitive-refs call of the block exits 0 on a finding, drops the BLOCKED message, or
// the output carries the matched value.
func TestPrePushBlockRefusesOnHit(t *testing.T) {
	requireGitleaks(t)
	bin := filepath.Dir(lighthouseBin(t))
	root := pushRepo(t, sensitiveRefsOn)

	code, out := runPrePush(t, root, bin)

	if code == 0 {
		t.Fatalf("push allowed on a hit:\n%s", out)
	}
	if !strings.Contains(out, blockedLine) {
		t.Errorf("no %q in output (a COULD NOT CHECK refusal is not a hit-block):\n%s", blockedLine, out)
	}
	if strings.Contains(out, couldNotCheck) {
		t.Errorf("output says %s on a hit:\n%s", couldNotCheck, out)
	}
	if !strings.Contains(out, "docs/setup.md:2: home-path") {
		t.Errorf("no path:line: kind in output:\n%s", out)
	}
	if strings.Contains(out, hitSecretValue) {
		t.Errorf("output holds the value:\n%s", out)
	}
}

// Class: hook/gate. At risk: a block with the component off refuses a push over sensitive refs.
// Red when the sensitive-refs call stays in the block with the component off.
func TestPrePushBlockPassesWhenOff(t *testing.T) {
	requireGitleaks(t)
	bin := filepath.Dir(lighthouseBin(t))
	root := pushRepo(t, forgeConfig)

	code, out := runPrePush(t, root, bin)

	if code != 0 || strings.Contains(out, blockedLine) {
		t.Errorf("code %d, want 0 with the component off:\n%s", code, out)
	}
}
