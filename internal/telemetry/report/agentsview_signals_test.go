package report

import (
	"context"
	"database/sql"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// frictionKinds are the six friction dimensions collect writes, in its order.
var frictionKinds = []string{"tool_failure", "tool_retry", "edit_churn", "compaction", "mid_task_compaction", "failure_streak"}

// addKeyedAgentsviewSession inserts an ended codex session of repo the way collect stores an agentsview
// session: no trajectory, unlinked_reason harness_not_linked.
func (f *fixture) addKeyedAgentsviewSession(repo, key string) int64 {
	f.t.Helper()
	return f.exec(`INSERT INTO sessions (source, source_id, recorded_at, repo, harness, session_key,
		transcript_path, unlinked_reason, started_at, ended_at)
		VALUES ('agentsview', ?, ?, ?, 'codex', ?, 'agentsview:x', 'harness_not_linked', ?, ?)`,
		f.sourceID(), stampOf(t0), repo, key, stampOf(t0), stampOf(at(5)))
}

// scoreAgentsview writes the grade and the six friction counts base+1 … base+6 on session id.
func scoreAgentsview(t *testing.T, db *sql.DB, repo string, id int64, grade string, base int, when time.Time) {
	t.Helper()
	subject := strconv.FormatInt(id, 10)
	rec := func(name, dim string) telemetry.ScoreRecord {
		return telemetry.ScoreRecord{
			Origin: telemetry.Origin{Source: "agentsview", SourceID: repo + ":" + subject + ":" + name + ":" + dim, RecordedAt: when},
			Repo:   repo, Name: name, Dimension: dim, SubjectKind: telemetry.SubjectSession, SubjectID: subject,
			Annotator: telemetry.AnnotatorCode,
		}
	}
	g := rec("agentsview.health_grade", "")
	g.Label = grade
	recs := []telemetry.ScoreRecord{g}
	for i, k := range frictionKinds {
		r := rec("agentsview.friction", k)
		v := float64(base + i + 1)
		r.Value = &v
		recs = append(recs, r)
	}
	if err := telemetry.RecordScores(context.Background(), db, recs); err != nil {
		t.Fatalf("RecordScores: %v", err)
	}
}

func wantFriction(base int) []FrictionCount {
	out := make([]FrictionCount, 0, len(frictionKinds))
	for i, k := range frictionKinds {
		out = append(out, FrictionCount{Kind: k, N: base + i + 1})
	}
	return out
}

func TestCoverageListsAgentsviewSignalsOfUnlinkedSessions(t *testing.T) {
	db, f := newFixture(t)
	old := f.addKeyedAgentsviewSession("o/r", "old1")
	recent := f.addKeyedAgentsviewSession("o/r", "new1")
	other := f.addKeyedAgentsviewSession("o/other", "x1")
	f.addKeyedAgentsviewSession("o/r", "unscored")
	scoreAgentsview(t, db, "o/r", old, "B", 0, at(10))
	scoreAgentsview(t, db, "o/r", recent, "F", 10, at(20))
	scoreAgentsview(t, db, "o/other", other, "A", 20, at(30))

	got := coverage(t, db, "o/r").AgentsviewSessions
	want := []AgentsviewSession{
		{Repo: "o/r", Session: "new1", Harness: "codex", Grade: "F", Friction: wantFriction(10), Origin: "agentsview"},
		{Repo: "o/r", Session: "old1", Harness: "codex", Grade: "B", Friction: wantFriction(0), Origin: "agentsview"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("agentsview sessions of o/r =\n%+v\nwant\n%+v", got, want)
	}
	if all := coverage(t, db, "").AgentsviewSessions; len(all) != 3 || all[0].Repo != "o/other" {
		t.Errorf("agentsview sessions of every repo = %+v, want 3 with o/other first", all)
	}
}

func TestCoverageHasNoAgentsviewSignalsWithoutRecords(t *testing.T) {
	db, f := newFixture(t)
	f.addKeyedAgentsviewSession("o/r", "unscored")
	if got := coverage(t, db, "o/r").AgentsviewSessions; got != nil {
		t.Errorf("agentsview sessions = %+v, want nil without score records", got)
	}
}

func TestCoverageSkipsAgentsviewSignalsWithoutScoreTables(t *testing.T) {
	db, f := newFixture(t)
	f.addKeyedAgentsviewSession("o/r", "s1")
	for _, tbl := range []string{"scores", "score_config_subjects", "score_config_labels", "score_configs"} {
		f.exec(`DROP TABLE ` + tbl)
	}
	if got := coverage(t, db, "o/r").AgentsviewSessions; got != nil {
		t.Errorf("agentsview sessions = %+v, want nil without the score tables", got)
	}
}
