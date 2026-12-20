package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// FreshFromTemplate makes open create a missing database file from an in-process copy of a fully
// migrated one, instead of running every migration again. A test package that opens many fresh
// databases sets it in its TestMain: under -race one full migration costs about 0.3 s (#1031).
// The copy holds the same schema and user_version, so open goes on exactly as for an existing
// database; only meta.created_at is the time the template was built. Production code leaves it
// false.
var FreshFromTemplate bool

var (
	templateOnce  sync.Once
	templateBytes []byte
	templateErr   error
)

// migratedTemplate returns the bytes of a database that ran every migration, built once.
func migratedTemplate(ctx context.Context) ([]byte, error) {
	templateOnce.Do(func() {
		dir, err := os.MkdirTemp("", "lighthouse-store-template-")
		if err != nil {
			templateErr = fmt.Errorf("create template directory: %w", err)
			return
		}
		defer func() { _ = os.RemoveAll(dir) }()
		path := filepath.Join(dir, "template.db")
		s, err := open(ctx, path, false, false)
		if err != nil {
			templateErr = fmt.Errorf("build template database: %w", err)
			return
		}
		if err := s.Close(); err != nil {
			templateErr = fmt.Errorf("close template database: %w", err)
			return
		}
		templateBytes, templateErr = os.ReadFile(path)
	})
	return templateBytes, templateErr
}

// prepareFile creates the directory of path (0700) and, with seed, writes the migrated template
// to path when path does not exist yet. O_EXCL keeps a file another open created first; that also
// makes seeding before the single-server lock safe: a lock holder has its file already.
func prepareFile(ctx context.Context, path string, seed bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create database directory: %w", err)
	}
	if !seed {
		return nil
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	b, err := migratedTemplate(ctx)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil // another open created it first
	}
	if err != nil {
		return fmt.Errorf("seed database from template: %w", err)
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return fmt.Errorf("seed database from template: %w", err)
	}
	return f.Close()
}
