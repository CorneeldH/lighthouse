package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// orderMeasure is the measurement of [merge] ordered_paths for one PR: whether the PR touches one
// since its merge base with the default branch, which ordered files the default branch gained
// since that merge base (the branch lacks them), and why the tick could not tell.
type orderMeasure struct {
	touch  bool
	behind []string
	why    string
}

// orderPaths measures pr against paths, in the clone repoDir. It takes the head from the clone,
// fetching the head branch only when the head commit is not there yet, and the merge base of the
// head with origin/<defaultBranch>. Any git failure gives why: the tick cannot tell, and does not
// merge (COULD NOT CHECK).
func orderPaths(ctx context.Context, run workplace.Runner, repoDir, defaultBranch string, paths []string,
	pr forge.PR) orderMeasure {
	if !commitSHA.MatchString(pr.HeadSHA) || !dispatch.ValidBranch(pr.HeadRef) {
		return orderMeasure{why: "head " + strconv.Quote(pr.HeadSHA) + " or branch is not usable"}
	}
	git := func(args ...string) (string, bool) {
		out, code, err := run(ctx, decisionsGitTimeout, "git", append([]string{"-C", repoDir}, args...)...)
		return out, err == nil && code == 0
	}
	if _, here := git("cat-file", "-e", pr.HeadSHA+"^{commit}"); !here {
		if _, ok := git("fetch", "-q", "--no-tags", "origin", "--", pr.HeadRef); !ok {
			return orderMeasure{why: "fetch of " + pr.HeadRef + " failed"}
		}
	}
	mb, ok := git("merge-base", "origin/"+defaultBranch, pr.HeadSHA)
	mb = strings.TrimSpace(mb)
	if !ok || !commitSHA.MatchString(mb) {
		return orderMeasure{why: "no merge base with origin/" + defaultBranch}
	}
	names := func(from, to string) ([]string, bool) {
		args := append([]string{"--literal-pathspecs", "diff", "--name-only", "--no-renames", "--no-ext-diff", "-z", from, to, "--"}, paths...)
		out, ok := git(args...)
		if !ok {
			return nil, false
		}
		var files []string
		for _, f := range strings.Split(out, "\x00") {
			if f = strings.TrimSpace(f); f != "" {
				files = append(files, f)
			}
		}
		return files, true
	}
	mine, ok := names(mb, pr.HeadSHA)
	if !ok {
		return orderMeasure{why: "diff of " + strings.Join(paths, ", ") + " on the branch failed"}
	}
	if len(mine) == 0 {
		return orderMeasure{}
	}
	gained, ok := names(mb, "origin/"+defaultBranch)
	if !ok {
		return orderMeasure{why: "diff of " + strings.Join(paths, ", ") + " on origin/" + defaultBranch + " failed"}
	}
	// What main gained is missing in the branch only where the branch's file differs from main's: a
	// file the branch already has in the same form (a merge of main, or the same change) is not.
	differ, ok := names(pr.HeadSHA, "origin/"+defaultBranch)
	if !ok {
		return orderMeasure{why: "diff of " + strings.Join(paths, ", ") + " between the branch and origin/" + defaultBranch + " failed"}
	}
	behind := slices.DeleteFunc(gained, func(f string) bool { return !slices.Contains(differ, f) })
	slices.Sort(behind)
	return orderMeasure{touch: true, behind: behind}
}

// withOrder sets OrderTouch, OrderBehind or OrderUnknown on every measurable PR of in when the repo
// sets [merge] ordered_paths: one PR on one head is measured once per tick. An unreadable
// [merge] ordered_paths, a failed fetch of the default branch or a failed git call is one
// COULD NOT CHECK line on report, and the PR is not merged this tick.
func (e tickEnv) withOrder(ctx context.Context, repo repoconfig.Repo, in *dispatch.RepoInput, report io.Writer) {
	if len(repo.OrderedPaths) == 0 && repo.OrderedPathsErr == nil {
		return
	}
	fetchWhy := ""
	if repo.OrderedPathsErr != nil {
		fetchWhy = oneLine(repo.OrderedPathsErr)
	} else if _, code, err := e.runner()(ctx, decisionsGitTimeout, "git", "-C", repo.Dir, "fetch", "-q", "--no-tags", "origin", "--",
		repo.DefaultBranch); err != nil || code != 0 {
		fetchWhy = "fetch of origin/" + repo.DefaultBranch + " failed"
	}
	seen := map[string]orderMeasure{}
	measure := func(prs []forge.PR) {
		for i := range prs {
			if !measurable(prs[i]) {
				continue
			}
			key := strconv.Itoa(prs[i].Number) + "@" + prs[i].HeadSHA
			m, ok := seen[key]
			if !ok {
				m = orderMeasure{why: fetchWhy}
				if fetchWhy == "" {
					m = orderPaths(ctx, e.runner(), repo.Dir, repo.DefaultBranch, repo.OrderedPaths, prs[i])
				}
				if m.why != "" {
					_, _ = fmt.Fprintf(report, "lighthouse: order %s: PR #%d: COULD NOT CHECK [merge] ordered_paths: %s: no merge this tick\n",
						repo.Slug, prs[i].Number, m.why)
				}
				seen[key] = m
			}
			prs[i].OrderTouch, prs[i].OrderBehind, prs[i].OrderUnknown = m.touch, m.behind, m.why != ""
		}
	}
	for i := range in.Snapshot.Items {
		measure(in.Snapshot.Items[i].PRs)
	}
	for _, prs := range in.Snapshot.ScheduledPRs {
		measure(prs)
	}
}
