package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// ciRerunLogMax is the number of bytes kept of the end of a failed job log.
const ciRerunLogMax = 8000

// withFailedJobs sets FailedJobs and RedAt on every PR of the items of in that is a rerun
// candidate (dispatch.RerunCandidate), only while the effective decider of ci-rerun is human or
// agent: under rule, absent included, it costs no API call. Under agent it also sets
// FailedJobLogs. One Checks read per PR; a failed read is a line on report and leaves FailedJobs
// empty, so that PR takes the red route.
func withFailedJobs(ctx context.Context, f forge.Forge, repo repoconfig.Repo, in *dispatch.RepoInput, report io.Writer) {
	kind := in.Deciders[decision.PointCIRerun]
	if kind != decision.KindHuman && kind != decision.KindAgent {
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
			failed := failedJobChecks(checks)
			for _, c := range failed {
				if c.CompletedAt.After(prs[j].RedAt) {
					prs[j].RedAt = c.CompletedAt
				}
			}
			prs[j].FailedJobs = failedJobNames(failed)
			if kind == decision.KindAgent {
				prs[j].FailedJobLogs = failedJobLogs(ctx, f, failed, func(name string, err error) {
					_, _ = fmt.Fprintf(report, "lighthouse: ci-rerun %s: PR #%d: job %q: %v: judged without its log\n",
						repo.Slug, prs[j].Number, name, err)
				})
			}
		}
	}
}

// failedJobChecks are the failed checks with a job id, in order: a commit status (Job 0) has no
// job to run again.
func failedJobChecks(checks []forge.Check) []forge.Check {
	var failed []forge.Check
	for _, c := range checks {
		if c.Bucket == "fail" && c.Job != 0 {
			failed = append(failed, c)
		}
	}
	return failed
}

// failedJobNames are the names of the checks failed, in order, each once.
func failedJobNames(failed []forge.Check) []string {
	var names []string
	for _, c := range failed {
		if !slices.Contains(names, c.Name) {
			names = append(names, c.Name)
		}
	}
	return names
}

// failedJobLogs reads per job name the end of the log of its first check in failed, the job
// RerunJob runs. A log that cannot be read is "" and a call of unread.
func failedJobLogs(ctx context.Context, f forge.Forge, failed []forge.Check, unread func(name string, err error)) map[string]string {
	logs := map[string]string{}
	for _, c := range failed {
		if _, done := logs[c.Name]; done {
			continue
		}
		log, err := f.JobLog(ctx, c.Job)
		if err != nil {
			unread(c.Name, err)
			log = ""
		}
		logs[c.Name] = tailLog(log, ciRerunLogMax)
	}
	return logs
}

// tailLog is the end of log in at most max bytes, from the start of a line; a last line longer
// than max keeps its last max bytes, without a cut rune.
func tailLog(log string, max int) string {
	if len(log) <= max {
		return log
	}
	cut := len(log) - max
	tail := log[cut:]
	if log[cut-1] == '\n' {
		return tail
	}
	if _, rest, found := strings.Cut(tail, "\n"); found && rest != "" {
		return rest
	}
	return strings.ToValidUTF8(tail, "")
}
