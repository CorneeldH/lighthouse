package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

type schemaRow struct{ Type, Name, SQL string }

func snapshot(t *testing.T, db *sql.DB) ([]schemaRow, int) {
	t.Helper()
	rows, err := db.Query(`SELECT type, name, coalesce(sql, '') FROM sqlite_master ORDER BY name`)
	if err != nil {
		t.Fatalf("read sqlite_master: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var out []schemaRow
	for rows.Next() {
		var r schemaRow
		if err := rows.Scan(&r.Type, &r.Name, &r.SQL); err != nil {
			t.Fatalf("scan: %v", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	return out, userVersion(t, db)
}

func userVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	return v
}

func bareDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", dsn(filepath.Join(t.TempDir(), "bare.db")))
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestMigrateTwice(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "lighthouse.db")

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	schema1, v1 := snapshot(t, s.DB)
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s, err = Open(ctx, path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer func() { _ = s.Close() }()
	schema2, v2 := snapshot(t, s.DB)

	if !reflect.DeepEqual(schema1, schema2) || v1 != v2 {
		t.Errorf("schema changed on second open:\n%v (v%d)\n%v (v%d)", schema1, v1, schema2, v2)
	}
	if v2 != 55 {
		t.Errorf("user_version = %d, want 55", v2)
	}
	assertTwiceTables(t, s.DB)
	assertTwiceColumns(t, s.DB)
	var n int
	if err := s.DB.QueryRow(`SELECT count(*) FROM meta WHERE key='created_at'`).Scan(&n); err != nil {
		t.Fatalf("count created_at: %v", err)
	}
	if n != 1 {
		t.Errorf("created_at rows = %d, want 1", n)
	}
}

func assertTwiceTables(t *testing.T, db *sql.DB) {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		t.Fatalf("list tables: %v", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan: %v", err)
		}
		tables = append(tables, name)
	}
	_ = rows.Close()
	if want := []string{"action_failures", "backlog_judgment", "backlog_suggestions", "brake_faults", "findings", "gate_run_days", "gate_runs", "hub_levellog", "hub_machines", "hub_origin", "hub_traj_attr", "meta", "otel_events", "otel_files", "pr_decisions", "recoveries", "recovery_items", "recovery_sample_prs", "recovery_samples", "review_runs", "runs", "schedule_slots", "scheduled_seen", "score_config_labels", "score_config_subjects", "score_configs", "scores", "sessions", "setup_switches", "setups", "skill_usage", "source_compare", "source_diff", "source_status", "sync_counter", "sync_tombstones", "test_gate_runs", "tick_state", "trajectories", "trajectory_clocks", "trajectory_events", "triage_estimates", "usage"}; !reflect.DeepEqual(tables, want) {
		t.Errorf("tables = %v, want %v", tables, want)
	}
}

func assertTwiceColumns(t *testing.T, db *sql.DB) {
	t.Helper()
	// column -> primary key position (0 = not part of the key)
	wantCols := map[string]map[string]int{
		"runs":            {"repo": 0, "issue": 0, "trigger_key": 0, "attempt": 0, "ended_at": 0, "outcome": 0, "permission_prompt": 0},
		"action_failures": {"action_key": 1},
		"tick_state":      {"repo": 1, "kind": 2, "key": 3},
		"schedule_slots":  {"repo": 1, "schedule": 2, "slot": 3, "outcome": 0, "reason": 0, "at": 0},
		"scheduled_seen":  {"repo": 1, "schedule": 2, "seen_through": 0, "seen_at": 0},
	}
	for table, want := range wantCols {
		cols := map[string]int{}
		info, err := db.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
		if err != nil {
			t.Fatalf("table_info %s: %v", table, err)
		}
		for info.Next() {
			var cid, notnull, pk int
			var name, typ string
			var dflt sql.NullString
			if err := info.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
				t.Fatalf("scan table_info: %v", err)
			}
			cols[name] = pk
		}
		_ = info.Close()
		for col, pk := range want {
			if got, ok := cols[col]; !ok || got != pk {
				t.Errorf("%s.%s: present = %v, pk = %d; want pk %d", table, col, ok, got, pk)
			}
		}
	}
}

func TestMigrationNumbering(t *testing.T) {
	tests := []struct {
		name    string
		files   []string
		wantErr string // empty: success
		wantVer int
	}{
		{"consecutive", []string{"0001_a.sql", "0002_b.sql"}, "", 2},
		{"gap", []string{"0001_a.sql", "0003_c.sql"}, "0002", 0},
		{"duplicate", []string{"0001_a.sql", "0001_b.sql"}, "0001", 0},
		{"short number", []string{"1_a.sql"}, "1_a.sql", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			for _, f := range tc.files {
				fsys[f] = &fstest.MapFile{Data: []byte("SELECT 1;")}
			}
			db := bareDB(t)
			err := migrate(context.Background(), db, fsys)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("migrate: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("migrate error = %v, want it to contain %q", err, tc.wantErr)
			}
			if v := userVersion(t, db); v != tc.wantVer {
				t.Errorf("user_version = %d, want %d", v, tc.wantVer)
			}
		})
	}
}

func TestMigrationFailsAtomically(t *testing.T) {
	db := bareDB(t)
	fsys := fstest.MapFS{"0001_a.sql": {Data: []byte("CREATE TABLE a(x); CREATE TABLE a(x);")}}
	if err := migrate(context.Background(), db, fsys); err == nil {
		t.Fatal("migrate succeeded on a failing file")
	}
	if v := userVersion(t, db); v != 0 {
		t.Errorf("user_version = %d, want 0", v)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name='a'`).Scan(&n); err != nil {
		t.Fatalf("query: %v", err)
	}
	if n != 0 {
		t.Errorf("table a exists after failed migration")
	}
}

func TestSchemaTooNew(t *testing.T) {
	db := bareDB(t)
	if _, err := db.Exec(`PRAGMA user_version = 99`); err != nil {
		t.Fatalf("set user_version: %v", err)
	}
	err := migrate(context.Background(), db, migrationFS)
	if !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("migrate error = %v, want ErrSchemaTooNew", err)
	}
	if v := userVersion(t, db); v != 99 {
		t.Errorf("user_version = %d, want 99", v)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master`).Scan(&n); err != nil {
		t.Fatalf("query: %v", err)
	}
	if n != 0 {
		t.Errorf("database touched: %d schema objects", n)
	}
}

func TestOpenSharedSchemaTooNew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "l.db")
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec(`PRAGMA user_version = 99`); err != nil {
		t.Fatalf("set user_version: %v", err)
	}
	s, err := OpenShared(context.Background(), path)
	if err == nil {
		_ = s.Close()
	}
	if !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("OpenShared error = %v, want ErrSchemaTooNew", err)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master`).Scan(&n); err != nil {
		t.Fatalf("query: %v", err)
	}
	if n != 0 {
		t.Errorf("database touched: %d schema objects", n)
	}
	var mode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if mode == "wal" {
		t.Errorf("journal_mode = wal: a refused database was changed")
	}
}

// TestApplyRereadsUserVersion covers the state another process leaves
// between migrate's first read and apply's transaction.
func TestApplyRereadsUserVersion(t *testing.T) {
	m := migration{number: 1, file: "0001_a.sql"}
	fsys := fstest.MapFS{m.file: {Data: []byte("CREATE TABLE a(x);")}}
	tests := []struct {
		name    string
		version int
		tooNew  bool
	}{
		{"already migrated", 1, false},
		{"newer than known", 2, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := bareDB(t)
			if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", tc.version)); err != nil {
				t.Fatalf("set user_version: %v", err)
			}
			err := apply(context.Background(), db, fsys, m, 1)
			if tc.tooNew != errors.Is(err, ErrSchemaTooNew) || (!tc.tooNew && err != nil) {
				t.Fatalf("apply error = %v, want ErrSchemaTooNew: %v", err, tc.tooNew)
			}
			var n int
			if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name='a'`).Scan(&n); err != nil {
				t.Fatalf("query: %v", err)
			}
			if n != 0 {
				t.Errorf("migration ran although user_version was %d", tc.version)
			}
			if v := userVersion(t, db); v != tc.version {
				t.Errorf("user_version = %d, want %d", v, tc.version)
			}
		})
	}
}

func TestEmbeddedMigrationsNumbered(t *testing.T) {
	if _, err := loadMigrations(migrationFS); err != nil {
		t.Fatalf("embedded migrations: %v", err)
	}
}

func TestNegativeUserVersion(t *testing.T) {
	db := bareDB(t)
	if _, err := db.Exec(`PRAGMA user_version = -1`); err != nil {
		t.Fatalf("set user_version: %v", err)
	}
	err := migrate(context.Background(), db, migrationFS)
	if err == nil || !strings.Contains(err.Error(), "-1") {
		t.Fatalf("migrate error = %v, want an error naming -1", err)
	}
	if v := userVersion(t, db); v != -1 {
		t.Errorf("user_version = %d, want -1", v)
	}
}

// embeddedUpTo is the embedded migration set up to and including file.
func embeddedUpTo(t *testing.T, files ...string) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	for _, f := range files {
		body, err := fs.ReadFile(migrationFS, f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		out[f] = &fstest.MapFile{Data: body}
	}
	return out
}

func TestMigrate0003KeepsTickState(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, "0001_meta.sql", "0002_runs.sql")); err != nil {
		t.Fatalf("migrate to 2: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO tick_state(repo, kind, key, value, updated_at) VALUES ('o/r', 'fingerprint', 'k', 'v', 't')`); err != nil {
		t.Fatalf("insert at v2: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO tick_state(repo, kind, key, value, updated_at) VALUES ('o/r', 'cleanup', 'w', '{}', 't')`); err == nil {
		t.Fatal("version 2 accepted kind cleanup")
	}
	if err := migrate(ctx, db, embeddedUpTo(t, "0001_meta.sql", "0002_runs.sql", "0003_cleanup.sql")); err != nil {
		t.Fatalf("migrate to 3: %v", err)
	}
	if v := userVersion(t, db); v != 3 {
		t.Errorf("user_version = %d, want 3", v)
	}
	var value string
	if err := db.QueryRow(`SELECT value FROM tick_state WHERE repo = 'o/r' AND kind = 'fingerprint' AND key = 'k'`).Scan(&value); err != nil || value != "v" {
		t.Errorf("fingerprint row after migration = %q, %v; want \"v\"", value, err)
	}
	if _, err := db.Exec(`INSERT INTO tick_state(repo, kind, key, value, updated_at) VALUES ('o/r', 'cleanup', 'w', '{}', 't')`); err != nil {
		t.Errorf("cleanup rejected after migration: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO tick_state(repo, kind, key, value, updated_at) VALUES ('o/r', 'bogus', 'w', '{}', 't')`); err == nil {
		t.Error("unknown kind accepted after migration")
	}
}

// 0037 lets tick_state hold rows of kind waiting and keeps the rows of the other kinds.
func TestMigrate0037TickStateWaiting(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, migrationsBefore(t, "0037_")...)); err != nil {
		t.Fatalf("migrate to 36: %v", err)
	}
	kinds := []string{"fingerprint", "deferred", "run", "cleanup"}
	for _, k := range kinds {
		if _, err := db.Exec(`INSERT INTO tick_state(repo, kind, key, value, updated_at) VALUES ('o/r', ?, 'k', ?, 't')`, k, "v-"+k); err != nil {
			t.Fatalf("seed %s at v36: %v", k, err)
		}
	}
	if err := migrate(ctx, db, migrationFS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, k := range kinds {
		var value string
		err := db.QueryRow(`SELECT value FROM tick_state WHERE repo = 'o/r' AND kind = ? AND key = 'k'`, k).Scan(&value)
		if err != nil || value != "v-"+k {
			t.Errorf("%s row after 0037 = %q, %v; want %q", k, value, err, "v-"+k)
		}
	}
	if _, err := db.Exec(`INSERT INTO tick_state(repo, kind, key, value, updated_at) VALUES ('o/r', 'waiting', '7', '{}', 't')`); err != nil {
		t.Errorf("waiting rejected: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO tick_state(repo, kind, key, value, updated_at) VALUES ('o/r', 'bogus', '7', '{}', 't')`); err == nil {
		t.Error("unknown kind accepted")
	}
}

// migrationsBefore names the embedded migrations that sort before the one with prefix.
func migrationsBefore(t *testing.T, prefix string) []string {
	t.Helper()
	all, err := fs.Glob(migrationFS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range all {
		if f < prefix {
			out = append(out, f)
		}
	}
	return out
}

// 0004 rebuilds runs to accept trigger fixpr: every row from before keeps its id and columns,
// the checks and the open-run index still hold.
func TestMigrate0004KeepsRuns(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, "0001_meta.sql", "0002_runs.sql", "0003_cleanup.sql")); err != nil {
		t.Fatalf("migrate to 3: %v", err)
	}
	insert := `INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command,
		branch, workspace_id, workplace_session, started_at, ended_at, outcome, reason)
		VALUES (?, 'o/r', ?, 's', 'start', ?, ?, 1, 'c', 'b', 'w', 'k', 't0', ?, ?, ?)`
	if _, err := db.Exec(insert, 41, 7, "handoff", "start:7", "t1", "done", "why"); err != nil {
		t.Fatalf("insert closed row at v3: %v", err)
	}
	if _, err := db.Exec(insert, 42, 7, "answer", "answer:9", nil, nil, ""); err != nil {
		t.Fatalf("insert open row at v3: %v", err)
	}
	if _, err := db.Exec(insert, 43, 8, "fixpr", "fixpr:12:abc", nil, nil, ""); err == nil {
		t.Fatal("version 3 accepted trigger fixpr")
	}
	if err := migrate(ctx, db, embeddedUpTo(t, "0001_meta.sql", "0002_runs.sql", "0003_cleanup.sql", "0004_runs_fixpr.sql")); err != nil {
		t.Fatalf("migrate to 4: %v", err)
	}
	if v := userVersion(t, db); v != 4 {
		t.Errorf("user_version = %d, want 4", v)
	}
	type row struct {
		ID                                                   int
		Trigger, Key, Workspace, Session, Ended, Out, Reason string
	}
	rows, err := db.Query(`SELECT id, trigger, trigger_key, workspace_id, workplace_session,
		coalesce(ended_at, ''), coalesce(outcome, ''), reason FROM runs ORDER BY id`)
	if err != nil {
		t.Fatalf("query runs: %v", err)
	}
	var got []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.ID, &r.Trigger, &r.Key, &r.Workspace, &r.Session, &r.Ended, &r.Out, &r.Reason); err != nil {
			t.Fatalf("scan: %v", err)
		}
		got = append(got, r)
	}
	_ = rows.Close()
	want := []row{
		{41, "handoff", "start:7", "w", "k", "t1", "done", "why"},
		{42, "answer", "answer:9", "w", "k", "", "", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("runs after migration = %+v, want %+v", got, want)
	}
	if _, err := db.Exec(insert, 43, 8, "fixpr", "fixpr:12:abc", nil, nil, ""); err != nil {
		t.Errorf("trigger fixpr rejected after migration: %v", err)
	}
	if _, err := db.Exec(insert, 44, 9, "bogus", "x:1", nil, nil, ""); err == nil {
		t.Error("unknown trigger accepted after migration")
	}
	if _, err := db.Exec(insert, 45, 7, "handoff", "handoff:3", nil, nil, ""); err == nil {
		t.Error("second open run of issue 7 accepted: runs_open_issue is gone")
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = 'runs_trigger'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("runs_trigger index count = %d, %v; want 1", n, err)
	}
}

// 0005 adds workspace_removed_at to runs: every row from before keeps its columns and has no mark.
func TestMigrate0005KeepsRuns(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, "0001_meta.sql", "0002_runs.sql", "0003_cleanup.sql", "0004_runs_fixpr.sql")); err != nil {
		t.Fatalf("migrate to 4: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command,
		branch, workspace_id, workplace_session, started_at, ended_at, outcome, reason)
		VALUES (41, 'o/r', 7, 's', 'start', 'fixpr', 'fixpr:7:abc', 1, 'c', 'b', 'w', 'k', 't0', 't1', 'done', 'why')`); err != nil {
		t.Fatalf("insert row at v4: %v", err)
	}
	if err := migrate(ctx, db, embeddedUpTo(t, "0001_meta.sql", "0002_runs.sql", "0003_cleanup.sql", "0004_runs_fixpr.sql", "0005_workspace_removed.sql")); err != nil {
		t.Fatalf("migrate to 5: %v", err)
	}
	if v := userVersion(t, db); v != 5 {
		t.Errorf("user_version = %d, want 5", v)
	}
	var trigger, key, branch, workspace, session, ended, outcome, reason string
	var removed sql.NullString
	err := db.QueryRow(`SELECT trigger, trigger_key, branch, workspace_id, workplace_session, ended_at, outcome, reason,
		workspace_removed_at FROM runs WHERE id = 41`).Scan(&trigger, &key, &branch, &workspace, &session, &ended, &outcome, &reason, &removed)
	if err != nil {
		t.Fatalf("read row after migration: %v", err)
	}
	got := []string{trigger, key, branch, workspace, session, ended, outcome, reason}
	if want := []string{"fixpr", "fixpr:7:abc", "b", "w", "k", "t1", "done", "why"}; !reflect.DeepEqual(got, want) {
		t.Errorf("row after migration = %q, want %q", got, want)
	}
	if removed.Valid {
		t.Errorf("workspace_removed_at = %q, want NULL", removed.String)
	}
}

// 0006 adds merge_sha and merge_error to runs: every row from before keeps its columns and has empty notes.
func TestMigrate0006KeepsRuns(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	upTo5 := []string{"0001_meta.sql", "0002_runs.sql", "0003_cleanup.sql", "0004_runs_fixpr.sql", "0005_workspace_removed.sql"}
	if err := migrate(ctx, db, embeddedUpTo(t, upTo5...)); err != nil {
		t.Fatalf("migrate to 5: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command,
		branch, workspace_id, workplace_session, started_at, ended_at, outcome, reason)
		VALUES (41, 'o/r', 7, 's', 'start', 'fixpr', 'fixpr:7:abc', 1, 'c', 'b', 'w', 'k', 't0', 't1', 'done', 'why')`); err != nil {
		t.Fatalf("insert row at v5: %v", err)
	}
	if err := migrate(ctx, db, embeddedUpTo(t, append(upTo5, "0006_runs_merge.sql")...)); err != nil {
		t.Fatalf("migrate to 6: %v", err)
	}
	if v := userVersion(t, db); v != 6 {
		t.Errorf("user_version = %d, want 6", v)
	}
	var trigger, key, branch, workspace, session, ended, outcome, reason, mergeSHA, mergeError string
	err := db.QueryRow(`SELECT trigger, trigger_key, branch, workspace_id, workplace_session, ended_at, outcome, reason,
		merge_sha, merge_error FROM runs WHERE id = 41`).Scan(&trigger, &key, &branch, &workspace, &session, &ended, &outcome, &reason, &mergeSHA, &mergeError)
	if err != nil {
		t.Fatalf("read row after migration: %v", err)
	}
	got := []string{trigger, key, branch, workspace, session, ended, outcome, reason, mergeSHA, mergeError}
	if want := []string{"fixpr", "fixpr:7:abc", "b", "w", "k", "t1", "done", "why", "", ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("row after migration = %q, want %q", got, want)
	}
}

// A run from before 0007 reads node "": that is self.
func TestMigrationNodeDefault(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	upTo6 := []string{"0001_meta.sql", "0002_runs.sql", "0003_cleanup.sql", "0004_runs_fixpr.sql", "0005_workspace_removed.sql", "0006_runs_merge.sql"}
	if err := migrate(ctx, db, embeddedUpTo(t, upTo6...)); err != nil {
		t.Fatalf("migrate to 6: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO runs (repo, issue, session_id, mode, trigger, trigger_key, attempt, command, started_at)
		VALUES ('o/r', 7, 's', 'start', 'handoff', 'start:7', 1, 'c', 't0')`); err != nil {
		t.Fatalf("insert at v6: %v", err)
	}
	if err := migrate(ctx, db, embeddedUpTo(t, append(upTo6, "0007_runs_node.sql")...)); err != nil {
		t.Fatalf("migrate to 7: %v", err)
	}
	var node string
	if err := db.QueryRow(`SELECT node FROM runs WHERE issue = 7`).Scan(&node); err != nil {
		t.Fatalf("read node: %v", err)
	}
	if node != "" {
		t.Errorf("node = %q, want the empty string (self)", node)
	}
}

// upTo7 is the embedded migration set before 0008.
var upTo7 = []string{"0001_meta.sql", "0002_runs.sql", "0003_cleanup.sql", "0004_runs_fixpr.sql",
	"0005_workspace_removed.sql", "0006_runs_merge.sql", "0007_runs_node.sql"}

// 0008 rebuilds runs for scheduled runs: every row from before keeps its id and all its columns
// (those of 0005-0007 included), has no schedule and empty scheduled columns, and the open
// issue run still holds its claim.
func TestMigrate0008KeepsRuns(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, upTo7...)); err != nil {
		t.Fatalf("migrate to 7: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command, prompt,
		branch, workspace_id, workplace_session, profile, started_at, ended_at, outcome, reason,
		workspace_removed_at, merge_sha, merge_error, node)
		VALUES (41, 'o/r', 7, 's1', 'start', 'handoff', 'start:7', 2, 'c', 'p', 'b', 'w', 'k', 'software',
		't0', 't1', 'done', 'why', 't2', 'abc', 'refused', 'n1')`); err != nil {
		t.Fatalf("insert closed row at v7: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command, started_at)
		VALUES (42, 'o/r', 8, 's2', 'resume', 'fixpr', 'fixpr:8:def', 1, 'c2', 't3')`); err != nil {
		t.Fatalf("insert open row at v7: %v", err)
	}
	if err := migrate(ctx, db, embeddedUpTo(t, append(upTo7, "0008_runs_schedule.sql")...)); err != nil {
		t.Fatalf("migrate to 8: %v", err)
	}
	if v := userVersion(t, db); v != 8 {
		t.Errorf("user_version = %d, want 8", v)
	}
	rows, err := db.Query(`SELECT id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command, prompt,
		branch, workspace_id, workplace_session, profile, started_at, coalesce(ended_at, '-'), coalesce(outcome, '-'), reason,
		coalesce(workspace_removed_at, '-'), merge_sha, merge_error, node,
		coalesce(schedule, '-'), start_sha, verdict, coalesce(pr_at, '-') FROM runs ORDER BY id`)
	if err != nil {
		t.Fatalf("query runs: %v", err)
	}
	var got [][]string
	for rows.Next() {
		r := make([]string, 26)
		dest := make([]any, len(r))
		for i := range r {
			dest[i] = &r[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatalf("scan: %v", err)
		}
		got = append(got, r)
	}
	_ = rows.Close()
	want := [][]string{
		{"41", "o/r", "7", "s1", "start", "handoff", "start:7", "2", "c", "p", "b", "w", "k", "software",
			"t0", "t1", "done", "why", "t2", "abc", "refused", "n1", "-", "", "", "-"},
		{"42", "o/r", "8", "s2", "resume", "fixpr", "fixpr:8:def", "1", "c2", "", "", "", "", "",
			"t3", "-", "-", "", "-", "", "", "", "-", "", "", "-"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("runs after migration =\n%q\nwant\n%q", got, want)
	}
	if _, err := db.Exec(`INSERT INTO runs (repo, issue, session_id, mode, trigger, trigger_key, attempt, command, started_at)
		VALUES ('o/r', 8, 's3', 'start', 'handoff', 'handoff:1', 1, 'c', 't4')`); err == nil {
		t.Error("second open run of issue 8 accepted: runs_open_issue is gone")
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = 'runs_trigger'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("runs_trigger index count = %d, %v; want 1", n, err)
	}
}

// After 0008, a run names exactly one of issue and schedule, a schedule has at most one open run,
// and only the new trigger and outcomes are added.
func TestMigrate0008Checks(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, append(upTo7, "0008_runs_schedule.sql")...)); err != nil {
		t.Fatalf("migrate to 8: %v", err)
	}
	insert := `INSERT INTO runs (repo, issue, schedule, session_id, mode, trigger, trigger_key, attempt, command, started_at,
		ended_at, outcome) VALUES ('o/r', ?, ?, 's', 'start', ?, ?, 1, 'c', 't0', ?, ?)`
	tests := []struct {
		name     string
		issue    any
		schedule any
		trigger  string
		key      string
		ended    any
		outcome  any
		ok       bool
	}{
		{"scheduled open", nil, "reflect", "scheduled", "scheduled:reflect:a", nil, nil, true},
		{"second open of the schedule", nil, "reflect", "scheduled", "scheduled:reflect:b", nil, nil, false},
		{"open of another schedule", nil, "map-refresh", "scheduled", "scheduled:map-refresh:a", nil, nil, true},
		{"closed of the schedule", nil, "reflect", "scheduled", "scheduled:reflect:c", "t1", "retry", true},
		{"outcome failed", nil, "reflect", "scheduled", "scheduled:reflect:d", "t1", "failed", true},
		{"neither issue nor schedule", nil, nil, "scheduled", "scheduled:x:a", "t1", "done", false},
		{"both issue and schedule", 7, "reflect", "scheduled", "scheduled:reflect:e", "t1", "done", false},
		{"issue run", 7, nil, "handoff", "start:7", nil, nil, true},
		{"unknown outcome", nil, "reflect", "scheduled", "scheduled:reflect:f", "t1", "bogus", false},
		{"unknown trigger", 9, nil, "bogus", "x:9", nil, nil, false},
	}
	for _, tc := range tests {
		_, err := db.Exec(insert, tc.issue, tc.schedule, tc.trigger, tc.key, tc.ended, tc.outcome)
		if (err == nil) != tc.ok {
			t.Errorf("%s: insert error = %v, want accepted: %v", tc.name, err, tc.ok)
		}
	}
	slot := `INSERT INTO schedule_slots (repo, schedule, slot, outcome, reason, at) VALUES ('o/r', 'reflect', ?, ?, 'r', 't0')`
	if _, err := db.Exec(slot, "20261116T0300", "skipped"); err != nil {
		t.Errorf("skipped slot rejected: %v", err)
	}
	if _, err := db.Exec(slot, "20261116T0300", "skipped"); err == nil {
		t.Error("same slot accepted twice: no primary key")
	}
	if _, err := db.Exec(slot, "20261117T0300", "done"); err == nil {
		t.Error("slot outcome done accepted")
	}
}

// A run from before 0009 reads pushed_sha "": the push phase of no run is over.
func TestMigrationPushedDefault(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	upTo8 := append(append([]string{}, upTo7...), "0008_runs_schedule.sql")
	if err := migrate(ctx, db, embeddedUpTo(t, upTo8...)); err != nil {
		t.Fatalf("migrate to 8: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO runs (repo, issue, session_id, mode, trigger, trigger_key, attempt, command, started_at)
		VALUES ('o/r', 7, 's', 'start', 'handoff', 'start:7', 1, 'c', 't0')`); err != nil {
		t.Fatalf("insert at v8: %v", err)
	}
	if err := migrate(ctx, db, embeddedUpTo(t, append(upTo8, "0009_runs_pushed.sql")...)); err != nil {
		t.Fatalf("migrate to 9: %v", err)
	}
	if v := userVersion(t, db); v != 9 {
		t.Fatalf("user_version = %d, want 9", v)
	}
	var pushed string
	if err := db.QueryRow(`SELECT pushed_sha FROM runs WHERE issue = 7`).Scan(&pushed); err != nil {
		t.Fatalf("read pushed_sha: %v", err)
	}
	if pushed != "" {
		t.Errorf("pushed_sha = %q, want the empty string", pushed)
	}
}

var upTo9 = append(append([]string{}, upTo7...), "0008_runs_schedule.sql", "0009_runs_pushed.sql")

// 0010 links every existing run with an issue to one trajectory per (repo, issue), keeps every
// run row, and leaves a scheduled run without a trajectory.
func TestMigrate0010KeepsRuns(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, upTo9...)); err != nil {
		t.Fatalf("migrate to 9: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command, started_at, ended_at, outcome)
			VALUES (41, 'o/r', 7, 's1', 'start', 'handoff', 'start:7', 1, 'c', '2026-01-02T00:00:00Z', '2026-01-02T01:00:00Z', 'handoff')`,
		`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command, started_at)
			VALUES (42, 'o/r', 7, 's2', 'resume', 'answer', 'answer:7:x', 1, 'c', '2026-01-01T00:00:00Z')`,
		`INSERT INTO runs (id, repo, schedule, session_id, mode, trigger, trigger_key, attempt, command, started_at)
			VALUES (43, 'o/r', 'nightly', 's3', 'start', 'scheduled', 'sched:1', 1, 'c', '2026-01-03T00:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("insert at v9: %v", err)
		}
	}
	if err := migrate(ctx, db, embeddedUpTo(t, append(append([]string{}, upTo9...), "0010_telemetry.sql")...)); err != nil {
		t.Fatalf("migrate to 10: %v", err)
	}
	rows, err := db.Query(`SELECT r.id, r.trigger_key, r.session_id, coalesce(t.repo, '-'), coalesce(t.issue, 0),
		coalesce(t.created_at, '-'), r.assignment, r.trajectory_id IS NULL FROM runs r
		LEFT JOIN trajectories t ON t.id = r.trajectory_id ORDER BY r.id`)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var got [][]string
	for rows.Next() {
		r := make([]string, 8)
		dest := make([]any, len(r))
		for i := range r {
			dest[i] = &r[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatalf("scan: %v", err)
		}
		got = append(got, r)
	}
	want := [][]string{
		{"41", "start:7", "s1", "o/r", "7", "2026-01-01T00:00:00Z", "standard", "0"},
		{"42", "answer:7:x", "s2", "o/r", "7", "2026-01-01T00:00:00Z", "standard", "0"},
		{"43", "sched:1", "s3", "-", "0", "-", "standard", "1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("runs after 0010 =\n%q\nwant\n%q", got, want)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM trajectories`).Scan(&n); err != nil || n != 1 {
		t.Errorf("trajectories = %d, %v; want 1", n, err)
	}
}

const telemetryRun = `INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command, started_at)
	VALUES (1, 'o/r', 7, 's', 'start', 'handoff', 'start:7', 1, 'c', 't0')`

func openTelemetryDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := OpenShared(context.Background(), filepath.Join(t.TempDir(), "lighthouse.db"))
	if err != nil {
		t.Fatalf("OpenShared: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if _, err := s.DB.Exec(`INSERT INTO trajectories (id, repo, issue, created_at) VALUES (1, 'o/r', 7, 't0')`); err != nil {
		t.Fatalf("insert trajectory: %v", err)
	}
	if _, err := s.DB.Exec(telemetryRun); err != nil {
		t.Fatalf("insert run: %v", err)
	}
	return s.DB
}

func TestTelemetryConstraints(t *testing.T) {
	const sess = `INSERT INTO sessions (source, source_id, recorded_at, repo, harness, session_key, transcript_path, started_at,
		trajectory_id, link_basis, unlinked_reason, assignment) VALUES ('w', 'k%d', 'r', 'o/r', 'claude-code', 'k%d', '/p', 't0', %s)`
	cases := []struct {
		name string
		sql  string
		ok   bool
	}{
		{"runs assignment foo", `UPDATE runs SET assignment = 'foo'`, false},
		{"runs assignment shadow", `UPDATE runs SET assignment = 'shadow:plan_review'`, true},
		{"runs assignment variant", `UPDATE runs SET assignment = 'variant:model=opus'`, true},
		{"runs assignment bare shadow", `UPDATE runs SET assignment = 'shadow:'`, false},
		{"sessions assignment foo", fmt.Sprintf(sess, 1, 1, `1, 'branch', NULL, 'foo'`), false},
		{"sessions assignment variant", fmt.Sprintf(sess, 2, 2, `1, 'branch', NULL, 'variant:model=opus'`), true},
		{"sessions linked", fmt.Sprintf(sess, 3, 3, `1, 'transcript', NULL, 'standard'`), true},
		{"sessions unlinked", fmt.Sprintf(sess, 4, 4, `NULL, NULL, 'main_only', 'standard'`), true},
		{"sessions trajectory and reason", fmt.Sprintf(sess, 5, 5, `1, 'branch', 'main_only', 'standard'`), false},
		{"sessions neither trajectory nor reason", fmt.Sprintf(sess, 6, 6, `NULL, NULL, NULL, 'standard'`), false},
		{"sessions trajectory without link_basis", fmt.Sprintf(sess, 7, 7, `1, NULL, NULL, 'standard'`), false},
		{"sessions link_basis without trajectory", fmt.Sprintf(sess, 8, 8, `NULL, 'branch', 'main_only', 'standard'`), false},
		{"sessions bad reason", fmt.Sprintf(sess, 9, 9, `NULL, NULL, 'bogus', 'standard'`), false},
		{"setups run only", `INSERT INTO setups (source, source_id, recorded_at, run_id) VALUES ('w', 'a', 'r', 1)`, true},
		{"setups neither", `INSERT INTO setups (source, source_id, recorded_at) VALUES ('w', 'b', 'r')`, false},
		{"usage cost without kind", `INSERT INTO usage (source, source_id, recorded_at, run_id, model, cost) VALUES ('w', 'a', 'r', 1, 'm', 1.5)`, false},
		{"usage kind without cost", `INSERT INTO usage (source, source_id, recorded_at, run_id, model, cost_kind) VALUES ('w', 'b', 'r', 1, 'm', 'actual')`, false},
		{"usage cost and kind", `INSERT INTO usage (source, source_id, recorded_at, run_id, model, cost, cost_kind) VALUES ('w', 'c', 'r', 1, 'm', 1.5, 'actual')`, true},
		{"usage cost reported", `INSERT INTO usage (source, source_id, recorded_at, run_id, model, cost, cost_kind) VALUES ('w', 'e', 'r', 1, 'm', 1.5, 'reported')`, true},
		{"usage cost bogus kind", `INSERT INTO usage (source, source_id, recorded_at, run_id, model, cost, cost_kind) VALUES ('w', 'f', 'r', 1, 'm', 1.5, 'bogus')`, false},
		{"source_status untranslated", `INSERT INTO source_status (repo, source, state, checked_at) VALUES ('o/r', 'otel', 'untranslated', 't')`, true},
		{"source_status bogus", `INSERT INTO source_status (repo, source, state, checked_at) VALUES ('o/r', 'otel', 'bogus', 't')`, false},
		{"usage neither run nor session", `INSERT INTO usage (source, source_id, recorded_at, model) VALUES ('w', 'd', 'r', 'm')`, false},
		{"findings decision maybe", `INSERT INTO findings (source, source_id, recorded_at, trajectory_id, component, finding_key, record_path, record_sum, decision)
			VALUES ('w', 'a', 'r', 1, 'plan_review', 'r1-f1', '/p', 'x', 'maybe')`, false},
		{"findings decision adopted", `INSERT INTO findings (source, source_id, recorded_at, trajectory_id, component, finding_key, record_path, record_sum, decision)
			VALUES ('w', 'b', 'r', 1, 'plan_review', 'r1-f1', '/p', 'x', 'adopted')`, true},
		{"findings no decision", `INSERT INTO findings (source, source_id, recorded_at, trajectory_id, component, finding_key, record_path, record_sum)
			VALUES ('w', 'c', 'r', 1, 'plan_review', 'r1-f1', '/p', 'x')`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := openTelemetryDB(t)
			_, err := db.Exec(tc.sql)
			if tc.ok && err != nil {
				t.Errorf("rejected: %v", err)
			}
			if !tc.ok && err == nil {
				t.Error("accepted, want a constraint error")
			}
		})
	}

	t.Run("setups run and session", func(t *testing.T) {
		db := openTelemetryDB(t)
		if _, err := db.Exec(fmt.Sprintf(sess, 1, 1, `1, 'branch', NULL, 'standard'`)); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO setups (source, source_id, recorded_at, run_id, session_id) VALUES ('w', 'a', 'r', 1, 1)`); err == nil {
			t.Error("setup with run_id and session_id accepted")
		}
	})
	t.Run("findings run and session", func(t *testing.T) {
		db := openTelemetryDB(t)
		if _, err := db.Exec(fmt.Sprintf(sess, 1, 1, `1, 'branch', NULL, 'standard'`)); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO findings (source, source_id, recorded_at, trajectory_id, run_id, session_id, component, finding_key, record_path, record_sum)
			VALUES ('w', 'a', 'r', 1, 1, 1, 'plan_review', 'r1-f1', '/p', 'x')`); err == nil {
			t.Error("finding with run_id and session_id accepted")
		}
	})
}

func TestMigrate0010ForeignKeysIntact(t *testing.T) {
	db := openTelemetryDB(t)
	if _, err := db.Exec(`INSERT INTO setups (source, source_id, recorded_at, run_id) VALUES ('w', 'a', 'r', 1)`); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		t.Error("foreign_key_check reports a violation")
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM setups WHERE run_id = 1`).Scan(&n); err != nil || n != 1 {
		t.Errorf("setups of run 1 = %d, %v; want 1", n, err)
	}
	if _, err := db.Exec(`DELETE FROM runs WHERE id = 1`); err == nil {
		t.Error("run with a setup deleted: foreign key not enforced")
	}
}

// The recipe from the spec: rebuild runs with child rows pointing at it, in one transaction.
func TestRebuildRunsWithChildrenCommits(t *testing.T) {
	db := openTelemetryDB(t)
	for _, q := range []string{
		`INSERT INTO setups (source, source_id, recorded_at, run_id) VALUES ('w', 'a', 'r', 1)`,
		`INSERT INTO usage (source, source_id, recorded_at, run_id, model) VALUES ('w', 'a', 'r', 1, 'm')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	var create string
	if err := db.QueryRow(`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'runs'`).Scan(&create); err != nil {
		t.Fatal(err)
	}
	widened := strings.Replace(create, "'investigate', 'resume')", "'investigate', 'resume', 'extra')", 1)
	if widened == create {
		t.Fatal("CHECK to widen not found in the runs definition")
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		`PRAGMA defer_foreign_keys = ON`,
		`CREATE TABLE runs_stage AS SELECT * FROM runs`,
		`DROP TABLE runs`,
		widened,
		`INSERT INTO runs SELECT * FROM runs_stage`,
		`DROP TABLE runs_stage`,
	} {
		if _, err := tx.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("COMMIT: %v", err)
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		t.Error("foreign_key_check reports a violation after the rebuild")
	}
	_ = rows.Close()
	var runs, setups, usage int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM runs), (SELECT count(*) FROM setups), (SELECT count(*) FROM usage)`).Scan(&runs, &setups, &usage); err != nil {
		t.Fatal(err)
	}
	if runs != 1 || setups != 1 || usage != 1 {
		t.Errorf("rows runs/setups/usage = %d/%d/%d, want 1/1/1", runs, setups, usage)
	}
	if _, err := db.Exec(`UPDATE runs SET trigger = 'extra'`); err != nil {
		t.Errorf("widened CHECK not in effect: %v", err)
	}
}

func tableColumns(t *testing.T, db *sql.DB, table string) []string {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM pragma_table_info(?) ORDER BY cid`, table)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var cols []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, c)
	}
	return cols
}

// The model references records and transcripts; it never stores their content.
func TestTelemetrySchemaHasNoContentColumns(t *testing.T) {
	db := openTelemetryDB(t)
	want := map[string][]string{
		"findings": {"id", "source", "source_id", "recorded_at", "trajectory_id", "run_id", "session_id", "component",
			"finding_key", "severity", "decision", "record_path", "record_sum",
			"reviewer_source", "severity_codex", "severity_fallback", "linked_by", "sync_seq"},
		"setups": {"id", "source", "source_id", "recorded_at", "run_id", "session_id", "model", "effort",
			"harness", "harness_version", "superpowers_version", "lighthouse_version", "pack_version", "skills_hash",
			"lane", "prompt_hashes", "controller_settings", "sync_seq"},
		"setup_switches": {"id", "setup_id", "at", "field", "from_value", "to_value"},
		"sessions": {"id", "source", "source_id", "recorded_at", "repo", "harness", "session_key", "transcript_path",
			"branch", "trajectory_id", "link_basis", "unlinked_reason", "assignment", "started_at", "ended_at", "sync_seq", "chain_part"},
	}
	for table, cols := range want {
		if got := tableColumns(t, db, table); !reflect.DeepEqual(got, cols) {
			t.Errorf("%s columns = %v, want %v", table, got, cols)
		}
	}
}

const (
	recoveryInsertSQL = `INSERT INTO recoveries (source, source_id, recorded_at, trajectory_id, pr, merged_at, window_end, status)
		VALUES ('w', '%s', 'r', 1, %d, 't0', 't1', '%s')`
	recoveryItemSQL = `INSERT INTO recovery_items (recovery_id, kind, ref, at) VALUES (1, 'fix', 'abc', 't0')`
)

func TestMigration0011Recovery(t *testing.T) {
	t.Run("tables exist", recoveryTablesExist)
	t.Run("status maybe rejected", recoveryStatusMaybeRejected)
	t.Run("duplicate trajectory and pr rejected", recoveryDuplicateTrajectoryPR)
	t.Run("duplicate source and source_id rejected", recoveryDuplicateSource)
	t.Run("unknown item kind rejected", recoveryUnknownItemKind)
	t.Run("delete cascades to items", recoveryDeleteCascades)
}

func recoveryTablesExist(t *testing.T) {
	db := openTelemetryDB(t)
	for _, table := range []string{"recoveries", "recovery_items"} {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n); err != nil || n != 1 {
			t.Errorf("table %s: count %d, %v; want 1", table, n, err)
		}
	}
}

func recoveryStatusMaybeRejected(t *testing.T) {
	db := openTelemetryDB(t)
	if _, err := db.Exec(fmt.Sprintf(recoveryInsertSQL, "a", 5, "maybe")); err == nil {
		t.Error("status maybe accepted")
	}
	if _, err := db.Exec(fmt.Sprintf(recoveryInsertSQL, "a", 5, "open")); err != nil {
		t.Errorf("status open rejected: %v", err)
	}
}

func recoveryDuplicateTrajectoryPR(t *testing.T) {
	db := openTelemetryDB(t)
	if _, err := db.Exec(fmt.Sprintf(recoveryInsertSQL, "a", 5, "open")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(fmt.Sprintf(recoveryInsertSQL, "b", 5, "open")); err == nil {
		t.Error("second row with the same (trajectory_id, pr) accepted")
	}
}

func recoveryDuplicateSource(t *testing.T) {
	db := openTelemetryDB(t)
	if _, err := db.Exec(fmt.Sprintf(recoveryInsertSQL, "a", 5, "open")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(fmt.Sprintf(recoveryInsertSQL, "a", 6, "open")); err == nil {
		t.Error("second row with the same (source, source_id) accepted")
	}
}

func recoveryUnknownItemKind(t *testing.T) {
	db := openTelemetryDB(t)
	if _, err := db.Exec(fmt.Sprintf(recoveryInsertSQL, "a", 5, "open")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO recovery_items (recovery_id, kind, ref, at) VALUES (1, 'other', 'abc', 't0')`); err == nil {
		t.Error("kind other accepted")
	}
}

func recoveryDeleteCascades(t *testing.T) {
	db := openTelemetryDB(t)
	if _, err := db.Exec(fmt.Sprintf(recoveryInsertSQL, "a", 5, "open")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(recoveryItemSQL); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(recoveryItemSQL); err == nil {
		t.Error("duplicate (recovery_id, kind, ref) accepted")
	}
	if _, err := db.Exec(`DELETE FROM recoveries WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM recovery_items`).Scan(&n); err != nil || n != 0 {
		t.Errorf("items after delete = %d, %v; want 0", n, err)
	}
}

// upTo12 is the embedded migration set before 0013.
var upTo12 = []string{"0001_meta.sql", "0002_runs.sql", "0003_cleanup.sql", "0004_runs_fixpr.sql",
	"0005_workspace_removed.sql", "0006_runs_merge.sql", "0007_runs_node.sql", "0008_runs_schedule.sql",
	"0009_runs_pushed.sql", "0010_telemetry.sql", "0011_recovery.sql", "0012_trajectory_events.sql"}

// 0013 rebuilds setups with nullable deployment fields: an empty string becomes NULL, a filled
// value stays, lane is added with its CHECK, trajectories gain the plan columns, and the UNIQUE
// and owner constraints of 0010 survive the rebuild.
func TestMigrate0013RebuildsSetups(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, upTo12...)); err != nil {
		t.Fatalf("migrate to 12: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO sessions (id, source, source_id, recorded_at, repo, harness, session_key,
		transcript_path, unlinked_reason, started_at)
		VALUES (1, 'transcript', 'transcript:s1', 't0', 'o/r', 'claude', 's1', '/x', 'main_only', 't0')`); err != nil {
		t.Fatalf("insert session: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO setups (source, source_id, recorded_at, session_id, model, skills_hash)
		VALUES ('transcript', 'transcript:s1', 't0', 1, '', 'abc')`); err != nil {
		t.Fatalf("insert setup at v12: %v", err)
	}
	var before []schemaRow
	before, _ = snapshot(t, db)
	if err := migrate(ctx, db, embeddedUpTo(t, append(upTo12, "0013_deployment.sql")...)); err != nil {
		t.Fatalf("migrate to 13: %v", err)
	}
	if v := userVersion(t, db); v != 13 {
		t.Errorf("user_version = %d, want 13", v)
	}
	var model, effort, hash, lane sql.NullString
	if err := db.QueryRow(`SELECT model, effort, skills_hash, lane FROM setups WHERE session_id = 1`).
		Scan(&model, &effort, &hash, &lane); err != nil {
		t.Fatalf("read setup: %v", err)
	}
	if model.Valid || effort.Valid || lane.Valid {
		t.Errorf("model, effort, lane = %v, %v, %v; want all NULL", model, effort, lane)
	}
	if hash.String != "abc" {
		t.Errorf("skills_hash = %q, want abc", hash.String)
	}
	for _, c := range [][2]string{{"setups", "lane"}, {"trajectories", "plan_tasks"}, {"trajectories", "plan_path"}} {
		if !columnExists(t, db, c[0], c[1]) {
			t.Errorf("%s.%s missing", c[0], c[1])
		}
	}
	assertSetupsConstraints(t, db)
	after, _ := snapshot(t, db)
	if !reflect.DeepEqual(namedIndexes(before), namedIndexes(after)) {
		t.Errorf("named indexes changed: %v -> %v", namedIndexes(before), namedIndexes(after))
	}
}

// columnExists reports whether table has a column col.
func columnExists(t *testing.T, db *sql.DB, table, col string) bool {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		t.Fatalf("table_info %s: %v", table, err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == col {
			return true
		}
	}
	return false
}

// namedIndexes lists the explicitly named indexes of a schema snapshot.
func namedIndexes(rows []schemaRow) []string {
	var out []string
	for _, r := range rows {
		if r.Type == "index" && !strings.HasPrefix(r.Name, "sqlite_autoindex") {
			out = append(out, r.Name)
		}
	}
	return out
}

func assertSetupsConstraints(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO sessions (id, source, source_id, recorded_at, repo, harness, session_key,
		transcript_path, unlinked_reason, started_at)
		VALUES (2, 'transcript', 'transcript:s2', 't0', 'o/r', 'claude', 's2', '/x', 'main_only', 't0')`); err != nil {
		t.Fatalf("insert session 2: %v", err)
	}
	ins := func(src, sid string, session any, run any, lane any) error {
		_, err := db.Exec(`INSERT INTO setups (source, source_id, recorded_at, run_id, session_id, lane)
			VALUES (?, ?, 't', ?, ?, ?)`, src, sid, run, session, lane)
		return err
	}
	if err := ins("transcript", "transcript:s2", 2, nil, "x"); err == nil {
		t.Error("lane = 'x' accepted")
	}
	if err := ins("transcript", "transcript:s2", 2, nil, "sdd"); err != nil {
		t.Errorf("lane = 'sdd' refused: %v", err)
	}
	if err := ins("transcript", "other", 2, nil, nil); err == nil {
		t.Error("second setup for the same session accepted: UNIQUE (session_id) is gone")
	}
	if err := ins("transcript", "transcript:s2", nil, nil, nil); err == nil {
		t.Error("setup without owner accepted: owner CHECK is gone")
	}
	if _, err := db.Exec(`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command, started_at)
		VALUES (9, 'o/r', 1, 's9', 'start', 'handoff', 'h:9', 1, 'c', 't')`); err != nil {
		t.Fatalf("insert run: %v", err)
	}
	if err := ins("transcript", "transcript:r9", nil, 9, nil); err != nil {
		t.Fatalf("setup for run refused: %v", err)
	}
	if err := ins("transcript", "dup", nil, 9, nil); err == nil {
		t.Error("second setup for the same run accepted: UNIQUE (run_id) is gone")
	}
	if err := ins("transcript", "transcript:r9", nil, 9, nil); err == nil {
		t.Error("duplicate (source, source_id) accepted")
	}
}

func TestTrajectoryEventsConstraints(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "lighthouse.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Close() }()
	for _, q := range []string{
		`INSERT INTO trajectories (id, repo, issue, created_at) VALUES (1, 'o/r', 1, '2026-01-01T00:00:00Z')`,
		`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, started_at)
		 VALUES (1, 'o/r', 1, 's', 'start', 'handoff', 'k', 1, '2026-01-01T00:00:00Z')`,
		`INSERT INTO sessions (id, source, source_id, recorded_at, repo, harness, session_key, transcript_path, trajectory_id, link_basis, started_at)
		 VALUES (1, 'src', 's1', '2026-01-01T00:00:00Z', 'o/r', 'claude', 'k', '/t', 1, 'branch', '2026-01-01T00:00:00Z')`,
	} {
		if _, err := s.DB.Exec(q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	const ins = `INSERT INTO trajectory_events (source, source_id, recorded_at, trajectory_id, run_id, session_id, kind, ref, at)
		VALUES (?, ?, '2026-01-01T00:00:00Z', 1, ?, ?, ?, ?, '2026-01-01T00:00:00Z')`
	// A valid row first, so the unique check below has something to collide with.
	if _, err := s.DB.Exec(ins, "src", "e1", 1, nil, "question", "c1"); err != nil {
		t.Fatalf("valid insert: %v", err)
	}
	cases := []struct {
		name             string
		source, sourceID string
		run, session     any
		kind, ref        string
	}{
		{"neither run nor session", "src", "e2", nil, nil, "question", "c2"},
		{"both run and session", "src", "e3", 1, 1, "question", "c3"},
		{"done without run", "src", "e4", nil, 1, "done", "c4"},
		{"duplicate trajectory, kind, ref", "src", "e5", 1, nil, "question", "c1"},
	}
	for _, c := range cases {
		if _, err := s.DB.Exec(ins, c.source, c.sourceID, c.run, c.session, c.kind, c.ref); err == nil {
			t.Errorf("%s: insert accepted, want constraint error", c.name)
		}
	}
}

func TestMigration0014AddsReviewRunsAndTraits(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "lighthouse.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Close() }()

	for _, tc := range [][2]string{{"trajectories", "route"}, {"trajectories", "area"}, {"recoveries", "code_lines"}} {
		table, col := tc[0], tc[1]
		var n int
		if err := s.DB.QueryRow(`SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`, table, col).Scan(&n); err != nil || n != 1 {
			t.Errorf("column %s.%s: count %d, err %v", table, col, n, err)
		}
	}

	if _, err := s.DB.Exec(`INSERT INTO trajectories (repo, issue, created_at) VALUES ('r', 1, 't')`); err != nil {
		t.Fatalf("insert trajectory: %v", err)
	}
	const ins = `INSERT INTO review_runs (source, source_id, recorded_at, trajectory_id, unlinked_reason, component, record_path, record_sum, ran_at, finding_count)
		VALUES (?, ?, 't', ?, ?, ?, 'p', 's', 't', 0)`
	if _, err := s.DB.Exec(ins, "a", "1", nil, nil, "plan_review"); err == nil {
		t.Error("NULL trajectory without reason: want CHECK failure")
	}
	if _, err := s.DB.Exec(ins, "a", "1", nil, "no_trajectory", "plan_review"); err != nil {
		t.Errorf("NULL trajectory with reason: %v", err)
	}
	if _, err := s.DB.Exec(ins, "a", "1", nil, "no_trajectory", "spec_review"); err == nil {
		t.Error("duplicate (source, source_id): want UNIQUE failure")
	}
	if _, err := s.DB.Exec(ins, "a", "2", nil, "no_trajectory", "task_review"); err == nil {
		t.Error("component task_review: want CHECK failure")
	}
}

var upTo14 = append(append([]string{}, upTo12...), "0013_deployment.sql", "0014_review_runs.sql")

// 0015 marks a trajectory that already has a run as standard (it ran before assignments
// existed); a trajectory without a run stays NULL: it is not assigned until its first claim.
func TestMigrate0015AssignsOnlyTrajectoriesWithRuns(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, upTo14...)); err != nil {
		t.Fatalf("migrate to 14: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO trajectories (id, repo, issue, created_at) VALUES (1, 'o/r', 7, 't0'), (2, 'o/r', 8, 't0')`,
		`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command, started_at, trajectory_id)
			VALUES (41, 'o/r', 7, 's1', 'start', 'handoff', 'start:7', 1, 'c', '2026-01-02T00:00:00Z', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("insert at v14: %v", err)
		}
	}
	if err := migrate(ctx, db, embeddedUpTo(t, append(append([]string{}, upTo14...), "0015_assignment.sql")...)); err != nil {
		t.Fatalf("migrate to 15: %v", err)
	}
	for id, want := range map[int]sql.NullString{1: {String: "standard", Valid: true}, 2: {}} {
		var got sql.NullString
		if err := db.QueryRow(`SELECT assignment FROM trajectories WHERE id = ?`, id).Scan(&got); err != nil {
			t.Fatalf("read trajectory %d: %v", id, err)
		}
		if got != want {
			t.Errorf("trajectory %d assignment = %v, want %v", id, got, want)
		}
	}
}

// upTo18 is the embedded migration set before 0019.
var upTo18 = append(append([]string{}, upTo12...), "0013_deployment.sql", "0014_review_runs.sql",
	"0015_assignment.sql", "0016_review_runs_assignment.sql", "0017_findings_reviewer.sql", "0018_setups_deployment.sql")

func TestMigration0019ReviewLinks(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, append(upTo18, "0019_review_links.sql")...)); err != nil {
		t.Fatalf("migrate to 19: %v", err)
	}
	wantRuns := []string{"id", "source", "source_id", "recorded_at", "trajectory_id", "unlinked_reason",
		"component", "record_path", "record_sum", "ran_at", "outcome", "finding_count", "review_mode",
		"reviewers", "assignment", "assignment_applied", "linked_by"}
	if got := tableColumns(t, db, "review_runs"); !reflect.DeepEqual(got, wantRuns) {
		t.Errorf("review_runs columns = %v, want %v", got, wantRuns)
	}
	found := false
	for _, c := range tableColumns(t, db, "findings") {
		found = found || c == "linked_by"
	}
	if !found {
		t.Error("findings.linked_by is missing")
	}
	insert := func(i int, reason any) error {
		_, err := db.Exec(`INSERT INTO review_runs (source, source_id, recorded_at, unlinked_reason, component,
			record_path, record_sum, ran_at, finding_count) VALUES ('review', ?, 't', ?, 'plan_review', 'p', 's', 't', 0)`,
			fmt.Sprintf("r%d", i), reason)
		return err
	}
	for i, reason := range []string{"no_trajectory", "no_repos", "no_repo", "no_issue", "issue_conflict"} {
		if err := insert(i, reason); err != nil {
			t.Errorf("reason %q: %v", reason, err)
		}
	}
	if err := insert(10, "bogus"); err == nil {
		t.Error("reason 'bogus' was accepted")
	}
	if err := insert(11, nil); err == nil {
		t.Error("a row without trajectory and without reason was accepted")
	}
}

// 0020 widens the trigger CHECK of runs with 'investigate' and adds the three measure columns,
// by the rebuild recipe: runs has child tables, so the foreign keys must survive the rebuild.
func TestMigrate0020(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, upTo18...)); err != nil {
		t.Fatalf("migrate to 18: %v", err)
	}
	seedRun41At18(t, db)
	if _, err := db.Exec(`UPDATE runs SET trigger = 'investigate'`); err == nil {
		t.Fatal("version 18 accepted trigger investigate")
	}
	if err := migrate(ctx, db, embeddedUpTo(t, append(append([]string{}, upTo18...), "0019_review_links.sql", "0020_runs_investigate.sql")...)); err != nil {
		t.Fatalf("migrate to 20: %v", err)
	}
	assertRun41Survived(t, db)
	assertForeignKeysAndIndexes0020(t, db)
	assertRunsConstraints0020(t, db)
}

// seedRun41At18 inserts a trajectory, run 41 and one child row in setups and usage.
func seedRun41At18(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, q := range []string{
		`INSERT INTO trajectories (id, repo, issue, created_at) VALUES (1, 'o/r', 7, 't0')`,
		`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command, started_at, pushed_sha, trajectory_id, assignment)
			VALUES (41, 'o/r', 7, 's1', 'start', 'handoff', 'start:7', 1, 'c', 't0', 'abc123', 1, 'shadow:plan_review')`,
		`INSERT INTO setups (source, source_id, recorded_at, run_id) VALUES ('w', 'a', 'r', 41)`,
		`INSERT INTO usage (source, source_id, recorded_at, run_id, model) VALUES ('w', 'a', 'r', 41, 'm')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("insert at v18: %v", err)
		}
	}
}

// assertRun41Survived checks the run columns and the child rows after the rebuild.
func assertRun41Survived(t *testing.T, db *sql.DB) {
	t.Helper()
	var pushed, assignment string
	var trajectory int
	if err := db.QueryRow(`SELECT pushed_sha, trajectory_id, assignment FROM runs WHERE id = 41`).Scan(&pushed, &trajectory, &assignment); err != nil {
		t.Fatalf("read run: %v", err)
	}
	if pushed != "abc123" || trajectory != 1 || assignment != "shadow:plan_review" {
		t.Errorf("run = %q/%d/%q, want abc123/1/shadow:plan_review", pushed, trajectory, assignment)
	}
	var setups, usage int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM setups WHERE run_id = 41), (SELECT count(*) FROM usage WHERE run_id = 41)`).Scan(&setups, &usage); err != nil || setups != 1 || usage != 1 {
		t.Errorf("setups/usage of run 41 = %d/%d, %v; want 1/1", setups, usage, err)
	}
}

// assertForeignKeysAndIndexes0020 checks that no foreign key is violated and the four indexes of runs are back.
func assertForeignKeysAndIndexes0020(t *testing.T, db *sql.DB) {
	t.Helper()
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		t.Error("foreign_key_check reports a violation after 0020")
	}
	_ = rows.Close()
	for _, name := range []string{"runs_open_issue", "runs_open_schedule", "runs_trigger", "runs_trajectory"} {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, name).Scan(&n); err != nil || n != 1 {
			t.Errorf("index %s missing after 0020 (%d, %v)", name, n, err)
		}
	}
}

// assertRunsConstraints0020 checks the widened trigger CHECK, the measure columns and the enforced foreign keys.
func assertRunsConstraints0020(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`UPDATE runs SET trigger = 'investigate', measure_dirty = 1, measure_unpushed = 0, measure_remote_sha = 'x' WHERE id = 41`); err != nil {
		t.Errorf("investigate row with measure columns: %v", err)
	}
	if _, err := db.Exec(`UPDATE runs SET trigger = 'bogus'`); err == nil {
		t.Error("CHECK on trigger no longer rejects an unknown trigger")
	}
	if _, err := db.Exec(`DELETE FROM runs WHERE id = 41`); err == nil {
		t.Error("run with child rows deleted: foreign keys not enforced after 0020")
	}
}

func TestMigration0019KeepsRows(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, upTo18...)); err != nil {
		t.Fatalf("migrate to 18: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO trajectories (id, repo, issue, created_at) VALUES (1, 'o/r', 7, 't')`); err != nil {
		t.Fatalf("insert trajectory: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO review_runs (id, source, source_id, recorded_at, trajectory_id, unlinked_reason,
		component, record_path, record_sum, ran_at, finding_count, assignment) VALUES
		(41, 'review', 'a', 't', 1, NULL, 'plan_review', 'p', 's', 't', 2, 'shadow:x'),
		(42, 'review', 'b', 't', NULL, 'no_trajectory', 'spec_review', 'p', 's', 't', 0, 'standard')`); err != nil {
		t.Fatalf("insert review runs: %v", err)
	}
	if err := migrate(ctx, db, embeddedUpTo(t, append(upTo18, "0019_review_links.sql")...)); err != nil {
		t.Fatalf("migrate to 19: %v", err)
	}
	var linked, unlinked, assignment string
	var tid sql.NullInt64
	if err := db.QueryRow(`SELECT coalesce(trajectory_id, 0), assignment, coalesce(linked_by, 'null') FROM review_runs WHERE id = 41`).
		Scan(&tid, &assignment, &linked); err != nil || tid.Int64 != 1 || assignment != "shadow:x" || linked != "null" {
		t.Errorf("row 41 = %v, %q, %q, %v", tid, assignment, linked, err)
	}
	if err := db.QueryRow(`SELECT unlinked_reason FROM review_runs WHERE id = 42`).Scan(&unlinked); err != nil || unlinked != "no_trajectory" {
		t.Errorf("row 42 reason = %q, %v", unlinked, err)
	}
	if _, err := db.Exec(`INSERT INTO review_runs (source, source_id, recorded_at, unlinked_reason, component,
		record_path, record_sum, ran_at, finding_count) VALUES ('review', 'a', 't', 'no_issue', 'plan_review', 'p', 's', 't', 0)`); err == nil {
		t.Error("UNIQUE (source, source_id) is gone")
	}
	var idx int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = 'review_runs_trajectory'`).Scan(&idx); err != nil || idx != 1 {
		t.Errorf("index review_runs_trajectory count = %d, %v", idx, err)
	}
}

// 0024 widens the kind CHECK of recovery_items with reopen; existing rows keep their recovery_id.
// seedRecoveryItem fills a database at version 23 with one trajectory, one recovery and one item.
func seedRecoveryItem(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, q := range []string{
		`INSERT INTO trajectories (id, repo, issue, created_at) VALUES (1, 'o/r', 1, 't0')`,
		fmt.Sprintf(recoveryInsertSQL, "a", 5, "open"),
		recoveryItemSQL,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
}

// itemAccepted reports whether recovery 1 takes an item of kind and ref.
func itemAccepted(db *sql.DB, kind, ref string) bool {
	_, err := db.Exec(`INSERT INTO recovery_items (recovery_id, kind, ref, at) VALUES (1, ?, ?, 't0')`, kind, ref)
	return err == nil
}

// migrationNamesBefore lists the embedded migrations that sort before limit, such as "0024".
func migrationNamesBefore(t *testing.T, limit string) []string {
	t.Helper()
	names, err := fs.Glob(migrationFS, "00*.sql")
	if err != nil {
		t.Fatal(err)
	}
	var before []string
	for _, n := range names {
		if n < limit {
			before = append(before, n)
		}
	}
	return before
}

func TestMigration0024RecoveryReopen(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	upTo23 := migrationNamesBefore(t, "0024")
	if err := migrate(ctx, db, embeddedUpTo(t, upTo23...)); err != nil {
		t.Fatalf("migrate to 23: %v", err)
	}
	seedRecoveryItem(t, db)
	if itemAccepted(db, "reopen", "x") {
		t.Fatal("version 23 accepted kind reopen")
	}
	all := append(append([]string{}, upTo23...), "0024_recovery_reopen.sql")
	if err := migrate(ctx, db, embeddedUpTo(t, all...)); err != nil {
		t.Fatalf("migrate to 24: %v", err)
	}
	if v := userVersion(t, db); v != 24 {
		t.Errorf("user_version = %d, want 24", v)
	}
	var rid int
	var kind string
	if err := db.QueryRow(`SELECT recovery_id, kind FROM recovery_items WHERE ref = 'abc'`).Scan(&rid, &kind); err != nil || rid != 1 || kind != "fix" {
		t.Errorf("kept row = %d, %q, %v; want 1, fix", rid, kind, err)
	}
	for _, tc := range []struct {
		kind, ref string
		want      bool
	}{
		{"reopen", "x", true},  // the new kind is accepted
		{"reopen", "x", false}, // a duplicate (recovery_id, kind, ref) is not
		{"other", "y", false},  // an unknown kind is not
	} {
		if got := itemAccepted(db, tc.kind, tc.ref); got != tc.want {
			t.Errorf("insert kind %q ref %q accepted = %v, want %v", tc.kind, tc.ref, got, tc.want)
		}
	}
}

func TestMigration0025BackfillsAssignment(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	before := migrationNamesBefore(t, "0025")
	if err := migrate(ctx, db, embeddedUpTo(t, before...)); err != nil {
		t.Fatalf("migrate to 24: %v", err)
	}
	const variant = "variant:plan_review=opus"
	seed0025(t, db, variant)
	if err := migrate(ctx, db, embeddedUpTo(t, append(before, "0025_assignment_backfill.sql")...)); err != nil {
		t.Fatalf("migrate to 25: %v", err)
	}
	for id, want := range map[int]string{1: "standard", 2: "standard", 3: variant} {
		var got sql.NullString
		if err := db.QueryRow(`SELECT assignment FROM trajectories WHERE id = ?`, id).Scan(&got); err != nil {
			t.Fatalf("read trajectory %d: %v", id, err)
		}
		if got != (sql.NullString{String: want, Valid: true}) {
			t.Errorf("trajectory %d assignment = %v, want %q", id, got, want)
		}
	}
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil || v != 25 {
		t.Errorf("user_version = %d (err %v), want 25", v, err)
	}
}

// seed0025 inserts two trajectories without an assignment (one with a run) and one with a variant.
func seed0025(t *testing.T, db *sql.DB, variant string) {
	t.Helper()
	for _, q := range []string{
		`INSERT INTO trajectories (id, repo, issue, created_at, assignment) VALUES (1, 'o/r', 7, 't0', NULL), (2, 'o/r', 8, 't0', NULL), (3, 'o/r', 9, 't0', '` + variant + `')`,
		`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, command, started_at, trajectory_id)
			VALUES (41, 'o/r', 8, 's1', 'start', 'handoff', 'start:8', 1, 'c', '2026-01-02T00:00:00Z', 2)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("insert at v24: %v", err)
		}
	}
}

// 0026 adds the nullable permission_prompt to runs: a run from before it keeps its row with
// NULL there, and a prompt written after it reads back.
func TestMigration0026PermissionPrompt(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	before := migrationNamesBefore(t, "0026")
	if err := migrate(ctx, db, embeddedUpTo(t, before...)); err != nil {
		t.Fatalf("migrate to 25: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, started_at)
		VALUES (5, 'o/r', 7, 's1', 'start', 'handoff', 'start:7', 1, 't0')`); err != nil {
		t.Fatalf("insert at v25: %v", err)
	}
	if err := migrate(ctx, db, embeddedUpTo(t, append(before, "0026_runs_permission.sql")...)); err != nil {
		t.Fatalf("migrate to 26: %v", err)
	}
	var got sql.NullString
	if err := db.QueryRow(`SELECT permission_prompt FROM runs WHERE id = 5`).Scan(&got); err != nil || got.Valid {
		t.Errorf("permission_prompt of an old run = %v (err %v), want NULL", got, err)
	}
	if _, err := db.Exec(`UPDATE runs SET permission_prompt = 'zoek zelf' WHERE id = 5`); err != nil {
		t.Fatalf("write permission_prompt: %v", err)
	}
	if err := db.QueryRow(`SELECT permission_prompt FROM runs WHERE id = 5`).Scan(&got); err != nil || got.String != "zoek zelf" {
		t.Errorf("permission_prompt = %v (err %v), want zoek zelf", got, err)
	}
}

// Turns red when 0034 drops its UPDATE to the marker, or a later migration rewrites new rows.
func TestMigrationMarksExistingRows(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	before := migrationNamesBefore(t, "0034")
	if err := migrate(ctx, db, embeddedUpTo(t, before...)); err != nil {
		t.Fatalf("migrate to 33: %v", err)
	}
	const ins = `INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, started_at)
		VALUES (?, 'o/r', ?, 's', 'start', 'handoff', ?, 1, 't0')`
	if _, err := db.Exec(ins, 5, 7, "start:7"); err != nil {
		t.Fatalf("insert at v33: %v", err)
	}
	if err := migrate(ctx, db, embeddedUpTo(t, append(before, "0034_runs_decision.sql")...)); err != nil {
		t.Fatalf("migrate to 34: %v", err)
	}
	if _, err := db.Exec(ins, 6, 8, "start:8"); err != nil {
		t.Fatalf("insert at v34: %v", err)
	}
	if err := migrate(ctx, db, migrationFS); err != nil {
		t.Fatalf("migrate to the full set: %v", err)
	}
	for id, want := range map[int]string{5: "-", 6: ""} {
		var got string
		if err := db.QueryRow(`SELECT decision FROM runs WHERE id = ?`, id).Scan(&got); err != nil || got != want {
			t.Errorf("decision of run %d = %q (err %v), want %q", id, got, err, want)
		}
	}
}

const findingInsert = `INSERT INTO findings (source, source_id, recorded_at, trajectory_id, run_id, component, finding_key,
	severity, decision, record_path, record_sum, reviewer_source, severity_codex, severity_fallback, linked_by)
	VALUES (?, ?, 'r', 1, 1, 'plan_review', ?, 'high', 'adopted', '/p', 'sum', ?, 'major', 'minor', 'record')`

func TestFindingsReviewerSourceAcceptsRoborev(t *testing.T) {
	db := openTelemetryDB(t)
	for i, src := range []string{"codex", "fallback", "both", "roborev"} {
		if _, err := db.Exec(findingInsert, "w", fmt.Sprintf("a%d", i), "f1", src); err != nil {
			t.Errorf("reviewer_source %q rejected: %v", src, err)
		}
	}
	if _, err := db.Exec(findingInsert, "w", "b", "f1", nil); err != nil {
		t.Errorf("NULL reviewer_source rejected: %v", err)
	}
	if _, err := db.Exec(findingInsert, "w", "c", "f1", "x"); err == nil {
		t.Error("reviewer_source 'x' accepted")
	}
}

// migrationsBefore28 is the embedded migration set up to and including 0027.
func migrationsBefore28(t *testing.T) fstest.MapFS {
	t.Helper()
	entries, err := fs.ReadDir(migrationFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	for _, e := range entries {
		if e.Name() >= "0028" {
			continue
		}
		b, err := fs.ReadFile(migrationFS, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		old[e.Name()] = &fstest.MapFile{Data: b}
	}
	return old
}

func seedFindings(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, q := range []string{
		`INSERT INTO trajectories (id, repo, issue, created_at) VALUES (1, 'o/r', 7, 't0')`,
		telemetryRun,
		`INSERT INTO findings (source, source_id, recorded_at, trajectory_id, run_id, component, finding_key, severity, decision,
			record_path, record_sum, reviewer_source, severity_codex, severity_fallback, linked_by)
			VALUES ('w', 'a', 'r', 1, 1, 'plan_review', 'f1', 'high', 'adopted', '/p', 'sum', 'both', 'major', 'minor', 'chain_key')`,
		`INSERT INTO findings (source, source_id, recorded_at, trajectory_id, component, finding_key, record_path, record_sum)
			VALUES ('w', 'b', 'r', 1, 'spec_review', 'f2', '/q', 'sum2')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func dumpFindings(t *testing.T, db *sql.DB) [][]string {
	t.Helper()
	rows, err := db.Query(`SELECT id, source, source_id, recorded_at, trajectory_id, coalesce(run_id, -1), coalesce(session_id, -1),
		component, finding_key, severity, coalesce(decision, '-'), record_path, record_sum, coalesce(reviewer_source, '-'),
		coalesce(severity_codex, '-'), coalesce(severity_fallback, '-'), coalesce(linked_by, '-') FROM findings ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out [][]string
	for rows.Next() {
		v := make([]string, 17)
		p := make([]any, 17)
		for i := range v {
			p[i] = &v[i]
		}
		if err := rows.Scan(p...); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func assertFindingsIndexAndFK(t *testing.T, db *sql.DB) {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='index' AND name='findings_trajectory'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("index findings_trajectory: count %d, %v; want 1", n, err)
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		t.Error("foreign_key_check reports a violation")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

// Rows written before 0028 survive the rebuild of findings unchanged, with the index kept.
func TestRebuildFindingsKeepsRows(t *testing.T) {
	db := bareDB(t)
	if _, err := db.Exec(`PRAGMA foreign_keys = ON`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(context.Background(), db, migrationsBefore28(t)); err != nil {
		t.Fatalf("migrate to 0027: %v", err)
	}
	seedFindings(t, db)
	want := dumpFindings(t, db)
	if len(want) != 2 {
		t.Fatalf("rows before = %d, want 2", len(want))
	}
	if err := migrate(context.Background(), db, migrationFS); err != nil {
		t.Fatalf("migrate to latest: %v", err)
	}
	if got := dumpFindings(t, db); !reflect.DeepEqual(got, want) {
		t.Errorf("findings after 0028 =\n%q\nwant\n%q", got, want)
	}
	assertFindingsIndexAndFK(t, db)
}

// seed0033 fills a database migrated to 0032 with sessions and their children.
func seed0033(t *testing.T, db *sql.DB) {
	t.Helper()
	seedTrajectory(t, db)
	mustExec(t, db, `INSERT INTO sessions (id, source, source_id, recorded_at, repo, harness, session_key, transcript_path, branch, trajectory_id, link_basis, started_at, ended_at)
		VALUES (1, 'claude', 's1', 't', 'o/r', 'claude', 'k1', '/p', 'issue-1-x', 1, 'branch', 't0', 't1')`)
	mustExec(t, db, `INSERT INTO sessions (id, source, source_id, recorded_at, repo, harness, session_key, transcript_path, unlinked_reason, started_at)
		VALUES (2, 'claude', 's2', 't', 'o/r', 'claude', 'k2', '/p', 'main_only', 't0')`)
	mustExec(t, db, `INSERT INTO setups (source, source_id, recorded_at, session_id, model) VALUES ('claude', 'u1', 't', 1, 'm')`)
	mustExec(t, db, `INSERT INTO usage (source, source_id, recorded_at, session_id, model, input_tokens) VALUES ('claude', 'u1', 't', 2, 'm', 7)`)
	mustExec(t, db, `INSERT INTO trajectory_events (source, source_id, recorded_at, trajectory_id, session_id, kind, at, ref)
		VALUES ('claude', 'e1', 't', 1, 1, 'question', 't0', 'r')`)
	insertFinding(t, db, "f1")
	mustExec(t, db, `UPDATE findings SET session_id = 1`)
}

// assertChildren0033 checks that the rows that point at sessions survived the rebuild.
func assertChildren0033(t *testing.T, db *sql.DB) {
	t.Helper()
	if got := queryInt(t, db, `SELECT input_tokens FROM usage WHERE session_id = 2`); got != 7 {
		t.Errorf("usage of session 2 lost")
	}
	for _, q := range []string{
		`SELECT count(*) FROM setups WHERE session_id = 1`,
		`SELECT count(*) FROM trajectory_events WHERE session_id = 1`,
		`SELECT count(*) FROM findings WHERE session_id = 1`,
	} {
		if got := queryInt(t, db, q); got != 1 {
			t.Errorf("%s = %d, want 1", q, got)
		}
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatalf("foreign_key_check: %v", err)
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		t.Errorf("foreign_key_check reports a violation")
	}
}

// assertSchema0033 checks the index and triggers, the new CHECK values and the sync trigger.
func assertSchema0033(t *testing.T, db *sql.DB, counterBefore int) {
	t.Helper()
	for _, name := range []string{"sessions_trajectory", "sessions_sync_ins", "sessions_sync_upd"} {
		if got := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name = ?`, name); got != 1 {
			t.Errorf("%s missing after the rebuild", name)
		}
	}
	mustExec(t, db, `INSERT INTO sessions (id, source, source_id, recorded_at, repo, harness, session_key, transcript_path, unlinked_reason, started_at)
		VALUES (3, 'agentsview', 's3', 't', 'o/r', 'codex', 'k3', '', 'harness_not_linked', 't0')`)
	if got := queryInt(t, db, `SELECT sync_seq FROM sessions WHERE id = 3`); got != counterBefore+1 {
		t.Errorf("new session sync_seq = %d, want %d", got, counterBefore+1)
	}
	wantFail(t, db, "bogus reason", `INSERT INTO sessions (source, source_id, recorded_at, repo, harness, session_key, transcript_path, unlinked_reason, started_at)
		VALUES ('x', 'x', 't', 'o/r', 'codex', 'k4', '', 'bogus', 't0')`)
	wantFail(t, db, "bogus state", `INSERT INTO source_status (repo, source, state, checked_at) VALUES ('o/r', 'agentsview', 'bogus', 't')`)
}

// TestMigrate0033KeepsSessions proves the sessions rebuild: rows, sync_seq numbers, children,
// indexes and triggers survive, and 'harness_not_linked' is accepted afterwards.
func TestMigrate0033KeepsSessions(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, embeddedUpTo(t, migrationNamesBefore(t, "0033")...)); err != nil {
		t.Fatalf("migrate to 32: %v", err)
	}
	seed0033(t, db)
	seqBefore := []int{queryInt(t, db, `SELECT sync_seq FROM sessions WHERE id = 1`), queryInt(t, db, `SELECT sync_seq FROM sessions WHERE id = 2`)}
	counterBefore := queryInt(t, db, `SELECT n FROM sync_counter`)

	if err := migrate(ctx, db, migrationFS); err != nil {
		t.Fatalf("migrate to 33: %v", err)
	}
	if v := userVersion(t, db); v != 55 {
		t.Fatalf("user_version = %d, want 55", v)
	}
	if got := queryInt(t, db, `SELECT count(*) FROM sessions`); got != 2 {
		t.Fatalf("sessions = %d, want 2", got)
	}
	for i, id := range []int{1, 2} {
		if got := queryInt(t, db, `SELECT sync_seq FROM sessions WHERE id = ?`, id); got != seqBefore[i] {
			t.Errorf("session %d sync_seq = %d, want %d (not renumbered)", id, got, seqBefore[i])
		}
	}
	if got := queryInt(t, db, `SELECT n FROM sync_counter`); got != counterBefore {
		t.Errorf("sync_counter = %d, want %d: the rebuild must not bump it", got, counterBefore)
	}
	if got := queryInt(t, db, `SELECT count(*) FROM sessions WHERE id = 1 AND trajectory_id = 1 AND link_basis = 'branch' AND branch = 'issue-1-x' AND ended_at = 't1'`); got != 1 {
		t.Errorf("session 1 columns changed")
	}
	assertChildren0033(t, db)
	assertSchema0033(t, db, counterBefore)
}

// TestMigrate0042OtelSource proves the OTel source schema: chain_part, the two OTel tables, the
// primary key of otel_events and the tombstone a deleted usage row leaves.
func TestMigrate0042OtelSource(t *testing.T) {
	db := openTelemetryDB(t)
	mustExec(t, db, `SELECT chain_part FROM sessions`)
	for table, cols := range map[string][]string{
		"otel_files":  {"path", "inode", "size", "offset", "untranslated", "ignored", "checked_at"},
		"otel_events": {"source_id", "harness", "session_key", "at", "model", "input_tokens", "output_tokens", "cache_read_tokens", "cache_write_tokens", "cost", "issue", "run_id", "chain_part", "version", "repo_hint"},
	} {
		mustExec(t, db, `SELECT `+strings.Join(cols, ", ")+` FROM `+table)
	}
	if got := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE name = 'otel_events_session'`); got != 1 {
		t.Error("index otel_events_session missing")
	}
	ev := `INSERT INTO otel_events (source_id, harness, session_key, at, model) VALUES ('e1', 'claude', 'k', 't', 'm')`
	mustExec(t, db, ev)
	wantFail(t, db, "duplicate otel_events source_id", ev)

	mustExec(t, db, `INSERT INTO usage (source, source_id, recorded_at, run_id, model) VALUES ('w', 'del', 'r', 1, 'm')`)
	mustExec(t, db, `DELETE FROM usage WHERE source_id = 'del'`)
	if got := queryInt(t, db, `SELECT count(*) FROM sync_tombstones WHERE tbl = 'usage' AND source = 'w' AND source_id = 'del'`); got != 1 {
		t.Errorf("usage tombstones = %d, want 1", got)
	}
}

// migrationsBelow returns the migrations whose file name sorts before prefix.
func migrationsBelow(t *testing.T, prefix string) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	entries, err := fs.ReadDir(migrationFS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() >= prefix {
			continue
		}
		b, err := fs.ReadFile(migrationFS, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = &fstest.MapFile{Data: b}
	}
	return out
}

// assertTriggersAccepted0038 checks that every older trigger stays valid on run 41 and that an
// unknown trigger is still refused.
func assertTriggersAccepted0038(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, tr := range []string{"handoff", "answer", "usage", "closecheck", "manual", "fixpr", "scheduled", "investigate"} {
		if _, err := db.Exec(`UPDATE runs SET trigger = ? WHERE id = 41`, tr); err != nil {
			t.Errorf("trigger %s refused after 0038: %v", tr, err)
		}
	}
	if _, err := db.Exec(`UPDATE runs SET trigger = 'bogus'`); err == nil {
		t.Error("unknown trigger accepted after 0038")
	}
}

// assertRunKept0038 checks that the single run of the fixture survived the rebuild with its
// column values.
func assertRunKept0038(t *testing.T, db *sql.DB) {
	t.Helper()
	var n int
	var cause, prompt, decision, pushed string
	if err := db.QueryRow(`SELECT count(*), cause, permission_prompt, decision, pushed_sha FROM runs`).Scan(&n, &cause, &prompt, &decision, &pushed); err != nil {
		t.Fatal(err)
	}
	if n != 1 || cause != "red check" || prompt != "p" || decision != `{"x":1}` || pushed != "abc" {
		t.Errorf("run after 0038 = %d/%q/%q/%q/%q", n, cause, prompt, decision, pushed)
	}
}

// 0038 widens the trigger CHECK of runs with 'resume' by the same rebuild as 0020: every row,
// column value, index and foreign key of runs must survive, and an unknown trigger stays refused.
func TestMigrate0038RunsResume(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	before := migrationsBelow(t, "0038")
	if err := migrate(ctx, db, before); err != nil {
		t.Fatalf("migrate to 0036: %v", err)
	}
	mustExec(t, db, `INSERT INTO trajectories (id, repo, issue, created_at) VALUES (1, 'o/r', 7, 't0')`)
	mustExec(t, db, `INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, started_at, cause, permission_prompt, decision, trajectory_id, pushed_sha)
		VALUES (41, 'o/r', 7, 's1', 'start', 'fixpr', 'fixpr:7', 1, 't0', 'red check', 'p', '{"x":1}', 1, 'abc')`)
	mustExec(t, db, `INSERT INTO setups (source, source_id, recorded_at, run_id) VALUES ('w', 'a', 'r', 41)`)
	if _, err := db.Exec(`UPDATE runs SET trigger = 'resume' WHERE id = 41`); err == nil {
		t.Fatal("0036 accepted trigger resume")
	}
	if err := migrate(ctx, db, migrationFS); err != nil {
		t.Fatalf("migrate to latest: %v", err)
	}
	assertRunKept0038(t, db)
	assertForeignKeysAndIndexes0020(t, db)
	if _, err := db.Exec(`UPDATE runs SET trigger = 'resume' WHERE id = 41`); err != nil {
		t.Errorf("trigger resume refused after 0038: %v", err)
	}
	assertTriggersAccepted0038(t, db)
	if _, err := db.Exec(`DELETE FROM runs WHERE id = 41`); err == nil {
		t.Error("run with child rows deleted: foreign keys not enforced after 0038")
	}
}

// TestMigrate0045KeepsScores proves the rebuild of scores and score_config_subjects: a score row
// and a subject-config row survive with the same id and values, both indexes exist again, and the
// new subject kind 'question' is accepted.
func TestMigrate0045KeepsScores(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, migrationsBelow(t, "0045")); err != nil {
		t.Fatalf("migrate to 44: %v", err)
	}
	mustExec(t, db, `INSERT INTO scores (id, source, source_id, recorded_at, repo, name, dimension, subject_kind, subject_id, value, label, annotator_kind)
		VALUES (7, 'src', 'sid', '2026-01-01T00:00:00Z', 'o/r', 'adopted_realized', 'none', 'finding', 'f-1', NULL, 'yes', 'CODE')`)
	if err := migrate(ctx, db, migrationFS); err != nil {
		t.Fatalf("migrate to 45: %v", err)
	}
	var source, sourceID, recorded, repo, name, dim, kind, subject, label, annotator string
	var value sql.NullFloat64
	if err := db.QueryRow(`SELECT source, source_id, recorded_at, repo, name, dimension, subject_kind, subject_id, value, label, annotator_kind
		FROM scores WHERE id = 7`).Scan(&source, &sourceID, &recorded, &repo, &name, &dim, &kind, &subject, &value, &label, &annotator); err != nil {
		t.Fatalf("score 7 lost: %v", err)
	}
	got := []string{source, sourceID, recorded, repo, name, dim, kind, subject, label, annotator}
	want := []string{"src", "sid", "2026-01-01T00:00:00Z", "o/r", "adopted_realized", "none", "finding", "f-1", "yes", "CODE"}
	if !reflect.DeepEqual(got, want) || value.Valid {
		t.Errorf("score 7 = %v value=%v, want %v NULL", got, value, want)
	}
	if n := queryInt(t, db, `SELECT count(*) FROM score_config_subjects WHERE name = 'adopted_realized' AND subject_kind = 'finding'`); n != 1 {
		t.Errorf("subject config of adopted_realized lost: %d", n)
	}
	for _, idx := range []string{"scores_subject", "scores_series"} {
		if n := queryInt(t, db, `SELECT count(*) FROM sqlite_master WHERE type = 'index' AND name = ?`, idx); n != 1 {
			t.Errorf("index %s missing after the rebuild", idx)
		}
	}
	mustExec(t, db, `INSERT INTO scores (source, source_id, recorded_at, repo, name, dimension, subject_kind, subject_id, value, label, annotator_kind)
		VALUES ('src', 'sid2', 't', 'o/r', 'question.answer', 'technical', 'question', 'c:1:0', NULL, 'a', 'HUMAN')`)
}

// TestMigrationTrajectoryClocks0041 proves the trajectory_clocks table: a measured clock needs a
// value, a clock that is not measurable needs a reason, and one row per (trajectory, clock).
func TestMigrationTrajectoryClocks0041(t *testing.T) {
	db := bareDB(t)
	if err := migrate(context.Background(), db, migrationFS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	mustExec(t, db, `INSERT INTO trajectories (id, repo, issue, created_at) VALUES (1, 'o/r', 1, 't0')`)
	mustExec(t, db, `INSERT INTO trajectory_clocks (trajectory_id, clock, value, state, measured_at)
		VALUES (1, 'dev_shape', 120.5, 'measured', 't1')`)
	wantFail(t, db, "not_measurable without reason", `INSERT INTO trajectory_clocks (trajectory_id, clock, state, measured_at)
		VALUES (1, 'agent_cost', 'not_measurable', 't1')`)
	wantFail(t, db, "measured without value", `INSERT INTO trajectory_clocks (trajectory_id, clock, state, measured_at)
		VALUES (1, 'agent_active', 'measured', 't1')`)
	wantFail(t, db, "unknown clock", `INSERT INTO trajectory_clocks (trajectory_id, clock, value, state, measured_at)
		VALUES (1, 'bogus', 1, 'measured', 't1')`)
	wantFail(t, db, "duplicate (trajectory_id, clock)", `INSERT INTO trajectory_clocks (trajectory_id, clock, value, state, measured_at)
		VALUES (1, 'dev_shape', 5, 'measured', 't2')`)
	mustExec(t, db, `INSERT INTO trajectory_clocks (trajectory_id, clock, reason, state, measured_at)
		VALUES (1, 'agent_cost', 'no transcript', 'not_measurable', 't1')`)
}

const insertEstimate = `INSERT INTO triage_estimates
	(repo, issue, version, clock, size, reason, model, triage_version, estimated_at)
	VALUES ('o/r', 1, ?, ?, ?, ?, 'opus', 1, 't1')`

func TestMigrationTriageEstimates0046(t *testing.T) {
	db := bareDB(t)
	if err := migrate(context.Background(), db, migrationFS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	mustExec(t, db, insertEstimate, 1, "dev", "M", "")
	mustExec(t, db, insertEstimate, 1, "agent", "unknown", "no facts")
	wantFail(t, db, "unknown clock", insertEstimate, 1, "bogus", "M", "")
	wantFail(t, db, "unknown size", insertEstimate, 1, "lead", "XXL", "")
	wantFail(t, db, "unknown without reason", insertEstimate, 1, "lead", "unknown", "")
	wantFail(t, db, "known size with reason", insertEstimate, 1, "lead", "S", "why")
	wantFail(t, db, "duplicate key", insertEstimate, 1, "dev", "L", "")
	mustExec(t, db, insertEstimate, 2, "dev", "L", "")
}

// 0043 adds the nullable permission_decision and allow_rule to runs: a run from before it keeps
// its row with NULL in both, and values written after it read back. Red without the migration.
func TestMigrate0043RunsPermissionDecision(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, migrationsBelow(t, "0043")); err != nil {
		t.Fatalf("migrate to 0042: %v", err)
	}
	mustExec(t, db, `INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, started_at, permission_prompt)
		VALUES (5, 'o/r', 7, 's1', 'start', 'handoff', 'start:7', 1, 't0', 'p')`)
	if err := migrate(ctx, db, migrationFS); err != nil {
		t.Fatalf("migrate to latest: %v", err)
	}
	var key, rule, prompt sql.NullString
	const sel = `SELECT permission_decision, allow_rule, permission_prompt FROM runs WHERE id = 5`
	if err := db.QueryRow(sel).Scan(&key, &rule, &prompt); err != nil || key.Valid || rule.Valid || prompt.String != "p" {
		t.Errorf("old run = %v/%v/%v (err %v), want NULL/NULL/p", key, rule, prompt, err)
	}
	mustExec(t, db, `UPDATE runs SET permission_decision = 'decision:permission:s1:Edit:x', allow_rule = 'Edit(//w/x)' WHERE id = 5`)
	if err := db.QueryRow(sel).Scan(&key, &rule, &prompt); err != nil || key.String != "decision:permission:s1:Edit:x" || rule.String != "Edit(//w/x)" {
		t.Errorf("written run = %v/%v (err %v)", key, rule, err)
	}
}

// 0047 gives usage a chain_part and widens both unique keys with it: an existing row keeps its
// columns and sync_seq and gets the empty part, one owner and model may now have one row per part,
// a second row of the same part is still refused, and a delete still leaves a tombstone.
func TestMigrate0047UsageChainPart(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, migrationsBelow(t, "0047")); err != nil {
		t.Fatalf("migrate to 0046: %v", err)
	}
	mustExec(t, db, `INSERT INTO trajectories (id, repo, issue, created_at) VALUES (1, 'o/r', 7, 't0')`)
	mustExec(t, db, `INSERT INTO runs (id, repo, issue, session_id, mode, trigger, trigger_key, attempt, started_at, trajectory_id)
		VALUES (41, 'o/r', 7, 's1', 'start', 'handoff', 'start:7', 1, 't0', 1)`)
	mustExec(t, db, `INSERT INTO sessions (id, source, source_id, recorded_at, repo, harness, session_key, transcript_path,
		trajectory_id, link_basis, started_at) VALUES (2, 'otel', 'otel:k', 'r', 'o/r', 'claude-code', 'k', '/p', 1, 'branch', 't0')`)
	mustExec(t, db, `INSERT INTO usage (source, source_id, recorded_at, session_id, model, input_tokens, cost, cost_kind)
		VALUES ('otel', 'u1', 'r', 2, 'm', 7, 0.5, 'reported')`)
	seq := queryInt(t, db, `SELECT sync_seq FROM usage WHERE source_id = 'u1'`)
	if err := migrate(ctx, db, migrationFS); err != nil {
		t.Fatalf("migrate to latest: %v", err)
	}
	if got := queryInt(t, db, `SELECT count(*) FROM usage WHERE source_id = 'u1' AND chain_part = '' AND session_id = 2
		AND input_tokens = 7 AND cost = 0.5 AND cost_kind = 'reported' AND sync_seq = ?`, seq); got != 1 {
		t.Error("usage row u1 changed by 0047")
	}
	const sess = `INSERT INTO usage (source, source_id, recorded_at, session_id, model, chain_part) VALUES ('otel', ?, 'r', 2, 'm', ?)`
	mustExec(t, db, sess, "u2", "spec_review")
	wantFail(t, db, "duplicate (session_id, model, chain_part)", sess, "u3", "spec_review")
	const run = `INSERT INTO usage (source, source_id, recorded_at, run_id, model, chain_part) VALUES ('w', ?, 'r', 41, 'm', ?)`
	mustExec(t, db, run, "r1", "")
	mustExec(t, db, run, "r2", "lane")
	wantFail(t, db, "duplicate (run_id, model, chain_part)", run, "r3", "lane")
	mustExec(t, db, `DELETE FROM usage WHERE source_id = 'u2'`)
	if got := queryInt(t, db, `SELECT count(*) FROM sync_tombstones WHERE tbl = 'usage' AND source_id = 'u2'`); got != 1 {
		t.Errorf("usage tombstones = %d, want 1", got)
	}
}

// 0050 adds the last valid backlog judgment and the judgment slot per repo: two tables with the
// columns of the spec, a slot state limited to idle and running, one row per repo.
func TestMigrate0050BacklogSuggestions(t *testing.T) {
	ctx := context.Background()
	db := bareDB(t)
	if err := migrate(ctx, db, migrationFS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for table, cols := range map[string][]string{
		"backlog_suggestions": {"repo", "generated_at", "model", "payload"},
		"backlog_judgment":    {"repo", "state", "started_at", "finished_at", "last_error"},
	} {
		for _, c := range cols {
			if got := queryInt(t, db, `SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`, table, c); got != 1 {
				t.Errorf("%s.%s missing", table, c)
			}
		}
		if got := queryInt(t, db, `SELECT count(*) FROM pragma_table_info(?)`, table); got != len(cols) {
			t.Errorf("%s has %d columns, want %d", table, got, len(cols))
		}
		if got := queryInt(t, db, `SELECT count(*) FROM pragma_table_info(?) WHERE pk = 1 AND name = 'repo'`, table); got != 1 {
			t.Errorf("%s.repo is not the primary key", table)
		}
	}
	mustExec(t, db, `INSERT INTO backlog_judgment (repo, state) VALUES ('o/r', 'idle')`)
	wantFail(t, db, "state outside idle/running", `INSERT INTO backlog_judgment (repo, state) VALUES ('o/x', 'done')`)
	wantFail(t, db, "second row per repo", `INSERT INTO backlog_judgment (repo, state) VALUES ('o/r', 'running')`)
	mustExec(t, db, `INSERT INTO backlog_suggestions (repo, generated_at, model, payload) VALUES ('o/r', 't', 'm', '{}')`)
	wantFail(t, db, "second suggestions row per repo", `INSERT INTO backlog_suggestions (repo, generated_at, model, payload) VALUES ('o/r', 't', 'm', '{}')`)
}

// TestSkillUsageIsLocal: skill_usage (#1265) carries no sync column and no sync triggers, for a
// tombstone of it would name a table the hub does not know.
func TestSkillUsageIsLocal(t *testing.T) {
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = s.Close() }()
	if got := queryInt(t, s.DB, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'skill_usage'`); got != 1 {
		t.Fatalf("skill_usage tables = %d, want 1", got)
	}
	if got := queryInt(t, s.DB, `SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND name LIKE 'skill_usage_sync_%'`); got != 0 {
		t.Errorf("skill_usage sync triggers = %d, want 0", got)
	}
	if got := queryInt(t, s.DB, `SELECT count(*) FROM pragma_table_info('skill_usage') WHERE name = 'sync_seq'`); got != 0 {
		t.Errorf("skill_usage has a sync_seq column")
	}
}
