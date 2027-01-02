package cli

import (
	"cmp"
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/agentsview"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// The score names of the session signals of agentsview (#832), registered by migration 0048.
const (
	healthGradeScore = "agentsview.health_grade"
	frictionScore    = "agentsview.friction"
)

// healthGrades are the grades agentsview gives and migration 0048 registers.
var healthGrades = map[string]bool{"A": true, "B": true, "C": true, "D": true, "F": true}

// score writes the signals of a root session that collect.Process just stored. A dry run stores
// no session row and neither does a failed Process, so neither gets a score. A failure is a line
// of its own: a score never fails the pass.
func (p avPass) score(ctx context.Context, root agentsview.Session, processErr error) {
	if p.opt.DryRun || processErr != nil {
		return
	}
	n, err := p.scoreSession(ctx, p.opt.Repo, root)
	if err != nil {
		p.sum.addf("agentsview: score %s: %v", root.ID, err)
		return
	}
	p.sum.Scores += n
}

// scoreSession writes the health grade and the six friction counts of a closed, graded root
// session as score records on its sessions row in repo, in one batch, once: a session already
// scored, or without a row in repo, writes nothing. written is the number of records written.
func (p avPass) scoreSession(ctx context.Context, repo string, root agentsview.Session) (written int, err error) {
	if !scoreable(root) {
		return 0, nil
	}
	key := cmp.Or(root.SourceSessionID, root.ID)
	id, ok, err := p.unscoredSession(ctx, repo, strings.ToLower(strings.TrimSpace(root.Agent)), key)
	if err != nil || !ok {
		return 0, err
	}
	recs := sessionScores(repo, key, strconv.FormatInt(id, 10), root, p.env.Now())
	if err := telemetry.RecordScores(ctx, p.st.DB, recs); err != nil {
		return 0, err
	}
	return len(recs), nil
}

// scoreable reports whether agentsview is done with the session: it ended, its signals are no
// longer pending and it carries a grade lighthouse registers.
func scoreable(root agentsview.Session) bool {
	return !root.EndedAt.IsZero() && root.SignalsPendingSince == "" && healthGrades[root.HealthGrade]
}

// unscoredSession is the sessions id of (harness, key) in repo; ok is false when there is no such
// row or the session already has its grade record.
func (p avPass) unscoredSession(ctx context.Context, repo, harness, key string) (id int64, ok bool, err error) {
	err = telemetry.InTransaction(ctx, p.st.DB, func(tx *telemetry.Tx) (err error) {
		id, ok, err = tx.SessionIDByKey(ctx, harness, key, repo)
		return err
	})
	if err != nil || !ok {
		return 0, false, err
	}
	var scored bool
	err = p.st.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM scores WHERE source = ? AND source_id = ?)`,
		agentsviewSource, scoreSourceID(repo, key, healthGradeScore, "")).Scan(&scored)
	return id, err == nil && !scored, err
}

// sessionScores are the grade record and one friction record per kind, in the order of Counts.
func sessionScores(repo, key, subject string, root agentsview.Session, now time.Time) []telemetry.ScoreRecord {
	rec := func(name, dim string) telemetry.ScoreRecord {
		return telemetry.ScoreRecord{
			Origin: telemetry.Origin{Source: agentsviewSource, SourceID: scoreSourceID(repo, key, name, dim), RecordedAt: now},
			Repo:   repo, Name: name, Dimension: dim, SubjectKind: telemetry.SubjectSession, SubjectID: subject,
			Annotator: telemetry.AnnotatorCode,
		}
	}
	grade := rec(healthGradeScore, "")
	grade.Label = root.HealthGrade
	out := []telemetry.ScoreRecord{grade}
	for _, c := range root.Friction.Counts() {
		r := rec(frictionScore, c.Kind)
		v := float64(c.N)
		r.Value = &v
		out = append(out, r)
	}
	return out
}

// scoreSourceID is <repo-slug>:<session>:<name>:<dimension>, one per record (docs/scores.md).
func scoreSourceID(repo, key, name, dim string) string {
	return repo + ":" + key + ":" + name + ":" + dim
}
