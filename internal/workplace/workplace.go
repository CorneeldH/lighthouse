// Package workplace is the dispatcher's view of a forge workspace: prepare one,
// start an agent in it, read its sessions, stop it and remove the workspace.
package workplace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"
)

// LocalIDPrefix starts the ID of every workspace the local adapter makes; no forge
// hands out such an ID.
const LocalIDPrefix = "local-"

// Workspace is one forge workspace.
type Workspace struct{ ID, Path, Branch string }

// Session is one agent session in a workspace.
type Session struct {
	Key, WorkspaceID, State, SessionID string
	UpdatedAt                          time.Time // zero when forge sent none or it did not parse
}

// Stand is the coarse state of a session.
type Stand int

// The stands a session can have.
const (
	Working Stand = iota
	Waiting
	Done
)

// String is the stand as the UI shows it.
func (s Stand) String() string {
	switch s {
	case Working:
		return "working"
	case Done:
		return "done"
	default:
		return "waiting"
	}
}

// Stand maps the forge state: "working" is Working, "done" is Done, anything
// else (idle, null) is Waiting.
func (s Session) Stand() Stand {
	switch s.State {
	case "working":
		return Working
	case "done":
		return Done
	default:
		return Waiting
	}
}

// LaunchSpec describes the agent a Spawn starts.
type LaunchSpec struct {
	Repo      string
	Issue     int
	SessionID string
	Mode      string // "start" or "resume"
	Profile   string
	Prompt    string
	// Native is the native lane: --model sonnet, unless Model says otherwise.
	Native bool
	// Model and Effort are --model and --effort; "" passes none. They come from the host profile.
	Model, Effort string
	// InstructionsFile is absolute; passed as --append-system-prompt-file.
	InstructionsFile string
	// MCPConfig is absolute or empty; it comes from the profile.
	MCPConfig string
	// SettingsFile is absolute or empty; passed as --settings (the OTel settings of the run).
	SettingsFile string
	// Traceparent is empty or a W3C traceparent (55 characters); it becomes TRACEPARENT in the
	// environment of the run.
	Traceparent string
	// Tools, when not empty, is the list of built-in tools the agent has available
	// (--tools). Empty means the default tool set.
	Tools []string
	// Deny are permission rules the agent may never use (--disallowedTools), such as
	// Bash(git commit:*). They are a refusal in the permission layer, not a removed tool: Bash
	// stays available for what the rules do not name.
	Deny []string
	// Allow are permission rules the agent may use without a prompt (--allowedTools), such as
	// Edit(//abs/path): the allow rule a permission decision granted this one launch (#1082). They
	// sit next to the fixed plugin cache rule and are never written to disk, so a later launch
	// without them does not inherit them.
	Allow []string
	// PermissionMode is "" (the default, same as "auto") or "bypassPermissions". Bypass comes only
	// from the permission_mode of the host profile and is never combined with Deny.
	PermissionMode string
	// AcceptOwnWork lets Launch take a workspace that holds own work, as a resume does, while the
	// run stays a fresh session (--session-id): an investigation run looks at exactly that work.
	AcceptOwnWork bool
	// Unset names environment variables the agent must not inherit, such as the forge token of
	// a scheduled run. Empty leaves the environment as it was.
	Unset []string
	// MemoryMaxGB is host.toml [dispatch] memory_max_gb: the memory limit of the run in GiB, which
	// the target applies to the unit of the agent. 0 is no limit passed: the target keeps its own.
	MemoryMaxGB int
}

// RemoveOptions tunes Remove.
type RemoveOptions struct {
	// Force removes a workspace with uncommitted or unpushed work too. Only the workspace of
	// a scheduled run without an open row is removed this way: nothing in it must be kept.
	Force bool
	// Orphan: the worktree directory of the workspace is gone, so nothing in it can be lost.
	// The forge deletes the workspace with force, and no git runs on the missing directory.
	Orphan bool
}

// Workplace is the forge side of a run.
type Workplace interface {
	Prepare(ctx context.Context, branch string) (Workspace, error)
	Spawn(ctx context.Context, ws Workspace, l LaunchSpec) (Session, error)
	Sessions(ctx context.Context, workspaceID string) ([]Session, error)
	Stop(ctx context.Context, workspaceID string, sessionIDs []string) error
	// Kill ends only the agent processes of the given sessions, never the rest of the
	// workspace: a foreign session in it runs on. A session without a process is no error.
	Kill(ctx context.Context, workspaceID string, sessionIDs []string) error
	// Remove deletes the workspace. Without o.Force a workspace with uncommitted work is
	// ErrDirty; with it, that work is thrown away.
	Remove(ctx context.Context, workspaceID string, o RemoveOptions) error
	// Lookup reads a workspace by id: its path and branch. A workspace the forge no
	// longer knows is ErrGone; one without a path is an error.
	Lookup(ctx context.Context, workspaceID string) (Workspace, error)
	// Discard forgets a launch whose agent never showed up: a target that
	// starts late must find nothing to start. Nothing left to forget is no error.
	Discard(ctx context.Context, workspaceID string) error
}

// OrphanChecker proves that a workspace whose worktree directory is gone has no branch left to
// lose: the branch of the workspace is neither in the clone nor on origin. An error, or a
// workplace without it, is "not measurable".
type OrphanChecker interface {
	BranchNowhere(ctx context.Context, workspaceID, branch string) (bool, error)
}

// The measurements of a run on another node, which on self run on this host (#327). Only the
// kenn-forge adapter has them, and only on a node (Serve set) does it answer them: on self each
// method is ErrNotMeasurable, never a clean or empty answer. A caller asks them only for a run
// whose node is not self, and measures a run on self locally as before.
type (
	// GitMeter is workplace.Dirty and workplace.Unpushed on the worktree of the workspace,
	// measured where it lives.
	GitMeter interface {
		Dirty(ctx context.Context, workspaceID string) (bool, error)
		Unpushed(ctx context.Context, workspaceID, mergedHead string) (bool, error)
		Stand(ctx context.Context, workspaceID string) (GitStand, error)
	}
	// GitStand is the count of changed files of a worktree by kind and its last commit.
	// Measured is false when git could not be asked: the zeros then mean nothing.
	GitStand struct {
		Modified, Added, Deleted, Untracked int
		LastCommit                          string
		Measured                            bool
	}
	// Relocator relocates the start command onto the worktree of the workspace. A non-nil file
	// is written into that worktree first when it is missing there (#622).
	Relocator interface {
		Relocate(ctx context.Context, workspaceID, command string, file *File) (string, error)
	}
	// UnitReader reads the process unit of the workspace's agent: whether it still runs and, when
	// it stopped, why. Only an adapter that starts the agent as a unit has it; ErrNotMeasurable
	// is "this host cannot tell", never "gone".
	UnitReader interface {
		Unit(ctx context.Context, workspaceID string) (UnitState, error)
	}
	// UnitState is what the host knows of the unit of an agent. Active is false for a unit that
	// is inactive, failed or not found: its processes are gone. Result is the systemd Result of a
	// stopped unit ("oom-kill", "exit-code", "success", ...), "" for an active unit. MemoryMax is
	// the limit of the unit in bytes, 0 for none or unknown. Shared is true for the software
	// profile: the unit runs `devcontainer exec` and claude lives in the shared devcontainer, so a
	// stopped unit alone says little and only counts together with a forge that names no running
	// session (RunState.NoSession).
	UnitState struct {
		Active    bool   `json:"active"`
		Shared    bool   `json:"shared,omitempty"`
		Result    string `json:"result,omitempty"`
		MemoryMax int64  `json:"memory_max,omitempty"`
	}
	// PermissionReader reads the raw permission note of a run; nil, nil when it has none.
	PermissionReader interface {
		Permission(ctx context.Context, sessionID string) ([]byte, error)
	}
	// PostFailedReader reads the raw post-failed note of a run and its file's modification time
	// (zero: unknown); nil, zero, nil when it has none.
	PostFailedReader interface {
		PostFailed(ctx context.Context, sessionID string) ([]byte, time.Time, error)
	}
)

// Sentinels; adapters wrap them with %w.
var (
	// ErrNotAccepted: the spawn was refused, so no agent started.
	ErrNotAccepted = errors.New("workplace: spawn not accepted")
	// ErrUncertain: the outcome is unknown (timeout, broken connection).
	ErrUncertain = errors.New("workplace: outcome uncertain")
	// ErrDirty: the workspace holds uncommitted or unpushed work.
	ErrDirty = errors.New("workplace: workspace is dirty")
	// ErrGone: the forge no longer knows the workspace (a 404).
	ErrGone = errors.New("workplace: workspace is gone")
	// ErrUnanswered: a measurement on another node failed this tick (serve unreachable, 5xx,
	// 401 or 403, or an answer that does not fit). It comes with ErrNotMeasurable, but unlike a
	// host that holds no transcript, the run is not measurable at all this tick: never silent.
	ErrUnanswered = errors.New("workplace: the node did not answer")
)

// OwnWorkError: Prepare found a workspace that holds work origin does not have, so it left
// HEAD where it was. Commits counts the commits on no origin ref without a patch-equal
// commit on origin/<branch>; Dirty is an uncommitted change, untracked files included.
type OwnWorkError struct {
	Workspace Workspace
	Commits   int
	Dirty     bool
}

func (e *OwnWorkError) Error() string {
	text := fmt.Sprintf("workspace %s: %d commits not on origin/%s", e.Workspace.ID, e.Commits, e.Workspace.Branch)
	if e.Dirty {
		text += ", uncommitted changes"
	}
	return text
}

// Runner runs one subprocess. err is non-nil only when the command could not
// run or timed out; otherwise code is the exit code and a non-zero code is no
// error.
type Runner func(ctx context.Context, timeout time.Duration, name string, args ...string) (stdout string, code int, err error)

// ExecRunner runs commands with os/exec. An error it produces carries the
// first 200 bytes of stderr. A non-zero exit is no error, so its stderr is not
// passed on: the Runner contract has no place for it.
func ExecRunner() Runner {
	return func(ctx context.Context, timeout time.Duration, name string, args ...string) (string, int, error) {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		var out bytes.Buffer
		var stderr headBuffer
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Stdout = &out
		cmd.Stderr = &stderr
		// A grandchild that outlives the kill may hold the stdout pipe open.
		cmd.WaitDelay = 2 * time.Second
		err := cmd.Run()
		if ctx.Err() != nil {
			return out.String(), -1, withStderr(ctx.Err(), stderr.String())
		}
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if exitErr.ExitCode() < 0 {
				return out.String(), -1, withStderr(fmt.Errorf("command ended without an exit code: %w", err), stderr.String())
			}
			return out.String(), exitErr.ExitCode(), nil
		}
		if err != nil {
			return out.String(), -1, withStderr(err, stderr.String())
		}
		return out.String(), 0, nil
	}
}

const stderrLimit = 200

func withStderr(err error, stderr string) error {
	if s := clip(stderr, stderrLimit); s != "" {
		return fmt.Errorf("%w (stderr: %s)", err, s)
	}
	return err
}

// headBuffer keeps the first bytes written to it and drops the rest, so a
// chatty command cannot fill memory.
type headBuffer struct{ b []byte }

func (h *headBuffer) Write(p []byte) (int, error) {
	if room := 4*stderrLimit - len(h.b); room > 0 {
		h.b = append(h.b, p[:min(room, len(p))]...)
	}
	return len(p), nil
}

func (h *headBuffer) String() string { return string(h.b) }

// clip trims s and cuts it to at most n bytes, never inside a UTF-8 character.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
