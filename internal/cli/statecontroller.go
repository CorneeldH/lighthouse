package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

const (
	statusController = "Controller"
	afterWeekOffText = "De keuze *na afloop week* is ingetrokken."
)

// newStateControllerCommand is `state controller`; reset gives the measured reset of the week
// window, zero when it is not measured.
func newStateControllerCommand(e *inboxEnv, reset func() time.Time) *cobra.Command {
	var afterWeek, withdraw bool
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON, annExit, whyParentExit),
		Use:         "controller <nr>",
		Example:     "  lighthouse state controller 123\n  lighthouse state controller 123 --after-week\n  lighthouse state controller 123 --withdraw",
		Short:       "Hand issue <nr> to the controller, now or after the usage week, or take it back to To do",
		Long: "Set the status of issue <nr> to Controller, so the tick starts it as soon as the brakes allow. " +
			"With --after-week nothing starts for it until the week window of Claude has reset; the choice goes in a marker comment. " +
			"Without the flag an earlier --after-week is taken back. --withdraw sets the status to To do and takes it back too. " +
			"Exit 1, before any write, when the issue is closed, an active blocker holds it, or the login of the token is not in [dispatch] answer_permissions.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			nr, err := strconv.Atoi(args[0])
			if err != nil || nr < 1 {
				return &exitError{code: 1, err: fmt.Errorf("%q is not an issue number; usage: %s", args[0], c.UseLine())}
			}
			if err := e.cfg(); err != nil {
				return &exitError{code: forgeExitUsage, err: err}
			}
			h := handover{nr: nr, afterWeek: afterWeek, status: statusController, out: c.OutOrStdout()}
			if withdraw {
				h.status = issuestate.ToDo
			}
			if afterWeek {
				// A reset in the past is a stale cache from just before it: not known.
				if at := reset(); at.After(time.Now()) {
					h.reset = at
				}
			}
			if err := h.run(c.Context(), e); err != nil {
				code := 1
				var te *forge.TokenError
				if errors.As(err, &te) {
					code = 2
				}
				return &exitError{code: code, err: err}
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&afterWeek, "after-week", false, "start nothing until the week window of Claude has reset")
	cmd.Flags().BoolVar(&withdraw, "withdraw", false, "take the issue back: status To do")
	cmd.MarkFlagsMutuallyExclusive("after-week", "withdraw")
	return cmd
}

// handover is one call of `state controller`.
type handover struct {
	nr        int
	status    string
	afterWeek bool
	reset     time.Time
	out       io.Writer
}

// run checks everything first, then writes. The choice to wait is posted before the move to
// Controller and taken back after a move, so no tick in between starts an issue that must wait.
func (h handover) run(ctx context.Context, e *inboxEnv) error {
	f, err := e.act.State.Forge(ctx)
	if err != nil {
		return err
	}
	item, onBoard, err := h.check(ctx, e, f)
	if err != nil {
		return err
	}
	waiting := false
	if !h.afterWeek { // a new choice replaces an earlier one by itself
		if waiting, err = h.waiting(ctx, e, f); err != nil {
			return err
		}
	}
	if h.afterWeek {
		if _, err := f.CreateComment(ctx, h.nr, waitdate.RenderAfterWeek(h.reset)+"\n\n"+afterWeekText(h.reset)); err != nil {
			return err
		}
	}
	if !onBoard {
		if item, err = f.AddToBoard(ctx, h.nr); err != nil {
			return err
		}
	}
	if err := f.SetStatus(ctx, item, h.status); err != nil {
		return err
	}
	if waiting {
		if _, err := f.CreateComment(ctx, h.nr, waitdate.RenderAfterWeekOff()+"\n\n"+afterWeekOffText); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(h.out, "controller: #%d %s%s\n", h.nr, h.status, h.suffix())
	return err
}

// check refuses a login the tick does not trust, a closed issue and a move past an active blocker.
func (h handover) check(ctx context.Context, e *inboxEnv, f forge.Forge) (item forge.BoardItem, onBoard bool, err error) {
	login, err := e.act.Login(ctx)
	if err != nil {
		return item, false, err
	}
	ok, err := e.act.Trusted(ctx, login)
	if err != nil {
		return item, false, err
	}
	if !ok {
		return item, false, fmt.Errorf("token login %s is not trusted ([dispatch] answer_permissions)", login)
	}
	issue, err := f.Issue(ctx, h.nr)
	if err != nil {
		return item, false, err
	}
	if issue.State != "open" {
		return item, false, fmt.Errorf("#%d is %s", h.nr, issue.State)
	}
	if item, onBoard, err = f.IssueItem(ctx, h.nr); err != nil {
		return item, onBoard, err
	}
	var blockers []forge.Blocker
	if onBoard {
		ok, blockers, err = issuestate.MayMoveTo(ctx, f, item, h.status)
	} else {
		ok, blockers, err = h.mayMoveOffBoard(ctx, f)
	}
	if err != nil {
		return item, onBoard, err
	}
	if !ok {
		return item, onBoard, fmt.Errorf("#%d stays put: blocked by %s", h.nr, issuestate.BlockerRefs(blockers, item.Repo))
	}
	return item, onBoard, nil
}

// mayMoveOffBoard is issuestate.MayMoveTo for an issue without a board item: its blockers come
// from the issue, their status from the board.
func (h handover) mayMoveOffBoard(ctx context.Context, f forge.Forge) (ok bool, blockers []forge.Blocker, err error) {
	if !issuestate.GatedStatus(h.status) {
		return true, nil, nil
	}
	bs, err := f.BlockedBy(ctx, h.nr)
	if err != nil || len(bs) == 0 {
		return err == nil, nil, err
	}
	items, err := f.BoardItems(ctx)
	if err != nil {
		return false, nil, err
	}
	ok, blockers = issuestate.MayActivate(issuestate.NewBlockerStatus(items).Blockers(bs), issuestate.SoleActiveIn("", nil))
	return ok, blockers, nil
}

// waiting reports whether a trusted choice to wait stands on the issue.
func (h handover) waiting(ctx context.Context, e *inboxEnv, f forge.Forge) (bool, error) {
	all, err := f.Comments(ctx, h.nr)
	if err != nil {
		return false, err
	}
	var trusted []protocol.Comment
	for _, c := range all {
		ok, err := e.act.Trusted(ctx, c.Author)
		if err != nil {
			return false, err
		}
		if ok {
			trusted = append(trusted, c)
		}
	}
	_, ok := waitdate.CurrentAfterWeek(trusted)
	return ok, nil
}

func (h handover) suffix() string {
	switch {
	case !h.afterWeek:
		return ""
	case h.reset.IsZero():
		return ", after the week (reset not measured yet)"
	}
	return ", after the week reset at " + h.reset.Local().Format("2006-01-02 15:04 MST")
}

// afterWeekText is the Dutch line under the marker.
func afterWeekText(reset time.Time) string {
	if reset.IsZero() {
		return "Start pas na afloop van deze gebruiksweek; het resetmoment is nog niet gemeten."
	}
	return "Start pas na afloop van deze gebruiksweek: " + reset.Local().Format("2006-01-02 15:04 MST") + "."
}

// measuredWeekReset measures the week window on this host; zero when that fails.
func measuredWeekReset() time.Time {
	meter, err := tickEnv{Getenv: os.Getenv, HostToml: hostconfig.Path()}.meter()
	if err != nil {
		return time.Time{}
	}
	state, ok := meter.Measure()
	if !ok {
		return time.Time{}
	}
	return weekReset(state)
}
