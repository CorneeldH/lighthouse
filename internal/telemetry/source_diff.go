package telemetry

// The differences between the transcript parser and agentsview per session (#1086). A pass over
// a session stores the full set; a difference that is gone stays as resolved.

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// SourceDiff is one field on which the parser and agentsview disagree for one session.
type SourceDiff struct {
	Repo, SessionKey, Field, Parser, Agentsview, Explanation string
	FirstSeen, LastSeen                                      time.Time
	ResolvedAt                                               *time.Time
}

// SetSourceDiffs stores the set of differences of one session and marks the session as compared.
// A row that exists keeps its FirstSeen, a row that no longer occurs gets ResolvedAt = at and
// stays, a recurring difference clears ResolvedAt.
func (t *Tx) SetSourceDiffs(ctx context.Context, repo, sessionKey string, diffs []SourceDiff, at time.Time) error {
	if repo == "" || sessionKey == "" {
		return fmt.Errorf("telemetry: source diffs need a repo and session; got %q, %q", repo, sessionKey)
	}
	for _, d := range diffs {
		if d.Field == "" {
			return fmt.Errorf("telemetry: source diff of %s/%s has no field", repo, sessionKey)
		}
	}
	ts := stamp(at)
	if _, err := t.tx.ExecContext(ctx, `UPDATE source_diff SET resolved_at = ? WHERE repo = ? AND session_key = ? AND resolved_at IS NULL`,
		ts, repo, sessionKey); err != nil {
		return fmt.Errorf("telemetry: resolve source diffs: %w", err)
	}
	for _, d := range diffs {
		if _, err := t.tx.ExecContext(ctx, `INSERT INTO source_diff
			(repo, session_key, field, parser_value, agentsview_value, explanation, first_seen, last_seen, resolved_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL)
			ON CONFLICT (repo, session_key, field) DO UPDATE SET parser_value = excluded.parser_value,
				agentsview_value = excluded.agentsview_value, explanation = excluded.explanation,
				last_seen = excluded.last_seen, resolved_at = NULL`,
			repo, sessionKey, d.Field, d.Parser, d.Agentsview, d.Explanation, ts, ts); err != nil {
			return fmt.Errorf("telemetry: set source diff %s: %w", d.Field, err)
		}
	}
	if _, err := t.tx.ExecContext(ctx, `INSERT INTO source_compare (repo, session_key, first_compared, last_compared)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (repo, session_key) DO UPDATE SET last_compared = excluded.last_compared`,
		repo, sessionKey, ts, ts); err != nil {
		return fmt.Errorf("telemetry: mark session compared: %w", err)
	}
	return nil
}

// ReadSourceDiffs reads the open and the resolved differences of a repo.
func ReadSourceDiffs(ctx context.Context, db *sql.DB, repo string) ([]SourceDiff, error) {
	rows, err := db.QueryContext(ctx, `SELECT session_key, field, parser_value, agentsview_value, explanation,
		first_seen, last_seen, resolved_at FROM source_diff WHERE repo = ? ORDER BY session_key, field`, repo)
	if err != nil {
		return nil, fmt.Errorf("telemetry: read source diffs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []SourceDiff
	for rows.Next() {
		d := SourceDiff{Repo: repo}
		var first, last string
		var resolved sql.NullString
		if err := rows.Scan(&d.SessionKey, &d.Field, &d.Parser, &d.Agentsview, &d.Explanation, &first, &last, &resolved); err != nil {
			return nil, fmt.Errorf("telemetry: scan source diff: %w", err)
		}
		if d.FirstSeen, err = time.Parse(time.RFC3339, first); err != nil {
			return nil, fmt.Errorf("telemetry: source diff time %q: %w", first, err)
		}
		if d.LastSeen, err = time.Parse(time.RFC3339, last); err != nil {
			return nil, fmt.Errorf("telemetry: source diff time %q: %w", last, err)
		}
		if resolved.Valid {
			r, err := time.Parse(time.RFC3339, resolved.String)
			if err != nil {
				return nil, fmt.Errorf("telemetry: source diff time %q: %w", resolved.String, err)
			}
			d.ResolvedAt = &r
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("telemetry: read source diffs: %w", err)
	}
	return out, nil
}

// ReadCompared counts the sessions of a repo that were compared and returns the earliest
// comparison time; nil when none was.
func ReadCompared(ctx context.Context, db *sql.DB, repo string) (sessions int, first *time.Time, err error) {
	var min sql.NullString
	if err = db.QueryRowContext(ctx, `SELECT count(*), min(first_compared) FROM source_compare WHERE repo = ?`, repo).
		Scan(&sessions, &min); err != nil {
		return 0, nil, fmt.Errorf("telemetry: read compared: %w", err)
	}
	if min.Valid {
		t, perr := time.Parse(time.RFC3339, min.String)
		if perr != nil {
			return 0, nil, fmt.Errorf("telemetry: compared time %q: %w", min.String, perr)
		}
		first = &t
	}
	return sessions, first, nil
}
