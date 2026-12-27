// Package boardstart is `lighthouse board-start`: it moves a picked-up issue from board status
// `To do` or `On hold` to `In progress`, and with `--reopen` a reopened issue from `Done` back.
//
// Called by start-issue right after the worktree step, and by close-issue when it reopens an
// issue. Whoever deliberately picks up a parked issue lifts the parking. `Controller` stays put
// because the controller selects on it and runs start-issue itself; `In progress` and `Done`
// stay put as well.
//
// The default mode never fails hard: exit 0 and exactly one line starting with `board: `, so
// that picking up an issue does not block on it; a token or forge error is `board: skipped
// (<error>)`. Mode `--reopen <nr>` is fail-closed: any other start status, an issue off the
// board, an error or a read-back status other than `In progress` gives one line
// `board: ERROR — <cause>` and exit 1. Without a board both modes print
// `board: skipped — no [forge.board] configured` and exit 0; a broken config prints
// `board: ERROR — ConfigError: <cause>` and exits 2.
//
// Both modes run the block gate (issuestate.MayMoveTo) before they set `In progress`: an issue
// with an active blocker keeps its status and gets one line `board: #<nr> stays <at status>
// (waits on #<x>)`, exit 0, also with `--reopen`. The blockers come from the board read, with
// the exception of #1004 only for a lone blocker at `Controller`: board-start reads no run
// database, so the open-run branch does not apply. A failed board read lets the default mode
// through and fails `--reopen`.
//
// It talks to the board through forge.Forge (IssueItem, BoardItems, SetStatus), on GitHub and
// GitLab alike.
package boardstart

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/procrun"
)

const (
	skipped      = "board: skipped — no [forge.board] configured"
	usage        = "board: usage: lighthouse board-start <nr>"
	reopenUsage  = "board: usage: lighthouse board-start --reopen <nr>"
	inProgress   = "In progress"
	statusDone   = "Done"
	noStatusText = "without status"
)

// Env is what Run needs from the outside: the config loader, which decides whether there is a
// board at all, and the opener of the repo's forge, called only when there is one.
type Env struct {
	Config func() (*config.Config, error)
	Forge  func(ctx context.Context) (forge.Forge, error)
	// BlockedLabel is the name of the blocked_issue label of the repo ("" when unknown): a
	// Controller item that carries it is parked, and board-start may pick it up.
	BlockedLabel string
}

// LoadConfig reads lighthouse.toml: LIGHTHOUSE_TOML, else the one in the repo root.
func LoadConfig() (*config.Config, error) {
	path, err := config.Path()
	if err != nil {
		return nil, err
	}
	return config.Load(path)
}

// hasBoard reports whether the config has a [forge.board], or runs in label mode (forge.status =
// "labels"), where the status label plays the board. labels is true for the latter. Any error of
// the loader is a config error, and so is a board without forge.repo.
func hasBoard(env Env) (board, labels bool, err error) {
	cfg, err := env.Config()
	if err != nil {
		return false, false, &procrun.ConfigError{Msg: err.Error()}
	}
	labels = cfg.StatusMode == config.StatusModeLabels
	if cfg.Board == nil && !labels {
		return false, false, nil
	}
	if cfg.Repo == "" {
		what := "[forge.board]"
		if labels {
			what = `forge.status = "labels"`
		}
		return false, labels, &procrun.ConfigError{Msg: cfg.Path + ": " + what + " needs forge.repo"}
	}
	return true, labels, nil
}

// at is `at <status>`, or `without status` for an empty one.
func at(status string) string {
	if status == "" {
		return noStatusText
	}
	return "at " + status
}

// oneLine is the message of err on one line: board-start prints exactly one.
func oneLine(err error) string {
	return strings.ReplaceAll(err.Error(), "\n", "; ")
}

// reopen sets `Done` to `In progress` and reads it back; any deviation is exit 1 (fail-closed).
// A refusal of the block gate is no deviation: the status stays at Done, exit 0.
// In label mode the issue is open already (Done is a closed issue there): any other status label
// is replaced by `In progress`, and a closed issue is an error.
func reopen(ctx context.Context, f forge.Forge, nr int, labels bool, out io.Writer) int {
	fail := func(format string, a ...any) int {
		_, _ = fmt.Fprintf(out, "board: ERROR — "+format+"\n", a...)
		return 1
	}
	it, ok, err := f.IssueItem(ctx, nr)
	if err != nil {
		return fail("%s", oneLine(err))
	}
	if !ok {
		return fail("#%d is not on the board", nr)
	}
	if msg, done := reopenGuard(it.EffectiveStatus(), nr, labels); done {
		if msg != "" {
			return fail("%s", msg)
		}
		_, _ = fmt.Fprintf(out, "board: #%d is already In progress\n", nr)
		return 0
	}
	held, err := heldByBlocker(ctx, f, it, nr, out)
	if err != nil {
		return fail("%s", oneLine(err))
	}
	if held {
		return 0
	}
	if err := f.SetStatus(ctx, it, inProgress); err != nil {
		return fail("%s", oneLine(err))
	}
	after, err := statusAfter(ctx, f, nr)
	if err != nil {
		return fail("%s", oneLine(err))
	}
	if after != inProgress {
		return fail("#%d is at %s after the edit", nr, after)
	}
	_, _ = fmt.Fprintf(out, "board: #%d %s → In progress\n", nr, from(it, labels))
	return 0
}

// statusAfter reads the status of issue nr back after the edit: "no status" without one, and
// for an issue that is off the board.
func statusAfter(ctx context.Context, f forge.Forge, nr int) (string, error) {
	back, ok, err := f.IssueItem(ctx, nr)
	if err != nil {
		return "", err
	}
	if s := back.EffectiveStatus(); ok && s != "" {
		return s, nil
	}
	return "no status", nil
}

// reopenGuard decides whether reopen has nothing to set: done with an error message (fail-closed)
// for a status it must not touch, done without one when the issue is In progress already.
func reopenGuard(status string, nr int, labels bool) (msg string, done bool) {
	switch {
	case status == inProgress:
		return "", true
	case status == statusDone && labels:
		return fmt.Sprintf("#%d is closed, not reopened", nr), true
	case status != statusDone && !labels:
		return fmt.Sprintf("#%d is %s, not at Done", nr, at(status)), true
	}
	return "", false
}

// from is the status a reopen leaves: Done on a board, the status label (or none) in label mode.
func from(it forge.BoardItem, labels bool) string {
	if !labels {
		return statusDone
	}
	if s := it.EffectiveStatus(); s != "" {
		return s
	}
	return "no status"
}

// heldByBlocker runs the block gate on a move of it to In progress. When an active blocker keeps
// it at its status it prints the one line `board: #<nr> stays <at status> (waits on <blockers>)`
// and reports held. err is a failed board read, after which held is false.
func heldByBlocker(ctx context.Context, f forge.Forge, it forge.BoardItem, nr int, out io.Writer) (held bool, err error) {
	ok, bs, err := issuestate.MayMoveTo(ctx, f, it, inProgress)
	if err != nil || ok {
		return false, err
	}
	_, _ = fmt.Fprintf(out, "board: #%d stays %s (waits on %s)\n", nr, at(it.EffectiveStatus()), issuestate.BlockerRefs(bs, it.Repo))
	return true, nil
}

// heldOnController runs the strict block gate on a move of a parked Controller item to In
// progress: no active blocker may remain at all (the #1004 exception does not apply, since the
// blocked_issue label goes off only with the move) and a blocker read that fails holds it too.
func heldOnController(ctx context.Context, f forge.Forge, it forge.BoardItem, nr int, out io.Writer) bool {
	bs, err := issuestate.BoardBlockers(ctx, f, it)
	if err != nil {
		_, _ = fmt.Fprintf(out, "board: #%d stays %s (blockers unreadable)\n", nr, at(it.EffectiveStatus()))
		return true
	}
	active := issuestate.ActiveBlockers(bs)
	if len(active) == 0 {
		return false
	}
	_, _ = fmt.Fprintf(out, "board: #%d stays %s (waits on %s)\n", nr, at(it.EffectiveStatus()), issuestate.BlockerRefs(active, it.Repo))
	return true
}

// pickable reports whether an item at status may go to In progress: `To do` and `On hold`, and
// `Controller` when the item is parked (carries the blocked_issue label blocked) and no controller
// run is active, since a controller run keeps its issue on Controller.
func pickable(it forge.BoardItem, status, blocked string) bool {
	switch status {
	case "To do", "On hold":
		return true
	case config.ControllerStatusOption:
		return blocked != "" && slices.Contains(it.Labels, blocked) && os.Getenv("LIGHTHOUSE_CONTROLLER_RUN") == ""
	}
	return false
}

// heldBeforeMove runs the block gate for the pick-up of it. A parked Controller item gets the
// strict gate, fail-closed; To do and On hold keep the #1004 exception and let a failed board
// read through: pickUp never fails.
func heldBeforeMove(ctx context.Context, f forge.Forge, it forge.BoardItem, nr int, out io.Writer) bool {
	if it.EffectiveStatus() == config.ControllerStatusOption {
		return heldOnController(ctx, f, it, nr, out)
	}
	held, _ := heldByBlocker(ctx, f, it, nr, out)
	return held
}

// pickUp moves a pickable item to `In progress`; never a failing exit code.
func pickUp(ctx context.Context, f forge.Forge, env Env, nr int, out io.Writer) int {
	it, ok, err := f.IssueItem(ctx, nr)
	if err == nil && !ok {
		_, _ = fmt.Fprintf(out, "board: #%d is not on the board\n", nr)
		return 0
	}
	status := it.EffectiveStatus()
	if err == nil {
		if !pickable(it, status, env.BlockedLabel) {
			_, _ = fmt.Fprintf(out, "board: #%d stays %s\n", nr, at(status))
			return 0
		}
		if heldBeforeMove(ctx, f, it, nr, out) {
			return 0
		}
		err = f.SetStatus(ctx, it, inProgress)
	}
	if err != nil {
		_, _ = fmt.Fprintf(out, "board: skipped (%s)\n", oneLine(err))
		return 0
	}
	_, _ = fmt.Fprintf(out, "board: #%d %s → In progress\n", nr, status)
	return 0
}

// number is the issue number of arg, as the script read it with int(arg): ASCII digits only,
// leading zeros allowed. ok is false for anything else, and for a number past int.
func number(arg string) (int, bool) {
	if arg == "" {
		return 0, false
	}
	for _, r := range arg {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(arg)
	return n, err == nil
}

// Run executes one board-start with the raw arguments (`<nr>` or `--reopen <nr>`), writes its one
// line to out and returns the exit code.
func Run(ctx context.Context, env Env, args []string, out io.Writer) int {
	isReopen := len(args) > 0 && args[0] == "--reopen"
	var nr int
	if isReopen {
		ok := len(args) == 2
		if ok {
			nr, ok = number(args[1])
		}
		if !ok {
			_, _ = fmt.Fprintln(out, reopenUsage)
			return 1
		}
	} else {
		ok := len(args) == 1
		if ok {
			nr, ok = number(args[0])
		}
		if !ok {
			_, _ = fmt.Fprintln(out, usage)
			return 0
		}
	}
	board, labels, err := hasBoard(env)
	if err != nil {
		_, _ = fmt.Fprintf(out, "board: ERROR — %s\n", procrun.PyName(err))
		return 2
	}
	if !board {
		_, _ = fmt.Fprintln(out, skipped)
		return 0
	}
	f, err := env.Forge(ctx)
	if err != nil {
		if isReopen {
			_, _ = fmt.Fprintf(out, "board: ERROR — %s\n", oneLine(err))
			return 1
		}
		_, _ = fmt.Fprintf(out, "board: skipped (%s)\n", oneLine(err))
		return 0
	}
	if isReopen {
		return reopen(ctx, f, nr, labels, out)
	}
	return pickUp(ctx, f, env, nr, out)
}
