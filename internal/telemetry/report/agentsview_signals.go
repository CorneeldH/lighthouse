package report

// This file reads the session signals of agentsview (#832): the health grade and the friction
// counts collect writes as score records on a sessions row. An agentsview session is stored with
// unlinked_reason harness_not_linked and no trajectory, so neither the trajectory detail nor
// Trajectory.Scores carries them; this read joins the records to their sessions row directly and
// never asks for a trajectory_id.

import (
	"context"
	"database/sql"
	"fmt"
)

// The source and the score names of the agentsview session signals (migration 0048).
const (
	agentsviewOrigin      = "agentsview"
	agentsviewGradeScore  = "agentsview.health_grade"
	agentsviewFrictionKey = "agentsview.friction"
)

// agentsviewSessionLimit caps the list at the most recently scored sessions.
const agentsviewSessionLimit = 50

// FrictionCount is one friction kind of a session with its count.
type FrictionCount struct {
	Kind string `json:"kind"`
	N    int    `json:"n"`
}

// AgentsviewSession is one session with agentsview signals. Origin is always agentsview: the
// grade and the counts are the heuristics of agentsview, not a measurement of lighthouse.
type AgentsviewSession struct {
	Repo     string          `json:"repo"`
	Session  string          `json:"session"`
	Harness  string          `json:"harness"`
	Grade    string          `json:"grade"`
	Friction []FrictionCount `json:"friction"`
	Origin   string          `json:"origin"`
}

// agentsviewSignalsQuery reads every signal record of the last ? scored sessions of repo ("" is
// every repo), newest session first, each session's records in the order they were written.
const agentsviewSignalsQuery = `WITH recent AS (
		SELECT repo, subject_id, MAX(recorded_at) AS at, MAX(id) AS mid FROM scores
		WHERE source = ? AND subject_kind = 'session' AND name IN (?, ?) AND (? = '' OR repo = ?)
		GROUP BY repo, subject_id ORDER BY at DESC, mid DESC LIMIT ?)
	SELECT x.id, x.repo, x.session_key, x.harness, s.name, s.dimension, s.label, s.value
	FROM recent r
	JOIN scores s ON s.repo = r.repo AND s.subject_id = r.subject_id AND s.source = ?
		AND s.subject_kind = 'session' AND s.name IN (?, ?)
	JOIN sessions x ON CAST(x.id AS TEXT) = s.subject_id
	ORDER BY r.at DESC, r.mid DESC, s.id`

// agentsviewSessions lists the sessions of repo with agentsview signals, nil when there are none
// or the database has no score tables.
func agentsviewSessions(ctx context.Context, d *Dataset, db *sql.DB, repo string) ([]AgentsviewSession, error) {
	if len(d.MissingOptional) > 0 {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, agentsviewSignalsQuery,
		agentsviewOrigin, agentsviewGradeScore, agentsviewFrictionKey, repo, repo, agentsviewSessionLimit,
		agentsviewOrigin, agentsviewGradeScore, agentsviewFrictionKey)
	if err != nil {
		return nil, fmt.Errorf("report: read agentsview signals: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []AgentsviewSession
	last := int64(-1)
	for rows.Next() {
		var id int64
		var sig agentsviewSignal
		var sess AgentsviewSession
		if err := rows.Scan(&id, &sess.Repo, &sess.Session, &sess.Harness, &sig.name, &sig.dim, &sig.label, &sig.value); err != nil {
			return nil, fmt.Errorf("report: scan agentsview signal: %w", err)
		}
		if id != last {
			sess.Origin = agentsviewOrigin
			out, last = append(out, sess), id
		}
		sig.apply(&out[len(out)-1])
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("report: read agentsview signals: %w", err)
	}
	return out, nil
}

// agentsviewSignal is one score record of a session: the grade or one friction count.
type agentsviewSignal struct {
	name, dim string
	label     sql.NullString
	value     sql.NullFloat64
}

func (sig agentsviewSignal) apply(s *AgentsviewSession) {
	if sig.name == agentsviewGradeScore {
		s.Grade = sig.label.String
		return
	}
	s.Friction = append(s.Friction, FrictionCount{Kind: sig.dim, N: int(sig.value.Float64)})
}
