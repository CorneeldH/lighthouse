//go:build canary

package canary

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/fixturesetup"
	"github.com/CorneeldH/lighthouse/internal/levellog"
)

// weakeningHook is the hook the log canaries run, and the directory of its fixtures.
const weakeningHook = "test-weakening-check"

// logSession and the two tool use ids are the payload fields pre and post share: they key the record.
const (
	logSession = "canary-session"
	logToolUse = "toolu_canary"
	logCommand = "git commit -m change"
)

// A log canary installs a repo on the stand log, commits the fixture tree setup/ and records HEAD
// (pre), commits commit/ (the call) and runs post.
type logCase struct {
	prefix, name string
	// commit makes the commit of the call in root.
	commit func(t *testing.T, root string)
}

// commitTree is a commit func: it writes testdata/<hook>/<name>/commit into root and commits it
// with subject.
func commitTree(name, subject string) func(*testing.T, string) {
	return func(t *testing.T, root string) {
		t.Helper()
		applyFixtureTree(t, name, "commit", root)
		gitQuiet(t, root, "add", "-A")
		gitQuiet(t, root, "commit", "-q", "-m", subject)
	}
}

// logCases are the five findings of test-weakening-check: the prefix is how its log line starts.
var logCases = []logCase{
	{"deleted-test: ", "deleted-test", commitTree("deleted-test", "refactor: drop a test")},
	{"added-skip: ", "added-skip", commitTree("added-skip", "refactor: park a test")},
	{"loosened-config: ", "loosened-config", commitTree("loosened-config", "chore: raise a counter")},
	{"inline-suppress: ", "inline-suppress", commitTree("inline-suppress", "refactor: mute the checker")},
	{"fix-without-test: ", "fix-without-test", commitTree("fix-without-test", "fix: swap the operands")},
}

// gitQuiet runs git in root without the hooks that init installed and without signing.
func gitQuiet(t *testing.T, root string, args ...string) {
	t.Helper()
	fixturesetup.Git(t, root, append([]string{"-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false"}, args...)...)
}

// applyFixtureTree writes every file of testdata/<hook>/<name>/<part> into root; a file <f>.rm
// removes <f>.
func applyFixtureTree(t *testing.T, name, part, root string) {
	t.Helper()
	src := filepath.Join("testdata", weakeningHook, name, part)
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if gone, removed := strings.CutSuffix(rel, ".rm"); removed {
			return os.Remove(filepath.Join(root, gone))
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		dst := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// logPayload is the PreToolUse or PostToolUse payload of the commit call.
func logPayload(t *testing.T, root, event string) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"session_id": logSession, "tool_use_id": logToolUse, "cwd": root,
		"hook_event_name": event, "tool_name": "Bash",
		"tool_input": map[string]any{"command": logCommand},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// requireQuiet demands exit 0 and no stdout: on the log stand a finding is only a log line.
func requireQuiet(t *testing.T, r run, mode string) {
	t.Helper()
	if r.Code != 0 || r.Stdout != "" {
		t.Fatalf("%s: exit %d, want 0 with empty stdout\nstdout: %s\nstderr: %s", mode, r.Code, r.Stdout, r.Stderr)
	}
}

func TestLogCanaries(t *testing.T) {
	for _, c := range logCases {
		t.Run(c.name, func(t *testing.T) {
			root := installRepo(t, "core")
			state := t.TempDir()
			t.Setenv("XDG_STATE_HOME", state)
			env := []string{"XDG_STATE_HOME=" + state, "XDG_RUNTIME_DIR=" + t.TempDir()}

			applyFixtureTree(t, c.name, "setup", root)
			gitQuiet(t, root, "add", "-A")
			gitQuiet(t, root, "commit", "-q", "-m", "chore: base")

			requireQuiet(t, runHook(t, root, "run.sh "+weakeningHook+" pre", logPayload(t, root, "PreToolUse"), env...), "pre")
			c.commit(t, root)
			requireQuiet(t, runHook(t, root, "run.sh "+weakeningHook+" post", logPayload(t, root, "PostToolUse"), env...), "post")

			entries, _, err := levellog.Entries(root, levellog.Filter{Component: weakeningHook})
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || !strings.HasPrefix(entries[0].Line, c.prefix) {
				t.Fatalf("log lines %+v, want one that starts with %q", entries, c.prefix)
			}
		})
	}
}

// Every case has its fixture directory and every fixture directory its case.
func TestLogCasesMatchTheirFixtures(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join("testdata", weakeningHook))
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, e := range entries {
		have[e.Name()] = true
	}
	for _, c := range logCases {
		if !have[c.name] {
			t.Errorf("log case %s has no fixture directory", c.name)
		}
		delete(have, c.name)
	}
	for name := range have {
		t.Errorf("fixture directory %s has no log case", name)
	}
}
