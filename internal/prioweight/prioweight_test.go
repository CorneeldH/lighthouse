package prioweight

import (
	"math"
	"reflect"
	"testing"
)

func TestFactors(t *testing.T) {
	tests := []struct {
		name  string
		ranks map[int]int
		want  map[int]int
	}{
		{"empty", map[int]int{}, map[int]int{}},
		{"contiguous", map[int]int{10: 1, 11: 2, 12: 3}, map[int]int{10: 3, 11: 2, 12: 1}},
		{"gap in the ranks", map[int]int{10: 1, 11: 3, 12: 5}, map[int]int{10: 3, 11: 2, 12: 1}},
		{"equal ranks", map[int]int{10: 1, 11: 1, 12: 2}, map[int]int{10: 3, 11: 3, 12: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Factors(tt.ranks); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Factors = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestComputeExamplesFrom445(t *testing.T) {
	factors := map[int]int{1: 3, 2: 7, 3: 0, 4: 5, 5: 2}
	issues := []Issue{
		{Number: 372, Milestone: 1},
		{Number: 500, Milestone: 2, BlockedBy: []int{372}},
		{Number: 439, Milestone: 3, BlockedBy: []int{372}},
		{Number: 501, Milestone: 3, BlockedBy: []int{372}},
		{Number: 19, Milestone: 3},
		{Number: 255, Milestone: 4, BlockedBy: []int{19}},
		{Number: 437, Milestone: 5},
		{Number: 438, Milestone: 5, BlockedBy: []int{437}},
		{Number: 446, Milestone: 5, BlockedBy: []int{437}},
		{Number: 445, Milestone: 5, BlockedBy: []int{438}},
	}
	got := Compute(issues, factors)
	for nr, want := range map[int]float64{372: 10, 19: 5, 437: 10} {
		if got[nr] != want {
			t.Errorf("weight #%d = %v, want %v", nr, got[nr], want)
		}
	}
	if len(got) != len(issues) {
		t.Errorf("%d weights for %d issues", len(got), len(issues))
	}
}

func TestComputeLongestDistance(t *testing.T) {
	factors := map[int]int{1: 1}
	issues := []Issue{
		{Number: 1, Milestone: 1},
		{Number: 2, Milestone: 1, BlockedBy: []int{1}},
		{Number: 3, Milestone: 1, BlockedBy: []int{2, 1}},
	}
	if got := Compute(issues, factors)[1]; got != 4 {
		t.Errorf("weight A = %v, want 4", got)
	}
}

func TestComputeCycle(t *testing.T) {
	factors := map[int]int{1: 2}
	tests := []struct {
		name   string
		issues []Issue
		want   map[int]float64
	}{
		{"two issues", []Issue{
			{Number: 1, Milestone: 1, BlockedBy: []int{2}},
			{Number: 2, Milestone: 1, BlockedBy: []int{1}},
		}, map[int]float64{1: 4, 2: 4}},
		{"self reference", []Issue{
			{Number: 1, Milestone: 1, BlockedBy: []int{1}},
		}, map[int]float64{1: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Compute(tt.issues, factors); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Compute = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestComputeUnknownBlocker(t *testing.T) {
	factors := map[int]int{1: 3}
	issues := []Issue{{Number: 1, Milestone: 1, BlockedBy: []int{99}}}
	got := Compute(issues, factors)
	if got[1] != 3 || len(got) != 1 {
		t.Errorf("Compute = %v, want {1: 3}", got)
	}
}

func TestComputeMilestoneWithoutRank(t *testing.T) {
	issues := []Issue{{Number: 1}, {Number: 2, Milestone: 9, BlockedBy: []int{1}}}
	got := Compute(issues, map[int]int{})
	if got[1] != 0 || got[2] != 0 {
		t.Errorf("Compute = %v, want all 0", got)
	}
}

func TestComputeShapes(t *testing.T) {
	factors := map[int]int{1: 1, 2: 2, 3: 4, 4: 8, 5: 16}
	tests := []struct {
		name   string
		issues []Issue
		want   map[int]float64
	}{
		{"empty", nil, map[int]float64{}},
		{"no milestone", []Issue{{Number: 1}, {Number: 2, BlockedBy: []int{1}}}, map[int]float64{1: 0, 2: 0}},
		{"duplicate blocker counts once", []Issue{
			{Number: 1, Milestone: 1},
			{Number: 2, Milestone: 2, BlockedBy: []int{1, 1}},
		}, map[int]float64{1: 3, 2: 2}},
		{"chain of four doubles per step", []Issue{
			{Number: 1, Milestone: 1},
			{Number: 2, Milestone: 2, BlockedBy: []int{1}},
			{Number: 3, Milestone: 3, BlockedBy: []int{2}},
			{Number: 4, Milestone: 4, BlockedBy: []int{3}},
		}, map[int]float64{1: 43, 2: 22, 3: 12, 4: 8}},
		{"diamond takes the longest path", []Issue{
			{Number: 1, Milestone: 1},
			{Number: 2, Milestone: 2, BlockedBy: []int{1}},
			{Number: 3, Milestone: 3, BlockedBy: []int{2}},
			{Number: 4, Milestone: 4, BlockedBy: []int{1, 3}},
		}, map[int]float64{1: 43, 2: 14, 3: 8, 4: 8}},
		{"unknown blocker on a later issue", []Issue{
			{Number: 1, Milestone: 1},
			{Number: 2, Milestone: 2, BlockedBy: []int{99}},
		}, map[int]float64{1: 1, 2: 2}},
		{"paths of unequal length reconverge", []Issue{
			{Number: 1, Milestone: 1},
			{Number: 2, Milestone: 2, BlockedBy: []int{1}},
			{Number: 3, Milestone: 3, BlockedBy: []int{1, 2}},
			{Number: 4, Milestone: 4, BlockedBy: []int{3}},
		}, map[int]float64{1: 43, 2: 12, 3: 12, 4: 8}},
		{"cycle with a waiter", []Issue{
			{Number: 1, Milestone: 1, BlockedBy: []int{2}},
			{Number: 2, Milestone: 2, BlockedBy: []int{1}},
			{Number: 3, Milestone: 3, BlockedBy: []int{1}},
		}, map[int]float64{1: 7, 2: 7, 3: 4}},
		{"cycle with a blocker", []Issue{
			{Number: 1, Milestone: 1},
			{Number: 2, Milestone: 2, BlockedBy: []int{1, 3}},
			{Number: 3, Milestone: 3, BlockedBy: []int{2}},
		}, map[int]float64{1: 7, 2: 6, 3: 6}},
		{"three-cycle", []Issue{
			{Number: 1, Milestone: 1, BlockedBy: []int{3}},
			{Number: 2, Milestone: 2, BlockedBy: []int{1}},
			{Number: 3, Milestone: 3, BlockedBy: []int{2}},
		}, map[int]float64{1: 7, 2: 7, 3: 7}},
		{"two cycles in a row", []Issue{
			{Number: 1, Milestone: 1, BlockedBy: []int{2}},
			{Number: 2, Milestone: 1, BlockedBy: []int{1}},
			{Number: 3, Milestone: 2, BlockedBy: []int{4, 1}},
			{Number: 4, Milestone: 2, BlockedBy: []int{3}},
		}, map[int]float64{1: 6, 2: 6, 3: 4, 4: 4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Compute(tt.issues, factors); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Compute = %v, want %v", got, tt.want)
			}
		})
	}
}

// weights computes with factor 1 for milestone 1; every issue below is in it.
func weights(issues ...Issue) map[int]float64 {
	return Compute(issues, map[int]int{1: 1})
}

func iss(n int, by ...int) Issue { return Issue{Number: n, Milestone: 1, BlockedBy: by} }

func ext(n int, by ...int) Issue {
	return Issue{Number: n, Milestone: 1, BlockedBy: by, External: true}
}

func TestComputeSharesBetweenOrdinaryBlockers(t *testing.T) {
	got := weights(iss(1), iss(2), iss(3, 1, 2))
	if got[1] != 1.5 || got[2] != 1.5 || got[3] != 1 {
		t.Errorf("Compute = %v, want 1 and 2 at 1.5, 3 at 1", got)
	}
}

func TestComputeExternalGetsAll(t *testing.T) {
	// 10 waits on an ordinary issue (1) and a stuck one (2).
	got := weights(iss(1), ext(2), iss(10, 1, 2))
	if got[1] != 1 || got[2] != 2 || got[10] != 1 {
		t.Errorf("Compute = %v, want 1:1 2:2 10:1", got)
	}
}

func TestComputeChainShare(t *testing.T) {
	base := weights(iss(1), ext(2), iss(3, 2), iss(4, 2)) // stuck 2, waiters 3 and 4
	got := weights(iss(1), ext(2), iss(3, 2), iss(4, 2), iss(5, 3, 4))
	for nr, diff := range map[int]float64{3: 0.5, 4: 0.5, 2: 2} {
		if d := got[nr] - base[nr]; d != diff {
			t.Errorf("share of #5 in #%d = %v, want %v", nr, d, diff)
		}
	}
}

func TestComputeCycleExternal(t *testing.T) {
	// 1 and 2 wait on each other, 1 is stuck; 3 blocks 2.
	got := weights(ext(1, 2), iss(2, 1, 3), iss(3))
	if got[1] != 2 || got[2] != 2 || got[3] != 1 {
		t.Errorf("stuck cycle: Compute = %v, want 1:2 2:2 3:1", got)
	}
	// Without the stuck member the blockers 3 and 4 of the group share each member.
	got = weights(iss(1, 2, 4), iss(2, 1, 3), iss(3), iss(4))
	if got[3] != 2 || got[4] != 2 {
		t.Errorf("plain cycle: Compute = %v, want 3 and 4 at 2 (own 1 plus 0.5 per member)", got)
	}
}

func TestComputeExternalWaiterIgnoresOrdinaryBlocker(t *testing.T) {
	got := weights(iss(1), ext(2, 1))
	if got[1] != 1 || got[2] != 1 {
		t.Errorf("Compute = %v, want 1 and 2 at 1", got)
	}
}

func TestComputeOtherRepoBlockerNotCounted(t *testing.T) {
	got := weights(iss(1), iss(2, 1, 99))
	if got[1] != 2 {
		t.Errorf("weight = %v, want 2", got[1])
	}
}

func TestComputeRoundsToThreeDecimals(t *testing.T) {
	got := weights(iss(1), iss(2), iss(3), iss(4, 1, 2, 3))
	if got[1] != 1.333 {
		t.Errorf("weight = %v, want 1.333", got[1])
	}
	// Three waiters of factor 1 on a blocker with 7 blockers each: 3/7 per blocker.
	issues := []Issue{iss(1), iss(2), iss(3), iss(4), iss(5), iss(6), iss(7)}
	for _, w := range []int{8, 9, 10} {
		issues = append(issues, iss(w, 1, 2, 3, 4, 5, 6, 7))
	}
	want := weights(issues...)
	if want[1] != 1.429 {
		t.Errorf("weight = %v, want 1.429", want[1])
	}
	perms := [][]int{{9, 8, 7, 6, 5, 4, 3, 2, 1, 0}, {5, 0, 9, 2, 7, 1, 8, 3, 6, 4}}
	for _, p := range perms {
		shuffled := make([]Issue, len(issues))
		for i, j := range p {
			shuffled[i] = issues[j]
		}
		if got := weights(shuffled...); !reflect.DeepEqual(got, want) {
			t.Errorf("permuted input: %v, want %v", got, want)
		}
	}
}

func TestSharesSumToOne(t *testing.T) {
	// Diamond 1 <- 2,3 <- 4, plus a long chain 1 <- 5 <- 6 <- 4: the direct blockers of 4 are 2, 3, 6.
	issues := []Issue{iss(1), iss(2, 1), iss(3, 1), iss(5, 1), iss(6, 5), iss(4, 2, 3, 6)}
	g := newGraph(issues)
	var sum float64
	for _, n := range []int{2, 3, 6} {
		sum += g.share(g.comp[indexOf(issues, n)], g.comp[indexOf(issues, 4)])
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Errorf("sum of shares of the direct blockers = %v, want 1", sum)
	}
	if root := g.share(g.comp[indexOf(issues, 1)], g.comp[indexOf(issues, 4)]); math.Abs(root-1) > 1e-9 {
		t.Errorf("share of the root = %v, want 1", root)
	}
}

func indexOf(issues []Issue, n int) int {
	for i, is := range issues {
		if is.Number == n {
			return i
		}
	}
	return -1
}
