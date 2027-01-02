package dispatch

import (
	"context"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// CollectAutoPRs lists the open PRs of the repo that no run of the tick made (one ListOpenPRs
// call): no draft, head in this repository, no runs row in history (open or closed) on its branch,
// and not a PR of an item or of an open scheduled run in pre. They are the candidates of
// merge-auto, sorted by number; the caller sets them as Pre.AutoPRs only when merge-auto can
// touch a PR, so a repo without it costs no call.
func CollectAutoPRs(ctx context.Context, f forge.Forge, pre Pre, history []runs.Row) ([]forge.PR, error) {
	open, err := f.ListOpenPRs(ctx)
	if err != nil {
		return nil, err
	}
	ranOn := map[string]bool{}
	for _, r := range history {
		ranOn[r.Branch] = true
	}
	for _, r := range pre.OpenRuns {
		ranOn[r.Branch] = true
	}
	known := knownPRs(pre)
	var out []forge.PR
	for _, pr := range open {
		if pr.State == "OPEN" && !pr.Draft && !pr.CrossRepo && !ranOn[pr.HeadRef] && !known[pr.Number] {
			out = append(out, pr)
		}
	}
	slices.SortFunc(out, func(x, y forge.PR) int { return x.Number - y.Number })
	return out, nil
}

// knownPRs is the set of PR numbers pre already holds: those of its items and of its open
// scheduled runs.
func knownPRs(pre Pre) map[int]bool {
	out := map[int]bool{}
	for _, it := range pre.Items {
		for _, pr := range it.PRs {
			out[pr.Number] = true
		}
	}
	for _, prs := range pre.ScheduledPRs {
		for _, pr := range prs {
			out[pr.Number] = true
		}
	}
	return out
}

// autoPRComments reads the trusted comments of every automatic PR that could merge
// (MergeCandidate), by number; nil without one. The answer to a merge-auto Question stands on
// the PR itself (AutoPRAnswer); a PR that cannot merge needs no answer this tick, so it costs no
// read. The trust filter is that of an issue (trustedComments), read from the change comments.
func autoPRComments(ctx context.Context, f forge.Forge, pre Pre, trust *Trust) (map[int][]Comment, error) {
	var out map[int][]Comment
	for _, pr := range pre.AutoPRs {
		if !MergeCandidate(pr) {
			continue
		}
		all, err := f.ChangeComments(ctx, pr.Number)
		if err != nil {
			return nil, err
		}
		kept, err := trustedOnly(ctx, all, trust)
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = map[int][]Comment{}
		}
		out[pr.Number] = kept
	}
	return out, nil
}
