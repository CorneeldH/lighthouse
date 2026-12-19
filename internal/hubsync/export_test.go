package hubsync

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

var t0 = time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)

const (
	tabFindings = "findings"
	tabSessions = "sessions"
	tabUsage    = "usage"
	modelOpus   = "opus"
	repoName    = "o/r"
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.DB
}

func origin(id string) telemetry.Origin {
	return telemetry.Origin{Source: "test", SourceID: id, RecordedAt: t0}
}

func seedSession(t *testing.T, db *sql.DB, key string) int64 {
	t.Helper()
	id, _, err := telemetry.RecordSession(context.Background(), db, telemetry.SessionRecord{
		Origin: origin("sess-" + key), Repo: repoName, Harness: "claude-code", SessionKey: key,
		TranscriptPath: "/home/u/t/" + key + ".jsonl", DefaultBranch: "main",
		Lines: []telemetry.Line{{Branch: "issue-5-x"}}, StartedAt: t0,
	})
	if err != nil {
		t.Fatalf("RecordSession: %v", err)
	}
	return id
}

func seedUsage(t *testing.T, db *sql.DB, sessionID int64, id, model string) {
	t.Helper()
	_, _, err := telemetry.RecordUsage(context.Background(), db, telemetry.UsageRecord{
		Origin: origin(id), SessionID: sessionID, Model: model, InputTokens: 10,
	})
	if err != nil {
		t.Fatalf("RecordUsage: %v", err)
	}
}

func seedFinding(t *testing.T, db *sql.DB, id, severity, path string) {
	t.Helper()
	_, _, err := telemetry.RecordFinding(context.Background(), db, telemetry.FindingRecord{
		Origin: origin(id), Repo: repoName, Issue: 5, Component: "plan_review", FindingKey: id,
		Severity: severity, RecordPath: path, RecordSum: "sum",
	})
	if err != nil {
		t.Fatalf("RecordFinding: %v", err)
	}
}

func export(t *testing.T, db *sql.DB, after int64, roots PathRoots) []Item {
	t.Helper()
	items, err := Export(context.Background(), db, after, roots)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	return items
}

func maxSeq(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	var n int64
	if err := db.QueryRow(`SELECT n FROM sync_counter`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func find(items []Item, table, sourceID string, parent bool) (int, *Item) {
	for i := range items {
		if items[i].Table == table && items[i].SourceID == sourceID && items[i].Parent == parent && !items[i].Deleted {
			return i, &items[i]
		}
	}
	return -1, nil
}

func TestExportOrdersBySeq(t *testing.T) {
	db := openDB(t)
	sid := seedSession(t, db, "a")
	seedUsage(t, db, sid, "u1", modelOpus)
	seedFinding(t, db, "f1", "high", "")
	items := export(t, db, 0, PathRoots{})
	if len(items) == 0 {
		t.Fatal("no items")
	}
	var last int64
	for _, it := range items {
		if !it.Parent && it.Seq < last {
			t.Errorf("seq %d after %d: not ascending", it.Seq, last)
		}
		if !it.Parent {
			last = it.Seq
		}
	}
	if last != maxSeq(t, db) {
		t.Errorf("last seq = %d, want %d", last, maxSeq(t, db))
	}
}

func TestExportSkipsRunRows(t *testing.T) {
	db := openDB(t)
	res, err := db.Exec(`INSERT INTO runs (repo, issue, session_id, mode, trigger, trigger_key, attempt,
		assignment, started_at) VALUES ('o/r', 5, 1, 'start', 'handoff', 'k', 1, 'standard', '2026-05-01T10:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}
	runID, _ := res.LastInsertId()
	if _, _, err := telemetry.RecordUsage(context.Background(), db, telemetry.UsageRecord{
		Origin: origin("run-usage"), RunID: runID, Model: modelOpus, InputTokens: 1,
	}); err != nil {
		t.Fatal(err)
	}
	for _, it := range export(t, db, 0, PathRoots{}) {
		if it.Table == tabUsage {
			t.Errorf("run usage exported: %+v", it)
		}
	}
}

func TestExportParentBeforeChild(t *testing.T) {
	db := openDB(t)
	sid := seedSession(t, db, "a")
	after := maxSeq(t, db)
	seedUsage(t, db, sid, "u1", modelOpus)
	items := export(t, db, after, PathRoots{})
	pi, parent := find(items, tabSessions, "sess-a", true)
	ci, child := find(items, tabUsage, "u1", false)
	if parent == nil || child == nil {
		t.Fatalf("items = %+v; want parent session and usage", items)
	}
	if pi > ci {
		t.Errorf("parent at %d after child at %d", pi, ci)
	}
	ref := child.Refs["session"]
	if ref.Table != tabSessions || ref.Source != "test" || ref.SourceID != "sess-a" {
		t.Errorf("session ref = %+v", ref)
	}
	if !hasTrajectoryParent(items) {
		t.Errorf("no trajectory parent in %+v", items)
	}
}

func hasTrajectoryParent(items []Item) bool {
	for _, it := range items {
		if it.Table == tableTrajectories && it.Parent && it.Fields["repo"] == repoName && it.Fields["issue"] == int64(5) {
			return true
		}
	}
	return false
}

func TestExportParentOncePerBatch(t *testing.T) {
	db := openDB(t)
	sid := seedSession(t, db, "a")
	after := maxSeq(t, db)
	seedUsage(t, db, sid, "u1", modelOpus)
	seedUsage(t, db, sid, "u2", "sonnet")
	n := 0
	for _, it := range export(t, db, after, PathRoots{}) {
		if it.Table == tabSessions {
			n++
		}
	}
	if n != 1 {
		t.Errorf("session items = %d, want 1", n)
	}
}

func TestExportUpdatedInPlaceReappears(t *testing.T) {
	db := openDB(t)
	seedFinding(t, db, "f1", "low", "")
	after := maxSeq(t, db)
	seedFinding(t, db, "f1", "high", "")
	_, f := find(export(t, db, after, PathRoots{}), tabFindings, "f1", false)
	if f == nil {
		t.Fatal("updated finding missing")
	}
	if f.Seq <= after || f.Fields["severity"] != "high" {
		t.Errorf("finding = %+v, want seq > %d and severity high", f, after)
	}
}

func TestExportTombstone(t *testing.T) {
	db := openDB(t)
	seedFinding(t, db, "chain-1", "low", "")
	after := maxSeq(t, db)
	err := telemetry.InTransaction(context.Background(), db, func(tx *telemetry.Tx) error {
		_, _, err := tx.DeleteChain(context.Background(), "test", "chain-", "")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	items := export(t, db, after, PathRoots{})
	if len(items) != 1 {
		t.Fatalf("items = %+v, want one tombstone", items)
	}
	it := items[0]
	if !it.Deleted || it.Table != tabFindings || it.Source != "test" || it.SourceID != "chain-1" || it.Seq <= after {
		t.Errorf("tombstone = %+v", it)
	}
}

func TestExportRelativePaths(t *testing.T) {
	db := openDB(t)
	seedFinding(t, db, "in", "low", "/data/records/a.json")
	seedFinding(t, db, "out", "low", "/elsewhere/a.json")
	// collect and the review index store plan_path relative to the repository.
	if _, err := db.Exec(`UPDATE trajectories SET plan_path = '.lighthouse/work/plans/p.md', plan_tasks = 3`); err != nil {
		t.Fatal(err)
	}
	seedSession(t, db, "a")
	items := export(t, db, 0, PathRoots{DataDir: "/data", RepoDir: "/repo"})
	if _, f := find(items, tabFindings, "in", false); f == nil || f.Fields["record_path"] != "records/a.json" {
		t.Errorf("inside finding = %+v", f)
	}
	if _, f := find(items, tabFindings, "out", false); f == nil || f.Fields["record_path"] != "" {
		t.Errorf("outside finding = %+v", f)
	}
	for _, it := range items {
		if _, ok := it.Fields["transcript_path"]; ok {
			t.Errorf("transcript_path travels: %+v", it)
		}
		if it.Table == tableTrajectories && it.Fields["plan_path"] != ".lighthouse/work/plans/p.md" {
			t.Errorf("plan_path = %v", it.Fields["plan_path"])
		}
	}
}

func TestExportTrajectoryAttrsOnly(t *testing.T) {
	db := openDB(t)
	seedFinding(t, db, "f1", "low", "")
	var got *Item
	items := export(t, db, 0, PathRoots{})
	for i := range items {
		if items[i].Table == tableTrajectories && !items[i].Parent {
			got = &items[i]
		}
	}
	if got == nil {
		t.Fatalf("no trajectory item in %+v", items)
	}
	for _, bad := range []string{"id", "assignment", "experiment_id", "created_at", "sync_seq"} {
		if _, ok := got.Fields[bad]; ok {
			t.Errorf("trajectory field %q travels", bad)
		}
	}
	for _, want := range []string{"plan_tasks", "plan_path", "route", "area", "repo", "issue"} {
		if _, ok := got.Fields[want]; !ok {
			t.Errorf("trajectory field %q missing: %+v", want, got.Fields)
		}
	}
	if len(got.Refs) != 0 {
		t.Errorf("trajectory refs = %+v", got.Refs)
	}
}

func TestExportParentThatIsBatchItemSentOnce(t *testing.T) {
	db := openDB(t)
	sid := seedSession(t, db, "a")
	seedUsage(t, db, sid, "u1", modelOpus)
	// The session is updated after the usage: both are in the batch, the session with the higher seq.
	if _, err := db.Exec(`UPDATE sessions SET ended_at = '2026-05-01T11:00:00Z'`); err != nil {
		t.Fatal(err)
	}
	items := export(t, db, 0, PathRoots{})
	n := 0
	for _, it := range items {
		if it.Table == tabSessions {
			n++
			if !it.Parent || it.Fields["ended_at"] != "2026-05-01T11:00:00Z" {
				t.Errorf("session = %+v; want Parent with the current row", it)
			}
		}
	}
	if n != 1 {
		t.Errorf("session items = %d, want 1", n)
	}
	pi, _ := find(items, tabSessions, "sess-a", true)
	ci, _ := find(items, tabUsage, "u1", false)
	if pi < 0 || ci < 0 || pi > ci {
		t.Errorf("session at %d, usage at %d; want session first", pi, ci)
	}
}

func TestExportSharedTrajectorySentOnce(t *testing.T) {
	db := openDB(t)
	seedFinding(t, db, "f1", "low", "")
	seedFinding(t, db, "f2", "low", "")
	after := maxSeq(t, db)
	seedFinding(t, db, "f1", "high", "")
	seedFinding(t, db, "f2", "high", "")
	n := 0
	for _, it := range export(t, db, after, PathRoots{}) {
		if it.Table == tableTrajectories {
			n++
		}
	}
	if n != 1 {
		t.Errorf("trajectory items = %d, want 1", n)
	}
}
