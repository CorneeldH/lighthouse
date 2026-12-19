package report

// This file reads score records without Load: per subject, per recent subject
// of one source, and as a series of one name. Readers compare repo exactly and
// validate nothing; RecordScore checked every record when it was written.

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// Score is one scores row with the data_type of its registration. Value is set
// for a numeric or boolean score, Label for a categorical one.
type Score struct {
	ID                    int64
	Source, SourceID      string
	RecordedAt            time.Time
	Repo, Name, Dimension string
	SubjectKind           telemetry.SubjectKind
	SubjectID             string
	Value                 *float64
	Label                 string
	Annotator             telemetry.AnnotatorKind
	DataType              string // data_type of the registration
}

// Subject is one subject with its score records.
type Subject struct {
	Kind   telemetry.SubjectKind
	ID     string
	Scores []Score
}

// scoreColumns are the columns of Score, in the order scanScore reads them.
const scoreColumns = `s.id, s.source, s.source_id, s.recorded_at, s.repo, s.name, s.dimension,
	s.subject_kind, s.subject_id, s.value, s.label, s.annotator_kind, c.data_type`

// scoreFrom joins each record to its registration for data_type.
const scoreFrom = ` FROM scores s JOIN score_configs c ON c.name = s.name`

// scoreSelect selects every column of Score; callers add WHERE and ORDER BY.
const scoreSelect = `SELECT ` + scoreColumns + scoreFrom

// scanScore scans the columns of scoreSelect, then extra.
func scanScore(rows *sql.Rows, extra ...any) (Score, error) {
	var s Score
	var recorded string
	var value sql.NullFloat64
	var label sql.NullString
	dest := append([]any{&s.ID, &s.Source, &s.SourceID, &recorded, &s.Repo, &s.Name, &s.Dimension,
		&s.SubjectKind, &s.SubjectID, &value, &label, &s.Annotator, &s.DataType}, extra...)
	if err := rows.Scan(dest...); err != nil {
		return Score{}, err
	}
	t, err := parseTime(recorded)
	if err != nil {
		return Score{}, err
	}
	s.RecordedAt = t.UTC()
	if value.Valid {
		s.Value = &value.Float64
	}
	s.Label = label.String
	return s, nil
}

// queryScores runs scoreSelect with tail and returns the rows in order.
func queryScores(ctx context.Context, db *sql.DB, tail string, args ...any) ([]Score, error) {
	rows, err := db.QueryContext(ctx, scoreSelect+" "+tail, args...)
	if err != nil {
		return nil, fmt.Errorf("report: read scores: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Score
	for rows.Next() {
		s, err := scanScore(rows)
		if err != nil {
			return nil, fmt.Errorf("report: scan score: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("report: read scores: %w", err)
	}
	return out, nil
}

func checkLimit(limit int) error {
	if limit < 1 {
		return fmt.Errorf("report: limit %d is below 1", limit)
	}
	return nil
}

// ScoresFor returns every record of the subject (kind, id) in repo, oldest first.
func ScoresFor(ctx context.Context, db *sql.DB, repo string, kind telemetry.SubjectKind, id string) ([]Score, error) {
	return queryScores(ctx, db, `WHERE s.repo = ? AND s.subject_kind = ? AND s.subject_id = ?
		ORDER BY s.recorded_at, s.id`, repo, string(kind), id)
}

// RecentSubjects returns the last limit subjects of kind in repo with a record
// of source, newest first by their newest recorded_at (tie: highest id), each
// with all its records of source.
func RecentSubjects(ctx context.Context, db *sql.DB, repo, source string, kind telemetry.SubjectKind, limit int) ([]Subject, error) {
	if err := checkLimit(limit); err != nil {
		return nil, err
	}
	ids, err := recentSubjectIDs(ctx, db, repo, source, kind, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Subject, 0, len(ids))
	for _, id := range ids {
		scores, err := queryScores(ctx, db, `WHERE s.repo = ? AND s.source = ? AND s.subject_kind = ?
			AND s.subject_id = ? ORDER BY s.recorded_at, s.id`, repo, source, string(kind), id)
		if err != nil {
			return nil, err
		}
		out = append(out, Subject{Kind: kind, ID: id, Scores: scores})
	}
	return out, nil
}

func recentSubjectIDs(ctx context.Context, db *sql.DB, repo, source string, kind telemetry.SubjectKind, limit int) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT subject_id FROM scores
		WHERE repo = ? AND source = ? AND subject_kind = ?
		GROUP BY subject_id ORDER BY MAX(recorded_at) DESC, MAX(id) DESC LIMIT ?`,
		repo, source, string(kind), limit)
	if err != nil {
		return nil, fmt.Errorf("report: read recent subjects: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("report: scan subject: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("report: read recent subjects: %w", err)
	}
	return ids, nil
}

// ScoreSeries returns the last limit records of name on subjects of kind in
// repo, every dimension, newest first: by month for period, by recorded_at
// otherwise, with id as tiebreak.
func ScoreSeries(ctx context.Context, db *sql.DB, repo, name string, kind telemetry.SubjectKind, limit int) ([]Score, error) {
	if err := checkLimit(limit); err != nil {
		return nil, err
	}
	order := `s.recorded_at DESC, s.id DESC`
	if kind == telemetry.SubjectPeriod {
		order = `s.subject_id DESC, s.id DESC`
	}
	return queryScores(ctx, db, `WHERE s.repo = ? AND s.name = ? AND s.subject_kind = ?
		ORDER BY `+order+` LIMIT ?`, repo, name, string(kind), limit)
}
