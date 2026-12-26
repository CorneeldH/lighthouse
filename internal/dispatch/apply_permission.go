package dispatch

// This file applies KindPermissionDecide: the judge of the permission point says whether a run may
// get the allow rule for one tool on one path. Until that judge is wired, the action fails closed.

import "context"

// permissionDecide applies a KindPermissionDecide. With no judge yet it fails closed: the prompt
// goes to the human as the stopping hands question rule 16 asks without the point, never with an
// allow rule. The worktree is dropped: on a hands question it names a candidate for a missing path.
func (ap applier) permissionDecide(ctx context.Context, a Action) error {
	h := a
	h.Kind, h.Outcome, h.Worktree = KindHandsQuestion, "", ""
	return ap.applyHandsQuestion(ctx, h)
}
