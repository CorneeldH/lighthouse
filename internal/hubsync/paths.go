package hubsync

import (
	"path/filepath"
	"strings"
)

// RelPath returns p relative to the first root that contains it (p equal to that root yields ""),
// or "" when p is empty or lies
// under none of them. No absolute path leaves the machine.
func RelPath(p string, roots ...string) string {
	if p == "" {
		return ""
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		rel, err := filepath.Rel(root, p)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		if rel == "." {
			return ""
		}
		return rel
	}
	return ""
}

// ScrubHome replaces every occurrence of home in line by "~", where home ends at a path boundary
// (not inside a longer name such as /home/user for home /home/u). A trailing slash on home is
// ignored; an empty home or "/" changes nothing.
func ScrubHome(line, home string) string {
	home = strings.TrimRight(home, "/")
	if home == "" {
		return line
	}
	var b strings.Builder
	for {
		i := strings.Index(line, home)
		if i < 0 {
			break
		}
		end := i + len(home)
		b.WriteString(line[:i])
		if end < len(line) && isNameByte(line[end]) {
			b.WriteString(home)
		} else {
			b.WriteString("~")
		}
		line = line[end:]
	}
	b.WriteString(line)
	return b.String()
}

func isNameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}
