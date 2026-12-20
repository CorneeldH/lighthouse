package store

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

// useTemplate turns FreshFromTemplate on for the duration of t.
func useTemplate(t *testing.T) {
	t.Helper()
	FreshFromTemplate = true
	t.Cleanup(func() { FreshFromTemplate = false })
}

// schemaOf returns user_version and the sorted CREATE statements of the open database.
func schemaOf(t *testing.T, s *Store) (int, []string) {
	t.Helper()
	ctx := context.Background()
	var version int
	if err := s.DB.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	rows, err := s.DB.QueryContext(ctx, "SELECT sql FROM sqlite_master WHERE sql IS NOT NULL")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var stmts []string
	for rows.Next() {
		var stmt string
		if err := rows.Scan(&stmt); err != nil {
			t.Fatal(err)
		}
		stmts = append(stmts, stmt)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(stmts)
	return version, stmts
}

// A database seeded from the template has the schema and user_version of one that ran every
// migration itself.
func TestFreshFromTemplateMatchesMigratedDatabase(t *testing.T) {
	ctx := context.Background()
	migrated, err := Open(ctx, filepath.Join(t.TempDir(), "migrated.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = migrated.Close() }()
	wantVersion, wantSchema := schemaOf(t, migrated)

	useTemplate(t)
	seeded, err := Open(ctx, filepath.Join(t.TempDir(), "seeded.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = seeded.Close() }()
	gotVersion, gotSchema := schemaOf(t, seeded)

	if gotVersion != wantVersion {
		t.Errorf("user_version = %d, want %d", gotVersion, wantVersion)
	}
	if !slices.Equal(gotSchema, wantSchema) {
		t.Errorf("schema differs from a migrated database:\ngot  %q\nwant %q", gotSchema, wantSchema)
	}
	var mode string
	if err := seeded.DB.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
}

// The template only creates a missing file: an existing database keeps its rows.
func TestFreshFromTemplateLeavesExistingDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "lighthouse.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, "INSERT INTO meta (key, value) VALUES ('kept', 'yes')"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	useTemplate(t)
	s, err = OpenShared(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	var value string
	if err := s.DB.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = 'kept'").Scan(&value); err != nil {
		t.Fatalf("row written before the reopen is gone: %v", err)
	}
	if value != "yes" {
		t.Errorf("kept = %q, want %q", value, "yes")
	}
}

// A cancelled context of the first open does not break the template for every later open.
func TestFreshFromTemplateIgnoresCancelOfFirstOpen(t *testing.T) {
	templateOnce, templateBytes, templateErr = sync.Once{}, nil, nil
	t.Cleanup(func() { templateOnce, templateBytes, templateErr = sync.Once{}, nil, nil })
	useTemplate(t)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := migratedTemplate(cancelled); err != nil {
		t.Fatalf("template with a cancelled context: %v", err)
	}
	s, err := OpenShared(context.Background(), filepath.Join(t.TempDir(), "lighthouse.db"))
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
}
