package telemetry

import (
	"context"
	"database/sql"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
)

// scoreOpts is the registration of one score name beyond its data type.
type scoreOpts struct {
	integerOnly bool
	min, max    *float64
	dimension   string // none (default) or required
	labels      []string
	subjects    []SubjectKind // default: period
}

// registerScore inserts the registration of a score name directly, as a
// producer's migration would.
func registerScore(t *testing.T, db *sql.DB, name, dataType string, o scoreOpts) {
	t.Helper()
	dim := o.dimension
	if dim == "" {
		dim = "none"
	}
	if _, err := db.Exec(`INSERT INTO score_configs (name, data_type, integer_only, min_value, max_value,
		dimension, description) VALUES (?, ?, ?, ?, ?, ?, 'test')`,
		name, dataType, o.integerOnly, nullFloat(o.min), nullFloat(o.max), dim); err != nil {
		t.Fatalf("register %s: %v", name, err)
	}
	subjects := o.subjects
	if len(subjects) == 0 {
		subjects = []SubjectKind{SubjectPeriod}
	}
	kinds := make([]string, len(subjects))
	for i, k := range subjects {
		kinds[i] = string(k)
	}
	insertEach(t, db, `INSERT INTO score_config_labels (name, label) VALUES (?, ?)`, name, o.labels)
	insertEach(t, db, `INSERT INTO score_config_subjects (name, subject_kind) VALUES (?, ?)`, name, kinds)
}

// insertEach runs insert with (name, v) for each v.
func insertEach(t *testing.T, db *sql.DB, insert, name string, vs []string) {
	t.Helper()
	for _, v := range vs {
		if _, err := db.Exec(insert, name, v); err != nil {
			t.Fatalf("%s (%s, %s): %v", insert, name, v, err)
		}
	}
}

func nullFloat(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func f64(v float64) *float64 { return &v }

// periodScore is a valid CODE score of name on the period 2026-02 of o/r.
func periodScore(name, sourceID string, v float64) ScoreRecord {
	return ScoreRecord{
		Origin: Origin{Source: "test", SourceID: sourceID, RecordedAt: t0},
		Repo:   "o/r", Name: name, SubjectKind: SubjectPeriod, SubjectID: "2026-02",
		Value: f64(v), Annotator: AnnotatorCode,
	}
}

func scoreCount(t *testing.T, db *sql.DB) int {
	t.Helper()
	return count(t, db, `SELECT count(*) FROM scores`)
}

// wantScoreRefused checks that RecordScore refuses s with an error naming
// want, and that nothing was written.
func wantScoreRefused(t *testing.T, db *sql.DB, s ScoreRecord, want string) {
	t.Helper()
	err := RecordScore(context.Background(), db, s)
	if err == nil {
		t.Fatalf("RecordScore(%+v) = nil, want an error with %q", s, want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q lacks %q", err, want)
	}
	if n := scoreCount(t, db); n != 0 {
		t.Errorf("scores = %d after a refused write, want 0", n)
	}
}

func TestRecordScoreStoresUTC(t *testing.T) {
	db := openDB(t)
	registerScore(t, db, "test.n", "numeric", scoreOpts{})
	s := periodScore("test.n", "a", 1)
	s.RecordedAt = time.Date(2026, 11, 19, 12, 0, 0, 0, time.FixedZone("x", 2*3600))
	if err := RecordScore(context.Background(), db, s); err != nil {
		t.Fatalf("RecordScore: %v", err)
	}
	var at, kind, id, annotator string
	var v float64
	var label sql.NullString
	if err := db.QueryRow(`SELECT recorded_at, subject_kind, subject_id, value, label, annotator_kind FROM scores`).
		Scan(&at, &kind, &id, &v, &label, &annotator); err != nil {
		t.Fatal(err)
	}
	if at != "2026-11-19T10:00:00Z" {
		t.Errorf("recorded_at = %q, want 2026-11-19T10:00:00Z", at)
	}
	if kind != "period" || id != "2026-02" || v != 1 || label.Valid || annotator != "CODE" {
		t.Errorf("row = %s %s %v %v %s, want period 2026-02 1 NULL CODE", kind, id, v, label, annotator)
	}
}

func TestRecordScoreIdempotent(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	registerScore(t, db, "test.n", "numeric", scoreOpts{})
	if err := RecordScore(ctx, db, periodScore("test.n", "a", 1)); err != nil {
		t.Fatalf("first: %v", err)
	}
	if err := RecordScore(ctx, db, periodScore("test.n", "a", 2)); err != nil {
		t.Fatalf("second: %v", err)
	}
	if n := scoreCount(t, db); n != 1 {
		t.Fatalf("scores = %d, want 1", n)
	}
	if n := count(t, db, `SELECT count(*) FROM scores WHERE value = 1`); n != 1 {
		t.Errorf("the second write changed the value; want the first (1) kept")
	}
}

func TestRecordScoresAllOrNothing(t *testing.T) {
	ctx := context.Background()
	t.Run("one bad record refuses the batch", func(t *testing.T) {
		db := openDB(t)
		registerScore(t, db, "test.n", "numeric", scoreOpts{max: f64(10)})
		err := RecordScores(ctx, db, []ScoreRecord{
			periodScore("test.n", "a", 1), periodScore("test.n", "b", 2), periodScore("test.n", "c", 11),
		})
		if err == nil {
			t.Fatal("RecordScores = nil, want an error for the value above max")
		}
		if n := scoreCount(t, db); n != 0 {
			t.Errorf("scores = %d, want 0", n)
		}
	})
	t.Run("nil batch", func(t *testing.T) {
		db := openDB(t)
		if err := RecordScores(ctx, db, nil); err != nil {
			t.Fatalf("RecordScores(nil) = %v, want nil", err)
		}
		if n := scoreCount(t, db); n != 0 {
			t.Errorf("scores = %d, want 0", n)
		}
	})
	t.Run("same origin twice in one batch", func(t *testing.T) {
		db := openDB(t)
		registerScore(t, db, "test.n", "numeric", scoreOpts{})
		if err := RecordScores(ctx, db, []ScoreRecord{
			periodScore("test.n", "a", 1), periodScore("test.n", "a", 2),
		}); err != nil {
			t.Fatalf("RecordScores: %v", err)
		}
		if n := count(t, db, `SELECT count(*) FROM scores WHERE value = 1`); n != 1 || scoreCount(t, db) != 1 {
			t.Errorf("scores = %d, want one row with the first value", scoreCount(t, db))
		}
	})
}

func TestRecordScoreRejects(t *testing.T) {
	db := openDB(t)
	registerScore(t, db, "test.range", "numeric", scoreOpts{min: f64(0), max: f64(10)})
	registerScore(t, db, "test.int", "numeric", scoreOpts{integerOnly: true})
	registerScore(t, db, "test.bool", "boolean", scoreOpts{})
	registerScore(t, db, "test.cat", "categorical", scoreOpts{labels: []string{"low", "high"}})
	registerScore(t, db, "test.dim", "numeric", scoreOpts{dimension: "required", subjects: []SubjectKind{SubjectCLIRun}})
	registerScore(t, db, "test.cli", "numeric", scoreOpts{subjects: []SubjectKind{SubjectCLIRun}})

	cat := func(label string) ScoreRecord {
		s := periodScore("test.cat", "x", 0)
		s.Value, s.Label = nil, label
		return s
	}
	with := func(s ScoreRecord, f func(*ScoreRecord)) ScoreRecord { f(&s); return s }
	cases := []struct {
		name string
		s    ScoreRecord
		want string
	}{
		{"unknown name", periodScore("test.nope", "x", 1), "unknown score name"},
		{"below min", periodScore("test.range", "x", -1), "value"},
		{"above max", periodScore("test.range", "x", 10.5), "value"},
		{"not whole", periodScore("test.int", "x", 1.5), "value"},
		{"boolean 2", periodScore("test.bool", "x", 2), "value"},
		{"label not listed", cat("medium"), "label"},
		{"label on numeric", with(periodScore("test.range", "x", 1), func(s *ScoreRecord) { s.Value, s.Label = nil, "low" }), "label"},
		{"value and label", with(cat("low"), func(s *ScoreRecord) { s.Value = f64(1) }), "both set"},
		{"categorical without label or value", cat(""), "label"},
		{"numeric without value", with(periodScore("test.range", "x", 1), func(s *ScoreRecord) { s.Value = nil }), "value missing"},
		{"value NaN", periodScore("test.range", "x", math.NaN()), "value"},
		{"value +Inf", periodScore("test.int", "x", math.Inf(1)), "value"},
		{"subject kind not allowed", periodScore("test.cli", "x", 1), "subject"},
		{"dimension missing", with(periodScore("test.dim", "x", 1), func(s *ScoreRecord) {
			s.SubjectKind, s.SubjectID = SubjectCLIRun, "cli-o-r-1"
		}), "dimension"},
		{"dimension extra", with(periodScore("test.range", "x", 1), func(s *ScoreRecord) { s.Dimension = "a" }), "dimension"},
		{"empty repo", with(periodScore("test.range", "x", 1), func(s *ScoreRecord) { s.Repo = "" }), "repo"},
		{"unknown subject kind", with(periodScore("test.range", "x", 1), func(s *ScoreRecord) { s.SubjectKind = "month" }), "subject kind"},
		{"unknown annotator", with(periodScore("test.range", "x", 1), func(s *ScoreRecord) { s.Annotator = "code" }), "annotator"},
		{"recorded-at zero", with(periodScore("test.range", "x", 1), func(s *ScoreRecord) { s.RecordedAt = time.Time{} }), "recorded-at"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantScoreRefused(t, db, c.s, c.want) })
	}
}

// seedFirstSubjects makes row 1 of runs, sessions, findings and trajectories,
// all on o/r.
func seedFirstSubjects(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	// Row 1 of each table on a fresh db: SQLite's integer affinity would let
	// "01", "+1" or " 1" find it, so only the shape check can refuse those.
	run := takeRun(t, db, "o/r", 5, "start:5", "start")
	sid, _, err := RecordSession(ctx, db, session("s1"))
	if err != nil {
		t.Fatalf("RecordSession: %v", err)
	}
	fid, _, err := RecordFinding(ctx, db, FindingRecord{
		Origin: Origin{Source: "f", SourceID: "f1", RecordedAt: t0}, Repo: "o/r", Issue: 5,
		Component: "plan_review", FindingKey: "k", Severity: "major", RecordPath: "p", RecordSum: "s",
	})
	if err != nil {
		t.Fatalf("RecordFinding: %v", err)
	}
	if tid := count(t, db, `SELECT id FROM trajectories`); run != 1 || sid != 1 || fid != 1 || tid != 1 {
		t.Fatalf("ids run %d, session %d, finding %d, trajectory %d; want 1 each", run, sid, fid, tid)
	}
}

func TestRecordScoreSubjectShape(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	all := []SubjectKind{SubjectTrajectory, SubjectSession, SubjectRun, SubjectCLIRun, SubjectPR, SubjectFinding, SubjectPeriod, SubjectQuestion}
	registerScore(t, db, "test.any", "numeric", scoreOpts{subjects: all})
	seedFirstSubjects(t, db)

	n := 0
	score := func(kind SubjectKind, id string) ScoreRecord {
		n++
		s := periodScore("test.any", "shape-"+strconv.Itoa(n), 1)
		s.SubjectKind, s.SubjectID = kind, id
		return s
	}
	decimal := []string{"0", "007", "+7", "-3", " 1", "x", "", "01", "+1", "1 ", "1.0", "99999999999999999999"}
	refused := map[SubjectKind][]string{
		SubjectPR:       {"0", "007", "-3", "abc", ""},
		SubjectPeriod:   {"2026-13", "2026-1", "2026-01-05", "2026-00", ""},
		SubjectCLIRun:   {""},
		SubjectQuestion: {""},
	}
	for _, k := range []SubjectKind{SubjectTrajectory, SubjectRun, SubjectSession, SubjectFinding} {
		refused[k] = decimal
	}
	for kind, ids := range refused {
		for _, id := range ids {
			t.Run(string(kind)+" "+strconv.Quote(id), func(t *testing.T) { wantScoreRefused(t, db, score(kind, id), "subject") })
		}
	}
	accepted := map[SubjectKind]string{
		SubjectPR: "12", SubjectPeriod: "2026-02", SubjectCLIRun: "cli-o-r 2026-12-19T10:00:00Z",
		SubjectQuestion:   "toolu_01AbC",
		SubjectTrajectory: "1", SubjectRun: "1", SubjectSession: "1", SubjectFinding: "1",
	}
	for kind, id := range accepted {
		if err := RecordScore(ctx, db, score(kind, id)); err != nil {
			t.Errorf("%s %q: %v, want accepted", kind, id, err)
		}
	}
	if got := scoreCount(t, db); got != len(accepted) {
		t.Errorf("scores = %d, want %d", got, len(accepted))
	}
}

func TestRecordScoreSubjectExists(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	all := []SubjectKind{SubjectTrajectory, SubjectSession, SubjectRun, SubjectFinding}
	registerScore(t, db, "test.any", "numeric", scoreOpts{subjects: all})
	run := takeRun(t, db, "o/r", 5, "start:5", "start")
	otherRun := takeRun(t, db, "o/other", 6, "start:6", "start")
	sid, _, err := RecordSession(ctx, db, session("s1"))
	if err != nil {
		t.Fatalf("RecordSession: %v", err)
	}
	other := session("s2")
	other.Repo = "o/other"
	otherSid, _, err := RecordSession(ctx, db, other)
	if err != nil {
		t.Fatalf("RecordSession: %v", err)
	}
	finding := func(repo, key string, issue int) int64 {
		id, _, err := RecordFinding(ctx, db, FindingRecord{
			Origin: Origin{Source: "f", SourceID: key, RecordedAt: t0}, Repo: repo, Issue: issue,
			Component: "plan_review", FindingKey: key, Severity: "major", RecordPath: "p", RecordSum: "s",
		})
		if err != nil {
			t.Fatalf("RecordFinding: %v", err)
		}
		return id
	}
	fid, otherFid := finding("o/r", "f1", 5), finding("o/other", "f2", 6)
	traj := func(repo string, issue int) int64 {
		var id int64
		if err := db.QueryRow(`SELECT id FROM trajectories WHERE repo = ? AND issue = ?`, repo, issue).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	tid, otherTid := traj("o/r", 5), traj("o/other", 6)

	n := 0
	score := func(kind SubjectKind, id int64) ScoreRecord {
		n++
		s := periodScore("test.any", "exists-"+strconv.Itoa(n), 1)
		s.SubjectKind, s.SubjectID = kind, strconv.FormatInt(id, 10)
		return s
	}
	cases := []struct {
		kind             SubjectKind
		own, other, gone int64
	}{
		{SubjectRun, run, otherRun, 999},
		{SubjectSession, sid, otherSid, 999},
		{SubjectTrajectory, tid, otherTid, 999},
		{SubjectFinding, fid, otherFid, 999},
	}
	for _, c := range cases {
		t.Run(string(c.kind)+" missing", func(t *testing.T) { wantScoreRefused(t, db, score(c.kind, c.gone), "subject") })
		t.Run(string(c.kind)+" other repo", func(t *testing.T) { wantScoreRefused(t, db, score(c.kind, c.other), "subject") })
	}
	for _, c := range cases {
		s := score(c.kind, c.own)
		s.Repo = "O/R" // compared without case, and resolved to the stored spelling
		if err := RecordScore(ctx, db, s); err != nil {
			t.Errorf("%s %d: %v, want accepted", c.kind, c.own, err)
		}
	}
	if got := count(t, db, `SELECT count(*) FROM scores WHERE repo = 'o/r'`); got != len(cases) {
		t.Errorf("scores on o/r = %d, want %d", got, len(cases))
	}
}

func TestRecordScoreRepoSpelling(t *testing.T) {
	ctx := context.Background()
	t.Run("session spelling wins", func(t *testing.T) {
		db := openDB(t)
		registerScore(t, db, "test.n", "numeric", scoreOpts{})
		s := session("s1")
		s.Repo = "owner/Repo"
		if _, _, err := RecordSession(ctx, db, s); err != nil {
			t.Fatalf("RecordSession: %v", err)
		}
		sc := periodScore("test.n", "a", 1)
		sc.Repo = "owner/repo"
		if err := RecordScore(ctx, db, sc); err != nil {
			t.Fatalf("RecordScore: %v", err)
		}
		if n := count(t, db, `SELECT count(*) FROM scores WHERE repo = 'owner/Repo'`); n != 1 {
			t.Errorf("scores with repo owner/Repo = %d, want 1", n)
		}
	})
	t.Run("scores keep one spelling", func(t *testing.T) {
		db := openDB(t)
		registerScore(t, db, "test.n", "numeric", scoreOpts{})
		first := periodScore("test.n", "a", 1)
		first.Repo = "owner/Repo"
		second := periodScore("test.n", "b", 2)
		second.Repo = "owner/repo"
		for _, s := range []ScoreRecord{first, second} {
			if err := RecordScore(ctx, db, s); err != nil {
				t.Fatalf("RecordScore: %v", err)
			}
		}
		if n := count(t, db, `SELECT count(DISTINCT repo) FROM scores`); n != 1 {
			t.Errorf("distinct repo spellings = %d, want 1", n)
		}
		if n := count(t, db, `SELECT count(*) FROM scores WHERE repo = 'owner/Repo'`); n != 2 {
			t.Errorf("scores with repo owner/Repo = %d, want 2", n)
		}
	})
}

func TestRecordScoreAnnotators(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	registerScore(t, db, "test.n", "numeric", scoreOpts{})
	code := periodScore("test.n", "code", 1)
	human := periodScore("test.n", "human", 0)
	human.Annotator = AnnotatorHuman
	if err := RecordScores(ctx, db, []ScoreRecord{code, human}); err != nil {
		t.Fatalf("RecordScores: %v", err)
	}
	if n := count(t, db, `SELECT count(*) FROM scores WHERE subject_kind = 'period' AND subject_id = '2026-02'`); n != 2 {
		t.Errorf("records on the subject = %d, want 2", n)
	}
	if n := count(t, db, `SELECT count(DISTINCT annotator_kind) FROM scores`); n != 2 {
		t.Errorf("annotators = %d, want 2", n)
	}
}

// Turns red when 0035_decision_scores.sql drops the name, a label, or the run subject.
func TestDecisionShadowRegistered(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	run := takeRun(t, db, "o/r", 5, "push:5", "start")
	s := ScoreRecord{
		Origin: Origin{Source: "test", SourceID: "shadow-1", RecordedAt: t0},
		Repo:   "o/r", Name: "decision.shadow", Dimension: "workflow-push", Label: "yes",
		SubjectKind: SubjectRun, SubjectID: strconv.FormatInt(run, 10), Annotator: AnnotatorCode,
	}
	if err := RecordScore(ctx, db, s); err != nil {
		t.Fatalf("RecordScore yes: %v", err)
	}
	s.SourceID, s.Label = "shadow-2", "maybe"
	if err := RecordScore(ctx, db, s); err == nil {
		t.Error("RecordScore with label maybe = nil, want an error")
	}
}

func questionScore(name, sourceID, label string, a AnnotatorKind) ScoreRecord {
	return ScoreRecord{
		Origin: Origin{Source: "test", SourceID: sourceID, RecordedAt: t0},
		Repo:   "o/r", Name: name, Dimension: "technical", Label: label,
		SubjectKind: SubjectQuestion, SubjectID: "toolu_01AbC", Annotator: a,
	}
}

func TestRecordScoreQuestionSubject(t *testing.T) {
	db := openDB(t)
	if err := RecordScore(context.Background(), db, questionScore("question.recommendation", "q-1", "a", AnnotatorAgent)); err != nil {
		t.Fatalf("RecordScore: %v", err)
	}
	if n := scoreCount(t, db); n != 1 {
		t.Errorf("scores = %d, want 1", n)
	}
	empty := questionScore("question.recommendation", "q-2", "a", AnnotatorAgent)
	empty.SubjectID = ""
	if err := RecordScore(context.Background(), db, empty); err == nil || !strings.Contains(err.Error(), "subject") {
		t.Errorf("empty id: err = %v, want a subject error", err)
	}
}

func TestRecordScoreQuestionIdempotent(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	s := questionScore("question.answer", "q-1", "b", AnnotatorHuman)
	for i := 0; i < 2; i++ {
		if err := RecordScore(ctx, db, s); err != nil {
			t.Fatalf("RecordScore %d: %v", i, err)
		}
	}
	if n := scoreCount(t, db); n != 1 {
		t.Errorf("scores = %d, want 1", n)
	}
}

func TestQuestionScoreLabels(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	i := 0
	for _, c := range []struct {
		name string
		a    AnnotatorKind
	}{{"question.recommendation", AnnotatorAgent}, {"question.answer", AnnotatorHuman}} {
		for _, l := range []string{"a", "b", "c", "d", "e", "f", "own_text", "no_answer", "none"} {
			i++
			if err := RecordScore(ctx, db, questionScore(c.name, "l-"+strconv.Itoa(i), l, c.a)); err != nil {
				t.Errorf("%s label %s: %v", c.name, l, err)
			}
		}
		i++
		if err := RecordScore(ctx, db, questionScore(c.name, "l-"+strconv.Itoa(i), "g", c.a)); err == nil {
			t.Errorf("%s label g accepted, want refused", c.name)
		}
	}
}

// agentsviewScore is a CODE score of name on session sid of o/r.
func agentsviewScore(name, sourceID, dim, label string, v *float64, sid int64) ScoreRecord {
	return ScoreRecord{
		Origin: Origin{Source: "test", SourceID: sourceID, RecordedAt: t0},
		Repo:   "o/r", Name: name, Dimension: dim, Label: label, Value: v,
		SubjectKind: SubjectSession, SubjectID: strconv.FormatInt(sid, 10), Annotator: AnnotatorCode,
	}
}

// Turns red when the agentsview migration drops a name, a grade label or the session subject.
func TestAgentsviewScoreConfigs(t *testing.T) {
	ctx := context.Background()
	db := openDB(t)
	sid, _, err := RecordSession(ctx, db, session("s1"))
	if err != nil {
		t.Fatalf("RecordSession: %v", err)
	}
	n := 0
	rec := func(name, dim, label string, v *float64) error {
		n++
		return RecordScore(ctx, db, agentsviewScore(name, "av-"+strconv.Itoa(n), dim, label, v, sid))
	}
	for _, c := range []struct {
		desc string
		err  error
		ok   bool
	}{
		{"grade B", rec("agentsview.health_grade", "", "B", nil), true},
		{"grade E", rec("agentsview.health_grade", "", "E", nil), false},
		{"friction without dimension", rec("agentsview.friction", "", "", f64(3)), false},
		{"friction 3", rec("agentsview.friction", "tool_failure", "", f64(3)), true},
		{"friction 1.5", rec("agentsview.friction", "tool_failure", "", f64(1.5)), false},
		{"friction -1", rec("agentsview.friction", "tool_failure", "", f64(-1)), false},
	} {
		if (c.err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok=%v", c.desc, c.err, c.ok)
		}
	}
	again := agentsviewScore("agentsview.friction", "av-4", "tool_failure", "", f64(3), sid)
	if err := RecordScore(ctx, db, again); err != nil {
		t.Errorf("repeat: %v", err)
	}
	if got := scoreCount(t, db); got != 2 {
		t.Errorf("scores = %d, want 2", got)
	}
}
