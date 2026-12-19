package store

import (
	"context"
	"database/sql"
	"testing"
)

var syncTables = []string{"sessions", "setups", "usage", "trajectory_events", "findings", "review_runs", "trajectories"}

func syncDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := Open(context.Background(), t.TempDir()+"/lighthouse.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s.DB
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

func queryInt(t *testing.T, db *sql.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", q, err)
	}
	return n
}

func seedTrajectory(t *testing.T, db *sql.DB) {
	t.Helper()
	mustExec(t, db, `INSERT INTO trajectories (id, repo, issue, created_at) VALUES (1, 'o/r', 1, 't0')`)
}

func insertFinding(t *testing.T, db *sql.DB, sourceID string) {
	t.Helper()
	mustExec(t, db, `INSERT INTO findings (source, source_id, recorded_at, trajectory_id, component, finding_key, record_path, record_sum)
		VALUES ('review', ?, 't', 1, 'plan_review', 'k', 'p', 's')`, sourceID)
}

func TestSyncSeqInsertAndUpdate(t *testing.T) {
	db := syncDB(t)
	seedTrajectory(t, db)
	prev := queryInt(t, db, `SELECT n FROM sync_counter`)
	insertFinding(t, db, "f1")
	if got := queryInt(t, db, `SELECT sync_seq FROM findings WHERE source_id = 'f1'`); got != prev+1 {
		t.Fatalf("sync_seq after insert = %d, want %d", got, prev+1)
	}
	first := queryInt(t, db, `SELECT sync_seq FROM findings WHERE source_id = 'f1'`)
	mustExec(t, db, `UPDATE findings SET severity = 'major' WHERE source_id = 'f1'`)
	second := queryInt(t, db, `SELECT sync_seq FROM findings WHERE source_id = 'f1'`)
	if second != first+1 {
		t.Errorf("sync_seq after update = %d, want %d", second, first+1)
	}
	mustExec(t, db, `UPDATE findings SET sync_seq = 999 WHERE source_id = 'f1'`)
	if got := queryInt(t, db, `SELECT sync_seq FROM findings WHERE source_id = 'f1'`); got != 999 {
		t.Errorf("an update that only sets sync_seq changed it to %d, want 999", got)
	}
}

func TestSyncSeqStrictlyIncreasingAcrossTables(t *testing.T) {
	db := syncDB(t)
	seedTrajectory(t, db)
	mustExec(t, db, `INSERT INTO sessions (id, source, source_id, recorded_at, repo, harness, session_key, transcript_path, unlinked_reason, started_at)
		VALUES (1, 'claude', 's1', 't', 'o/r', 'claude', 'k1', '/p', 'main_only', 't')`)
	insertFinding(t, db, "f1")
	mustExec(t, db, `UPDATE trajectories SET route = '1' WHERE id = 1`)
	rows, err := db.Query(`SELECT sync_seq FROM (
		SELECT sync_seq FROM trajectories UNION ALL SELECT sync_seq FROM sessions UNION ALL SELECT sync_seq FROM findings)`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	seen := map[int]bool{}
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n <= 0 || seen[n] {
			t.Errorf("sync_seq %d is not positive and unique", n)
		}
		seen[n] = true
	}
	if len(seen) != 3 {
		t.Errorf("got %d numbers, want 3", len(seen))
	}
	if got, want := queryInt(t, db, `SELECT sync_seq FROM trajectories`), queryInt(t, db, `SELECT n FROM sync_counter`); got < queryInt(t, db, `SELECT sync_seq FROM findings`) || got != want {
		t.Errorf("trajectory seq %d, want the highest = counter %d", got, want)
	}
}

func TestTombstoneOnDelete(t *testing.T) {
	db := syncDB(t)
	seedTrajectory(t, db)
	insertFinding(t, db, "f1")
	mustExec(t, db, `INSERT INTO review_runs (source, source_id, recorded_at, trajectory_id, component, record_path, record_sum, ran_at, finding_count)
		VALUES ('review', 'r1', 't', 1, 'plan_review', 'p', 's', 't', 0)`)
	fSeq := queryInt(t, db, `SELECT sync_seq FROM findings WHERE source_id = 'f1'`)
	rSeq := queryInt(t, db, `SELECT sync_seq FROM review_runs WHERE source_id = 'r1'`)
	mustExec(t, db, `DELETE FROM findings WHERE source_id = 'f1'`)
	mustExec(t, db, `DELETE FROM review_runs WHERE source_id = 'r1'`)
	for _, c := range []struct {
		tbl, id string
		seq     int
	}{{"findings", "f1", fSeq}, {"review_runs", "r1", rSeq}} {
		var seq int
		err := db.QueryRow(`SELECT seq FROM sync_tombstones WHERE tbl = ? AND source = 'review' AND source_id = ?`, c.tbl, c.id).Scan(&seq)
		if err != nil {
			t.Fatalf("tombstone %s/%s: %v", c.tbl, c.id, err)
		}
		if seq <= c.seq {
			t.Errorf("tombstone %s seq %d, want above the row's %d", c.tbl, seq, c.seq)
		}
	}
}

func TestSyncTriggersPresentOnEveryTable(t *testing.T) {
	db := syncDB(t)
	want := map[string]bool{}
	for _, tbl := range syncTables {
		want[tbl+"_sync_ins"], want[tbl+"_sync_upd"] = true, true
	}
	want["findings_sync_del"], want["review_runs_sync_del"] = true, true
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'trigger'`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		delete(want, name)
	}
	for name := range want {
		t.Errorf("trigger %s is missing", name)
	}
}

func TestMigrationBackfillsExistingRows(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	before := migrationNamesBefore(t, "0027")
	if err := migrate(ctx, db, embeddedUpTo(t, before...)); err != nil {
		t.Fatalf("migrate to 26: %v", err)
	}
	seedTrajectory(t, db)
	mustExec(t, db, `INSERT INTO sessions (id, source, source_id, recorded_at, repo, harness, session_key, transcript_path, unlinked_reason, started_at)
		VALUES (1, 'claude', 's1', 't', 'o/r', 'claude', 'k1', '/p', 'main_only', 't'), (2, 'claude', 's2', 't', 'o/r', 'claude', 'k2', '/p', 'main_only', 't')`)
	insertFinding(t, db, "f1")
	if err := migrate(ctx, db, migrationFS); err != nil {
		t.Fatalf("migrate to 27: %v", err)
	}
	seen, max := collectSyncSeqs(t, db)
	lo := queryInt(t, db, `SELECT sync_seq FROM sessions WHERE id = 1`)
	hi := queryInt(t, db, `SELECT sync_seq FROM sessions WHERE id = 2`)
	if lo >= hi {
		t.Errorf("session 1 seq %d, session 2 seq %d: a lower id must get a lower number", lo, hi)
	}
	if len(seen) != 4 || max != 4 {
		t.Errorf("numbers %v, want contiguous 1..4", seen)
	}
	if got := queryInt(t, db, `SELECT n FROM sync_counter`); got != max {
		t.Errorf("counter = %d, want %d", got, max)
	}
}

// collectSyncSeqs reads every sync_seq of the synced tables; a NULL or repeated number is an error.
func collectSyncSeqs(t *testing.T, db *sql.DB) (map[int]bool, int) {
	t.Helper()
	seen := map[int]bool{}
	highest := 0
	for _, tbl := range syncTables {
		rows, err := db.Query(`SELECT sync_seq FROM ` + tbl)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var n sql.NullInt64
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
			if !n.Valid || seen[int(n.Int64)] {
				t.Errorf("%s: sync_seq %v is NULL or repeated", tbl, n)
			}
			seen[int(n.Int64)] = true
			highest = max(highest, int(n.Int64))
		}
		_ = rows.Close()
	}
	return seen, highest
}

func TestHubTablesAcceptRows(t *testing.T) {
	db := syncDB(t)
	mustExec(t, db, `INSERT INTO hub_machines (machine, last_sent) VALUES ('laptop', '2026-12-18T09:12:00Z')`)
	mustExec(t, db, `INSERT INTO hub_levellog (machine, repo, file_key, byte_offset, component, at, line)
		VALUES ('laptop', 'o/r', 'abc', 0, 'pr-create-gate', '2026-12-18T09:12:00Z', 'would have reported')`)
	if got := queryInt(t, db, `SELECT count(*) FROM hub_levellog WHERE component = 'pr-create-gate' AND at <> ''`); got != 1 {
		t.Errorf("hub_levellog rows = %d, want 1", got)
	}
}
