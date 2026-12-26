package cli

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// Classification: io (forge). This test fails when `lighthouse contradictions` writes anything
// to the forge, whatever it finds.

// cliWriteCounter implements every write method of forge.Forge and counts the calls; the reads come
// from the embedded contrFake. API counts too: it can carry any verb.
type cliWriteCounter struct {
	*contrFake
	mu    sync.Mutex
	calls []string
}

func (w *cliWriteCounter) hit(name string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.calls = append(w.calls, name)
}

func (w *cliWriteCounter) writes() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.calls)
}

func (w *cliWriteCounter) CreateComment(context.Context, int, string) (protocol.Comment, error) {
	w.hit("CreateComment")
	return protocol.Comment{}, nil
}
func (w *cliWriteCounter) Acknowledge(context.Context, int, int64) error {
	w.hit("Acknowledge")
	return nil
}
func (w *cliWriteCounter) MergePR(context.Context, int, string) error { w.hit("MergePR"); return nil }
func (w *cliWriteCounter) RerunJob(context.Context, int, string, string) error {
	w.hit("RerunJob")
	return nil
}
func (w *cliWriteCounter) DeleteBranch(context.Context, string) error {
	w.hit("DeleteBranch")
	return nil
}
func (w *cliWriteCounter) EnableSecurity(context.Context, forge.SecurityRequest) error {
	w.hit("EnableSecurity")
	return nil
}
func (w *cliWriteCounter) AddToBoard(context.Context, int) (forge.BoardItem, error) {
	w.hit("AddToBoard")
	return forge.BoardItem{}, nil
}
func (w *cliWriteCounter) SetStatus(context.Context, forge.BoardItem, string) error {
	w.hit("SetStatus")
	return nil
}
func (w *cliWriteCounter) CreateIssue(context.Context, forge.NewIssue) (forge.Issue, error) {
	w.hit("CreateIssue")
	return forge.Issue{}, nil
}
func (w *cliWriteCounter) CreateAdvisory(context.Context, forge.NewAdvisory) (forge.Advisory, error) {
	w.hit("CreateAdvisory")
	return forge.Advisory{}, nil
}
func (w *cliWriteCounter) EditIssue(context.Context, int, forge.IssueEdit) (forge.Issue, error) {
	w.hit("EditIssue")
	return forge.Issue{}, nil
}
func (w *cliWriteCounter) CreateChange(context.Context, forge.NewPR) (forge.Change, error) {
	w.hit("CreateChange")
	return forge.Change{}, nil
}
func (w *cliWriteCounter) CreateChangeComment(context.Context, int, string) (protocol.Comment, error) {
	w.hit("CreateChangeComment")
	return protocol.Comment{}, nil
}
func (w *cliWriteCounter) CreateMilestone(context.Context, string, string) (forge.Milestone, error) {
	w.hit("CreateMilestone")
	return forge.Milestone{}, nil
}
func (w *cliWriteCounter) EditMilestone(context.Context, int, *string, *string, *string) (forge.Milestone, error) {
	w.hit("EditMilestone")
	return forge.Milestone{}, nil
}
func (w *cliWriteCounter) CreateLabel(context.Context, string, string) error {
	w.hit("CreateLabel")
	return nil
}
func (w *cliWriteCounter) DeleteLabel(context.Context, string) error {
	w.hit("DeleteLabel")
	return nil
}
func (w *cliWriteCounter) RenameLabel(context.Context, string, string) error {
	w.hit("RenameLabel")
	return nil
}
func (w *cliWriteCounter) AddBlocker(context.Context, int, int) error {
	w.hit("AddBlocker")
	return nil
}
func (w *cliWriteCounter) API(context.Context, forge.APIRequest) ([]byte, error) {
	w.hit("API")
	return nil, nil
}
func (w *cliWriteCounter) UpdateIssueBody(context.Context, int, string) error {
	w.hit("UpdateIssueBody")
	return nil
}
func (w *cliWriteCounter) CloseIssue(context.Context, int, string) error {
	w.hit("CloseIssue")
	return nil
}
func (w *cliWriteCounter) ReopenIssue(context.Context, int, string) error {
	w.hit("ReopenIssue")
	return nil
}
func (w *cliWriteCounter) CreatePR(context.Context, forge.NewPR) (forge.PR, error) {
	w.hit("CreatePR")
	return forge.PR{}, nil
}
func (w *cliWriteCounter) UpdatePRBody(context.Context, int, string) error {
	w.hit("UpdatePRBody")
	return nil
}
func (w *cliWriteCounter) UpdatePRTitle(context.Context, int, string) error {
	w.hit("UpdatePRTitle")
	return nil
}
func (w *cliWriteCounter) ClosePR(context.Context, int, string) error { w.hit("ClosePR"); return nil }

func TestContradictionsWritesNothing(t *testing.T) {
	w := &cliWriteCounter{contrFake: &contrFake{blocked: true}}
	out, errOut, code := runContradictions(t, contrEnv(t, w, true))
	if code != exitFindings || !strings.Contains(out, contrRuleLine) {
		t.Fatalf("exit = %d, stdout %q, stderr %q: the fixture must give a finding", code, out, errOut)
	}
	if got := w.writes(); len(got) != 0 {
		t.Fatalf("lighthouse contradictions wrote to the forge: %v", got)
	}
}
