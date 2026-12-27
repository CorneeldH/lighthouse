package weakening

import (
	"regexp"
	"strings"
)

// Finding is one weakening case in one file of a commit.
type Finding struct {
	Case, Path string
	Count      int
	Names      []string // test names, only for deleted-test
	Subject    string   // only for fix-without-test
}

// Analyse returns the weakening findings of a commit: per file, per case in
// the order deleted-test, added-skip, inline-suppress, followed by the
// loosened-config findings and fix-without-test.
func Analyse(c Commit) ([]Finding, error) {
	addedNames := addedTestNames(c)
	removed := removedLines(c)
	var out []Finding
	for _, f := range c.Diff {
		if f.Binary || Excluded(f.Path, c.Manifest) {
			continue
		}
		if IsTestFile(f.Path) {
			if fd := deletedTests(f, addedNames); fd != nil {
				out = append(out, *fd)
			}
			out = appendCount(out, "added-skip", f.Path, skipFor(f.Path), f.Added, removed)
		}
		if IsCodeFile(f.Path) {
			out = appendCount(out, "inline-suppress", f.Path, suppressMarker, f.Added, removed)
		}
	}
	cfg, err := looseningsOf(c)
	if err != nil {
		return nil, err
	}
	out = append(out, cfg...)
	if fd := fixWithoutTest(c); fd != nil {
		out = append(out, *fd)
	}
	return out, nil
}

// fixSubject matches the subject of a conventional fix commit.
var fixSubject = regexp.MustCompile(`^fix(\([^)]*\))?!?:`)

// fixWithoutTest returns the fix-without-test finding of a commit, or nil: a
// fix commit that touches no test file and nothing under testdata/. Manifest
// paths do not count; when none remains the commit logs nothing.
func fixWithoutTest(c Commit) *Finding {
	if !fixSubject.MatchString(c.Subject) {
		return nil
	}
	left := 0
	for _, f := range c.Diff {
		if IsTestFile(f.Path) || underTestdata(f.Path) {
			return nil
		}
		if !c.Manifest[f.Path] {
			left++
		}
	}
	if left == 0 {
		return nil
	}
	return &Finding{Case: "fix-without-test", Subject: c.Subject}
}

// removedLines counts the trimmed removed lines of the files that are not excluded; each added
// line that moved consumes one of them. Excluded files (testdata, manifest) do not take part, or
// a line removed or added there could excuse a real one.
func removedLines(c Commit) map[string]int {
	counts := map[string]int{}
	for _, f := range c.Diff {
		if f.Binary || Excluded(f.Path, c.Manifest) {
			continue
		}
		for _, l := range f.Removed {
			counts[strings.TrimSpace(l)]++
		}
	}
	return counts
}

// addedTestNames collects the test names declared on added lines of the files that are not
// excluded.
func addedTestNames(c Commit) map[string]bool {
	names := map[string]bool{}
	for _, f := range c.Diff {
		if f.Binary || Excluded(f.Path, c.Manifest) {
			continue
		}
		for _, n := range declNames(f.Path, f.Added) {
			names[n] = true
		}
	}
	return names
}

// declNames returns the test names the lines declare, in order.
func declNames(p string, lines []string) []string {
	re := declFor(p)
	if re == nil {
		return nil
	}
	var names []string
	for _, l := range lines {
		if m := re.FindStringSubmatch(l); m != nil {
			names = append(names, m[1])
		}
	}
	return names
}

// deletedTests returns the deleted-test finding of a file, or nil.
func deletedTests(f FileDiff, addedNames map[string]bool) *Finding {
	var gone []string
	for _, n := range declNames(f.Path, f.Removed) {
		if !addedNames[n] {
			gone = append(gone, n)
		}
	}
	if len(gone) == 0 {
		return nil
	}
	return &Finding{Case: "deleted-test", Path: f.Path, Count: len(gone), Names: gone}
}

// appendCount adds a finding for the added lines that match re and do not
// reappear as a removed line (a moved line); a removed line excuses one.
func appendCount(out []Finding, name, p string, re *regexp.Regexp, added []string, removed map[string]int) []Finding {
	if re == nil {
		return out
	}
	n := 0
	for _, l := range added {
		if !re.MatchString(l) {
			continue
		}
		if key := strings.TrimSpace(l); removed[key] > 0 {
			removed[key]--
			continue
		}
		n++
	}
	if n == 0 {
		return out
	}
	return append(out, Finding{Case: name, Path: p, Count: n})
}
