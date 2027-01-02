package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
)

// PRDecision is the decision on one PR at one head commit, for a PR without an issue.
type PRDecision struct {
	Repo     string
	PR       int
	Head     string
	Point    string
	Kind     string
	Decision decision.Decision
	At       time.Time
}

// PutPRDecision stores d, replacing the row of the same (repo, pr, head).
func PutPRDecision(ctx context.Context, db *sql.DB, d PRDecision) error {
	body, err := json.Marshal(d.Decision)
	if err != nil {
		return fmt.Errorf("store: marshal pr decision: %w", err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO pr_decisions (repo, pr, head, point, kind, decision, at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (repo, pr, head) DO UPDATE SET
  point = excluded.point, kind = excluded.kind, decision = excluded.decision, at = excluded.at`,
		d.Repo, d.PR, d.Head, d.Point, d.Kind, string(body), d.At.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("store: put pr decision: %w", err)
	}
	return nil
}

// GetPRDecision returns the decision on repo#pr at head; ok is false when there is none.
func GetPRDecision(ctx context.Context, db *sql.DB, repo string, pr int, head string) (PRDecision, bool, error) {
	d := PRDecision{Repo: repo, PR: pr, Head: head}
	var body, at string
	err := db.QueryRowContext(ctx, `SELECT point, kind, decision, at FROM pr_decisions
WHERE repo = ? AND pr = ? AND head = ?`, repo, pr, head).Scan(&d.Point, &d.Kind, &body, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return PRDecision{}, false, nil
	}
	if err != nil {
		return PRDecision{}, false, fmt.Errorf("store: get pr decision: %w", err)
	}
	if err := json.Unmarshal([]byte(body), &d.Decision); err != nil {
		return PRDecision{}, false, fmt.Errorf("store: parse pr decision: %w", err)
	}
	if d.At, err = time.Parse(time.RFC3339Nano, at); err != nil {
		return PRDecision{}, false, fmt.Errorf("store: parse pr decision time: %w", err)
	}
	return d, true, nil
}
