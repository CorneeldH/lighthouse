package telemetry

import (
	"context"
	"fmt"
)

// OwnedBySource reports whether the run or session has at least one usage row from source.
func (t *Tx) OwnedBySource(ctx context.Context, runID, sessionID int64, source string) (bool, error) {
	o := byOwner(runID, sessionID, " AND source = ?", source)
	var owned bool
	if err := t.tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM usage WHERE `+o.where+`)`, o.args...).
		Scan(&owned); err != nil {
		return false, fmt.Errorf("telemetry: owned by source: %w", err)
	}
	return owned, nil
}

// ClaimOwner makes source the only source of the usage of a run or session: it deletes the
// usage rows of the owner whose source is not source. Setups and setup switches stay.
func (t *Tx) ClaimOwner(ctx context.Context, runID, sessionID int64, source string) error {
	o := byOwner(runID, sessionID, " AND source <> ?", source)
	if _, err := t.tx.ExecContext(ctx, `DELETE FROM usage WHERE `+o.where, o.args...); err != nil {
		return fmt.Errorf("telemetry: claim owner: %w", err)
	}
	return nil
}

// HasSetup reports whether the run or session has a setups row of any source.
func (t *Tx) HasSetup(ctx context.Context, runID, sessionID int64) (bool, error) {
	o := byOwner(runID, sessionID, "")
	var has bool
	if err := t.tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM setups WHERE `+o.where+`)`, o.args...).
		Scan(&has); err != nil {
		return false, fmt.Errorf("telemetry: has setup: %w", err)
	}
	return has, nil
}

// SessionOwnedBySource reports whether the session (harness, session key) has at least one usage
// row from source; a session that does not exist yet has none.
func (t *Tx) SessionOwnedBySource(ctx context.Context, harness, sessionKey, source string) (bool, error) {
	var owned bool
	if err := t.tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM usage u JOIN sessions s ON s.id = u.session_id
		WHERE s.harness = ? AND s.session_key = ? AND u.source = ?)`, harness, sessionKey, source).
		Scan(&owned); err != nil {
		return false, fmt.Errorf("telemetry: session owned by source: %w", err)
	}
	return owned, nil
}
