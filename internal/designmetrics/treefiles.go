package designmetrics

import (
	"context"
	"slices"
	"strings"
)

// numberedLine is one code line with its 1-based line number in the source file.
type numberedLine struct {
	n    int
	text string
}

// readTreeFiles reads the source text of the files at o.Tree.SHA that lie under o.SearchDirs (an
// empty list or an entry "." is the whole tree) and that keep accepts. A caller that needs the whole
// tree passes Options with SearchDirs nil. A file that is binary, larger than 1 MiB or unreadable
// is skipped, never an error. Paths are read in sorted order. Git.Do has no stdin, so each file is
// read by `git show`, not by one `git cat-file --batch`.
func readTreeFiles(ctx context.Context, o Options, keep func(path string) bool) (map[string]string, error) {
	sizes, err := treeSizes(ctx, o)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(sizes))
	for p, size := range sizes {
		if size <= maxCountableBytes && underSearchDirs(p, o.SearchDirs) && (keep == nil || keep(p)) {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	return showFiles(ctx, o, paths)
}

// showFiles reads each path at o.Tree.SHA; an unreadable or uncountable file is skipped, but a
// cancelled context is an error, never a partial tree.
func showFiles(ctx context.Context, o Options, paths []string) (map[string]string, error) {
	files := make(map[string]string, len(paths))
	for _, p := range paths {
		if content, err := o.Git.Do(ctx, "show", o.Tree.SHA+":"+p); err == nil && isCountable(content) {
			files[p] = content
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return files, nil
}

// underSearchDirs reports whether path lies under one of dirs; no dirs or "." means every path.
func underSearchDirs(path string, dirs []string) bool {
	if len(dirs) == 0 {
		return true
	}
	for _, d := range dirs {
		if d == "." || strings.HasPrefix(path, strings.TrimSuffix(d, "/")+"/") {
			return true
		}
	}
	return false
}

// normalizedLines returns the trimmed code lines of content: blank and comment-only lines are dropped.
func normalizedLines(content string) []string {
	var out []string
	for _, l := range numberedLines(content) {
		out = append(out, l.text)
	}
	return out
}

// numberedLines is normalizedLines with the source line number of each line.
func numberedLines(content string) []numberedLine {
	var out []numberedLine
	for i, l := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(l)
		if trimmed == "" || isCommentLine(trimmed) {
			continue
		}
		out = append(out, numberedLine{n: i + 1, text: trimmed})
	}
	return out
}
