package cli

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// withFailedJobs sets FailedJobs on every PR of the items of in that is a rerun candidate
// (dispatch.RerunCandidate), only while the effective decider of ci-rerun is human: under rule,
// absent included, it costs no API call. One Checks read per PR; a failed read is a line on report
// and leaves FailedJobs empty, so that PR takes the red route.
func withFailedJobs(ctx context.Context, f forge.Forge, repo repoconfig.Repo, in *dispatch.RepoInput, report io.Writer) {
	if in.Deciders[decision.PointCIRerun] != decision.KindHuman {
		return
	}
	for i := range in.Snapshot.Items {
		prs := in.Snapshot.Items[i].PRs
		for j := range prs {
			if !dispatch.RerunCandidate(prs[j], repo.DefaultBranch) {
				continue
			}
			checks, err := f.Checks(ctx, prs[j].Number)
			if err != nil {
				_, _ = fmt.Fprintf(report, "lighthouse: ci-rerun %s: PR #%d: %v: no rerun question this tick\n",
					repo.Slug, prs[j].Number, err)
				continue
			}
			prs[j].FailedJobs = failedJobNames(checks)
		}
	}
}

// failedJobNames are the names of the failed checks with a job id, in order, each once: a commit
// status (Job 0) has no job to run again.
func failedJobNames(checks []forge.Check) []string {
	var names []string
	for _, c := range checks {
		if c.Bucket == "fail" && c.Job != 0 && !slices.Contains(names, c.Name) {
			names = append(names, c.Name)
		}
	}
	return names
}
