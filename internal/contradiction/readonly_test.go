package contradiction

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// Classification: io (forge). These tests fail when layer 1 writes anything to the forge, and
// when a finding outlives the repair of the forge (a finding is measured fresh, never kept).

// writeCounter implements every write method of forge.Forge and counts the calls; the reads come
// from the embedded loadFake. API counts too: it can carry any verb.
type writeCounter struct {
	*loadFake
	mu    sync.Mutex
	calls []string
}

func (w *writeCounter) hit(name string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.calls = append(w.calls, name)
}

func (w *writeCounter) writes() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.calls)
}

func (w *writeCounter) CreateComment(context.Context, int, string) (protocol.Comment, error) {
	w.hit("CreateComment")
	return protocol.Comment{}, nil
}
func (w *writeCounter) Acknowledge(context.Context, int, int64) error {
	w.hit("Acknowledge")
	return nil
}
func (w *writeCounter) MergePR(context.Context, int, string) error { w.hit("MergePR"); return nil }
func (w *writeCounter) RerunJob(context.Context, int, string, string) error {
	w.hit("RerunJob")
	return nil
}
func (w *writeCounter) DeleteBranch(context.Context, string) error { w.hit("DeleteBranch"); return nil }
func (w *writeCounter) EnableSecurity(context.Context, forge.SecurityRequest) error {
	w.hit("EnableSecurity")
	return nil
}
func (w *writeCounter) AddToBoard(context.Context, int) (forge.BoardItem, error) {
	w.hit("AddToBoard")
	return forge.BoardItem{}, nil
}
func (w *writeCounter) SetStatus(context.Context, forge.BoardItem, string) error {
	w.hit("SetStatus")
	return nil
}
func (w *writeCounter) CreateIssue(context.Context, forge.NewIssue) (forge.Issue, error) {
	w.hit("CreateIssue")
	return forge.Issue{}, nil
}
func (w *writeCounter) CreateAdvisory(context.Context, forge.NewAdvisory) (forge.Advisory, error) {
	w.hit("CreateAdvisory")
	return forge.Advisory{}, nil
}
func (w *writeCounter) EditIssue(context.Context, int, forge.IssueEdit) (forge.Issue, error) {
	w.hit("EditIssue")
	return forge.Issue{}, nil
}
func (w *writeCounter) CreateChange(context.Context, forge.NewPR) (forge.Change, error) {
	w.hit("CreateChange")
	return forge.Change{}, nil
}
func (w *writeCounter) CreateChangeComment(context.Context, int, string) (protocol.Comment, error) {
	w.hit("CreateChangeComment")
	return protocol.Comment{}, nil
}
func (w *writeCounter) CreateMilestone(context.Context, string, string) (forge.Milestone, error) {
	w.hit("CreateMilestone")
	return forge.Milestone{}, nil
}
func (w *writeCounter) EditMilestone(context.Context, int, *string, *string, *string) (forge.Milestone, error) {
	w.hit("EditMilestone")
	return forge.Milestone{}, nil
}
func (w *writeCounter) CreateLabel(context.Context, string, string) error {
	w.hit("CreateLabel")
	return nil
}
func (w *writeCounter) DeleteLabel(context.Context, string) error { w.hit("DeleteLabel"); return nil }
func (w *writeCounter) RenameLabel(context.Context, string, string) error {
	w.hit("RenameLabel")
	return nil
}
func (w *writeCounter) AddBlocker(context.Context, int, int) error { w.hit("AddBlocker"); return nil }
func (w *writeCounter) API(context.Context, forge.APIRequest) ([]byte, error) {
	w.hit("API")
	return nil, nil
}
func (w *writeCounter) UpdateIssueBody(context.Context, int, string) error {
	w.hit("UpdateIssueBody")
	return nil
}
func (w *writeCounter) CloseIssue(context.Context, int, string) error {
	w.hit("CloseIssue")
	return nil
}
func (w *writeCounter) ReopenIssue(context.Context, int, string) error {
	w.hit("ReopenIssue")
	return nil
}
func (w *writeCounter) CreatePR(context.Context, forge.NewPR) (forge.PR, error) {
	w.hit("CreatePR")
	return forge.PR{}, nil
}
func (w *writeCounter) UpdatePRBody(context.Context, int, string) error {
	w.hit("UpdatePRBody")
	return nil
}
func (w *writeCounter) UpdatePRTitle(context.Context, int, string) error {
	w.hit("UpdatePRTitle")
	return nil
}
func (w *writeCounter) ClosePR(context.Context, int, string) error { w.hit("ClosePR"); return nil }

// brokenRepo is a repo with a finding for each of the two label directions: issue 1 has the
// wait label and no relation, issue 2 has an open blocker and no label. Issue 3 is on
// Controller with a block, which makes Load read the comments to see who parked it.
func brokenRepo() *loadFake {
	return &loadFake{
		kind: kindGitHub,
		plan: forge.Planning{Issues: []forge.PlanIssue{planIssue(1, lblWait), planIssue(2), planIssue(3, lblWait)}},
		board: []forge.BoardItem{
			boardItem(1, "To do", []string{lblWait}),
			boardItem(2, "To do", nil, open(9)),
			boardItem(3, "Controller", []string{lblWait}, open(9)),
		},
	}
}

func countingSource(w *writeCounter) Source {
	s := source(w.loadFake)
	s.Forge = w
	s.OpenRuns = func(context.Context) (map[int]bool, error) { return map[int]bool{}, nil }
	s.OwnParked = func(ctx context.Context, issue int, _ time.Time) (bool, error) {
		_, err := w.Comments(ctx, issue)
		return false, err
	}
	return s
}

func TestLayer1WritesNothing(t *testing.T) {
	w := &writeCounter{loadFake: brokenRepo()}
	res, err := Load(context.Background(), []Source{countingSource(w)})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) == 0 {
		t.Fatalf("the fixture has no finding, so the test proves nothing: %+v", res)
	}
	if got := w.writes(); len(got) != 0 {
		t.Fatalf("layer 1 wrote to the forge: %v", got)
	}
	if w.commentCall == 0 {
		t.Fatal("the parked check did not read the comments, so that path is not covered")
	}
}

func TestLayer1FindingGoneAfterRepair(t *testing.T) {
	f := brokenRepo()
	w := &writeCounter{loadFake: f}
	before, err := Load(context.Background(), []Source{countingSource(w)})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(findingRules(before), []string{"blocked-without-relation", "relation-without-label", ruleActive}) {
		t.Fatalf("before = %v", findingRules(before))
	}
	// Repair by hand: remove the label of issue 1, put the label on issue 2, put issue 3 back on To do.
	f.plan.Issues[0].Labels = nil
	f.board[0].Labels = nil
	f.plan.Issues[1].Labels = []string{lblWait}
	f.board[1].Labels = []string{lblWait}
	f.board[2].Status = "To do"
	after, err := Load(context.Background(), []Source{countingSource(w)})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Findings) != 0 {
		t.Fatalf("after the repair: %+v, want none", after.Findings)
	}
}
