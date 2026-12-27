package scratch

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Liveness says whether the Claude Code session behind a session directory still runs.
// The zero value is Unknown, so a missing answer never leads to a removal.
type Liveness int

const (
	// Unknown: no answer; the directory is kept.
	Unknown Liveness = iota
	// Dead: the session is gone; the directory may be removed once it is old enough.
	Dead
	// Alive: the session runs; the directory is kept.
	Alive
)

// LiveFunc tells whether the session of sessionDir is still alive.
type LiveFunc func(sessionDir string) Liveness

// sessionPrefix marks the per-user directories of Claude Code directly under the scratch root.
const sessionPrefix = "claude-"

// Clean removes the session directories under root (root/claude-<uid>/<project>/<session>)
// that live reports Dead and whose newest mtime lies more than maxAge before now. Symlinks are
// never followed or removed, and nothing outside root is touched. A failed removal does not
// stop the others; the errors are joined. A missing or symlinked root is a no-op.
func Clean(root string, maxAge time.Duration, now time.Time, live LiveFunc) ([]string, error) {
	ok, err := realDir(root)
	if err != nil || !ok {
		return nil, err
	}
	sessions, err := sessionDirs(root)
	if err != nil {
		return nil, err
	}
	cutoff := now.Add(-maxAge)
	var removed []string
	var errs []error
	for _, dir := range sessions {
		gone, err := removeIfOld(root, dir, cutoff, live)
		if err != nil {
			errs = append(errs, err)
		}
		if gone {
			removed = append(removed, dir)
		}
	}
	return removed, errors.Join(errs...)
}

// realDir reports whether path is a directory itself, not a symlink to one. A missing path is
// not an error: there is nothing to clean.
func realDir(path string) (bool, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return fi.IsDir(), nil
}

// subdirs lists the real directories (no symlinks) directly under dir, with a name filter.
func subdirs(dir string, keep func(name string) bool) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && keep(e.Name()) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out, nil
}

// sessionDirs lists root/claude-*/<project>/<session>, real directories at every level.
func sessionDirs(root string) ([]string, error) {
	level := []string{root}
	for depth := 0; depth < 3; depth++ {
		keep := func(string) bool { return true }
		if depth == 0 {
			keep = func(n string) bool { return strings.HasPrefix(n, sessionPrefix) }
		}
		var next []string
		for _, dir := range level {
			subs, err := subdirs(dir, keep)
			if err != nil {
				return nil, err
			}
			next = append(next, subs...)
		}
		level = next
	}
	return level, nil
}

// removeIfOld removes dir when nothing in its tree is newer than cutoff, dir lies inside root and
// live reports it Dead. The age check comes first: liveness can read all of /proc, so it is
// only asked for a directory that is old enough.
func removeIfOld(root, dir string, cutoff time.Time, live LiveFunc) (bool, error) {
	if !insideRoot(root, dir) {
		return false, nil
	}
	fresh, err := hasNewer(dir, cutoff)
	if err != nil || fresh || live(dir) != Dead {
		return false, err
	}
	if err := os.RemoveAll(dir); err != nil {
		return false, err
	}
	return true, nil
}

// insideRoot reports whether path lies strictly inside root.
func insideRoot(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

var errNewer = errors.New("newer entry found")

// hasNewer reports whether any entry under dir (dir included) has an mtime after cutoff. It
// stops at the first one and does not follow symlinks.
func hasNewer(dir string, cutoff time.Time) (bool, error) {
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.ModTime().After(cutoff) {
			return errNewer
		}
		return nil
	})
	if errors.Is(err, errNewer) {
		return true, nil
	}
	return false, err
}
