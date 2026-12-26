package contradiction

import (
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

const ruleCycle = "wait-cycle"

// blockedBy builds an open issue that waits on the given blockers.
func blockedBy(n int, bs ...forge.Blocker) Issue { return Issue{Number: n, Blockers: bs} }

func foreign(n int) forge.Blocker {
	return forge.Blocker{Repo: "x/y", Issue: n, State: stateOpen}
}

func cycleReasons(t *testing.T, issues ...Issue) map[int]string {
	t.Helper()
	res := Check(Input{Repo: testRepo, Issues: issues, OpenRunIssues: map[int]bool{}}, testLabels)
	got := map[int]string{}
	for _, f := range res.Findings {
		if f.Rule != ruleCycle {
			continue
		}
		if _, dup := got[f.Issue]; dup {
			t.Fatalf("two %s findings for #%d", ruleCycle, f.Issue)
		}
		if f.Fix != "" {
			t.Errorf("Fix = %q, want empty (no command removes a relation)", f.Fix)
		}
		got[f.Issue] = f.Reason
	}
	return got
}

func TestCycleFindings(t *testing.T) {
	tests := []struct {
		name   string
		issues []Issue
		want   map[int]string // issue -> substring of Reason
	}{
		{"two", []Issue{blockedBy(1, open(2)), blockedBy(2, open(1))},
			map[int]string{1: "#1 → #2 → #1", 2: "#2 → #1 → #2"}},
		{"three", []Issue{blockedBy(1, open(2)), blockedBy(2, open(3)), blockedBy(3, open(1))},
			map[int]string{1: "#1 → #2 → #3 → #1", 2: "#2 → #3 → #1 → #2", 3: "#3 → #1 → #2 → #3"}},
		{"closed link", []Issue{blockedBy(1, open(2)), blockedBy(2, closed(1))}, map[int]string{}},
		{"merged link", []Issue{blockedBy(1, open(2)), blockedBy(2, merged(1))}, map[int]string{}},
		{"self", []Issue{blockedBy(1, open(1))}, map[int]string{1: "#1 → #1"}},
		{"other repo", []Issue{blockedBy(1, open(2)), blockedBy(2, foreign(1))}, map[int]string{}},
		{"shared member", []Issue{blockedBy(1, open(2)), blockedBy(2, open(1), open(3)), blockedBy(3, open(2))},
			map[int]string{1: "#1 → #2 → #1", 2: "#2 → #1 → #2", 3: "#3 → #2 → #3"}},
		{"tail not member", []Issue{blockedBy(1, open(2)), blockedBy(2, open(3)), blockedBy(3, open(2))},
			map[int]string{2: "#2 → #3 → #2", 3: "#3 → #2 → #3"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := cycleReasons(t, tc.issues...)
			if len(got) != len(tc.want) {
				t.Fatalf("findings for %v, want %d members: %v", got, len(tc.want), tc.want)
			}
			for n, sub := range tc.want {
				if !strings.Contains(got[n], sub) {
					t.Errorf("#%d reason %q lacks %q", n, got[n], sub)
				}
			}
		})
	}
}

func TestCycleSharedMemberStaysShortest(t *testing.T) {
	// 1 -> 2 -> 3 -> 1 and 2 -> 1: the shortest cycle through 2 is #2 → #1 → #2.
	got := cycleReasons(t, blockedBy(1, open(2)), blockedBy(2, open(3), open(1)), blockedBy(3, open(1)))
	if !strings.Contains(got[2], "#2 → #1 → #2") {
		t.Errorf("reason %q is not the shortest cycle", got[2])
	}
}

func TestCyclesCanonical(t *testing.T) {
	active := map[int][]int{5: {3}, 3: {5}, 9: {9}, 1: {2}, 2: {}}
	want := [][]int{{3, 5}, {9}}
	if got := cycles(active); !reflect.DeepEqual(got, want) {
		t.Errorf("cycles = %v, want %v", got, want)
	}
}

func TestCyclesDeepChainNoRecursion(t *testing.T) {
	const n = 200000
	active := make(map[int][]int, n)
	for i := 1; i < n; i++ {
		active[i] = []int{i + 1}
	}
	active[n] = []int{1}
	got := cycles(active)
	if len(got) != 1 || len(got[0]) != n {
		t.Fatalf("want one cycle of %d, got %d cycles", n, len(got))
	}
}
