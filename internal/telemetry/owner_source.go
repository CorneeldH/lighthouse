package telemetry

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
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

// PruneUsage deletes the usage rows of the run or session from source whose id is not in keep: a
// part or model a later pass no longer finds, so its tokens never count twice. Invariant: one
// session per owner per source name; rows of the same owner and source that this pass did not
// rewrite are deleted.
func (t *Tx) PruneUsage(ctx context.Context, runID, sessionID int64, source string, keep []int64) error {
	o := byOwner(runID, sessionID, " AND source = ?", source)
	where, args := o.where, o.args
	if len(keep) > 0 {
		where += " AND id NOT IN (?" + strings.Repeat(", ?", len(keep)-1) + ")"
		for _, id := range keep {
			args = append(args, id)
		}
	}
	if _, err := t.tx.ExecContext(ctx, `DELETE FROM usage WHERE `+where, args...); err != nil {
		return fmt.Errorf("telemetry: prune usage: %w", err)
	}
	return nil
}

// SetupSource is the source of the setups row of the run or session; "" when it has none.
func (t *Tx) SetupSource(ctx context.Context, runID, sessionID int64) (string, error) {
	o := byOwner(runID, sessionID, "")
	var src string
	err := t.tx.QueryRowContext(ctx, `SELECT ifnull((SELECT source FROM setups WHERE `+o.where+` LIMIT 1), '')`, o.args...).Scan(&src)
	if err != nil {
		return "", fmt.Errorf("telemetry: setup source: %w", err)
	}
	return src, nil
}

// SessionIDByKey is the id of the session (harness, session key) when it belongs to repo, compared
// without case; found is false when there is no such session, or it belongs to another repo.
func (t *Tx) SessionIDByKey(ctx context.Context, harness, sessionKey, repo string) (id int64, found bool, err error) {
	err = t.tx.QueryRowContext(ctx, `SELECT id FROM sessions WHERE harness = ? AND session_key = ?
		AND repo = ? COLLATE NOCASE`, harness, sessionKey, repo).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, false, nil
	case err != nil:
		return 0, false, fmt.Errorf("telemetry: session id by key: %w", err)
	}
	return id, true, nil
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
