package validation

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// Kind is what a rater says happened to a PR after its merge.
type Kind string

const (
	KindNone   Kind = "none"
	KindFix    Kind = "fix"
	KindRevert Kind = "revert"
	KindReopen Kind = "reopen"
)

// Label is one judgement of a PR.
type Label struct {
	Kind Kind
	At   time.Time
}

// RecordLabel stores the label of PR pr by a rater of kind by. A correction is
// a new record; the newest one counts.
func RecordLabel(ctx context.Context, db *sql.DB, repo, sample string, pr int, k Kind, by telemetry.AnnotatorKind, now time.Time) error {
	return telemetry.RecordScore(ctx, db, telemetry.ScoreRecord{
		Origin: telemetry.Origin{
			Source:     "recovery-label",
			SourceID:   fmt.Sprintf("%s#%d:%s:%s:%s", repo, pr, sample, by, now.Format(time.RFC3339Nano)),
			RecordedAt: now,
		},
		Repo:        repo,
		Name:        ScoreName,
		SubjectKind: telemetry.SubjectPR,
		SubjectID:   strconv.Itoa(pr),
		Label:       string(k),
		Annotator:   by,
	})
}

// Labels returns the newest label per PR of repo by raters of kind by.
func Labels(ctx context.Context, db *sql.DB, repo string, by telemetry.AnnotatorKind) (map[int]Label, error) {
	rows, err := db.QueryContext(ctx, `SELECT subject_id, label, recorded_at FROM scores
		WHERE repo = ? COLLATE NOCASE AND name = ? AND subject_kind = ? AND annotator_kind = ?
		ORDER BY recorded_at, id`, repo, ScoreName, telemetry.SubjectPR, by)
	if err != nil {
		return nil, fmt.Errorf("validation: read labels: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int]Label{}
	for rows.Next() {
		var pr int
		var l Label
		var at string
		if err := rows.Scan(&pr, &l.Kind, &at); err != nil {
			return nil, fmt.Errorf("validation: scan label: %w", err)
		}
		if l.At, err = time.Parse(time.RFC3339, at); err != nil {
			return nil, fmt.Errorf("validation: label of PR %d: %w", pr, err)
		}
		out[pr] = l
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("validation: read labels: %w", err)
	}
	return out, nil
}
