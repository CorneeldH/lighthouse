package pusher

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/protocol"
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
	// base and tree are M and T: the default branch as measured and the tree the squash brings.
	base, tree string
	// class and floorRed are the floor of a deviation: what Policy and Lint found at T for the
	// deviating paths. Unset without a deviation.
	class    Class
	floorRed *Red
	// uncovered is a yes whose Question did not show what lands now (covered): noBase when the row
	// has no usable base, else changed names the paths whose versions differ from the Question's.
	uncovered bool
	noBase    bool
	changed   []string
}

// reviewed is a deviation that needs the review: a workflow lands otherwise than reviewed, and it
// is not only post-merge (or gone in T) with a green floor. A red floor counts, it is asked.
func (c checked) reviewed() bool {
	return len(c.res.Deviating) > 0 && (c.floorRed != nil || c.class == PreMerge)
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
	case m.approved && c.floorRed != nil:
		// A yes lifts no floor: policy and lint ran again on T, and a red one is a Returned.
		return "", true, m.ask(ctx, *c.floorRed)
	case c.uncovered:
		return "", true, m.deviated(ctx, c)
	}
	stop, err = m.settle(ctx, c)
	return c.url, stop, err
}

// deviated is the Returned for a row that carries a human yes that does not cover what lands: main
// changed the workflows after the Question (the paths whose versions differ), or the row has no base
// to compare with. That yes has no review of this version behind it.
func (m *merging) deviated(ctx context.Context, c checked) error {
	key := "question_merge_changed_after"
	if c.noBase {
		key = "question_merge_no_base"
	}
	why := protocol.Heading(key, m.req.Language)
	if len(c.changed) > 0 {
		why += ":\n" + strings.Join(c.changed, "\n")
	}
	return m.ask(ctx, Red{StepChanged, why})
}

// afterMeasure is what the merge step does under the lock once it measured ms: the floor on the
// deviating paths, and the diff M..T for whoever decides (workflowDiffAll, deletions included).
// A floor that could not run is the returned Red, a failure; a red floor stays in c.
func (m *merging) afterMeasure(ctx context.Context, ms measured, c *checked) *Red {
	if len(c.res.Deviating) > 0 {
		c.class, c.floorRed = m.floor(ctx, ms)
		if c.floorRed != nil && strings.HasPrefix(c.floorRed.Why, couldNotCheck) {
			return c.floorRed
		}
	}
	if red := m.cover(ctx, ms, c); red != nil {
		return red
	}
	if !m.wantsDiff() && (m.approved || !c.reviewed()) {
		return nil
	}
	diff, err := workflowDiffAll(ctx, m.req, Checked{MergeBase: ms.M, SHA: ms.T})
	if err != nil {
		return &Red{StepReview, couldNotCheck + " the workflow diff: " + err.Error()}
	}
	c.diff = diff
	return nil
}

// cover marks c.uncovered for a yes on any deviation with a green floor when the Question did not
// show what lands now. A yes lifts no floor, so a red floor is left to prepare.
func (m *merging) cover(ctx context.Context, ms measured, c *checked) *Red {
	if !m.approved || c.floorRed != nil || len(c.res.Deviating) == 0 {
		return nil
	}
	changed, known, err := m.covered(ctx, ms, m.base)
	if err != nil {
		return &Red{StepChanged, couldNotCheck + " " + err.Error()}
	}
	c.uncovered, c.noBase, c.changed = !known || len(changed) > 0, !known, changed
	return nil
}

// covered compares what lands as the Question showed it with what lands now: the paths whose
// version in M or in T differs between (base, the squash of the head onto it) and (M, T), sorted;
// none means covered. known is false for a base that is empty, no full SHA or not in the clone: it
// covers nothing. A git failure is an error.
func (m *merging) covered(ctx context.Context, ms measured, base string) (changed []string, known bool, err error) {
	clone := m.req.CloneDir
	if known, err := knownCommit(ctx, clone, base); !known || err != nil {
		return nil, false, err
	}
	oldT, conflict, err := mergeTree(ctx, clone, base, m.head)
	if err != nil {
		return nil, false, err
	}
	if conflict {
		return nil, false, nil
	}
	was, err := landingVersions(ctx, clone, base, oldT)
	if err != nil {
		return nil, false, err
	}
	now, err := landingVersions(ctx, clone, ms.M, ms.T)
	if err != nil {
		return nil, false, err
	}
	return differing(was, now), true, nil
}

// knownCommit is whether rev is a full SHA of a commit the clone has. Only "not there" is false:
// any other git failure is an error.
func knownCommit(ctx context.Context, clone, rev string) (bool, error) {
	if !fullSHA.MatchString(rev) {
		return false, nil
	}
	_, code, err := runGitStatus(ctx, clone, nil, "rev-parse", "--verify", "-q", rev+"^{commit}")
	if code == 1 {
		return false, nil
	}
	return err == nil, err
}

// differing is the sorted paths whose versions differ between was and now, or that are in one only.
func differing(was, now map[string]pathVersions) []string {
	var changed []string
	for p, v := range now {
		if old, in := was[p]; !in || old != v {
			changed = append(changed, p)
		}
	}
	for p := range was {
		if _, in := now[p]; !in {
			changed = append(changed, p)
		}
	}
	sort.Strings(changed)
	return changed
}

// pathVersions is a path's entry in main and in the squash.
type pathVersions struct{ inMain, inTree treeEntry }

// landingVersions lists the paths under .github/workflows/ that differ between main and tree, with
// their version in both.
func landingVersions(ctx context.Context, clone, main, tree string) (map[string]pathVersions, error) {
	inMain, err := treeEntries(ctx, clone, main, true, []string{workflowDir})
	if err != nil {
		return nil, err
	}
	inTree, err := treeEntries(ctx, clone, tree, true, []string{workflowDir})
	if err != nil {
		return nil, err
	}
	landing := map[string]pathVersions{}
	for p, e := range inMain {
		if inTree[p] != e {
			landing[p] = pathVersions{e, inTree[p]}
		}
	}
	for p, e := range inTree {
		if _, in := inMain[p]; !in {
			landing[p] = pathVersions{treeEntry{}, e}
		}
	}
	return landing, nil
}

// floor runs Policy and Lint on T for the deviating paths, as Checked{MergeBase: M, SHA: T}. A red
// step is the Red; so is a path that cannot be read. The class is pre-merge unless every
// deviating path is gone in T or a workflow that runs only post-merge: a script or a file in a
// subdirectory of .github/workflows/ is pre-merge, which Policy does not see.
func (m *merging) floor(ctx context.Context, ms measured) (class Class, red *Red) {
	paths := make([]string, len(ms.Result.Deviating))
	for i, d := range ms.Result.Deviating {
		paths[i] = d.Path
	}
	class, red = m.checkChange(ctx, Checked{MergeBase: ms.M, SHA: ms.T, Files: paths})
	if red != nil || class == PreMerge {
		return class, red
	}
	// The paths come from the branch and never reach git: T is listed once and they are looked up.
	tree, err := treeEntries(ctx, m.req.CloneDir, ms.T, true, []string{workflowDir})
	if err != nil {
		return PreMerge, &Red{StepPolicy, couldNotCheck + " " + err.Error()}
	}
	for _, p := range paths {
		if _, present := tree[p]; present && !isWorkflow(p) {
			return PreMerge, nil
		}
	}
	return class, nil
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
