// Package policy resolves a policy source (a git repository plus a path in it)
// pinned to a commit ref.
package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"strings"
)

// Source is a git repository URL (or local path) and a directory inside it.
type Source struct {
	URL  string
	Path string
}

var refRe = regexp.MustCompile(`^[0-9a-f]{40}$`)

// ValidRef reports whether ref is a full commit id: 40 lowercase hex digits.
func ValidRef(ref string) bool { return refRe.MatchString(ref) }

// ParseSource parses "github:owner/repo[/path]", "file:///dir[#path]" or
// "<url-or-dir>[#path]".
func ParseSource(s string) (Source, error) {
	if s == "" {
		return Source{}, fmt.Errorf("policy source is empty")
	}
	var src Source
	if rest, ok := strings.CutPrefix(s, "github:"); ok {
		parts := strings.SplitN(rest, "/", 3)
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			return Source{}, fmt.Errorf("policy source %q: want github:owner/repo[/path]", s)
		}
		src.URL = "https://github.com/" + parts[0] + "/" + parts[1] + ".git"
		if len(parts) == 3 {
			src.Path = parts[2]
		}
	} else {
		url, p, _ := strings.Cut(s, "#")
		url = strings.TrimPrefix(url, "file://")
		if url == "" {
			return Source{}, fmt.Errorf("policy source %q: no repository", s)
		}
		src.URL, src.Path = url, p
	}
	if src.Path != "" {
		clean := path.Clean(src.Path)
		if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
			return Source{}, fmt.Errorf("policy source %q: path must stay inside the repository", s)
		}
		if clean == "." {
			clean = ""
		}
		src.Path = clean
	}
	return src, nil
}

// Key names the cache entry of this source at ref: "<ref>-<hash8>".
func (s Source) Key(ref string) string {
	sum := sha256.Sum256([]byte(s.URL + "#" + s.Path))
	return ref + "-" + hex.EncodeToString(sum[:])[:8]
}
