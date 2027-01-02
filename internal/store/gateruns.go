package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"time"

	"github.com/CorneeldH/lighthouse/internal/levellog"
)

// GateRunTotal is how often a gate ran, how those runs ended and how long they took together.
type GateRunTotal struct {
	Runs, Passed, Notices, Blocked, CNC int
	DurationMS                          int64
}

// RecordGateRuns stores es as runs of repo, in one transaction. A run whose ID the repo already
// has is ignored, so a logbook line that is folded twice counts once; a run without an ID gets a
// fresh one.
func (s *Store) RecordGateRuns(ctx context.Context, repo string, es []levellog.RunEntry) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx,
			`INSERT OR IGNORE INTO gate_runs (repo, run_id, gate, ts, duration_ms, outcome) VALUES (?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		defer func() { _ = stmt.Close() }()
		for _, e := range es {
			id, err := runIDOf(e)
			if err != nil {
				return err
			}
			if _, err := stmt.ExecContext(ctx, repo, id, e.Gate, e.At.UTC().Format(gateRunTime), e.DurationMS, string(e.Outcome)); err != nil {
				return err
			}
		}
		return nil
	})
}

// runIDOf is the ID of e, or 16 random hex characters when it has none.
func runIDOf(e levellog.RunEntry) (string, error) {
	if e.ID != "" {
		return e.ID, nil
	}
	var id [8]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(id[:]), nil
}

// SummarizeGateRuns adds the runs of repo older than before to the totals of their gate and UTC
// day and removes them, in one transaction. A second call finds nothing left to add.
func (s *Store) SummarizeGateRuns(ctx context.Context, repo string, before time.Time) error {
	border := before.UTC().Format(gateRunTime)
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO gate_run_days (repo, gate, day, runs, passed, notices, blocked, cnc, duration_ms)
			SELECT repo, gate, substr(ts, 1, 10), count(*), sum(outcome = 'passed'), sum(outcome = 'notice'),
				sum(outcome = 'blocked'), sum(outcome = 'cnc'), sum(duration_ms)
			FROM gate_runs WHERE repo = ? AND ts < ? GROUP BY repo, gate, substr(ts, 1, 10)
			ON CONFLICT (repo, gate, day) DO UPDATE SET runs = runs + excluded.runs, passed = passed + excluded.passed,
				notices = notices + excluded.notices, blocked = blocked + excluded.blocked, cnc = cnc + excluded.cnc,
				duration_ms = duration_ms + excluded.duration_ms`, repo, border); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM gate_runs WHERE repo = ? AND ts < ?`, repo, border)
		return err
	})
}

// GateRunTotals is the total per gate of the runs of repo since the given time (the zero time
// counts all), from the single runs and the day totals together. A day total has no times left, so
// the day since falls in counts whole.
func (s *Store) GateRunTotals(ctx context.Context, repo string, since time.Time) (map[string]GateRunTotal, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT gate, sum(runs), sum(passed), sum(notices), sum(blocked), sum(cnc), sum(duration_ms) FROM (
			SELECT gate, 1 AS runs, outcome = 'passed' AS passed, outcome = 'notice' AS notices,
				outcome = 'blocked' AS blocked, outcome = 'cnc' AS cnc, duration_ms
			FROM gate_runs WHERE repo = ? AND ts >= ?
			UNION ALL
			SELECT gate, runs, passed, notices, blocked, cnc, duration_ms
			FROM gate_run_days WHERE repo = ? AND day >= ?
		) GROUP BY gate`, repo, since.UTC().Format(gateRunTime), repo, since.UTC().Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	totals := map[string]GateRunTotal{}
	for rows.Next() {
		var gate string
		var t GateRunTotal
		if err := rows.Scan(&gate, &t.Runs, &t.Passed, &t.Notices, &t.Blocked, &t.CNC, &t.DurationMS); err != nil {
			return nil, err
		}
		totals[gate] = t
	}
	return totals, rows.Err()
}

// FirstGateRun is when the first run of repo was recorded, over the single runs and the day
// totals together; the zero time when it has none. A day total gives the start of its day.
func (s *Store) FirstGateRun(ctx context.Context, repo string) (time.Time, error) {
	var first sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT min(t) FROM (
			SELECT min(ts) AS t FROM gate_runs WHERE repo = ?
			UNION ALL
			SELECT min(day) || 'T00:00:00Z' FROM gate_run_days WHERE repo = ?
		)`, repo, repo).Scan(&first)
	if err != nil || !first.Valid {
		return time.Time{}, err
	}
	return time.Parse(gateRunTime, first.String)
}

// inTx runs fn in one transaction: committed when fn succeeds, rolled back when it fails.
func (s *Store) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
