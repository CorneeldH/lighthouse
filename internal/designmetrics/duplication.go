package designmetrics

import (
	"context"
	"fmt"
	"hash/fnv"
	"slices"
	"sort"
	"strings"
)

// duplicationTop is the number of clone groups in the detail.
const duplicationTop = 10

// Duplication measures how much of the code lies in a block that occurs in more than one place.
type Duplication struct{}

// dupLoc is a window start: a file index and the index of the first line among the file's normalized lines.
type dupLoc struct{ file, start int }

type dupFile struct {
	path   string
	lines  []numberedLine
	hashes []uint64 // per window start; meaningful only where valid
	valid  []bool
}

// cloneGroup is a maximal run of consecutive windows with the same set of locations.
type cloneGroup struct {
	first   dupLoc // the first location of the first window
	second  dupLoc
	lines   int
	places  int
	windows int
}

// Name returns the axis name.
func (Duplication) Name() string { return duplicationAxis }

// Measure reads every text file at o.Tree.SHA under o.SearchDirs. A window is o.Cfg.DupWindow
// consecutive normalized lines of one file; it counts when it has at least o.Cfg.DupMinChars
// characters outside brackets, commas and semicolons. Windows are bucketed by a hash, so the cost is
// linear in the number of lines; a bucket with two or more locations is a clone.
func (Duplication) Measure(ctx context.Context, o Options) (Result, error) {
	contents, err := readTreeFiles(ctx, o, nil)
	if err != nil {
		return Result{}, err
	}
	window, minChars := max(o.Cfg.DupWindow, 1), o.Cfg.DupMinChars
	paths := make([]string, 0, len(contents))
	for p := range contents {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	files := make([]dupFile, len(paths))
	buckets := make(map[uint64][]dupLoc)
	total := 0
	for i, p := range paths {
		f := dupFile{path: p, lines: numberedLines(contents[p])}
		total += len(f.lines)
		n := max(len(f.lines)-window+1, 0)
		f.hashes, f.valid = make([]uint64, n), make([]bool, n)
		for s := range n {
			if h, ok := windowHash(f.lines[s:s+window], minChars); ok {
				f.hashes[s], f.valid[s] = h, true
				buckets[h] = append(buckets[h], dupLoc{i, s})
			}
		}
		files[i] = f
	}
	covered := make([][]bool, len(files))
	for i, f := range files {
		covered[i] = make([]bool, len(f.lines))
	}
	for _, locs := range buckets {
		if len(locs) < 2 {
			continue
		}
		for _, l := range locs {
			for k := range window {
				covered[l.file][l.start+k] = true
			}
		}
	}
	// lines counts each distinct line text once, so a block that occurs twice adds its lines once.
	unique := make(map[string]struct{})
	for i, c := range covered {
		for j, b := range c {
			if b {
				unique[files[i].lines[j].text] = struct{}{}
			}
		}
	}
	lines := len(unique)
	groups := cloneGroups(files, buckets, window)
	return duplicationResult(files, groups, lines, total), nil
}

// windowHash hashes the lines and reports whether they hold enough characters outside brackets,
// commas and semicolons.
func windowHash(lines []numberedLine, minChars int) (uint64, bool) {
	h := fnv.New64a()
	chars := 0
	for _, l := range lines {
		h.Write([]byte(l.text))
		h.Write([]byte{'\n'})
		chars += len(strings.Map(func(r rune) rune {
			if strings.ContainsRune("()[]{},;", r) {
				return -1
			}
			return r
		}, l.text))
	}
	return h.Sum64(), chars >= minChars
}

// cloneGroups finds the maximal runs of consecutive windows whose sets of locations are the same set
// shifted by one line. Each group is counted from its smallest location only.
func cloneGroups(files []dupFile, buckets map[uint64][]dupLoc, window int) []cloneGroup {
	var groups []cloneGroup
	locsAt := func(fi, s int) []dupLoc {
		if s < 0 || s >= len(files[fi].valid) || !files[fi].valid[s] {
			return nil
		}
		if locs := buckets[files[fi].hashes[s]]; len(locs) >= 2 {
			return locs
		}
		return nil
	}
	for fi, f := range files {
		for s := range f.valid {
			locs := locsAt(fi, s)
			if locs == nil || locs[0] != (dupLoc{fi, s}) || continuesRun(locs, locsAt(fi, s-1)) {
				continue
			}
			k := 1
			for next := locsAt(fi, s+k); next != nil && continuesRun(next, locsAt(fi, s+k-1)); next = locsAt(fi, s+k) {
				k++
			}
			groups = append(groups, cloneGroup{first: locs[0], second: locs[1], lines: k + window - 1, places: len(locs), windows: k})
		}
	}
	return groups
}

// continuesRun reports whether cur is prev with every location moved one line on.
func continuesRun(cur, prev []dupLoc) bool {
	if len(cur) != len(prev) {
		return false
	}
	for i := range cur {
		if cur[i].file != prev[i].file || cur[i].start != prev[i].start+1 {
			return false
		}
	}
	return true
}

func duplicationResult(files []dupFile, groups []cloneGroup, lines, total int) Result {
	ratio := 0.0
	if total > 0 {
		ratio = float64(lines) / float64(total)
	}
	nLines, nClones := float64(lines), float64(len(groups))
	res := Result{Axis: duplicationAxis, Status: StatusMeasured, Head: &ratio, Scores: []Score{
		{Name: "design.duplication.ratio", Value: &ratio},
		{Name: "design.duplication.lines", Value: &nLines},
		{Name: "design.duplication.clones", Value: &nClones},
	}}
	sort.Slice(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if a.lines != b.lines {
			return a.lines > b.lines
		}
		if pa, pb := files[a.first.file].path, files[b.first.file].path; pa != pb {
			return pa < pb
		}
		return a.first.start < b.first.start
	})
	at := func(l dupLoc) string {
		return fmt.Sprintf("%s:%d", files[l.file].path, files[l.file].lines[l.start].n)
	}
	for _, g := range groups[:min(duplicationTop, len(groups))] {
		res.Detail = append(res.Detail, fmt.Sprintf("%s en %s  %d regels, %d plekken", at(g.first), at(g.second), g.lines, g.places))
	}
	return res
}
