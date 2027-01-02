package cli

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"slices"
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

// widening is the measurement of one PR: not wider, wider, or unknown (the tick could not tell
// whether the PR touches lighthouse.toml at all).
type widening int

const (
	widensNot widening = iota
	widensYes
	widensUnknown
)

// widens measures whether the PR makes [decisions] wider, with why for a measurement that is
// unknown or fails closed (empty otherwise). It takes the head from the clone, fetching the head
// branch only when the head commit is not there yet, takes the merge base of the head with
// origin/<defaultBranch> and compares lighthouse.toml of the two: untouched is widensNot, else
// widensYes when some settable point gets a decider of a higher rank (decision.Rank) under the
// same host, or the kinds of an agent adopt grow. A git failure before touching is known is widensUnknown, which holds the merge this
// tick; any failure once the PR touches lighthouse.toml fails closed as widensYes.
func widens(ctx context.Context, run workplace.Runner, repoDir, defaultBranch string, pr forge.PR,
	cfg hostconfig.Dispatch) (widening, string) {
	touched, why := touchesToml(ctx, run, repoDir, defaultBranch, pr)
	switch {
	case why != "":
		return widensUnknown, why
	case touched == "":
		return widensNot, ""
	}
	head, base := readDecisionSettings(ctx, run, repoDir, pr.HeadSHA), readDecisionSettings(ctx, run, repoDir, touched)
	if wider(head, base, cfg) {
		return widensYes, failedRead(head, base)
	}
	return widensNot, ""
}

// touchesToml is the merge base of the PR's head with origin/<defaultBranch> when the PR touches
// lighthouse.toml since it, "" when it does not, and why when git cannot tell.
func touchesToml(ctx context.Context, run workplace.Runner, repoDir, defaultBranch string, pr forge.PR) (mb, why string) {
	if !commitSHA.MatchString(pr.HeadSHA) || !dispatch.ValidBranch(pr.HeadRef) {
		return "", "head " + strconv.Quote(pr.HeadSHA) + " or branch is not usable"
	}
	git := func(args ...string) (string, bool) {
		out, code, err := run(ctx, decisionsGitTimeout, "git", append([]string{"-C", repoDir}, args...)...)
		return out, err == nil && code == 0
	}
	if _, here := git("cat-file", "-e", pr.HeadSHA+"^{commit}"); !here {
		if _, ok := git("fetch", "-q", "--no-tags", "origin", "--", pr.HeadRef); !ok {
			return "", "fetch of " + pr.HeadRef + " failed"
		}
	}
	mb, ok := git("merge-base", "origin/"+defaultBranch, pr.HeadSHA)
	mb = strings.TrimSpace(mb)
	if !ok || !commitSHA.MatchString(mb) {
		return "", "no merge base with origin/" + defaultBranch
	}
	diff, ok := git("diff", "--name-only", mb, pr.HeadSHA, "--", "lighthouse.toml")
	if !ok {
		return "", "diff of lighthouse.toml failed"
	}
	if strings.TrimSpace(diff) == "" {
		return "", ""
	}
	return mb, ""
}

// failedRead is why a wider measurement failed closed: the read error of head or base, or the
// faulty points of head; "" for a real widening.
func failedRead(head, base decisionsAt) string {
	switch {
	case head.err != nil:
		return oneLine(head.err)
	case base.err != nil:
		return oneLine(base.err)
	case len(head.settings.Errs) > 0:
		return "a point of [decisions] on the head has a fault"
	}
	return ""
}

// wider reports whether head sets [decisions] wider than base under cfg: a read that failed on
// either side, or a fault in any point of head, counts as wider. So does an adopt agent whose
// kinds hold a job the base did not have.
func wider(head, base decisionsAt, cfg hostconfig.Dispatch) bool {
	if head.err != nil || base.err != nil || len(head.settings.Errs) > 0 {
		return true
	}
	for _, p := range decision.Points() {
		if p.Settable && pointWider(p.Name, head.settings, base.settings, cfg) {
			return true
		}
	}
	return false
}

// pointWider reports whether head trusts point more than base: a decider of a higher rank, or for
// adopt an agent whose kinds grew.
func pointWider(point string, head, base decision.Settings, cfg hostconfig.Dispatch) bool {
	if point == decision.PointMergeAuto {
		return autoWider(head, base)
	}
	h, _ := decision.Effective(point, head, cfg.WorkflowPush, cfg.JudgeOf(point))
	b, _ := decision.Effective(point, base, cfg.WorkflowPush, cfg.JudgeOf(point))
	if decision.Rank(h) > decision.Rank(b) {
		return true
	}
	return point == decision.PointAdopt && h == decision.KindAgent && widerKinds(head.AdoptKinds, base.AdoptKinds)
}

// autoWider reports whether head trusts merge-auto more than base for any PR kind.
func autoWider(head, base decision.Settings) bool {
	for kind := range head.MergeAuto {
		h, _ := decision.EffectiveKind(head, kind)
		b, _ := decision.EffectiveKind(base, kind)
		if decision.Rank(h) > decision.Rank(b) {
			return true
		}
	}
	return false
}

// widerKinds reports whether head holds a job that base does not.
func widerKinds(head, base []string) bool {
	return slices.ContainsFunc(head, func(k string) bool { return !slices.Contains(base, k) })
}

// measurable reports whether the tick measures pr: an open merge candidate (no draft, mergeable,
// green) of this repository on a branch git may see. Another PR is not merged this tick, so it
// needs no measurement yet; a scheduled run is only refused once its PR could merge.
func measurable(pr forge.PR) bool {
	return dispatch.MergeCandidate(pr) && !pr.CrossRepo && dispatch.ValidBranch(pr.HeadRef)
}

// withWidening sets WidensDecisions, or WideningUnknown, on every measurable PR of in: those of
// the items and of the open scheduled runs. One PR on one head is measured once per tick; an
// unknown or fail-closed measurement is one line on report.
func (e tickEnv) withWidening(ctx context.Context, cfg hostconfig.Dispatch, repo repoconfig.Repo, in *dispatch.RepoInput,
	report io.Writer) {
	seen := map[string]widening{}
	measure := func(prs []forge.PR) {
		for i := range prs {
			if !measurable(prs[i]) {
				continue
			}
			key := strconv.Itoa(prs[i].Number) + "@" + prs[i].HeadSHA
			w, ok := seen[key]
			if !ok {
				w = e.measureWidening(ctx, cfg, repo, prs[i], report)
				seen[key] = w
			}
			prs[i].WidensDecisions, prs[i].WideningUnknown = w == widensYes, w == widensUnknown
		}
	}
	for i := range in.Snapshot.Items {
		measure(in.Snapshot.Items[i].PRs)
	}
	for _, prs := range in.Snapshot.ScheduledPRs {
		measure(prs)
	}
}

// measureWidening is widens for pr, with a report line when the measurement is unknown (the merge
// waits a tick) or fails closed (the PR counts as wider).
func (e tickEnv) measureWidening(ctx context.Context, cfg hostconfig.Dispatch, repo repoconfig.Repo, pr forge.PR,
	report io.Writer) widening {
	w, why := widens(ctx, e.runner(), repo.Dir, repo.DefaultBranch, pr, cfg)
	switch {
	case w == widensUnknown:
		_, _ = fmt.Fprintf(report, "lighthouse: decisions %s: PR #%d: %s: no merge this tick\n", repo.Slug, pr.Number, why)
	case why != "":
		_, _ = fmt.Fprintf(report, "lighthouse: decisions %s: PR #%d: %s: counts as widening [decisions]\n", repo.Slug, pr.Number, why)
	}
	return w
}
