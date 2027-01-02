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
// stores and merges nothing, so the next tick decides on the new head. A no is recorded at once
// (recordAuto), which spends the head. A yes merges first, as the merge of an own PR does, and is
// recorded only once its outcome is final: merged, or refused by the forge (which spends the head,
// as NoteMergeFailed does for an own PR). A yes that did not reach a final outcome (head or base
// moved, a transient error) posts and stores nothing, so the next tick plans it again (the human
// answer and the rule are read again from the PR) and no Decision comment is posted twice.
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
	if a.Decision.Answer != decision.AnswerYes {
		return ap.recordAuto(ctx, f, a)
	}
	final, err := ap.mergeAutoPR(ctx, f, a, res)
	if err != nil || !final {
		return err
	}
	return ap.recordAuto(ctx, f, a)
}

// recordAuto posts the 🤖 Decision a.Decision on the PR and then stores it in pr_decisions for
// a.HeadSHA, which spends that head. A failed post stores nothing; a failed store after the post is
// an error, and the next tick may post the Decision once more.
func (ap applier) recordAuto(ctx context.Context, f forge.Forge, a Action) error {
	body := decision.RenderComment(*a.Decision, "", "", a.Language)
	if _, err := f.CreateChangeComment(ctx, a.PR, body); err != nil {
		return fmt.Errorf("post decision: %w", err)
	}
	return store.PutPRDecision(ctx, ap.env.DB, store.PRDecision{Repo: a.Repo, PR: a.PR, Head: a.HeadSHA,
		Point: decision.PointMergeAuto, Kind: string(a.AutoKind), Decision: *a.Decision, At: ap.env.Now()})
}

// mergeAutoPR squash-merges PR a.PR on a.HeadSHA. final is true when the outcome is one to record:
// merged, or refused by the forge (a log line). ErrHeadMoved, which the forge also gives when the
// base branch moved, is a deferral; any other error is returned. Neither is final: both retry.
func (ap applier) mergeAutoPR(ctx context.Context, f forge.Forge, a Action, res *Result) (final bool, err error) {
	err = f.MergePR(ctx, a.PR, a.HeadSHA)
	var refused *forge.MergeRefused
	switch {
	case errors.Is(err, forge.ErrHeadMoved):
		res.postpone(a, fmt.Sprintf("merge-auto of PR #%d skipped: head or base moved", a.PR))
		return false, nil
	case errors.As(err, &refused):
		ap.logf("%s: merge-auto of PR #%d refused: %s", subject(a), a.PR, logLine(refused.Message))
		return true, nil
	case err != nil:
		return false, fmt.Errorf("merge: %w", err)
	}
	ap.logf("%s: merged PR #%d on %s (merge-auto, %s)", subject(a), a.PR, a.HeadSHA, a.Decision.Decider)
	return true, nil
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
