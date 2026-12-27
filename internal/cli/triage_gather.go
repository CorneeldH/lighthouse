package cli

import (
	"context"
	"database/sql"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	tri "github.com/CorneeldH/lighthouse/internal/triage"
)

// repoGather is what a round reads once per repo, and what it reads the facts of one issue
// with. It lives for one repo in one round.
type repoGather struct {
	repo  repoconfig.Repo
	c     forge.Forge
	db    *sql.DB
	login string          // the token login: its comments are trusted (decision 2)
	trust *dispatch.Trust // answer_permissions
	now   time.Time

	board  map[int]forge.BoardItem // the board items of repo.Slug, by issue
	status map[blockerRef]string   // the status of every board item of any repo, for the blockers
	open   []forge.Issue           // the open issues
	work   workLists
	closed map[int][]tri.Ref // closed issues per milestone number, read once

	export string      // the export of origin/<default_branch>: the cwd of each judgment
	judge  judgeConfig // what each judgment takes from the user's settings

	designAgent *bool // the agent decides point design ([decisions] of origin/<default_branch>); nil until read
}

// blockerRef names an issue by repo and number.
type blockerRef struct {
	repo  string
	issue int
}

// readRepo fetches the default branch and reads the lists of step 4: the board, the open
// issues and the running work.
func readRepo(ctx context.Context, g *repoGather) error {
	r := g.repo
	if _, err := gitOut(ctx, r.Dir, "fetch", "--quiet", "origin", r.DefaultBranch); err != nil {
		return err
	}
	items, err := g.c.BoardItems(ctx)
	if err != nil {
		return err
	}
	g.board = map[int]forge.BoardItem{}
	g.status = map[blockerRef]string{}
	for _, it := range items {
		if it.Repo != "" && it.Issue > 0 {
			g.status[blockerRef{it.Repo, it.Issue}] = it.EffectiveStatus()
		}
		if it.Repo == r.Slug && it.Issue > 0 {
			g.board[it.Issue] = it
		}
	}
	if g.open, err = g.c.OpenIssues(ctx); err != nil {
		return err
	}
	g.work, err = readWork(ctx, g.c, g.db, r)
	g.closed = map[int][]tri.Ref{}
	return err
}

// boardFields are status and priority of an item, by option name. A status option that
// status_options does not list stays "unknown:<id>", not "": a column such as In progress or
// Done is no "no status", so candidate rule 2 rejects it and Changed sees a move into it.
func (g *repoGather) boardFields(it forge.BoardItem) (status, priority string) {
	return it.Status, it.Priority
}

// itemFunc returns the board item of issue n; ok is false when n is not on the board.
type itemFunc func(n int) (item forge.BoardItem, ok bool, err error)

// boardItem looks n up in the board of the gather. The board lists no archived item, so for an
// issue missing from it boardItem reads the items of the issue: an archived item must not read
// as "not on the board", or the round would judge the issue every round and write next to it.
// IssueItem finds an archived item only through the item ids it saved from earlier board reads
// (up to 30 days after it was last listed). An item archived before any read saw it, or gone for
// longer, is not found: boardItem then reports ok=false, "not on the board".
func (g *repoGather) boardItem(ctx context.Context, n int) (forge.BoardItem, bool, error) {
	if it, ok := g.board[n]; ok {
		return it, true, nil
	}
	return g.c.IssueItem(ctx, n)
}

// gatherFacts reads the facts of issue is, in this order: the comments, the author's trust,
// the board item, the running work, the git log and the milestone. item and work are where the
// board item and the running work come from. full false (the recheck) leaves out what Changed
// does not compare: the blockers, the git log and the milestone.
func (g *repoGather) gatherFacts(ctx context.Context, is forge.Issue, item itemFunc, work func() (workLists, error), full bool) (tri.Facts, error) {
	f := tri.Facts{Number: is.Number, Title: is.Title, Body: is.Body, Author: is.Author, State: is.State,
		Labels: is.Labels, UpdatedAt: is.UpdatedAt, Milestone: is.Milestone}
	var err error
	if f.Comments, err = g.readComments(ctx, is.Number); err != nil {
		return tri.Facts{}, err
	}
	if f.AuthorTrusted, err = g.trust.Trusted(ctx, is.Author); err != nil {
		return tri.Facts{}, err
	}
	it, onBoard, err := item(is.Number)
	if err != nil {
		return tri.Facts{}, err
	}
	if onBoard {
		f.ItemID, f.Archived = it.ItemID, it.Archived
		f.Status, f.Priority = g.boardFields(it)
	}
	if full {
		if f.Blockers, err = g.readBlockers(ctx, is.Number, it); err != nil {
			return tri.Facts{}, err
		}
	}
	w, err := work()
	if err != nil {
		return tri.Facts{}, err
	}
	f.Work = w.of(is.Number)
	if !full {
		return f, nil
	}
	if err := g.readHistory(ctx, is, &f); err != nil {
		return tri.Facts{}, err
	}
	return f, nil
}

// readComments reads the comments of issue n, each with whether its author is trusted: the
// login of the gather itself always is.
func (g *repoGather) readComments(ctx context.Context, n int) ([]tri.Comment, error) {
	comments, err := g.c.Comments(ctx, n)
	if err != nil {
		return nil, err
	}
	var out []tri.Comment
	for _, c := range comments {
		ok := c.Author != "" && c.Author == g.login
		if !ok {
			if ok, err = g.trust.Trusted(ctx, c.Author); err != nil {
				return nil, err
			}
		}
		out = append(out, tri.Comment{ID: c.ID, Author: c.Author, Body: c.Body, CreatedAt: c.CreatedAt, Trusted: ok})
	}
	return out, nil
}

// readBlockers is decision 10: the board's blockers for an item of the board, else always the
// REST read. An item read on its own (IssueItem) carries no blockers. Each blocker gets the
// board status of its issue, "" when it is not on the board; the list read is left as it is.
func (g *repoGather) readBlockers(ctx context.Context, n int, it forge.BoardItem) ([]forge.Blocker, error) {
	bs, err := it.BlockedBy, error(nil)
	if _, listed := g.board[n]; !listed {
		bs, err = g.c.BlockedBy(ctx, n)
	}
	if err != nil || bs == nil {
		return bs, err
	}
	out := slices.Clone(bs)
	for i := range out {
		out[i].Status = g.status[blockerRef{out[i].Repo, out[i].Issue}]
	}
	return out, nil
}

// readHistory fills the git log and shas of the issue on the default branch, then its milestone.
func (g *repoGather) readHistory(ctx context.Context, is forge.Issue, f *tri.Facts) error {
	logArgs := []string{"origin/" + g.repo.DefaultBranch, "-E", "--grep", "#" + strconv.Itoa(is.Number) + "([^0-9]|$)"}
	var err error
	if f.GitLog, err = gitOut(ctx, g.repo.Dir, append([]string{"log", "--oneline"}, logArgs...)...); err != nil {
		return err
	}
	shas, err := gitOut(ctx, g.repo.Dir, append([]string{"log", "--format=%H"}, logArgs...)...)
	if err != nil {
		return err
	}
	f.GitShas = lines(shas)
	m := is.Milestone
	if m == nil {
		return nil
	}
	for _, o := range g.open {
		if o.Number != is.Number && o.Milestone != nil && o.Milestone.Number == m.Number {
			f.MilestoneOpen = append(f.MilestoneOpen, tri.Ref{Number: o.Number, Title: o.Title})
		}
	}
	f.MilestoneClosed, err = g.closedIn(ctx, *m)
	return err
}

// closedIn lists the issues closed in milestone m within tri.ClosedWindow, read once per
// milestone.
func (g *repoGather) closedIn(ctx context.Context, m forge.Milestone) ([]tri.Ref, error) {
	if refs, ok := g.closed[m.Number]; ok {
		return refs, nil
	}
	issues, err := g.c.ClosedInMilestone(ctx, m, g.now.Add(-tri.ClosedWindow))
	if err != nil {
		return nil, err
	}
	refs := []tri.Ref{}
	for _, is := range issues {
		refs = append(refs, tri.Ref{Number: is.Number, Title: is.Title})
	}
	g.closed[m.Number] = refs
	return refs, nil
}

// recheck reads issue n afresh, just before the first write (spec "Hercontrole"): the issue, its
// comments, its board item and fresh lists of running work. Nothing of the first gather is
// reused. Reading the issue leaves its node ID in the client, for AddToBoard.
func (g *repoGather) recheck(ctx context.Context, n int) (tri.Facts, error) {
	is, err := g.c.Issue(ctx, n)
	if err != nil {
		return tri.Facts{}, err
	}
	item := func(n int) (forge.BoardItem, bool, error) { return g.c.IssueItem(ctx, n) }
	work := func() (workLists, error) { return readWork(ctx, g.c, g.db, g.repo) }
	return g.gatherFacts(ctx, is, item, work, false)
}

// workLists are the lists running work is read from (candidate rule 5).
type workLists struct {
	prs       []forge.OpenPR
	runs      []runs.OpenRun
	remote    []string    // branch names on origin
	local     []string    // local branch names
	worktrees [][2]string // path and branch name of each worktree
}

// readWork reads the open PRs, the open runs, the branches on origin, the local branches and
// the worktrees of repo.
func readWork(ctx context.Context, f forge.Forge, db *sql.DB, repo repoconfig.Repo) (workLists, error) {
	var w workLists
	var err error
	if w.prs, err = f.OpenPRs(ctx); err != nil {
		return workLists{}, err
	}
	if w.runs, err = runs.Open(ctx, db, repo.Slug); err != nil {
		return workLists{}, err
	}
	out, err := gitOut(ctx, repo.Dir, "ls-remote", "origin", "refs/heads/issue-*")
	if err != nil {
		return workLists{}, err
	}
	for _, line := range lines(out) {
		if _, ref, ok := strings.Cut(line, "\t"); ok {
			w.remote = append(w.remote, strings.TrimPrefix(ref, "refs/heads/"))
		}
	}
	if out, err = gitOut(ctx, repo.Dir, "for-each-ref", "--format=%(refname:short)", "refs/heads/"); err != nil {
		return workLists{}, err
	}
	w.local = lines(out)
	if out, err = gitOut(ctx, repo.Dir, "worktree", "list", "--porcelain"); err != nil {
		return workLists{}, err
	}
	var path string
	for _, line := range lines(out) {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			path = gitpath.Native(p)
		} else if b, ok := strings.CutPrefix(line, "branch refs/heads/"); ok {
			w.worktrees = append(w.worktrees, [2]string{path, b})
		}
	}
	return w, nil
}

// of lists the running work of issue n as Facts.Work names it: an open PR that heads a branch
// of n or names #n (decision 5), a branch of n on origin or local, a worktree on such a branch,
// and an open run.
func (w workLists) of(n int) []string {
	var out []string
	mention := regexp.MustCompile(`#` + strconv.Itoa(n) + `([^0-9]|$)`)
	for _, p := range w.prs {
		if issueBranch(p.HeadRef, n) || mention.MatchString(p.Title) || mention.MatchString(p.Body) {
			out = append(out, "PR #"+strconv.Itoa(p.Number))
		}
	}
	for _, b := range w.remote {
		if issueBranch(b, n) {
			out = append(out, "branch origin/"+b)
		}
	}
	for _, b := range w.local {
		if issueBranch(b, n) {
			out = append(out, "branch "+b)
		}
	}
	for _, wt := range w.worktrees {
		if issueBranch(wt[1], n) {
			out = append(out, "worktree "+wt[0])
		}
	}
	for _, r := range w.runs {
		if r.Issue == n {
			out = append(out, "run "+strconv.FormatInt(r.ID, 10))
		}
	}
	return out
}

// issueBranch reports whether branch is issue-<n> or issue-<n>-….
func issueBranch(branch string, n int) bool {
	name := "issue-" + strconv.Itoa(n)
	return branch == name || strings.HasPrefix(branch, name+"-")
}

// gitOut runs git in dir and returns its stdout; a failure carries the start of stderr.
func gitOut(ctx context.Context, dir string, args ...string) (string, error) {
	var stderr strings.Builder
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > judgeStderr {
			msg = msg[:judgeStderr]
		}
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, msg)
	}
	return string(out), nil
}

// lines are the non-empty lines of s.
func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}
