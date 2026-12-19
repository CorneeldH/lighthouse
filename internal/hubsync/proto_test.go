package hubsync

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/store"
)

// pinned is ShapeHash at ProtocolVersion 1.
const pinned = "32c1ea75"

func TestShapeHashPinsProtocolVersion(t *testing.T) {
	if got := ShapeHash(); got != pinned {
		t.Fatalf("vorm van een record veranderd: verhoog ProtocolVersion en werk pinned bij (hash %s, ProtocolVersion %d)", got, ProtocolVersion)
	}
}

func tableInfo(t *testing.T, db *sql.DB, table string) []string {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		t.Fatalf("table_info %s: %v", table, err)
	}
	t.Cleanup(func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close rows: %v", err)
		}
	})
	var cols []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, n)
	}
	return cols
}

func accounted(spec TableSpec) []string {
	cols := slices.Concat(spec.Key, spec.Columns, spec.Excluded)
	for _, r := range spec.Refs {
		cols = append(cols, r.Column)
	}
	slices.Sort(cols)
	return cols
}

func TestTablesCoverTableInfo(t *testing.T) {
	s, err := store.Open(context.Background(), t.TempDir()+"/lighthouse.db")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	for _, spec := range Tables {
		got := tableInfo(t, s.DB, spec.Name)
		slices.Sort(got)
		if want := accounted(spec); !slices.Equal(got, want) {
			t.Errorf("%s: table_info %v, Tables accounts for %v", spec.Name, got, want)
		}
	}
}

func TestTablesExcludeForbiddenColumns(t *testing.T) {
	forbidden := []string{"id", "transcript_path", "run_id", "assignment", "experiment_id", "sync_seq"}
	for _, spec := range Tables {
		sent := slices.Concat(spec.Key, spec.Columns)
		for _, r := range spec.Refs {
			sent = append(sent, r.Column)
		}
		for _, f := range forbidden {
			if slices.Contains(sent, f) {
				t.Errorf("%s sends forbidden column %s", spec.Name, f)
			}
		}
	}
}

func TestPathsAreSentColumns(t *testing.T) {
	for _, spec := range Tables {
		for _, p := range spec.Paths {
			if !slices.Contains(spec.Columns, p) {
				t.Errorf("%s: path column %s is not in Columns", spec.Name, p)
			}
		}
	}
}

func TestPathColumnsAreMarked(t *testing.T) {
	want := map[string]string{"findings": "record_path", "review_runs": "record_path", "trajectories": "plan_path"}
	for _, spec := range Tables {
		if col, ok := want[spec.Name]; ok && !slices.Contains(spec.Paths, col) {
			t.Errorf("%s: %s missing from Paths", spec.Name, col)
		}
	}
}
