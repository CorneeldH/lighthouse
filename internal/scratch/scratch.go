// Package scratch holds the scratchpad directory of Claude Code sessions outside the repository,
// and tells whether that directory lives on tmpfs (RAM, lost at reboot).
package scratch

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Dir is the scratchpad directory: $XDG_CACHE_HOME/lighthouse/scratch, else
// $HOME/.cache/lighthouse/scratch. Like cacheRoot, only an absolute XDG_CACHE_HOME counts.
func Dir(getenv func(string) string) (string, error) {
	if x := getenv("XDG_CACHE_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "lighthouse", "scratch"), nil
	}
	if h := getenv("HOME"); h != "" {
		return filepath.Join(h, ".cache", "lighthouse", "scratch"), nil
	}
	return "", errors.New("no scratch directory: set XDG_CACHE_HOME (an absolute path) or HOME")
}

// OnTmpfs reports whether path lies on a tmpfs mount. mounts is a /proc/self/mountinfo stream.
// The path is resolved through symlinks from its deepest existing ancestor, so a directory
// that does not exist yet is judged by the place it will be created in. The longest mount
// point that is a path prefix (on a path boundary) decides.
func OnTmpfs(path string, mounts io.Reader) (bool, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	existing := abs
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return false, fmt.Errorf("no existing ancestor of %s", abs)
		}
		existing = parent
	}
	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return false, err
	}

	fstype, bestLen := "", -1
	sc := bufio.NewScanner(mounts)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		sep := -1
		for i, f := range fields {
			if f == "-" {
				sep = i
				break
			}
		}
		if len(fields) < 5 || sep < 0 || sep+1 >= len(fields) {
			return false, fmt.Errorf("malformed mountinfo line: %q", sc.Text())
		}
		mp, err := unescapeMountinfo(fields[4])
		if err != nil {
			return false, err
		}
		if within(resolved, mp) && len(mp) > bestLen {
			fstype, bestLen = fields[sep+1], len(mp)
		}
	}
	if err := sc.Err(); err != nil {
		return false, err
	}
	return fstype == "tmpfs", nil
}

// within reports whether path equals mount or lies below it on a path boundary.
func within(path, mount string) bool {
	if mount == "/" {
		return strings.HasPrefix(path, "/")
	}
	return path == mount || strings.HasPrefix(path, mount+"/")
}

// unescapeMountinfo undoes the octal escapes (\040 for a space, \011 for a tab, \134 for a
// backslash) that the kernel uses in mountinfo paths.
func unescapeMountinfo(s string) (string, error) {
	if !strings.Contains(s, `\`) {
		return s, nil
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		if i+3 >= len(s) {
			return "", fmt.Errorf("bad escape in mountinfo path %q", s)
		}
		v, err := strconv.ParseUint(s[i+1:i+4], 8, 8)
		if err != nil {
			return "", fmt.Errorf("bad escape in mountinfo path %q: %w", s, err)
		}
		b.WriteByte(byte(v))
		i += 3
	}
	return b.String(), nil
}
