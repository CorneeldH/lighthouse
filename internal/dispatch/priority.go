package dispatch

import (
	"slices"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/prioweight"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// PriorityBand is the band of a board Priority, the manual override on the prio weight: 0 for
// P0, 1 for P1, no or an unknown priority, 2 for P2. The tick and triage order by band first,
// then by prio weight.
func PriorityBand(priority string) int {
	switch priority {
	case "P0":
		return 0
	case "P2":
		return 2
	}
	return 1
}

// Weights is the prio weight of #445 of every open issue in in: the factor of its milestone,
// from the `Priority: N` rank in the descriptions of the open milestones, plus the factors of
// the issues that wait on it, shared among their blockers (see package prioweight).
// blockers maps an issue to the issues of the same repo it waits on; a blocker that is not an
// open issue of in counts for nothing. external marks the issues that carry blocked_external
// (ExternalIssues): stuck work.
func Weights(in forge.PrioInputs, blockers map[int][]int, external map[int]bool) map[int]float64 {
	ranks := make(map[int]int, len(in.Milestones))
	for _, m := range in.Milestones {
		if rank, ok := priorities.ParseRank(m.Description); ok {
			ranks[m.Number] = rank
		}
	}
	issues := make([]prioweight.Issue, 0, len(in.Issues))
	for n, ms := range in.Issues {
		issues = append(issues, prioweight.Issue{Number: n, Milestone: ms, BlockedBy: blockers[n], External: external[n]})
	}
	return prioweight.Compute(issues, prioweight.Factors(ranks))
}

// MilestoneFacts reads from in whether the repo has open milestones, and which open issues sit in
// one. A milestone counts with or without a `Priority:` rank.
func MilestoneFacts(in forge.PrioInputs) (repoHas bool, open map[int]bool) {
	numbers := make(map[int]bool, len(in.Milestones))
	for _, m := range in.Milestones {
		numbers[m.Number] = true
	}
	open = map[int]bool{}
	for n, ms := range in.Issues {
		if numbers[ms] {
			open[n] = true
		}
	}
	return len(in.Milestones) > 0, open
}

// BlockerGraph is the blockers map of Weights: for every board item of repo slug the issues of
// the same repo it waits on. A blocker of another repo is dropped.
func BlockerGraph(board []forge.BoardItem, slug string) map[int][]int {
	blockers := map[int][]int{}
	for _, bi := range board {
		if bi.Repo != slug || bi.Issue <= 0 {
			continue
		}
		for _, bl := range bi.BlockedBy {
			if bl.Repo == slug {
				blockers[bi.Issue] = append(blockers[bi.Issue], bl.Issue)
			}
		}
	}
	return blockers
}

// ExternalIssues is the external map of Weights: the issues of repo slug on board that carry the
// blocked_external label, by the name configured in l. A repo without that name has none. Tick and
// triage take it from the board items only, so an off-board issue with blocked_external counts as
// stuck in /api/priorities but not there: the same board-only divergence as BlockerGraph.
func ExternalIssues(board []forge.BoardItem, slug string, l repoconfig.Labels) map[int]bool {
	external := map[int]bool{}
	if l.BlockedExternal == "" {
		return external
	}
	for _, bi := range board {
		if bi.Repo == slug && bi.Issue > 0 && slices.Contains(bi.Labels, l.BlockedExternal) {
			external[bi.Issue] = true
		}
	}
	return external
}
