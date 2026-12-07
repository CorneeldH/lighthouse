package workplace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
)

// SweepInput is what Sweep needs of one repo besides the database and the workplace.
type SweepInput struct {
	Repo string
	// InController reports whether the controller still holds the issue: board Status
	// Controller or On hold, or To do while the issue is parked by the tick
	// (dispatch.InController).
	InController func(issue int) bool
	// MergedHead is the head SHA of the last merged PR of branch, or "" when none.
	MergedHead func(ctx context.Context, branch string) (string, error)
}

// Sweep runs Cleanup for every workspace of in.Repo that runs.Workspaces returns. removed
// lists the workspaces it removed, in the order of runs.Workspaces, as a Leftover without
// Path or Reason. err joins the errors of the candidates; one candidate's error never stops
// the others.
//
// A workspace of an issue the controller still holds, or that has an open run, is left
// alone and loses its leftover record. The workspace of a scheduled run is held only by an open
// run on it; without one it is removed forcibly (Candidate.Schedule). A removed workspace is
// marked in the runs, so a later sweep no longer asks the forge about it.
func Sweep(ctx context.Context, db *sql.DB, place Place, run Runner, in SweepInput, now time.Time) (removed []Leftover, err error) {
	refs, err := runs.Workspaces(ctx, db, in.Repo)
	if err != nil {
		return nil, err
	}
	open, err := runs.Open(ctx, db, in.Repo)
	if err != nil {
		return nil, err
	}
	// running holds the issues with an open run. A scheduled ref skips it: a scheduled run holds
	// only its own workspace, which Cleanup checks.
	running := map[int]bool{}
	for _, r := range open {
		running[r.Issue] = true
	}
	var errs []error
	for _, ref := range refs {
		l, gone, refErrs := sweepRef(ctx, db, place, run, in, running, ref, now)
		errs = append(errs, refErrs...)
		if gone {
			removed = append(removed, l)
		}
	}
	return removed, errors.Join(errs...)
}

// sweepRef is the part of Sweep for one workspace: its errors, in order, and, when the workspace
// is gone, the Leftover that names it.
func sweepRef(ctx context.Context, db *sql.DB, place Place, run Runner, in SweepInput, running map[int]bool, ref runs.WorkspaceRef, now time.Time) (l Leftover, gone bool, errs []error) {
	fail := func(err error) {
		errs = append(errs, fmt.Errorf("workspace %s of %s: %w", ref.WorkspaceID, owner(ref.Issue, ref.Schedule), err))
	}
	if ref.Schedule == "" && (in.InController(ref.Issue) || running[ref.Issue]) {
		if err := ClearLeftover(ctx, db, in.Repo, ref.Node, ref.WorkspaceID); err != nil {
			fail(err)
		}
		return Leftover{}, false, errs
	}
	// A scheduled workspace goes forcibly: no merged head is needed.
	var head string
	if ref.Branch != "" && ref.Schedule == "" {
		h, err := in.MergedHead(ctx, ref.Branch)
		if err != nil {
			l := Leftover{Repo: in.Repo, Issue: ref.Issue, Node: ref.Node, WorkspaceID: ref.WorkspaceID, Reason: "not measurable: merged PR: " + err.Error()}
			if err := RecordLeftover(ctx, db, l, now); err != nil {
				fail(err)
			}
			return Leftover{}, false, errs
		}
		head = h
	}
	c := Candidate{
		Repo: in.Repo, Issue: ref.Issue, Schedule: ref.Schedule, Node: ref.Node, MergedHead: head,
		Workspace: Workspace{ID: ref.WorkspaceID, Branch: ref.Branch},
	}
	gone, err := Cleanup(ctx, db, place(ref.Node, ref.Profile), run, c, now)
	if err != nil {
		fail(err)
	}
	if !gone {
		return Leftover{}, false, errs
	}
	// Also after an error: clearing the record can fail once the workspace is gone.
	if err := runs.MarkWorkspaceRemoved(ctx, db, in.Repo, ref.Node, ref.WorkspaceID, now); err != nil {
		fail(err)
	}
	return Leftover{Repo: in.Repo, Issue: ref.Issue, Schedule: ref.Schedule, Node: ref.Node, WorkspaceID: ref.WorkspaceID}, true, errs
}

// owner names the issue or the schedule of a workspace in an error: "#7" or "scheduled:nightly".
func owner(issue int, schedule string) string {
	if schedule != "" {
		return "scheduled:" + schedule
	}
	return fmt.Sprintf("#%d", issue)
}
