package telemetry

// This file stores and reads the clocks of a trajectory in trajectory_clocks: one row per
// clock, local analysis state that is not synced. The clocks stay separate rows; nothing here
// adds them together.

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"
)

// clockOrder is the order Clocks returns, and the order LoadClocks reads back.
var clockOrder = []ClockName{
	ClockDevShape, ClockDevInterventions, ClockDevVerification, ClockAgentActive,
	ClockAgentCost, ClockLeadFromCreated, ClockLeadFromNeedsMind, ClockLeadFromTodo,
}

// RecordClocks writes clocks for the trajectory in one transaction, measured at at. A clock
// already stored is overwritten, so writing the same clocks again changes nothing.
func RecordClocks(ctx context.Context, db *sql.DB, trajectoryID int64, clocks []Clock, at time.Time) error {
	return InTransaction(ctx, db, func(t *Tx) error { return t.RecordClocks(ctx, trajectoryID, clocks, at) })
}

// RecordClocks is RecordClocks inside the transaction.
func (t *Tx) RecordClocks(ctx context.Context, trajectoryID int64, clocks []Clock, at time.Time) error {
	stamp := at.UTC().Format(time.RFC3339)
	for _, c := range clocks {
		var value any
		if c.State == ClockMeasured || c.State == ClockRunning {
			value = c.Value
		}
		if _, err := t.tx.ExecContext(ctx, `INSERT INTO trajectory_clocks
			(trajectory_id, clock, value, reason, state, measured_at) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (trajectory_id, clock) DO UPDATE SET value = excluded.value,
			reason = excluded.reason, state = excluded.state, measured_at = excluded.measured_at`,
			trajectoryID, string(c.Name), value, c.Reason, string(c.State), stamp); err != nil {
			return fmt.Errorf("telemetry: record clock %s: %w", c.Name, err)
		}
	}
	return nil
}

// LoadClocks reads the stored clocks of the trajectory in the order of Clocks; none stored is
// an empty list.
func LoadClocks(ctx context.Context, db *sql.DB, trajectoryID int64) ([]Clock, error) {
	rows, err := db.QueryContext(ctx, `SELECT clock, state, value, reason FROM trajectory_clocks
		WHERE trajectory_id = ?`, trajectoryID)
	if err != nil {
		return nil, fmt.Errorf("telemetry: read clocks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Clock
	for rows.Next() {
		var c Clock
		var name, state string
		var value sql.NullFloat64
		if err := rows.Scan(&name, &state, &value, &c.Reason); err != nil {
			return nil, fmt.Errorf("telemetry: scan clock: %w", err)
		}
		c.Name, c.State, c.Value = ClockName(name), ClockState(state), value.Float64
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("telemetry: read clocks: %w", err)
	}
	slices.SortFunc(out, func(a, b Clock) int {
		return slices.Index(clockOrder, a.Name) - slices.Index(clockOrder, b.Name)
	})
	return out, nil
}
