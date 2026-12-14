package roborev

import "github.com/CorneeldH/lighthouse/internal/fnmatch"

// SensitivePaths is the paths of a `git diff --numstat --no-renames -z` output that match one of
// the globs, in input order, each once. Binary files count as paths. A glob such as `**/x` also
// matches `x` in the root, so the path is tried with and without a leading slash.
func SensitivePaths(numstat string, globs []string) []string {
	var hits []string
	seen := map[string]bool{}
	for _, path := range numstatPaths(numstat) {
		if !seen[path] && matchesAny(globs, path) {
			seen[path] = true
			hits = append(hits, path)
		}
	}
	return hits
}

func matchesAny(globs []string, path string) bool {
	for _, glob := range globs {
		if fnmatch.Match(glob, path) || fnmatch.Match(glob, "/"+path) {
			return true
		}
	}
	return false
}
