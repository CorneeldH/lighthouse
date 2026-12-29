package scratch

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Liveness says whether a Claude Code session still runs.
// The zero value is Unknown, so a missing answer never leads to a removal.
type Liveness int

const (
	// Unknown: no answer; its directories are kept.
	Unknown Liveness = iota
	// Dead: the session is gone; its directories may be removed once they are old enough.
	Dead
	// Alive: the session runs; its directories are kept.
	Alive
)

// LiveFunc tells whether a session still runs.
type LiveFunc func(Session) Liveness

// Clean deletes the directories of every session under root that live calls Dead and that had no
// change in the last maxAge before now. All directories of a session count together. The known
// session ids (see TranscriptIDs) find scratchpads that have no project directory. It does not
// follow or delete symlinks, and it touches nothing outside root. When one session fails, the
// others still get cleaned and the errors are joined. A missing or symlinked root is a no-op.
func Clean(root string, maxAge time.Duration, now time.Time, known []string, live LiveFunc) ([]string, error) {
	ok, err := realDir(root)
	if err != nil || !ok {
		return nil, err
	}
	all, err := sessions(root, known)
	cutoff := now.Add(-maxAge)
	var removed []string
	errs := []error{err}
	for _, s := range all {
		gone, err := removeIfOld(root, s, cutoff, live)
		removed = append(removed, gone...)
		if err != nil {
			errs = append(errs, err)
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

// removeIfOld removes the directories of s when nothing in them is newer than cutoff and live
// reports s Dead, and returns the ones it removed. The age check comes first: liveness reads all
// of /proc, so it is only asked for a session that is old enough. It stops at the first failed
// removal, so the project directory stays as long as the scratchpad does (Session.Dirs).
func removeIfOld(root string, s Session, cutoff time.Time, live LiveFunc) ([]string, error) {
	for _, dir := range s.Dirs {
		if !insideRoot(root, dir) {
			return nil, nil
		}
		if fresh, err := hasNewer(dir, cutoff); err != nil || fresh {
			return nil, err
		}
	}
	if live(s) != Dead {
		return nil, nil
	}
	var removed []string
	for _, dir := range s.Dirs {
		if err := removeTree(dir); err != nil {
			return removed, err
		}
		removed = append(removed, dir)
	}
	return removed, nil
}

// removeTree removes dir. Directories inside it that are read-only (a Go module cache has them) or
// unreadable are opened up when the first attempt fails.
func removeTree(dir string) error {
	if os.RemoveAll(dir) == nil {
		return nil
	}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if d != nil && d.IsDir() && err == nil {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
	return os.RemoveAll(dir)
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
// stops at the first one and does not follow symlinks. A directory that cannot be read counts with
// its own mtime: removeTree makes it readable.
func hasNewer(dir string, cutoff time.Time) (bool, error) {
	err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if d != nil && errors.Is(err, fs.ErrPermission) {
			return fs.SkipDir
		}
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
