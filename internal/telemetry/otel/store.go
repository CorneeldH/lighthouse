package otel

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

// SessionRef names one session of events: the harness and the session key it reports.
type SessionRef struct{ Harness, SessionKey string }

// Attrs are the lighthouse attributes of a session: per field the last non-empty value
// in time order.
type Attrs struct {
	Issue, RunID int
	ChainPart    string
	Repo         string
}

const (
	eventColumns = "source_id, harness, session_key, at, model, input_tokens, output_tokens, " +
		"cache_read_tokens, cache_write_tokens, cost, issue, run_id, chain_part, version, repo_hint"
	fileColumns = "inode, size, offset, untranslated, ignored"
	// timeLayout is fixed-width UTC, so the TEXT column sorts in time order.
	timeLayout = "2006-01-02T15:04:05.000000000Z"
)

// Save stores the events not stored yet and returns the sessions that got at least one new event.
func Save(ctx context.Context, db *sql.DB, events []Event) (touched []SessionRef, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	seen := map[SessionRef]bool{}
	for _, e := range events {
		fresh, err := insertEvent(ctx, tx, e)
		if err != nil {
			return nil, err
		}
		ref := SessionRef{e.Harness, e.SessionKey}
		if fresh && !seen[ref] {
			seen[ref] = true
			touched = append(touched, ref)
		}
	}
	return touched, tx.Commit()
}

// insertEvent inserts one event and reports whether it was new.
func insertEvent(ctx context.Context, tx *sql.Tx, e Event) (bool, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO otel_events (`+eventColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(source_id) DO NOTHING`,
		e.SourceID, e.Harness, e.SessionKey, e.At.UTC().Format(timeLayout), e.Model,
		e.Tokens.Input, e.Tokens.Output, e.Tokens.CacheRead, e.Tokens.CacheWrite5m, e.Cost,
		e.Issue, e.RunID, e.ChainPart, e.Version, e.Repo)
	if err != nil {
		return false, fmt.Errorf("store otel event %s: %w", e.SourceID, err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// LoadFileState reads the row of otel_files for path; known is false when there is none.
func LoadFileState(ctx context.Context, db *sql.DB, path string) (FileState, bool, error) {
	var s FileState
	err := db.QueryRowContext(ctx, `SELECT `+fileColumns+` FROM otel_files WHERE path = ?`, path).
		Scan(&s.Inode, &s.Size, &s.Offset, &s.Untranslated, &s.Ignored)
	if err == sql.ErrNoRows {
		return FileState{}, false, nil
	}
	return s, err == nil, err
}

// SaveFileState writes the row of otel_files for path, the counters included.
func SaveFileState(ctx context.Context, db *sql.DB, path string, s FileState, checked time.Time) error {
	_, err := db.ExecContext(ctx, `INSERT INTO otel_files (path, `+fileColumns+`, checked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET inode = excluded.inode, size = excluded.size,
		  offset = excluded.offset, untranslated = excluded.untranslated, ignored = excluded.ignored,
		  checked_at = excluded.checked_at`,
		path, s.Inode, s.Size, s.Offset, s.Untranslated, s.Ignored, checked.UTC().Format(timeLayout))
	return err
}

// AllSessions lists every (harness, session key) pair that has events, ordered.
func AllSessions(ctx context.Context, db *sql.DB) ([]SessionRef, error) {
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT harness, session_key FROM otel_events ORDER BY harness, session_key`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []SessionRef
	for rows.Next() {
		var r SessionRef
		if err := rows.Scan(&r.Harness, &r.SessionKey); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// HasSession reports whether otel_events holds events of the session.
func HasSession(ctx context.Context, db *sql.DB, harness, key string) (bool, error) {
	var one int
	err := db.QueryRowContext(ctx, `SELECT 1 FROM otel_events WHERE harness = ? AND session_key = ? LIMIT 1`, harness, key).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// Reading builds the source-neutral reading of one session from its stored events.
func Reading(ctx context.Context, db *sql.DB, ref SessionRef) (r reading.Reading, attrs Attrs, err error) {
	events, err := loadEvents(ctx, db, ref)
	if err != nil {
		return reading.Reading{}, Attrs{}, err
	}
	r.Harness = ref.Harness
	for i, e := range events {
		r.Entries = append(r.Entries, reading.Entry{At: e.At, Type: "assistant", SessionID: ref.SessionKey, Version: e.Version, Issue: e.Issue})
		r.Messages = append(r.Messages, reading.Message{At: e.At, Model: e.Model, Tokens: e.Tokens, Cost: e.Cost})
		if i == 0 {
			r.Started = e.At
		}
		r.Ended = e.At
		attrs = attrs.merge(e)
	}
	return r, attrs, nil
}

// merge takes the non-empty lighthouse attributes of e over the current ones.
func (a Attrs) merge(e Event) Attrs {
	if e.Issue != 0 {
		a.Issue = e.Issue
	}
	if e.RunID != 0 {
		a.RunID = e.RunID
	}
	if e.ChainPart != "" {
		a.ChainPart = e.ChainPart
	}
	if e.Repo != "" {
		a.Repo = e.Repo
	}
	return a
}

// loadEvents reads the events of a session in time order.
func loadEvents(ctx context.Context, db *sql.DB, ref SessionRef) ([]Event, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+eventColumns+` FROM otel_events
		WHERE harness = ? AND session_key = ? ORDER BY at, source_id`, ref.Harness, ref.SessionKey)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Event
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func scanEvent(rows *sql.Rows) (Event, error) {
	var e Event
	var at string
	var cost sql.NullFloat64
	var t telemetry.Tokens
	err := rows.Scan(&e.SourceID, &e.Harness, &e.SessionKey, &at, &e.Model, &t.Input, &t.Output,
		&t.CacheRead, &t.CacheWrite5m, &cost, &e.Issue, &e.RunID, &e.ChainPart, &e.Version, &e.Repo)
	if err != nil {
		return Event{}, err
	}
	e.Tokens = t
	if e.At, err = time.Parse(timeLayout, at); err != nil {
		return Event{}, fmt.Errorf("otel event %s: bad time %q: %w", e.SourceID, at, err)
	}
	if cost.Valid {
		e.Cost = &cost.Float64
	}
	return e, nil
}
