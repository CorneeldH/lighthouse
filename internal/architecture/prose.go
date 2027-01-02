package architecture

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/mdlinks"
)

const noTestYet = "(no test yet)"

// areaHeadingKeys are the headings of an area doc, in order.
var areaHeadingKeys = []string{
	"arch_what_it_does", "arch_main_flows", "arch_invariants",
	"arch_start_reading", "arch_rejected", "arch_pitfalls",
}

var (
	codeSpanRe = regexp.MustCompile("`([^`]+)`")
	repoPathRe = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]*)+$`)
	testNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// checkProse reports the findings about the prose of the docs: headings, invariants, repo paths
// and links. A part doc gets no heading check, but its invariants, paths and links are checked. The error is a headings.toml that does not load or lacks a key.
func checkProse(r *Repo, system *Doc, areas, parts []*Doc, add func(path string, line int, msg string)) (notes []string, err error) {
	table, err := config.LoadHeadingsFile(filepath.Join(r.Root, ".lighthouse", "headings.toml"))
	if err != nil {
		return nil, err
	}
	variants := make([][]string, len(areaHeadingKeys))
	for i, k := range areaHeadingKeys {
		if variants[i], err = table.Variants(k); err != nil {
			return nil, err
		}
	}
	segs := map[string]bool{}
	for _, t := range r.Tracked {
		segs[strings.SplitN(t, "/", 2)[0]] = true
	}
	docs := append(append([]*Doc(nil), areas...), parts...)
	if system != nil {
		docs = append([]*Doc{system}, docs...)
	}
	for _, d := range areas {
		checkHeadingOrder(d, variants, add)
	}
	notes = checkAllInvariants(r, docs, system, variants[2], add)
	for _, d := range docs {
		checkRepoPaths(r, d, variants[2], segs, add)
		if err := checkDeadLinks(r, d, add); err != nil {
			return nil, err
		}
	}
	return notes, nil
}

func names(variants []string) string { return strings.Join(variants, " / ") }

func matchesAny(variants []string, text string) bool {
	for _, v := range variants {
		if strings.EqualFold(text, strings.TrimSpace(v)) {
			return true
		}
	}
	return false
}

// checkHeadingOrder wants exactly the "## " headings of areaHeadingKeys, in that order.
func checkHeadingOrder(d *Doc, variants [][]string, add func(string, int, string)) {
	got := d.Headings()
	for i, v := range variants {
		if i >= len(got) {
			add(d.Path, len(d.Lines), fmt.Sprintf("heading ## %s missing", names(v)))
			return
		}
		if !matchesAny(v, got[i].Text) {
			add(d.Path, got[i].Line, fmt.Sprintf("heading ## %s where ## %s is expected", got[i].Text, names(v)))
			return
		}
	}
	if len(got) > len(variants) {
		add(d.Path, got[len(variants)].Line, fmt.Sprintf("extra heading ## %s", got[len(variants)].Text))
	}
}

// testRef splits a code span into a test file and an optional test name; ok is false when the
// span is no test reference.
func testRef(span string) (file, name string, ok bool) {
	file, name, hasName := strings.Cut(span, ":")
	if file == "" || strings.Contains(name, ":") || (hasName && !testNameRe.MatchString(name)) {
		return "", "", false
	}
	base := path.Base(file)
	for _, suf := range []string{"_test.go", "_test.py", ".test.js", ".test.mjs", ".test.ts", ".test.tsx"} {
		if strings.HasSuffix(base, suf) {
			return file, name, true
		}
	}
	if strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py") {
		return file, name, true
	}
	return "", "", false
}

func (r *Repo) isTracked(p string) bool {
	i := sort.SearchStrings(r.Tracked, p)
	return i < len(r.Tracked) && r.Tracked[i] == p
}

// checkInvariants checks each bullet of the invariants section and returns how many carry
// (no test yet).
func checkInvariants(r *Repo, d *Doc, variants []string, add func(string, int, string)) int {
	from, to, ok := d.Section(variants)
	if !ok {
		return 0
	}
	noTest := 0
	for _, b := range d.Bullets(from, to) {
		if strings.Contains(b.Text, noTestYet) {
			noTest++
			continue
		}
		found := false
		for _, m := range codeSpanRe.FindAllStringSubmatch(b.Text, -1) {
			file, name, ok := testRef(m[1])
			if !ok {
				continue
			}
			found = true
			checkTestRef(r, d, b.Line, file, name, add)
		}
		if !found {
			add(d.Path, b.Line, "invariant has no test reference: add `<test file>:<name>` or "+noTestYet)
		}
	}
	return noTest
}

func checkTestRef(r *Repo, d *Doc, line int, file, name string, add func(string, int, string)) {
	if !r.isTracked(file) {
		add(d.Path, line, fmt.Sprintf("test file %s is not tracked", file))
		return
	}
	if name == "" {
		return
	}
	var re *regexp.Regexp
	switch {
	case strings.HasSuffix(file, ".go"):
		re = regexp.MustCompile(`(?m)^func ` + name + `\(`)
	case strings.HasSuffix(file, ".py"):
		re = regexp.MustCompile(`(?m)^\s*def ` + name + `\(`)
	default:
		add(d.Path, line, fmt.Sprintf("test names are checked in Go and Python only: %s:%s", file, name))
		return
	}
	b, err := os.ReadFile(filepath.Join(r.Root, filepath.FromSlash(file)))
	if err != nil || !re.Match(b) {
		add(d.Path, line, fmt.Sprintf("test %s not found in %s", name, file))
	}
}

// checkRepoPaths wants every code span in the prose that looks like a repo path to exist.
func checkRepoPaths(r *Repo, d *Doc, invVariants []string, segs map[string]bool, add func(string, int, string)) {
	fromInv, toInv, hasInv := d.Section(invVariants)
	d.ProseLines(func(n int, text string) {
		inInv := hasInv && n >= fromInv && n <= toInv
		for _, m := range codeSpanRe.FindAllStringSubmatch(text, -1) {
			span := m[1]
			if !repoPathRe.MatchString(span) || !segs[strings.SplitN(span, "/", 2)[0]] {
				continue
			}
			if inInv {
				if _, _, ok := testRef(span); ok {
					continue
				}
			}
			if !r.HasPath(span) {
				add(d.Path, n, fmt.Sprintf("path %s does not exist", span))
			}
		}
	})
}

func checkDeadLinks(r *Repo, d *Doc, add func(string, int, string)) error {
	problems, err := mdlinks.FindProblems(filepath.Join(r.Root, filepath.FromSlash(d.Path)), r.Root)
	if err != nil {
		return err
	}
	for _, p := range problems {
		if p.Kind != "dead" {
			continue
		}
		line, inBlock := 1, false
		for i, l := range d.Lines {
			if !strings.Contains(l, "("+p.Target) {
				continue
			}
			if n := i + 1; d.BlockBegin != 0 && n >= d.BlockBegin && n <= d.BlockEnd {
				inBlock = true
				continue
			}
			line, inBlock = i+1, false
			break
		}
		if inBlock {
			continue // the block is checked as a whole: it is out of date, or the entry behind it is reported
		}
		add(d.Path, line, fmt.Sprintf("dead link %s", p.Target))
	}
	return nil
}

// checkAllInvariants checks the invariants of every doc but the system doc and returns the
// (no test yet) notes.
func checkAllInvariants(r *Repo, docs []*Doc, system *Doc, variants []string, add func(string, int, string)) (notes []string) {
	for _, d := range docs {
		if d == system {
			continue
		}
		if n := checkInvariants(r, d, variants, add); n > 0 {
			notes = append(notes, fmt.Sprintf("%s: %d invariant(s) marked %s", d.Path, n, noTestYet))
		}
	}
	return notes
}
