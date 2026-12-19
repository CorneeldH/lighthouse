package workplace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
)

// Place gives the Workplace of a node and a profile. Node "" is self.
type Place func(node, profile string) Workplace

// Outcome is what Launch made of a start.
type Outcome int

// The outcomes of Launch.
const (
	// Accepted: the forge started an agent and the run holds its session key.
	Accepted Outcome = iota
	// Uncertain: an agent may be running; the run stays open without a session.
	Uncertain
	// NotAccepted: no agent started and the run is closed as start_failed.
	NotAccepted
)

// Launch starts the agent of a claimed run (after runs.Take). It never spawns
// twice: an uncertain spawn leaves the row open: AdoptSessions finds
// its session, and Decide settles it.
//
// With Uncertain the error is diagnostic only (the cause of the doubt): the row
// stays open and the caller must never spawn again. With NotAccepted the string
// is the reason the run was closed with; it is empty for the other outcomes.
func Launch(ctx context.Context, db *sql.DB, w Workplace, runID int64, branch string, l LaunchSpec, now time.Time) (Outcome, string, error) {
	ws, err := w.Prepare(ctx, branch)
	// A resume continues the session that made the own work: it runs on that HEAD (#356). An
	// investigation run (AcceptOwnWork) looks at that work in a session of its own (#546).
	var own *OwnWorkError
	if (l.Mode == "resume" || l.AcceptOwnWork) && errors.As(err, &own) {
		ws, err = own.Workspace, nil
	}
	if err != nil {
		reason := "prepare: " + err.Error()
		return NotAccepted, reason, releaseFailed(ctx, db, runID, reason, now)
	}
	if err := runs.SetWorkplace(ctx, db, runID, ws.ID, branch); err != nil {
		// Nothing was spawned, and a row without workspace_id would never close.
		cause := fmt.Errorf("record workplace of run %d: %w", runID, err)
		reason := "record workplace: " + err.Error()
		return NotAccepted, reason, errors.Join(cause, releaseFailed(ctx, db, runID, reason, now))
	}
	s, err := w.Spawn(ctx, ws, l)
	switch {
	case errors.Is(err, ErrNotAccepted):
		return NotAccepted, err.Error(), releaseFailed(ctx, db, runID, err.Error(), now)
	case err != nil:
		// ErrUncertain, or any other failure: an agent may be running.
		return Uncertain, "", fmt.Errorf("spawn run %d: %w", runID, err)
	}
	if err := runs.SetSession(ctx, db, runID, s.Key); err != nil {
		return Accepted, "", fmt.Errorf("record session of run %d: %w", runID, err)
	}
	return Accepted, "", nil
}

func releaseFailed(ctx context.Context, db *sql.DB, runID int64, reason string, now time.Time) error {
	if err := runs.Release(ctx, db, runID, runs.StartFailed, reason, now); err != nil {
		return fmt.Errorf("release run %d: %w", runID, err)
	}
	return nil
}

// AdoptSessions records the session key of each open run of repo that has a
// workspace but no key yet (an uncertain start), when its session shows up in
// the workplace. It never closes, stops or discards a run: what to do with a
// session that does not show up is Decide's. A run it cannot look up keeps no
// key; the errors are joined and the other runs are still looked up.
func AdoptSessions(ctx context.Context, db *sql.DB, place Place, repo string) error {
	open, err := runs.Open(ctx, db, repo)
	if err != nil {
		return err
	}
	var errs []error
	for _, run := range open {
		if run.WorkspaceID == "" || run.WorkplaceSession != "" {
			continue
		}
		sessions, err := place(run.Node, run.Profile).Sessions(ctx, run.WorkspaceID)
		if err != nil {
			errs = append(errs, fmt.Errorf("sessions of run %d: %w", run.ID, err))
			continue
		}
		taken, err := ownKeys(ctx, db, repo, run.Issue, run.Schedule)
		if err != nil {
			errs = append(errs, fmt.Errorf("session keys of run %d: %w", run.ID, err))
			continue
		}
		key, ok := findSession(sessions, run.SessionID, taken)
		if !ok {
			continue
		}
		if err := runs.SetSession(ctx, db, run.ID, key); err != nil {
			errs = append(errs, fmt.Errorf("record session of run %d: %w", run.ID, err))
		}
	}
	return errors.Join(errs...)
}

// findSession looks up the session of an uncertain start by its session_id. A
// session of a run that already holds its key (taken.Has) is skipped: a resume
// run shares the session_id of the earlier run, whose forge session may still
// be listed.
func findSession(sessions []Session, sessionID string, taken Own) (key string, ok bool) {
	for _, s := range sessions {
		if s.SessionID == sessionID && !taken.Has(s) {
			return s.Key, true
		}
	}
	return "", false
}

// ownKeys is runs.SessionKeys of the issue, or of the schedule when schedule is set.
func ownKeys(ctx context.Context, db *sql.DB, repo string, issue int, schedule string) (map[string]string, error) {
	if schedule != "" {
		return runs.ScheduleSessionKeys(ctx, db, repo, schedule)
	}
	return runs.SessionKeys(ctx, db, repo, issue)
}

// hasOpenRun reports whether an open run of c.Repo uses the workspace of c (same node and
// workspace id) or, for the workspace of an issue, is a run of that issue. The workspace of a
// scheduled run is held only by a run on it: every attempt has a branch and workspace of its own.
func hasOpenRun(ctx context.Context, db *sql.DB, c Candidate) (bool, error) {
	open, err := runs.Open(ctx, db, c.Repo)
	if err != nil {
		return false, err
	}
	for _, r := range open {
		if r.Node == c.Node && r.WorkspaceID == c.Workspace.ID {
			return true, nil
		}
		if c.Schedule == "" && r.Schedule == "" && r.Issue == c.Issue {
			return true, nil
		}
	}
	return false, nil
}

// Candidate is a workspace that may be removed. InController and MergedHead
// come from the board and the PR.
type Candidate struct {
	Repo  string
	Issue int // 0 for the workspace of a scheduled run
	// Schedule names the schedule of a scheduled run's workspace; "" for an issue. Such a
	// workspace is removed with RemoveOptions.Force, without the git checks: nothing in it must
	// be kept (spec #121 §4).
	Schedule string
	// Node is the node of the workspace; "" is self. On a node Cleanup measures git through the
	// GitMeter of the workplace.
	Node         string
	InController bool
	MergedHead   string
	Workspace    Workspace
}

// Cleanup removes the workspace of a candidate when nothing is lost by it. A
// workspace it must keep, or cannot measure, is recorded as a leftover; it is
// never removed on an unmeasurable check. A running run is never touched.
//
// The order: in the controller or an open run of the issue or on the workspace
// (nothing), a workspace on a node whose workplace has no GitMeter (keep), the workspace path (looked up when the candidate has none), the
// sessions (a workspace forge no longer knows counts as removed), a live foreign
// session (keep), an open run again (nothing), stop the own sessions, dirty,
// unpushed, an open run again (nothing), remove. The workspace of a scheduled run skips dirty and
// unpushed, and goes with RemoveOptions.Force.
func Cleanup(ctx context.Context, db *sql.DB, w Workplace, run Runner, c Candidate, now time.Time) (removed bool, err error) {
	if c.Workspace.ID == "" {
		return false, errors.New("cleanup: candidate has no workspace id")
	}
	if c.InController {
		return false, nil
	}
	if running, err := hasOpenRun(ctx, db, c); err != nil || running {
		return false, err
	}
	k := &cleaner{ctx: ctx, db: db, w: w, run: run, c: c, now: now}
	// On a node git runs there, through the GitMeter of the workplace; on self on this host.
	if _, ok := w.(GitMeter); !ok && c.Node != "" {
		return k.keep("not measurable: node " + c.Node + ": no git measurement")
	}
	if st := k.resolvePath(); st.stop {
		return st.removed, st.err
	}
	sessions, own, st := k.inspectSessions()
	if st.stop {
		return st.removed, st.err
	}
	ids, st := k.ownSessionIDs(sessions, own)
	if st.stop {
		return st.removed, st.err
	}
	// lighthouse run takes no tick.lock: a run claimed since the first check would count its
	// agent as own here, and Stop would end it.
	if st := k.recheckOpenRun(); st.stop {
		return st.removed, st.err
	}
	if len(ids) > 0 {
		if err := w.Stop(ctx, k.c.Workspace.ID, ids); err != nil {
			return k.keep("not measurable: stop: " + err.Error())
		}
	}

	force := k.c.Schedule != ""
	orphan, st := k.measureGit(force)
	if st.stop {
		return st.removed, st.err
	}
	// Again for a run claimed during the git checks. A run that Prepare already found but has
	// not claimed yet is not seen here.
	if st := k.recheckOpenRun(); st.stop {
		return st.removed, st.err
	}
	return k.remove(force, orphan)
}

// cleaner is the state of one Cleanup: the candidate, whose workspace path may be looked up on
// the way, and what its steps need.
type cleaner struct {
	ctx context.Context
	db  *sql.DB
	w   Workplace
	run Runner
	c   Candidate
	now time.Time
}

// cleanStep is the outcome of a step of Cleanup: when stop is set, Cleanup returns removed and err.
type cleanStep struct {
	stop    bool
	removed bool
	err     error
}

// end is the step that ends Cleanup with removed and err.
func end(removed bool, err error) cleanStep {
	return cleanStep{stop: true, removed: removed, err: err}
}

// keep records the workspace as a leftover with reason and no recovery; Cleanup removed nothing.
func (k *cleaner) keep(reason string) (bool, error) {
	return k.keepWith(reason, "")
}

// keepWith records the workspace as a leftover with reason and recovery, the step that resolves
// it by hand; Cleanup removed nothing.
func (k *cleaner) keepWith(reason, recovery string) (bool, error) {
	c := k.c
	l := Leftover{Repo: c.Repo, Issue: c.Issue, Schedule: c.Schedule, Node: c.Node, WorkspaceID: c.Workspace.ID,
		Path: c.Workspace.Path, Reason: reason, Recovery: recovery}
	return false, RecordLeftover(k.ctx, k.db, l, k.now)
}

// keepStep is keep as a step that ends Cleanup.
func (k *cleaner) keepStep(reason string) cleanStep {
	return end(k.keep(reason))
}

// recoverMerge is the recovery of a workspace whose only dirt is an unfinished merge.
func recoverMerge(path string) string {
	return "git -C " + path + " merge --abort"
}

// recoverDirty is the recovery of a workspace with uncommitted changes.
func recoverDirty(path string) string {
	return "git -C " + path + " status, then commit and push or discard the changes"
}

// gone handles a workspace forge no longer knows: removed, as after a 404 on Remove.
func (k *cleaner) gone() (bool, error) {
	if err := k.w.Discard(k.ctx, k.c.Workspace.ID); err != nil {
		return k.keep("not measurable: discard: " + err.Error())
	}
	if err := ClearLeftover(k.ctx, k.db, k.c.Repo, k.c.Node, k.c.Workspace.ID); err != nil {
		return true, err
	}
	return true, nil
}

// resolvePath looks the workspace path up when the candidate has none, and refuses a path that is
// not absolute.
func (k *cleaner) resolvePath() cleanStep {
	if k.c.Workspace.Path == "" {
		ws, err := k.w.Lookup(k.ctx, k.c.Workspace.ID)
		if errors.Is(err, ErrGone) {
			return end(k.gone())
		}
		if err != nil {
			return k.keepStep("not measurable: lookup: " + err.Error())
		}
		k.c.Workspace.Path = ws.Path
	}
	// git -C "" or a relative path would measure the working directory instead.
	if !filepath.IsAbs(k.c.Workspace.Path) {
		return k.keepStep("not measurable: no workspace path")
	}
	return cleanStep{}
}

// inspectSessions reads the sessions of the workspace and the own session keys, and keeps the
// workspace when a foreign session is live.
func (k *cleaner) inspectSessions() ([]Session, Own, cleanStep) {
	c := k.c
	sessions, err := k.w.Sessions(k.ctx, c.Workspace.ID)
	if errors.Is(err, ErrGone) {
		return nil, nil, end(k.gone())
	}
	if err != nil {
		return nil, nil, k.keepStep("not measurable: sessions: " + err.Error())
	}
	keys, err := ownKeys(k.ctx, k.db, c.Repo, c.Issue, c.Schedule)
	if err != nil {
		return nil, nil, k.keepStep("not measurable: session keys: " + err.Error())
	}
	own := Own(keys)
	if s, ok := ForeignLive(sessions, own); ok {
		return nil, nil, k.keepStep("foreign session " + s.Key)
	}
	return sessions, own, cleanStep{}
}

// ownSessionIDs collects the session ids Stop must end. Stop ends the whole systemd unit of the
// worktree, so it runs only after ForeignLive found no foreign session there. It runs before the
// git checks: an own agent that still works cannot commit after them.
func (k *cleaner) ownSessionIDs(sessions []Session, own Own) ([]string, cleanStep) {
	var ids []string
	for _, s := range sessions {
		if !own.Has(s) {
			continue
		}
		if s.SessionID == "" {
			if s.Stand() == Done {
				continue
			}
			// Stop finds the agent by session id; without one it cannot be stopped.
			return nil, k.keepStep("not measurable: own session " + s.Key + " has no session id")
		}
		ids = append(ids, s.SessionID)
	}
	return ids, cleanStep{}
}

// recheckOpenRun ends Cleanup, with nothing removed, when an open run holds the workspace now.
func (k *cleaner) recheckOpenRun() cleanStep {
	if running, err := hasOpenRun(k.ctx, k.db, k.c); err != nil {
		return k.keepStep("not measurable: open runs: " + err.Error())
	} else if running {
		return end(false, nil)
	}
	return cleanStep{}
}

// measureGit runs the git checks of a workspace that is not forced, and reports whether the
// workspace is an orphan: a missing worktree directory, which has nothing to measure.
func (k *cleaner) measureGit(force bool) (orphan bool, st cleanStep) {
	c := k.c
	if !force && c.Node == "" {
		if WorktreeMissing(c.Workspace.Path) {
			orphan = true
			if reason := orphanKeepReason(k.ctx, k.w, c); reason != "" {
				return orphan, k.keepStep(reason)
			}
		}
	}
	if force || orphan {
		return orphan, cleanStep{}
	}
	git := gitOf(k.w, k.run, c)
	dirty, err := git.Dirty(k.ctx, c.Workspace.ID)
	if err != nil {
		return orphan, k.keepStep("not measurable: " + err.Error())
	}
	if st := k.dirtyStep(dirty); st.stop {
		return orphan, st
	}
	unpushed, err := git.Unpushed(k.ctx, c.Workspace.ID, c.MergedHead)
	if err != nil {
		return orphan, k.keepStep("not measurable: " + err.Error())
	}
	if unpushed {
		return orphan, k.keepStep("unpushed commits")
	}
	return orphan, cleanStep{}
}

// dirtyStep decides on a workspace that may be dirty. Dirt that only an unfinished merge of a
// commit on origin brings in costs nothing once HEAD is in the merged PR: the merge is aborted,
// and a worktree that is clean then goes on to the next step. Anything else keeps the
// workspace, with a recovery; a git error keeps it as not measurable. On a node git runs
// elsewhere, so the merge is not measured there.
func (k *cleaner) dirtyStep(dirty bool) cleanStep {
	path := k.c.Workspace.Path
	keepDirty := func() cleanStep { return end(k.keepWith("uncommitted changes", recoverDirty(path))) }
	if !dirty {
		return cleanStep{}
	}
	if k.c.Node != "" {
		return keepDirty()
	}
	verdict, err := k.judgeMerge(path)
	if err != nil {
		return k.keepStep("not measurable: " + err.Error())
	}
	switch verdict {
	case mergeKeepDirty:
		return keepDirty()
	case mergeKeepUnfinished:
		return end(k.keepWith("unfinished merge", recoverMerge(path)))
	}
	if st := k.abortMerge(path); st.stop {
		return st
	}
	still, err := Dirty(k.ctx, k.run, path)
	if err != nil {
		return k.keepStep("not measurable: " + err.Error())
	}
	if still {
		return keepDirty()
	}
	return cleanStep{}
}

// abortMerge aborts the unfinished merge at path. A run claimed since the last open-run check
// may be working in that merge, so the open runs are read once more right before.
func (k *cleaner) abortMerge(path string) cleanStep {
	if st := k.recheckOpenRun(); st.stop {
		return st
	}
	if _, err := runGit(k.ctx, k.run, "-C", path, "merge", "--abort"); err != nil {
		return k.keepStep("not measurable: merge --abort: " + err.Error())
	}
	return cleanStep{}
}

// mergeVerdict is what judgeMerge decides about a dirty worktree.
type mergeVerdict int

const (
	mergeKeepDirty      mergeVerdict = iota // dirt of its own, or no merge at all
	mergeKeepUnfinished                     // only a merge, but HEAD is not in a merged PR
	mergeAbort                              // only a merge, and aborting it loses nothing
)

// judgeMerge measures the unfinished merge of the dirty worktree at path. A git error is an
// error, never a verdict.
func (k *cleaner) judgeMerge(path string) (mergeVerdict, error) {
	mergeHead, err := MergeHead(k.ctx, k.run, path)
	if err != nil || mergeHead == "" {
		return mergeKeepDirty, err
	}
	// Before anything else measures or changes the merge: is it the merge of this worktree?
	if err := requireToplevel(k.ctx, k.run, path); err != nil {
		return mergeKeepDirty, err
	}
	free, err := k.mergeCostsNothing(path, mergeHead)
	if err != nil || !free {
		return mergeKeepDirty, err
	}
	if k.c.MergedHead == "" {
		return mergeKeepUnfinished, nil
	}
	merged, err := inMergedPR(k.ctx, k.run, path, k.c.MergedHead)
	if err != nil {
		return mergeKeepDirty, err
	}
	if !merged {
		return mergeKeepUnfinished, nil
	}
	return mergeAbort, nil
}

// mergeCostsNothing reports whether the merge has the one head mergeHead, everything dirty
// comes from it and mergeHead is on origin, so aborting the merge loses nothing.
func (k *cleaner) mergeCostsNothing(path, mergeHead string) (bool, error) {
	octopus, err := octopusMerge(k.ctx, k.run, path)
	if err != nil || octopus {
		return false, err
	}
	only, err := MergeOnlyDirt(k.ctx, k.run, path, mergeHead)
	if err != nil || !only {
		return false, err
	}
	return OnOrigin(k.ctx, k.run, path, mergeHead)
}

// remove removes the workspace and clears its leftover.
func (k *cleaner) remove(force, orphan bool) (bool, error) {
	c := k.c
	if err := k.w.Remove(k.ctx, c.Workspace.ID, RemoveOptions{Force: force, Orphan: orphan}); err != nil {
		if errors.Is(err, ErrDirty) && force {
			return k.keep("forced remove refused: " + err.Error())
		}
		if errors.Is(err, ErrDirty) {
			return k.keepWith("forge refused: dirty worktree (409)", recoverDirty(c.Workspace.Path))
		}
		if _, kerr := k.keep("not measurable: remove: " + err.Error()); kerr != nil {
			return false, kerr
		}
		return false, fmt.Errorf("remove workspace %s: %w", c.Workspace.ID, err)
	}
	if err := ClearLeftover(k.ctx, k.db, c.Repo, c.Node, c.Workspace.ID); err != nil {
		return true, err
	}
	return true, nil
}

// gitOf is how Cleanup measures git for c: on a node the GitMeter of w (Cleanup checked it has
// one), on self Dirty and Unpushed with run on the path of the workspace. Every kenn-forge adapter
// is a GitMeter, but on self it is ErrNotMeasurable, so the node decides, not the type.
func gitOf(w Workplace, run Runner, c Candidate) GitMeter {
	if g, ok := w.(GitMeter); ok && c.Node != "" {
		return g
	}
	return localGit{run: run, path: c.Workspace.Path}
}

// localGit is the GitMeter of self: git on this host, on the path the workspace has once Cleanup
// looked it up.
type localGit struct {
	run  Runner
	path string
}

func (l localGit) Dirty(ctx context.Context, _ string) (bool, error) {
	return Dirty(ctx, l.run, l.path)
}

func (l localGit) Unpushed(ctx context.Context, _, mergedHead string) (bool, error) {
	return Unpushed(ctx, l.run, l.path, mergedHead)
}

func (l localGit) Stand(ctx context.Context, _ string) (GitStand, error) {
	return ReadGitStand(ctx, l.run, l.path)
}

// orphanKeepReason is why a workspace whose worktree directory is gone must stay, or "" when
// nothing is lost by removing it: its PR merged, or its branch is nowhere (not in the clone, not
// on origin). A missing directory has nothing uncommitted, and git cannot measure it anyway.
func orphanKeepReason(ctx context.Context, w Workplace, c Candidate) string {
	if c.MergedHead != "" {
		return ""
	}
	oc, ok := w.(OrphanChecker)
	if !ok {
		return "not measurable: worktree directory is gone and the workplace cannot check the branch"
	}
	branch := strings.TrimPrefix(c.Workspace.Branch, "refs/heads/")
	if branch == "" {
		return "not measurable: worktree directory is gone and the workspace has no branch"
	}
	nowhere, err := oc.BranchNowhere(ctx, c.Workspace.ID, branch)
	if err != nil {
		return "not measurable: branch of the missing worktree: " + err.Error()
	}
	if !nowhere {
		return "worktree directory is gone, but branch " + branch + " still exists"
	}
	return ""
}

// WorktreeMissing reports whether path is certainly not there; any other stat error is "there".
// An exported variable only so tests in other packages, whose workspaces live at made-up paths,
// can decide which paths exist; production code never sets it.
var WorktreeMissing = func(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist)
}
