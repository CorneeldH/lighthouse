package dispatch

import (
	"reflect"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Classification: pure-logic. Fails when ExternalIssues reads another label name than the repo
// configures, takes an item of another repo, or an item without the label.
func TestExternalIssues(t *testing.T) {
	board := []forge.BoardItem{
		{Repo: "o/r", Issue: 1, Labels: []string{"stuck-elsewhere", "x"}},
		{Repo: "o/r", Issue: 2, Labels: []string{"x"}},
		{Repo: "other/repo", Issue: 3, Labels: []string{"stuck-elsewhere"}},
		{Repo: "o/r", Issue: 0, Labels: []string{"stuck-elsewhere"}},
	}
	l := repoconfig.Labels{BlockedExternal: "stuck-elsewhere"}
	if got, want := ExternalIssues(board, "o/r", l), map[int]bool{1: true}; !reflect.DeepEqual(got, want) {
		t.Errorf("ExternalIssues = %v, want %v", got, want)
	}
	if got := ExternalIssues(board, "o/r", repoconfig.Labels{}); len(got) != 0 {
		t.Errorf("ExternalIssues without a configured name = %v, want none", got)
	}
}

// Classification: pure-logic. Fails when the tick's Weights ignores External: #3 waits on #1
// (ordinary) and #2 (stuck), so #2 gets all of its value and #1 nothing; #4 waits only on #1.
// The API path (priorities.TestBuildWeightsStuckWork) runs the same table; the tick wiring is
// TestCompleteWeightsStuckWork, the triage wiring internal/cli TestTriageStuckWaiterGivesItsBlockerNothing
// (another graph, order only).
func TestWeightsExternalTable(t *testing.T) {
	in := forge.PrioInputs{
		Issues:     map[int]int{1: 10, 2: 10, 3: 10, 4: 10},
		Milestones: []forge.Milestone{{Number: 10, Description: "Priority: 1"}},
	}
	blockers := map[int][]int{3: {1, 2}, 4: {1}}
	got := Weights(in, blockers, map[int]bool{2: true})
	if want := map[int]float64{1: 2, 2: 2, 3: 1, 4: 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("Weights = %v, want %v", got, want)
	}
}
