package pusher

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workflowguard"
)

// measured is what the merge step measured under the clone lock.
type measured struct {
	M, T   string // origin/<default> and the tree of the squash of the head onto it
	Result workflowguard.Result
}

// checked is the outcome of the checks of Merge: the PR's URL, what the squash brings into the
// default branch, and the workflow diff when the decision or a deviation needs it.
type checked struct {
	url  string
	diff string
	res  workflowguard.Result
}

// couldNotCheck is the prefix of a Red whose cause is a failure of the pusher, not a verdict.
const couldNotCheck = "COULD NOT CHECK:"

// storing turns a Red that is a failure (the lock, the clone, the fetch, or anything that could not
// be checked; every StepClone Red counts) into an error: Merge then closes its row as start_failed, so the tick gives it a second
// attempt. Any other Red is a verdict and stays one.
func storing(red *Red) (*Red, error) {
	if red != nil && (red.Step == StepClone || strings.HasPrefix(red.Why, couldNotCheck)) {
		return nil, errors.New(red.Why)
	}
	return red, nil
}

// fail closes the row as start_failed with cause as its reason and posts nothing: the tick starts
// a row whose every attempt failed once more, and gives the issue back after the second.
func (m *merging) fail(ctx context.Context, cause string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), postTimeout)
	defer cancel()
	if m.handedBack(ctx) {
		return fmt.Errorf("pusher: run %d was handed back: it failed with: %s", m.req.RunID, cause)
	}
	reason := capRunes(scrubText(strings.TrimSpace(cause), scrubList(m.scrub())), maxProse)
	return runs.Release(ctx, m.deps.DB, m.req.RunID, runs.StartFailed, reason, m.deps.Now())
}

// prepare runs the checks of Merge and what follows them until the merge may start. stop: Merge
// ends here with err (a failure, a Returned, the Question or the posted decision).
func (m *merging) prepare(ctx context.Context) (url string, stop bool, err error) {
	c, red, err := m.check(ctx)
	switch {
	case err != nil:
		return "", true, m.fail(ctx, err.Error())
	case red != nil:
		return "", true, m.ask(ctx, *red)
	case len(c.res.Deviating) > 0:
		return "", true, m.deviated(ctx, c)
	}
	stop, err = m.settle(ctx, c.diff)
	return c.url, stop, err
}

// deviated is the outcome of a squash that brings a workflow into the default branch otherwise
// than reviewed: the merge Question. A row that carries a human yes has no review of this version
// behind it, so that one is a Returned.
func (m *merging) deviated(ctx context.Context, c checked) error {
	if m.approved {
		var paths []string
		for _, d := range c.res.Deviating {
			paths = append(paths, d.Path+" ("+d.Reason+")")
		}
		return m.ask(ctx, Red{StepAncestry, "the squash brings in workflows that were not reviewed as they land:\n" + strings.Join(paths, "\n")})
	}
	return m.askMerge(ctx, "", nil, c.diff)
}

// measure measures, in the fetched clone and under the lock, what squashing head onto the default
// branch brings in, against pushed, the last SHA the pusher pushed. A Red is a verdict of the
// measurement (the squash conflicts); an error is a failure.
func (m *merging) measure(ctx context.Context, pushed string) (measured, *Red, error) {
	clone := m.req.CloneDir
	out, err := runGit(ctx, clone, nil, "rev-parse", "--verify", "-q", "refs/remotes/origin/"+m.req.Default+"^{commit}")
	if err != nil {
		return measured{}, nil, fmt.Errorf("the default branch %s: %w", m.req.Default, err)
	}
	ms := measured{M: strings.TrimSpace(out)}
	tree, conflict, err := mergeTree(ctx, clone, ms.M, m.head)
	switch {
	case err != nil:
		return measured{}, nil, err
	case conflict:
		return measured{}, &Red{StepMerge, fmt.Sprintf("the squash of PR #%d onto %s conflicts", m.pr, m.req.Default)}, nil
	}
	ms.T = tree
	git := func(args ...string) (string, error) { return runGit(ctx, clone, nil, args...) }
	if ms.Result, err = workflowguard.Landing(git, pushed, m.head, ms.M, ms.T); err != nil {
		return measured{}, nil, err
	}
	return ms, nil, nil
}

// askOrFail is the end of a Red of the merge itself: a failure to check (the PR read again before
// the second try) closes the row as start_failed, any other Red is a Returned.
func (m *merging) askOrFail(ctx context.Context, red *Red) error {
	verdict, err := storing(red)
	if err != nil {
		return m.fail(ctx, err.Error())
	}
	return m.ask(ctx, *verdict)
}
