package telemetry

// This file holds the writer for score records: one typed measurement of one
// subject, checked against the registration of its name in score_configs.
// Producers register their names in their own migration; this file registers
// none.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
)

// SubjectKind is what a score is about.
type SubjectKind string

const (
	SubjectTrajectory SubjectKind = "trajectory"
	SubjectSession    SubjectKind = "session"
	SubjectRun        SubjectKind = "run"
	SubjectCLIRun     SubjectKind = "cli_run"
	SubjectPR         SubjectKind = "pr"
	SubjectFinding    SubjectKind = "finding"
	SubjectPeriod     SubjectKind = "period"
	SubjectQuestion   SubjectKind = "question"
)

// AnnotatorKind is who gave a score.
type AnnotatorKind string

const (
	AnnotatorCode  AnnotatorKind = "CODE"
	AnnotatorHuman AnnotatorKind = "HUMAN"
	AnnotatorLLM   AnnotatorKind = "LLM"
	AnnotatorAgent AnnotatorKind = "AGENT"
)

// ScoreRecord is one score of the subject (SubjectKind, SubjectID) in Repo.
// Value carries a numeric or boolean score, Label a categorical one; exactly
// one is set. Dimension is empty unless the name requires one.
type ScoreRecord struct {
	Origin
	Repo        string
	Name        string
	Dimension   string
	SubjectKind SubjectKind
	SubjectID   string
	Value       *float64 // numeric, boolean
	Label       string   // categorical
	Annotator   AnnotatorKind
}

type scoreDataType string

const (
	scoreNumeric     scoreDataType = "numeric"
	scoreCategorical scoreDataType = "categorical"
	scoreBoolean     scoreDataType = "boolean"
)

type scoreDimension string

const (
	dimensionNone     scoreDimension = "none"
	dimensionRequired scoreDimension = "required"
)

// scoreConfig is the registration of one score name.
type scoreConfig struct {
	dataType    scoreDataType
	integerOnly bool
	min, max    sql.NullFloat64
	dimension   scoreDimension
	labels      map[string]bool
	subjects    map[SubjectKind]bool
}

var (
	// decimalID is the one spelling of a row id or PR number: no sign, no
	// leading zero, no space.
	decimalID = regexp.MustCompile(`^[1-9][0-9]*$`)
	monthID   = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)
)

// subjectRepo reads the repo of an existing subject, per kind with a table,
// and whether it is the given repo compared without case. Its arguments are
// the repo, then the id.
var subjectRepo = map[SubjectKind]string{
	SubjectTrajectory: `SELECT repo, repo = ? COLLATE NOCASE FROM trajectories WHERE id = ?`,
	SubjectSession:    `SELECT repo, repo = ? COLLATE NOCASE FROM sessions WHERE id = ?`,
	SubjectRun:        `SELECT repo, repo = ? COLLATE NOCASE FROM runs WHERE id = ?`,
	SubjectFinding: `SELECT t.repo, t.repo = ? COLLATE NOCASE FROM findings f
		JOIN trajectories t ON t.id = f.trajectory_id WHERE f.id = ?`,
}

// RecordScore records one score; see RecordScores.
func RecordScore(ctx context.Context, db *sql.DB, s ScoreRecord) error {
	return RecordScores(ctx, db, []ScoreRecord{s})
}

// RecordScores records the scores in one transaction: one invalid record
// refuses the whole batch. A second offering of a (source, source_id) does
// nothing, also when its value differs; a correction takes a new source_id.
func RecordScores(ctx context.Context, db *sql.DB, ss []ScoreRecord) error {
	if len(ss) == 0 {
		return nil
	}
	_, _, err := inTx(ctx, db, func(tx *sql.Tx) (int64, bool, error) {
		for _, s := range ss {
			if err := recordScoreTx(ctx, tx, s); err != nil {
				return 0, false, fmt.Errorf("telemetry: score %q: %w", s.Name, err)
			}
		}
		return 0, false, nil
	})
	return err
}

func recordScoreTx(ctx context.Context, tx *sql.Tx, s ScoreRecord) error {
	if err := s.validate(); err != nil {
		return err
	}
	repo, err := resolveScoreRepo(ctx, tx, s.Repo)
	if err != nil {
		return err
	}
	cfg, err := readScoreConfig(ctx, tx, s.Name)
	if err != nil {
		return err
	}
	if err := cfg.check(s); err != nil {
		return err
	}
	if err := checkSubject(ctx, tx, s.SubjectKind, s.SubjectID, repo); err != nil {
		return err
	}
	var value any
	if s.Value != nil {
		value = *s.Value
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO scores (source, source_id, recorded_at, repo, name,
		dimension, subject_kind, subject_id, value, label, annotator_kind)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (source, source_id) DO NOTHING`,
		s.Source, s.SourceID, stamp(s.RecordedAt), repo, s.Name, s.Dimension, string(s.SubjectKind),
		s.SubjectID, value, nullString(s.Label), string(s.Annotator)); err != nil {
		return fmt.Errorf("insert: %w", err)
	}
	return nil
}

// validate checks the fields that need no registration.
func (s ScoreRecord) validate() error {
	if err := s.Origin.validate(); err != nil {
		return err
	}
	if s.Repo == "" {
		return errors.New("repo is empty")
	}
	switch s.SubjectKind {
	case SubjectTrajectory, SubjectSession, SubjectRun, SubjectCLIRun, SubjectPR, SubjectFinding, SubjectPeriod, SubjectQuestion:
	default:
		return fmt.Errorf("unknown subject kind %q", s.SubjectKind)
	}
	switch s.Annotator {
	case AnnotatorCode, AnnotatorHuman, AnnotatorLLM, AnnotatorAgent:
	default:
		return fmt.Errorf("unknown annotator %q", s.Annotator)
	}
	return nil
}

// resolveScoreRepo returns the spelling of repo already stored, compared
// without case, from trajectories, runs, sessions and scores in that order;
// the first table with a match decides, and an exact match wins over another
// spelling. An unknown repo keeps its own spelling.
func resolveScoreRepo(ctx context.Context, tx *sql.Tx, repo string) (string, error) {
	for _, table := range []string{"trajectories", "runs", "sessions", "scores"} {
		var stored string
		err := tx.QueryRowContext(ctx, `SELECT repo FROM `+table+` WHERE repo = ? COLLATE NOCASE
			ORDER BY repo = ? DESC, id LIMIT 1`, repo, repo).Scan(&stored)
		if err == nil {
			return stored, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("resolve repo in %s: %w", table, err)
		}
	}
	return repo, nil
}

// readScoreConfig reads the registration of name with its labels and
// subject kinds.
func readScoreConfig(ctx context.Context, tx *sql.Tx, name string) (scoreConfig, error) {
	var c scoreConfig
	err := tx.QueryRowContext(ctx, `SELECT data_type, integer_only, min_value, max_value, dimension
		FROM score_configs WHERE name = ?`, name).Scan(&c.dataType, &c.integerOnly, &c.min, &c.max, &c.dimension)
	if errors.Is(err, sql.ErrNoRows) {
		return c, errors.New("unknown score name")
	}
	if err != nil {
		return c, fmt.Errorf("read registration: %w", err)
	}
	labels, err := readNameSet(ctx, tx, `SELECT label FROM score_config_labels WHERE name = ?`, name)
	if err != nil {
		return c, fmt.Errorf("read labels: %w", err)
	}
	subjects, err := readNameSet(ctx, tx, `SELECT subject_kind FROM score_config_subjects WHERE name = ?`, name)
	if err != nil {
		return c, fmt.Errorf("read subject kinds: %w", err)
	}
	c.labels = labels
	c.subjects = make(map[SubjectKind]bool, len(subjects))
	for k := range subjects {
		c.subjects[SubjectKind(k)] = true
	}
	return c, nil
}

// readNameSet returns the first column of query for name as a set.
func readNameSet(ctx context.Context, tx *sql.Tx, query, name string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, query, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	set := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		set[v] = true
	}
	return set, rows.Err()
}

// check holds s against the registration.
func (c scoreConfig) check(s ScoreRecord) error {
	if err := c.checkKind(s); err != nil {
		return err
	}
	if err := c.checkDimension(s.Dimension); err != nil {
		return err
	}
	if !c.subjects[s.SubjectKind] {
		return fmt.Errorf("subject kind %q is not registered for this name", s.SubjectKind)
	}
	return nil
}

// checkKind checks that the value or label fits the data type.
func (c scoreConfig) checkKind(s ScoreRecord) error {
	if s.Value != nil && s.Label != "" {
		return errors.New("value and label are both set; a score takes one")
	}
	if c.dataType == scoreCategorical {
		return c.checkLabel(s)
	}
	if s.Label != "" {
		return fmt.Errorf("label %q on a %s score; it takes a value", s.Label, c.dataType)
	}
	if s.Value == nil {
		return fmt.Errorf("value missing on a %s score", c.dataType)
	}
	return c.checkValue(*s.Value)
}

func (c scoreConfig) checkLabel(s ScoreRecord) error {
	if s.Value != nil {
		return errors.New("value on a categorical score; it takes a label")
	}
	if s.Label == "" {
		return errors.New("label missing on a categorical score")
	}
	if !c.labels[s.Label] {
		return fmt.Errorf("label %q is not registered", s.Label)
	}
	return nil
}

// checkValue checks a numeric or boolean value; NaN and infinity never pass.
func (c scoreConfig) checkValue(v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("value %v is not a finite number", v)
	}
	if c.dataType == scoreBoolean {
		if v != 0 && v != 1 {
			return fmt.Errorf("value %v on a boolean score; want 0 or 1", v)
		}
		return nil
	}
	return c.checkNumeric(v)
}

// checkNumeric checks a finite value against integer_only and the range.
func (c scoreConfig) checkNumeric(v float64) error {
	if c.integerOnly && v != math.Trunc(v) {
		return fmt.Errorf("value %v is not a whole number", v)
	}
	if c.min.Valid && v < c.min.Float64 {
		return fmt.Errorf("value %v is below the minimum %v", v, c.min.Float64)
	}
	if c.max.Valid && v > c.max.Float64 {
		return fmt.Errorf("value %v is above the maximum %v", v, c.max.Float64)
	}
	return nil
}

func (c scoreConfig) checkDimension(d string) error {
	if c.dimension == dimensionRequired && d == "" {
		return errors.New("dimension missing; this name requires one")
	}
	if c.dimension == dimensionNone && d != "" {
		return fmt.Errorf("dimension %q on a name without dimensions", d)
	}
	return nil
}

// checkSubject checks the shape of the subject id and, for a kind with a
// table, that the subject exists in repo (compared without case).
func checkSubject(ctx context.Context, tx *sql.Tx, kind SubjectKind, id, repo string) error {
	if err := checkSubjectShape(kind, id); err != nil {
		return err
	}
	query, ok := subjectRepo[kind]
	if !ok {
		return nil
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return fmt.Errorf("subject %s %q is out of range", kind, id)
	}
	var stored string
	var same bool
	err = tx.QueryRowContext(ctx, query, repo, n).Scan(&stored, &same)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("subject %s %d does not exist", kind, n)
	}
	if err != nil {
		return fmt.Errorf("read subject %s %d: %w", kind, n, err)
	}
	if !same {
		return fmt.Errorf("subject %s %d belongs to %s, not %s", kind, n, stored, repo)
	}
	return nil
}

func checkSubjectShape(kind SubjectKind, id string) error {
	switch kind {
	case SubjectCLIRun, SubjectQuestion:
		if id == "" {
			return errors.New("subject id is empty")
		}
	case SubjectPeriod:
		if !monthID.MatchString(id) {
			return fmt.Errorf("subject period %q is not a month YYYY-MM", id)
		}
	default:
		if !decimalID.MatchString(id) {
			return fmt.Errorf("subject %s %q is not a decimal id above 0", kind, id)
		}
	}
	return nil
}
