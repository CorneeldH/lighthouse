package contradiction

import (
	"fmt"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/issuestate"
)

// waitGraph maps an issue to the open issues of the same repo that actively block it.
func waitGraph(in Input) map[int][]int {
	g := map[int][]int{}
	for _, is := range in.Issues {
		for _, b := range issuestate.ActiveBlockers(is.Blockers) {
			if b.Repo == in.Repo {
				g[is.Number] = append(g[is.Number], b.Issue)
			}
		}
	}
	for n, to := range g {
		slices.Sort(to)
		g[n] = slices.Compact(to)
	}
	return g
}

// cycleMembers maps every issue in a wait cycle to the shortest cycle through it, starting and
// ending at that issue.
func cycleMembers(in Input) map[int][]int {
	g := waitGraph(in)
	out := map[int][]int{}
	for _, scc := range cycles(g) {
		inSCC := map[int]bool{}
		for _, v := range scc {
			inSCC[v] = true
		}
		for _, v := range scc {
			out[v] = shortestCycle(g, inSCC, v)
		}
	}
	return out
}

// shortestCycle is the shortest path s → … → s inside one strongly connected component.
func shortestCycle(g map[int][]int, inSCC map[int]bool, s int) []int {
	parent := map[int]int{}
	queue := []int{s}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for _, w := range g[v] {
			if w == s {
				return append(pathTo(parent, s, v), s)
			}
			if _, seen := parent[w]; !seen && inSCC[w] {
				parent[w] = v
				queue = append(queue, w)
			}
		}
	}
	return nil
}

// pathTo walks the BFS parents back from v to s.
func pathTo(parent map[int]int, s, v int) []int {
	path := []int{v}
	for v != s {
		v = parent[v]
		path = append(path, v)
	}
	slices.Reverse(path)
	return path
}

func ruleWaitCycle(is Issue, c ctx) *Finding {
	path := c.cycle
	if len(path) < 2 {
		return nil
	}
	parts := make([]string, len(path))
	for i, n := range path {
		parts[i] = fmt.Sprintf("#%d", n)
	}
	return &Finding{
		Reason: fmt.Sprintf("Wachtkring: %s. Haal de blocked_by-relatie van #%d op #%d weg.",
			strings.Join(parts, " → "), is.Number, path[1]),
	}
}

// cycles returns the wait cycles of the graph as strongly connected components: more than one
// issue, or one issue that blocks itself. Members are sorted and so are the components.
func cycles(active map[int][]int) [][]int {
	t := &tarjan{adj: active, index: map[int]int{}, low: map[int]int{}, onStack: map[int]bool{}}
	nodes := make([]int, 0, len(active))
	for v := range active {
		nodes = append(nodes, v)
	}
	slices.Sort(nodes)
	for _, v := range nodes {
		if _, seen := t.index[v]; !seen {
			t.run(v)
		}
	}
	slices.SortFunc(t.sccs, func(a, b []int) int { return a[0] - b[0] })
	return t.sccs
}

type tarjan struct {
	adj     map[int][]int
	index   map[int]int
	low     map[int]int
	onStack map[int]bool
	stack   []int
	sccs    [][]int
}

type frame struct{ v, next int }

func (t *tarjan) enter(v int) {
	t.index[v] = len(t.index)
	t.low[v] = t.index[v]
	t.stack = append(t.stack, v)
	t.onStack[v] = true
}

// run is an iterative depth-first search from root, so a long chain cannot overflow the stack.
func (t *tarjan) run(root int) {
	t.enter(root)
	calls := []frame{{v: root}}
	for len(calls) > 0 {
		f := &calls[len(calls)-1]
		if f.next < len(t.adj[f.v]) {
			w := t.adj[f.v][f.next]
			f.next++
			if _, seen := t.index[w]; !seen {
				t.enter(w)
				calls = append(calls, frame{v: w})
			} else if t.onStack[w] {
				t.low[f.v] = min(t.low[f.v], t.index[w])
			}
			continue
		}
		t.leave(f.v)
		calls = calls[:len(calls)-1]
		if len(calls) > 0 {
			p := calls[len(calls)-1].v
			t.low[p] = min(t.low[p], t.low[f.v])
		}
	}
}

// leave pops the component of v when v is its root.
func (t *tarjan) leave(v int) {
	if t.low[v] != t.index[v] {
		return
	}
	var scc []int
	for {
		w := t.stack[len(t.stack)-1]
		t.stack = t.stack[:len(t.stack)-1]
		t.onStack[w] = false
		scc = append(scc, w)
		if w == v {
			break
		}
	}
	if len(scc) > 1 || slices.Contains(t.adj[v], v) {
		slices.Sort(scc)
		t.sccs = append(t.sccs, scc)
	}
}
