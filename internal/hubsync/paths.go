package hubsync

import (
	"path/filepath"
	"strings"
)

// RelPath returns p relative to the first root that contains it, or "" when p is empty or lies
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
		return rel
	}
	return ""
}

// ScrubHome replaces every occurrence of home in line by "~"; an empty home or "/" changes nothing.
func ScrubHome(line, home string) string {
	if home == "" || home == "/" {
		return line
	}
	return strings.ReplaceAll(line, home, "~")
}
