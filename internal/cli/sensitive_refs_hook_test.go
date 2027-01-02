//go:build unix

package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/deps"
	"github.com/CorneeldH/lighthouse/internal/initcmd"
)

// These tests live in package cli, not initcmd: the CI job that installs gitleaks and sets
// LIGHTHOUSE_REQUIRE_GITLEAKS tests ./internal/cli/, so there they run instead of skipping.

const (
	hookBlockedLine   = "BLOCKED — sensitive-refs found"
	hookCouldNotCheck = "COULD NOT CHECK"
	hookSecretValue   = "hitsecretvalue"
	hookForgeConfig   = "[forge]\nkind = \"github\"\nrepo = \"example/widgets\"\n"
	hookComponentOn   = hookForgeConfig + "[components]\nsensitive-refs = \"on\"\n"
)

// requireGitleaks skips without gitleaks, unless LIGHTHOUSE_REQUIRE_GITLEAKS is set: then it fails.
func requireGitleaks(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("gitleaks"); err != nil {
		if os.Getenv("LIGHTHOUSE_REQUIRE_GITLEAKS") != "" {
			t.Fatal("gitleaks is not installed but LIGHTHOUSE_REQUIRE_GITLEAKS is set")
		}
		t.Skip("gitleaks is not installed")
	}
}

// hookRepo is a repository with the pre-push block installed by init under config, and a committed
// file that holds a home path (a sensitive-refs hit).
func hookRepo(t *testing.T, config string) string {
	t.Helper()
	isolateGit(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mustGit(t, root, "init", "-q", "-b", "main")
	srWrite(t, filepath.Join(root, "lighthouse.toml"), config)
	var out, errOut bytes.Buffer
	code := initcmd.Run(initcmd.Options{
		Dir: root, Yes: true, Level: "standard", Version: "dev",
		Deps:        deps.Checker{LookPath: func(n string) (string, error) { return "/usr/bin/" + n, nil }, Run: func(string, ...string) error { return nil }},
		HostTOML:    filepath.Join(t.TempDir(), "init-host.toml"),
		TailscaleIP: func() (string, error) { return "", errors.New("no tailscale in tests") },
		Hostname:    func() (string, error) { return "box", nil },
		StateDir:    func() (string, error) { return filepath.Join(t.TempDir(), "dispatch"), nil },
		HasSystemd:  func() bool { return false },
		ReadUserEnv: func() (string, string, []string, error) { return "", "", nil, nil },
		Out:         &out, Err: &errOut,
	})
	if code != 0 {
		t.Fatalf("init rc %d\n%s\n%s", code, out.String(), errOut.String())
	}
	srWrite(t, filepath.Join(root, "docs", "setup.md"), "intro\nclone into /home/"+hookSecretValue+"/src\n")
	mustGit(t, root, "add", ".")
	mustGit(t, root, "commit", "-q", "-m", "fixture")
	return root
}

// runInstalledPrePush runs the installed pre-push hook with no ref lines and bin first on the PATH, under a
// temp HOME and without a global git config.
func runInstalledPrePush(t *testing.T, root, bin string) (int, string) {
	t.Helper()
	home := t.TempDir()
	cmd := exec.Command("sh", filepath.Join(root, ".git", "hooks", "pre-push"), "origin", "git@example.com:o/r.git")
	cmd.Dir = root
	cmd.Stdin = strings.NewReader("")
	cmd.Env = append(os.Environ(),
		"PATH="+bin+":"+os.Getenv("PATH"),
		"HOME="+home,
		"GIT_CONFIG_GLOBAL="+filepath.Join(home, "gitconfig"),
		"LIGHTHOUSE_HOST_TOML="+filepath.Join(home, "host.toml"),
		"LIGHTHOUSE_SENSITIVE_REFS=client: Zyxcorp",
	)
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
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
	root := hookRepo(t, hookComponentOn)

	if !strings.Contains(hookText(t, root), hookCall) {
		t.Fatalf("the installed pre-push hook lacks %q with the component on", hookCall)
	}
	code, out := runInstalledPrePush(t, root, hookBinDir(t))

	if code == 0 {
		t.Fatalf("push allowed on a hit:\n%s", out)
	}
	if !strings.Contains(out, hookBlockedLine) || strings.Contains(out, hookCouldNotCheck) {
		t.Errorf("want %q and no %s (a COULD NOT CHECK refusal is not a hit-block):\n%s", hookBlockedLine, hookCouldNotCheck, out)
	}
	if !strings.Contains(out, "docs/setup.md:2: home-path") {
		t.Errorf("no path:line: kind in output:\n%s", out)
	}
	if strings.Contains(out, hookSecretValue) {
		t.Errorf("output holds the value:\n%s", out)
	}
}

// Class: hook/gate. At risk: a block with the component off refuses a push over sensitive refs.
// Red when the sensitive-refs call stays in the block with the component off. The command itself
// also does nothing with --pre-push while the component is off, so the push alone cannot show a
// call that stayed: the installed hook is read as well.
func TestPrePushBlockPassesWhenOff(t *testing.T) {
	requireGitleaks(t)
	root := hookRepo(t, hookForgeConfig)

	code, out := runInstalledPrePush(t, root, hookBinDir(t))

	if code != 0 || strings.Contains(out, hookBlockedLine) {
		t.Errorf("code %d, want 0 with the component off:\n%s", code, out)
	}
	if hook := hookText(t, root); strings.Contains(hook, hookCall) {
		t.Errorf("the installed pre-push hook still calls %q with the component off", hookCall)
	}
}

// hookCall is the sensitive-refs call of the pre-push block.
const hookCall = "sensitive-refs check --pre-push"

// hookText is the pre-push hook init installed in root.
func hookText(t *testing.T, root string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, ".git", "hooks", "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
