package designmetrics

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// maxCountableBytes is the size above which a file counts as no source text.
	maxCountableBytes = 1 << 20
	// maxPairFiles is the file count above which a commit makes no pairs.
	maxPairFiles = 30
	// minCoupling is the lowest shared/min(freq) a pair needs.
	minCoupling = 0.5
	// hotspotTop is the number of hotspots and pairs in the headline and the detail.
	hotspotTop = 10
)

var commentPrefixes = []string{"//", "#", "--", ";", "/*", "*", "*/"}

// Hotspots measures files that change often and are deeply indented, and files that change together.
type Hotspots struct{}

type hotspot struct {
	path       string
	freq       int
	complexity int
	score      int
}

type coupledPair struct {
	a, b     string
	shared   int
	coupling float64
}

// Name returns the axis name.
func (Hotspots) Name() string { return hotspotsAxis }

// Measure reads the commits in the window up to o.Tree.SHA. Only files that exist at that commit
// are read; a file that is binary or too large gets complexity 0.
func (Hotspots) Measure(ctx context.Context, o Options) (Result, error) {
	since := o.Now.AddDate(0, 0, -o.Cfg.HotspotWindowDays).UTC().Format(time.RFC3339)
	args := []string{"log", "-z", "--since=" + since, "--no-renames", "--name-only", "--format=%x01%H", o.Tree.SHA}
	if len(o.SearchDirs) > 0 {
		args = append(args, append([]string{"--"}, o.SearchDirs...)...)
	}
	out, err := o.Git.Do(ctx, args...)
	if err != nil {
		return Result{}, err
	}
	sizes, err := treeSizes(ctx, o)
	if err != nil {
		return Result{}, err
	}
	commits := parseCommitFiles(out)
	freq := fileFrequencies(commits, sizes)
	spots, err := scoreHotspots(ctx, o, freq, sizes)
	if err != nil {
		return Result{}, err
	}
	pairs := coupledPairs(commits, freq, o.Cfg.HotspotMinShared)
	return hotspotsResult(spots, pairs), nil
}

// treeSizes maps each file at o.Tree.SHA to its size in bytes.
func treeSizes(ctx context.Context, o Options) (map[string]int, error) {
	out, err := o.Git.Do(ctx, "ls-tree", "-r", "-l", "-z", o.Tree.SHA)
	if err != nil {
		return nil, err
	}
	sizes := make(map[string]int)
	for _, rec := range strings.Split(out, "\x00") {
		meta, path, ok := strings.Cut(rec, "\t")
		if !ok {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) != 4 || fields[1] != "blob" {
			continue // a submodule (commit) or other non-file entry has no text to read
		}
		size, err := strconv.Atoi(fields[3])
		if err != nil {
			size = 0
		}
		sizes[path] = size
	}
	return sizes, nil
}

// parseCommitFiles reads the `git log -z` output: records start with \x01, the hash ends at the
// first NUL and the file names follow, NUL-separated, so any character in a name survives. Git puts
// one newline between the header and the first name; exactly that one is removed.
func parseCommitFiles(out string) [][]string {
	var commits [][]string
	for _, rec := range strings.Split(out, "\x01") {
		_, rest, ok := strings.Cut(rec, "\x00")
		if !ok {
			continue
		}
		rest = strings.TrimPrefix(rest, "\n")
		seen := make(map[string]bool)
		var names []string
		for _, name := range strings.Split(rest, "\x00") {
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
		commits = append(commits, names)
	}
	return commits
}

// fileFrequencies counts the commits per file that exists in the tree.
func fileFrequencies(commits [][]string, sizes map[string]int) map[string]int {
	freq := make(map[string]int)
	for _, names := range commits {
		for _, name := range names {
			if _, ok := sizes[name]; ok {
				freq[name]++
			}
		}
	}
	return freq
}

func scoreHotspots(ctx context.Context, o Options, freq map[string]int, sizes map[string]int) ([]hotspot, error) {
	spots := make([]hotspot, 0, len(freq))
	for path, f := range freq {
		c := 0
		if sizes[path] <= maxCountableBytes {
			// A file that cannot be read keeps complexity 0: a value never fails the measurement.
			if content, err := o.Git.Do(ctx, "show", o.Tree.SHA+":"+path); err == nil && isCountable(content) {
				c = indentComplexity(content)
			}
		}
		spots = append(spots, hotspot{path: path, freq: f, complexity: c, score: f * c})
	}
	sort.Slice(spots, func(i, j int) bool {
		if spots[i].score != spots[j].score {
			return spots[i].score > spots[j].score
		}
		return spots[i].path < spots[j].path
	})
	return spots, nil
}

// coupledPairs lists the pairs that changed together in at least minShared commits and in at
// least half of the commits of the rarer file.
func coupledPairs(commits [][]string, freq map[string]int, minShared int) []coupledPair {
	var pairs []coupledPair
	for key, n := range sharedCounts(commits, freq) {
		coupling := float64(n) / float64(min(freq[key[0]], freq[key[1]]))
		if n >= minShared && coupling >= minCoupling {
			pairs = append(pairs, coupledPair{a: key[0], b: key[1], shared: n, coupling: coupling})
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		p, q := pairs[i], pairs[j]
		if p.shared != q.shared {
			return p.shared > q.shared
		}
		if p.a != q.a {
			return p.a < q.a
		}
		return p.b < q.b
	})
	return pairs
}

// sharedCounts counts, per pair of files in the tree, the commits that changed both. A commit with
// many files makes no pairs.
func sharedCounts(commits [][]string, freq map[string]int) map[[2]string]int {
	shared := make(map[[2]string]int)
	for _, names := range commits {
		if len(names) > maxPairFiles {
			continue
		}
		var kept []string
		for _, n := range names {
			if freq[n] > 0 {
				kept = append(kept, n)
			}
		}
		sort.Strings(kept)
		for i := range kept {
			for _, other := range kept[i+1:] {
				shared[[2]string{kept[i], other}]++
			}
		}
	}
	return shared
}

func hotspotsResult(spots []hotspot, pairs []coupledPair) Result {
	sum := 0
	for _, s := range spots[:min(hotspotTop, len(spots))] {
		sum += s.score
	}
	top, count := float64(sum), float64(len(pairs))
	res := Result{Axis: Hotspots{}.Name(), Status: StatusMeasured, Head: &top, Scores: []Score{
		{Name: "design.hotspots.top10", Value: &top},
		{Name: "design.hotspots.pairs", Value: &count},
	}}
	for _, s := range spots[:min(hotspotTop, len(spots))] {
		res.Detail = append(res.Detail, fmt.Sprintf("%s  %s× gewijzigd · complexiteit %s · score %s", s.path,
			formatNL(float64(s.freq), 0), formatNL(float64(s.complexity), 0), formatNL(float64(s.score), 0)))
	}
	for _, p := range pairs[:min(hotspotTop, len(pairs))] {
		res.Detail = append(res.Detail, fmt.Sprintf("%s + %s  %s× samen · koppeling %s", p.a, p.b,
			formatNL(float64(p.shared), 0), formatNL(p.coupling, 1)))
	}
	return res
}

// isCountable reports whether content is source text: no NUL byte and at most 1 MiB.
func isCountable(content string) bool {
	return len(content) <= maxCountableBytes && !strings.Contains(content, "\x00")
}

// indentComplexity sums the indentation levels of the code lines. A tab is one level; spaces are
// divided by the smallest non-zero space indent of the file. Blank and comment-only lines do not count.
func indentComplexity(content string) int {
	lines := codeLines(content)
	unit := 0
	for _, l := range lines {
		if _, sp := leadingIndent(l); sp > 0 && (unit == 0 || sp < unit) {
			unit = sp
		}
	}
	total := 0
	for _, l := range lines {
		tabs, sp := leadingIndent(l)
		total += tabs
		if unit > 0 {
			total += sp / unit
		}
	}
	return total
}

func codeLines(content string) []string {
	var lines []string
	for _, l := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(l)
		if trimmed == "" || isCommentLine(trimmed) {
			continue
		}
		lines = append(lines, l)
	}
	return lines
}

func isCommentLine(trimmed string) bool {
	for _, p := range commentPrefixes {
		if strings.HasPrefix(trimmed, p) {
			return true
		}
	}
	return false
}

// leadingIndent counts the tabs and the spaces before the first other character.
func leadingIndent(line string) (tabs, spaces int) {
	for _, r := range line {
		switch r {
		case '\t':
			tabs++
		case ' ':
			spaces++
		default:
			return tabs, spaces
		}
	}
	return tabs, spaces
}
