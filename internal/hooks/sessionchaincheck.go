package hooks

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hook"
	"github.com/CorneeldH/lighthouse/internal/telemetry/chainparts"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
)

func init() { hook.Register("session-chain-check", SessionChain) }

// gitBranch returns the current branch of the checkout at cwd, empty on a detached HEAD.
// Tests replace it.
var gitBranch = func(ctx context.Context, cwd string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", cwd, "branch", "--show-current").Output()
	return strings.TrimSpace(string(out)), err
}

type chainPayload struct {
	SessionID string `json:"session_id"`
	Event     string `json:"hook_event_name"`
	Cwd       string `json:"cwd"`
	ToolInput struct {
		Skill string `json:"skill"`
	} `json:"tool_input"`
}

// SessionChain is the SessionStart and PreToolUse(Skill) hook that marks the start of a session
// and every chain skill (see chainparts) with its branch in the window file of the session.
// Only ids and names are kept. It never blocks: a failure is one `COULD NOT CHECK` line in
// <state>/telemetry/hook.log, in a controller run in telemetry-hook.log in collect.RunDir, where
// the window file goes too.
func SessionChain(ctx context.Context, _ string, _ string, p hook.Payload) hook.Result {
	in, parseErr := parseChainPayload(p)
	controllerRun := os.Getenv("LIGHTHOUSE_CONTROLLER_RUN")
	if in.SessionID == "" {
		// The controller run id is the session id: a payload that cannot be read still has a run dir.
		in.SessionID = controllerRun
	}
	state, err := collect.StateDir(os.Getenv)
	if err != nil {
		// No state dir: there is nowhere to write the window, and nowhere to log either.
		return hook.Result{}
	}
	logPath := filepath.Join(state, "telemetry", "hook.log")
	appendWindow := collect.AppendWindow
	if controllerRun != "" {
		logPath = filepath.Join(collect.RunDir(state, in.SessionID), "telemetry-hook.log")
		appendWindow = collect.AppendRunWindow
	}
	logf := func(msg string) { appendHookLog(logPath, "session-chain-check", msg) }

	w, reason := chainWindow(in, parseErr)
	if reason != "" {
		logf(reason)
		return hook.Result{}
	}
	if w.Event == "" {
		return hook.Result{}
	}
	branch, err := gitBranch(ctx, in.Cwd)
	if err != nil && !errors.Is(err, context.Canceled) {
		// The window is still worth writing: without branch it is a window without a link.
		logf("branch: " + err.Error())
	}
	w.Branch = branch
	if err := appendWindow(state, in.SessionID, w); err != nil {
		logf("window: " + err.Error())
	}
	return hook.Result{}
}

// parseChainPayload reads the payload; a session id that is not in Raw falls back to p.SessionID.
func parseChainPayload(p hook.Payload) (chainPayload, error) {
	var in chainPayload
	err := json.Unmarshal(p.Raw, &in)
	if in.SessionID == "" {
		in.SessionID = p.SessionID
	}
	return in, err
}

// chainWindow decides what the payload marks. A non-empty reason is a COULD NOT CHECK; a window
// without Event means a skill without chain part: nothing to write.
func chainWindow(in chainPayload, parseErr error) (w collect.Window, reason string) {
	switch {
	case in.SessionID == "" && parseErr == nil:
		return w, "payload: no session_id"
	case parseErr != nil:
		return w, "payload: " + parseErr.Error()
	case in.Cwd == "":
		return w, "payload: no cwd"
	}
	w.At = time.Now().UTC()
	switch in.Event {
	case "SessionStart":
		w.Event = collect.WindowSessionStart
	case "PreToolUse":
		if in.ToolInput.Skill == "" {
			return w, "payload: no tool_input.skill"
		}
		if _, ok := chainparts.ForSkill(in.ToolInput.Skill); ok {
			w.Event, w.Skill = collect.WindowSkill, in.ToolInput.Skill
		}
	default:
		return w, "payload: unknown hook_event_name " + in.Event
	}
	return w, ""
}
