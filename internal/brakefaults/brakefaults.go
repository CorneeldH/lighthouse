// Package brakefaults records the periods in which a brake stayed closed because a
// measurement failed, and tells a human which of them to look at.
package brakefaults

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// StaleAfter is how long an open fault may go without a tick before it counts as stale: the
// tick stopped. It is fixed and independent of the alert threshold.
const StaleAfter = 15 * time.Minute

// retention is how long a recovered fault that is seen, or shorter than the threshold, stays.
const retention = 30 * 24 * time.Hour

// ErrStillOpen is returned by MarkSeen for an open fault that is not stale.
var ErrStillOpen = errors.New("brakefaults: fault is still open and the tick is running")

// ErrUnknown is returned by MarkSeen for an unknown or already seen fault.
var ErrUnknown = errors.New("brakefaults: unknown or already seen fault")

// Detected is one fault the tick saw. Brake is usage, memory or markers; Node is set for markers only.
type Detected struct{ Brake, Node, Reason string }

// Fault is one fault period as a human sees it.
type Fault struct {
	ID        int64  `json:"id"`
	Brake     string `json:"brake"`
	Node      string `json:"node"`      // node id, "" outside markers
	NodeName  string `json:"node_name"` // name from host.toml, the id as fallback, "" outside markers
	Reason    string `json:"reason"`
	StartedAt string `json:"started_at"`
	CheckedAt string `json:"checked_at"`
	EndedAt   string `json:"ended_at"` // "" when open
	Stale     bool   `json:"stale"`
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// Record writes the faults of one tick in one transaction: it opens a period for a new fault,
// refreshes an open one, closes an open one that is gone, and closes an open markers period
// of a node that is no longer in nodes without a recovery notice. It ends by deleting
// recovered periods older than 30 days that are seen or shorter than threshold.
func Record(ctx context.Context, db *sql.DB, found []Detected, nodes []string, threshold time.Duration, now time.Time) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("brakefaults: begin: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	n := stamp(now)

	// Removed nodes first: they are not recovered, so no recovery notice.
	rows, err := tx.QueryContext(ctx, `SELECT id, node FROM brake_faults WHERE brake = 'markers' AND ended_at IS NULL`)
	if err != nil {
		return fmt.Errorf("brakefaults: open markers: %w", err)
	}
	have := map[string]bool{}
	for _, id := range nodes {
		have[id] = true
	}
	var gone []int64
	for rows.Next() {
		var id int64
		var node string
		if err = rows.Scan(&id, &node); err != nil {
			_ = rows.Close()
			return fmt.Errorf("brakefaults: scan: %w", err)
		}
		if !have[node] {
			gone = append(gone, id)
		}
	}
	if err = rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("brakefaults: open markers: %w", err)
	}
	_ = rows.Close()
	for _, id := range gone {
		if _, err = tx.ExecContext(ctx, `UPDATE brake_faults SET ended_at = ?, seen_at = ? WHERE id = ?`, n, n, id); err != nil {
			return fmt.Errorf("brakefaults: close removed node: %w", err)
		}
	}

	// Refresh or open each fault; a later duplicate of the same key wins.
	type key struct{ brake, node string }
	current := map[key]bool{}
	for _, d := range found {
		k := key{d.Brake, d.Node}
		current[k] = true
		res, uerr := tx.ExecContext(ctx, `UPDATE brake_faults SET checked_at = ?, reason = ?
			WHERE brake = ? AND node = ? AND ended_at IS NULL`, n, d.Reason, d.Brake, d.Node)
		if uerr != nil {
			err = fmt.Errorf("brakefaults: refresh %s: %w", d.Brake, uerr)
			return err
		}
		if c, _ := res.RowsAffected(); c > 0 {
			continue
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO brake_faults (brake, node, reason, started_at, checked_at)
			VALUES (?, ?, ?, ?, ?)`, d.Brake, d.Node, d.Reason, n, n); err != nil {
			return fmt.Errorf("brakefaults: open %s: %w", d.Brake, err)
		}
	}

	// Close the open periods whose fault is gone.
	rows, err = tx.QueryContext(ctx, `SELECT id, brake, node FROM brake_faults WHERE ended_at IS NULL`)
	if err != nil {
		return fmt.Errorf("brakefaults: open rows: %w", err)
	}
	var closing []int64
	for rows.Next() {
		var id int64
		var k key
		if err = rows.Scan(&id, &k.brake, &k.node); err != nil {
			_ = rows.Close()
			return fmt.Errorf("brakefaults: scan: %w", err)
		}
		if !current[k] {
			closing = append(closing, id)
		}
	}
	if err = rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("brakefaults: open rows: %w", err)
	}
	_ = rows.Close()
	for _, id := range closing {
		if _, err = tx.ExecContext(ctx, `UPDATE brake_faults SET ended_at = ? WHERE id = ?`, n, id); err != nil {
			return fmt.Errorf("brakefaults: close: %w", err)
		}
	}

	// Cleanup, last.
	if _, err = tx.ExecContext(ctx, `DELETE FROM brake_faults
		WHERE ended_at IS NOT NULL AND ended_at < ?
		AND (seen_at IS NOT NULL
			OR CAST(strftime('%s', ended_at) AS INTEGER) - CAST(strftime('%s', started_at) AS INTEGER) < ?)`,
		stamp(now.Add(-retention)), int64(threshold/time.Second)); err != nil {
		return fmt.Errorf("brakefaults: cleanup: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("brakefaults: commit: %w", err)
	}
	return nil
}

// Visible returns the faults a human must see: open ones that lasted at least threshold, and
// recovered ones that lasted at least threshold and are not yet seen. Open first, then the
// newest ended_at. names maps a node id to its name in host.toml. The result is never nil.
func Visible(ctx context.Context, db *sql.DB, threshold time.Duration, names map[string]string, now time.Time) ([]Fault, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, brake, node, reason, started_at, checked_at, ended_at
		FROM brake_faults WHERE ended_at IS NULL OR seen_at IS NULL
		ORDER BY ended_at IS NOT NULL, ended_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("brakefaults: visible: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Fault{}
	for rows.Next() {
		var f Fault
		var ended sql.NullString
		if err := rows.Scan(&f.ID, &f.Brake, &f.Node, &f.Reason, &f.StartedAt, &f.CheckedAt, &ended); err != nil {
			return nil, fmt.Errorf("brakefaults: scan: %w", err)
		}
		f.EndedAt = ended.String
		started, err := time.Parse(time.RFC3339, f.StartedAt)
		if err != nil {
			return nil, fmt.Errorf("brakefaults: fault %d started_at: %w", f.ID, err)
		}
		if ended.Valid {
			e, err := time.Parse(time.RFC3339, f.EndedAt)
			if err != nil {
				return nil, fmt.Errorf("brakefaults: fault %d ended_at: %w", f.ID, err)
			}
			if e.Sub(started) < threshold {
				continue
			}
		} else {
			if now.Sub(started) < threshold {
				continue
			}
			checked, err := time.Parse(time.RFC3339, f.CheckedAt)
			if err != nil {
				return nil, fmt.Errorf("brakefaults: fault %d checked_at: %w", f.ID, err)
			}
			f.Stale = now.Sub(checked) >= StaleAfter
		}
		if f.Node != "" {
			f.NodeName = f.Node
			if name := names[f.Node]; name != "" {
				f.NodeName = name
			}
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("brakefaults: visible: %w", err)
	}
	return out, nil
}

// MarkSeen marks a fault as seen. A recovered one only gets seen_at; an open stale one also
// gets ended_at = checked_at, in the same statement as the condition. An open fault that is
// not stale gives ErrStillOpen; an unknown or already seen one gives ErrUnknown.
func MarkSeen(ctx context.Context, db *sql.DB, id int64, now time.Time) error {
	res, err := db.ExecContext(ctx, `UPDATE brake_faults SET seen_at = ?, ended_at = COALESCE(ended_at, checked_at)
		WHERE id = ? AND seen_at IS NULL AND (ended_at IS NOT NULL OR checked_at <= ?)`,
		stamp(now), id, stamp(now.Add(-StaleAfter)))
	if err != nil {
		return fmt.Errorf("brakefaults: mark %d seen: %w", id, err)
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	var open bool
	err = db.QueryRowContext(ctx, `SELECT ended_at IS NULL FROM brake_faults WHERE id = ? AND seen_at IS NULL`, id).Scan(&open)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrUnknown
	}
	if err != nil {
		return fmt.Errorf("brakefaults: mark %d seen: %w", id, err)
	}
	if open {
		return ErrStillOpen
	}
	return ErrUnknown
}
