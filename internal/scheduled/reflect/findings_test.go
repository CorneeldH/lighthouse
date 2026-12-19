package reflect

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/review"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// Findings: real records on disk and a real database. These tests fail if a finding of another
// repo or of a task review reaches the corpus, a broken record costs the run, the text comes from
// the wrong file or position, or the budget keeps the wrong findings.

const (
	repoA        = "o/a"
	repoB        = "o/b"
	compPlan     = "plan_review"
	compPR       = "pr_review"
	compTask     = "task_review"
	sourceReview = "review"
	tRecent      = "2026-12-10T10:00:00Z"
	tOld         = "2026-11-01T10:00:00Z"
)

var (
	nowT    = time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	lookT   = time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	newSinT = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
)

func findingsDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.DB
}

func trajectory(t *testing.T, db *sql.DB, repo string, issue int) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO trajectories (repo, issue, created_at) VALUES (?, ?, ?)`, repo, issue, tOld)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

type fRow struct {
	id, comp, key, recorded, path string
	traj                          int64
}

func insertFinding(t *testing.T, db *sql.DB, r fRow) {
	t.Helper()
	_, err := db.Exec(`INSERT INTO findings (source, source_id, recorded_at, trajectory_id, component, finding_key,
		severity, decision, record_path, record_sum) VALUES (?, ?, ?, ?, ?, ?, 'major', 'adopted', ?, 'sum')`,
		sourceReview, r.id, r.recorded, r.traj, r.comp, r.key, r.path)
	if err != nil {
		t.Fatal(err)
	}
}

// roborevRecord writes a record with the given problems, finding ids f1, f2, ...
func roborevRecord(t *testing.T, problems ...string) string {
	t.Helper()
	type fnd struct {
		ID      string `json:"finding_id"`
		Problem string `json:"problem"`
	}
	var fs []fnd
	for i, p := range problems {
		fs = append(fs, fnd{ID: "f" + string(rune('1'+i)), Problem: p})
	}
	b, _ := json.Marshal(map[string]any{"findings": fs})
	p := filepath.Join(t.TempDir(), "record.json")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// planRecord writes a plan attempt through review.Write, with one round file, and returns the
// path of its record.json.
func planRecord(t *testing.T, problems ...string) string {
	t.Helper()
	attempt := t.TempDir()
	var fs []map[string]string
	for _, p := range problems {
		fs = append(fs, map[string]string{"severity": "major", "problem": p})
	}
	round, _ := json.Marshal(map[string]any{"findings": fs})
	for name, data := range map[string][]byte{"round-1.json": round, "attempt.json": []byte(`{}`)} {
		if err := os.WriteFile(filepath.Join(attempt, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rec := orderedjson.NewObject()
	rec.Set("kind", "plan")
	rec.Set("chain_key", "chain")
	rec.Set("attempt", "att")
	final, err := review.Write(attempt, rec, t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(final, "record.json")
}

func load(t *testing.T, db *sql.DB, repo string, extra []string, maxChars int) ([]Finding, int) {
	t.Helper()
	fs, skipped, err := loadFindings(context.Background(), db, repo, findingWindow{lookback: lookT, newSince: newSinT, until: nowT}, extra, maxChars)
	if err != nil {
		t.Fatal(err)
	}
	return fs, skipped
}

func TestLoadFindingsPlanSpecText(t *testing.T) {
	db := findingsDB(t)
	tr := trajectory(t, db, repoA, 7)
	path := planRecord(t, "first problem", "second problem that is long")
	insertFinding(t, db, fRow{id: "plan:1", comp: compPlan, key: "r1-f2", recorded: tRecent, path: path, traj: tr})
	fs, skipped := load(t, db, repoA, nil, 10)
	if skipped != 0 || len(fs) != 1 {
		t.Fatalf("findings = %+v, skipped %d", fs, skipped)
	}
	if fs[0].Text != "second pro" || fs[0].Trajectory != "o/a#7" || fs[0].ID != "plan:1" || fs[0].Component != compPlan {
		t.Errorf("finding = %+v, want the second problem cut to 10 runes of trajectory o/a#7", fs[0])
	}
}

func TestLoadFindingsRoborevText(t *testing.T) {
	db := findingsDB(t)
	tr := trajectory(t, db, repoA, 7)
	path := roborevRecord(t, "one", "twéé")
	insertFinding(t, db, fRow{id: "rr:f2", comp: compPR, key: "f2", recorded: tRecent, path: path, traj: tr})
	fs, _ := load(t, db, repoA, nil, 3)
	if len(fs) != 1 || fs[0].Text != "twé" {
		t.Errorf("findings = %+v, want text twé (f2, cut on runes)", fs)
	}
}

func TestLoadFindingsTaskReviewExcluded(t *testing.T) {
	db := findingsDB(t)
	tr := trajectory(t, db, repoA, 7)
	insertFinding(t, db, fRow{id: "task:1", comp: compTask, key: "k", recorded: tRecent, path: roborevRecord(t, "x"), traj: tr})
	if fs, skipped := load(t, db, repoA, nil, 100); len(fs) != 0 || skipped != 0 {
		t.Errorf("findings = %+v, skipped %d, want none: task_review is no review finding", fs, skipped)
	}
}

func TestLoadFindingsOtherRepoExcluded(t *testing.T) {
	db := findingsDB(t)
	tr := trajectory(t, db, repoB, 7)
	insertFinding(t, db, fRow{id: "rr:f1", comp: compPR, key: "f1", recorded: tRecent, path: roborevRecord(t, "x"), traj: tr})
	if fs, _ := load(t, db, repoA, []string{"rr:f1"}, 100); len(fs) != 0 {
		t.Errorf("findings = %+v, want none: the finding belongs to another repo, also as extra", fs)
	}
}

func TestLoadFindingsUnreadableRecordCounted(t *testing.T) {
	db := findingsDB(t)
	tr := trajectory(t, db, repoA, 7)
	insertFinding(t, db, fRow{id: "rr:f1", comp: compPR, key: "f1", recorded: tRecent, path: filepath.Join(t.TempDir(), "gone.json"), traj: tr})
	insertFinding(t, db, fRow{id: "rr:f9", comp: compPR, key: "f9", recorded: tRecent, path: roborevRecord(t, "x"), traj: tr})
	insertFinding(t, db, fRow{id: "rr:f2", comp: compPR, key: "f1", recorded: tRecent, path: roborevRecord(t, "fine"), traj: tr})
	fs, skipped := load(t, db, repoA, nil, 100)
	if skipped != 2 || len(fs) != 1 || fs[0].ID != "rr:f2" {
		t.Errorf("findings = %+v, skipped %d, want one finding and two skipped: a missing file and a missing finding", fs, skipped)
	}
}

func TestLoadFindingsNewFlag(t *testing.T) {
	db := findingsDB(t)
	tr := trajectory(t, db, repoA, 7)
	p := roborevRecord(t, "x")
	insertFinding(t, db, fRow{id: "rr:new", comp: compPR, key: "f1", recorded: tRecent, path: p, traj: tr})
	insertFinding(t, db, fRow{id: "rr:old", comp: compPR, key: "f1", recorded: "2026-11-25T10:00:00Z", path: p, traj: tr})
	insertFinding(t, db, fRow{id: "rr:ancient", comp: compPR, key: "f1", recorded: tOld, path: p, traj: tr})
	fs, _ := load(t, db, repoA, nil, 100)
	got := map[string]bool{}
	for _, f := range fs {
		got[f.ID] = f.New
	}
	if len(got) != 2 || !got["rr:new"] || got["rr:old"] {
		t.Errorf("new flags = %v, want rr:new true and rr:old false; rr:ancient is outside the lookback", got)
	}
}

func TestLoadFindingsOrderExtraNewOld(t *testing.T) {
	db := findingsDB(t)
	tr := trajectory(t, db, repoA, 7)
	p := roborevRecord(t, "x")
	for id, at := range map[string]string{"old1": "2026-11-25T10:00:00Z", "old2": "2026-11-28T10:00:00Z", "new1": tRecent, "ext": tOld} {
		insertFinding(t, db, fRow{id: id, comp: compPR, key: "f1", recorded: at, path: p, traj: tr})
	}
	fs, _ := load(t, db, repoA, []string{"ext"}, 100)
	var ids []string
	for _, f := range fs {
		ids = append(ids, f.ID)
	}
	if want := []string{"ext", "new1", "old2", "old1"}; !slices.Equal(ids, want) {
		t.Errorf("order = %v, want %v: extra ids, new, older newest first", ids, want)
	}
}

func TestLoadFindingsBoundedByUntil(t *testing.T) {
	// Fails if a finding recorded after until reaches the corpus, or a cited one outside the
	// window is not marked so (or counts as new).
	db := findingsDB(t)
	tr := trajectory(t, db, repoA, 7)
	p := roborevRecord(t, "x")
	late := "2026-12-20T10:00:00Z"
	for _, id := range []string{"late", "late-cited"} {
		insertFinding(t, db, fRow{id: id, comp: compPR, key: "f1", recorded: late, path: p, traj: tr})
	}
	insertFinding(t, db, fRow{id: "in", comp: compPR, key: "f1", recorded: tRecent, path: p, traj: tr})
	fs, _ := load(t, db, repoA, []string{"late-cited"}, 100)
	got := map[string]Finding{}
	for _, f := range fs {
		got[f.ID] = f
	}
	if _, ok := got["late"]; ok || len(got) != 2 {
		t.Fatalf("findings = %+v, want in and late-cited only: late is after until", fs)
	}
	if c := got["late-cited"]; !c.OutsideWindow || c.New {
		t.Errorf("late-cited = %+v, want outside_window and not new", c)
	}
	if in := got["in"]; in.OutsideWindow || !in.New {
		t.Errorf("in = %+v, want inside the window and new", in)
	}
}

func TestFillBudgetKeepsOrderAndCountsDropped(t *testing.T) {
	mk := func(id, text string) Finding { return Finding{ID: id, Text: text} }
	fs := []Finding{mk("a", "x"), mk("b", strings.Repeat("y", 500)), mk("c", "z")}
	one, _ := json.Marshal(fs[0])
	kept, dropped := fillBudget(fs, 2*(len(one)+1))
	if dropped != 1 || len(kept) != 2 || kept[0].ID != "a" || kept[1].ID != "c" {
		t.Errorf("kept %+v, dropped %d, want a and c kept, the large b dropped", kept, dropped)
	}
	if kept, dropped := fillBudget(fs, 0); len(kept) != 0 || dropped != 3 {
		t.Errorf("zero budget kept %d, dropped %d, want 0 and 3", len(kept), dropped)
	}
}

func TestCorpusHasFindingsSection(t *testing.T) {
	in := corpusInput{
		Findings: []Finding{{ID: "rr:f1", Trajectory: "o/a#7", Text: "the problem"}}, Dropped: 2, Skipped: 1,
		MinTrajectories: 3, From: lookT, To: nowT, OpenIssue: &corpusIssue{Number: 12, Body: "- [x] Afgewezen"}, // lighthouse: allow-language
	}
	b, err := buildCorpus(in, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Prompts         map[string]string `json:"prompts"`
		Findings        []map[string]any  `json:"findings"`
		Dropped         int               `json:"findings_dropped"`
		Skipped         int               `json:"findings_skipped"`
		MinTrajectories int               `json:"min_trajectories"`
		Window          map[string]string `json:"window"`
		OpenIssue       *corpusIssue      `json:"open_issue"`
		LastClosed      *corpusIssue      `json:"last_closed_issue"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("corpus is no JSON: %v\n%s", err, b)
	}
	if len(got.Findings) != 1 || got.Findings[0]["text"] != "the problem" || got.MinTrajectories != 3 ||
		got.Dropped != 2 || got.Skipped != 1 || got.Window["from"] != "2026-11-20" || got.Window["to"] != "2026-12-19" {
		t.Errorf("corpus = %+v", got)
	}
	if got.OpenIssue == nil || *got.OpenIssue != *in.OpenIssue || got.LastClosed != nil {
		t.Errorf("open_issue = %+v, last_closed_issue = %+v; want #12 with its body, and null", got.OpenIssue, got.LastClosed)
	}
	if _, ok := got.Prompts["interactive"]; !ok {
		t.Errorf("prompts = %v, want the interactive and controller keys", got.Prompts)
	}
}
