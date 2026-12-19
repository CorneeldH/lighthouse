package review

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const (
	attemptA1 = "A1"
	chainC1   = "c1"
)

func openIndexDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.DB
}

// writeChain creates <root>/<kind>-review/<chain>/<attempt>/record.json, or
// only .<attempt>.tmp/attempt.json when record is nil.
func writeChain(t *testing.T, root, kind, chain, attempt string, record map[string]any) string {
	t.Helper()
	dir := filepath.Join(root, kind+"-review", chain, attempt)
	name, body := "record.json", []byte(nil)
	if record == nil {
		dir = filepath.Join(root, kind+"-review", chain, "."+attempt+".tmp")
		name, body = "attempt.json", []byte("{}")
	} else {
		var err error
		if body, err = json.Marshal(record); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func rec(issue int, findings ...[3]string) map[string]any {
	fs := []any{}
	for _, f := range findings {
		var d any
		if f[2] != "" {
			d = f[2]
		}
		fs = append(fs, map[string]any{"finding_id": f[0], "severity": f[1], "decision": d})
	}
	return map[string]any{
		"schema_version": 6, "issue_spec": nil,
		"trajectory": map[string]any{"repo": "CorneeldH/lighthouse", "issue": issue},
		"findings":   fs, "written_at": "2026-11-20T10:00:00+00:00",
	}
}

func rows(t *testing.T, db *sql.DB, where string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM findings WHERE ` + where).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

var fixedNow = func() time.Time { return time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC) }

func TestFindingDecision(t *testing.T) {
	for in, want := range map[string]string{
		"accept": "adopted", "spec": "adopted", "minor_yes": "adopted",
		"reject": "rejected", "minor_no": "rejected",
		"accepted_open": "left_open", "defer": "left_open", "": "",
	} {
		if got := FindingDecision(in); got != want {
			t.Errorf("FindingDecision(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIndexRecordsLinksFindings(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	path := writeChain(t, root, "plan", chainC1, attemptA1, rec(376, [3]string{"r1-f1", "BLOCKER", "accept"}, [3]string{"r1-f2", "MINOR", "minor_no"}))
	data, _ := os.ReadFile(path)
	res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.New != 2 || len(res.Skipped) != 0 {
		t.Fatalf("result = %+v, want New 2", res)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM findings f JOIN trajectories t ON t.id = f.trajectory_id
		WHERE t.repo = 'CorneeldH/lighthouse' AND t.issue = 376 AND f.component = 'plan_review'
		AND f.record_sum = ? AND f.record_path = ? AND f.source = 'plan-review-record'
		AND ((f.finding_key = 'r1-f1' AND f.decision = 'adopted' AND f.severity = 'BLOCKER' AND f.source_id = 'plan/c1/A1/r1-f1')
		  OR (f.finding_key = 'r1-f2' AND f.decision = 'rejected' AND f.severity = 'MINOR'))`,
		Sum(data), path).Scan(&n); err != nil || n != 2 {
		t.Errorf("matching rows = %d (%v), want 2", n, err)
	}
}

func TestIndexRecordsDetectsChangedFile(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", chainC1, attemptA1, rec(376, [3]string{"r1-f1", "MAJOR", "accept"}, [3]string{"r1-f2", "MINOR", "accept"}))
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	writeChain(t, root, "plan", chainC1, attemptA1, rec(376, [3]string{"r1-f1", "MAJOR", "reject"}, [3]string{"r1-f2", "MINOR", "reject"}))
	res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
	if err != nil || res.Updated != 2 || res.New != 0 || res.Unchanged != 0 {
		t.Fatalf("second = %+v, %v; want Updated 2", res, err)
	}
	if n := rows(t, db, `decision = 'rejected'`); n != 2 {
		t.Errorf("rejected rows = %d, want 2", n)
	}
	if n := rows(t, db, `1 = 1`); n != 2 {
		t.Errorf("rows = %d, want 2", n)
	}
	res, err = IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
	if err != nil || res.Unchanged != 2 || res.Updated != 0 {
		t.Errorf("third = %+v, %v; want Unchanged 2", res, err)
	}
}

func TestIndexRecordsNewestAttemptWins(t *testing.T) {
	two := rec(376, [3]string{"r1-f1", "MAJOR", "accept"}, [3]string{"r1-f2", "MINOR", "accept"})
	t.Run("newest attempt only staged", func(t *testing.T) {
		ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
		writeChain(t, root, "plan", chainC1, attemptA1, two)
		if res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil || res.New != 2 {
			t.Fatalf("first = %+v, %v", res, err)
		}
		writeChain(t, root, "plan", chainC1, "A2", nil)
		res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
		if err != nil || res.Removed != 2 {
			t.Fatalf("second = %+v, %v; want Removed 2", res, err)
		}
		if n := rows(t, db, `1 = 1`); n != 0 {
			t.Errorf("rows = %d, want 0", n)
		}
	})
	t.Run("newest attempt has record", func(t *testing.T) {
		ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
		writeChain(t, root, "plan", chainC1, attemptA1, two)
		if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
			t.Fatal(err)
		}
		writeChain(t, root, "plan", chainC1, "A2", rec(376, [3]string{"r1-f1", "MAJOR", "accept"}))
		res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
		if err != nil || res.Removed != 2 || res.New != 1 {
			t.Fatalf("second = %+v, %v; want Removed 2, New 1", res, err)
		}
		if n := rows(t, db, `source_id = 'plan/c1/A2/r1-f1'`); n != 1 {
			t.Errorf("A2 rows = %d, want 1", n)
		}
		if n := rows(t, db, `1 = 1`); n != 1 {
			t.Errorf("rows = %d, want 1", n)
		}
	})
}

func TestIndexRecordsSkipsWithoutTrajectory(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	null := rec(1, [3]string{"r1-f1", "MAJOR", "accept"})
	null["trajectory"] = nil
	writeChain(t, root, "plan", "null", attemptA1, null)
	old := rec(1, [3]string{"r1-f1", "MAJOR", "accept"})
	old["schema_version"] = 5
	delete(old, "trajectory")
	writeChain(t, root, "spec", "old", attemptA1, old)
	res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if n := rows(t, db, `1 = 1`); n != 0 || res.New != 0 {
		t.Errorf("rows = %d, New = %d, want none", n, res.New)
	}
	if len(res.Skipped) != 2 {
		t.Fatalf("Skipped = %+v, want 2", res.Skipped)
	}
	for _, s := range res.Skipped {
		if !strings.Contains(s.Reason, "trajectory") || s.Path == "" {
			t.Errorf("skip = %+v, want a reason naming trajectory and a path", s)
		}
	}
}

func TestIndexRecordsSpecIsIssue(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	r := rec(42, [3]string{"r1-f1", "MAJOR", "accept"})
	r["issue_spec"] = map[string]any{"issue": 42, "file": "issue-42.md"}
	writeChain(t, root, "plan", chainC1, attemptA1, r)
	if res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil || res.New != 1 {
		t.Fatalf("result = %+v, %v", res, err)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM findings f JOIN trajectories t ON t.id = f.trajectory_id WHERE t.issue = 42`).Scan(&n); err != nil || n != 1 {
		t.Errorf("linked rows = %d (%v), want 1", n, err)
	}
}

func TestIndexRecordsBadChainDoesNotStopTheRest(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	bad := rec(1, [3]string{"r1-f1", "MAJOR", "accept"})
	bad["written_at"] = "0001-01-01T00:00:00Z"
	writeChain(t, root, "plan", "a-bad", attemptA1, bad)
	unreadable := writeChain(t, root, "plan", "b-unreadable", attemptA1, rec(2, [3]string{"r1-f1", "MAJOR", "accept"}))
	if err := os.Chmod(unreadable, 0); err != nil {
		t.Fatal(err)
	}
	writeChain(t, root, "plan", "c-good", attemptA1, rec(3, [3]string{"r1-f1", "MAJOR", "accept"}))
	res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
	if err != nil {
		t.Fatalf("IndexRecords: %v", err)
	}
	if res.New != 1 || rows(t, db, `source_id LIKE 'plan/c-good/%'`) != 1 {
		t.Errorf("res = %+v, want the good chain indexed", res)
	}
	want := 1
	if os.Geteuid() != 0 {
		want = 2
	}
	if len(res.Skipped) != want {
		t.Errorf("Skipped = %+v, want %d", res.Skipped, want)
	}
}

func runRows(t *testing.T, db *sql.DB, where string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM review_runs WHERE ` + where).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestIndexRecordsWritesRunWithoutFindings(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	r := rec(376)
	r["outcome"] = "converged"
	path := writeChain(t, root, "plan", chainC1, attemptA1, r)
	data, _ := os.ReadFile(path)
	res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
	if err != nil || res.Runs != 1 || res.New != 0 || len(res.Skipped) != 0 {
		t.Fatalf("res = %+v, %v; want Runs 1", res, err)
	}
	if n := runRows(t, db, `finding_count = 0 AND outcome = 'converged' AND component = 'plan_review'
		AND source = 'plan-review-record' AND record_sum = '`+Sum(data)+`' AND trajectory_id IS NOT NULL
		AND ran_at LIKE '2026-11-20T10:00:00%'`); n != 1 {
		t.Errorf("matching run rows = %d, want 1", n)
	}
}

func TestIndexRecordsUnlinkedRecordGetsRunAndSkip(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	null := rec(1, [3]string{"r1-f1", "MAJOR", "accept"})
	null["trajectory"] = nil
	writeChain(t, root, "spec", "u", attemptA1, null)
	res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
	if err != nil || res.Runs != 1 || len(res.Skipped) != 1 {
		t.Fatalf("res = %+v, %v; want Runs 1 and one Skip", res, err)
	}
	if n := runRows(t, db, `trajectory_id IS NULL AND unlinked_reason = 'no_repos' AND component = 'spec_review'`); n != 1 {
		t.Errorf("unlinked run rows = %d, want 1", n)
	}
	if n := rows(t, db, `1 = 1`); n != 0 {
		t.Errorf("finding rows = %d, want 0", n)
	}
}

func TestIndexRecordsUnreadableRecordWritesNoRun(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	bad := rec(1)
	bad["written_at"] = "nonsense"
	writeChain(t, root, "plan", "bad", attemptA1, bad)
	path := writeChain(t, root, "plan", "json", attemptA1, rec(2))
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
	if err != nil || len(res.Skipped) != 2 || res.Runs != 0 {
		t.Fatalf("res = %+v, %v; want 2 skips, no runs", res, err)
	}
	if n := runRows(t, db, `1 = 1`); n != 0 {
		t.Errorf("run rows = %d, want 0", n)
	}
}

func TestIndexRecordsSameSumChangesNothing(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", chainC1, attemptA1, rec(376, [3]string{"r1-f1", "MAJOR", "accept"}))
	writeChain(t, root, "plan", "c2", attemptA1, rec(377))
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
	if err != nil || res.Runs != 0 || res.New != 0 || res.Updated != 0 || res.Removed != 0 || res.Unchanged != 1 {
		t.Fatalf("res = %+v, %v; want only Unchanged 1", res, err)
	}
	if n := runRows(t, db, `1 = 1`); n != 2 {
		t.Errorf("run rows = %d, want 2", n)
	}
}

func TestIndexRecordsNewerAttemptReplacesRun(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", chainC1, attemptA1, rec(376, [3]string{"r1-f1", "MAJOR", "accept"}))
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	writeChain(t, root, "plan", chainC1, "A2", rec(376))
	res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
	if err != nil || res.Runs != 1 || res.Removed != 1 {
		t.Fatalf("res = %+v, %v; want Runs 1, Removed 1 (findings only)", res, err)
	}
	if n := runRows(t, db, `1 = 1`); n != 1 {
		t.Errorf("run rows = %d, want 1", n)
	}
	if n := runRows(t, db, `source_id LIKE 'plan/c1/A2/%' AND finding_count = 0`); n != 1 {
		t.Errorf("A2 run rows = %d, want 1", n)
	}
}

func TestIndexRecordsAbortedOutcome(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	r := rec(376, [3]string{"r1-f1", "MAJOR", ""}, [3]string{"r1-f2", "MINOR", ""})
	r["outcome"] = "aborted"
	writeChain(t, root, "plan", chainC1, attemptA1, r)
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	if n := runRows(t, db, `outcome = 'aborted' AND finding_count = 2`); n != 1 {
		t.Errorf("aborted run rows = %d, want 1", n)
	}
}

func TestIndexRecordsFailureKeepsOldRows(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", chainC1, attemptA1, rec(376, [3]string{"r1-f1", "MAJOR", "accept"}))
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER fail_finding BEFORE INSERT ON findings WHEN NEW.finding_key = 'boom'
		BEGIN SELECT RAISE(ABORT, 'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	writeChain(t, root, "plan", chainC1, "A2", rec(376, [3]string{"r1-f1", "MAJOR", "accept"}, [3]string{"boom", "MAJOR", "accept"}))
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err == nil {
		t.Fatal("IndexRecords succeeded, want the trigger failure")
	}
	if n := rows(t, db, `source_id = 'plan/c1/A1/r1-f1'`); n != 1 {
		t.Errorf("old finding rows = %d, want 1", n)
	}
	if n := runRows(t, db, `source_id LIKE 'plan/c1/A1/%'`); n != 1 {
		t.Errorf("old run rows = %d, want 1", n)
	}
	if n := runRows(t, db, `source_id LIKE 'plan/c1/A2/%'`) + rows(t, db, `source_id LIKE 'plan/c1/A2/%'`); n != 0 {
		t.Errorf("new rows = %d, want 0", n)
	}
}

func TestIndexLedgerWritesNoReviewRun(t *testing.T) {
	ctx, db := context.Background(), openIndexDB(t)
	path := filepath.Join(t.TempDir(), "ledger.md")
	body := "# SDD ledger — plan: plans/issue-5-x.md\nTask 1: done. Ruling: ok\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	tr := &Trajectory{Repo: "CorneeldH/lighthouse", Issue: 5}
	res, err := IndexLedger(ctx, db, path, tr, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if res.Runs != 0 || runRows(t, db, `1 = 1`) != 0 {
		t.Errorf("res = %+v, run rows = %d, want none", res, runRows(t, db, `1 = 1`))
	}
}

// reviewersOf follows the real composition of round 1 in the record: a fallback ran Opus alone, a
// paired round 1 ran Codex and Opus, any other Codex round ran Codex alone (the agents skill,
// Opus failed, or a codex variant that skipped the Opus side).
func TestReviewersOf(t *testing.T) {
	cases := []struct {
		name, mode string
		paired     bool
		want       string
	}{
		{"paired", "codex", true, `["codex","opus"]`},
		{"same family paired", "codex_same_family", true, `["codex","opus"]`},
		{"codex only (agents skill, Opus failed, variant codex)", "codex", false, `["codex"]`},
		{"same family alone", "codex_same_family", false, `["codex"]`},
		// An Opus-only round: a Codex failure or variant:…=opus, both recorded as fallback.
		{"fallback", "fallback", false, `["opus"]`},
		{"no review_mode", "", true, `null`},
	}
	for _, c := range cases {
		got, _ := json.Marshal(reviewersOf(c.mode, c.paired))
		if string(got) != c.want {
			t.Errorf("%s: reviewersOf = %s, want %s", c.name, got, c.want)
		}
	}
}

func runCols(t *testing.T, db *sql.DB) (mode, reviewers sql.NullString, assignment string, applied sql.NullInt64) {
	t.Helper()
	err := db.QueryRow(`SELECT review_mode, reviewers, assignment, assignment_applied FROM review_runs`).
		Scan(&mode, &reviewers, &assignment, &applied)
	if err != nil {
		t.Fatalf("read review_runs: %v", err)
	}
	return
}

func TestIndexRecordsReviewRunColumns(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	r := rec(572)
	r["review_mode"] = "fallback"
	r["assignment"] = "variant:plan_review=codex"
	r["assignment_applied"] = true
	writeChain(t, root, "plan", chainC1, attemptA1, r)
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	mode, reviewers, assignment, applied := runCols(t, db)
	if mode.String != "fallback" || reviewers.String != `["opus"]` || assignment != "variant:plan_review=codex" ||
		!applied.Valid || applied.Int64 != 1 {
		t.Errorf("columns = %v %v %q %v; want fallback [\"opus\"] variant:plan_review=codex 1", mode, reviewers, assignment, applied)
	}
	if n := runRows(t, db, `finding_count = 0`); n != 1 {
		t.Errorf("zero-finding run rows = %d, want 1", n)
	}

	r["review_mode"] = "codex"
	r["assignment_applied"] = false
	r["paired"] = true
	writeChain(t, root, "plan", chainC1, attemptA1, r)
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	mode, reviewers, _, applied = runCols(t, db)
	if mode.String != "codex" || reviewers.String != `["codex","opus"]` || !applied.Valid || applied.Int64 != 0 {
		t.Errorf("after change = %v %v %v; want codex both 0", mode, reviewers, applied)
	}

	// A codex round 1 without a pair (the agents skill writes the same review_mode) is Codex alone.
	r["paired"] = false
	writeChain(t, root, "plan", chainC1, attemptA1, r)
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, reviewers, _, _ = runCols(t, db); reviewers.String != `["codex"]` {
		t.Errorf("unpaired codex reviewers = %v, want [\"codex\"]", reviewers)
	}
}

func TestIndexRecordsWithoutAssignmentIsStandard(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", chainC1, attemptA1, rec(572))
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	mode, reviewers, assignment, applied := runCols(t, db)
	if assignment != "standard" || applied.Valid {
		t.Errorf("assignment = %q, applied = %v; want standard, NULL", assignment, applied)
	}
	if mode.Valid || reviewers.Valid {
		t.Errorf("mode = %v, reviewers = %v; want NULL for a record without review_mode", mode, reviewers)
	}
}

func findingReviewerCols(t *testing.T, db *sql.DB, key string) (src, sevCodex, sevFallback sql.NullString, source, severity string) {
	t.Helper()
	err := db.QueryRow(`SELECT reviewer_source, severity_codex, severity_fallback, source, severity FROM findings
		WHERE finding_key = ?`, key).Scan(&src, &sevCodex, &sevFallback, &source, &severity)
	if err != nil {
		t.Fatalf("read finding %s: %v", key, err)
	}
	return
}

func recWithSources(issue int) map[string]any {
	r := rec(issue, [3]string{"F1", "major", ""}, [3]string{"F2", "minor", ""}, [3]string{"F3", "critical", ""})
	fs := r["findings"].([]any)
	set := func(i int, src string, by map[string]any) {
		fs[i].(map[string]any)["source"] = src
		fs[i].(map[string]any)["severity_by_source"] = by
	}
	set(0, "codex", map[string]any{"codex": "major"})
	set(1, "fallback", map[string]any{"fallback": "minor"})
	set(2, "both", map[string]any{"codex": "critical", "fallback": "major"})
	return r
}

func TestIndexFindingReviewerSource(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", chainC1, attemptA1, recWithSources(572))
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ key, src, codex, fallback, severity string }{
		{"F1", "codex", "major", "", "major"},
		{"F2", "fallback", "", "minor", "minor"},
		{"F3", "both", "critical", "major", "critical"},
	} {
		src, codex, fallback, source, severity := findingReviewerCols(t, db, c.key)
		if src.String != c.src || codex.String != c.codex || fallback.String != c.fallback ||
			codex.Valid != (c.codex != "") || fallback.Valid != (c.fallback != "") {
			t.Errorf("%s: reviewer_source %v codex %v fallback %v; want %s %q %q", c.key, src, codex, fallback, c.src, c.codex, c.fallback)
		}
		if source != "plan-review-record" || severity != c.severity {
			t.Errorf("%s: source %q severity %q; want plan-review-record %q", c.key, source, severity, c.severity)
		}
	}

	r := recWithSources(572)
	r["findings"].([]any)[0].(map[string]any)["source"] = "both"
	r["findings"].([]any)[0].(map[string]any)["severity_by_source"] = map[string]any{"codex": "major", "fallback": "minor"}
	r["written_at"] = "2026-11-20T11:00:00+00:00"
	writeChain(t, root, "plan", chainC1, attemptA1, r)
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	src, codex, fallback, _, _ := findingReviewerCols(t, db, "F1")
	if src.String != "both" || codex.String != "major" || fallback.String != "minor" {
		t.Errorf("after change: %v %v %v; want both major minor", src, codex, fallback)
	}
}

func TestIndexFindingWithoutSource(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", chainC1, attemptA1, rec(572, [3]string{"V1", "major", ""}))
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	src, codex, fallback, _, _ := findingReviewerCols(t, db, "V1")
	if src.Valid || codex.Valid || fallback.Valid {
		t.Errorf("columns = %v %v %v; want all NULL", src, codex, fallback)
	}
}

// derivedRecord is a record without trajectory that carries what Trace needs.
func derivedRecord(chain string) map[string]any {
	r := rec(1, [3]string{"r1-f1", "MAJOR", "accept"})
	delete(r, "trajectory")
	r["chain_key"] = chain
	r["reviewed_sha"] = "abc"
	return r
}

func TestIndexDerivedTrajectory(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "issue-572-x", attemptA1, derivedRecord("issue-572-x"))
	repos := []ServedRepo{{Slug: "o/a", Dir: "/a"}, {Slug: "o/b", Dir: "/b"}}
	oldHas := hasCommit
	hasCommit = func(dir, sha string) bool { return dir == "/b" && sha == "abc" }
	t.Cleanup(func() { hasCommit = oldHas })
	res, err := IndexRecords(ctx, db, root, fixedNow, repos, IndexOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.New != 1 || len(res.Skipped) != 0 {
		t.Errorf("res = %+v, want New 1 and no Skip", res)
	}
	if n := runRows(t, db, `trajectory_id IS NOT NULL AND unlinked_reason IS NULL`); n != 1 {
		t.Errorf("linked run rows = %d, want 1", n)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM findings f JOIN trajectories t ON t.id = f.trajectory_id WHERE t.repo = 'o/b' AND t.issue = 572`).Scan(&n); err != nil || n != 1 {
		t.Errorf("finding rows = %d (%v), want 1", n, err)
	}
}

func TestIndexAmbiguousDerivationStaysUnlinked(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "issue-572-x", attemptA1, derivedRecord("issue-572-x"))
	repos := []ServedRepo{{Slug: "o/a", Dir: "/a"}, {Slug: "o/b", Dir: "/b"}}
	oldHas := hasCommit
	hasCommit = func(string, string) bool { return true }
	t.Cleanup(func() { hasCommit = oldHas })
	res, err := IndexRecords(ctx, db, root, fixedNow, repos, IndexOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0].Reason, "no trajectory") || !strings.Contains(res.Skipped[0].Reason, "no_repo") {
		t.Errorf("Skipped = %+v, want the no-trajectory skip naming no_repo", res.Skipped)
	}
	if n := runRows(t, db, `trajectory_id IS NULL AND unlinked_reason = 'no_repo'`); n != 1 {
		t.Errorf("unlinked run rows = %d, want 1", n)
	}
	if n := rows(t, db, `1 = 1`); n != 0 {
		t.Errorf("finding rows = %d, want 0", n)
	}
}

// A record whose assignment the database cannot take is a skip of that chain, not an error that
// aborts the index: the other chains are still written.
func TestIndexRecordsSkipsBadAssignment(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	bad := rec(572, [3]string{"r1-f1", "MAJOR", "accept"})
	bad["assignment"] = "variant:foo"
	bad["assignment_applied"] = true
	writeChain(t, root, "plan", "bad", attemptA1, bad)
	writeChain(t, root, "plan", "good", attemptA1, rec(573))
	res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
	if err != nil {
		t.Fatalf("IndexRecords: %v, want the bad record skipped", err)
	}
	if len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0].Reason, "assignment") {
		t.Errorf("Skipped = %+v, want one skip naming the assignment", res.Skipped)
	}
	if n := runRows(t, db, `1 = 1`); n != 1 || rows(t, db, `1 = 1`) != 0 {
		t.Errorf("run rows = %d, finding rows = %d; want only the good chain's run", n, rows(t, db, `1 = 1`))
	}
}

func TestIndexRecordsChainDirWithoutAttemptsRemovesStaleRows(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	path := writeChain(t, root, "plan", chainC1, attemptA1, rec(376, [3]string{"r1-f1", "MAJOR", "accept"}))
	if _, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{}); err != nil {
		t.Fatal(err)
	}
	// the chain directory stays, its only attempt goes
	if err := os.RemoveAll(filepath.Dir(filepath.Dir(path)) + "/A1"); err != nil {
		t.Fatal(err)
	}
	res, err := IndexRecords(ctx, db, root, fixedNow, nil, IndexOptions{})
	if err != nil || res.Removed != 1 {
		t.Fatalf("res = %+v, %v; want Removed 1", res, err)
	}
	if n := rows(t, db, `1 = 1`); n != 0 {
		t.Errorf("rows = %d, want 0", n)
	}
}

// fakeDerive replaces derive with fn and returns the number of calls made to it.
func fakeDerive(t *testing.T, fn func(deriveInput, []ServedRepo) Derivation) *int {
	t.Helper()
	old := derive
	t.Cleanup(func() { derive = old })
	calls := new(int)
	derive = func(in deriveInput, repos []ServedRepo) Derivation {
		*calls++
		return fn(in, repos)
	}
	return calls
}

func linkedTo(repo string, issue int, by string) func(deriveInput, []ServedRepo) Derivation {
	return func(deriveInput, []ServedRepo) Derivation {
		return Derivation{Trajectory: Trajectory{Repo: repo, Issue: issue}, LinkedBy: by}
	}
}

func reasonOf(reason string) func(deriveInput, []ServedRepo) Derivation {
	return func(deriveInput, []ServedRepo) Derivation { return Derivation{Reason: reason} }
}

var servedA = []ServedRepo{{Slug: "o/a", Dir: "/a"}}

// runState is the link of the only review run: "o/a#572 by=<linked_by>" or "reason=<r>", plus
// its record sum and finding count.
func runState(t *testing.T, db *sql.DB) (link, sum string, count int) {
	t.Helper()
	var repo, reason, by sql.NullString
	var issue sql.NullInt64
	err := db.QueryRow(`SELECT t.repo, t.issue, r.unlinked_reason, r.linked_by, r.record_sum, r.finding_count
		FROM review_runs r LEFT JOIN trajectories t ON t.id = r.trajectory_id`).
		Scan(&repo, &issue, &reason, &by, &sum, &count)
	if err != nil {
		t.Fatalf("read review run: %v", err)
	}
	if reason.Valid {
		return "reason=" + reason.String + " by=" + by.String, sum, count
	}
	return fmt.Sprintf("%s#%d by=%s", repo.String, issue.Int64, by.String), sum, count
}

// findingStates lists every finding as "<key> o/a#572 by=<linked_by> sum=<sum>", ordered by key.
func findingStates(t *testing.T, db *sql.DB) []string {
	t.Helper()
	r, err := db.Query(`SELECT f.finding_key, t.repo, t.issue, coalesce(f.linked_by, ''), f.record_sum
		FROM findings f JOIN trajectories t ON t.id = f.trajectory_id ORDER BY f.finding_key, f.id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	var out []string
	for r.Next() {
		var key, repo, by, sum string
		var issue int
		if err := r.Scan(&key, &repo, &issue, &by, &sum); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%s %s#%d by=%s sum=%s", key, repo, issue, by, sum))
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func index(t *testing.T, db *sql.DB, root string, repos []ServedRepo, writeRoute bool) IndexResult {
	t.Helper()
	res, err := IndexRecords(context.Background(), db, root, fixedNow, repos, IndexOptions{WriteRoute: writeRoute})
	if err != nil {
		t.Fatalf("IndexRecords: %v", err)
	}
	return res
}

func twoFindings(chain string) map[string]any {
	r := derivedRecord(chain)
	r["findings"] = append(r["findings"].([]any), map[string]any{"finding_id": "r1-f2", "severity": "MINOR", "decision": "reject"})
	return r
}

// The relink bug itself: a run indexed without served repos is linked by a later run that can
// derive it, although the record file did not change.
func TestIndexRelinksRunWithSameHash(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	path := writeChain(t, root, "plan", "issue-572-x", attemptA1, derivedRecord("issue-572-x"))
	data, _ := os.ReadFile(path)
	calls := fakeDerive(t, linkedTo("o/a", 572, "chain_key+reviewed_sha"))
	index(t, db, root, nil, false)
	if link, _, _ := runState(t, db); link != "reason=no_repos by=" {
		t.Fatalf("after run without repos: %s, want reason=no_repos", link)
	}
	if n := rows(t, db, `1 = 1`); n != 0 || *calls != 0 {
		t.Fatalf("findings = %d, derive calls = %d; want 0 and 0", n, *calls)
	}
	res := index(t, db, root, servedA, false)
	if res.Runs != 1 || res.New != 1 {
		t.Errorf("res = %+v, want Runs 1 and New 1", res)
	}
	if link, sum, _ := runState(t, db); link != "o/a#572 by=chain_key+reviewed_sha" || sum != Sum(data) {
		t.Errorf("run = %s (sum %s), want o/a#572 by chain_key+reviewed_sha", link, sum)
	}
	want := []string{"r1-f1 o/a#572 by=chain_key+reviewed_sha sum=" + Sum(data)}
	if got := findingStates(t, db); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("findings = %v, want %v", got, want)
	}
}

// Without served repos nothing is derived: a linked row stays linked, also when the record
// changed, and its findings are written on the stored trajectory.
func TestIndexLinkedRowsStayWithoutRepos(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "issue-572-x", attemptA1, derivedRecord("issue-572-x"))
	calls := fakeDerive(t, linkedTo("o/a", 572, "chain_key+reviewed_sha"))
	index(t, db, root, servedA, false)

	path := writeChain(t, root, "plan", "issue-572-x", attemptA1, twoFindings("issue-572-x"))
	data, _ := os.ReadFile(path)
	res := index(t, db, root, nil, false)
	if res.Runs != 1 || res.New != 1 || res.Updated != 1 || res.Removed != 0 {
		t.Errorf("res = %+v, want Runs 1, New 1, Updated 1", res)
	}
	if link, sum, count := runState(t, db); link != "o/a#572 by=chain_key+reviewed_sha" || sum != Sum(data) || count != 2 {
		t.Errorf("run = %s sum %s count %d, want the stored link with the new sum and 2 findings", link, sum, count)
	}
	want := []string{
		"r1-f1 o/a#572 by=chain_key+reviewed_sha sum=" + Sum(data),
		"r1-f2 o/a#572 by=chain_key+reviewed_sha sum=" + Sum(data),
	}
	if got := findingStates(t, db); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("findings = %v, want %v", got, want)
	}
	res = index(t, db, root, nil, false)
	if res.Runs != 0 || res.New != 0 || res.Updated != 0 || res.Removed != 0 || res.Unchanged != 2 {
		t.Errorf("same hash: res = %+v, want only Unchanged 2", res)
	}
	if *calls != 1 {
		t.Errorf("derive calls = %d, want 1", *calls)
	}
}

// A derivation that turns from a trajectory into a reason takes the findings of the record away;
// the run row stays, unlinked, with its finding count.
func TestIndexDerivationChangeRemovesFindings(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "issue-572-x", attemptA1, twoFindings("issue-572-x"))
	fakeDerive(t, linkedTo("o/a", 572, "chain_key+reviewed_sha"))
	index(t, db, root, servedA, false)
	if n := rows(t, db, `1 = 1`); n != 2 {
		t.Fatalf("findings = %d, want 2", n)
	}
	r := twoFindings("issue-572-x")
	r["issue_spec"] = map[string]any{"issue": 9}
	writeChain(t, root, "plan", "issue-572-x", attemptA1, r)
	fakeDerive(t, reasonOf("issue_conflict"))
	res := index(t, db, root, servedA, false)
	if res.Removed != 2 || res.Runs != 1 || res.New != 0 || res.Updated != 0 {
		t.Errorf("res = %+v, want Removed 2 and Runs 1", res)
	}
	if n := rows(t, db, `1 = 1`); n != 0 {
		t.Errorf("findings = %d, want 0", n)
	}
	if link, _, count := runState(t, db); link != "reason=issue_conflict by=" || count != 2 {
		t.Errorf("run = %s count %d, want reason=issue_conflict and finding_count 2", link, count)
	}
}

// A derivation that gives another issue moves the findings of the record along, without duplicates.
func TestIndexFindingMovesWithRecord(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "issue-572-x", attemptA1, twoFindings("issue-572-x"))
	fakeDerive(t, linkedTo("o/a", 572, "chain_key+reviewed_sha"))
	index(t, db, root, servedA, false)
	r := twoFindings("issue-572-x")
	r["written_at"] = "2026-11-20T11:00:00+00:00"
	path := writeChain(t, root, "plan", "issue-572-x", attemptA1, r)
	data, _ := os.ReadFile(path)
	fakeDerive(t, linkedTo("o/a", 573, "commit_subject+plan_path"))
	res := index(t, db, root, servedA, false)
	if res.Updated != 2 || res.New != 0 || res.Removed != 0 || res.Runs != 1 {
		t.Errorf("res = %+v, want Updated 2 and Runs 1", res)
	}
	want := []string{
		"r1-f1 o/a#573 by=commit_subject+plan_path sum=" + Sum(data),
		"r1-f2 o/a#573 by=commit_subject+plan_path sum=" + Sum(data),
	}
	if got := findingStates(t, db); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("findings = %v, want %v", got, want)
	}
	if link, _, _ := runState(t, db); link != "o/a#573 by=commit_subject+plan_path" {
		t.Errorf("run = %s, want o/a#573", link)
	}
}

// A second run over the same records, linked and unlinked, writes nothing.
func TestIndexSecondRunChangesNothing(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "c-record", attemptA1, rec(376, [3]string{"r1-f1", "MAJOR", "accept"}))
	writeChain(t, root, "plan", "issue-572-x", attemptA1, derivedRecord("issue-572-x"))
	writeChain(t, root, "spec", "loose", attemptA1, derivedRecord("loose"))
	fakeDerive(t, func(in deriveInput, _ []ServedRepo) Derivation {
		if in.ChainKey == "loose" {
			return Derivation{Reason: "no_issue"}
		}
		return Derivation{Trajectory: Trajectory{Repo: "o/a", Issue: 572}, LinkedBy: "chain_key+reviewed_sha"}
	})
	first := index(t, db, root, servedA, false)
	if first.Runs != 3 || first.New != 2 {
		t.Fatalf("first = %+v, want Runs 3 and New 2", first)
	}
	res := index(t, db, root, servedA, false)
	if res.New != 0 || res.Updated != 0 || res.Removed != 0 || res.Runs != 0 || res.Unchanged != 2 {
		t.Errorf("second = %+v, want only Unchanged 2", res)
	}
}

// An unlinked row is derived again by review-index; the write route keeps its stored reason,
// except no_trajectory and no_repos.
func TestIndexUnlinkedRederivedOnReviewIndex(t *testing.T) {
	t.Run("no_issue", func(t *testing.T) {
		db, root := openIndexDB(t), t.TempDir()
		writeChain(t, root, "plan", "issue-572-x", attemptA1, derivedRecord("issue-572-x"))
		fakeDerive(t, reasonOf("no_issue"))
		index(t, db, root, servedA, false)
		calls := fakeDerive(t, linkedTo("o/a", 572, "chain_key+reviewed_sha"))
		index(t, db, root, servedA, true)
		if link, _, _ := runState(t, db); link != "reason=no_issue by=" || *calls != 0 {
			t.Errorf("write route: run = %s, derive calls = %d; want no_issue kept, 0 calls", link, *calls)
		}
		index(t, db, root, servedA, false)
		if link, _, _ := runState(t, db); link != "o/a#572 by=chain_key+reviewed_sha" || *calls != 1 {
			t.Errorf("review-index: run = %s, derive calls = %d; want linked, 1 call", link, *calls)
		}
	})
	for _, reason := range []string{"no_trajectory", "no_repos"} {
		t.Run(reason, func(t *testing.T) {
			db, root := openIndexDB(t), t.TempDir()
			writeChain(t, root, "plan", "issue-572-x", attemptA1, derivedRecord("issue-572-x"))
			fakeDerive(t, reasonOf("no_issue"))
			index(t, db, root, servedA, false)
			if _, err := db.Exec(`UPDATE review_runs SET unlinked_reason = ?`, reason); err != nil {
				t.Fatal(err)
			}
			calls := fakeDerive(t, linkedTo("o/a", 572, "chain_key+reviewed_sha"))
			res := index(t, db, root, servedA, true)
			if link, _, _ := runState(t, db); link != "o/a#572 by=chain_key+reviewed_sha" || *calls != 1 || res.Runs != 1 {
				t.Errorf("write route: run = %s, calls = %d, res = %+v; want linked after 1 call", link, *calls, res)
			}
		})
	}
}

// A linked row with linked_by and the same hash keeps its link without deriving, on both routes.
func TestIndexLinkedSameHashSkipsDerivation(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "issue-572-x", attemptA1, derivedRecord("issue-572-x"))
	fakeDerive(t, linkedTo("o/a", 572, "chain_key+reviewed_sha"))
	index(t, db, root, servedA, false)
	calls := fakeDerive(t, reasonOf("no_repo"))
	for _, writeRoute := range []bool{false, true} {
		res := index(t, db, root, servedA, writeRoute)
		if *calls != 0 || res.Runs != 0 || res.Unchanged != 1 {
			t.Errorf("writeRoute %v: calls = %d, res = %+v; want 0 calls and nothing written", writeRoute, *calls, res)
		}
	}
	if link, _, _ := runState(t, db); link != "o/a#572 by=chain_key+reviewed_sha" {
		t.Errorf("run = %s, want the link kept", link)
	}
}

// A record with a trajectory field is linked_by record and never derived.
func TestIndexRecordWithTrajectoryFieldIsRecordLinkedBy(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", chainC1, attemptA1, rec(376, [3]string{"r1-f1", "MAJOR", "accept"}))
	calls := fakeDerive(t, reasonOf("no_repo"))
	index(t, db, root, servedA, false)
	if *calls != 0 {
		t.Errorf("derive calls = %d, want 0", *calls)
	}
	if link, _, _ := runState(t, db); link != "CorneeldH/lighthouse#376 by=record" {
		t.Errorf("run = %s, want linked by record", link)
	}
	if got := findingStates(t, db); len(got) != 1 || !strings.Contains(got[0], "CorneeldH/lighthouse#376 by=record ") {
		t.Errorf("findings = %v, want one linked by record", got)
	}

	// Rows from before linked_by existed get it on the next run, although the record is unchanged.
	if _, err := db.Exec(`UPDATE findings SET linked_by = NULL; UPDATE review_runs SET linked_by = NULL`); err != nil {
		t.Fatal(err)
	}
	res := index(t, db, root, servedA, true)
	if res.Runs != 1 || res.Updated != 1 || *calls != 0 {
		t.Errorf("res = %+v, calls = %d; want Runs 1, Updated 1, no derivation", res, *calls)
	}
	if got := findingStates(t, db); len(got) != 1 || !strings.Contains(got[0], " by=record ") {
		t.Errorf("findings = %v, want linked_by record back", got)
	}
}

// The skip line only appears for a record that stays unlinked, and it names the reason.
func TestIndexNoSkipLineForDerivedRecord(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "issue-572-x", attemptA1, derivedRecord("issue-572-x"))
	loose := writeChain(t, root, "plan", "loose", attemptA1, derivedRecord("loose"))
	fakeDerive(t, func(in deriveInput, _ []ServedRepo) Derivation {
		if in.ChainKey == "loose" {
			return Derivation{Reason: "no_issue"}
		}
		return Derivation{Trajectory: Trajectory{Repo: "o/a", Issue: 572}, LinkedBy: "chain_key+reviewed_sha"}
	})
	res := index(t, db, root, servedA, false)
	if len(res.Skipped) != 1 || res.Skipped[0].Path != loose ||
		!strings.Contains(res.Skipped[0].Reason, "no trajectory in the record") || !strings.Contains(res.Skipped[0].Reason, "no_issue") {
		t.Errorf("Skipped = %+v, want one skip for the loose record naming no_issue", res.Skipped)
	}
}

// derive gets the plan or spec path of the record as DocPath, by its kind.
func TestIndexPassesDocPathToDerive(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	p := derivedRecord("p")
	p["plan"] = "docs/plan.md"
	p["spec"] = "docs/wrong.md"
	writeChain(t, root, "plan", "p", attemptA1, p)
	s := derivedRecord("s")
	s["spec"] = "docs/spec.md"
	writeChain(t, root, "spec", "s", attemptA1, s)
	got := map[string]string{}
	fakeDerive(t, func(in deriveInput, _ []ServedRepo) Derivation {
		got[in.Kind+" "+in.ChainKey] = in.DocPath + " " + in.ReviewedSHA
		return Derivation{Reason: "no_issue"}
	})
	index(t, db, root, servedA, false)
	if got["plan p"] != "docs/plan.md abc" || got["spec s"] != "docs/spec.md abc" {
		t.Errorf("derive inputs = %v", got)
	}
}

// fakePlanFile replaces planFile with fn and returns the calls it got, as "<sha>|<branch>|<path>".
func fakePlanFile(t *testing.T, fn func(dir, finalSHA, defaultBranch, path string) (string, bool)) *[]string {
	t.Helper()
	old := planFile
	t.Cleanup(func() { planFile = old })
	calls := new([]string)
	planFile = func(dir, finalSHA, defaultBranch, path string) (string, bool) {
		*calls = append(*calls, finalSHA+"|"+defaultBranch+"|"+path)
		return fn(dir, finalSHA, defaultBranch, path)
	}
	return calls
}

const threeTaskPlan = "# Plan\n## Task 1\n## Task 2\n### Task 3\n"

func planRecord(chain string) map[string]any {
	r := derivedRecord(chain)
	r["plan"] = "docs/plan.md"
	r["final_sha"] = "fff"
	return r
}

func derivedWithRepo(by string) func(deriveInput, []ServedRepo) Derivation {
	return func(deriveInput, []ServedRepo) Derivation {
		return Derivation{Trajectory: Trajectory{Repo: "o/a", Issue: 572}, LinkedBy: by,
			Repo: ServedRepo{Slug: "o/a", Dir: "/a", DefaultBranch: "trunk"}}
	}
}

func planCols(t *testing.T, db *sql.DB) (tasks sql.NullInt64, path sql.NullString) {
	t.Helper()
	if err := db.QueryRow(`SELECT plan_tasks, plan_path FROM trajectories WHERE repo = 'o/a' AND issue = 572`).Scan(&tasks, &path); err != nil {
		t.Fatalf("read plan columns: %v", err)
	}
	return
}

func TestIndexFillsPlanTasks(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "issue-572-x", attemptA1, planRecord("issue-572-x"))
	fakeDerive(t, derivedWithRepo("chain_key+reviewed_sha"))
	calls := fakePlanFile(t, func(string, string, string, string) (string, bool) { return threeTaskPlan, true })
	index(t, db, root, servedA, false)
	tasks, path := planCols(t, db)
	if !tasks.Valid || tasks.Int64 != 3 || path.String != "docs/plan.md" {
		t.Errorf("plan = %v %q, want 3 docs/plan.md", tasks, path.String)
	}
	if len(*calls) != 1 || (*calls)[0] != "fff|trunk|docs/plan.md" {
		t.Errorf("planFile calls = %v", *calls)
	}
}

func TestIndexNeverOverwritesPlanTasks(t *testing.T) {
	ctx, db, root := context.Background(), openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "issue-572-x", attemptA1, planRecord("issue-572-x"))
	fakeDerive(t, derivedWithRepo("chain_key+reviewed_sha"))
	fakePlanFile(t, func(string, string, string, string) (string, bool) { return "## Task 1\n", true })
	index(t, db, root, servedA, false)
	seven := 7
	if err := telemetry.SetPlan(ctx, db, "o/a", 572, &seven, "from/collect.md"); err != nil {
		t.Fatal(err)
	}
	// A changed record is derived again; the plan size from collect stays.
	r := planRecord("issue-572-x")
	r["written_at"] = "2026-01-02T00:00:00Z"
	writeChain(t, root, "plan", "issue-572-x", "A2", r)
	index(t, db, root, servedA, false)
	if tasks, path := planCols(t, db); tasks.Int64 != 7 || path.String != "from/collect.md" {
		t.Errorf("plan = %v %q, want 7 from/collect.md", tasks, path.String)
	}
}

func TestIndexSpecFillsNothing(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	r := planRecord("issue-572-x")
	r["spec"] = "docs/spec.md"
	writeChain(t, root, "spec", "issue-572-x", attemptA1, r)
	fakeDerive(t, derivedWithRepo("chain_key+reviewed_sha"))
	calls := fakePlanFile(t, func(string, string, string, string) (string, bool) { return threeTaskPlan, true })
	index(t, db, root, servedA, false)
	if tasks, _ := planCols(t, db); tasks.Valid || len(*calls) != 0 {
		t.Errorf("tasks = %v, planFile calls = %v; want nothing", tasks, *calls)
	}
}

func TestIndexRecordLinkedFillsNothing(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	r := planRecord("issue-572-x")
	r["trajectory"] = map[string]any{"repo": "o/a", "issue": 572}
	writeChain(t, root, "plan", "issue-572-x", attemptA1, r)
	calls := fakePlanFile(t, func(string, string, string, string) (string, bool) { return threeTaskPlan, true })
	index(t, db, root, servedA, false)
	if tasks, _ := planCols(t, db); tasks.Valid || len(*calls) != 0 {
		t.Errorf("tasks = %v, planFile calls = %v; want nothing", tasks, *calls)
	}
}

// planFile tries the commit the record was reviewed at, then the default branch on origin.
func TestIndexPlanFallbackToOriginDefault(t *testing.T) {
	old := gitShow
	t.Cleanup(func() { gitShow = old })
	var revs []string
	gitShow = func(dir, rev, path string) (string, bool) {
		revs = append(revs, dir+" "+rev+":"+path)
		return threeTaskPlan, rev == "origin/trunk"
	}
	text, ok := planFile("/a", "gone", "trunk", "docs/plan.md")
	if !ok || text != threeTaskPlan {
		t.Fatalf("planFile = %q, %v", text, ok)
	}
	want := []string{"/a gone:docs/plan.md", "/a origin/trunk:docs/plan.md"}
	if strings.Join(revs, ",") != strings.Join(want, ",") {
		t.Errorf("git show calls = %v, want %v", revs, want)
	}
	revs = nil
	if _, ok := planFile("/a", "", "", "docs/plan.md"); ok || len(revs) != 1 || revs[0] != "/a origin/main:docs/plan.md" {
		t.Errorf("without final_sha or default branch: ok %v, calls %v", ok, revs)
	}
	if _, ok := planFile("", "gone", "trunk", "docs/plan.md"); ok {
		t.Error("without a clone there is no plan")
	}
}

func TestIndexFailedFillNotRetriedOnLinkedRow(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "issue-572-x", attemptA1, planRecord("issue-572-x"))
	fakeDerive(t, derivedWithRepo("chain_key+reviewed_sha"))
	calls := fakePlanFile(t, func(string, string, string, string) (string, bool) { return "", false })
	index(t, db, root, servedA, false)
	if len(*calls) != 1 {
		t.Fatalf("first run: %d attempts, want 1", len(*calls))
	}
	for _, writeRoute := range []bool{false, true} {
		index(t, db, root, servedA, writeRoute)
		if len(*calls) != 1 {
			t.Errorf("writeRoute %v: %d attempts in total, want still 1", writeRoute, len(*calls))
		}
	}
	// A changed record is derived again, and the fill is tried again.
	r := planRecord("issue-572-x")
	r["written_at"] = "2026-01-02T00:00:00Z"
	writeChain(t, root, "plan", "issue-572-x", "A2", r)
	index(t, db, root, servedA, false)
	if len(*calls) != 2 {
		t.Errorf("after a changed record: %d attempts, want 2", len(*calls))
	}
}

// An unreadable chain directory is a skip with its reason, and stops nothing.
func TestIndexUnreadableChainIsSkip(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a directory of mode 0")
	}
	db, root := openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "a-locked", attemptA1, rec(1, [3]string{"r1-f1", "MAJOR", "accept"}))
	writeChain(t, root, "plan", "b-good", attemptA1, rec(2, [3]string{"r1-f1", "MAJOR", "accept"}))
	locked := filepath.Join(root, "plan-review", "a-locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	res := index(t, db, root, nil, false)
	want := []Skip{{Path: locked, Reason: "unreadable chain: open " + locked + ": permission denied"}}
	if fmt.Sprint(res.Skipped) != fmt.Sprint(want) {
		t.Errorf("Skipped = %+v, want %+v", res.Skipped, want)
	}
	if res.Runs != 1 || res.New != 1 {
		t.Errorf("res = %+v, want Runs 1 and New 1 of the good chain", res)
	}
}

// mustExec runs SQL on db that the test needs to succeed.
func mustExec(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.Exec(query); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// Every database error of indexChain stops IndexRecords with that error; one inside the
// transaction rolls back, so the rows of the earlier run stay and nothing counts.
func TestIndexChainDatabaseErrors(t *testing.T) {
	linked := linkedTo("o/a", 572, "chain_key+reviewed_sha")
	tests := []struct {
		name string
		// before runs once before the failing run: an index, a change of the record.
		before func(t *testing.T, db *sql.DB, root string)
		derive func(deriveInput, []ServedRepo) Derivation
		break_ string
		record map[string]any
		want   string
	}{
		{"read review run", nil, linked, `ALTER TABLE review_runs RENAME TO gone`, derivedRecord("issue-572-x"),
			"telemetry: read review run link: SQL logic error: no such table: review_runs (1)"},
		// A second trajectory row with a NULL id sorts first in the lookup and fails it, but never
		// matches the join of the run link.
		{"find trajectory", func(t *testing.T, db *sql.DB, root string) {
			index(t, db, root, servedA, false)
		}, linked, `ALTER TABLE trajectories RENAME TO gone;
			CREATE VIEW trajectories AS SELECT id, repo, issue FROM gone UNION ALL SELECT NULL, repo, issue FROM gone`,
			derivedRecord("issue-572-x"), `telemetry: find trajectory: sql: Scan error on column index 0, name "id": converting NULL to int64 is unsupported`},
		{"read finding link", nil, linked, `ALTER TABLE findings RENAME TO gone`, derivedRecord("issue-572-x"),
			"telemetry: read finding link: SQL logic error: no such table: findings (1)"},
		{"delete the chain", func(t *testing.T, db *sql.DB, root string) {
			index(t, db, root, servedA, false)
			writeChain(t, root, "plan", "issue-572-x", "A2", derivedRecord("issue-572-x"))
		}, linked, `CREATE TRIGGER boom BEFORE DELETE ON findings BEGIN SELECT RAISE(ABORT, 'no delete'); END`,
			derivedRecord("issue-572-x"), "no delete"},
		{"delete the findings of an unlinked record", func(t *testing.T, db *sql.DB, root string) {
			index(t, db, root, servedA, false)
			changed := derivedRecord("issue-572-x")
			changed["outcome"] = "converged"
			writeChain(t, root, "plan", "issue-572-x", attemptA1, changed)
			fakeDerive(t, reasonOf("no_issue"))
		}, linked, `CREATE TRIGGER boom BEFORE DELETE ON findings BEGIN SELECT RAISE(ABORT, 'no delete'); END`,
			derivedRecord("issue-572-x"), "no delete"},
		{"record the run", nil, linked, `CREATE TRIGGER boom BEFORE INSERT ON review_runs BEGIN SELECT RAISE(ABORT, 'no run'); END`,
			derivedRecord("issue-572-x"), "no run"},
		{"fill the plan", func(t *testing.T, _ *sql.DB, _ string) {
			fakePlanFile(t, func(string, string, string, string) (string, bool) { return threeTaskPlan, true })
		}, derivedWithRepo("chain_key+reviewed_sha"),
			`CREATE TRIGGER boom BEFORE UPDATE ON trajectories WHEN NEW.plan_tasks IS NOT NULL BEGIN SELECT RAISE(ABORT, 'no plan'); END`,
			planRecord("issue-572-x"), "no plan"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, root := openIndexDB(t), t.TempDir()
			writeChain(t, root, "plan", "issue-572-x", attemptA1, tt.record)
			fakeDerive(t, tt.derive)
			if tt.before != nil {
				tt.before(t, db, root)
			}
			var runsBefore, findingsBefore int
			if tt.before != nil {
				runsBefore, findingsBefore = runRows(t, db, `1 = 1`), rows(t, db, `1 = 1`)
			}
			mustExec(t, db, tt.break_)
			res, err := IndexRecords(context.Background(), db, root, fixedNow, servedA, IndexOptions{})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("IndexRecords error = %v, want one with %q", err, tt.want)
			}
			if res.Runs != 0 || res.New != 0 || res.Updated != 0 || res.Unchanged != 0 || res.Removed != 0 {
				t.Errorf("res = %+v, want nothing counted", res)
			}
			if tt.before != nil {
				if r, f := runRows(t, db, `1 = 1`), rows(t, db, `1 = 1`); r != runsBefore || f != findingsBefore {
					t.Errorf("rows after the failure: %d runs, %d findings; want %d and %d", r, f, runsBefore, findingsBefore)
				}
			}
		})
	}
}

// linkOf without served repos derives nothing: a stored link stays, a stored reason of the same
// hash stays (except no_trajectory), anything else is no_repos.
func TestLinkOfWithoutRepos(t *testing.T) {
	linked := telemetry.RunLink{Repo: "o/a", Issue: 572, LinkedBy: "chain_key+reviewed_sha", TrajectoryID: 7}
	tests := []struct {
		name            string
		stored          telemetry.RunLink
		found, sameHash bool
		want            Derivation
	}{
		{"stored link, other hash", linked, true, false,
			Derivation{Trajectory: Trajectory{Repo: "o/a", Issue: 572}, LinkedBy: "chain_key+reviewed_sha"}},
		{"stored reason, same hash", telemetry.RunLink{Reason: "no_issue"}, true, true, Derivation{Reason: "no_issue"}},
		{"stored reason, other hash", telemetry.RunLink{Reason: "no_issue"}, true, false, Derivation{Reason: "no_repos"}},
		{"stored no_trajectory, same hash", telemetry.RunLink{Reason: "no_trajectory"}, true, true, Derivation{Reason: "no_repos"}},
		{"no stored row", telemetry.RunLink{}, false, false, Derivation{Reason: "no_repos"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := fakeDerive(t, reasonOf("derived"))
			got := linkOf(nil, deriveInput{}, tt.stored, tt.found, tt.sameHash, nil, IndexOptions{WriteRoute: true})
			if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", tt.want) || *calls != 0 {
				t.Errorf("linkOf = %+v (derive calls %d), want %+v and none", got, *calls, tt.want)
			}
		})
	}
}

// A plan that is not in git (a work file) is read from the copy next to its record.json.
func TestPlanFileReadsRecordCopy(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	writeChain(t, root, "plan", "issue-572-x", attemptA1, planRecord("issue-572-x"))
	writeFile(t, filepath.Join(root, "plan-review", "issue-572-x", attemptA1, "plan.md"), threeTaskPlan)
	fakeDerive(t, derivedWithRepo("chain_key+reviewed_sha"))
	fakePlanFile(t, func(string, string, string, string) (string, bool) { return "", false })
	index(t, db, root, servedA, false)
	tasks, path := planCols(t, db)
	if !tasks.Valid || tasks.Int64 != 3 || path.String != "docs/plan.md" {
		t.Errorf("plan = %v %q, want 3 docs/plan.md", tasks, path.String)
	}
}

// Decisions as FindingDecision names them, so no literal repeats.
var (
	rbRejected = FindingDecision("reject")
	rbLeftOpen = FindingDecision("defer")
)

const (
	rbF1      = "f1"
	rbKind    = "roborev"
	rbAdopted = "adopted"
)

// rbFinding is a roborev finding as rec takes it: id, severity, decision.
func rbFinding(id, decision string) [3]string { return [3]string{id, "high", decision} }

// putRb writes a roborev record of chain with the given findings and indexes root.
func putRb(t *testing.T, root, chain string, findings ...[3]string) string {
	t.Helper()
	return writeChain(t, root, rbKind, chain, attemptA1, rec(723, findings...))
}

func indexRb(t *testing.T, db *sql.DB, root string) IndexResult {
	t.Helper()
	res, err := IndexRecords(context.Background(), db, root, fixedNow, nil, IndexOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestIndexRoborevRecord(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	path := writeChain(t, root, rbKind, "o-r--issue-1--abc", "20261120T100000Z-1", rec(723,
		rbFinding(rbF1, rbAdopted), rbFinding("f2", rbRejected), rbFinding("f3", rbLeftOpen)))
	if res := indexRb(t, db, root); res.New != 3 || len(res.Skipped) != 0 {
		t.Fatalf("result = %+v; want New 3", res)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM findings f JOIN trajectories t ON t.id = f.trajectory_id
		WHERE t.repo = 'CorneeldH/lighthouse' AND t.issue = 723 AND f.component = 'pr_review'
		AND f.reviewer_source = 'roborev' AND f.source = 'plan-review-record' AND f.record_path = ?
		AND f.source_id = 'roborev/o-r--issue-1--abc/20261120T100000Z-1/' || f.finding_key
		AND f.decision = CASE f.finding_key WHEN 'f1' THEN 'adopted' WHEN 'f2' THEN 'rejected' ELSE 'left_open' END`,
		path).Scan(&n); err != nil || n != 3 {
		t.Errorf("matching rows = %d (%v), want 3", n, err)
	}
	if res := indexRb(t, db, root); res.Unchanged != 3 || res.New != 0 {
		t.Errorf("second = %+v; want Unchanged 3", res)
	}
}

func TestIndexRoborevNoReviewRun(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	putRb(t, root, chainC1, rbFinding(rbF1, rbAdopted))
	indexRb(t, db, root)
	if n := runRows(t, db, `1 = 1`); n != 0 {
		t.Errorf("review_runs rows = %d, want none", n)
	}
}

func TestIndexRoborevOlderChainStays(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	putRb(t, root, "o-r--b--sha1", rbFinding(rbF1, rbAdopted))
	putRb(t, root, "o-r--b--sha2", rbFinding(rbF1, rbRejected))
	indexRb(t, db, root)
	if n := rows(t, db, `component = 'pr_review'`); n != 2 {
		t.Errorf("rows = %d, want 2 (one per chain)", n)
	}
}

func TestIndexRoborevBadRecordSkipped(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	bad := putRb(t, root, "broken")
	if err := os.WriteFile(bad, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	putRb(t, root, "good", rbFinding(rbF1, rbAdopted))
	res := indexRb(t, db, root)
	if len(res.Skipped) != 1 || res.Skipped[0].Path != bad || res.Skipped[0].Reason == "" || res.New != 1 {
		t.Errorf("result = %+v; want the bad record skipped with a reason and the good one indexed", res)
	}
}

func TestIndexRoborevWithoutTrajectorySkipped(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	r := rec(723, rbFinding(rbF1, rbAdopted))
	delete(r, "trajectory")
	path := writeChain(t, root, rbKind, chainC1, attemptA1, r)
	if res := indexRb(t, db, root); len(res.Skipped) != 1 || res.Skipped[0].Path != path || res.New != 0 {
		t.Errorf("result = %+v; want a skip with a reason and no rows", res)
	}
}

func TestIndexRoborevStagedOnly(t *testing.T) {
	db, root := openIndexDB(t), t.TempDir()
	putRb(t, root, chainC1, rbFinding(rbF1, rbAdopted))
	indexRb(t, db, root)
	writeChain(t, root, rbKind, chainC1, "A2", nil) // only .A2.tmp
	if res := indexRb(t, db, root); res.Removed != 1 {
		t.Fatalf("result = %+v; want Removed 1", res)
	}
	if n := rows(t, db, `component = 'pr_review'`); n != 0 {
		t.Errorf("rows = %d, want 0", n)
	}
}

func TestIndexRoborevBadFindingSkipped(t *testing.T) {
	cases := map[string][][3]string{
		"bad decision": {rbFinding(rbF1, "maybe")},
		"empty id":     {rbFinding("", rbAdopted)},
		"duplicate id": {rbFinding(rbF1, rbAdopted), rbFinding(rbF1, rbRejected)},
	}
	for name, fs := range cases {
		t.Run(name, func(t *testing.T) {
			db, root := openIndexDB(t), t.TempDir()
			path := putRb(t, root, chainC1, fs...)
			if res := indexRb(t, db, root); len(res.Skipped) != 1 || res.Skipped[0].Path != path || res.New != 0 {
				t.Errorf("result = %+v; want a skip with a reason and no rows", res)
			}
		})
	}
}
