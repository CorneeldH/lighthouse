// Package backlogjudge holds the backlog milestone suggestions of #439: the stored last valid
// judgment and the slot that lets one judgment run per repo at a time.
package backlogjudge

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// StaleAfter is the age after which a running slot counts as abandoned (twice the judgment timeout).
const StaleAfter = 10 * time.Minute

// timeFormat is fixed-width UTC, so string order is chronological order.
const timeFormat = "2006-01-02T15:04:05.000000000Z"

const staleError = "previous judgment did not finish"

// ErrLostSlot means the slot was taken over by another run before Release.
var ErrLostSlot = errors.New("backlog judgment slot was taken over")

// Stored is the last valid judgment of a repo.
type Stored struct {
	Repo, GeneratedAt, Model string
	Payload                  []byte
}

// State is the judgment slot of a repo as a reader sees it.
type State struct {
	Running                          bool
	StartedAt, FinishedAt, LastError string
}

// Claim is a taken slot; StartedAt is the owner token.
type Claim struct{ Repo, StartedAt string }

func stamp(t time.Time) string { return t.UTC().Format(timeFormat) }

// TakeSlot claims the slot of repo. ok is false when another run holds it; a database error is an
// err, never ok=false.
func TakeSlot(ctx context.Context, db *sql.DB, repo string, now time.Time) (Claim, bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Claim{}, false, fmt.Errorf("take backlog slot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO backlog_judgment (repo, state) VALUES (?, 'idle')`, repo); err != nil {
		return Claim{}, false, fmt.Errorf("take backlog slot: %w", err)
	}
	started := stamp(now)
	res, err := tx.ExecContext(ctx, `UPDATE backlog_judgment SET state = 'running', started_at = ?
		WHERE repo = ? AND (state <> 'running' OR started_at < ?)`, started, repo, stamp(now.Add(-StaleAfter)))
	if err != nil {
		return Claim{}, false, fmt.Errorf("take backlog slot: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Claim{}, false, fmt.Errorf("take backlog slot: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Claim{}, false, fmt.Errorf("take backlog slot: %w", err)
	}
	if n != 1 {
		return Claim{}, false, nil
	}
	return Claim{Repo: repo, StartedAt: started}, true, nil
}

// Release frees the slot and, when save is set, replaces the stored suggestions, in one
// transaction and only while the slot still carries the token of c. It runs to the end even when
// ctx is cancelled. A save.Repo that differs from c.Repo returns an error and leaves the slot
// running until StaleAfter.
func Release(ctx context.Context, db *sql.DB, c Claim, now time.Time, lastErr string, save *Stored) error {
	if err := checkSaveRepo(c, save); err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("release backlog slot: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE backlog_judgment SET state = 'idle', finished_at = ?, last_error = ?
		WHERE repo = ? AND state = 'running' AND started_at = ?`, stamp(now), lastErr, c.Repo, c.StartedAt)
	if err != nil {
		return fmt.Errorf("release backlog slot: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("release backlog slot: %w", err)
	}
	if n != 1 {
		return ErrLostSlot
	}
	if save != nil {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO backlog_suggestions (repo, generated_at, model, payload)
			VALUES (?, ?, ?, ?)`, c.Repo, save.GeneratedAt, save.Model, string(save.Payload)); err != nil {
			return fmt.Errorf("save backlog suggestions: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("release backlog slot: %w", err)
	}
	return nil
}

func checkSaveRepo(c Claim, save *Stored) error {
	if save != nil && save.Repo != "" && save.Repo != c.Repo {
		return fmt.Errorf("save backlog suggestions: repo %q differs from the claim repo %q", save.Repo, c.Repo)
	}
	return nil
}

// Load returns the last valid judgment of repo; ok is false when there is none.
func Load(ctx context.Context, db *sql.DB, repo string) (Stored, bool, error) {
	s := Stored{Repo: repo}
	var payload string
	err := db.QueryRowContext(ctx, `SELECT generated_at, model, payload FROM backlog_suggestions WHERE repo = ?`, repo).
		Scan(&s.GeneratedAt, &s.Model, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return Stored{}, false, nil
	}
	if err != nil {
		return Stored{}, false, fmt.Errorf("load backlog suggestions: %w", err)
	}
	s.Payload = []byte(payload)
	return s, true, nil
}

// ReadState reads the slot of repo; a running slot older than StaleAfter reads as not running.
func ReadState(ctx context.Context, db *sql.DB, repo string, now time.Time) (State, error) {
	var state string
	var st State
	err := db.QueryRowContext(ctx, `SELECT state, started_at, finished_at, last_error FROM backlog_judgment WHERE repo = ?`, repo).
		Scan(&state, &st.StartedAt, &st.FinishedAt, &st.LastError)
	if errors.Is(err, sql.ErrNoRows) {
		return State{}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("read backlog judgment state: %w", err)
	}
	if state == "running" {
		if st.StartedAt < stamp(now.Add(-StaleAfter)) {
			st.LastError = staleError
		} else {
			st.Running = true
		}
	}
	return st, nil
}
