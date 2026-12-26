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
