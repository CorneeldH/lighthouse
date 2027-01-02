package dispatch

import (
	"context"
	"errors"
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// Classification: logic with a fake forge. These tests fail if Prepare reads PrioInputs (the
// precheck of every quiet tick), if Complete stops setting the prio weight of #445 on its items,
// builds the blocker graph from the held items only, lets a blocker of another repo count, reads
// PrioInputs without items, or swallows a PrioInputs error.

// prioFake is a forge whose board and priority inputs are fixed.
type prioFake struct {
	forge.Forge
	board []forge.BoardItem
	in    forge.PrioInputs
	err   error
	calls int
}

func (f *prioFake) BoardItems(context.Context) ([]forge.BoardItem, error) { return f.board, nil }

func (f *prioFake) Comments(context.Context, int) ([]protocol.Comment, error) { return nil, nil }

func (f *prioFake) PrioInputs(context.Context) (forge.PrioInputs, error) {
	f.calls++
	return f.in, f.err
}

// prioBoard is o/r with milestones M10 (Priority: 1, factor 2) and M20 (Priority: 2, factor 1).
// #1 (M10) waits on #2 (M20) and on other/repo#5, #2 waits on #3, and #6 (M10, Done, so not an
// item) waits on #5. Weights: #1 2; #2 1+2 = 3; #3 0+1+2*2 = 5; #5 0+2 = 2. The cross-repo
// blocker would give #5 another 2.
func prioBoard() *prioFake {
	item := func(n int, status string, blockers ...forge.Blocker) forge.BoardItem {
		return forge.BoardItem{ItemID: "I", Repo: "o/r", Issue: n, Title: "Issue", IssueState: "OPEN",
			Status: status, BlockedBy: blockers}
	}
	return &prioFake{
		board: []forge.BoardItem{
			item(1, "Controller", forge.Blocker{Repo: "o/r", Issue: 2, State: "OPEN"},
				forge.Blocker{Repo: "other/repo", Issue: 5, State: "OPEN"}),
			item(2, "Controller", forge.Blocker{Repo: "o/r", Issue: 3, State: "OPEN"}),
			item(3, "Controller"),
			item(5, "Controller"),
			item(6, "Done", forge.Blocker{Repo: "o/r", Issue: 5, State: "OPEN"}),
		},
		in: forge.PrioInputs{
			Issues: map[int]int{1: 10, 2: 20, 3: 0, 5: 0, 6: 10},
			Milestones: []forge.Milestone{
				{Number: 10, Title: "M10", State: "open", Description: "Doel.\nPriority: 1"},
				{Number: 20, Title: "M20", State: "open", Description: "Priority: 2"},
			},
		},
	}
}

// prioComplete is the gather of f: Prepare, then Complete.
func prioComplete(f *prioFake) (Snapshot, error) {
	pre, err := Prepare(context.Background(), f, testRepo, nil, nil, nil, ToDoProbe{})
	if err != nil {
		return Snapshot{}, err
	}
	return Complete(context.Background(), f, pre, NewTrust(f, nil), "lh-bot", io.Discard, time.Time{})
}

// The precheck runs on every tick, also a quiet one: it must not read the weights.
func TestPrepareReadsNoPrioInputs(t *testing.T) {
	t.Parallel()
	f := prioBoard()
	if _, err := Prepare(context.Background(), f, testRepo, nil, nil, nil, ToDoProbe{}); err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if f.calls != 0 {
		t.Errorf("PrioInputs calls in Prepare = %d, want 0", f.calls)
	}
}

func TestCompleteSetsPrioWeight(t *testing.T) {
	t.Parallel()
	f := prioBoard()
	snap, err := prioComplete(f)
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	got := map[int]float64{}
	for _, it := range snap.Items {
		got[it.Issue] = it.PrioWeight
	}
	if want := map[int]float64{1: 2, 2: 3, 3: 5, 5: 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("PrioWeight per item = %v, want %v", got, want)
	}
	if f.calls != 1 {
		t.Errorf("PrioInputs calls = %d, want 1", f.calls)
	}
}

func TestCompletePrioInputsErrorFails(t *testing.T) {
	t.Parallel()
	f := prioBoard()
	boom := errors.New("boom")
	f.err = boom
	if _, err := prioComplete(f); !errors.Is(err, boom) {
		t.Errorf("Complete with a failing PrioInputs = %v; want the error, not weight 0", err)
	}
}

// A repo without items has nothing to order: Complete reads no weights.
func TestCompleteWithoutItemsReadsNoPrioInputs(t *testing.T) {
	t.Parallel()
	f := prioBoard()
	for i := range f.board {
		f.board[i].Status = "Done"
	}
	if _, err := prioComplete(f); err != nil {
		t.Fatalf("gather: %v", err)
	}
	if f.calls != 0 {
		t.Errorf("PrioInputs calls without items = %d, want 0", f.calls)
	}
}

func TestWeights(t *testing.T) {
	t.Parallel()
	in := forge.PrioInputs{
		Issues:     map[int]int{1: 10, 2: 20, 3: 0},
		Milestones: []forge.Milestone{{Number: 10, Description: "Priority: 1"}, {Number: 20, Description: "Priority: 2"}, {Number: 30}},
	}
	got := Weights(in, map[int][]int{1: {2}, 2: {9}}, nil)
	// #2: 1 + #1's 2; #9 is not an open issue and counts for nothing.
	if want := map[int]float64{1: 2, 2: 3, 3: 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("Weights = %v, want %v", got, want)
	}
}

// The weight is derived from what the fingerprint already holds plus the milestones; it must not
// make a quiet tick look changed.
func TestFingerprintIgnoresPrioWeight(t *testing.T) {
	t.Parallel()
	a := Pre{Items: []Item{{Issue: 1, Status: "Controller"}}}
	b := Pre{Items: []Item{{Issue: 1, Status: "Controller", PrioWeight: 7}}}
	if Fingerprint(a) != Fingerprint(b) {
		t.Error("PrioWeight changed the fingerprint")
	}
}

// Classification: contract. Fails when Prepare/Complete stop passing blocked_external (by the
// repo's label name) from the board items to Weights: #2 carries it, #3 waits on #1 and #2, #4 on
// #1, so #2 gets all of #3's value and #1 nothing of it (table of TestWeightsExternalTable).
func TestCompleteWeightsStuckWork(t *testing.T) {
	t.Parallel()
	blocker := func(n int) forge.Blocker { return forge.Blocker{Repo: "o/r", Issue: n, State: "OPEN"} }
	item := func(n int, labels []string, blockers ...forge.Blocker) forge.BoardItem {
		return forge.BoardItem{ItemID: "I", Repo: "o/r", Issue: n, Title: "Issue", IssueState: "OPEN",
			Status: "Controller", BlockedBy: blockers, Labels: labels}
	}
	f := &prioFake{
		board: []forge.BoardItem{
			item(1, nil),
			item(2, []string{testLabels.BlockedExternal}),
			item(3, nil, blocker(1), blocker(2)),
			item(4, nil, blocker(1)),
		},
		in: forge.PrioInputs{
			Issues:     map[int]int{1: 10, 2: 10, 3: 10, 4: 10},
			Milestones: []forge.Milestone{{Number: 10, Title: "M10", State: "open", Description: "Priority: 1"}},
		},
	}
	repo := testRepo
	repo.Labels = testLabels
	pre, err := Prepare(context.Background(), f, repo, nil, nil, nil, ToDoProbe{})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	snap, err := Complete(context.Background(), f, pre, NewTrust(f, nil), "lh-bot", io.Discard, time.Time{})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	got := map[int]float64{}
	for _, it := range snap.Items {
		got[it.Issue] = it.PrioWeight
	}
	if want := map[int]float64{1: 2, 2: 2, 3: 1, 4: 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("PrioWeight per item = %v, want %v", got, want)
	}
}

// Classification: pure-logic with a fake forge. Fails when Complete stops setting OpenMilestone
// or RepoMilestones, sets OpenMilestone for an issue without an open milestone, or sets either
// when the repo has no milestones.
func TestCompleteSetsMilestoneFacts(t *testing.T) {
	t.Parallel()
	type facts struct{ open, repo bool }
	read := func(f *prioFake) map[int]facts {
		snap, err := prioComplete(f)
		if err != nil {
			t.Fatalf("gather: %v", err)
		}
		got := map[int]facts{}
		for _, it := range snap.Items {
			got[it.Issue] = facts{it.OpenMilestone, it.RepoMilestones}
		}
		return got
	}
	got := read(prioBoard())
	// #1 and #2 are in open milestones, #3 and #5 are in none.
	want := map[int]facts{1: {true, true}, 2: {true, true}, 3: {false, true}, 5: {false, true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("facts with milestones = %v, want %v", got, want)
	}
	f := prioBoard()
	f.in = forge.PrioInputs{Issues: map[int]int{1: 0, 2: 0, 3: 0, 5: 0, 6: 0}, Milestones: []forge.Milestone{}}
	got = read(f)
	want = map[int]facts{1: {}, 2: {}, 3: {}, 5: {}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("facts without milestones = %v, want %v", got, want)
	}
}
