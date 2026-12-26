package telemetry

import (
	"context"
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
)

// clockTrajectory is the trajectory of o/r#7 with one released run.
func clockTrajectory(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	r := takeRun(t, db, "o/r", 7, "start:7", "start")
	if err := runs.Release(context.Background(), db, r, runs.Handoff, "", mins(10)); err != nil {
		t.Fatal(err)
	}
	tid, ok, err := FindTrajectoryID(context.Background(), db, "o/r", 7)
	if err != nil || !ok {
		t.Fatalf("FindTrajectoryID = %d, %v, %v", tid, ok, err)
	}
	return tid
}

func sampleClocks(active float64) []Clock {
	return Clocks(ClockInput{FirstRunAt: t0, RunTimeline: TrajectoryTimeline{ByCause: map[Cause]CauseTotal{
		CauseActive: {Duration: time.Duration(active) * time.Second}}}}, mins(60))
}

// Writing twice leaves one row per clock, and the second write wins.
func TestRecordClocksIdempotent(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	tid := clockTrajectory(t, db)
	if err := RecordClocks(ctx, db, tid, sampleClocks(60), mins(60)); err != nil {
		t.Fatalf("RecordClocks: %v", err)
	}
	if err := RecordClocks(ctx, db, tid, sampleClocks(120), mins(70)); err != nil {
		t.Fatalf("RecordClocks again: %v", err)
	}
	if n := count(t, db, `SELECT COUNT(*) FROM trajectory_clocks WHERE trajectory_id = ?`, tid); n != 8 {
		t.Errorf("rows = %d; want 8", n)
	}
	var v float64
	var at string
	if err := db.QueryRow(`SELECT value, measured_at FROM trajectory_clocks WHERE trajectory_id = ? AND clock = ?`,
		tid, string(ClockAgentActive)).Scan(&v, &at); err != nil {
		t.Fatal(err)
	}
	if v != 120 || at != mins(70).Format(time.RFC3339) {
		t.Errorf("agent_active = %v at %s; want 120 at %s", v, at, mins(70).Format(time.RFC3339))
	}
}

func TestLoadClocksRoundTrip(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	tid := clockTrajectory(t, db)
	want := sampleClocks(90)
	if err := RecordClocks(ctx, db, tid, want, mins(60)); err != nil {
		t.Fatal(err)
	}
	got, err := LoadClocks(ctx, db, tid)
	if err != nil {
		t.Fatalf("LoadClocks: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("LoadClocks =\n%+v\nwant\n%+v", got, want)
	}
}

func TestLoadClocksNone(t *testing.T) {
	db := openDB(t)
	got, err := LoadClocks(context.Background(), db, clockTrajectory(t, db))
	if err != nil || len(got) != 0 {
		t.Errorf("LoadClocks = %v, %v; want none", got, err)
	}
}

// recordSessionAt stores a session from start to end minutes, linked to issue 7 when linked.
func recordSessionAt(t *testing.T, db *sql.DB, key string, linked bool, start, end int) {
	t.Helper()
	s := session(key, Line{Branch: "issue-7-x"})
	if !linked {
		s = session(key)
		s.Unlinked = "harness_not_linked"
	}
	s.StartedAt = mins(start)
	e := mins(end)
	s.EndedAt = &e
	if _, _, err := RecordSession(context.Background(), db, s); err != nil {
		t.Fatal(err)
	}
}

// LoadClockSource gives only the sessions linked to the issue, the first run start, the
// closing time it was given, and a RunTimeline without any session.
func TestLoadClockSource(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	tid := clockTrajectory(t, db)
	recordSessionAt(t, db, "linked", true, 20, 50)
	recordSessionAt(t, db, "loose", false, 60, 90)
	closed := mins(80)
	in, err := LoadClockSource(ctx, db, tid, closed, mins(100))
	if err != nil {
		t.Fatalf("LoadClockSource: %v", err)
	}
	if len(in.Sessions) != 1 || !in.Sessions[0].StartedAt.Equal(mins(20)) {
		t.Errorf("Sessions = %+v; want only the linked one", in.Sessions)
	}
	if !in.FirstRunAt.Equal(t0) || !in.ClosedAt.Equal(closed) {
		t.Errorf("FirstRunAt %v, ClosedAt %v; want %v, %v", in.FirstRunAt, in.ClosedAt, t0, closed)
	}
	if !in.Timeline.Window.End.Equal(mins(50)) {
		t.Errorf("Timeline end = %v; want 50m (the linked session)", in.Timeline.Window.End)
	}
	if !in.RunTimeline.Window.End.Equal(mins(10)) {
		t.Errorf("RunTimeline end = %v; want 10m (the run alone)", in.RunTimeline.Window.End)
	}
}
