package hooks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hook"
	"github.com/CorneeldH/lighthouse/internal/telemetry/chainparts"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
)

func fakeBranch(t *testing.T, branch string, err error) {
	t.Helper()
	old := gitBranch
	gitBranch = func(context.Context, string) (string, error) { return branch, err }
	t.Cleanup(func() { gitBranch = old })
}

func chainState(t *testing.T) string {
	t.Helper()
	state := t.TempDir()
	t.Setenv("LIGHTHOUSE_STATE_DIR", state)
	t.Setenv("LIGHTHOUSE_CONTROLLER_RUN", "")
	return state
}

func runChain(raw string) hook.Result {
	return SessionChain(context.Background(), "", "", hook.Payload{Raw: []byte(raw)})
}

func hookLog(t *testing.T, path string) string {
	t.Helper()
	b, _ := os.ReadFile(path)
	return string(b)
}

func skillPayload(skill string) string {
	return `{"session_id":"s1","hook_event_name":"PreToolUse","cwd":"/x","tool_input":{"skill":"` + skill + `"}}`
}

// Red when SessionStart writes no window, or one without branch.
func TestSessionStartWritesWindow(t *testing.T) {
	state := chainState(t)
	fakeBranch(t, "issue-1-x", nil)
	res := runChain(`{"session_id":"s1","hook_event_name":"SessionStart","cwd":"/x"}`)
	if res.Code != 0 || res.Output != nil {
		t.Fatalf("result %+v", res)
	}
	ws, err := collect.ReadWindows(state, "s1")
	if err != nil || len(ws) != 1 {
		t.Fatalf("windows %v, err %v", ws, err)
	}
	if ws[0].Event != collect.WindowSessionStart || ws[0].Branch != "issue-1-x" || ws[0].At.IsZero() || ws[0].Skill != "" {
		t.Errorf("window %+v", ws[0])
	}
}

// Red when a chain skill (with plugin prefix too) writes no window.
func TestSkillWritesWindowForChainSkill(t *testing.T) {
	state := chainState(t)
	fakeBranch(t, "b", nil)
	runChain(skillPayload("superpowers:executing-plans"))
	ws, _ := collect.ReadWindows(state, "s1")
	if len(ws) != 1 || ws[0].Event != collect.WindowSkill || ws[0].Skill != "superpowers:executing-plans" || ws[0].Branch != "b" {
		t.Fatalf("windows %+v", ws)
	}
}

// Red when the window the hook writes is not the one the reader (ChainPartAt) understands.
func TestHookOutputIsReadAsChainPart(t *testing.T) {
	state := chainState(t)
	fakeBranch(t, "b", nil)
	runChain(skillPayload("lighthouse-review-spec"))
	ws, err := collect.ReadWindows(state, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if got := collect.ChainPartAt(ws, time.Now().Add(time.Minute)); got != chainparts.SpecReview {
		t.Errorf("chain part = %q, want %q", got, chainparts.SpecReview)
	}
}

// Red when a skill without chain part leaves a window or a log line.
func TestSkillIgnoresOtherSkill(t *testing.T) {
	state := chainState(t)
	fakeBranch(t, "b", nil)
	runChain(skillPayload("brainstorming"))
	if ws, _ := collect.ReadWindows(state, "s1"); len(ws) != 0 {
		t.Errorf("windows %+v", ws)
	}
	if got := hookLog(t, filepath.Join(state, "telemetry", "hook.log")); got != "" {
		t.Errorf("log %q", got)
	}
}

// Red when a bad payload panics, writes a window, or leaves no COULD NOT CHECK line.
func TestBadPayloadLogsCouldNotCheck(t *testing.T) {
	for name, raw := range map[string]string{
		"invalid json": `{not json`,
		"no cwd":       `{"session_id":"s1","hook_event_name":"SessionStart"}`,
		"no skill":     `{"session_id":"s1","hook_event_name":"PreToolUse","cwd":"/x","tool_input":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			state := chainState(t)
			fakeBranch(t, "b", nil)
			res := runChain(raw)
			if res.Code != 0 || res.Output != nil {
				t.Fatalf("result %+v", res)
			}
			if ws, _ := collect.ReadWindows(state, "s1"); len(ws) != 0 {
				t.Errorf("windows %+v", ws)
			}
			if got := hookLog(t, filepath.Join(state, "telemetry", "hook.log")); !strings.Contains(got, "session-chain-check: COULD NOT CHECK") {
				t.Errorf("log %q", got)
			}
		})
	}
}

// Red when an unwritable state dir blocks or panics, or its failure is not logged.
func TestUnwritableStateDirNeverBlocks(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory modes")
	}
	state := chainState(t)
	if err := os.MkdirAll(filepath.Join(state, "telemetry"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(state, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(state, 0o700) })
	fakeBranch(t, "b", nil)
	res := runChain(`{"session_id":"s1","hook_event_name":"SessionStart","cwd":"/x"}`)
	if res.Code != 0 || res.Output != nil || res.Stderr != "" {
		t.Fatalf("result %+v", res)
	}
	if got := hookLog(t, filepath.Join(state, "telemetry", "hook.log")); !strings.Contains(got, "COULD NOT CHECK") {
		t.Errorf("log %q", got)
	}
}

// Red when a controller run writes its window or log outside RunDir.
func TestControllerRunWritesInRunDir(t *testing.T) {
	state := chainState(t)
	id := "0f8e2c1a-1b2c-4d5e-8f90-123456789abc"
	t.Setenv("LIGHTHOUSE_CONTROLLER_RUN", id)
	fakeBranch(t, "b", nil)
	runChain(`{"session_id":"` + id + `","hook_event_name":"SessionStart","cwd":"/x"}`)
	runChain(`{bad`)
	run := collect.RunDir(state, id)
	if _, err := os.Stat(filepath.Join(run, "windows.json")); err != nil {
		entries, _ := os.ReadDir(run)
		t.Errorf("no windows in run dir: %v %v", err, entries)
	}
	if got := hookLog(t, filepath.Join(run, "telemetry-hook.log")); !strings.Contains(got, "COULD NOT CHECK") {
		t.Errorf("run log %q", got)
	}
	if _, err := os.Stat(filepath.Join(state, "telemetry")); err == nil {
		t.Errorf("telemetry dir written outside run dir")
	}
	entries, _ := os.ReadDir(state)
	for _, e := range entries {
		if !e.IsDir() || e.Name() != filepath.Base(filepath.Dir(run)) {
			t.Errorf("unexpected %s in state dir", e.Name())
		}
	}
}

// Red when a failing git (detached HEAD, no git) drops the window or blocks.
func TestDetachedHeadEmptyBranch(t *testing.T) {
	for name, br := range map[string]struct {
		branch string
		err    error
	}{
		"detached": {"", nil},
		"no git":   {"", os.ErrNotExist},
	} {
		t.Run(name, func(t *testing.T) {
			state := chainState(t)
			fakeBranch(t, br.branch, br.err)
			res := runChain(`{"session_id":"s1","hook_event_name":"SessionStart","cwd":"/x"}`)
			if res.Code != 0 {
				t.Fatalf("result %+v", res)
			}
			ws, _ := collect.ReadWindows(state, "s1")
			if len(ws) != 1 || ws[0].Branch != "" {
				t.Errorf("windows %+v", ws)
			}
		})
	}
}
