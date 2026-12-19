package architecture

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
)

// closingRef is a closing keyword followed by #N, as the forge reads it: the keyword starts at a
// word boundary and the number is read whole.
var closingRef = regexp.MustCompile(`(?i)\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?)\s+#(\d+)\b`)

// ClosingNumbers is the issue numbers a PR body closes by `<keyword> #N`, sorted and without
// duplicates.
func ClosingNumbers(body string) []int {
	seen := map[int]bool{}
	var out []int
	for _, m := range closingRef.FindAllStringSubmatch(body, -1) {
		n, err := strconv.Atoi(m[1])
		if err != nil || seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

// CloseHit is an on_the_way line of factory.md whose issue a PR body closes.
type CloseHit struct {
	Issue int
	Path  string
}

// ClosesOnTheWay is the on_the_way lines of factory.md whose issue the body closes: the line is
// still there while the work lands. repo_only lines do not count. A missing factory.md is an error.
func ClosesOnTheWay(root string, cfg Config, body string) ([]CloseHit, error) {
	closing := ClosingNumbers(body)
	f, err := ReadFactory(root, cfg)
	if err != nil {
		return nil, err
	}
	if f == nil {
		return nil, fmt.Errorf("%s/%s: %w", cfg.Dir, factoryFile, ErrFactoryMissing)
	}
	closes := map[int]bool{}
	for _, n := range closing {
		closes[n] = true
	}
	var hits []CloseHit
	for _, e := range f.Front.OnTheWay {
		if n, err := strconv.Atoi(e.Issue); err == nil && closes[n] {
			hits = append(hits, CloseHit{Issue: n, Path: e.Path})
		}
	}
	return hits, nil
}
