package kpi

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// DefaultTranscriptDir is the transcript directory of the current checkout:
// ~/.claude/projects/<root> with every character of the root outside [A-Za-z0-9] as "-".
func DefaultTranscriptDir() (string, error) { return defaultTranscriptDir() }

// TranscriptDirOf is the transcript directory of the checkout at root, independent of the cwd:
// for a caller that runs outside the repo, such as a scheduled job.
func TranscriptDirOf(root string) (string, error) { return transcriptDirOf(root) }

// TranscriptDirsWithPrefix lists the directories in ~/.claude/projects whose name starts with
// the encoded form (as DefaultTranscriptDir encodes a root) of one of the absolute paths in
// prefixes; sorted, without duplicates. An empty prefix matches nothing, and a machine without
// ~/.claude/projects has no directories.
func TranscriptDirsWithPrefix(prefixes []string) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	projects := filepath.Join(home, ".claude", "projects")
	entries, err := os.ReadDir(projects)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	encoded := encodePrefixes(prefixes)
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && hasAnyPrefix(e.Name(), encoded) {
			dirs = append(dirs, filepath.Join(projects, e.Name()))
		}
	}
	slices.Sort(dirs)
	return slices.Compact(dirs), nil
}

// encodePrefixes encodes each non-empty path as a project directory name.
func encodePrefixes(paths []string) []string {
	var out []string
	for _, p := range paths {
		if p != "" {
			out = append(out, nonAlnum.ReplaceAllString(p, "-"))
		}
	}
	return out
}

func hasAnyPrefix(name string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(name, p) })
}
