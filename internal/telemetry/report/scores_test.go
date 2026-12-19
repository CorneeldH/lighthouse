package report

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// everyKind is every subject kind a score name may hang on.
var everyKind = []telemetry.SubjectKind{
	telemetry.SubjectTrajectory, telemetry.SubjectSession, telemetry.SubjectRun, telemetry.SubjectCLIRun,
	telemetry.SubjectPR, telemetry.SubjectFinding, telemetry.SubjectPeriod,
}

// registerScore registers name as a numeric score without dimension on every subject kind.
func (f *fixture) registerScore(name string) {
	f.t.Helper()
	f.exec(`INSERT INTO score_configs (name, data_type, dimension, description) VALUES (?, 'numeric', 'none', 'test')`, name)
	for _, k := range everyKind {
		f.exec(`INSERT INTO score_config_subjects (name, subject_kind) VALUES (?, ?)`, name, string(k))
	}
}

// scoreAt is a score of value 1 by code, from source, recorded at when.
type scoreAt struct {
	repo, name, source string
	kind               telemetry.SubjectKind
	id                 string
	when               time.Time
}

// addScore writes s through telemetry.RecordScore and returns its source id.
func (f *fixture) addScore(s scoreAt) string {
	f.t.Helper()
	one := 1.0
	sid := f.sourceID()
	err := telemetry.RecordScore(context.Background(), f.db, telemetry.ScoreRecord{
		Origin: telemetry.Origin{Source: s.source, SourceID: sid, RecordedAt: s.when},
		Repo:   s.repo, Name: s.name, SubjectKind: s.kind, SubjectID: s.id,
		Value: &one, Annotator: telemetry.AnnotatorCode,
	})
	if err != nil {
		f.t.Fatalf("RecordScore %+v: %v", s, err)
	}
	return sid
}

func idOf(n int64) string { return strconv.FormatInt(n, 10) }

func sourceIDs(ss []Score) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = s.SourceID
	}
	return out
}

func subjectIDs(ss []Subject) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = s.ID
	}
	return out
}

func TestScoresForPerKind(t *testing.T) {
	db, f := newFixture(t)
	f.registerScore("test.x")
	tid := f.addTrajectory("o/a", 1)
	run := f.addRun(tid, "standard", at(0), at(10))
	session := f.addSession(tid, "claude-code", "standard", at(0), at(10))
	f.addFinding(tid, "plan_review", "k1", "major", "", "/r/x/record.json")
	var finding int64
	if err := db.QueryRow(`SELECT id FROM findings WHERE trajectory_id = ?`, tid).Scan(&finding); err != nil {
		t.Fatal(err)
	}
	local := time.FixedZone("plus2", 2*3600)
	subjects := map[telemetry.SubjectKind]string{
		telemetry.SubjectTrajectory: idOf(tid), telemetry.SubjectRun: idOf(run),
		telemetry.SubjectSession: idOf(session), telemetry.SubjectCLIRun: "cli-o-a-1",
		telemetry.SubjectPR: "7", telemetry.SubjectFinding: idOf(finding), telemetry.SubjectPeriod: "2026-03",
	}
	want := map[telemetry.SubjectKind]string{}
	for kind, id := range subjects {
		want[kind] = f.addScore(scoreAt{repo: "o/a", name: "test.x", source: "fx", kind: kind, id: id, when: at(5).In(local)})
	}
	for kind, id := range subjects {
		got, err := ScoresFor(context.Background(), db, "o/a", kind, id)
		if err != nil {
			t.Fatalf("ScoresFor %s %s: %v", kind, id, err)
		}
		if len(got) != 1 {
			t.Fatalf("ScoresFor %s %s = %v, want only %s", kind, id, sourceIDs(got), want[kind])
		}
		checkScore(t, got[0], Score{Source: "fx", SourceID: want[kind], RecordedAt: at(5), Repo: "o/a",
			Name: "test.x", SubjectKind: kind, SubjectID: id, Annotator: telemetry.AnnotatorCode, DataType: "numeric"})
	}
}

// checkScore compares got with want, ignoring ID and Value; Value must be 1
// and RecordedAt in UTC.
func checkScore(t *testing.T, got, want Score) {
	t.Helper()
	if got.Value == nil || *got.Value != 1 {
		t.Errorf("%s: Value %v, want 1", want.SubjectKind, got.Value)
	}
	if got.RecordedAt.Location() != time.UTC {
		t.Errorf("%s: RecordedAt %v is not in UTC", want.SubjectKind, got.RecordedAt)
	}
	got.ID, got.Value = 0, nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %+v, want %+v", want.SubjectKind, got, want)
	}
}

func TestScoresForSeparatesRepos(t *testing.T) {
	db, f := newFixture(t)
	f.registerScore("test.x")
	a := f.addScore(scoreAt{repo: "o/a", name: "test.x", source: "fx", kind: telemetry.SubjectPeriod, id: "2026-03", when: at(0)})
	b := f.addScore(scoreAt{repo: "o/b", name: "test.x", source: "fx", kind: telemetry.SubjectPeriod, id: "2026-03", when: at(0)})
	for repo, want := range map[string]string{"o/a": a, "o/b": b} {
		got, err := ScoresFor(context.Background(), db, repo, telemetry.SubjectPeriod, "2026-03")
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(sourceIDs(got), []string{want}) {
			t.Errorf("%s: %v, want [%s]", repo, sourceIDs(got), want)
		}
	}
}

func TestRecentSubjects(t *testing.T) {
	db, f := newFixture(t)
	f.registerScore("design.round")
	f.registerScore("mutation.score")
	tid := f.addTrajectory("o/a", 1)
	var runs []string
	for i := range 5 {
		runs = append(runs, idOf(f.addRun(tid, "standard", at(i), at(i+1))))
	}
	design := func(id string, when time.Time) string {
		return f.addScore(scoreAt{repo: "o/a", name: "design.round", source: "design", kind: telemetry.SubjectRun, id: id, when: when})
	}
	design(runs[0], at(10))
	design(runs[1], at(20))
	early := design(runs[2], at(30))
	late := design(runs[2], at(31))
	// runs[3] and runs[4] share a recorded_at: the later id is newer.
	tie3 := design(runs[3], at(40))
	tie4 := design(runs[4], at(40))
	// A newer mutation record on a design run is not one of its records.
	f.addScore(scoreAt{repo: "o/a", name: "mutation.score", source: "mutation", kind: telemetry.SubjectRun, id: runs[2], when: at(90)})
	mutationRun := idOf(f.addRun(tid, "standard", at(50), at(51)))
	f.addScore(scoreAt{repo: "o/a", name: "mutation.score", source: "mutation", kind: telemetry.SubjectRun, id: mutationRun, when: at(99)})
	f.addScore(scoreAt{repo: "o/a", name: "design.round", source: "design", kind: telemetry.SubjectCLIRun, id: "cli-o-a-1", when: at(98)})

	got, err := RecentSubjects(context.Background(), db, "o/a", "design", telemetry.SubjectRun, 3)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{runs[4], runs[3], runs[2]}; !slices.Equal(subjectIDs(got), want) {
		t.Fatalf("subjects %v, want %v", subjectIDs(got), want)
	}
	wantScores := [][]string{{tie4}, {tie3}, {early, late}}
	for i, s := range got {
		if s.Kind != telemetry.SubjectRun {
			t.Errorf("subject %s: kind %s", s.ID, s.Kind)
		}
		ids := sourceIDs(s.Scores)
		slices.Sort(ids)
		want := slices.Clone(wantScores[i])
		slices.Sort(want)
		if !slices.Equal(ids, want) {
			t.Errorf("subject %s: scores %v, want %v", s.ID, ids, want)
		}
	}
}

func TestScoreSeries(t *testing.T) {
	db, f := newFixture(t)
	f.registerScore("design.p90")
	tid := f.addTrajectory("o/a", 1)
	run := idOf(f.addRun(tid, "standard", at(0), at(1)))
	// Twelve months written in one batch with one recorded_at, newest month
	// first, so the highest id is the oldest month and id order is not the answer.
	var months []string
	for m := 12; m >= 1; m-- {
		month := fmt.Sprintf("2025-%02d", m)
		months = append(months, month)
		f.addScore(scoreAt{repo: "o/a", name: "design.p90", source: "design", kind: telemetry.SubjectPeriod, id: month, when: at(0)})
	}
	f.addScore(scoreAt{repo: "o/b", name: "design.p90", source: "design", kind: telemetry.SubjectPeriod, id: "2026-01", when: at(0)})
	newerRun := f.addScore(scoreAt{repo: "o/a", name: "design.p90", source: "design", kind: telemetry.SubjectRun, id: run, when: at(60)})

	got, err := ScoreSeries(context.Background(), db, "o/a", "design.p90", telemetry.SubjectPeriod, 3)
	if err != nil {
		t.Fatal(err)
	}
	var gotMonths []string
	for _, s := range got {
		gotMonths = append(gotMonths, s.SubjectID)
	}
	if want := []string{"2025-12", "2025-11", "2025-10"}; !slices.Equal(gotMonths, want) {
		t.Errorf("period series %v, want %v", gotMonths, want)
	}

	all, err := ScoreSeries(context.Background(), db, "o/a", "design.p90", telemetry.SubjectPeriod, 100)
	if err != nil {
		t.Fatal(err)
	}
	var allMonths []string
	for _, s := range all {
		allMonths = append(allMonths, s.SubjectID)
	}
	if !slices.Equal(allMonths, months) {
		t.Errorf("period series of o/a %v, want %v (no run, no o/b)", allMonths, months)
	}

	tiedA := f.addScore(scoreAt{repo: "o/a", name: "design.p90", source: "design", kind: telemetry.SubjectRun, id: run, when: at(30)})
	tiedB := f.addScore(scoreAt{repo: "o/a", name: "design.p90", source: "design", kind: telemetry.SubjectRun, id: run, when: at(30)})
	runs, err := ScoreSeries(context.Background(), db, "o/a", "design.p90", telemetry.SubjectRun, 10)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{newerRun, tiedB, tiedA}; !slices.Equal(sourceIDs(runs), want) {
		t.Errorf("run series %v, want %v", sourceIDs(runs), want)
	}
}

func TestReadersRejectLimit(t *testing.T) {
	db, _ := newFixture(t)
	ctx := context.Background()
	for _, limit := range []int{0, -1} {
		if _, err := RecentSubjects(ctx, db, "o/a", "design", telemetry.SubjectRun, limit); err == nil {
			t.Errorf("RecentSubjects limit %d: no error", limit)
		}
		if _, err := ScoreSeries(ctx, db, "o/a", "design.p90", telemetry.SubjectPeriod, limit); err == nil {
			t.Errorf("ScoreSeries limit %d: no error", limit)
		}
	}
}

func scoreKinds(ss []Score) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = string(s.SubjectKind)
	}
	slices.Sort(out)
	return out
}

func TestLoadAttachesScores(t *testing.T) {
	db, f := newFixture(t)
	f.registerScore("test.x")
	a := f.addTrajectory("o/a", 1)
	run := f.addRun(a, "standard", at(0), at(10))
	session := f.addSession(a, "claude-code", "standard", at(0), at(10))
	f.addFinding(a, "plan_review", "k1", "major", "", "/r/x/record.json")
	var finding int64
	if err := db.QueryRow(`SELECT id FROM findings WHERE trajectory_id = ?`, a).Scan(&finding); err != nil {
		t.Fatal(err)
	}
	f.addRecovery(a, 7, "none", at(20), nil)
	samePR := f.addTrajectory("o/a", 2)
	f.addRecovery(samePR, 7, "none", at(20), nil)
	otherRepo := f.addTrajectory("o/b", 3)
	f.addRecovery(otherRepo, 7, "none", at(20), nil)

	score := func(kind telemetry.SubjectKind, id string) {
		f.addScore(scoreAt{repo: "o/a", name: "test.x", source: "fx", kind: kind, id: id, when: at(30)})
	}
	score(telemetry.SubjectTrajectory, idOf(a))
	score(telemetry.SubjectRun, idOf(run))
	score(telemetry.SubjectSession, idOf(session))
	score(telemetry.SubjectFinding, idOf(finding))
	score(telemetry.SubjectPR, "7")
	score(telemetry.SubjectPeriod, "2026-03")
	score(telemetry.SubjectCLIRun, "cli-o-a-1")

	d := load(t, db)
	if want := []string{"finding", "pr", "run", "session", "trajectory"}; !slices.Equal(scoreKinds(byIssue(t, d, 1).Scores), want) {
		t.Errorf("trajectory 1 scores %v, want %v", scoreKinds(byIssue(t, d, 1).Scores), want)
	}
	if want := []string{"pr"}; !slices.Equal(scoreKinds(byIssue(t, d, 2).Scores), want) {
		t.Errorf("trajectory 2 (same PR, same repo) scores %v, want %v", scoreKinds(byIssue(t, d, 2).Scores), want)
	}
	if got := byIssue(t, d, 3).Scores; len(got) != 0 {
		t.Errorf("trajectory 3 (same PR, other repo) scores %v, want none", scoreKinds(got))
	}
	all := []string{"cli_run", "finding", "period", "pr", "run", "session", "trajectory"}
	if !slices.Equal(scoreKinds(d.Scores), all) {
		t.Errorf("Dataset.Scores %v, want %v", scoreKinds(d.Scores), all)
	}
	if len(d.MissingOptional) != 0 {
		t.Errorf("MissingOptional %v on a migrated database", d.MissingOptional)
	}
}

func TestLoadWithoutScoresTable(t *testing.T) {
	db, f := newFixture(t)
	f.registerScore("test.x")
	tid := f.addTrajectory("o/a", 1)
	f.addScore(scoreAt{repo: "o/a", name: "test.x", source: "fx", kind: telemetry.SubjectTrajectory, id: idOf(tid), when: at(0)})
	for _, table := range []string{"scores", "score_config_subjects", "score_config_labels", "score_configs"} {
		f.exec(`DROP TABLE ` + table)
	}
	d := load(t, db)
	if len(d.Missing) != 0 {
		t.Errorf("Missing %v, want none", d.Missing)
	}
	if want := []string{"scores", "score_configs", "score_config_labels", "score_config_subjects"}; !slices.Equal(d.MissingOptional, want) {
		t.Errorf("MissingOptional %v, want %v", d.MissingOptional, want)
	}
	if len(d.Scores) != 0 {
		t.Errorf("Scores %v, want none", d.Scores)
	}
	if len(d.Trajectories) != 1 || len(d.Trajectories[0].Scores) != 0 {
		t.Errorf("trajectories %+v, want one without scores", d.Trajectories)
	}
}
