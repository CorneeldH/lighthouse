package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/hook"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/secretscan"
)

func levelRoot(t *testing.T, components string) string {
	t.Helper()
	root := t.TempDir()
	if components != "" {
		writeFile(t, filepath.Join(root, levels.InstalledPath), components)
	}
	return root
}

func runLevelCheck(root string) hook.Result {
	return LevelCheck(context.Background(), root, "", hook.Payload{})
}

func contextOf(t *testing.T, res hook.Result) string {
	t.Helper()
	spec, _ := res.Output["hookSpecificOutput"].(map[string]any)
	if spec["hookEventName"] != "SessionStart" {
		t.Fatalf("hookEventName = %v, want SessionStart", spec["hookEventName"])
	}
	text, _ := spec["additionalContext"].(string)
	return text
}

// Red when LevelCheck warns about a gate that is on, or about a repo without components.toml.
func TestLevelCheckSilentWhenGatesOn(t *testing.T) {
	for name, file := range map[string]string{
		"no file":   "",
		"all on":    "level = \"strict\"\nsince = \"x\"\n",
		"other off": "level = \"light\"\n[components]\n\"commit-test-gate\" = \"off\"\n",
	} {
		res := runLevelCheck(levelRoot(t, file))
		if res.Code != 0 || len(res.Output) != 0 || res.Stderr != "" {
			t.Errorf("%s: want empty result, got %+v", name, res)
		}
	}
}

// Red when LevelCheck drops a core gate that is not on, or words the line differently from init
// (levels.CoreGateWarning), or leaves out one of the two output fields.
func TestLevelCheckWarnsForEachUnderstoodGate(t *testing.T) {
	root := levelRoot(t, "level = \"light\"\n[components]\n\"main-commit-gate\" = \"off\"\n\"pr-create-gate\" = \"off\"\n\"commit-test-gate\" = \"off\"\n")
	res := runLevelCheck(root)
	want := strings.Join([]string{
		levels.CoreGateWarning("main-commit-gate", levels.StandOff),
		levels.CoreGateWarning("pr-create-gate", levels.StandOff),
	}, "\n")
	if res.Code != 0 {
		t.Fatalf("code = %d, want 0", res.Code)
	}
	if got := res.Output["systemMessage"]; got != want {
		t.Errorf("systemMessage = %q, want %q", got, want)
	}
	if got := contextOf(t, res); got != want {
		t.Errorf("additionalContext = %q, want %q", got, want)
	}
	if !strings.Contains(want, "lighthouse: main-commit-gate is off — this repo works outside the chain") {
		t.Errorf("wording drifted: %q", want)
	}
}

// Red when LevelCheck treats stand log as on: a gate on log does not stop anything.
func TestLevelCheckLogCountsAsNotOn(t *testing.T) {
	res := runLevelCheck(levelRoot(t, "[components]\n\"worktree-check\" = \"log\"\n"))
	want := levels.CoreGateWarning("worktree-check", levels.StandLog)
	if got := res.Output["systemMessage"]; got != want {
		t.Errorf("systemMessage = %q, want %q", got, want)
	}
}

// Red when LevelCheck blocks, or stays silent, on a components.toml it cannot read.
func TestLevelCheckUnreadableFileSaysCouldNotCheckAndExitsZero(t *testing.T) {
	res := runLevelCheck(levelRoot(t, "this is = not [toml"))
	msg, _ := res.Output["systemMessage"].(string)
	if res.Code != 0 || !strings.HasPrefix(msg, "level-check: COULD NOT CHECK") {
		t.Errorf("want code 0 and a COULD NOT CHECK systemMessage, got %+v", res)
	}
}

// Red when level-check is no base hook (hook.Run then exits 3 on a corrupt file) or is not
// registered under that name.
func TestLevelCheckThroughHookRunIgnoresCorruptFile(t *testing.T) {
	root := levelRoot(t, "corrupt = = =")
	_, _, lerr := levels.ReadInstalled(root)
	if lerr == nil {
		t.Fatal("fixture must be unreadable")
	}
	var out, errOut bytes.Buffer
	code := hook.Run(context.Background(), "level-check", "", strings.NewReader("{}"), &out, &errOut,
		hook.Env{Root: root, LevelErr: lerr})
	if code != 0 {
		t.Fatalf("code = %d, stderr %q", code, errOut.String())
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("stdout %q: %v", out.String(), err)
	}
	if msg, _ := got["systemMessage"].(string); !strings.Contains(msg, "COULD NOT CHECK") {
		t.Errorf("systemMessage = %q", msg)
	}
}

// Red when pack/core/hooks/hooks.json stops registering level-check on SessionStart, or
// registers it as a blocking guard.
func TestLevelCheckRegisteredOnSessionStart(t *testing.T) {
	data, err := os.ReadFile("../../pack/core/hooks/hooks.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	for _, g := range f.Hooks["SessionStart"] {
		for _, h := range g.Hooks {
			if strings.HasSuffix(h.Command, "/hooks/run.sh level-check") {
				return
			}
		}
	}
	t.Fatal("level-check is not registered under SessionStart")
}

const scanMissingLine = "lighthouse: secret-scan is on but .git/hooks/pre-push has no secret-scan block — run lighthouse init --upgrade"

// gitRepoRoot makes root a git repository with the given components.toml.
func gitRepoRoot(t *testing.T, components string) string {
	t.Helper()
	root := levelRoot(t, components)
	gitT(t, root, "init", "-q")
	return root
}

func gitT(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writePrePush(t *testing.T, root, content string) string {
	t.Helper()
	p := filepath.Join(root, ".git", "hooks", "pre-push")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, p, content)
	if err := os.Chmod(p, 0o755); err != nil { // git runs only an executable hook
		t.Fatal(err)
	}
	return p
}

func scanBlock(t *testing.T) string {
	t.Helper()
	b, err := secretscan.Template()
	if err != nil {
		t.Fatal(err)
	}
	return secretscan.Upsert("", b)
}

func message(res hook.Result) string {
	s, _ := res.Output["systemMessage"].(string)
	return s
}

// Red when LevelCheck warns although the pre-push hook holds the block.
func TestLevelCheckSecretScanBlockPresentIsSilent(t *testing.T) {
	root := gitRepoRoot(t, secretOnly)
	writePrePush(t, root, scanBlock(t))
	if res := runLevelCheck(root); res.Code != 0 || len(res.Output) != 0 {
		t.Errorf("want empty result, got %+v", res)
	}
}

// secretOnly is a components.toml that keeps vuln-scan off, so the secret-scan tests see one line.
const secretOnly = "[components]\n\"vuln-scan\" = \"off\"\n"

const scanNotExecutableLine = "lighthouse: secret-scan is on but .git/hooks/pre-push is not executable, so git skips it — run lighthouse init --upgrade"

// Red when a hook that holds the block but lost its execute bits reads as installed: git then
// skips the hook and the push leaves unscanned.
func TestLevelCheckSecretScanHookNotExecutableWarns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no execute bits on Windows")
	}
	root := gitRepoRoot(t, secretOnly)
	p := writePrePush(t, root, scanBlock(t))
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	res := runLevelCheck(root)
	if res.Code != 0 || message(res) != scanNotExecutableLine {
		t.Errorf("got %+v, want line %q", res, scanNotExecutableLine)
	}
}

// Red when a missing block or a missing hook file goes unreported, or the line drifts from the contract.
func TestLevelCheckSecretScanBlockMissingWarns(t *testing.T) {
	root := gitRepoRoot(t, secretOnly)
	if got := message(runLevelCheck(root)); got != scanMissingLine {
		t.Errorf("no hook file: got %q, want %q", got, scanMissingLine)
	}
	writePrePush(t, root, "#!/bin/sh\necho other\n")
	res := runLevelCheck(root)
	if res.Code != 0 || message(res) != scanMissingLine || contextOf(t, res) != scanMissingLine {
		t.Errorf("hook without block: got %+v", res)
	}
}

// Red when the scan line is joined to the gate lines in another order, or one of them is lost.
func TestLevelCheckSecretScanLineFollowsGateLines(t *testing.T) {
	root := gitRepoRoot(t, "[components]\n\"worktree-check\" = \"off\"\n\"vuln-scan\" = \"off\"\n")
	want := levels.CoreGateWarning("worktree-check", levels.StandOff) + "\n" + scanMissingLine
	if got := message(runLevelCheck(root)); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Red when a stand off still warns, or an absent secret-scan entry stops counting as on.
func TestLevelCheckSecretScanStand(t *testing.T) {
	off := gitRepoRoot(t, "[components]\n\"secret-scan\" = \"off\"\n\"vuln-scan\" = \"off\"\n")
	if res := runLevelCheck(off); len(res.Output) != 0 {
		t.Errorf("off: want silence, got %+v", res)
	}
	absent := gitRepoRoot(t, "level = \"strict\"\n[components]\n\"worktree-check\" = \"on\"\n\"vuln-scan\" = \"off\"\n")
	if got := message(runLevelCheck(absent)); got != scanMissingLine {
		t.Errorf("absent entry: got %q, want %q", got, scanMissingLine)
	}
}

// Red when core.hooksPath hides that the block is missing: the block in .git/hooks is never run then.
func TestLevelCheckSecretScanHooksPathIsCouldNotCheck(t *testing.T) {
	root := gitRepoRoot(t, secretOnly)
	writePrePush(t, root, scanBlock(t))
	gitT(t, root, "config", "core.hooksPath", "elsewhere")
	want := "COULD NOT CHECK — core.hooksPath is set; the secret scan is not installed"
	res := runLevelCheck(root)
	if res.Code != 0 || !strings.Contains(message(res), want) {
		t.Errorf("got %+v, want line %q", res, want)
	}
}

// Red when an unreadable hook reads as missing (a warning to upgrade) instead of COULD NOT CHECK.
func TestLevelCheckSecretScanUnreadableHook(t *testing.T) {
	root := gitRepoRoot(t, secretOnly)
	p := writePrePush(t, root, scanBlock(t))
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p, 0o644) })
	if f, err := os.Open(p); err == nil {
		_ = f.Close()
		t.Skip("file stays readable (root)")
	}
	res := runLevelCheck(root)
	if res.Code != 0 || !strings.Contains(message(res), "COULD NOT CHECK") || strings.Contains(message(res), "run lighthouse init --upgrade") {
		t.Errorf("got %+v", res)
	}
}

// Red when the hook is looked up in <worktree>/.git (a file there) instead of the common git dir.
func TestLevelCheckSecretScanLinkedWorktree(t *testing.T) {
	main := gitRepoRoot(t, secretOnly)
	gitT(t, main, "commit", "-q", "--allow-empty", "-m", "init")
	wt := filepath.Join(t.TempDir(), "wt")
	gitT(t, main, "worktree", "add", "-q", "-b", "b", wt)
	writeFile(t, filepath.Join(wt, levels.InstalledPath), secretOnly)
	if got := message(runLevelCheck(wt)); got != scanMissingLine {
		t.Errorf("no block: got %q, want %q", got, scanMissingLine)
	}
	writePrePush(t, main, scanBlock(t))
	if res := runLevelCheck(wt); len(res.Output) != 0 {
		t.Errorf("block in shared hook: want silence, got %+v", res)
	}
}

const vulnMissingLine = "lighthouse: vuln-scan is on but .git/hooks/pre-push has no secret-scan block — run lighthouse init --upgrade"

// Red when a vuln-scan that is on without the block goes unreported, or the line drifts from the contract.
func TestLevelCheckWarnsForVulnScanWithoutBlock(t *testing.T) {
	root := gitRepoRoot(t, "[components]\n\"secret-scan\" = \"off\"\n")
	if got := message(runLevelCheck(root)); got != vulnMissingLine {
		t.Errorf("got %q, want %q", got, vulnMissingLine)
	}
	both := gitRepoRoot(t, "")
	if got, want := message(runLevelCheck(both)), scanMissingLine+"\n"+vulnMissingLine; got != want {
		t.Errorf("both on: got %q, want %q", got, want)
	}
	writePrePush(t, root, scanBlock(t))
	if res := runLevelCheck(root); len(res.Output) != 0 {
		t.Errorf("block present: want silence, got %+v", res)
	}
}
