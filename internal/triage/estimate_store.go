package triage

// This file stores and reads the triage estimates of an issue in triage_estimates: one version
// per triage, three rows (one per clock) each. Versions are only ever added, never overwritten.

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// StoredEstimate is one version of the estimate of an issue, with how it was made.
type StoredEstimate struct {
	Version       int
	Estimate      Estimate
	Model         string
	TriageVersion int
	EstimatedAt   time.Time
}

// RecordEstimate stores e as the next version for the issue, in one transaction, and returns
// that version (1 for an issue without an estimate).
func RecordEstimate(ctx context.Context, db *sql.DB, repo string, issue int, e Estimate, at time.Time) (int, error) {
	if err := checkClockCount(e); err != nil {
		return 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("triage: record estimate: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var version int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) + 1 FROM triage_estimates
		WHERE repo = ? AND issue = ?`, repo, issue).Scan(&version); err != nil {
		return 0, fmt.Errorf("triage: record estimate: %w", err)
	}
	stamp := at.UTC().Format(time.RFC3339)
	for _, c := range e {
		if _, err := tx.ExecContext(ctx, `INSERT INTO triage_estimates
			(repo, issue, version, clock, size, reason, model, triage_version, estimated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			repo, issue, version, string(c.Clock), string(c.Size), c.Reason, Model, Version, stamp); err != nil {
			return 0, fmt.Errorf("triage: record estimate: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("triage: record estimate: %w", err)
	}
	return version, nil
}

// checkClockCount rejects an estimate that does not carry exactly one entry per clock.
func checkClockCount(e Estimate) error {
	if len(e) != len(ClockKinds) {
		return fmt.Errorf("triage: record estimate: %d clocks, want %d", len(e), len(ClockKinds))
	}
	return nil
}

// LoadEstimates reads every stored version of the issue, oldest first, each with its clocks in
// the order of ClockKinds; none stored is an empty list.
func LoadEstimates(ctx context.Context, db *sql.DB, repo string, issue int) ([]StoredEstimate, error) {
	rows, err := db.QueryContext(ctx, `SELECT version, clock, size, reason, model, triage_version, estimated_at
		FROM triage_estimates WHERE repo = ? AND issue = ?
		ORDER BY version, CASE clock WHEN 'dev' THEN 0 WHEN 'agent' THEN 1 ELSE 2 END`, repo, issue)
	if err != nil {
		return nil, fmt.Errorf("triage: load estimates: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []StoredEstimate
	for rows.Next() {
		s, c, err := scanEstimateRow(rows)
		if err != nil {
			return nil, err
		}
		if len(out) == 0 || out[len(out)-1].Version != s.Version {
			out = append(out, s)
		}
		last := &out[len(out)-1]
		last.Estimate = append(last.Estimate, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("triage: load estimates: %w", err)
	}
	return out, nil
}

// scanEstimateRow reads one clock row: the version header and the clock estimate.
func scanEstimateRow(rows *sql.Rows) (StoredEstimate, ClockEstimate, error) {
	var s StoredEstimate
	var c ClockEstimate
	var clock, size, stamp string
	if err := rows.Scan(&s.Version, &clock, &size, &c.Reason, &s.Model, &s.TriageVersion, &stamp); err != nil {
		return s, c, fmt.Errorf("triage: load estimates: %w", err)
	}
	c.Clock, c.Size = ClockKind(clock), Size(size)
	at, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return s, c, fmt.Errorf("triage: load estimates: estimated_at %q: %w", stamp, err)
	}
	s.EstimatedAt = at
	return s, c, nil
}
