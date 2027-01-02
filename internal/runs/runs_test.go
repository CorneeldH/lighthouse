package runs

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.DB
}

func claim(repo string, issue int, key string) Claim {
	return Claim{
		Repo: repo, Issue: issue, SessionID: NewSessionID(), Mode: "start",
		Trigger: "handoff", TriggerKey: key, Now: time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC),
	}
}

func TestTakeAndRelease(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if r.Attempt != 1 {
		t.Errorf("Attempt = %d, want 1", r.Attempt)
	}
	if _, err := Take(ctx, db, claim("owner/a", 7, "answer:7")); !errors.Is(err, ErrClaimed) {
		t.Fatalf("second Take error = %v, want ErrClaimed", err)
	}
	if err := Release(ctx, db, r.ID, Done, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if _, err := Take(ctx, db, claim("owner/a", 7, "answer:7")); err != nil {
		t.Fatalf("Take after Release: %v", err)
	}
}

// A claim that replaces a run closes it as a handoff to its key, in one transaction: a refused claim
// leaves the old run open. Red when the close stands without the take.
func TestTakeReplaces(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	take := func(key string, replaces int64) (int64, error) {
		c := claim("owner/a", 7, key)
		c.Replaces = replaces
		r, err := Take(ctx, db, c)
		return r.ID, err
	}
	first, err := take("start:7", 0)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if _, err := take("start:7", first); !errors.Is(err, ErrTriggerSpent) {
		t.Errorf("spent key: error = %v, want ErrTriggerSpent", err)
	}
	second, err := take("next:7", first)
	if err != nil {
		t.Fatalf("Take in place of the run the spent key left open: %v", err)
	}
	var outcome, reason string
	if err := db.QueryRowContext(ctx, `SELECT outcome, reason FROM runs WHERE id = ?`, first).Scan(&outcome, &reason); err != nil {
		t.Fatal(err)
	}
	if outcome != string(Handoff) || reason != "next:7" || second == first {
		t.Errorf("replaced run closed as %q %q, want a handoff to next:7", outcome, reason)
	}
	if _, err := take("third:7", first); !errors.Is(err, ErrNotOpen) {
		t.Errorf("closed run: error = %v, want ErrNotOpen", err)
	}
}

func TestStartFailedGivesSecondAttempt(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := Release(ctx, db, r.ID, StartFailed, "no workspace", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	r2, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatalf("second Take: %v", err)
	}
	if r2.Attempt != 2 {
		t.Errorf("Attempt = %d, want 2", r2.Attempt)
	}
	var outcome, endedAt string
	if err := db.QueryRow(`SELECT outcome, coalesce(ended_at, '') FROM runs WHERE id = ?`, r.ID).Scan(&outcome, &endedAt); err != nil {
		t.Fatalf("query: %v", err)
	}
	if outcome != "start_failed" || endedAt == "" {
		t.Errorf("first row outcome = %q, ended_at = %q; want start_failed and a time", outcome, endedAt)
	}
}

func TestSecondStartFailedSpendsTrigger(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	for range 2 {
		r, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
		if err != nil {
			t.Fatalf("Take: %v", err)
		}
		if err := Release(ctx, db, r.ID, StartFailed, "x", time.Now()); err != nil {
			t.Fatalf("Release: %v", err)
		}
	}
	if _, err := Take(ctx, db, claim("owner/a", 7, "start:7")); !errors.Is(err, ErrTriggerSpent) {
		t.Fatalf("Take error = %v, want ErrTriggerSpent", err)
	}
}

func TestOtherOutcomeSpendsTrigger(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := Release(ctx, db, r.ID, Returned, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if _, err := Take(ctx, db, claim("owner/a", 7, "start:7")); !errors.Is(err, ErrTriggerSpent) {
		t.Fatalf("Take error = %v, want ErrTriggerSpent", err)
	}
}

func TestOpenRowSpendsTrigger(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	if _, err := Take(ctx, db, claim("owner/a", 7, "start:7")); err != nil {
		t.Fatalf("Take: %v", err)
	}
	// Same key while the row is open: spent, not merely claimed.
	if _, err := Take(ctx, db, claim("owner/a", 7, "start:7")); !errors.Is(err, ErrTriggerSpent) {
		t.Fatalf("Take error = %v, want ErrTriggerSpent", err)
	}
}

func TestTriggerKeyPerRepo(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := Release(ctx, db, r.ID, Done, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	r2, err := Take(ctx, db, claim("owner/b", 7, "start:7"))
	if err != nil {
		t.Fatalf("Take other repo: %v", err)
	}
	if r2.Attempt != 1 {
		t.Errorf("Attempt = %d, want 1", r2.Attempt)
	}
}

func TestReleaseTwice(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := Release(ctx, db, r.ID, Outcome("bogus"), "", time.Now()); err == nil {
		t.Error("Release with unknown outcome succeeded")
	}
	var open int
	if err := db.QueryRow(`SELECT count(*) FROM runs WHERE id = ? AND ended_at IS NULL`, r.ID).Scan(&open); err != nil {
		t.Fatalf("query: %v", err)
	}
	if open != 1 {
		t.Fatalf("bogus Release changed the row")
	}
	if err := Release(ctx, db, r.ID, Done, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := Release(ctx, db, r.ID, Done, "", time.Now()); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("second Release error = %v, want ErrNotOpen", err)
	}
}

func TestNewSessionID(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	a, b := NewSessionID(), NewSessionID()
	if a == b {
		t.Errorf("two ids equal: %s", a)
	}
	for _, id := range []string{a, b} {
		if !re.MatchString(id) {
			t.Errorf("id %q does not match UUID v4", id)
		}
	}
}

func TestOpenListsOnlyOpenRunsOfRepo(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	nine, err := Take(ctx, db, claim("o/r", 9, "start:9"))
	if err != nil {
		t.Fatalf("Take 9: %v", err)
	}
	three := claim("o/r", 3, "start:3")
	if _, err := Take(ctx, db, three); err != nil {
		t.Fatalf("Take 3: %v", err)
	}
	if _, err := Take(ctx, db, claim("o/x", 5, "start:5")); err != nil {
		t.Fatalf("Take 5: %v", err)
	}
	if err := Release(ctx, db, nine.ID, Done, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	open, err := Open(ctx, db, "o/r")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(open) != 1 || open[0].Issue != 3 {
		t.Fatalf("Open = %+v, want only issue 3", open)
	}
	got := open[0]
	if !got.StartedAt.Equal(three.Now) || got.StartedAt.Location() != time.UTC {
		t.Errorf("StartedAt = %v, want %v in UTC", got.StartedAt, three.Now)
	}
	if got.TriggerKey != "start:3" || got.SessionID != three.SessionID {
		t.Errorf("TriggerKey, SessionID = %q, %q; want %q, %q", got.TriggerKey, got.SessionID, "start:3", three.SessionID)
	}
}

func TestSetWorkplaceAndSession(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	c := claim("owner/a", 7, "start:7")
	c.Profile = "dev"
	r, err := Take(ctx, db, c)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := SetWorkplace(ctx, db, r.ID, "ws-1", "issue-7-x"); err != nil {
		t.Fatalf("SetWorkplace: %v", err)
	}
	if err := SetSession(ctx, db, r.ID, "key-1"); err != nil {
		t.Fatalf("SetSession: %v", err)
	}
	got, err := Open(ctx, db, "owner/a")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	want := OpenRun{
		ID: r.ID, Issue: 7, SessionID: c.SessionID, TriggerKey: "start:7", Profile: "dev", Branch: "issue-7-x",
		WorkspaceID: "ws-1", WorkplaceSession: "key-1", StartedAt: c.Now,
	}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("Open = %+v, want [%+v]", got, want)
	}
}

func TestSetOnClosedRun(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := Release(ctx, db, r.ID, Done, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := SetWorkplace(ctx, db, r.ID, "ws-1", "b"); !errors.Is(err, ErrNotOpen) {
		t.Errorf("SetWorkplace error = %v, want ErrNotOpen", err)
	}
	if err := SetSession(ctx, db, r.ID, "k"); !errors.Is(err, ErrNotOpen) {
		t.Errorf("SetSession error = %v, want ErrNotOpen", err)
	}
}

func TestOpenOnlyRepo(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	mine, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if _, err := Take(ctx, db, claim("owner/b", 8, "start:8")); err != nil {
		t.Fatalf("Take other repo: %v", err)
	}
	closed, err := Take(ctx, db, claim("owner/a", 9, "start:9"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := Release(ctx, db, closed.ID, Done, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	got, err := Open(ctx, db, "owner/a")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(got) != 1 || got[0].ID != mine.ID {
		t.Errorf("Open = %+v, want only run %d", got, mine.ID)
	}
}

func TestSessionKeys(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	run := func(issue int, key string, o Outcome, workplaceSession string) string {
		t.Helper()
		c := claim("owner/a", issue, key)
		r, err := Take(ctx, db, c)
		if err != nil {
			t.Fatalf("Take %s: %v", key, err)
		}
		if workplaceSession != "" {
			if err := SetSession(ctx, db, r.ID, workplaceSession); err != nil {
				t.Fatalf("SetSession: %v", err)
			}
		}
		if o != "" {
			if err := Release(ctx, db, r.ID, o, "", time.Now()); err != nil {
				t.Fatalf("Release: %v", err)
			}
		}
		return c.SessionID
	}
	s1 := run(7, "a:1", Returned, "key-1")
	run(7, "b:1", StartFailed, "")
	s2 := run(7, "c:1", StartFailed, "key-2")
	run(8, "d:1", Done, "key-other-issue")
	s3 := run(7, "e:1", "", "key-open")
	got, err := SessionKeys(ctx, db, "owner/a", 7)
	if err != nil {
		t.Fatalf("SessionKeys: %v", err)
	}
	want := map[string]string{"key-1": s1, "key-2": s2, "key-open": s3}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("SessionKeys = %v, want %v", got, want)
	}
}

func TestTakeWritesBranch(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	c := claim("owner/a", 7, "start:7")
	c.Branch = "issue-7-x"
	r, err := Take(ctx, db, c)
	if err != nil {
		t.Fatal(err)
	}
	if err := Release(ctx, db, r.ID, StartFailed, "boom", time.Now()); err != nil {
		t.Fatal(err)
	}
	var branch string
	if err := db.QueryRowContext(ctx, `SELECT branch FROM runs WHERE id = ?`, r.ID).Scan(&branch); err != nil {
		t.Fatal(err)
	}
	if branch != "issue-7-x" {
		t.Errorf("branch = %q, want issue-7-x", branch)
	}
}

// The dispatcher claims a fix-pr run with trigger fixpr: the runs table must accept it.
func TestTakeFixPR(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	c := claim("owner/a", 7, "fixpr:12:abc123")
	c.Trigger, c.Command = "fixpr", "/lighthouse-fix-pr 12"
	if _, err := Take(ctx, db, c); err != nil {
		t.Fatalf("Take with trigger fixpr: %v", err)
	}
	rows, err := History(ctx, db, "owner/a")
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(rows) != 1 || rows[0].Trigger != "fixpr" || rows[0].TriggerKey != "fixpr:12:abc123" {
		t.Errorf("history = %+v, want one row with trigger fixpr and key fixpr:12:abc123", rows)
	}
}

func TestNoteMergeFailed(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := NoteMergeFailed(ctx, db, r.ID, "abc1234", "Pull Request is not mergeable"); err != nil {
		t.Fatalf("NoteMergeFailed: %v", err)
	}
	open, err := Open(ctx, db, "owner/a")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(open) != 1 || open[0].MergeSHA != "abc1234" || open[0].MergeError != "Pull Request is not mergeable" {
		t.Fatalf("Open = %+v, want merge note abc1234 / Pull Request is not mergeable", open)
	}
	hist, err := History(ctx, db, "owner/a")
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(hist) != 1 || hist[0].MergeSHA != "abc1234" || hist[0].MergeError != "Pull Request is not mergeable" {
		t.Fatalf("History = %+v, want merge note abc1234 / Pull Request is not mergeable", hist)
	}
	if err := Release(ctx, db, r.ID, Done, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := NoteMergeFailed(ctx, db, r.ID, "def5678", "other"); !errors.Is(err, ErrNotOpen) {
		t.Errorf("NoteMergeFailed on closed run = %v, want ErrNotOpen", err)
	}
	if err := NoteMergeFailed(ctx, db, r.ID+99, "def5678", "other"); !errors.Is(err, ErrNotOpen) {
		t.Errorf("NoteMergeFailed on unknown run = %v, want ErrNotOpen", err)
	}
	hist, err = History(ctx, db, "owner/a")
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if hist[0].MergeSHA != "abc1234" || hist[0].MergeError != "Pull Request is not mergeable" {
		t.Errorf("closed row changed: %+v", hist[0])
	}
}

func TestTakeStoresNode(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	c := claim("o/r", 7, "start:7")
	c.Node = "node-a"
	if _, err := Take(ctx, db, c); err != nil {
		t.Fatal(err)
	}
	open, err := Open(ctx, db, "o/r")
	if err != nil || len(open) != 1 || open[0].Node != "node-a" {
		t.Errorf("Open = %+v, %v; want one run on node-a", open, err)
	}
	hist, err := History(ctx, db, "o/r")
	if err != nil || len(hist) != 1 || hist[0].Node != "node-a" {
		t.Errorf("History = %+v, %v; want one row on node-a", hist, err)
	}
}

func TestTakeStoresCause(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	const cause = `reason_merge_failed: Required status check "test" is failing`
	c := claim("o/r", 7, "start:7")
	c.Cause = cause
	if _, err := Take(ctx, db, c); err != nil {
		t.Fatal(err)
	}
	open, err := Open(ctx, db, "o/r")
	if err != nil || len(open) != 1 || open[0].Cause != cause {
		t.Errorf("Open = %+v, %v; want one run with cause %q", open, err, cause)
	}
	hist, err := History(ctx, db, "o/r")
	if err != nil || len(hist) != 1 || hist[0].Cause != cause {
		t.Errorf("History = %+v, %v; want one row with cause %q", hist, err, cause)
	}
}

func TestTakeWithoutCauseIsEmpty(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	if _, err := Take(ctx, db, claim("o/r", 7, "start:7")); err != nil {
		t.Fatal(err)
	}
	open, err := Open(ctx, db, "o/r")
	if err != nil || len(open) != 1 || open[0].Cause != "" {
		t.Errorf("Open = %+v, %v; want an empty cause", open, err)
	}
	hist, err := History(ctx, db, "o/r")
	if err != nil || len(hist) != 1 || hist[0].Cause != "" {
		t.Errorf("History = %+v, %v; want an empty cause", hist, err)
	}
}

// SetPushed marks an open push row with the SHA the pusher pushed; History and Open read it
// back, with the row's command, and a closed or unknown row is ErrNotOpen and keeps its mark.
func TestSetPushedRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	c := claim("o/r", 7, "push:63")
	c.SessionID, c.Command = "", "push-workflows"
	r, err := Take(ctx, db, c)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	const sha = "3f2a1bcd4e5f60718293a4b5c6d7e8f901234567"
	if err := SetPushed(ctx, db, r.ID, sha); err != nil {
		t.Fatalf("SetPushed: %v", err)
	}
	open, err := Open(ctx, db, "o/r")
	if err != nil || len(open) != 1 || open[0].PushedSHA != sha || open[0].Command != "push-workflows" {
		t.Fatalf("Open = %+v, %v; want one push-workflows run pushed at %s", open, err, sha)
	}
	all, err := OpenAll(ctx, db)
	if err != nil || len(all) != 1 || all[0].PushedSHA != sha || all[0].Command != "push-workflows" {
		t.Fatalf("OpenAll = %+v, %v; want one push-workflows run pushed at %s", all, err, sha)
	}
	if err := Release(ctx, db, r.ID, Done, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := SetPushed(ctx, db, r.ID, "def5678"); !errors.Is(err, ErrNotOpen) {
		t.Errorf("SetPushed on closed run = %v, want ErrNotOpen", err)
	}
	if err := SetPushed(ctx, db, r.ID+99, "def5678"); !errors.Is(err, ErrNotOpen) {
		t.Errorf("SetPushed on unknown run = %v, want ErrNotOpen", err)
	}
	hist, err := History(ctx, db, "o/r")
	if err != nil || len(hist) != 1 || hist[0].PushedSHA != sha {
		t.Errorf("History = %+v, %v; want the row still pushed at %s", hist, err, sha)
	}
}

func TestTakeLinksTrajectory(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	first, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := Release(ctx, db, first.ID, Handoff, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	resume := claim("owner/a", 7, "resume:7")
	resume.Mode = "resume"
	second, err := Take(ctx, db, resume)
	if err != nil {
		t.Fatalf("Take resume: %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM trajectories WHERE repo = 'owner/a' AND issue = 7`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("trajectories for owner/a#7 = %d (err %v), want 1", n, err)
	}
	var total int
	if err := db.QueryRow(`SELECT count(*) FROM trajectories`).Scan(&total); err != nil || total != 1 {
		t.Fatalf("trajectories total = %d (err %v), want 1", total, err)
	}
	var tid int64
	if err := db.QueryRow(`SELECT id FROM trajectories`).Scan(&tid); err != nil {
		t.Fatalf("trajectory id: %v", err)
	}
	for _, id := range []int64{first.ID, second.ID} {
		var got int64
		var assignment string
		if err := db.QueryRow(`SELECT trajectory_id, assignment FROM runs WHERE id = ?`, id).Scan(&got, &assignment); err != nil {
			t.Fatalf("run %d: %v", id, err)
		}
		if got != tid || assignment != "standard" {
			t.Errorf("run %d: trajectory_id = %d, assignment = %q; want %d, standard", id, got, assignment, tid)
		}
	}
}

func TestTakeScheduledHasNoTrajectory(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, scheduledClaim("o/a", "reflect", "20261116T0300"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	var tid sql.NullInt64
	if err := db.QueryRow(`SELECT trajectory_id FROM runs WHERE id = ?`, r.ID).Scan(&tid); err != nil {
		t.Fatalf("run: %v", err)
	}
	if tid.Valid {
		t.Errorf("scheduled run trajectory_id = %d, want NULL", tid.Int64)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM trajectories`).Scan(&n); err != nil || n != 0 {
		t.Errorf("trajectories = %d (err %v), want 0", n, err)
	}
}

func TestTakeRefusedLeavesNoTrajectory(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	if _, err := db.Exec(`INSERT INTO runs (repo, issue, session_id, mode, trigger, trigger_key, attempt, started_at)
		VALUES ('owner/a', 7, 's', 'start', 'handoff', 'start:7', 1, '2026-10-31T12:00:00Z')`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if _, err := Take(ctx, db, claim("owner/a", 7, "answer:7")); !errors.Is(err, ErrClaimed) {
		t.Fatalf("Take error = %v, want ErrClaimed", err)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM trajectories`).Scan(&n); err != nil || n != 0 {
		t.Errorf("trajectories = %d (err %v), want 0", n, err)
	}
	var tid sql.NullInt64
	if err := db.QueryRow(`SELECT trajectory_id FROM runs WHERE trigger_key = 'start:7'`).Scan(&tid); err != nil {
		t.Fatalf("seeded run: %v", err)
	}
	if tid.Valid {
		t.Errorf("seeded run trajectory_id = %d, want NULL", tid.Int64)
	}
}

func runAssignment(t *testing.T, db *sql.DB, id int64) string {
	t.Helper()
	var a string
	if err := db.QueryRow(`SELECT assignment FROM runs WHERE id = ?`, id).Scan(&a); err != nil {
		t.Fatalf("select run assignment: %v", err)
	}
	return a
}

func TestTakeKeepsTrajectoryAssignment(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	c1 := claim("owner/a", 7, "start:7")
	c1.Assignment, c1.ExperimentID = "variant:plan_review=codex", "e1"
	r1, err := Take(ctx, db, c1)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := Release(ctx, db, r1.ID, Done, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	c2 := claim("owner/a", 7, "answer:7")
	c2.Assignment = "standard"
	r2, err := Take(ctx, db, c2)
	if err != nil {
		t.Fatalf("second Take: %v", err)
	}
	for _, id := range []int64{r1.ID, r2.ID} {
		if got := runAssignment(t, db, id); got != "variant:plan_review=codex" {
			t.Errorf("run %d assignment = %q, want the first claim's", id, got)
		}
	}
	var exp string
	if err := db.QueryRow(`SELECT experiment_id FROM trajectories WHERE repo = 'owner/a' AND issue = 7`).Scan(&exp); err != nil || exp != "e1" {
		t.Errorf("experiment_id = %q, %v; want e1", exp, err)
	}
}

const (
	assignCodex    = "variant:plan_review=codex"
	assignOpus     = "variant:plan_review=opus"
	assignStandard = "standard"
)

func TestTakeLegacyTrajectoryStaysStandard(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	// A NULL trajectory that already has a run predates assignment and stays standard.
	if _, err := db.Exec(`INSERT INTO trajectories (repo, issue, created_at) VALUES ('owner/a', 2, 'x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO runs (repo, issue, session_id, mode, trigger, trigger_key, attempt, started_at, trajectory_id, outcome, ended_at)
		SELECT 'owner/a', 2, 's', 'start', 'handoff', 'start:old', 1, 'x', id, 'done', 'x' FROM trajectories WHERE issue = 2`); err != nil {
		t.Fatal(err)
	}
	c := claim("owner/a", 2, "answer:2")
	c.Assignment = assignCodex
	r, err := Take(ctx, db, c)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if got := runAssignment(t, db, r.ID); got != assignStandard {
		t.Errorf("assignment = %q, want standard", got)
	}
}

func TestTakeAppliesToTelemetryCreatedTrajectory(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	// Collect creates a trajectory with the provisional assignment standard and no run.
	if _, err := db.Exec(`INSERT INTO trajectories (repo, issue, created_at, assignment) VALUES ('owner/a', 3, 'x', 'standard')`); err != nil {
		t.Fatal(err)
	}
	c := claim("owner/a", 3, "start:3")
	c.Assignment = assignCodex
	r, err := Take(ctx, db, c)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if got := runAssignment(t, db, r.ID); got != assignCodex {
		t.Errorf("run assignment = %q, want the claim's", got)
	}
	var stored string
	if err := db.QueryRow(`SELECT assignment FROM trajectories WHERE repo = 'owner/a' AND issue = 3`).Scan(&stored); err != nil || stored != assignCodex {
		t.Errorf("trajectory assignment = %q, %v; want the claim's", stored, err)
	}
}

func TestTakeSecondClaimKeepsAssignment(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	c1 := claim("owner/a", 4, "start:4")
	c1.Assignment = assignOpus
	r1, err := Take(ctx, db, c1)
	if err != nil {
		t.Fatal(err)
	}
	if err := Release(ctx, db, r1.ID, Done, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	c2 := claim("owner/a", 4, "answer:4")
	c2.Assignment = assignStandard
	r2, err := Take(ctx, db, c2)
	if err != nil {
		t.Fatal(err)
	}
	if r2.Assignment != assignOpus {
		t.Errorf("Run.Assignment = %q, want %q", r2.Assignment, assignOpus)
	}
}

func TestTakeReturnsEffectiveAssignment(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	c1 := claim("owner/a", 7, "start:7")
	c1.Assignment = "shadow:plan_review"
	r1, err := Take(ctx, db, c1)
	if err != nil {
		t.Fatal(err)
	}
	if r1.Assignment != "shadow:plan_review" {
		t.Errorf("Run.Assignment = %q", r1.Assignment)
	}
	if err := Release(ctx, db, r1.ID, Done, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	c2 := claim("owner/a", 7, "answer:7")
	c2.Assignment = "variant:plan_review=codex"
	r2, err := Take(ctx, db, c2)
	if err != nil {
		t.Fatal(err)
	}
	if r2.Assignment != "shadow:plan_review" {
		t.Errorf("Run.Assignment = %q, want the stored one", r2.Assignment)
	}
	c3 := claim("owner/a", 8, "start:8")
	r3, err := Take(ctx, db, c3)
	if err != nil {
		t.Fatal(err)
	}
	if r3.Assignment != "standard" {
		t.Errorf("empty claim gives %q, want standard", r3.Assignment)
	}
}

func TestTakeScheduledNoAssignment(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	c := Claim{Repo: "owner/a", Schedule: "job", SessionID: NewSessionID(), Mode: "start", Trigger: TriggerScheduled,
		TriggerKey: "scheduled:job:1", Assignment: "variant:plan_review=codex", Now: time.Now()}
	r, err := Take(ctx, db, c)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if r.Assignment != "standard" || runAssignment(t, db, r.ID) != "standard" {
		t.Errorf("scheduled run assignment = %q, want standard", r.Assignment)
	}
}

func TestSetMeasureRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	c := claim("o/r", 7, "investigate:99")
	c.Trigger = "investigate"
	r, err := Take(ctx, db, c)
	if err != nil {
		t.Fatalf("Take investigate: %v", err)
	}
	hist, err := History(ctx, db, "o/r")
	if err != nil || len(hist) != 1 || hist[0].MeasureDirty != nil || hist[0].MeasureUnpushed != nil || hist[0].MeasureRemoteSHA != "" {
		t.Fatalf("before SetMeasure = %+v, %v; want nil measures", hist, err)
	}
	if err := SetMeasure(ctx, db, r.ID, true, false, "abc"); err != nil {
		t.Fatalf("SetMeasure: %v", err)
	}
	hist, err = History(ctx, db, "o/r")
	if err != nil || len(hist) != 1 {
		t.Fatalf("History = %+v, %v", hist, err)
	}
	got := hist[0]
	if got.MeasureDirty == nil || !*got.MeasureDirty || got.MeasureUnpushed == nil || *got.MeasureUnpushed || got.MeasureRemoteSHA != "abc" {
		t.Errorf("measure = %v/%v/%q, want true/false/abc", got.MeasureDirty, got.MeasureUnpushed, got.MeasureRemoteSHA)
	}
	if err := Release(ctx, db, r.ID, Done, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := SetMeasure(ctx, db, r.ID, false, false, "x"); !errors.Is(err, ErrNotOpen) {
		t.Errorf("SetMeasure on closed run = %v, want ErrNotOpen", err)
	}
}

func TestRowEndedAt(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("o/r", 7, "start:7"))
	if err != nil {
		t.Fatal(err)
	}
	hist, err := History(ctx, db, "o/r")
	if err != nil || len(hist) != 1 || !hist[0].EndedAt.IsZero() {
		t.Fatalf("open row EndedAt = %+v, %v; want zero", hist, err)
	}
	end := time.Date(2026, 10, 31, 13, 0, 0, 0, time.UTC)
	if err := Release(ctx, db, r.ID, Done, "", end); err != nil {
		t.Fatal(err)
	}
	hist, err = History(ctx, db, "o/r")
	if err != nil || len(hist) != 1 || !hist[0].EndedAt.Equal(end) {
		t.Fatalf("closed row EndedAt = %+v, %v; want %v", hist, err, end)
	}
}

// Turns red when SetDecision or the runs.decision column / Row.Decision scan is removed.
func TestSetDecisionOpenRow(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("owner/a", 7, "push:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := SetDecision(ctx, db, r.ID, `{"point":"workflow-push"}`); err != nil {
		t.Fatalf("SetDecision: %v", err)
	}
	if got := decisionOf(t, db, r.ID); got != `{"point":"workflow-push"}` {
		t.Errorf("Decision = %q, want the JSON written", got)
	}
}

// Turns red when SetDecision drops the `ended_at IS NULL` guard of its UPDATE.
func TestSetDecisionClosedRowRefused(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("owner/a", 7, "push:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := Release(ctx, db, r.ID, Done, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := SetDecision(ctx, db, r.ID, "x"); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("SetDecision on a released row = %v, want ErrNotOpen", err)
	}
	if got := decisionOf(t, db, r.ID); got != "" {
		t.Errorf("Decision = %q after a refused write, want empty", got)
	}
}

// Turns red when SetDecisionClosed writes an open row, or does not write a closed one.
func TestSetDecisionClosedWritesClosedRowOnly(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("owner/a", 7, "push:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := SetDecisionClosed(ctx, db, r.ID, "x"); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("SetDecisionClosed on an open row = %v, want ErrNotOpen", err)
	}
	if err := Release(ctx, db, r.ID, Done, "", time.Now()); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := SetDecisionClosed(ctx, db, r.ID, "x"); err != nil {
		t.Fatalf("SetDecisionClosed: %v", err)
	}
	if got := decisionOf(t, db, r.ID); got != "x" {
		t.Errorf("Decision = %q, want x", got)
	}
}

// Turns red when insertRun stops writing Claim.Decision.
func TestClaimWritesDecision(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	c := claim("owner/a", 7, "push:7")
	c.Decision = `{"point":"workflow-push","answer":"yes"}`
	r, err := Take(ctx, db, c)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if got := decisionOf(t, db, r.ID); got != c.Decision {
		t.Errorf("Decision = %q, want %q", got, c.Decision)
	}
}

func decisionOf(t *testing.T, db *sql.DB, id int64) string {
	t.Helper()
	rows, err := History(context.Background(), db, "owner/a")
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	for _, r := range rows {
		if r.ID == id {
			return r.Decision
		}
	}
	t.Fatalf("run %d not in history", id)
	return ""
}

func TestTakeAcceptsTriggerResume(t *testing.T) {
	db := openDB(t)
	c := claim("owner/a", 7, "resume:7")
	c.Trigger = TriggerResume
	r, err := Take(context.Background(), db, c)
	if err != nil {
		t.Fatalf("Take with trigger resume: %v", err)
	}
	var got string
	if err := db.QueryRow(`SELECT trigger FROM runs WHERE id = ?`, r.ID).Scan(&got); err != nil || got != TriggerResume {
		t.Errorf("stored trigger = %q, %v; want %q", got, err, TriggerResume)
	}
}

func TestSetTraceIDRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	const want = "0af7651916cd43dd8448eb211c80319c"
	if err := SetTraceID(ctx, db, r.ID, want); err != nil {
		t.Fatalf("SetTraceID: %v", err)
	}
	got, err := TraceID(ctx, db, r.ID)
	if err != nil {
		t.Fatalf("TraceID: %v", err)
	}
	if got != want {
		t.Errorf("TraceID = %q, want %q", got, want)
	}
}

func TestTraceIDDefaultsEmpty(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	r, err := Take(ctx, db, claim("owner/a", 7, "start:7"))
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	got, err := TraceID(ctx, db, r.ID)
	if err != nil {
		t.Fatalf("TraceID: %v", err)
	}
	if got != "" {
		t.Errorf("TraceID = %q, want empty", got)
	}
}
