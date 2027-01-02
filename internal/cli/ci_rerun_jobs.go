package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// ciRerunLogMax is the number of bytes kept of the end of a failed job log.
const ciRerunLogMax = 8000

// withFailedJobs sets FailedJobs, JobDoneAt, JobsPending and NoRedCheck on every PR of the items of in that is a rerun
// candidate (dispatch.RerunCandidate), only while the effective decider of ci-rerun is human or
// agent: under rule, absent included, it costs no API call. Under agent it also sets
// FailedJobLogs, unless a job still runs, as nothing is judged then, and reads a PR whose rerun runs
// too (dispatch.RerunRunning), as its checks may be pending. One Checks read per PR; a failed read is a line on report and leaves all unset: under
// human that PR takes the red route, under agent it waits (dispatch.RepoInput.JobsUnsettled).
func withFailedJobs(ctx context.Context, f forge.Forge, repo repoconfig.Repo, in *dispatch.RepoInput, report io.Writer) {
	kind := in.Deciders[decision.PointCIRerun]
	if kind != decision.KindHuman && kind != decision.KindAgent {
		return
	}
	for i := range in.Snapshot.Items {
		prs := in.Snapshot.Items[i].PRs
		for j := range prs {
			if dispatch.RerunCandidate(prs[j], repo.DefaultBranch) ||
				kind == decision.KindAgent && dispatch.RerunRunning(in.History, prs[j]) {
				readFailedJobs(ctx, f, &prs[j], kind, func(format string, args ...any) {
					_, _ = fmt.Fprintf(report, "lighthouse: ci-rerun %s: PR #%d: %s\n", repo.Slug, prs[j].Number, fmt.Sprintf(format, args...))
				})
			}
		}
	}
}

// readFailedJobs is withFailedJobs for the one rerun candidate pr; each fault is a call of report.
func readFailedJobs(ctx context.Context, f forge.Forge, pr *forge.PR, kind decision.DeciderKind, report func(format string, args ...any)) {
	checks, err := f.Checks(ctx, pr.Number)
	if err != nil {
		report("%v: no rerun question this tick", err)
		return
	}
	failed := failedJobChecks(checks)
	pr.FailedJobs, pr.JobDoneAt = failedJobNames(failed), jobDoneAt(checks)
	pr.JobsPending, pr.NoRedCheck = jobsPending(checks), !anyRedCheck(checks)
	if kind == decision.KindAgent && !pr.JobsPending {
		pr.FailedJobLogs = failedJobLogs(ctx, f, failed, func(name string, err error) {
			report("job %q: %v: judged without its log", name, err)
		})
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

// jobsPending reports whether a check with a job id still runs.
func jobsPending(checks []forge.Check) bool {
	return slices.ContainsFunc(checks, func(c forge.Check) bool { return c.Job != 0 && c.Bucket == "pending" })
}

// anyRedCheck reports whether a check, a commit status included, failed or was cancelled.
func anyRedCheck(checks []forge.Check) bool {
	return slices.ContainsFunc(checks, func(c forge.Check) bool { return c.Bucket == "fail" || c.Bucket == "cancel" })
}

// jobDoneAt is per name of the checks with a job id the newest time one of them ended; a name of
// which none ended has no entry.
func jobDoneAt(checks []forge.Check) map[string]time.Time {
	done := map[string]time.Time{}
	for _, c := range checks {
		if c.Job != 0 && c.CompletedAt.After(done[c.Name]) {
			done[c.Name] = c.CompletedAt
		}
	}
	return done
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
