package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

const gateTestRepo = "github.com/o/r"

func TestRecordGateRunCounts(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	base := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	for i, red := range []bool{false, true, false} {
		if err := s.RecordGateRun(ctx, gateTestRepo, "post", red, base.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RecordGateRun(ctx, "github.com/o/other", "pre", true, base); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, repo string
		since      time.Time
		runs, red  int
	}{
		{"all", gateTestRepo, time.Time{}, 3, 1},
		{"since", gateTestRepo, base.Add(time.Hour), 2, 1},
		{"unknown repo", "github.com/o/none", time.Time{}, 0, 0},
	} {
		runs, red, err := s.GateRunCounts(ctx, tc.repo, tc.since)
		if err != nil || runs != tc.runs || red != tc.red {
			t.Errorf("%s = %d runs, %d red, %v; want %d, %d", tc.name, runs, red, err, tc.runs, tc.red)
		}
	}
}

func TestOpenForRecordNeedsAMigratedDatabase(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if _, err := OpenForRecord(ctx, filepath.Join(dir, "missing.db"), 200*time.Millisecond); err == nil {
		t.Error("a missing database opened")
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "*")); len(m) != 0 {
		t.Errorf("OpenForRecord created %v", m)
	}
	path := filepath.Join(dir, "l.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	r, err := OpenForRecord(ctx, path, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("migrated database: %v", err)
	}
	defer func() { _ = r.Close() }()
	if err := r.RecordGateRun(ctx, "k", "pre", false, time.Now()); err != nil {
		t.Errorf("record: %v", err)
	}
}

func TestOpenForRecordRefusesAnUnmigratedDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "old.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`PRAGMA user_version = 3`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if r, err := OpenForRecord(ctx, path, 200*time.Millisecond); err == nil {
		_ = r.Close()
		t.Error("an unmigrated database opened")
	}
}
