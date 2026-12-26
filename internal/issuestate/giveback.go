package issuestate

import (
	"context"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// ToDo is the board status an issue is given back to.
const ToDo = "To do"

// Returned is what Return did: the label edit, whether it landed (Labeled; false when Apply
// failed), and on the board the status before (From, EffectiveStatus) when the issue is on it.
type Returned struct {
	Label   LabelEdit
	Labeled bool
	From    string
	OnBoard bool
}

// Return gives issue nr back to a human: Apply with wantKey, then, when board is true, the
// status To do unless it is already To do. An issue that is not on the board gives OnBoard
// false and no error. The board Priority stays as it is.
func Return(ctx context.Context, f forge.Forge, nr int, wantKey string, l repoconfig.Labels, board bool) (Returned, error) {
	var r Returned
	var err error
	if r.Label, err = Apply(ctx, f, nr, wantKey, l); err != nil {
		return r, err
	}
	r.Labeled = true
	if !board {
		return r, nil
	}
	it, ok, err := f.IssueItem(ctx, nr)
	if err != nil || !ok {
		return r, err
	}
	r.OnBoard, r.From = true, it.EffectiveStatus()
	if r.From == ToDo {
		return r, nil
	}
	return r, f.SetStatus(ctx, it, ToDo)
}

// BlockedIssueKey is the key of the label that blocks an issue on another issue.
const BlockedIssueKey = keyBlockedIssue

// DemoteIfInProgress moves issue nr from In progress to To do after the blocked_issue label
// landed: an active blocker and In progress do not go together. Any other key, status (Controller
// too, #1156), a repo without status and an issue that is not on the board change nothing; moved
// is true only when the status was set. Call it after the label edit, so a failure here leaves
// the label in place.
func DemoteIfInProgress(ctx context.Context, f forge.Forge, nr int, wantKey string, _ repoconfig.Labels, board bool) (moved bool, err error) {
	if wantKey != keyBlockedIssue || !board {
		return false, nil
	}
	it, ok, err := f.IssueItem(ctx, nr)
	if err != nil || !ok || it.EffectiveStatus() != statusInProgress {
		return false, err
	}
	return true, f.SetStatus(ctx, it, ToDo)
}
