package mutation

import (
	"sort"
	"strings"
)

// KillMatrix maps a test name to the mutant keys (file:line:col:type) it
// killed. A test with an empty row ran but killed nothing.
type KillMatrix map[string]map[string]bool

// Build derives the matrix from KilledBy of each killed mutant of one run, and
// adds an empty row for every test in TestsRun. KilledBy is a lower bound
// because of -failfast. A report must cover one package: mutant keys use the
// file basename, so equal names in two packages would collide.
func Build(r Report) KillMatrix {
	m := KillMatrix{}
	row := func(test string) map[string]bool {
		if m[test] == nil {
			m[test] = map[string]bool{}
		}
		return m[test]
	}
	for _, mu := range r.Mutants {
		for _, t := range mu.TestsRun {
			row(t)
		}
		if mu.Status != StatusKilled {
			continue
		}
		for _, t := range mu.KilledBy {
			row(t)[mu.Key()] = true
		}
	}
	return m
}

// WithoutOwnKill lists, sorted, the tests that kill no mutant that no other
// test also kills.
func (m KillMatrix) WithoutOwnKill() []string {
	killers := m.killerCounts()
	out := []string{}
	for test, row := range m {
		if !hasOwnKill(row, killers) {
			out = append(out, test)
		}
	}
	sort.Strings(out)
	return out
}

// killerCounts counts, per mutant key, how many tests killed it.
func (m KillMatrix) killerCounts() map[string]int {
	killers := map[string]int{}
	for _, row := range m {
		for k, killed := range row {
			if killed {
				killers[k]++
			}
		}
	}
	return killers
}

// hasOwnKill reports whether the row kills a mutant that no other test kills.
func hasOwnKill(row map[string]bool, killers map[string]int) bool {
	for k, killed := range row {
		if killed && killers[k] == 1 {
			return true
		}
	}
	return false
}

// MarkGuards is true for each group whose name contains a guard pattern. An
// empty pattern is skipped: it would make every group a guard.
func MarkGuards(groups []string, guardPatterns []string) map[string]bool {
	out := make(map[string]bool, len(groups))
	for _, g := range groups {
		for _, p := range guardPatterns {
			if p != "" && strings.Contains(g, p) {
				out[g] = true
				break
			}
		}
	}
	return out
}
