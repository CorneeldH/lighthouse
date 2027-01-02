package cli

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// decisionsGitTimeout bounds each git call that reads [decisions].
const decisionsGitTimeout = 30 * time.Second

// decisionsAt is the [decisions] table as one revision holds it. err is set when the revision or
// the file does not read or parse; settings is then empty.
type decisionsAt struct {
	settings decision.Settings
	err      error
}

// readDecisionSettings reads lighthouse.toml of rev through git, never from a worktree: a branch under
// review must not set its own decider. A rev that does not resolve is an error; a rev without the
// file gives empty settings and no error.
func readDecisionSettings(ctx context.Context, run workplace.Runner, repoDir, rev string) decisionsAt {
	git := func(args ...string) (string, int, error) {
		return run(ctx, decisionsGitTimeout, "git", append([]string{"-C", repoDir}, args...)...)
	}
	if _, code, err := git("rev-parse", "--verify", "-q", rev+"^{commit}"); err != nil || code != 0 {
		return decisionsAt{err: fmt.Errorf("decisions: %s does not resolve", rev)}
	}
	_, code, err := git("cat-file", "-e", rev+":lighthouse.toml")
	if err != nil {
		return decisionsAt{err: fmt.Errorf("decisions: cannot check lighthouse.toml of %s", rev)}
	}
	if code != 0 {
		return decisionsAt{settings: decision.Settings{}} // a clean non-zero exit: the file is absent
	}
	out, code, err := git("show", rev+":lighthouse.toml")
	if err != nil || code != 0 {
		return decisionsAt{err: fmt.Errorf("decisions: cannot read lighthouse.toml of %s", rev)}
	}
	s, err := decision.ParseSettings([]byte(out))
	return decisionsAt{settings: s, err: err}
}

// originDecisions fetches origin/<defaultBranch> and reads [decisions] from it. A failed fetch is
// a report line and the read goes on from the last fetched ref.
func originDecisions(ctx context.Context, run workplace.Runner, repoDir, defaultBranch string,
	report io.Writer) (decision.Settings, error) {
	_, code, err := run(ctx, decisionsGitTimeout, "git", "-C", repoDir, "fetch", "origin", defaultBranch)
	if err != nil || code != 0 {
		_, _ = fmt.Fprintf(report, "lighthouse: decisions: fetch of origin/%s failed: reading the last fetched ref\n", defaultBranch)
	}
	at := readDecisionSettings(ctx, run, repoDir, "origin/"+defaultBranch)
	return at.settings, at.err
}

// effectiveDeciders is the decider of every point that [decisions] sets in s under cfg (reviewers
// and the judge of each point). A point the table does not name has no entry: the pusher then gets
// no --decider and behaves as before the decision points (spec §5.9). A fault in the setting of a
// point falls back to human and is one report line; so is a workflow-push setting that
// contradicts host.toml.
func effectiveDeciders(s decision.Settings, cfg hostconfig.Dispatch, report io.Writer, slug string) map[string]decision.DeciderKind {
	out := map[string]decision.DeciderKind{}
	for _, p := range decision.Points() {
		if !named(s, p.Name) {
			continue
		}
		kind, err := decision.Effective(p.Name, s, cfg.WorkflowPush, cfg.JudgeOf(p.Name))
		if err != nil {
			_, _ = fmt.Fprintf(report, "lighthouse: decisions %s: %s\n", slug, oneLine(err))
		}
		out[p.Name] = kind
	}
	if msg, ok := decision.ReviewConflict(s, cfg.WorkflowPush); ok {
		_, _ = fmt.Fprintf(report, "lighthouse: decisions %s: %s\n", slug, msg)
	}
	return out
}

// autoDeciders is the merge-auto decider of every kind in s; none when the point has a fault.
func autoDeciders(s decision.Settings) map[decision.PRKind]decision.DeciderKind {
	out := map[decision.PRKind]decision.DeciderKind{}
	for kind := range s.MergeAuto {
		if d, err := decision.EffectiveKind(s, kind); err == nil {
			out[kind] = d
		}
	}
	return out
}

// named reports whether s sets point, validly or with a fault.
func named(s decision.Settings, point string) bool {
	_, set := s.Deciders[point]
	_, bad := s.Errs[point]
	return set || bad
}

// withDecisions fills the decisions of in from origin/<default>: the effective deciders, or
// DecisionsErr when [decisions] cannot be read, which holds every decision point of the repo back
// this tick.
func (e tickEnv) withDecisions(ctx context.Context, cfg hostconfig.Dispatch, repo repoconfig.Repo,
	in *dispatch.RepoInput, report io.Writer) {
	s, err := originDecisions(ctx, e.runner(), repo.Dir, repo.DefaultBranch, report)
	if err != nil {
		in.DecisionsErr = oneLine(err)
		_, _ = fmt.Fprintf(report, "lighthouse: decisions %s: %s: no decision this tick\n", repo.Slug, in.DecisionsErr)
		return
	}
	in.Deciders = effectiveDeciders(s, cfg, report, repo.Slug)
	in.AutoDeciders = autoDeciders(s)
	in.AdoptKinds = s.AdoptKinds
}
