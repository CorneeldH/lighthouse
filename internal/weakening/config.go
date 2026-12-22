package weakening

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

const baselineFile = "complexity-baseline.toml"

// looseningsOf returns the loosened-config findings of the config files in a
// commit.
func looseningsOf(c Commit) ([]Finding, error) {
	var out []Finding
	for _, f := range c.Diff {
		if f.Binary || Excluded(f.Path, c.Manifest) || !IsConfigFile(f.Path) {
			continue
		}
		fd, err := configFinding(c, f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Path, err)
		}
		if fd != nil {
			out = append(out, *fd)
		}
	}
	return out, nil
}

// configFinding returns the loosened-config finding of one config file, or nil.
func configFinding(c Commit, f FileDiff) (*Finding, error) {
	oldText, newText, err := configTexts(c, f)
	if err != nil {
		return nil, err
	}
	if path.Base(f.Path) == baselineFile {
		names, err := baselineLoosenings(oldText, newText)
		if err != nil || len(names) == 0 {
			return nil, err
		}
		return &Finding{Case: "loosened-config", Path: f.Path, Count: len(names), Names: names}, nil
	}
	if n := lintLoosenings(f, oldText, newText); n > 0 {
		return &Finding{Case: "loosened-config", Path: f.Path, Count: n}, nil
	}
	return nil, nil
}

// configTexts reads the old and new content of a file; a created file has no
// old text and a deleted one no new text.
func configTexts(c Commit, f FileDiff) (oldText, newText string, err error) {
	if !f.Created {
		if oldText, err = c.Old(pathBefore(f)); err != nil {
			return "", "", err
		}
	}
	if !f.Deleted {
		if newText, err = c.New(f.Path); err != nil {
			return "", "", err
		}
	}
	return oldText, newText, nil
}

func pathBefore(f FileDiff) string {
	if f.OldPath != "" {
		return f.OldPath
	}
	return f.Path
}

// baselineLoosenings compares the counters of two complexity baselines and
// names each one that rose or vanished, as "<language>.<key> <old>→<new>", or
// with a gone marker instead of the new value. A new key or section is a tightening and does not count.
func baselineLoosenings(oldText, newText string) (names []string, err error) {
	oldB, err := decodeBaseline(oldText)
	if err != nil {
		return nil, fmt.Errorf("old baseline: %w", err)
	}
	newB, err := decodeBaseline(newText)
	if err != nil {
		return nil, fmt.Errorf("new baseline: %w", err)
	}
	for _, language := range sortedKeys(oldB) {
		for _, key := range sortedKeys(oldB[language]) {
			if n := loosening(oldB[language][key], newB[language], key); n != "" {
				names = append(names, fmt.Sprintf("%s.%s %s", language, key, n))
			}
		}
	}
	return names, nil
}

func decodeBaseline(text string) (map[string]map[string]any, error) {
	b := map[string]map[string]any{}
	if _, err := toml.Decode(text, &b); err != nil {
		return nil, err
	}
	return b, nil
}

// loosening returns "<old>→<new>" or "<old>→weg" when the counter rose or
// vanished, else "".
func loosening(old any, section map[string]any, key string) string {
	oldN, ok := old.(int64)
	if !ok {
		return ""
	}
	cur, present := section[key]
	if !present {
		return fmt.Sprintf("%d→weg", oldN)
	}
	if newN, ok := cur.(int64); ok && newN > oldN {
		return fmt.Sprintf("%d→%d", oldN, newN)
	}
	return ""
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

var (
	loosenWord = regexp.MustCompile(`(?i)disable|exclude|ignore`)
	headerRe   = regexp.MustCompile(`^\s*\[\[?([A-Za-z0-9_.*:\-]+)\]\]?\s*$`)
	lintTools  = map[string]bool{"ruff": true, "mypy": true, "pylint": true, "flake8": true}
)

// lintLoosenings counts, for one lint config file, the removed lines and the
// added lines with disable, exclude or ignore. In pyproject.toml and setup.cfg
// only lines inside a ruff, mypy, pylint or flake8 section count; a removed
// line takes its section from the old text, an added one from the new text.
func lintLoosenings(f FileDiff, oldText, newText string) (n int) {
	sectioned := path.Base(f.Path) == "pyproject.toml" || path.Base(f.Path) == "setup.cfg"
	oldLines, newLines := strings.Split(oldText, "\n"), strings.Split(newText, "\n")
	for i, l := range f.Removed {
		if strings.TrimSpace(l) != "" && (!sectioned || inLintSection(oldLines, f.RemovedAt[i])) {
			n++
		}
	}
	for i, l := range f.Added {
		if loosenWord.MatchString(l) && (!sectioned || inLintSection(newLines, f.AddedAt[i])) {
			n++
		}
	}
	return n
}

// inLintSection reports whether the 1-based line sits in a lint tool section:
// the nearest header at or above it.
func inLintSection(lines []string, lineNo int) bool {
	for i := min(lineNo, len(lines)) - 1; i >= 0; i-- {
		if m := headerRe.FindStringSubmatch(lines[i]); m != nil {
			return isLintSection("[" + m[1] + "]")
		}
	}
	return false
}

// isLintSection reports whether a section header names ruff, mypy, pylint or
// flake8, with or without a tool. prefix or a sub-section (mypy-foo.*).
func isLintSection(header string) bool {
	name := strings.ToLower(strings.Trim(strings.TrimSpace(header), "[]"))
	name = strings.TrimPrefix(name, "tool.")
	tool, _, _ := strings.Cut(name, ".")
	tool, _, _ = strings.Cut(tool, "-")
	return lintTools[tool]
}
