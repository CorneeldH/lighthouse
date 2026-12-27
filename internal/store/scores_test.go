package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func openScoreDB(t *testing.T) *sql.DB {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "lh.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	var fk int
	if err := s.DB.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d, err %v; want 1", fk, err)
	}
	return s.DB
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func wantFail(t *testing.T, db *sql.DB, what, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err == nil {
		t.Errorf("%s: statement succeeded, want an error", what)
	}
}

const insertConfig = `INSERT INTO score_configs (name, data_type, integer_only, min_value, max_value, dimension, description)
	VALUES (?, ?, ?, ?, ?, 'none', 'd')`

func TestScoreConfigChecks(t *testing.T) {
	db := openScoreDB(t)
	wantFail(t, db, "categorical integer_only", insertConfig, "a.x", "categorical", 1, nil, nil)
	wantFail(t, db, "boolean with min", insertConfig, "a.y", "boolean", 0, 0.0, nil)
	wantFail(t, db, "min > max", insertConfig, "a.z", "numeric", 0, 5.0, 1.0)
	wantFail(t, db, "uppercase name", insertConfig, "Design.X", "numeric", 0, nil, nil)
	wantFail(t, db, "digit-first name", insertConfig, "1abc", "numeric", 0, nil, nil)
	wantFail(t, db, "dash in name", insertConfig, "a-b", "numeric", 0, nil, nil)
	wantFail(t, db, "bad dimension",
		`INSERT INTO score_configs (name, data_type, dimension, description) VALUES ('a.w', 'numeric', 'maybe', 'd')`)
	mustExec(t, db, insertConfig, "test.change_amp.p90", "numeric", 0, nil, nil)
}

func TestScoresRejectsUnknownName(t *testing.T) {
	db := openScoreDB(t)
	wantFail(t, db, "unregistered name", insertScore, "s", "1", "r", "no.such", "period", "2026-01", 1.0, nil, "CODE")
}

const insertScore = `INSERT INTO scores (source, source_id, recorded_at, repo, name, subject_kind, subject_id, value, label, annotator_kind)
	VALUES (?, ?, '2026-01-01T00:00:00Z', ?, ?, ?, ?, ?, ?, ?)`

func TestScoresChecks(t *testing.T) {
	db := openScoreDB(t)
	mustExec(t, db, insertConfig, "test.n", "numeric", 0, nil, nil)
	mustExec(t, db, `INSERT INTO score_config_subjects (name, subject_kind) VALUES ('test.n', 'period')`)
	mustExec(t, db, insertScore, "s", "ok", "r", "test.n", "period", "2026-01", 1.0, nil, "CODE")

	wantFail(t, db, "value and label NULL", insertScore, "s", "a", "r", "test.n", "period", "2026-01", nil, nil, "CODE")
	wantFail(t, db, "value and label set", insertScore, "s", "b", "r", "test.n", "period", "2026-01", 1.0, "x", "CODE")
	wantFail(t, db, "empty subject_id", insertScore, "s", "c", "r", "test.n", "period", "", 1.0, nil, "CODE")
	wantFail(t, db, "bad subject_kind", insertScore, "s", "d", "r", "test.n", "x", "1", 1.0, nil, "CODE")
	wantFail(t, db, "bad annotator_kind", insertScore, "s", "e", "r", "test.n", "period", "2026-01", 1.0, nil, "ROBOT")
	wantFail(t, db, "duplicate (source, source_id)", insertScore, "s", "ok", "r", "test.n", "period", "2026-01", 2.0, nil, "CODE")

	mustExec(t, db, `DELETE FROM score_config_subjects WHERE name = 'test.n'`)
	wantFail(t, db, "delete a name that has records", `DELETE FROM score_configs WHERE name = 'test.n'`)
}

func TestRegistryInvariants(t *testing.T) {
	db := openScoreDB(t)
	if got := registryViolations(t, db); got != nil {
		t.Fatalf("empty registry: %v, want nil", got)
	}

	mustExec(t, db, insertConfig, "good.num", "numeric", 0, nil, nil)
	mustExec(t, db, `INSERT INTO score_config_subjects VALUES ('good.num', 'run')`)
	mustExec(t, db, insertConfig, "good.cat", "categorical", 0, nil, nil)
	mustExec(t, db, `INSERT INTO score_config_labels VALUES ('good.cat', 'high')`)
	mustExec(t, db, `INSERT INTO score_config_subjects VALUES ('good.cat', 'run')`)
	if got := registryViolations(t, db); got != nil {
		t.Fatalf("good registry: %v, want nil", got)
	}

	mustExec(t, db, insertConfig, "bad.cat", "categorical", 0, nil, nil)
	mustExec(t, db, `INSERT INTO score_config_subjects VALUES ('bad.cat', 'run')`)
	mustExec(t, db, insertConfig, "bad.num", "numeric", 0, nil, nil)
	mustExec(t, db, `INSERT INTO score_config_labels VALUES ('bad.num', 'x')`)
	mustExec(t, db, `INSERT INTO score_config_subjects VALUES ('bad.num', 'run')`)
	mustExec(t, db, insertConfig, "bad.nosubject", "numeric", 0, nil, nil)

	got := registryViolations(t, db)
	if len(got) != 3 {
		t.Fatalf("violations = %v, want 3", got)
	}
	for _, name := range []string{"bad.cat", "bad.num", "bad.nosubject"} {
		found := 0
		for _, line := range got {
			if strings.Contains(line, name) {
				found++
			}
		}
		if found != 1 {
			t.Errorf("name %s appears in %d violation lines (%v), want 1", name, found, got)
		}
	}
}

// registryViolations returns one line per registry invariant that the schema cannot
// express: a categorical name without a label, a non-categorical name with a label, and a
// name without a subject kind. It returns nil when the registry holds.
func registryViolations(t *testing.T, db *sql.DB) []string {
	t.Helper()
	var out []string
	collect := func(q, format string) {
		rows, err := db.Query(q)
		if err != nil {
			t.Fatalf("registry query: %v", err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatalf("scan: %v", err)
			}
			out = append(out, strings.Replace(format, "%s", name, 1))
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("rows: %v", err)
		}
	}
	collect(`SELECT name FROM score_configs c WHERE data_type = 'categorical'
		AND NOT EXISTS (SELECT 1 FROM score_config_labels l WHERE l.name = c.name) ORDER BY name`,
		"%s: categorical without a label")
	collect(`SELECT name FROM score_configs c WHERE data_type <> 'categorical'
		AND EXISTS (SELECT 1 FROM score_config_labels l WHERE l.name = c.name) ORDER BY name`,
		"%s: non-categorical with a label")
	collect(`SELECT name FROM score_configs c
		WHERE NOT EXISTS (SELECT 1 FROM score_config_subjects s WHERE s.name = c.name) ORDER BY name`,
		"%s: no subject kind")
	return out
}

type designWant struct {
	name, dataType, dimension string
	integer                   bool
	min, max                  *float64
	subjects, labels          string
}

func TestDesignMetricsNamesRegistered(t *testing.T) {
	db := openScoreDB(t)
	zero, one := 0.0, 1.0
	wants := []designWant{
		{"design.change_amp.n", "numeric", "none", true, &zero, nil, "period", ""},
		{"design.change_amp.mean", "numeric", "none", false, &zero, nil, "period", ""},
		{"design.change_amp.median", "numeric", "none", false, &zero, nil, "period", ""},
		{"design.change_amp.p90", "numeric", "none", false, &zero, nil, "period", ""},
		{"design.change_amp.share_over_5", "numeric", "none", false, &zero, &one, "period", ""},
		{"design.change_amp.covered", "boolean", "required", false, nil, nil, "run", ""},
		{"design.hotspots.top10", "numeric", "none", false, &zero, nil, "cli_run,run", ""},
		{"design.hotspots.pairs", "numeric", "none", true, &zero, nil, "cli_run,run", ""},
		{"design.axis.status", "categorical", "required", false, nil, nil, "cli_run,run", "geen contracten,gemeten,niet gemeten"},
		{"design.round.tree", "categorical", "required", false, nil, nil, "cli_run,run", "verouderd,vers"},
		{"design.round.decision", "categorical", "none", false, nil, nil, "run", "gepubliceerd,niets,open"},
		{"design.duplication.ratio", "numeric", "none", false, &zero, &one, "cli_run,run", ""},
		{"design.duplication.lines", "numeric", "none", true, &zero, nil, "cli_run,run", ""},
		{"design.duplication.clones", "numeric", "none", true, &zero, nil, "cli_run,run", ""},
		{"design.imports.violations", "numeric", "required", true, &zero, nil, "cli_run,run", ""},
	}
	for _, w := range wants {
		checkDesignConfig(t, db, w)
		checkDesignGroup(t, db, w.name, "subject_kind", "score_config_subjects", w.subjects)
		checkDesignGroup(t, db, w.name, "label", "score_config_labels", w.labels)
	}
}

func checkDesignConfig(t *testing.T, db *sql.DB, w designWant) {
	t.Helper()
	var dt, dim string
	var integer int
	var mn, mx sql.NullFloat64
	err := db.QueryRow(`SELECT data_type, dimension, integer_only, min_value, max_value FROM score_configs WHERE name = ?`, w.name).
		Scan(&dt, &dim, &integer, &mn, &mx)
	if err != nil {
		t.Errorf("%s: %v", w.name, err)
		return
	}
	if dt != w.dataType || dim != w.dimension || (integer == 1) != w.integer {
		t.Errorf("%s: got %s/%s/int=%d, want %s/%s/int=%v", w.name, dt, dim, integer, w.dataType, w.dimension, w.integer)
	}
	checkBound(t, w.name, "min", mn, w.min)
	checkBound(t, w.name, "max", mx, w.max)
}

func checkBound(t *testing.T, name, what string, got sql.NullFloat64, want *float64) {
	t.Helper()
	if got.Valid == (want != nil) && (want == nil || got.Float64 == *want) {
		return
	}
	t.Errorf("%s: %s = %v, want %v", name, what, got, want)
}

func checkDesignGroup(t *testing.T, db *sql.DB, name, col, table, want string) {
	t.Helper()
	var got sql.NullString
	q := `SELECT group_concat(` + col + `, ',') FROM (SELECT ` + col + ` FROM ` + table + ` WHERE name = ? ORDER BY 1)`
	if err := db.QueryRow(q, name).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got.String != want {
		t.Errorf("%s: %s = %q, want %q", name, col, got.String, want)
	}
}

func TestScopeScoresRegistered(t *testing.T) {
	db := openScoreDB(t)
	zero := 0.0
	wants := []designWant{
		{"scope.files_outside_plan", "numeric", "none", true, &zero, nil, "trajectory", ""},
		{"scope.handoffs", "numeric", "none", true, &zero, nil, "trajectory", ""},
		{"scope.new_issues", "numeric", "none", true, &zero, nil, "trajectory", ""},
		{"scope.ignore_candidates", "numeric", "none", true, &zero, nil, "trajectory", ""},
		{"scope.unmeasurable", "categorical", "none", false, nil, nil, "trajectory", "no_plan,no_pr,no_session,unreadable_plan"},
	}
	for _, w := range wants {
		checkDesignConfig(t, db, w)
		checkDesignGroup(t, db, w.name, "subject_kind", "score_config_subjects", w.subjects)
		checkDesignGroup(t, db, w.name, "label", "score_config_labels", w.labels)
	}
}

func TestMutationScoreRegistered(t *testing.T) {
	db := openScoreDB(t)
	zero, one := 0.0, 1.0
	w := designWant{"test.mutation.score", "numeric", "required", false, &zero, &one, "cli_run", ""}
	checkDesignConfig(t, db, w)
	checkDesignGroup(t, db, w.name, "subject_kind", "score_config_subjects", w.subjects)
	checkDesignGroup(t, db, w.name, "label", "score_config_labels", w.labels)
}

func TestAdoptedRealizedIsRegistered(t *testing.T) {
	db := openScoreDB(t)
	w := designWant{"adopted_realized", "categorical", "none", false, nil, nil, "finding", "no,not_measurable,unknown,yes"}
	checkDesignConfig(t, db, w)
	checkDesignGroup(t, db, w.name, "subject_kind", "score_config_subjects", w.subjects)
	checkDesignGroup(t, db, w.name, "label", "score_config_labels", w.labels)
}
