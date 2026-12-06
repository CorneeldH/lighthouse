// Package dirglob globs below a literal base directory. Unlike filepath.Glob, the
// base is never read as a pattern, so a base containing `*`, `?` or `[` (a hostile
// TMPDIR) cannot change what matches.
package dirglob

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Glob returns the files below base that match pattern, sorted, as paths under base.
// base is a literal path, never a pattern. pattern is relative, uses "/" as separator
// and matches per segment. Like filepath.Glob, a missing, unreadable or non-directory
// base gives nil, nil, and only a malformed pattern gives an error
// (filepath.ErrBadPattern).
func Glob(base, pattern string) ([]string, error) {
	matches, err := fs.Glob(os.DirFS(base), pattern)
	if err != nil {
		if errors.Is(err, path.ErrBadPattern) {
			return nil, filepath.ErrBadPattern
		}
		return nil, err
	}
	if len(matches) == 0 {
		return nil, nil
	}
	out := make([]string, len(matches))
	for i, m := range matches {
		out[i] = filepath.Join(base, filepath.FromSlash(m))
	}
	sort.Strings(out)
	return out, nil
}

// QuoteMeta backslash-escapes `*`, `?`, `[` and `\` in a file or directory name that
// becomes a segment of a Glob pattern. path.Match reads `\` as an escape on every
// operating system, so this behaves the same everywhere.
func QuoteMeta(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch r {
		case '*', '?', '[', '\\':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
