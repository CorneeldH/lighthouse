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
		// A caller may point TMPDIR at a directory that does not exist yet (a test scenario);
		// the Once would cache that failure for every later open of the process.
		if err := os.MkdirAll(os.TempDir(), 0o700); err != nil {
			templateErr = fmt.Errorf("create template directory: %w", err)
			return
		}
		dir, err := os.MkdirTemp("", "lighthouse-store-template-")
		if err != nil {
			templateErr = fmt.Errorf("create template directory: %w", err)
			return
		}
		defer func() { _ = os.RemoveAll(dir) }()
		path := filepath.Join(dir, "template.db")
		// Detached from ctx: a cancelled first caller must not leave a cached error for every
		// later open of the process.
		s, err := open(context.WithoutCancel(ctx), path, false, false)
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

// prepareFile creates the directory of path (0700) and, with seed, puts the migrated template at
// path when path does not exist yet. The template is written to a temporary file next to path and
// linked into place: another open never sees a file that is created but not filled, and a file
// another open put there first stays. That also makes seeding before the single-server lock safe:
// a lock holder has its file already.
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
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".template-*")
	if err != nil {
		return fmt.Errorf("seed database from template: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Link(tmp.Name(), path)
	}
	if err != nil && !errors.Is(err, fs.ErrExist) { // ErrExist: another open put it there first
		return fmt.Errorf("seed database from template: %w", err)
	}
	return nil
}
