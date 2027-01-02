// Package policy resolves a policy source (a git repository plus a path in it)
// pinned to a commit ref.
package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"path/filepath"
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
// "<url-or-absolute-dir>[#path]".
func ParseSource(s string) (Source, error) {
	if s == "" {
		return Source{}, fmt.Errorf("policy source is empty")
	}
	var src Source
	var err error
	if rest, ok := strings.CutPrefix(s, "github:"); ok {
		src, err = parseGithub(rest)
	} else {
		src, err = parseLocal(s)
	}
	if err != nil {
		return Source{}, fmt.Errorf("policy source %q: %w", s, err)
	}
	if src.Path, err = cleanPath(src.Path); err != nil {
		return Source{}, fmt.Errorf("policy source %q: %w", s, err)
	}
	return src, nil
}

func parseGithub(rest string) (Source, error) {
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return Source{}, fmt.Errorf("want github:owner/repo[/path]")
	}
	src := Source{URL: "https://github.com/" + parts[0] + "/" + parts[1] + ".git"}
	if len(parts) == 3 {
		src.Path = parts[2]
	}
	return src, nil
}

func parseLocal(s string) (Source, error) {
	url, p, _ := strings.Cut(s, "#")
	if dir, ok := strings.CutPrefix(url, "file://"); ok {
		if !filepath.IsAbs(dir) {
			return Source{}, fmt.Errorf("a file:// source needs an absolute path")
		}
		url = dir
	}
	if err := checkRepo(url); err != nil {
		return Source{}, err
	}
	return Source{URL: url, Path: p}, nil
}

// checkRepo accepts a URL ("scheme://..."), an scp-like "host:path" or an absolute local
// path. It refuses what git would read as an option or a transport helper ("<helper>::"),
// and a relative path: git resolves that against a directory the caller does not see.
func checkRepo(url string) error {
	switch {
	case url == "":
		return fmt.Errorf("no repository")
	case strings.HasPrefix(url, "-"):
		return fmt.Errorf("repository must not start with '-'")
	case strings.Contains(url, "::"):
		return fmt.Errorf("transport helpers (<helper>::) are not supported")
	case strings.Contains(url, "://"), filepath.IsAbs(url), isSCPLike(url):
		return nil
	}
	return fmt.Errorf("a local repository needs an absolute path")
}

// isSCPLike reports git's "[user@]host:path" form: a colon before any slash.
func isSCPLike(url string) bool {
	colon := strings.Index(url, ":")
	slash := strings.Index(url, "/")
	return colon > 0 && (slash < 0 || colon < slash)
}

// cleanPath normalises p and rejects a path that leaves the repository.
func cleanPath(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	clean := path.Clean(p)
	if path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("path must stay inside the repository")
	}
	if clean == "." {
		return "", nil
	}
	return clean, nil
}

// Key names the cache entry of this source at ref: "<ref>-<hash8>".
func (s Source) Key(ref string) string {
	sum := sha256.Sum256([]byte(s.URL + "#" + s.Path))
	return ref + "-" + hex.EncodeToString(sum[:])[:8]
}
