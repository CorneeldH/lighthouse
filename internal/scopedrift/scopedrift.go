// Package scopedrift classifies the files of a diff that fall outside what the
// plan and the spec name, the raw material of the scope.* scores.
package scopedrift

import (
	"path"
	"regexp"
	"sort"
	"strings"
)

// Options tunes Outside.
type Options struct {
	// IsGenerated reports a file that a generator writes; it counts as inside.
	IsGenerated func(path string) bool
}

var pathExtensions = []string{".go", ".md", ".sql", ".toml", ".yml", ".yaml", ".json", ".ts", ".tsx", ".py", ".sh", ".mjs"}

// byproducts are the directories every change writes along: the changelog
// fragment, the area docs and the installed copy of the pack that
// `lighthouse init --upgrade` refreshes (.claude, .agents, .lighthouse).
var byproducts = []string{"changelog.d/", "docs/architecture/", ".claude/", ".agents/", ".lighthouse/"}

var (
	lineSuffix = regexp.MustCompile(`(:\d+(-\d+)?)+$`)
	tokenSplit = regexp.MustCompile("[\\s`]+")
)

const trimChars = "\"'()[]<>,;!?*"

// PlanPaths returns the file paths the texts name literally, normalised and
// sorted. A token ending in a slash stays as a directory prefix.
func PlanPaths(texts ...string) []string {
	seen := map[string]bool{}
	for _, text := range texts {
		for _, tok := range tokenSplit.Split(text, -1) {
			if p, ok := normalise(tok); ok {
				seen[p] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func normalise(tok string) (string, bool) {
	tok = strings.Trim(tok, trimChars)
	tok = strings.TrimRight(tok, ".:")
	tok = lineSuffix.ReplaceAllString(tok, "")
	tok = strings.ReplaceAll(tok, "\\", "/")
	for strings.HasPrefix(tok, "./") {
		tok = tok[2:]
	}
	if tok == "" || strings.Contains(tok, "://") || !looksLikePath(tok) {
		return "", false
	}
	return tok, true
}

func looksLikePath(tok string) bool {
	if strings.Contains(tok, "/") {
		return true
	}
	return hasKnownExt(tok)
}

func hasKnownExt(name string) bool {
	for _, ext := range pathExtensions {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

// Outside returns the diff files that fall outside the plan, sorted: not named,
// not under a named directory prefix, not the direct test of a named file, not
// generated, and not a byproduct.
func Outside(diff []string, named []string, o Options) []string {
	names := map[string]bool{}
	for _, n := range named {
		names[n] = true
	}
	var out []string
	for _, f := range diff {
		if !inside(f, named, names, o) {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out
}

func inside(f string, named []string, names map[string]bool, o Options) bool {
	if isByproduct(f) || names[f] {
		return true
	}
	if o.IsGenerated != nil && o.IsGenerated(f) {
		return true
	}
	return underPrefix(f, named) || isNamedTest(f, names)
}

func isByproduct(f string) bool {
	for _, p := range byproducts {
		if strings.HasPrefix(f, p) {
			return true
		}
	}
	return false
}

func underPrefix(f string, named []string) bool {
	for _, n := range named {
		if strings.HasSuffix(n, "/") && strings.HasPrefix(f, n) {
			return true
		}
	}
	return false
}

// isNamedTest reports whether f is the direct test file of a named file:
// x.go -> x_test.go, x.py -> test_x.py, x.ts -> x.test.ts.
func isNamedTest(f string, names map[string]bool) bool {
	dir, base := path.Split(f)
	for _, src := range testSources(base) {
		if names[dir+src] {
			return true
		}
	}
	return false
}

func testSources(base string) []string {
	var out []string
	if s, ok := strings.CutSuffix(base, "_test.go"); ok {
		out = append(out, s+".go")
	}
	if s, ok := strings.CutPrefix(base, "test_"); ok && strings.HasSuffix(s, ".py") {
		out = append(out, s)
	}
	for _, ext := range []string{".ts", ".tsx"} {
		if s, ok := strings.CutSuffix(base, ".test"+ext); ok {
			out = append(out, s+ext)
		}
	}
	return out
}
