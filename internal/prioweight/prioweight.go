// Package prioweight computes the priority weight of an issue (rule of #445, refined in #1153):
// its own milestone factor plus, for every issue waiting on it, directly or transitively, the
// factor of that issue times 2^(k-1), with k the longest distance in steps, times the share
// of this issue in the waiting one.
//
// A waiting issue hands its value to its blockers, one share each: the value is split evenly
// over its counting blockers and passed on along their own blockers. Work is stuck when it is
// blocked_external itself or waits on stuck work; a stuck issue counts only its stuck blockers,
// so an ordinary blocker of stuck work gets nothing from it and the stuck work gets all.
// Weights are rounded to three decimals.
package prioweight

import (
	"math"
	"slices"
	"sort"
)

// Issue is the input of Compute. Milestone is the milestone number, 0 without
// one. BlockedBy holds only issue numbers of the same repo.
type Issue struct {
	Number    int
	Milestone int
	BlockedBy []int
	// External is true when the issue carries blocked_external (stuck work).
	External bool
}

// Factors turns milestone number -> rank (only milestones with a rank) into
// milestone number -> factor. The factor follows the position in the ascending
// ranks: M minus the 0-based index of the first occurrence of that rank, so a
// gap in the ranks gives no negative factor and equal ranks share a factor.
func Factors(ranks map[int]int) map[int]int {
	sorted := make([]int, 0, len(ranks))
	for _, r := range ranks {
		sorted = append(sorted, r)
	}
	sort.Ints(sorted)
	first := make(map[int]int, len(sorted))
	for i, r := range sorted {
		if _, ok := first[r]; !ok {
			first[r] = i
		}
	}
	out := make(map[int]int, len(ranks))
	for ms, r := range ranks {
		out[ms] = len(sorted) - first[r]
	}
	return out
}

// Compute returns issue number -> priority weight for every given issue. A
// milestone without a factor counts as 0; a blocker outside issues is ignored;
// a cycle is condensed to one group whose members wait on each other at
// distance 1 (without sharing) and is stuck as a whole when one member is.
func Compute(issues []Issue, factors map[int]int) map[int]float64 {
	// Sorted by number, so the order of summing never depends on the order of the input.
	sorted := append([]Issue(nil), issues...)
	sort.SliceStable(sorted, func(a, b int) bool { return sorted[a].Number < sorted[b].Number })
	g := newGraph(sorted)
	factor := func(i int) int { return factors[sorted[i].Milestone] }
	out := make(map[int]float64, len(sorted))
	for i, is := range sorted {
		out[is.Number] = math.Round(g.weightOf(i, factor)*1000) / 1000
	}
	return out
}

// graph is the condensed blocker graph of a set of issues.
type graph struct {
	comp     []int   // component per issue index
	members  [][]int // issue indexes per component, ascending
	longest  func(c int) map[int]int
	blockers [][]int // per component, the components it waits on, ascending
	stuck    []bool
	memo     map[[2]int]float64
}

func newGraph(issues []Issue) *graph {
	waiters := waitersOf(issues)
	comp, ncomp := scc(waiters)
	g := &graph{comp: comp, members: make([][]int, ncomp), memo: map[[2]int]float64{}}
	for i, c := range comp {
		g.members[c] = append(g.members[c], i)
	}
	next := componentEdges(waiters, comp, ncomp)
	g.longest = longestDistances(next)
	g.blockers = make([][]int, ncomp)
	for c, es := range next {
		for e := range es {
			g.blockers[e] = append(g.blockers[e], c)
		}
	}
	for _, bs := range g.blockers {
		sort.Ints(bs)
	}
	g.stuck = stuckComponents(issues, g.members, g.blockers)
	return g
}

// stuckComponents marks the components that are stuck: one with an External member, or waiting on a
// stuck component. blockers is the acyclic graph of the condensed components.
func stuckComponents(issues []Issue, members, blockers [][]int) []bool {
	stuck := make([]bool, len(members))
	done := make([]bool, len(members))
	var visit func(c int)
	visit = func(c int) {
		if done[c] {
			return
		}
		done[c] = true
		stuck[c] = slices.ContainsFunc(members[c], func(m int) bool { return issues[m].External })
		for _, b := range blockers[c] {
			visit(b)
			stuck[c] = stuck[c] || stuck[b]
		}
	}
	for c := range stuck {
		visit(c)
	}
	return stuck
}

// counting returns the blockers of component d whose share is counted: all of them, or when d is
// stuck only the stuck ones.
func (g *graph) counting(d int) []int {
	if !g.stuck[d] {
		return g.blockers[d]
	}
	var out []int
	for _, b := range g.blockers[d] {
		if g.stuck[b] {
			out = append(out, b)
		}
	}
	return out
}

// share is the part of the value of waiting component d that reaches component c: d splits its value evenly over its
// counting blockers, and each of them passes its part on along its own blockers.
func (g *graph) share(c, d int) float64 {
	key := [2]int{c, d}
	if v, ok := g.memo[key]; ok {
		return v
	}
	cb := g.counting(d)
	var v float64
	for _, b := range cb {
		part := g.share(c, b)
		if b == c {
			part++
		}
		v += part / float64(len(cb))
	}
	g.memo[key] = v
	return v
}

// waitersOf returns, per issue index, the indexes of the issues that wait on it (the
// reverse graph), without duplicates, self references or blockers outside issues.
func waitersOf(issues []Issue) [][]int {
	index := make(map[int]int, len(issues))
	for i, is := range issues {
		index[is.Number] = i
	}
	waiters := make([][]int, len(issues))
	seen := make(map[[2]int]bool)
	for i, is := range issues {
		for _, b := range is.BlockedBy {
			j, ok := index[b]
			if !ok || j == i || seen[[2]int{j, i}] {
				continue
			}
			seen[[2]int{j, i}] = true
			waiters[j] = append(waiters[j], i)
		}
	}
	return waiters
}

// componentEdges returns, per component, the components that wait on it.
func componentEdges(waiters [][]int, comp []int, ncomp int) []map[int]bool {
	next := make([]map[int]bool, ncomp)
	for c := range next {
		next[c] = map[int]bool{}
	}
	for i, ws := range waiters {
		for _, w := range ws {
			if comp[i] != comp[w] {
				next[comp[i]][comp[w]] = true
			}
		}
	}
	return next
}

// longestDistances returns a function that gives, per component c, the longest distance in
// steps from c to every component reachable over the DAG next.
func longestDistances(next []map[int]bool) func(c int) map[int]int {
	dist := make([]map[int]int, len(next))
	var longest func(c int) map[int]int
	longest = func(c int) map[int]int {
		if dist[c] != nil {
			return dist[c]
		}
		m := map[int]int{}
		for e := range next[c] {
			m[e] = max(m[e], 1)
			for d, k := range longest(e) {
				m[d] = max(m[d], k+1)
			}
		}
		dist[c] = m
		return m
	}
	return longest
}

// weightOf is the weight of issue i: its own factor, the factors of the other members of its
// cycle, and for every waiting component the factor of each member times 2^(k-1) times the
// share of the component of i in it. The components are summed in ascending order.
func (g *graph) weightOf(i int, factor func(int) int) float64 {
	c := g.comp[i]
	w := float64(factor(i))
	for _, m := range g.members[c] {
		if m != i {
			w += float64(factor(m))
		}
	}
	dist := g.longest(c)
	ds := make([]int, 0, len(dist))
	for d := range dist {
		ds = append(ds, d)
	}
	sort.Ints(ds)
	for _, d := range ds {
		s := g.share(c, d) * math.Ldexp(1, dist[d]-1)
		for _, m := range g.members[d] {
			w += float64(factor(m)) * s
		}
	}
	return w
}

// scc labels the strongly connected components of the graph (Tarjan) and
// returns the component per node and the number of components.
func scc(adj [][]int) ([]int, int) {
	n := len(adj)
	idx := make([]int, n)
	low := make([]int, n)
	on := make([]bool, n)
	comp := make([]int, n)
	for i := range idx {
		idx[i] = -1
	}
	var stack []int
	counter, ncomp := 0, 0
	var visit func(v int)
	visit = func(v int) {
		idx[v], low[v] = counter, counter
		counter++
		stack = append(stack, v)
		on[v] = true
		for _, w := range adj[v] {
			if idx[w] == -1 {
				visit(w)
				low[v] = min(low[v], low[w])
			} else if on[w] {
				low[v] = min(low[v], idx[w])
			}
		}
		if low[v] == idx[v] {
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				on[w] = false
				comp[w] = ncomp
				if w == v {
					break
				}
			}
			ncomp++
		}
	}
	for v := range adj {
		if idx[v] == -1 {
			visit(v)
		}
	}
	return comp, ncomp
}
