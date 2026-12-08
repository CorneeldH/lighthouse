package complexity

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeLighthouse answers the three subcommands the complexity gates call: no usage alarm, one
// touched checkout ($FAKE_ROOT), and a complexity check that prints $FAKE_OUT and exits $FAKE_RC.
const fakeLighthouse = `#!/bin/sh
case "$1" in
  usage) exit 0 ;;
  turn-roots) cat >/dev/null; printf 'touched\t%s\n' "$FAKE_ROOT" ;;
  complexity) printf '%s' "$FAKE_OUT"; exit "$FAKE_RC" ;;
  *) exit 9 ;;
esac
`

// runGate runs pack/<hook>/hooks/<hook>-complexity-gate.sh with a fake lighthouse whose check
// prints out and exits rc.
func runGate(t *testing.T, hook, out, rc string) (stdout, stderr string, code int) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake lighthouse is an sh script; Git Bash measures the real hooks in windows-measure")
	}
	for _, tool := range []string{"bash", "jq", "git"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not on the PATH", tool)
		}
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "lighthouse"), []byte(fakeLighthouse), 0o755); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cmd := exec.Command("bash", filepath.Join("..", "..", "pack", hook, "hooks", hook+"-complexity-gate.sh"))
	cmd.Stdin = strings.NewReader(`{"hook_event_name":"Stop","stop_hook_active":false}`)
	cmd.Env = append(os.Environ(),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"LIGHTHOUSE_REPO_ROOT="+root, "FAKE_ROOT="+root, "FAKE_OUT="+out, "FAKE_RC="+rc)
	var o, e strings.Builder
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		return o.String(), e.String(), ee.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return o.String(), e.String(), 0
}

// TestGateExitZeroHintIsShown: a green check with output (no baseline yet, a counter that
// dropped) reaches the user as a systemMessage, and never blocks.
func TestGateExitZeroHintIsShown(t *testing.T) {
	cases := []struct {
		name, hook, out, want string
	}{
		{"go no baseline", "go", "no baseline for go: run lighthouse complexity tighten --init\n",
			`{"systemMessage":"go-complexity-gate: no baseline for go: run lighthouse complexity tighten --init"}` + "\n"},
		{"node no baseline", "node", "no baseline for node: run lighthouse complexity tighten --init\n",
			`{"systemMessage":"node-complexity-gate: no baseline for node: run lighthouse complexity tighten --init"}` + "\n"},
		{"go two drops", "go", "go.cyclomatic_over_10 dropped from 3 to 2: run lighthouse complexity tighten\ngo.cognitive_over_15 dropped from 5 to 4: run lighthouse complexity tighten\n",
			`{"systemMessage":"go-complexity-gate: go.cyclomatic_over_10 dropped from 3 to 2: run lighthouse complexity tighten\ngo-complexity-gate: go.cognitive_over_15 dropped from 5 to 4: run lighthouse complexity tighten"}` + "\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stdout, stderr, code := runGate(t, c.hook, c.out, "0")
			if code != 0 || stdout != c.want {
				t.Errorf("exit %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, c.want)
			}
		})
	}
}

// TestGateExitZeroSilentIsSilent: a green check without output says nothing.
func TestGateExitZeroSilentIsSilent(t *testing.T) {
	for _, hook := range []string{"go", "node"} {
		stdout, stderr, code := runGate(t, hook, "", "0")
		if code != 0 || stdout != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want 0 and nothing", hook, code, stdout, stderr)
		}
	}
}

// TestGateFindingBlocksWithHint: a finding blocks with the hint of the hook's own language.
func TestGateFindingBlocksWithHint(t *testing.T) {
	cases := map[string]string{
		"go":   "Reduce the function: deepen it (see the go-standard skill), do not add //nolint or eslint-disable — they have no effect.",
		"node": "Reduce the function: deepen it, do not split it into shallow pieces, and do not add //nolint or eslint-disable — they have no effect.",
	}
	for hook, hint := range cases {
		_, stderr, code := runGate(t, hook, "a:3: hard-cyclomatic F — cyclomatic 22 > 20\n", "1")
		if code != 2 || !strings.Contains(stderr, "\n"+hint+"\n") || !strings.Contains(stderr, "a:3: hard-cyclomatic F") {
			t.Errorf("%s: exit %d, stderr %q; want 2 with the hint %q and the finding", hook, code, stderr, hint)
		}
	}
}
