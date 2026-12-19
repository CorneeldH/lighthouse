package dispatch

import (
	"context"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// statusDone is the status of a closed issue: never a label in label mode.
const statusDone = "Done"

// ClosedItem is a closed issue of a repo in label mode that still carries a status label: nothing
// on the forge removes that label when an issue closes, and a reopened issue would be back in its
// old status. Labels are its status labels, in the order of repoconfig.Labels.Status.
type ClosedItem struct {
	Issue  int      `json:"issue"`
	ItemID string   `json:"item_id"`
	Labels []string `json:"labels"`
}

// closedLabelled is every closed issue of repo on board (Status Done) that carries a status label,
// sorted by issue; nil when there is none. Only label mode has them: on a board the project
// automation moves a closed item to Done, and a label is no status there.
func closedLabelled(board []forge.BoardItem, repo repoconfig.Repo) []ClosedItem {
	if !repo.LabelStatus() {
		return nil
	}
	var out []ClosedItem
	for _, bi := range board {
		if bi.Repo != repo.Slug || bi.Issue <= 0 || bi.Status != statusDone {
			continue
		}
		if labels := issuestate.StatusLabels(bi.Labels, repo.Labels); len(labels) > 0 {
			out = append(out, ClosedItem{Issue: bi.Issue, ItemID: bi.ItemID, Labels: labels})
		}
	}
	slices.SortFunc(out, func(x, y ClosedItem) int { return x.Issue - y.Issue })
	return out
}

// decideStatusCleanup plans a status_cleanup for every closed issue of a repo in label mode that
// still carries a status label (RepoInput.Closed). It covers a merge by a human and an issue
// closed by hand, which no run of the tick sees.
func decideStatusCleanup(repo RepoInput) []planned {
	if !repo.LabelStatus {
		return nil
	}
	var out []planned
	for _, c := range repo.Closed {
		out = append(out, planned{Action: Action{Kind: KindStatusCleanup, Repo: repo.Snapshot.Repo, Issue: c.Issue,
			ItemID: c.ItemID}})
	}
	return out
}

// cleanStatus removes every status label of the issue of a (SetStatus Done). A failure is no
// action error: it goes to the log, and the repo keeps no fingerprint (Result.Retry), so the next
// tick plans the cleanup again.
func (ap applier) cleanStatus(ctx context.Context, a Action, res *Result) {
	if err := ap.setStatus(ctx, a, statusDone); err != nil {
		ap.logf("%s#%d: status label not removed: %s", a.Repo, a.Issue, logLine(err.Error()))
		res.retry(a.Repo)
	}
}
