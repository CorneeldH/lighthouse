package workplace

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/testpath"
)

var lcNow = time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)

const lcRepo = "o/r"

// fakeWP is a scriptable Workplace that records its calls.
type fakeWP struct {
	prepareErr, spawnErr, sessionsErr, stopErr, removeErr, discardErr error
	spawned                                                           Session
	sessions                                                          []Session
	spawns, stops, removes                                            int
	stopped                                                           []string
	removed                                                           []string
	forced                                                            []string // the removed ids with RemoveOptions.Force
	discarded                                                         []string
	// lookupPath and lookupErr answer Lookup; looked lists the ids it was asked for.
	lookupPath string
	lookupErr  error
	looked     []string
}

func (f *fakeWP) Lookup(_ context.Context, id string) (Workspace, error) {
	f.looked = append(f.looked, id)
	if f.lookupErr != nil {
		return Workspace{}, f.lookupErr
	}
	return Workspace{ID: id, Path: f.lookupPath, Branch: "forge-branch"}, nil
}

func (f *fakeWP) Prepare(_ context.Context, branch string) (Workspace, error) {
	if f.prepareErr != nil {
		return Workspace{}, f.prepareErr
	}
	return Workspace{ID: "w1", Path: testpath.Abs("p", "w1"), Branch: branch}, nil
}

func (f *fakeWP) Spawn(_ context.Context, _ Workspace, _ LaunchSpec) (Session, error) {
	f.spawns++
	return f.spawned, f.spawnErr
}

func (f *fakeWP) Sessions(_ context.Context, _ string) ([]Session, error) {
	return f.sessions, f.sessionsErr
}

func (f *fakeWP) Stop(_ context.Context, id string, sessionIDs []string) error {
	f.stops++
	f.stopped = append(f.stopped, id+":"+strings.Join(sessionIDs, ","))
	return f.stopErr
}

// Kill is no part of the lifecycle: Cleanup stops through Stop, after ForeignLive.
func (f *fakeWP) Kill(context.Context, string, []string) error {
	return errors.New("unexpected Kill")
}

func (f *fakeWP) Remove(_ context.Context, id string, o RemoveOptions) error {
	f.removes++
	f.removed = append(f.removed, id)
	if o.Force {
		f.forced = append(f.forced, id)
	}
	return f.removeErr
}

func (f *fakeWP) Discard(_ context.Context, id string) error {
	f.discarded = append(f.discarded, id)
	return f.discardErr
}

func takeRun(t *testing.T, db *sql.DB, issue int, started time.Time) (runs.Run, string) {
	t.Helper()
	sid := fmt.Sprintf("sid-%d", issue)
	r, err := runs.Take(context.Background(), db, runs.Claim{
		Repo: lcRepo, Issue: issue, SessionID: sid, Mode: "start", Trigger: "handoff",
		TriggerKey: fmt.Sprintf("start:%d", issue), Now: started,
	})
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	return r, sid
}

type runRow struct{ outcome, reason, session, workspace string }

func rowOf(t *testing.T, db *sql.DB, id int64) runRow {
	t.Helper()
	var r runRow
	err := db.QueryRow(`SELECT coalesce(outcome,''), coalesce(reason,''), workplace_session, workspace_id
		FROM runs WHERE id = ?`, id).Scan(&r.outcome, &r.reason, &r.session, &r.workspace)
	if err != nil {
		t.Fatalf("read run: %v", err)
	}
	return r
}

func TestLaunchNotAcceptedReleasesStartFailed(t *testing.T) {
	db := openLeftoverDB(t)
	run, _ := takeRun(t, db, 7, lcNow)
	w := &fakeWP{spawnErr: fmt.Errorf("forge said 422: %w", ErrNotAccepted)}
	out, reason, err := Launch(context.Background(), db, w, run.ID, "issue-7", LaunchSpec{}, lcNow)
	if err != nil || out != NotAccepted {
		t.Fatalf("Launch = %v, %v; want NotAccepted, nil", out, err)
	}
	got := rowOf(t, db, run.ID)
	if got.outcome != "start_failed" || !strings.Contains(got.reason, "422") || got.session != "" {
		t.Errorf("row = %+v", got)
	}
	if reason != got.reason || !strings.Contains(reason, "forge said 422") {
		t.Errorf("reason = %q, want the reason of the row %q", reason, got.reason)
	}
	if w.spawns != 1 {
		t.Errorf("spawns = %d, want 1", w.spawns)
	}
}

func TestLaunchUncertainKeepsRowOpen(t *testing.T) {
	db := openLeftoverDB(t)
	run, _ := takeRun(t, db, 7, lcNow)
	w := &fakeWP{spawnErr: fmt.Errorf("timeout: %w", ErrUncertain)}
	out, reason, err := Launch(context.Background(), db, w, run.ID, "issue-7", LaunchSpec{}, lcNow)
	if !errors.Is(err, ErrUncertain) || !strings.Contains(err.Error(), "timeout") || out != Uncertain {
		t.Fatalf("Launch = %v, %v; want Uncertain, error wrapping ErrUncertain with its text", out, err)
	}
	if reason != "" {
		t.Errorf("reason = %q, want none: the run stays open", reason)
	}
	if got := rowOf(t, db, run.ID); got.outcome != "" || got.session != "" || got.workspace != "w1" {
		t.Errorf("row = %+v", got)
	}
	if w.spawns != 1 {
		t.Errorf("spawns = %d, want 1", w.spawns)
	}
}

func TestLaunchOtherSpawnErrorIsUncertain(t *testing.T) {
	db := openLeftoverDB(t)
	run, _ := takeRun(t, db, 7, lcNow)
	w := &fakeWP{spawnErr: errors.New("boom")}
	out, reason, err := Launch(context.Background(), db, w, run.ID, "issue-7", LaunchSpec{}, lcNow)
	if err == nil || !strings.Contains(err.Error(), "boom") || out != Uncertain {
		t.Fatalf("Launch = %v, %v; want Uncertain, error with cause boom", out, err)
	}
	if reason != "" {
		t.Errorf("reason = %q, want none: the run stays open", reason)
	}
	if got := rowOf(t, db, run.ID); got.outcome != "" {
		t.Errorf("row closed: %+v", got)
	}
}

func TestLaunchAcceptedSetsSession(t *testing.T) {
	db := openLeftoverDB(t)
	run, _ := takeRun(t, db, 7, lcNow)
	w := &fakeWP{spawned: Session{Key: "k1"}}
	out, reason, err := Launch(context.Background(), db, w, run.ID, "issue-7", LaunchSpec{}, lcNow)
	if err != nil || out != Accepted {
		t.Fatalf("Launch = %v, %v; want Accepted, nil", out, err)
	}
	if reason != "" {
		t.Errorf("reason = %q, want none", reason)
	}
	if got := rowOf(t, db, run.ID); got != (runRow{session: "k1", workspace: "w1"}) {
		t.Errorf("row = %+v", got)
	}
}

func TestLaunchSetWorkplaceFailsReleasesStartFailed(t *testing.T) {
	db := openLeftoverDB(t)
	run, _ := takeRun(t, db, 7, lcNow)
	if _, err := db.Exec(`CREATE TRIGGER no_workspace BEFORE UPDATE OF workspace_id ON runs
		BEGIN SELECT RAISE(ABORT, 'disk says no'); END`); err != nil {
		t.Fatal(err)
	}
	w := &fakeWP{}
	out, reason, err := Launch(context.Background(), db, w, run.ID, "issue-7", LaunchSpec{}, lcNow)
	if out != NotAccepted || err == nil || !strings.Contains(err.Error(), "disk says no") {
		t.Fatalf("Launch = %v, %v; want NotAccepted, error with the cause", out, err)
	}
	got := rowOf(t, db, run.ID)
	if got.outcome != "start_failed" || !strings.HasPrefix(got.reason, "record workplace: ") {
		t.Errorf("row = %+v", got)
	}
	if reason != got.reason {
		t.Errorf("reason = %q, want the reason of the row %q", reason, got.reason)
	}
	if w.spawns != 0 {
		t.Errorf("spawns = %d, want 0", w.spawns)
	}
}

func TestLaunchPrepareFails(t *testing.T) {
	db := openLeftoverDB(t)
	run, _ := takeRun(t, db, 7, lcNow)
	w := &fakeWP{prepareErr: errors.New("no branch")}
	out, reason, err := Launch(context.Background(), db, w, run.ID, "issue-7", LaunchSpec{}, lcNow)
	if err != nil || out != NotAccepted {
		t.Fatalf("Launch = %v, %v; want NotAccepted, nil", out, err)
	}
	got := rowOf(t, db, run.ID)
	if got.outcome != "start_failed" || got.reason != "prepare: no branch" {
		t.Errorf("row = %+v", got)
	}
	if reason != got.reason || !strings.HasPrefix(reason, "prepare: ") {
		t.Errorf("reason = %q, want the reason of the row %q", reason, got.reason)
	}
	if w.spawns != 0 {
		t.Errorf("spawns = %d, want 0", w.spawns)
	}
}

// Own work fails the launch of a start, but a resume runs in the workspace the OwnWorkError
// names: its session made that work (#356).
func TestLaunchOwnWorkOnlyResumes(t *testing.T) {
	own := &OwnWorkError{Workspace: Workspace{ID: "w9", Path: "/w9", Branch: "issue-7"}, Commits: 2}
	for mode, want := range map[string]Outcome{"start": NotAccepted, "resume": Accepted} {
		db := openLeftoverDB(t)
		run, _ := takeRun(t, db, 7, lcNow)
		w := &fakeWP{prepareErr: own, spawned: Session{Key: "k1"}}
		out, _, err := Launch(context.Background(), db, w, run.ID, "issue-7", LaunchSpec{Mode: mode}, lcNow)
		if err != nil || out != want {
			t.Errorf("%s: Launch = %v, %v; want %v, nil", mode, out, err, want)
		}
		if mode == "resume" {
			if got := rowOf(t, db, run.ID); got.workspace != "w9" || w.spawns != 1 {
				t.Errorf("resume: row = %+v, spawns = %d; want workspace w9, one spawn", got, w.spawns)
			}
		}
	}
}

// openRunWithWorkspace takes a run and records its workspace, as Launch would.
func openRunWithWorkspace(t *testing.T, db *sql.DB, issue int, started time.Time, session string) (runs.Run, string) {
	t.Helper()
	run, sid := takeRun(t, db, issue, started)
	ctx := context.Background()
	if err := runs.SetWorkplace(ctx, db, run.ID, "w1", "issue-7"); err != nil {
		t.Fatal(err)
	}
	if session != "" {
		if err := runs.SetSession(ctx, db, run.ID, session); err != nil {
			t.Fatal(err)
		}
	}
	return run, sid
}

func TestAdoptSessionsRecordsKey(t *testing.T) {
	db := openLeftoverDB(t)
	run, sid := openRunWithWorkspace(t, db, 7, lcNow.Add(-time.Minute), "")
	w := &fakeWP{sessions: []Session{{Key: "other", SessionID: "x"}, {Key: "k9", SessionID: sid}}}
	if err := AdoptSessions(context.Background(), db, only(w), lcRepo); err != nil {
		t.Fatal(err)
	}
	if got := rowOf(t, db, run.ID); got.outcome != "" || got.session != "k9" {
		t.Errorf("row = %+v, want open with k9", got)
	}
}

// A session that never showed up is Decide's to settle: AdoptSessions never closes, stops or
// discards, however old the run.
func TestAdoptSessionsNotFoundLeavesRow(t *testing.T) {
	db := openLeftoverDB(t)
	run, _ := openRunWithWorkspace(t, db, 7, lcNow.Add(-9*time.Hour), "")
	w := &fakeWP{sessions: []Session{{Key: "other", SessionID: "x"}}}
	if err := AdoptSessions(context.Background(), db, only(w), lcRepo); err != nil {
		t.Fatal(err)
	}
	if got := rowOf(t, db, run.ID); got != (runRow{workspace: "w1"}) {
		t.Errorf("row = %+v, want open without a session", got)
	}
	if w.stops != 0 || len(w.discarded) != 0 {
		t.Errorf("stops %d, discarded %v; want none", w.stops, w.discarded)
	}
}

func TestAdoptSessionsSessionsFailsLeavesRow(t *testing.T) {
	db := openLeftoverDB(t)
	run, _ := openRunWithWorkspace(t, db, 7, lcNow.Add(-time.Hour), "")
	w := &fakeWP{sessionsErr: errors.New("forge down")}
	err := AdoptSessions(context.Background(), db, only(w), lcRepo)
	if err == nil || !strings.Contains(err.Error(), "forge down") {
		t.Fatalf("AdoptSessions = %v, want the sessions error", err)
	}
	if got := rowOf(t, db, run.ID); got != (runRow{workspace: "w1"}) {
		t.Errorf("row = %+v", got)
	}
}

// A run that holds its key, or has no workspace yet, is not looked up: a failing Sessions
// proves it.
func TestAdoptSessionsSkipsSettledAndUnplacedRows(t *testing.T) {
	db := openLeftoverDB(t)
	held, sid := openRunWithWorkspace(t, db, 7, lcNow.Add(-time.Hour), "k1")
	unplaced, _ := takeRun(t, db, 8, lcNow.Add(-time.Hour))
	w := &fakeWP{sessions: []Session{{Key: "k2", SessionID: sid}}, sessionsErr: errors.New("unexpected Sessions")}
	if err := AdoptSessions(context.Background(), db, only(w), lcRepo); err != nil {
		t.Fatalf("AdoptSessions = %v, want no lookup", err)
	}
	if got := rowOf(t, db, held.ID); got.session != "k1" {
		t.Errorf("held row = %+v, want k1 kept", got)
	}
	if got := rowOf(t, db, unplaced.ID); got != (runRow{}) {
		t.Errorf("unplaced row = %+v", got)
	}
}

// sessionsByWorkspace answers Sessions per workspace id; a workspace in fail gets an error.
type sessionsByWorkspace struct {
	fakeWP
	per  map[string][]Session
	fail string
}

func (f *sessionsByWorkspace) Sessions(_ context.Context, id string) ([]Session, error) {
	if id == f.fail {
		return nil, errors.New("sessions of " + id + " failed")
	}
	return f.per[id], nil
}

func TestAdoptSessionsOneFailureDoesNotBlockTheNext(t *testing.T) {
	db := openLeftoverDB(t)
	ctx := context.Background()
	first, _ := takeRun(t, db, 7, lcNow.Add(-time.Hour))
	second, sid := takeRun(t, db, 8, lcNow.Add(-time.Hour))
	for id, ws := range map[int64]string{first.ID: "w1", second.ID: "w2"} {
		if err := runs.SetWorkplace(ctx, db, id, ws, "issue"); err != nil {
			t.Fatal(err)
		}
	}
	w := &sessionsByWorkspace{per: map[string][]Session{"w2": {{Key: "k2", SessionID: sid}}}, fail: "w1"}
	err := AdoptSessions(ctx, db, only(w), lcRepo)
	if err == nil || !strings.Contains(err.Error(), "sessions of w1 failed") {
		t.Fatalf("AdoptSessions = %v, want the error of w1", err)
	}
	if got := rowOf(t, db, second.ID); got.session != "k2" {
		t.Errorf("second row = %+v, want k2 despite the failure of the first", got)
	}
}

// gitRunner answers the git calls of Dirty and Unpushed.
func gitRunner(status, head string, ahead string) Runner {
	return func(_ context.Context, _ time.Duration, name string, args ...string) (string, int, error) {
		if name != "git" {
			return "", -1, fmt.Errorf("unexpected command %s", name)
		}
		joined := strings.Join(args, " ")
		switch {
		case strings.HasSuffix(joined, "status --porcelain"):
			return status, 0, nil
		case strings.HasSuffix(joined, "rev-parse -q --verify MERGE_HEAD"):
			return "", 1, nil
		case strings.HasSuffix(joined, "rev-parse HEAD"):
			return head + "\n", 0, nil
		case strings.Contains(joined, "rev-list --count"):
			return ahead + "\n", 0, nil
		}
		return "", -1, fmt.Errorf("unexpected git %s", joined)
	}
}

func cleanRunner() Runner { return gitRunner("", "abc", "0") }

func cand(issue int) Candidate {
	return Candidate{Repo: lcRepo, Issue: issue, Workspace: Workspace{ID: "w1", Path: testpath.Abs("p", "w1"), Branch: "issue-7"}}
}

func leftoverReasons(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	ls, err := Leftovers(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, l := range ls {
		out[l.WorkspaceID] = l.Reason
	}
	return out
}

func TestCleanupRemovesClean(t *testing.T) {
	db := openLeftoverDB(t)
	run, sid := takeRun(t, db, 7, lcNow.Add(-time.Hour))
	if err := runs.SetSession(context.Background(), db, run.ID, "k1"); err != nil {
		t.Fatal(err)
	}
	if err := runs.Release(context.Background(), db, run.ID, runs.Done, "", lcNow); err != nil {
		t.Fatal(err)
	}
	if err := RecordLeftover(context.Background(), db, Leftover{Repo: lcRepo, Issue: 7, WorkspaceID: "w1", Reason: "old"}, lcNow); err != nil {
		t.Fatal(err)
	}
	w := &fakeWP{sessions: []Session{{Key: "k1", SessionID: sid, State: "idle"}, {Key: "k2", SessionID: "foreign", State: "done"}}}
	removed, err := Cleanup(context.Background(), db, w, cleanRunner(), cand(7), lcNow)
	if err != nil || !removed {
		t.Fatalf("Cleanup = %v, %v", removed, err)
	}
	if want := []string{"w1:" + sid}; !reflect.DeepEqual(w.stopped, want) {
		t.Errorf("stopped = %v, want %v", w.stopped, want)
	}
	if !reflect.DeepEqual(w.removed, []string{"w1"}) {
		t.Errorf("removed = %v", w.removed)
	}
	if got := leftoverReasons(t, db); len(got) != 0 {
		t.Errorf("leftovers = %v", got)
	}
}

// A candidate without a path gets it from Lookup; git measures that path, and the leftover has it.
func TestCleanupLooksUpPath(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{lookupPath: testpath.Abs("p", "looked")}
	var paths []string
	run := func(ctx context.Context, d time.Duration, name string, args ...string) (string, int, error) {
		for i, a := range args {
			if a == "-C" {
				paths = append(paths, args[i+1])
			}
		}
		return gitRunner(" M x.go", "abc", "0")(ctx, d, name, args...)
	}
	c := cand(7)
	c.Workspace.Path = ""
	removed, err := Cleanup(context.Background(), db, w, run, c, lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d", removed, err, w.removes)
	}
	// status, then the MERGE_HEAD check of the dirty step.
	looked := testpath.Abs("p", "looked")
	if !reflect.DeepEqual(w.looked, []string{"w1"}) || !reflect.DeepEqual(paths, []string{looked, looked}) {
		t.Errorf("looked = %v, git paths = %v; want [w1], [%s %s]", w.looked, paths, looked, looked)
	}
	ls, err := Leftovers(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	if len(ls) != 1 || ls[0].Path != testpath.Abs("p", "looked") || ls[0].Reason != "uncommitted changes" {
		t.Errorf("leftovers = %+v, want one with path %s and uncommitted changes", ls, testpath.Abs("p", "looked"))
	}
}

func TestCleanupLooksUpPathAndRemoves(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{lookupPath: testpath.Abs("p", "looked")}
	c := cand(7)
	c.Workspace.Path = ""
	removed, err := Cleanup(context.Background(), db, w, cleanRunner(), c, lcNow)
	if err != nil || !removed || !reflect.DeepEqual(w.removed, []string{"w1"}) {
		t.Fatalf("Cleanup = %v, %v, removed %v", removed, err, w.removed)
	}
}

// A candidate with a path is not looked up.
func TestCleanupKnownPathNoLookup(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{lookupErr: errors.New("unexpected Lookup")}
	removed, err := Cleanup(context.Background(), db, w, cleanRunner(), cand(7), lcNow)
	if err != nil || !removed || len(w.looked) != 0 {
		t.Fatalf("Cleanup = %v, %v, looked %v", removed, err, w.looked)
	}
}

func TestCleanupLookupGone(t *testing.T) {
	db := openLeftoverDB(t)
	if err := RecordLeftover(context.Background(), db, Leftover{Repo: lcRepo, Issue: 7, WorkspaceID: "w1", Reason: "old"}, lcNow); err != nil {
		t.Fatal(err)
	}
	w := &fakeWP{lookupErr: fmt.Errorf("404: %w", ErrGone), sessionsErr: errors.New("unexpected Sessions")}
	c := cand(7)
	c.Workspace.Path = ""
	removed, err := Cleanup(context.Background(), db, w, noRunner(t), c, lcNow)
	if err != nil || !removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d", removed, err, w.removes)
	}
	if !reflect.DeepEqual(w.discarded, []string{"w1"}) {
		t.Errorf("discarded = %v, want [w1]", w.discarded)
	}
	if got := leftoverReasons(t, db); len(got) != 0 {
		t.Errorf("leftovers = %v", got)
	}
}

func TestCleanupLookupFails(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{lookupErr: errors.New("forge down"), sessionsErr: errors.New("unexpected Sessions")}
	c := cand(7)
	c.Workspace.Path = ""
	removed, err := Cleanup(context.Background(), db, w, noRunner(t), c, lcNow)
	if err != nil || removed || w.removes != 0 || len(w.discarded) != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d, discarded %v", removed, err, w.removes, w.discarded)
	}
	if got := leftoverReasons(t, db)["w1"]; got != "not measurable: lookup: forge down" {
		t.Errorf("reason = %q", got)
	}
}

// lighthouse run takes no tick.lock: a run claimed while Cleanup measures, of the issue or on
// the same workspace, keeps the workspace.
func TestCleanupRunClaimedDuringChecks(t *testing.T) {
	for _, tc := range []struct {
		name  string
		issue int
	}{{"same issue", 7}, {"other issue on the workspace", 8}} {
		t.Run(tc.name, func(t *testing.T) {
			db := openLeftoverDB(t)
			w := &fakeWP{}
			clean := cleanRunner()
			run := func(ctx context.Context, d time.Duration, name string, args ...string) (string, int, error) {
				if strings.Contains(strings.Join(args, " "), "rev-list") {
					r, _ := takeRun(t, db, tc.issue, lcNow)
					if err := runs.SetWorkplace(ctx, db, r.ID, "w1", "issue-7"); err != nil {
						t.Fatal(err)
					}
				}
				return clean(ctx, d, name, args...)
			}
			removed, err := Cleanup(context.Background(), db, w, run, cand(7), lcNow)
			if err != nil || removed || w.removes != 0 {
				t.Fatalf("Cleanup = %v, %v, removes %d; want the workspace kept", removed, err, w.removes)
			}
		})
	}
}

// claimOnSessions claims a run of issue 7 on w1 while Sessions is read, as lighthouse run can
// between Cleanup's first open-run check and Stop, and lists that run's working session.
type claimOnSessions struct {
	fakeWP
	t  *testing.T
	db *sql.DB
}

func (f *claimOnSessions) Sessions(ctx context.Context, id string) ([]Session, error) {
	r, sid := takeRun(f.t, f.db, 7, lcNow)
	if err := runs.SetWorkplace(ctx, f.db, r.ID, id, "issue-7"); err != nil {
		f.t.Fatal(err)
	}
	if err := runs.SetSession(ctx, f.db, r.ID, "k-new"); err != nil {
		f.t.Fatal(err)
	}
	return []Session{{Key: "k-new", WorkspaceID: id, SessionID: sid, State: "working"}}, nil
}

// A run claimed after the first open-run check is never stopped.
func TestCleanupRunClaimedBeforeStop(t *testing.T) {
	db := openLeftoverDB(t)
	w := &claimOnSessions{t: t, db: db}
	removed, err := Cleanup(context.Background(), db, w, noRunner(t), cand(7), lcNow)
	if err != nil || removed || w.stops != 0 || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d, removes %d; want the run untouched", removed, err, w.stops, w.removes)
	}
}

func TestCleanupInControllerUntouched(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{}
	c := cand(7)
	c.InController = true
	removed, err := Cleanup(context.Background(), db, w, cleanRunner(), c, lcNow)
	if err != nil || removed || w.stops != 0 || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d removes %d", removed, err, w.stops, w.removes)
	}
	if got := leftoverReasons(t, db); len(got) != 0 {
		t.Errorf("leftovers = %v", got)
	}
}

func TestCleanupOpenRunUntouched(t *testing.T) {
	db := openLeftoverDB(t)
	takeRun(t, db, 7, lcNow)
	w := &fakeWP{}
	removed, err := Cleanup(context.Background(), db, w, cleanRunner(), cand(7), lcNow)
	if err != nil || removed || w.stops != 0 || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d removes %d", removed, err, w.stops, w.removes)
	}
}

func TestCleanupStaleForeignSessionStays(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{sessions: []Session{{Key: "kf", SessionID: "foreign", State: "idle", UpdatedAt: lcNow.Add(-72 * time.Hour)}}}
	removed, err := Cleanup(context.Background(), db, w, cleanRunner(), cand(7), lcNow)
	if err != nil || removed || w.removes != 0 || w.stops != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d removes %d", removed, err, w.stops, w.removes)
	}
	if got := leftoverReasons(t, db)["w1"]; got != "foreign session kf" {
		t.Errorf("reason = %q", got)
	}
}

// Own sessions are stopped before the git checks, so an own agent cannot
// commit after them; a dirty workspace is stopped and still stays.
func TestCleanupDirtyStays(t *testing.T) {
	db := openLeftoverDB(t)
	sid := closedOwnRun(t, db, "k1")
	w := &fakeWP{sessions: []Session{{Key: "k1", SessionID: sid, State: "working"}}}
	removed, err := Cleanup(context.Background(), db, w, gitRunner(" M a.txt\n", "abc", "0"), cand(7), lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v", removed, err)
	}
	if want := []string{"w1:" + sid}; !reflect.DeepEqual(w.stopped, want) {
		t.Errorf("stopped = %v, want %v", w.stopped, want)
	}
	if got := leftoverReasons(t, db)["w1"]; got != "uncommitted changes" {
		t.Errorf("reason = %q", got)
	}
}

func TestCleanupUnpushedStays(t *testing.T) {
	db := openLeftoverDB(t)
	sid := closedOwnRun(t, db, "k1")
	w := &fakeWP{sessions: []Session{{Key: "k1", SessionID: sid, State: "idle"}}}
	removed, err := Cleanup(context.Background(), db, w, gitRunner("", "abc", "2"), cand(7), lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v", removed, err)
	}
	if want := []string{"w1:" + sid}; !reflect.DeepEqual(w.stopped, want) {
		t.Errorf("stopped = %v, want %v", w.stopped, want)
	}
	if got := leftoverReasons(t, db)["w1"]; got != "unpushed commits" {
		t.Errorf("reason = %q", got)
	}
}

func TestCleanupMergedHeadRemoves(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{}
	c := cand(7)
	c.MergedHead = "abc"
	removed, err := Cleanup(context.Background(), db, w, gitRunner("", "abc", "5"), c, lcNow)
	if err != nil || !removed || w.removes != 1 {
		t.Fatalf("Cleanup = %v, %v, removes %d", removed, err, w.removes)
	}
}

func TestCleanupGitErrorStays(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{}
	broken := func(context.Context, time.Duration, string, ...string) (string, int, error) {
		return "", 128, nil
	}
	removed, err := Cleanup(context.Background(), db, w, broken, cand(7), lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v", removed, err)
	}
	if got := leftoverReasons(t, db)["w1"]; !strings.HasPrefix(got, "not measurable: ") {
		t.Errorf("reason = %q", got)
	}
}

func TestCleanupUnpushedErrorStays(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{}
	run := func(_ context.Context, _ time.Duration, _ string, args ...string) (string, int, error) {
		if strings.Contains(strings.Join(args, " "), "rev-list") {
			return "", 128, nil
		}
		return "", 0, nil
	}
	removed, err := Cleanup(context.Background(), db, w, run, cand(7), lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d", removed, err, w.removes)
	}
	if got := leftoverReasons(t, db)["w1"]; !strings.HasPrefix(got, "not measurable: ") || !strings.Contains(got, "128") {
		t.Errorf("reason = %q", got)
	}
}

func TestCleanupSessionsErrorStays(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{sessionsErr: errors.New("down")}
	removed, err := Cleanup(context.Background(), db, w, cleanRunner(), cand(7), lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v", removed, err)
	}
	if got := leftoverReasons(t, db)["w1"]; !strings.HasPrefix(got, "not measurable: ") {
		t.Errorf("reason = %q", got)
	}
}

func TestCleanupStopFailsStays(t *testing.T) {
	db := openLeftoverDB(t)
	run, sid := takeRun(t, db, 7, lcNow.Add(-time.Hour))
	if err := runs.SetSession(context.Background(), db, run.ID, "k1"); err != nil {
		t.Fatal(err)
	}
	if err := runs.Release(context.Background(), db, run.ID, runs.Done, "", lcNow); err != nil {
		t.Fatal(err)
	}
	w := &fakeWP{sessions: []Session{{Key: "k1", SessionID: sid, State: "idle"}}, stopErr: errors.New("nope")}
	// Stop comes before the git checks: after a failed stop git never runs.
	removed, err := Cleanup(context.Background(), db, w, noRunner(t), cand(7), lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v", removed, err)
	}
	if got := leftoverReasons(t, db)["w1"]; got != "not measurable: stop: nope" {
		t.Errorf("reason = %q", got)
	}
}

func TestCleanupNoOwnSessionsSkipsStop(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{sessions: []Session{{Key: "k2", SessionID: "foreign", State: "done"}}}
	removed, err := Cleanup(context.Background(), db, w, cleanRunner(), cand(7), lcNow)
	if err != nil || !removed || w.stops != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d", removed, err, w.stops)
	}
}

func TestCleanup409Stays(t *testing.T) {
	db := openLeftoverDB(t)
	ctx := context.Background()
	cases := []struct {
		ws     string
		runner Runner
		wp     *fakeWP
		want   string
	}{
		{"wa", gitRunner(" M x\n", "abc", "0"), &fakeWP{}, "uncommitted changes"},
		{"wb", gitRunner("", "abc", "3"), &fakeWP{}, "unpushed commits"},
		{"wc", cleanRunner(), &fakeWP{removeErr: fmt.Errorf("409: %w", ErrDirty)}, "forge refused: dirty worktree (409)"},
	}
	for i, c := range cases {
		cd := cand(100 + i)
		cd.Workspace.ID = c.ws
		removed, err := Cleanup(ctx, db, c.wp, c.runner, cd, lcNow)
		if err != nil || removed {
			t.Fatalf("%s: Cleanup = %v, %v", c.ws, removed, err)
		}
	}
	want := map[string]string{"wa": "uncommitted changes", "wb": "unpushed commits", "wc": "forge refused: dirty worktree (409)"}
	if got := leftoverReasons(t, db); !reflect.DeepEqual(got, want) {
		t.Errorf("leftovers = %v, want %v", got, want)
	}
	wantRecovery := "git -C " + testpath.Abs("p", "w1") + " status, then commit and push or discard the changes"
	if got := leftoverOf(t, db, "wc").Recovery; got != wantRecovery {
		t.Errorf("409 recovery = %q, want %q", got, wantRecovery)
	}
	if got := leftoverOf(t, db, "wb").Recovery; got != "" {
		t.Errorf("unpushed recovery = %q, want none", got)
	}
}

func TestCleanupRemoveOtherErrorStays(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{removeErr: errors.New("500")}
	removed, err := Cleanup(context.Background(), db, w, cleanRunner(), cand(7), lcNow)
	if err == nil || removed {
		t.Fatalf("Cleanup = %v, %v", removed, err)
	}
	if got := leftoverReasons(t, db)["w1"]; got != "not measurable: remove: 500" {
		t.Errorf("reason = %q", got)
	}
}

// resumeRows writes the history of a resume: a start row of issue 7 closed
// with key k1, then a resume row with the same session_id. It returns that
// session_id and the resume row.
func resumeRows(t *testing.T, db *sql.DB, resumeStarted time.Time) (string, runs.Run) {
	t.Helper()
	ctx := context.Background()
	const sid = "sid-shared"
	start, err := runs.Take(ctx, db, runs.Claim{Repo: lcRepo, Issue: 7, SessionID: sid, Mode: "start",
		Trigger: "handoff", TriggerKey: "start:7", Now: lcNow.Add(-3 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if err := runs.SetWorkplace(ctx, db, start.ID, "w1", "issue-7"); err != nil {
		t.Fatal(err)
	}
	if err := runs.SetSession(ctx, db, start.ID, "k1"); err != nil {
		t.Fatal(err)
	}
	if err := runs.Release(ctx, db, start.ID, runs.Handoff, "", lcNow.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	resume, err := runs.Take(ctx, db, runs.Claim{Repo: lcRepo, Issue: 7, SessionID: sid, Mode: "resume",
		Trigger: "answer", TriggerKey: "answer:7", Now: resumeStarted})
	if err != nil {
		t.Fatal(err)
	}
	if err := runs.SetWorkplace(ctx, db, resume.ID, "w1", "issue-7"); err != nil {
		t.Fatal(err)
	}
	return sid, resume
}

func TestResumeStartFailedLateAgentIsForeign(t *testing.T) {
	db := openLeftoverDB(t)
	ctx := context.Background()
	sid, resume := resumeRows(t, db, lcNow.Add(-time.Hour))
	if err := runs.Release(ctx, db, resume.ID, runs.StartFailed, "forge 503", lcNow.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	late := Session{Key: "k2", SessionID: sid, State: "working", UpdatedAt: lcNow}
	ownKeys, err := runs.SessionKeys(ctx, db, lcRepo, 7)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := Busy([]Session{late}, ownKeys, nil, nil, lcNow, time.Hour); !ok || got.Key != "k2" {
		t.Errorf("Busy = %v %v, want busy k2", got, ok)
	}
	if got, ok := ForeignLive([]Session{late}, ownKeys); !ok || got.Key != "k2" {
		t.Errorf("ForeignLive = %v %v, want live k2", got, ok)
	}
	w := &fakeWP{sessions: []Session{late}}
	removed, err := Cleanup(ctx, db, w, cleanRunner(), cand(7), lcNow)
	if err != nil || removed || w.stops != 0 || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d removes %d", removed, err, w.stops, w.removes)
	}
	if got := leftoverReasons(t, db)["w1"]; got != "foreign session k2" {
		t.Errorf("reason = %q", got)
	}
}

func TestAdoptSessionsIgnoresSessionOfEarlierRow(t *testing.T) {
	db := openLeftoverDB(t)
	sid, resume := resumeRows(t, db, lcNow.Add(-11*time.Minute))
	w := &fakeWP{sessions: []Session{{Key: "k1", SessionID: sid, State: "done"}}}
	if err := AdoptSessions(context.Background(), db, only(w), lcRepo); err != nil {
		t.Fatal(err)
	}
	if got := rowOf(t, db, resume.ID); got.session != "" || got.outcome != "" {
		t.Errorf("row = %+v, want open without the earlier key", got)
	}
}

func TestAdoptSessionsResumeFindsItsNewSession(t *testing.T) {
	db := openLeftoverDB(t)
	sid, resume := resumeRows(t, db, lcNow.Add(-time.Minute))
	w := &fakeWP{sessions: []Session{{Key: "k1", SessionID: sid, State: "done"}, {Key: "k2", SessionID: sid, State: "working"}}}
	if err := AdoptSessions(context.Background(), db, only(w), lcRepo); err != nil {
		t.Fatal(err)
	}
	if got := rowOf(t, db, resume.ID); got.session != "k2" || got.outcome != "" {
		t.Errorf("row = %+v, want open with k2", got)
	}
}

// closedOwnRun records a closed run of issue 7 that held key.
func closedOwnRun(t *testing.T, db *sql.DB, key string) string {
	t.Helper()
	run, sid := takeRun(t, db, 7, lcNow.Add(-time.Hour))
	if err := runs.SetSession(context.Background(), db, run.ID, key); err != nil {
		t.Fatal(err)
	}
	if err := runs.Release(context.Background(), db, run.ID, runs.Done, "", lcNow); err != nil {
		t.Fatal(err)
	}
	return sid
}

func TestCleanupOwnSessionWithoutSessionIDStays(t *testing.T) {
	db := openLeftoverDB(t)
	closedOwnRun(t, db, "k1")
	w := &fakeWP{sessions: []Session{{Key: "k1", State: "working"}}}
	removed, err := Cleanup(context.Background(), db, w, noRunner(t), cand(7), lcNow)
	if err != nil || removed || w.stops != 0 || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d removes %d", removed, err, w.stops, w.removes)
	}
	if got := leftoverReasons(t, db)["w1"]; got != "not measurable: own session k1 has no session id" {
		t.Errorf("reason = %q", got)
	}
}

func TestCleanupDoneOwnSessionWithoutSessionIDRemoves(t *testing.T) {
	db := openLeftoverDB(t)
	closedOwnRun(t, db, "k1")
	w := &fakeWP{sessions: []Session{{Key: "k1", State: "done"}}}
	removed, err := Cleanup(context.Background(), db, w, cleanRunner(), cand(7), lcNow)
	if err != nil || !removed || w.stops != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d", removed, err, w.stops)
	}
}

// noRunner fails the test on any subprocess: git must not run in the cwd.
func noRunner(t *testing.T) Runner {
	return func(_ context.Context, _ time.Duration, name string, args ...string) (string, int, error) {
		t.Errorf("unexpected command %s %v", name, args)
		return "", -1, errors.New("unexpected command")
	}
}

func TestCleanupWithoutWorkspaceIDErrors(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{}
	c := cand(7)
	c.Workspace.ID = ""
	removed, err := Cleanup(context.Background(), db, w, noRunner(t), c, lcNow)
	if err == nil || removed || w.stops != 0 || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d removes %d; want an error and nothing done", removed, err, w.stops, w.removes)
	}
	if got := leftoverReasons(t, db); len(got) != 0 {
		t.Errorf("leftovers = %v, want none", got)
	}
}

func TestCleanupWithoutAbsolutePathStays(t *testing.T) {
	for _, path := range []string{"", "p/w1"} {
		db := openLeftoverDB(t)
		closedOwnRun(t, db, "k1")
		w := &fakeWP{sessions: []Session{{Key: "k1", SessionID: "sid-7", State: "idle"}}}
		c := cand(7)
		c.Workspace.Path = path
		removed, err := Cleanup(context.Background(), db, w, noRunner(t), c, lcNow)
		if err != nil || removed || w.stops != 0 || w.removes != 0 {
			t.Fatalf("%q: Cleanup = %v, %v, stops %d removes %d", path, removed, err, w.stops, w.removes)
		}
		if got := leftoverReasons(t, db)["w1"]; got != "not measurable: no workspace path" {
			t.Errorf("%q: reason = %q", path, got)
		}
	}
}

// Stop ends the whole unit of the worktree: never while a foreign session lives there.
func TestCleanupForeignLiveNoStopOfOwn(t *testing.T) {
	db := openLeftoverDB(t)
	sid := closedOwnRun(t, db, "k1")
	w := &fakeWP{sessions: []Session{
		{Key: "k1", SessionID: sid, State: "working"},
		{Key: "kf", SessionID: "foreign", State: "idle"},
	}}
	removed, err := Cleanup(context.Background(), db, w, noRunner(t), cand(7), lcNow)
	if err != nil || removed || w.stops != 0 || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d removes %d", removed, err, w.stops, w.removes)
	}
	if got := leftoverReasons(t, db)["w1"]; got != "foreign session kf" {
		t.Errorf("reason = %q", got)
	}
}

func TestCleanupGoneWorkspaceClearsLeftover(t *testing.T) {
	db := openLeftoverDB(t)
	if err := RecordLeftover(context.Background(), db, Leftover{Repo: lcRepo, Issue: 7, WorkspaceID: "w1", Reason: "old"}, lcNow); err != nil {
		t.Fatal(err)
	}
	w := &fakeWP{sessionsErr: fmt.Errorf("read sessions: 404: %w", ErrGone)}
	removed, err := Cleanup(context.Background(), db, w, noRunner(t), cand(7), lcNow)
	if err != nil || !removed || w.stops != 0 || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d removes %d; want removed without stop or remove", removed, err, w.stops, w.removes)
	}
	if want := []string{"w1"}; !reflect.DeepEqual(w.discarded, want) {
		t.Errorf("discarded = %v, want %v", w.discarded, want)
	}
	if got := leftoverReasons(t, db); len(got) != 0 {
		t.Errorf("leftovers = %v, want none", got)
	}
}

// A row closed with key kf whose forge session now reports another session_id:
// the key was adopted wrongly and belongs to a foreign agent.
func TestRecordedKeyWithOtherSessionIDIsForeign(t *testing.T) {
	db := openLeftoverDB(t)
	ctx := context.Background()
	sid := closedOwnRun(t, db, "kf")
	foreign := Session{Key: "kf", SessionID: "other-" + sid, State: "working", UpdatedAt: lcNow}
	own, err := runs.SessionKeys(ctx, db, lcRepo, 7)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := Busy([]Session{foreign}, own, nil, nil, lcNow, time.Hour); !ok || got.Key != "kf" {
		t.Errorf("Busy = %v %v, want busy kf", got, ok)
	}
	if got, ok := ForeignLive([]Session{foreign}, own); !ok || got.Key != "kf" {
		t.Errorf("ForeignLive = %v %v, want live kf", got, ok)
	}
	w := &fakeWP{sessions: []Session{foreign}}
	removed, err := Cleanup(ctx, db, w, noRunner(t), cand(7), lcNow)
	if err != nil || removed || w.stops != 0 || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d removes %d", removed, err, w.stops, w.removes)
	}
	if got := leftoverReasons(t, db)["w1"]; got != "foreign session kf" {
		t.Errorf("reason = %q", got)
	}
}

func TestRecordedKeyWithoutSessionIDIsOwn(t *testing.T) {
	db := openLeftoverDB(t)
	ctx := context.Background()
	closedOwnRun(t, db, "kf")
	s := Session{Key: "kf", State: "working", UpdatedAt: lcNow}
	own, err := runs.SessionKeys(ctx, db, lcRepo, 7)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := Busy([]Session{s}, own, nil, nil, lcNow, time.Hour); ok {
		t.Errorf("Busy = %v, want not busy", got)
	}
	if got, ok := ForeignLive([]Session{s}, own); ok {
		t.Errorf("ForeignLive = %v, want none", got)
	}
}

// The taken-key skip follows the same rule as Busy: a key counts as taken only
// while its forge session_id is empty or that of the row that recorded it.
func TestFindSessionSkipsOnlyOwnKeys(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		session Session
		taken   Own
		wantKey string
		wantOK  bool
	}{
		{"unrecorded", Session{Key: "k2", SessionID: "S"}, Own{"k1": "S"}, "k2", true},
		{"recorded by a row with S", Session{Key: "k1", SessionID: "S"}, Own{"k1": "S"}, "", false},
		{"recorded by a row with A, now S", Session{Key: "kx", SessionID: "S"}, Own{"kx": "A"}, "kx", true},
	}
	for _, c := range cases {
		key, ok := findSession([]Session{c.session}, "S", c.taken)
		if key != c.wantKey || ok != c.wantOK {
			t.Errorf("%s: findSession = %q %v, want %q %v", c.name, key, ok, c.wantKey, c.wantOK)
		}
	}
}

// A done foreign session passes ForeignLive; the stop selection must still
// leave it alone, also when its key was recorded on a row of the issue.
func TestCleanupDoneForeignWithRecordedKeyNotStopped(t *testing.T) {
	db := openLeftoverDB(t)
	sid := closedOwnRun(t, db, "kf")
	w := &fakeWP{sessions: []Session{{Key: "kf", SessionID: "other-" + sid, State: "done"}}}
	removed, err := Cleanup(context.Background(), db, w, cleanRunner(), cand(7), lcNow)
	if err != nil || !removed || w.stops != 0 {
		t.Fatalf("Cleanup = %v, %v, stops %d (%v); want removed without stop", removed, err, w.stops, w.stopped)
	}
}

// only is a Place that hands out w for every node and profile.
func only(w Workplace) Place {
	return func(string, string) Workplace { return w }
}

// randomNode is a node id no fixture shares.
func randomNode() string { return "node-" + strings.ToLower(rand.Text()[:8]) }

// meterWP is a fakeWP on a node that measures git through GitMeter. It answers only for
// workspace w1 and records the merged head it was asked about.
type meterWP struct {
	*fakeWP
	dirty, unpushed       bool
	dirtyErr, unpushedErr error
	mergedHeads           []string
}

func (m *meterWP) Dirty(_ context.Context, id string) (bool, error) {
	if id != "w1" {
		return false, fmt.Errorf("unexpected workspace %q", id)
	}
	return m.dirty, m.dirtyErr
}

func (m *meterWP) Unpushed(_ context.Context, id, mergedHead string) (bool, error) {
	if id != "w1" {
		return false, fmt.Errorf("unexpected workspace %q", id)
	}
	m.mergedHeads = append(m.mergedHeads, mergedHead)
	return m.unpushed, m.unpushedErr
}

func (m *meterWP) Stand(_ context.Context, id string) (GitStand, error) {
	if id != "w1" {
		return GitStand{}, fmt.Errorf("unexpected workspace %q", id)
	}
	return GitStand{}, nil
}

// On a node Cleanup takes the steps of self: it stops the own session, then measures git through
// the GitMeter, never with the local runner.
func TestCleanupOnNodeRunsSameStepsAsSelf(t *testing.T) {
	cases := []struct {
		name            string
		dirty, unpushed bool
		mergedHead      string
		wantRemoved     bool
		wantReason      string
	}{
		{name: "dirty", dirty: true, wantReason: "uncommitted changes"},
		{name: "unpushed", unpushed: true, wantReason: "unpushed commits"},
		{name: "merged head", mergedHead: "abc", wantRemoved: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openLeftoverDB(t)
			sid := closedOwnRun(t, db, "k1")
			w := &meterWP{fakeWP: &fakeWP{sessions: []Session{{Key: "k1", SessionID: sid, State: "idle"}}}, dirty: tc.dirty, unpushed: tc.unpushed}
			c := cand(7)
			c.Node = randomNode()
			c.MergedHead = tc.mergedHead
			removed, err := Cleanup(context.Background(), db, w, noRunner(t), c, lcNow)
			if err != nil || removed != tc.wantRemoved {
				t.Fatalf("Cleanup = %v, %v; want removed %v", removed, err, tc.wantRemoved)
			}
			if want := []string{"w1:" + sid}; !reflect.DeepEqual(w.stopped, want) {
				t.Errorf("stopped = %v, want %v", w.stopped, want)
			}
			if got := leftoverReasons(t, db)["w1"]; got != tc.wantReason {
				t.Errorf("reason = %q, want %q", got, tc.wantReason)
			}
			if tc.wantRemoved != (w.removes == 1) {
				t.Errorf("removes = %d, want removed %v", w.removes, tc.wantRemoved)
			}
			if !tc.dirty && !reflect.DeepEqual(w.mergedHeads, []string{tc.mergedHead}) {
				t.Errorf("Unpushed asked with merged heads %q, want [%q]", w.mergedHeads, tc.mergedHead)
			}
		})
	}
}

// Every kenn-forge adapter is a GitMeter, but on self it cannot measure: self measures git on this
// host, also through a workplace that has a GitMeter.
func TestCleanupOnSelfIgnoresGitMeter(t *testing.T) {
	db := openLeftoverDB(t)
	w := &meterWP{fakeWP: &fakeWP{}, dirtyErr: ErrNotMeasurable, unpushedErr: ErrNotMeasurable}
	removed, err := Cleanup(context.Background(), db, w, cleanRunner(), cand(7), lcNow)
	if err != nil || !removed || w.removes != 1 {
		t.Fatalf("Cleanup = %v, %v, removes %d; want removed after local git", removed, err, w.removes)
	}
}

// A node whose git does not answer keeps the workspace, with the cause in the reason.
func TestCleanupOnNodeGitUnreachableKeeps(t *testing.T) {
	cases := []struct {
		name string
		w    *meterWP
	}{
		{"dirty", &meterWP{fakeWP: &fakeWP{}, dirtyErr: errors.New("serve: connection refused")}},
		{"unpushed", &meterWP{fakeWP: &fakeWP{}, unpushedErr: errors.New("serve: connection refused")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openLeftoverDB(t)
			c := cand(7)
			c.Node = randomNode()
			removed, err := Cleanup(context.Background(), db, tc.w, noRunner(t), c, lcNow)
			if err != nil || removed || tc.w.removes != 0 {
				t.Fatalf("Cleanup = %v, %v, removes %d; want kept", removed, err, tc.w.removes)
			}
			if got := leftoverReasons(t, db)["w1"]; got != "not measurable: serve: connection refused" {
				t.Errorf("reason = %q", got)
			}
		})
	}
}

// A workplace on a node that cannot measure git there keeps the workspace untouched: no stop,
// no local git, no remove.
func TestCleanupNodeWithoutGitMeterKeeps(t *testing.T) {
	db := openLeftoverDB(t)
	sid := closedOwnRun(t, db, "k1")
	w := &fakeWP{sessions: []Session{{Key: "k1", SessionID: sid, State: "idle"}}}
	c := cand(7)
	c.Node = randomNode()
	removed, err := Cleanup(context.Background(), db, w, noRunner(t), c, lcNow)
	if err != nil || removed {
		t.Fatalf("Cleanup = %v, %v, want kept without error", removed, err)
	}
	if w.removes != 0 || w.stops != 0 {
		t.Errorf("removes %d, stops %d; want none", w.removes, w.stops)
	}
	ls, err := Leftovers(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	want := []Leftover{{Repo: lcRepo, Issue: 7, Node: c.Node, WorkspaceID: "w1", Path: testpath.Abs("p", "w1"), Reason: "not measurable: node " + c.Node + ": no git measurement"}}
	if !reflect.DeepEqual(ls, want) {
		t.Errorf("leftovers = %+v, want %+v", ls, want)
	}
}

// An open run on the same workspace id on another node does not hold this node's workspace.
func TestCleanupOpenRunMatchesNode(t *testing.T) {
	db := openLeftoverDB(t)
	ctx := context.Background()
	r, err := runs.Take(ctx, db, runs.Claim{
		Repo: lcRepo, Issue: 99, SessionID: "sid-99", Mode: "start", Trigger: "handoff",
		TriggerKey: "start:99", Node: "node-a", Now: lcNow,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := runs.SetWorkplace(ctx, db, r.ID, "w1", "issue-99"); err != nil {
		t.Fatal(err)
	}
	// Same id "w1" on self: the open run of node-a must not block it.
	w := &fakeWP{}
	removed, err := Cleanup(ctx, db, w, cleanRunner(), cand(7), lcNow)
	if err != nil || !removed {
		t.Fatalf("Cleanup self = %v, %v, want removed", removed, err)
	}
	// The same workspace on node-a is held by its open run.
	c := cand(7)
	c.Node = "node-a"
	w2 := &fakeWP{}
	removed, err = Cleanup(ctx, db, w2, noRunner(t), c, lcNow)
	if err != nil || removed {
		t.Fatalf("Cleanup node-a = %v, %v, want nothing", removed, err)
	}
	if ls, _ := Leftovers(ctx, db); len(ls) != 0 {
		t.Errorf("leftovers = %+v, want none (open run guard comes first)", ls)
	}
}

func TestAdoptSessionsUsesNodeOfRun(t *testing.T) {
	db := openLeftoverDB(t)
	ctx := context.Background()
	r, err := runs.Take(ctx, db, runs.Claim{
		Repo: lcRepo, Issue: 7, SessionID: "sid-7", Mode: "start", Trigger: "handoff",
		TriggerKey: "start:7", Node: "node-a", Profile: "p1", Now: lcNow,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := runs.SetWorkplace(ctx, db, r.ID, "w1", "issue-7"); err != nil {
		t.Fatal(err)
	}
	self := &fakeWP{}
	nodeA := &fakeWP{sessions: []Session{{Key: "k1", SessionID: "sid-7"}}}
	var gotNode, gotProfile string
	place := func(node, profile string) Workplace {
		gotNode, gotProfile = node, profile
		if node == "node-a" {
			return nodeA
		}
		return self
	}
	if err := AdoptSessions(ctx, db, place, lcRepo); err != nil {
		t.Fatal(err)
	}
	if gotNode != "node-a" || gotProfile != "p1" {
		t.Errorf("place(%q, %q), want (node-a, p1)", gotNode, gotProfile)
	}
	if got := rowOf(t, db, r.ID); got.session != "k1" {
		t.Errorf("session = %q, want k1", got.session)
	}
}

// A launch of an investigation run (AcceptOwnWork) takes a workspace with own work like a
// resume does, but stays a fresh session; without the field the same Prepare fails the run.
func TestLaunchAcceptOwnWork(t *testing.T) {
	own := &OwnWorkError{Workspace: Workspace{ID: "w9", Path: testpath.Abs("p", "w9"), Branch: "issue-7"}, Commits: 3}
	for _, accept := range []bool{true, false} {
		db := openLeftoverDB(t)
		run, _ := takeRun(t, db, 7, lcNow)
		w := &fakeWP{prepareErr: own, spawned: Session{Key: "k1"}}
		out, _, err := Launch(context.Background(), db, w, run.ID, "issue-7", LaunchSpec{Mode: "start", AcceptOwnWork: accept}, lcNow)
		if err != nil {
			t.Fatalf("accept=%v: Launch: %v", accept, err)
		}
		got := rowOf(t, db, run.ID)
		if accept && (out != Accepted || w.spawns != 1 || got.workspace != "w9") {
			t.Errorf("accept: out = %v, spawns = %d, row = %+v; want Accepted in w9", out, w.spawns, got)
		}
		if !accept && (out != NotAccepted || w.spawns != 0 || got.outcome != "start_failed") {
			t.Errorf("no accept: out = %v, spawns = %d, row = %+v; want NotAccepted, start_failed", out, w.spawns, got)
		}
	}
}

// leftoverOf returns the leftover of workspace id, failing the test when there is none.
func leftoverOf(t *testing.T, db *sql.DB, id string) Leftover {
	t.Helper()
	ls, err := Leftovers(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range ls {
		if l.WorkspaceID == id {
			return l
		}
	}
	t.Fatalf("no leftover for %s in %+v", id, ls)
	return Leftover{}
}

// wantLeftover checks the reason and recovery of the leftover of workspace id.
func wantLeftover(t *testing.T, db *sql.DB, id, reason, recovery string) {
	t.Helper()
	if l := leftoverOf(t, db, id); l.Reason != reason || l.Recovery != recovery {
		t.Errorf("leftover = %+v, want reason %q, recovery %q", l, reason, recovery)
	}
}

// mergeCand is a candidate for the worktree wt that stands in an unfinished merge.
func mergeCand(wt, mergedHead string) Candidate {
	return Candidate{Repo: lcRepo, Issue: 7, MergedHead: mergedHead, Workspace: Workspace{ID: "w1", Path: wt, Branch: "issue-1"}}
}

func requireMergeHead(t *testing.T, wt string) {
	t.Helper()
	if head, err := MergeHead(context.Background(), ExecRunner(), wt); err != nil || head == "" {
		t.Errorf("MERGE_HEAD = %q %v, want the merge still there", head, err)
	}
}

// #942: a merge of main that stopped on a conflict, in a worktree whose PR merged, costs
// nothing; cleanup aborts it and removes the workspace.
func TestCleanupAbortsMergeInMergedPR(t *testing.T) {
	db := openLeftoverDB(t)
	_, wt := conflictMerge(t)
	w := &fakeWP{}
	removed, err := Cleanup(context.Background(), db, w, ExecRunner(), mergeCand(wt, git(t, wt, "rev-parse", "HEAD")), lcNow)
	if err != nil || !removed || w.removes != 1 {
		t.Fatalf("Cleanup = %v, %v, removes %d", removed, err, w.removes)
	}
	if got := leftoverReasons(t, db); len(got) != 0 {
		t.Errorf("leftovers = %v, want none", got)
	}
}

func TestCleanupKeepsMergeNotMerged(t *testing.T) {
	db := openLeftoverDB(t)
	_, wt := conflictMerge(t)
	w := &fakeWP{}
	// HEAD (the branch commit) is no ancestor of origin/main.
	removed, err := Cleanup(context.Background(), db, w, ExecRunner(), mergeCand(wt, git(t, wt, "rev-parse", "origin/main")), lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d", removed, err, w.removes)
	}
	wantLeftover(t, db, "w1", "unfinished merge", "git -C "+wt+" merge --abort")
	requireMergeHead(t, wt)
}

func TestCleanupKeepsMergeWithOwnEdit(t *testing.T) {
	db := openLeftoverDB(t)
	_, wt := conflictMerge(t)
	writeFile(t, wt, "x.txt", "mine")
	w := &fakeWP{}
	removed, err := Cleanup(context.Background(), db, w, ExecRunner(), mergeCand(wt, git(t, wt, "rev-parse", "HEAD")), lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d", removed, err, w.removes)
	}
	wantLeftover(t, db, "w1", "uncommitted changes", "git -C "+wt+" status, then commit and push or discard the changes")
	requireMergeHead(t, wt)
}

// Review Focus 1: a staged edit of a file only the branch has must survive; merge --abort
// would throw it away.
func TestCleanupKeepsMergeWithStagedBranchEdit(t *testing.T) {
	db := openLeftoverDB(t)
	_, wt := conflictMerge(t)
	writeFile(t, wt, "h.txt", "changed")
	git(t, wt, "add", "h.txt")
	w := &fakeWP{}
	removed, err := Cleanup(context.Background(), db, w, ExecRunner(), mergeCand(wt, git(t, wt, "rev-parse", "HEAD")), lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d", removed, err, w.removes)
	}
	wantLeftover(t, db, "w1", "uncommitted changes", "git -C "+wt+" status, then commit and push or discard the changes")
	requireMergeHead(t, wt)
	if got, err := os.ReadFile(filepath.Join(wt, "h.txt")); err != nil || string(got) != "changed" {
		t.Errorf("h.txt = %q %v, want changed", got, err)
	}
}

// mergeFake is a worktree in an unfinished merge m1 of HEAD abc whose only dirt is f.txt from
// the merge. It answers only the exact git calls of the merge step, flags included, and its
// status stays dirty after merge --abort.
type mergeFake struct {
	dir         string // the worktree, a real directory so its toplevel resolves
	mergeHeads  string // what the MERGE_HEAD file holds
	notOnOrigin string // the commits of m1 on no origin ref
	onOrigin    func() // runs when OnOrigin asks, before the answer
	aborts      int
}

func newMergeFake(t *testing.T) *mergeFake {
	return &mergeFake{dir: t.TempDir(), mergeHeads: "m1\n", notOnOrigin: "0"}
}

// cand is a candidate on the fake worktree whose merged PR ends at HEAD.
func (f *mergeFake) cand() Candidate {
	c := cand(7)
	c.Workspace.Path = f.dir
	c.MergedHead = "abc"
	return c
}

func (f *mergeFake) runner(t *testing.T) Runner {
	mergeHeadFile := filepath.Join(t.TempDir(), "MERGE_HEAD")
	plain, lock := "-C "+f.dir+" ", "--no-optional-locks -C "+f.dir+" "
	return func(_ context.Context, _ time.Duration, name string, args ...string) (string, int, error) {
		joined := strings.Join(args, " ")
		answers := map[string]string{
			lock + "status --porcelain":                         "UU f.txt\n",
			lock + "rev-parse -q --verify MERGE_HEAD":           "m1\n",
			plain + "rev-parse --show-toplevel":                 f.dir + "\n",
			plain + "rev-parse --git-path MERGE_HEAD":           mergeHeadFile + "\n",
			lock + "ls-files --others --exclude-standard":       "",
			lock + "diff --no-renames --name-only HEAD":         "f.txt\n",
			lock + "diff --no-renames --name-only HEAD...m1":    "f.txt\n",
			lock + "rev-list --count m1 --not --remotes=origin": f.notOnOrigin + "\n",
			plain + "rev-parse HEAD":                            "abc\n",
			plain + "merge --abort":                             "",
		}
		switch joined {
		case plain + "merge --abort":
			f.aborts++
		case plain + "rev-parse --git-path MERGE_HEAD":
			if err := os.WriteFile(mergeHeadFile, []byte(f.mergeHeads), 0o600); err != nil {
				t.Fatal(err)
			}
		case lock + "rev-list --count m1 --not --remotes=origin":
			if f.onOrigin != nil {
				f.onOrigin()
			}
		}
		if out, ok := answers[joined]; ok && name == "git" {
			return out, 0, nil
		}
		t.Errorf("unexpected command %s %s", name, joined)
		return "", -1, errors.New("unexpected command")
	}
}

func TestCleanupDirtyAfterAbortStays(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{}
	f := newMergeFake(t)
	removed, err := Cleanup(context.Background(), db, w, f.runner(t), f.cand(), lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d", removed, err, w.removes)
	}
	if f.aborts != 1 {
		t.Errorf("merge --abort ran %d times, want 1", f.aborts)
	}
	wantLeftover(t, db, "w1", "uncommitted changes", "git -C "+f.dir+" status, then commit and push or discard the changes")
}

// An octopus merge has more heads than rev-parse MERGE_HEAD names: it is never aborted.
func TestCleanupKeepsOctopusMerge(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{}
	f := newMergeFake(t)
	f.mergeHeads = "m1\nm2\n"
	removed, err := Cleanup(context.Background(), db, w, f.runner(t), f.cand(), lcNow)
	if err != nil || removed || w.removes != 0 || f.aborts != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d, aborts %d", removed, err, w.removes, f.aborts)
	}
	wantLeftover(t, db, "w1", "uncommitted changes", "git -C "+f.dir+" status, then commit and push or discard the changes")
}

// A run claimed while the merge is measured may work in that merge: it is not aborted.
func TestCleanupRunClaimedBeforeAbort(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{}
	f := newMergeFake(t)
	f.onOrigin = func() {
		r, _ := takeRun(t, db, 7, lcNow)
		if err := runs.SetWorkplace(context.Background(), db, r.ID, "w1", "issue-7"); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := Cleanup(context.Background(), db, w, f.runner(t), f.cand(), lcNow)
	if err != nil || removed || w.removes != 0 || f.aborts != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d, aborts %d; want the merge left alone", removed, err, w.removes, f.aborts)
	}
}

// #979 review: a workspace directory whose .git link is gone lies inside an enclosing repo, and
// git -C on it acts on that repo. The merge of the enclosing repo must survive.
func TestCleanupLeavesMergeOfEnclosingRepo(t *testing.T) {
	db := openLeftoverDB(t)
	_, wt := conflictMerge(t)
	sub := filepath.Join(wt, "sub")
	if err := os.Mkdir(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	w := &fakeWP{}
	removed, err := Cleanup(context.Background(), db, w, ExecRunner(), mergeCand(sub, git(t, wt, "rev-parse", "HEAD")), lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d", removed, err, w.removes)
	}
	wantLeftover(t, db, "w1", "not measurable: "+sub+" is not a worktree toplevel", "")
	requireMergeHead(t, wt)
}

func TestCleanupDirtyNamesRecovery(t *testing.T) {
	db := openLeftoverDB(t)
	c := cand(7)
	removed, err := Cleanup(context.Background(), db, &fakeWP{}, gitRunner(" M x\n", "abc", "0"), c, lcNow)
	if err != nil || removed {
		t.Fatalf("Cleanup = %v, %v", removed, err)
	}
	wantLeftover(t, db, "w1", "uncommitted changes", "git -C "+c.Workspace.Path+" status, then commit and push or discard the changes")
}

// A merge of a commit that is only local would lose that commit on abort: the workspace stays.
func TestCleanupKeepsMergeNotOnOrigin(t *testing.T) {
	db := openLeftoverDB(t)
	w := &fakeWP{}
	f := newMergeFake(t)
	f.notOnOrigin = "1"
	removed, err := Cleanup(context.Background(), db, w, f.runner(t), f.cand(), lcNow)
	if err != nil || removed || w.removes != 0 || f.aborts != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d, aborts %d", removed, err, w.removes, f.aborts)
	}
	wantLeftover(t, db, "w1", "uncommitted changes", "git -C "+f.dir+" status, then commit and push or discard the changes")
}

// Without a merged PR nothing says HEAD is safe: the merge stays, with its recovery.
func TestCleanupKeepsMergeWithoutMergedHead(t *testing.T) {
	db := openLeftoverDB(t)
	_, wt := conflictMerge(t)
	w := &fakeWP{}
	removed, err := Cleanup(context.Background(), db, w, ExecRunner(), mergeCand(wt, ""), lcNow)
	if err != nil || removed || w.removes != 0 {
		t.Fatalf("Cleanup = %v, %v, removes %d", removed, err, w.removes)
	}
	wantLeftover(t, db, "w1", "unfinished merge", "git -C "+wt+" merge --abort")
	requireMergeHead(t, wt)
}

// A git error in the merge step is never clean and never a plain dirty: it is not measurable.
func TestCleanupMergeGitErrorNotMeasurable(t *testing.T) {
	tests := []struct {
		name, fail string
		nth        int    // the call to fail: status runs once before and once after the abort
		want       string // <p> stands for the worktree path
	}{
		{"merge head", "rev-parse -q --verify MERGE_HEAD", 1, "not measurable: git rev-parse MERGE_HEAD: exit code 128"},
		{"toplevel", "rev-parse --show-toplevel", 1, "not measurable: git -C <p> rev-parse --show-toplevel: exit code 128"},
		{"octopus", "rev-parse --git-path MERGE_HEAD", 1, "not measurable: git -C <p> rev-parse --git-path MERGE_HEAD: exit code 128"},
		{"merge only dirt", "ls-files --others --exclude-standard", 1,
			"not measurable: git --no-optional-locks -C <p> ls-files --others --exclude-standard: exit code 128"},
		{"on origin", "rev-list --count m1 --not --remotes=origin", 1,
			"not measurable: git --no-optional-locks -C <p> rev-list --count m1 --not --remotes=origin: exit code 128"},
		{"in merged pr", "rev-parse HEAD", 1, "not measurable: git -C <p> rev-parse HEAD: exit code 128"},
		{"abort", "merge --abort", 1, "not measurable: merge --abort: git -C <p> merge --abort: exit code 128"},
		{"dirty after abort", "status --porcelain", 2,
			"not measurable: git --no-optional-locks -C <p> status --porcelain: exit code 128"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openLeftoverDB(t)
			w := &fakeWP{}
			f := newMergeFake(t)
			seen := 0
			inner := f.runner(t)
			run := func(ctx context.Context, d time.Duration, name string, args ...string) (string, int, error) {
				if strings.HasSuffix(strings.Join(args, " "), tt.fail) {
					if seen++; seen == tt.nth {
						return "", 128, nil
					}
				}
				return inner(ctx, d, name, args...)
			}
			removed, err := Cleanup(context.Background(), db, w, run, f.cand(), lcNow)
			if err != nil || removed || w.removes != 0 {
				t.Fatalf("Cleanup = %v, %v, removes %d", removed, err, w.removes)
			}
			wantLeftover(t, db, "w1", strings.ReplaceAll(tt.want, "<p>", f.dir), "")
		})
	}
}
