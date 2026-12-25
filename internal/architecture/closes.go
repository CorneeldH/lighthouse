package architecture

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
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

// issueNumber reads an issue value of the hand list: spaces and one leading # are dropped, the
// rest must be a positive number. The check, the issue link and the close check all read it so.
func issueNumber(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	return n, err == nil && n > 0
}

// CloseHit is an on_the_way line of factory.md whose issue a PR body closes.
type CloseHit struct {
	Issue int
	Path  string
}

// ErrNoFactoryRepo is returned by ClosesOnTheWay for a repo that is not the lighthouse repo.
var ErrNoFactoryRepo = errors.New("not the lighthouse repo: no package cmd/lighthouse")

// hasBinaryPackage is whether git tracks a go.mod in the root and a Go file in cmd/lighthouse.
// It is the light form of IsLighthouse: no go list and no skills. It can differ from
// Repo.IsLighthouse on build constraints and nested modules.
func hasBinaryPackage(tracked []string) bool {
	if i := sort.SearchStrings(tracked, goModFile); i >= len(tracked) || tracked[i] != goModFile {
		return false
	}
	for _, t := range tracked {
		if rest, ok := strings.CutPrefix(t, binaryDir+"/"); ok && !strings.Contains(rest, "/") && strings.HasSuffix(rest, ".go") {
			return true
		}
	}
	return false
}

// ClosesOnTheWay is the on_the_way lines of factory.md whose issue the body closes: the line is
// still there while the work lands. repo_only lines do not count. A missing factory.md is an error,
// and a repo without the cmd/lighthouse package gives ErrNoFactoryRepo.
func ClosesOnTheWay(root string, cfg Config, body string) ([]CloseHit, error) {
	closing := ClosingNumbers(body)
	tracked, err := gitTracked(root)
	if err != nil {
		return nil, err
	}
	if !hasBinaryPackage(tracked) {
		return nil, fmt.Errorf("%s: %w", root, ErrNoFactoryRepo)
	}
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
		if n, ok := issueNumber(e.Issue); ok && closes[n] {
			hits = append(hits, CloseHit{Issue: n, Path: e.Path})
		}
	}
	return hits, nil
}
