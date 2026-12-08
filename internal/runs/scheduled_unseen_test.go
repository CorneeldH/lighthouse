package runs

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

// Classification: io (SQLite). These tests fail if Unseen stops grouping failures per (repo,
// schedule), counts a done run or a pending retry, cuts the slot at the wrong colon, ignores the
// repo filter (nil is all, empty is none), or sorts wrongly; and if MarkSeen accepts a through
// that is not a failure of the schedule, lets seen_through go back, or hides a later failure.

// at is minute m of 2026-11-16 03:xx UTC.
func at(m int) time.Time { return time.Date(2026, 11, 16, 3, m, 0, 0, time.UTC) }

// endRun claims a scheduled run of schedule in slot and closes it with o and reason at ended.
func endRun(t *testing.T, db *sql.DB, repo, schedule, slot string, o Outcome, reason string, ended time.Time) Run {
	t.Helper()
	ctx := context.Background()
	c := scheduledClaim(repo, schedule, slot)
	c.Now = ended.Add(-time.Minute)
	r, err := Take(ctx, db, c)
	if err != nil {
		t.Fatalf("Take %s %s: %v", schedule, slot, err)
	}
	if err := Release(ctx, db, r.ID, o, reason, ended); err != nil {
		t.Fatalf("Release %s %s as %s: %v", schedule, slot, o, err)
	}
	return r
}

func unseen(t *testing.T, db *sql.DB, repos []string) []Failure {
	t.Helper()
	got, err := Unseen(context.Background(), db, repos)
	if err != nil {
		t.Fatalf("Unseen: %v", err)
	}
	return got
}

func TestUnseenTwoJobsTwoRepos(t *testing.T) {
	db := openDB(t)
	ra := endRun(t, db, "o/a", "reflect", "s1", Failed, "boom a", at(10))
	rm := endRun(t, db, "o/a", "map-refresh", "s2", Failed, "boom map", at(30))
	rb := endRun(t, db, "o/b", "reflect", "s3", Failed, "boom b", at(20))

	want := []Failure{
		{Repo: "o/a", Schedule: "map-refresh", Slot: "s2", Reason: "boom map", EndedAt: stamp(at(30)), RunID: rm.ID, Count: 1},
		{Repo: "o/b", Schedule: "reflect", Slot: "s3", Reason: "boom b", EndedAt: stamp(at(20)), RunID: rb.ID, Count: 1},
		{Repo: "o/a", Schedule: "reflect", Slot: "s1", Reason: "boom a", EndedAt: stamp(at(10)), RunID: ra.ID, Count: 1},
	}
	got := unseen(t, db, nil)
	if len(got) != len(want) {
		t.Fatalf("Unseen(nil) = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Unseen(nil)[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	if got := unseen(t, db, []string{"o/a"}); len(got) != 2 || got[0].Repo != "o/a" || got[1].Repo != "o/a" {
		t.Errorf("Unseen(o/a) = %+v, want the two failures of o/a", got)
	}
	got = unseen(t, db, []string{})
	if got == nil || len(got) != 0 {
		t.Errorf("Unseen([]) = %#v, want an empty non-nil list", got)
	}
}

func TestUnseenFailedThenDoneStays(t *testing.T) {
	db := openDB(t)
	f := endRun(t, db, "o/a", "reflect", "s1", Failed, "boom", at(10))
	endRun(t, db, "o/a", "reflect", "s2", Done, "", at(20))
	got := unseen(t, db, nil)
	if len(got) != 1 || got[0].RunID != f.ID || got[0].Count != 1 || got[0].Slot != "s1" {
		t.Fatalf("after failed then done: Unseen = %+v, want the failure of s1 with Count 1", got)
	}

	last := endRun(t, db, "o/a", "reflect", "s3", Failed, "boom again", at(30))
	got = unseen(t, db, nil)
	if len(got) != 1 || got[0].Count != 2 || got[0].Slot != "s3" || got[0].RunID != last.ID || got[0].Reason != "boom again" {
		t.Errorf("after two failures: Unseen = %+v, want Count 2 and slot s3", got)
	}
}

func TestMarkSeenKeepsLaterFailure(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	endRun(t, db, "o/a", "reflect", "s1", Failed, "first", at(10))
	second := endRun(t, db, "o/a", "reflect", "s2", Failed, "second", at(20))
	now := at(40)
	if err := MarkSeen(ctx, db, "o/a", "reflect", at(10), now); err != nil {
		t.Fatalf("MarkSeen: %v", err)
	}
	got := unseen(t, db, nil)
	if len(got) != 1 || got[0].RunID != second.ID || got[0].Count != 1 || got[0].SeenAt != stamp(now) {
		t.Errorf("Unseen = %+v, want the second failure with Count 1 and SeenAt %s", got, stamp(now))
	}
}

func TestMarkSeenSameSecondBoth(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	endRun(t, db, "o/a", "reflect", "s1", Failed, "first", at(10))
	endRun(t, db, "o/a", "reflect", "s2", Failed, "second", at(10))
	if got := unseen(t, db, nil); len(got) != 1 || got[0].Count != 2 {
		t.Fatalf("before MarkSeen: Unseen = %+v, want one entry with Count 2", got)
	}
	if err := MarkSeen(ctx, db, "o/a", "reflect", at(10), at(40)); err != nil {
		t.Fatalf("MarkSeen: %v", err)
	}
	if got := unseen(t, db, nil); len(got) != 0 {
		t.Errorf("Unseen = %+v, want none", got)
	}
}

func seenThrough(t *testing.T, db *sql.DB, repo, schedule string) string {
	t.Helper()
	var s string
	err := db.QueryRow(`SELECT seen_through FROM scheduled_seen WHERE repo = ? AND schedule = ?`, repo, schedule).Scan(&s)
	if errors.Is(err, sql.ErrNoRows) {
		return ""
	}
	if err != nil {
		t.Fatalf("select seen_through: %v", err)
	}
	return s
}

func TestMarkSeenValidityBeforeMonotonic(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	endRun(t, db, "o/a", "reflect", "s1", Failed, "first", at(10))
	endRun(t, db, "o/a", "reflect", "s2", Failed, "second", at(20))
	endRun(t, db, "o/a", "map-refresh", "s1", Failed, "other schedule", at(5))
	endRun(t, db, "o/b", "reflect", "s1", Failed, "other repo", at(6))
	endRun(t, db, "o/a", "reflect", "s3", Done, "", at(7))

	if err := MarkSeen(ctx, db, "o/a", "reflect", at(20), at(40)); err != nil {
		t.Fatalf("MarkSeen to the second failure: %v", err)
	}
	// Every invalid through is older than seen_through: validity must still come first.
	for name, through := range map[string]time.Time{
		"other schedule": at(5),
		"other repo":     at(6),
		"done run":       at(7),
		"never happened": at(8),
	} {
		if err := MarkSeen(ctx, db, "o/a", "reflect", through, at(41)); !errors.Is(err, ErrNotAFailure) {
			t.Errorf("%s: MarkSeen error = %v, want ErrNotAFailure", name, err)
		}
	}
	if err := MarkSeen(ctx, db, "o/a", "reflect", at(10), at(42)); err != nil {
		t.Errorf("older valid through: MarkSeen error = %v, want nil", err)
	}
	if got := seenThrough(t, db, "o/a", "reflect"); got != stamp(at(20)) {
		t.Errorf("seen_through = %q, want %q (it never goes back)", got, stamp(at(20)))
	}
	var seenAt string
	if err := db.QueryRow(`SELECT seen_at FROM scheduled_seen WHERE repo = 'o/a' AND schedule = 'reflect'`).Scan(&seenAt); err != nil || seenAt != stamp(at(40)) {
		t.Errorf("seen_at = %q, %v; want %q (an older through writes nothing)", seenAt, err, stamp(at(40)))
	}
}

func TestUnseenAbandonedRetry(t *testing.T) {
	ctx := context.Background()
	const prefix = "slot abandoned after retry: "
	t.Run("slot skipped", func(t *testing.T) {
		db := openDB(t)
		r := endRun(t, db, "o/a", "reflect", "s1", Retry, "rate limit", at(10))
		if got := unseen(t, db, nil); len(got) != 0 {
			t.Fatalf("pending retry: Unseen = %+v, want none", got)
		}
		if err := SkipSlot(ctx, db, "o/a", "reflect", "s1", "gate", at(20)); err != nil {
			t.Fatal(err)
		}
		got := unseen(t, db, nil)
		if len(got) != 1 || got[0].RunID != r.ID || got[0].Reason != prefix+"rate limit" || got[0].Slot != "s1" || got[0].EndedAt != stamp(at(10)) {
			t.Errorf("Unseen = %+v, want the abandoned retry of s1", got)
		}
	})
	t.Run("later slot has run", func(t *testing.T) {
		db := openDB(t)
		r := endRun(t, db, "o/a", "reflect", "s1", Retry, "rate limit", at(10))
		endRun(t, db, "o/a", "reflect", "s2", Done, "", at(20))
		got := unseen(t, db, nil)
		if len(got) != 1 || got[0].RunID != r.ID || got[0].Reason != prefix+"rate limit" {
			t.Errorf("Unseen = %+v, want the abandoned retry of s1", got)
		}
	})
	t.Run("later slot skipped", func(t *testing.T) {
		db := openDB(t)
		r := endRun(t, db, "o/a", "reflect", "s1", Retry, "rate limit", at(10))
		if err := SkipSlot(ctx, db, "o/a", "reflect", "s2", "gate", at(20)); err != nil {
			t.Fatal(err)
		}
		got := unseen(t, db, nil)
		if len(got) != 1 || got[0].RunID != r.ID || got[0].Reason != prefix+"rate limit" {
			t.Errorf("Unseen = %+v, want the abandoned retry of s1", got)
		}
	})
	t.Run("other schedule does not abandon", func(t *testing.T) {
		db := openDB(t)
		endRun(t, db, "o/a", "reflect", "s1", Retry, "rate limit", at(10))
		endRun(t, db, "o/a", "map-refresh", "s2", Done, "", at(20))
		if err := SkipSlot(ctx, db, "o/a", "map-refresh", "s3", "gate", at(20)); err != nil {
			t.Fatal(err)
		}
		if got := unseen(t, db, nil); len(got) != 0 {
			t.Errorf("Unseen = %+v, want none: the retry of reflect is still open", got)
		}
	})
	t.Run("second attempt in the slot", func(t *testing.T) {
		db := openDB(t)
		endRun(t, db, "o/a", "reflect", "s1", Retry, "rate limit", at(10))
		endRun(t, db, "o/a", "reflect", "s1", Done, "", at(15))
		endRun(t, db, "o/a", "reflect", "s2", Done, "", at(20))
		if got := unseen(t, db, nil); len(got) != 0 {
			t.Errorf("Unseen = %+v, want none: the slot had a second run", got)
		}
	})
}

func TestUnseenSlotWithColon(t *testing.T) {
	db := openDB(t)
	endRun(t, db, "o/a", "reflect", "part:two", Failed, "boom", at(10))
	got := unseen(t, db, nil)
	if len(got) != 1 || got[0].Slot != "part:two" {
		t.Errorf("Unseen = %+v, want Slot part:two", got)
	}
}

func TestUnseenOddTriggerKey(t *testing.T) {
	db := openDB(t)
	r := endRun(t, db, "o/a", "reflect", "s1", Failed, "boom", at(10))
	if _, err := db.Exec(`UPDATE runs SET trigger_key = 'scheduled' WHERE id = ?`, r.ID); err != nil {
		t.Fatal(err)
	}
	got := unseen(t, db, nil)
	if len(got) != 1 || got[0].Slot != "" || got[0].RunID != r.ID {
		t.Errorf("Unseen = %+v, want the failure with an empty Slot", got)
	}
}

func TestFailuresPerRunInPeriod(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	endRun(t, db, "o/a", "reflect", "s0", Failed, "before", at(5))
	a := endRun(t, db, "o/a", "reflect", "s1", Failed, "one", at(10))
	b := endRun(t, db, "o/a", "reflect", "s2", Failed, "two", at(20))
	endRun(t, db, "o/b", "reflect", "s1", Failed, "other repo", at(15))
	endRun(t, db, "o/a", "reflect", "s3", Failed, "at until", at(30))
	if err := MarkSeen(ctx, db, "o/a", "reflect", at(20), at(40)); err != nil {
		t.Fatal(err)
	}
	got, err := Failures(ctx, db, "o/a", stamp(at(10)), stamp(at(30)))
	if err != nil {
		t.Fatalf("Failures: %v", err)
	}
	if len(got) != 2 || got[0].RunID != a.ID || got[1].RunID != b.ID || got[0].Count != 1 || got[1].Count != 1 {
		t.Errorf("Failures = %+v, want runs %d and %d, oldest first, Count 1 each, seen or not", got, a.ID, b.ID)
	}
}
