package dispatch

import (
	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
)

const (
	// KindMergeAuto carries the decision Decision on automatic PR PR at HeadSHA (of kind AutoKind,
	// on Branch): apply measures the head again; a yes squash-merges PR on HeadSHA, a no merges
	// nothing; a final outcome (a no, a merge, a refused merge) is posted as the 🤖 Decision on the
	// PR and stored in pr_decisions (applier.mergeAuto). No run, no issue.
	KindMergeAuto Kind = "merge_auto"
	// KindAutoPRQuestion posts the merge-auto Question (Decision, the asked record) about automatic
	// PR PR on HeadSHA on the PR itself; the answer is read from the PR's comments (AutoPRAnswer).
	KindAutoPRQuestion Kind = "auto_pr_question"
)

// autoCtx is one automatic PR of a repo in one tick, with the kind ClassifyPR gave it.
type autoCtx struct {
	in   Input
	repo RepoInput
	pr   forge.PR
	kind decision.PRKind
}

// decideAutoPRs plans the decision point merge-auto for the automatic PRs of repo
// (Snapshot.AutoPRs): per PR at most one Question or one KindMergeAuto. A PR on the branch of any
// runs row (open or closed) or held by an item or an open scheduled run is never one, whatever the
// collected list says: the list may come from an older history.
func decideAutoPRs(in Input, repo RepoInput) []planned {
	ran := map[string]bool{}
	for _, r := range repo.History {
		ran[r.Branch] = true
	}
	for _, r := range repo.Snapshot.OpenRuns {
		ran[r.Branch] = true
	}
	known := knownPRs(Pre{Items: repo.Snapshot.Items, ScheduledPRs: repo.Snapshot.ScheduledPRs})
	var out []planned
	for _, pr := range repo.Snapshot.AutoPRs {
		if ran[pr.HeadRef] || known[pr.Number] {
			continue
		}
		if a, ok := autoPRAction(in, repo, pr); ok {
			out = append(out, planned{Action: a})
		}
	}
	return out
}

// autoPRAction is the action of merge-auto for pr: none without a kind, without a setting for that
// kind (a kind takes part only when [decisions.merge-auto.<kind>] names it), or while the PR cannot
// merge (autoReady). A rule decider says yes to a PR that does not widen [decisions]; any other
// PR goes to a human.
func autoPRAction(in Input, repo RepoInput, pr forge.PR) (Action, bool) {
	kind, ok := decision.ClassifyPR(pr.Author, pr.HeadRef, pr.CrossRepo, repo.Bots)
	if !ok {
		return Action{}, false
	}
	decider, set := repo.AutoDeciders[kind]
	c := autoCtx{in: in, repo: repo, pr: pr, kind: kind}
	if !set || !c.ready() {
		return Action{}, false
	}
	if decider == decision.KindRule && !pr.WidensDecisions {
		return c.merge(decision.Decision{Point: decision.PointMergeAuto, Object: c.object(),
			Answer: decision.AnswerYes, Decider: decision.KindRule})
	}
	return c.human()
}

// ready reports whether tick may decide on the PR now, with the requirements of mergeReady that
// hold without a run: [decisions] readable, the PR open, no draft, mergeable and green on its
// measured head, without an open roborev review, a brake that is not paused, a widening the tick
// could measure on a branch it could measure (measured), and no decision stored for this head yet (a stored no, merge or refused merge
// spends the head; a yes whose merge did not finish is not stored and comes again).
func (c autoCtx) ready() bool {
	_, spent := c.repo.PRDecisions[PRKey{PR: c.pr.Number, Head: c.pr.HeadSHA}]
	return c.repo.DecisionsErr == "" && MergeCandidate(c.pr) && c.pr.Roborev != forge.RoborevOpen &&
		(c.in.Brake == nil || !c.in.Brake.Paused) && !c.pr.WideningUnknown && !spent && c.measured()
}

// measured reports whether the tick could measure the PR at all: a branch git may see (validBranch)
// and a commit SHA as head. The widening of [decisions] and the merge order paths are measured only
// on such a branch (cli measurable), so a PR on any other branch (a scoped npm package's Dependabot
// branch holds "@") carries neither WidensDecisions nor an unknown flag: it is never decided,
// fail-closed, rather than merged unmeasured.
func (c autoCtx) measured() bool {
	return validBranch(c.pr.HeadRef) && hexSHA.MatchString(c.pr.HeadSHA)
}

// human is the human side: the answer to the Question on the current head is decided (a yes merges,
// a no is recorded); an answer to an older head does not count, so the PR is asked again on its
// head unless that Question is open already.
func (c autoCtx) human() (Action, bool) {
	if d, _, ok := AutoPRAnswer(c.repo.Snapshot, c.pr); ok && d.Object == c.object() {
		return c.merge(d)
	}
	q, asked := autoPRQuestion(c.repo.Snapshot.AutoPRComments[c.pr.Number], c.repo.Snapshot.TokenLogin, c.pr.Number)
	if asked && q.Header.Fields["head"] == c.pr.HeadSHA {
		return Action{}, false
	}
	a := c.base(KindAutoPRQuestion)
	a.Decision = &decision.Decision{Point: decision.PointMergeAuto, Object: c.object(), Decider: decision.KindHuman}
	return a, true
}

// merge is the KindMergeAuto of decision d. A yes merges only through the order gate of [merge]
// ordered_paths, taken here and not before the Question; a no merges nothing and takes no claim.
func (c autoCtx) merge(d decision.Decision) (Action, bool) {
	if d.Answer == decision.AnswerYes && !orderGate(c.repo.orderClaim, c.pr) {
		return Action{}, false
	}
	a := c.base(KindMergeAuto)
	a.Decision = &d
	return a, true
}

// base is an action of kind about the PR on its head.
func (c autoCtx) base(kind Kind) Action {
	return Action{Kind: kind, Repo: c.repo.Snapshot.Repo, PR: c.pr.Number, HeadSHA: c.pr.HeadSHA, PRURL: c.pr.URL,
		Branch: c.pr.HeadRef, Language: c.repo.Language, AutoKind: c.kind}
}

// object is the decision object of the PR on its current head.
func (c autoCtx) object() string { return decision.ObjectPR(c.pr.Number, c.pr.HeadSHA) }
