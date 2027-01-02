package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// gateRunTime is the stored form of a timestamp: UTC, fixed width, so string order is time order.
const gateRunTime = "2006-01-02T15:04:05Z"

// RecordGateRun stores one genuine run of the commit test gate: red when the tests failed.
func (s *Store) RecordGateRun(ctx context.Context, repo, mode string, red bool, at time.Time) error {
	redInt := 0
	if red {
		redInt = 1
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO test_gate_runs (repo, ts, mode, red) VALUES (?, ?, ?, ?)`,
		repo, at.UTC().Format(gateRunTime), mode, redInt)
	return err
}

// GateRunCounts is the number of gate runs of repo since the given time (the zero time counts
// all), and how many of them were red.
func (s *Store) GateRunCounts(ctx context.Context, repo string, since time.Time) (runs, red int, err error) {
	err = s.DB.QueryRowContext(ctx,
		`SELECT count(*), coalesce(sum(red), 0) FROM test_gate_runs WHERE repo = ? AND ts >= ?`,
		repo, since.UTC().Format(gateRunTime)).Scan(&runs, &red)
	return runs, red, err
}

// OpenForRecord opens an existing, already migrated database for one quick write from a hook: the
// busy timeout is the caller's, and it neither creates a file, sets the journal mode nor migrates.
// A database that does not exist, or whose schema is older than this lighthouse, is an error.
func OpenForRecord(ctx context.Context, path string, busy time.Duration) (*Store, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve database path: %w", err)
	}
	if _, err := os.Stat(path); err != nil {
		return nil, openErr(path, err)
	}
	q := url.Values{
		"mode":    {"rw"},
		"_pragma": {fmt.Sprintf("busy_timeout(%d)", busy.Milliseconds())},
	}
	db, err := sql.Open("sqlite", FileURI(path, q))
	if err != nil {
		return nil, openErr(path, err)
	}
	if err := requireMigrated(ctx, db); err != nil {
		_ = db.Close()
		return nil, openErr(path, err)
	}
	return &Store{DB: db}, nil
}

func openErr(path string, err error) error { return fmt.Errorf("open database %s: %w", path, err) }

// requireMigrated is nil when db is at this lighthouse's schema version or newer.
func requireMigrated(ctx context.Context, db *sql.DB) error {
	list, err := loadMigrations(migrationFS)
	if err != nil {
		return err
	}
	var have int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&have); err != nil {
		return err
	}
	if have < len(list) {
		return fmt.Errorf("schema version %d, want %d: not migrated", have, len(list))
	}
	return nil
}
