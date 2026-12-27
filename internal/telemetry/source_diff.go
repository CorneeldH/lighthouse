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
	Repo        string     `json:"repo"`
	SessionKey  string     `json:"session_key"`
	Field       string     `json:"field"`
	Parser      string     `json:"parser"`
	Agentsview  string     `json:"agentsview"`
	Explanation string     `json:"explanation"`
	FirstSeen   time.Time  `json:"first_seen"`
	LastSeen    time.Time  `json:"last_seen"`
	ResolvedAt  *time.Time `json:"resolved_at"`
}

// SetSourceDiffs stores the set of differences of one session and marks the session as compared.
// A row that exists keeps its FirstSeen, a row that no longer occurs gets ResolvedAt = at and
// stays, a recurring difference clears ResolvedAt.
func (t *Tx) SetSourceDiffs(ctx context.Context, repo, sessionKey string, diffs []SourceDiff, at time.Time) error {
	if err := checkDiffKey(repo, sessionKey, diffs); err != nil {
		return err
	}
	ts := stamp(at)
	if _, err := t.tx.ExecContext(ctx, `UPDATE source_diff SET resolved_at = ? WHERE repo = ? AND session_key = ? AND resolved_at IS NULL`,
		ts, repo, sessionKey); err != nil {
		return fmt.Errorf("telemetry: resolve source diffs: %w", err)
	}
	for _, d := range diffs {
		if err := t.upsertSourceDiff(ctx, repo, sessionKey, d, ts); err != nil {
			return err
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

func checkDiffKey(repo, sessionKey string, diffs []SourceDiff) error {
	if repo == "" || sessionKey == "" {
		return fmt.Errorf("telemetry: source diffs need a repo and session; got %q, %q", repo, sessionKey)
	}
	for _, d := range diffs {
		if d.Field == "" {
			return fmt.Errorf("telemetry: source diff of %s/%s has no field", repo, sessionKey)
		}
	}
	return nil
}

func (t *Tx) upsertSourceDiff(ctx context.Context, repo, sessionKey string, d SourceDiff, ts string) error {
	if _, err := t.tx.ExecContext(ctx, `INSERT INTO source_diff
		(repo, session_key, field, parser_value, agentsview_value, explanation, first_seen, last_seen, resolved_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL)
		ON CONFLICT (repo, session_key, field) DO UPDATE SET parser_value = excluded.parser_value,
			agentsview_value = excluded.agentsview_value, explanation = excluded.explanation,
			last_seen = excluded.last_seen, resolved_at = NULL`,
		repo, sessionKey, d.Field, d.Parser, d.Agentsview, d.Explanation, ts, ts); err != nil {
		return fmt.Errorf("telemetry: set source diff %s: %w", d.Field, err)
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
		d, err := scanSourceDiff(rows)
		if err != nil {
			return nil, err
		}
		d.Repo = repo
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("telemetry: read source diffs: %w", err)
	}
	return out, nil
}

func scanSourceDiff(rows *sql.Rows) (SourceDiff, error) {
	var d SourceDiff
	var first, last string
	var resolved sql.NullString
	if err := rows.Scan(&d.SessionKey, &d.Field, &d.Parser, &d.Agentsview, &d.Explanation, &first, &last, &resolved); err != nil {
		return d, fmt.Errorf("telemetry: scan source diff: %w", err)
	}
	var err error
	if d.FirstSeen, err = parseDiffTime(first); err != nil {
		return d, err
	}
	if d.LastSeen, err = parseDiffTime(last); err != nil {
		return d, err
	}
	if resolved.Valid {
		r, err := parseDiffTime(resolved.String)
		if err != nil {
			return d, err
		}
		d.ResolvedAt = &r
	}
	return d, nil
}

func parseDiffTime(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("telemetry: source diff time %q: %w", s, err)
	}
	return t, nil
}

// ReadCompared counts the sessions of a repo that were compared and returns the earliest
// comparison time; nil when none was.
func ReadCompared(ctx context.Context, db *sql.DB, repo string) (sessions int, first *time.Time, err error) {
	var earliest sql.NullString
	if err = db.QueryRowContext(ctx, `SELECT count(*), min(first_compared) FROM source_compare WHERE repo = ?`, repo).
		Scan(&sessions, &earliest); err != nil {
		return 0, nil, fmt.Errorf("telemetry: read compared: %w", err)
	}
	if !earliest.Valid {
		return sessions, nil, nil
	}
	t, err := time.Parse(time.RFC3339, earliest.String)
	if err != nil {
		return 0, nil, fmt.Errorf("telemetry: compared time %q: %w", earliest.String, err)
	}
	return sessions, &t, nil
}
