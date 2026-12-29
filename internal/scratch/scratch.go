// Package scratch keeps the scratchpads of Claude Code sessions on disk: it holds their directory,
// tells whether a directory lives on tmpfs (RAM, lost at reboot), and removes what ended sessions left.
package scratch

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Dir is the scratchpad directory: $XDG_CACHE_HOME/lighthouse/scratch, else
// $HOME/.cache/lighthouse/scratch. Like cacheRoot, only an absolute XDG_CACHE_HOME counts.
func Dir(getenv func(string) string) (string, error) {
	if x := getenv("XDG_CACHE_HOME"); filepath.IsAbs(x) {
		return filepath.Join(x, "lighthouse", "scratch"), nil
	}
	if h := getenv("HOME"); filepath.IsAbs(h) {
		return filepath.Join(h, ".cache", "lighthouse", "scratch"), nil
	}
	return "", errors.New("no scratch directory: set XDG_CACHE_HOME (an absolute path) or HOME (an absolute path)")
}

// OnTmpfs reports whether path lies on a tmpfs mount. mounts is a /proc/self/mountinfo stream.
// The path is resolved through symlinks from its deepest existing ancestor, so a directory
// that does not exist yet is judged by the place it will be created in. The longest mount
// point that is a path prefix (on a path boundary) decides.
func OnTmpfs(path string, mounts io.Reader) (bool, error) {
	resolved, err := resolveExisting(path)
	if err != nil {
		return false, err
	}
	fstype, err := mountFstype(resolved, mounts)
	if err != nil {
		return false, err
	}
	return fstype == "tmpfs", nil
}

// resolveExisting makes path absolute and resolves symlinks in its deepest existing ancestor.
func resolveExisting(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	existing, err := deepestExisting(abs)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(existing)
}

// deepestExisting walks up from abs until it reaches a path that exists.
func deepestExisting(abs string) (string, error) {
	for p := abs; ; {
		if _, err := os.Lstat(p); err == nil {
			return p, nil
		}
		parent := filepath.Dir(p)
		if parent == p {
			return "", fmt.Errorf("no existing ancestor of %s", abs)
		}
		p = parent
	}
}

// mountFstype returns the fstype of the longest mount point that is a path prefix of resolved.
// On a tie the later line wins. An empty string means no mount point matched.
func mountFstype(resolved string, mounts io.Reader) (string, error) {
	fstype, bestLen := "", -1
	sc := bufio.NewScanner(mounts)
	for sc.Scan() {
		mp, fs, err := parseMountLine(sc.Text())
		if err != nil {
			return "", err
		}
		if within(resolved, mp) && len(mp) >= bestLen {
			fstype, bestLen = fs, len(mp)
		}
	}
	if err := sc.Err(); err != nil {
		return "", err
	}
	return fstype, nil
}

// parseMountLine returns the mount point (field 5) and the fstype (the field after " - ") of
// one mountinfo line.
func parseMountLine(line string) (mountpoint, fstype string, err error) {
	fields := strings.Fields(line)
	sep := slices.Index(fields, "-")
	if len(fields) < 5 || sep < 0 || sep+1 >= len(fields) {
		return "", "", fmt.Errorf("malformed mountinfo line: %q", line)
	}
	mp, err := unescapeMountinfo(fields[4])
	if err != nil {
		return "", "", err
	}
	return mp, fields[sep+1], nil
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
