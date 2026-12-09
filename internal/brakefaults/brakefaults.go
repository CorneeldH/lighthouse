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
// of a node that is no longer in nodes without a recovery notice. A markers detection for a
// node that is not in nodes is ignored. It ends by deleting recovered periods older than
// 30 days that are seen or shorter than threshold.
func Record(ctx context.Context, db *sql.DB, found []Detected, nodes []string, threshold time.Duration, now time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("brakefaults: begin: %w", err)
	}
	if err := recordTx(ctx, tx, found, nodes, threshold, now); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("brakefaults: commit: %w", err)
	}
	return nil
}

type key struct{ brake, node string }

func recordTx(ctx context.Context, tx *sql.Tx, found []Detected, nodes []string, threshold time.Duration, now time.Time) error {
	n := stamp(now)
	have := map[string]bool{}
	for _, id := range nodes {
		have[id] = true
	}
	// Removed nodes first: they are not recovered, so no recovery notice.
	if err := closeWhere(ctx, tx, `ended_at = ?, seen_at = ?`, []any{n, n},
		func(k key) bool { return k.brake == "markers" && !have[k.node] }); err != nil {
		return err
	}
	current := map[key]bool{}
	for _, d := range found {
		if d.Brake == "markers" && !have[d.Node] {
			continue
		}
		current[key{d.Brake, d.Node}] = true
		if err := upsert(ctx, tx, d, n); err != nil {
			return err
		}
	}
	if err := closeWhere(ctx, tx, `ended_at = ?`, []any{n}, func(k key) bool { return !current[k] }); err != nil {
		return err
	}
	return cleanup(ctx, tx, threshold, now)
}

// closeWhere sets the given columns on every open row whose key satisfies pick.
func closeWhere(ctx context.Context, tx *sql.Tx, set string, args []any, pick func(key) bool) error {
	ids, err := openIDs(ctx, tx, pick)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE brake_faults SET `+set+` WHERE id = ?`, append(args[:len(args):len(args)], id)...); err != nil {
			return fmt.Errorf("brakefaults: close: %w", err)
		}
	}
	return nil
}

// openIDs returns the ids of the open rows whose key satisfies pick.
func openIDs(ctx context.Context, tx *sql.Tx, pick func(key) bool) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, brake, node FROM brake_faults WHERE ended_at IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("brakefaults: open rows: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		var k key
		if err := rows.Scan(&id, &k.brake, &k.node); err != nil {
			return nil, fmt.Errorf("brakefaults: scan: %w", err)
		}
		if pick(k) {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("brakefaults: open rows: %w", err)
	}
	return ids, nil
}

// upsert refreshes the open row of d, or opens one.
func upsert(ctx context.Context, tx *sql.Tx, d Detected, n string) error {
	res, err := tx.ExecContext(ctx, `UPDATE brake_faults SET checked_at = ?, reason = ?
		WHERE brake = ? AND node = ? AND ended_at IS NULL`, n, d.Reason, d.Brake, d.Node)
	if err != nil {
		return fmt.Errorf("brakefaults: refresh %s: %w", d.Brake, err)
	}
	if c, _ := res.RowsAffected(); c > 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO brake_faults (brake, node, reason, started_at, checked_at)
		VALUES (?, ?, ?, ?, ?)`, d.Brake, d.Node, d.Reason, n, n); err != nil {
		return fmt.Errorf("brakefaults: open %s: %w", d.Brake, err)
	}
	return nil
}

// cleanup deletes recovered periods ended over 30 days ago that are seen or shorter than threshold.
func cleanup(ctx context.Context, tx *sql.Tx, threshold time.Duration, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM brake_faults
		WHERE ended_at IS NOT NULL AND ended_at < ?
		AND (seen_at IS NOT NULL
			OR CAST(strftime('%s', ended_at) AS INTEGER) - CAST(strftime('%s', started_at) AS INTEGER) < ?)`,
		stamp(now.Add(-retention)), int64(threshold/time.Second)); err != nil {
		return fmt.Errorf("brakefaults: cleanup: %w", err)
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
		f, err := scanFault(rows)
		if err != nil {
			return nil, err
		}
		ok, err := f.qualify(threshold, now)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		f.NodeName = nodeName(f.Node, names)
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("brakefaults: visible: %w", err)
	}
	return out, nil
}

// nodeName is the host.toml name of a node, the id as fallback, "" for no node.
func nodeName(id string, names map[string]string) string {
	if name := names[id]; name != "" {
		return name
	}
	return id
}

func scanFault(rows *sql.Rows) (Fault, error) {
	var f Fault
	var ended sql.NullString
	if err := rows.Scan(&f.ID, &f.Brake, &f.Node, &f.Reason, &f.StartedAt, &f.CheckedAt, &ended); err != nil {
		return f, fmt.Errorf("brakefaults: scan: %w", err)
	}
	f.EndedAt = ended.String
	return f, nil
}

// qualify reports whether the fault is long enough to show, and sets Stale for an open one.
func (f *Fault) qualify(threshold time.Duration, now time.Time) (bool, error) {
	started, err := time.Parse(time.RFC3339, f.StartedAt)
	if err != nil {
		return false, fmt.Errorf("brakefaults: fault %d started_at: %w", f.ID, err)
	}
	if f.EndedAt != "" {
		e, err := time.Parse(time.RFC3339, f.EndedAt)
		if err != nil {
			return false, fmt.Errorf("brakefaults: fault %d ended_at: %w", f.ID, err)
		}
		return e.Sub(started) >= threshold, nil
	}
	checked, err := time.Parse(time.RFC3339, f.CheckedAt)
	if err != nil {
		return false, fmt.Errorf("brakefaults: fault %d checked_at: %w", f.ID, err)
	}
	f.Stale = now.Sub(checked) >= StaleAfter
	return now.Sub(started) >= threshold, nil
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
	// A tick may write between the UPDATE and this SELECT: the worst case is ErrUnknown instead
	// of ErrStillOpen. Nothing is written either way.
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
