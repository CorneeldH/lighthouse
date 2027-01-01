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

// endOfOptions ends the options of a git command: what follows is a ref or a path.
const endOfOptions = "--"

// orderMeasure is the measurement of [merge] ordered_paths for one PR: whether the PR touches one
// since its merge base with the default branch, which ordered files the default branch gained
// since that merge base (the branch lacks them), and why the tick could not tell.
type orderMeasure struct {
	touch  bool
	behind []string
	why    string
}

// orderGit runs git in repoDir and reports whether it exited 0.
type orderGit func(args ...string) (string, bool)

// orderPaths measures pr against paths, in the clone repoDir. It takes the head from the clone,
// fetching the head branch only when the head commit is not there yet, and the merge base of the
// head with origin/<defaultBranch>. Any git failure gives why: the tick cannot tell, and does not
// merge (COULD NOT CHECK).
func orderPaths(ctx context.Context, run workplace.Runner, repoDir, defaultBranch string, paths []string,
	pr forge.PR) orderMeasure {
	git := func(args ...string) (string, bool) {
		out, code, err := run(ctx, decisionsGitTimeout, "git", append([]string{"-C", repoDir}, args...)...)
		return out, err == nil && code == 0
	}
	mb, why := orderBase(git, defaultBranch, pr)
	if why != "" {
		return orderMeasure{why: why}
	}
	list := strings.Join(paths, ", ")
	mine, ok := orderNames(git, paths, mb, pr.HeadSHA)
	if !ok {
		return orderMeasure{why: "diff of " + list + " on the branch failed"}
	}
	if len(mine) == 0 {
		return orderMeasure{}
	}
	main := "origin/" + defaultBranch
	gained, ok := orderNames(git, paths, mb, main)
	if !ok {
		return orderMeasure{why: "diff of " + list + " on " + main + " failed"}
	}
	// What main gained is missing in the branch only where the branch's file differs from main's: a
	// file the branch already has in the same form (a merge of main, or the same change) is not.
	differ, ok := orderNames(git, paths, pr.HeadSHA, main)
	if !ok {
		return orderMeasure{why: "diff of " + list + " between the branch and " + main + " failed"}
	}
	behind := slices.DeleteFunc(gained, func(f string) bool { return !slices.Contains(differ, f) })
	slices.Sort(behind)
	return orderMeasure{touch: true, behind: behind}
}

// orderBase makes sure the head commit is in the clone and returns its merge base with
// origin/<defaultBranch>, or why git cannot tell.
func orderBase(git orderGit, defaultBranch string, pr forge.PR) (mb, why string) {
	if !commitSHA.MatchString(pr.HeadSHA) || !dispatch.ValidBranch(pr.HeadRef) {
		return "", "head " + strconv.Quote(pr.HeadSHA) + " or branch is not usable"
	}
	if _, here := git("cat-file", "-e", pr.HeadSHA+"^{commit}"); !here {
		if _, ok := git("fetch", "-q", "--no-tags", "origin", endOfOptions, pr.HeadRef); !ok {
			return "", "fetch of " + pr.HeadRef + " failed"
		}
	}
	out, ok := git("merge-base", "origin/"+defaultBranch, pr.HeadSHA)
	mb = strings.TrimSpace(out)
	if !ok || !commitSHA.MatchString(mb) {
		return "", "no merge base with origin/" + defaultBranch
	}
	return mb, ""
}

// orderNames lists the files under paths that differ between from and to, paths read literally.
func orderNames(git orderGit, paths []string, from, to string) ([]string, bool) {
	args := append([]string{"--literal-pathspecs", "diff", "--name-only", "--no-renames", "--no-ext-diff", "-z", from, to, endOfOptions}, paths...)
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

// withOrder sets OrderTouch, OrderBehind or OrderUnknown on every measurable PR of in when the repo
// sets [merge] ordered_paths: one PR on one head is measured once per tick. An unreadable
// [merge] ordered_paths, a failed fetch of the default branch or a failed git call is one
// COULD NOT CHECK line on report, and the PR is not merged this tick.
func (e tickEnv) withOrder(ctx context.Context, repo repoconfig.Repo, in *dispatch.RepoInput, report io.Writer) {
	if len(repo.OrderedPaths) == 0 && repo.OrderedPathsErr == nil {
		return
	}
	fetchWhy := e.orderFetchWhy(ctx, repo)
	seen := map[string]orderMeasure{}
	measure := func(prs []forge.PR) {
		for i := range prs {
			if !measurable(prs[i]) {
				continue
			}
			key := strconv.Itoa(prs[i].Number) + "@" + prs[i].HeadSHA
			m, ok := seen[key]
			if !ok {
				m = e.measureOrder(ctx, repo, prs[i], fetchWhy, report)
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

// orderFetchWhy is why no PR of repo can be measured this tick: an unusable [merge] ordered_paths
// or a failed fetch of the default branch; "" when the measurement can go on.
func (e tickEnv) orderFetchWhy(ctx context.Context, repo repoconfig.Repo) string {
	if repo.OrderedPathsErr != nil {
		return oneLine(repo.OrderedPathsErr)
	}
	_, code, err := e.runner()(ctx, decisionsGitTimeout, "git", "-C", repo.Dir, "fetch", "-q", "--no-tags", "origin", endOfOptions,
		repo.DefaultBranch)
	if err != nil || code != 0 {
		return "fetch of origin/" + repo.DefaultBranch + " failed"
	}
	return ""
}

// measureOrder is orderPaths for pr, or the measurement fetchWhy rules out, with a COULD NOT CHECK
// line on report when it cannot tell.
func (e tickEnv) measureOrder(ctx context.Context, repo repoconfig.Repo, pr forge.PR, fetchWhy string,
	report io.Writer) orderMeasure {
	m := orderMeasure{why: fetchWhy}
	if fetchWhy == "" {
		m = orderPaths(ctx, e.runner(), repo.Dir, repo.DefaultBranch, repo.OrderedPaths, pr)
	}
	if m.why != "" {
		_, _ = fmt.Fprintf(report, "lighthouse: order %s: PR #%d: COULD NOT CHECK [merge] ordered_paths: %s: no merge this tick\n",
			repo.Slug, pr.Number, m.why)
	}
	return m
}
