package dispatch

import (
	"context"
	"errors"
	"fmt"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// applyAutoPR is the last part of apply's dispatch on a.Kind: the actions of merge-auto.
func (ap applier) applyAutoPR(ctx context.Context, a Action, res *Result) error {
	switch a.Kind {
	case KindMergeAuto:
		return ap.mergeAuto(ctx, a, res)
	case KindAutoPRQuestion:
		return ap.autoPRQuestion(ctx, a)
	}
	return fmt.Errorf("unknown action kind %q", a.Kind)
}

// autoPRQuestion posts the merge-auto Question about PR a.PR on a.HeadSHA on the PR. A failed post
// is an error; the next tick asks again, since no Question stands on the head.
func (ap applier) autoPRQuestion(ctx context.Context, a Action) error {
	if a.Decision == nil {
		return fmt.Errorf("%s: merge-auto question without a decision", subject(a))
	}
	if _, err := ap.env.Forge(a.Repo).CreateChangeComment(ctx, a.PR, renderDecisionsQuestion(a)); err != nil {
		return fmt.Errorf("post: %w", err)
	}
	return nil
}

// mergeAuto carries out the decision a.Decision on automatic PR a.PR: it measures the head first,
// and a head that is no longer a.HeadSHA (or a PR that is no longer open) is a deferral that posts,
// stores and merges nothing, so the next tick decides on the new head. Then it posts the 🤖
// Decision on the PR and stores it in pr_decisions for this head (which spends the head: a failed
// merge is not tried again on it), and for a yes squash-merges the PR on a.HeadSHA. A failed post
// stores and merges nothing.
func (ap applier) mergeAuto(ctx context.Context, a Action, res *Result) error {
	if a.Decision == nil {
		return fmt.Errorf("%s: merge-auto without a decision", subject(a))
	}
	f := ap.env.Forge(a.Repo)
	moved, err := autoHeadMoved(ctx, f, a)
	if err != nil {
		return err
	}
	if moved {
		res.postpone(a, fmt.Sprintf("merge-auto of PR #%d skipped: head moved", a.PR))
		return nil
	}
	body := decision.RenderComment(*a.Decision, "", "", a.Language)
	if _, err := f.CreateChangeComment(ctx, a.PR, body); err != nil {
		return fmt.Errorf("post decision: %w", err)
	}
	err = store.PutPRDecision(ctx, ap.env.DB, store.PRDecision{Repo: a.Repo, PR: a.PR, Head: a.HeadSHA,
		Point: decision.PointMergeAuto, Kind: string(a.AutoKind), Decision: *a.Decision, At: ap.env.Now()})
	if err != nil || a.Decision.Answer != decision.AnswerYes {
		return err
	}
	return ap.mergeAutoPR(ctx, f, a, res)
}

// mergeAutoPR squash-merges PR a.PR on a.HeadSHA: a head that moved in between is a deferral, a
// merge the forge refuses a log line (the decision stays stored on the head).
func (ap applier) mergeAutoPR(ctx context.Context, f forge.Forge, a Action, res *Result) error {
	err := f.MergePR(ctx, a.PR, a.HeadSHA)
	var refused *forge.MergeRefused
	switch {
	case errors.Is(err, forge.ErrHeadMoved):
		res.postpone(a, fmt.Sprintf("merge-auto of PR #%d skipped: head moved", a.PR))
		return nil
	case errors.As(err, &refused):
		ap.logf("%s: merge-auto of PR #%d refused: %s", subject(a), a.PR, logLine(refused.Message))
		return nil
	case err != nil:
		return fmt.Errorf("merge: %w", err)
	}
	ap.logf("%s: merged PR #%d on %s (merge-auto, %s)", subject(a), a.PR, a.HeadSHA, a.Decision.Decider)
	return nil
}

// autoHeadMoved measures the head of PR a.PR on its branch right before the merge: moved is true
// when the PR is no longer open there on a.HeadSHA.
func autoHeadMoved(ctx context.Context, f forge.Forge, a Action) (moved bool, err error) {
	prs, err := f.BranchPRs(ctx, a.Branch)
	if err != nil {
		return false, fmt.Errorf("measure head: %w", err)
	}
	for _, pr := range prs {
		if pr.Number == a.PR && prOpen(pr) && pr.HeadSHA == a.HeadSHA {
			return false, nil
		}
	}
	return true, nil
}
