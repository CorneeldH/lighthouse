package cli

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// commitSHA is a head SHA safe to pass to git: hex only, never an option.
var commitSHA = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// widens reports whether the PR makes [decisions] wider; any failure while the PR touches
// lighthouse.toml, or when touching cannot be decided, is true. It fetches the head branch,
// takes the merge base of the head with origin/<defaultBranch> and compares lighthouse.toml of
// the two: untouched is false, else wider when some settable point gets a decider of a higher
// rank (decision.Rank) under the same host.
func widens(ctx context.Context, run workplace.Runner, repoDir, defaultBranch string, pr forge.PR,
	host *hostconfig.WorkflowPush) bool {
	if !commitSHA.MatchString(pr.HeadSHA) || !dispatch.ValidBranch(pr.HeadRef) {
		return true
	}
	git := func(args ...string) (string, bool) {
		out, code, err := run(ctx, decisionsGitTimeout, "git", append([]string{"-C", repoDir}, args...)...)
		return out, err == nil && code == 0
	}
	if _, ok := git("fetch", "-q", "--no-tags", "origin", "--", pr.HeadRef); !ok {
		return true
	}
	mb, ok := git("merge-base", "origin/"+defaultBranch, pr.HeadSHA)
	mb = strings.TrimSpace(mb)
	if !ok || !commitSHA.MatchString(mb) {
		return true
	}
	touched, ok := git("diff", "--name-only", mb, pr.HeadSHA, "--", "lighthouse.toml")
	if !ok {
		return true
	}
	if strings.TrimSpace(touched) == "" {
		return false
	}
	return wider(readDecisionSettings(ctx, run, repoDir, pr.HeadSHA), readDecisionSettings(ctx, run, repoDir, mb), host)
}

// wider reports whether head sets [decisions] wider than base under host: a read that failed on
// either side, or a fault in any point of head, counts as wider.
func wider(head, base decisionsAt, host *hostconfig.WorkflowPush) bool {
	if head.err != nil || base.err != nil || len(head.settings.Errs) > 0 {
		return true
	}
	for _, p := range decision.Points() {
		if !p.Settable {
			continue
		}
		h, _ := decision.Effective(p.Name, head.settings, host)
		b, _ := decision.Effective(p.Name, base.settings, host)
		if decision.Rank(h) > decision.Rank(b) {
			return true
		}
	}
	return false
}

// measurable reports whether the tick measures pr: open, of this repository and on a branch git
// may see. Another PR is never merged by the tick, so it needs no measurement.
func measurable(pr forge.PR) bool {
	return pr.State == "OPEN" && !pr.CrossRepo && dispatch.ValidBranch(pr.HeadRef)
}

// withWidening sets WidensDecisions on every measurable PR of in: those of the items and of the
// open scheduled runs. One PR on one head is measured once per tick.
func (e tickEnv) withWidening(ctx context.Context, cfg hostconfig.Dispatch, repo repoconfig.Repo, in *dispatch.RepoInput) {
	seen := map[string]bool{}
	measure := func(prs []forge.PR) {
		for i := range prs {
			if !measurable(prs[i]) {
				continue
			}
			key := strconv.Itoa(prs[i].Number) + "@" + prs[i].HeadSHA
			w, ok := seen[key]
			if !ok {
				w = widens(ctx, e.runner(), repo.Dir, repo.DefaultBranch, prs[i], cfg.WorkflowPush)
				seen[key] = w
			}
			prs[i].WidensDecisions = w
		}
	}
	for i := range in.Snapshot.Items {
		measure(in.Snapshot.Items[i].PRs)
	}
	for _, prs := range in.Snapshot.ScheduledPRs {
		measure(prs)
	}
}
