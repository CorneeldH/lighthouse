package settingspr

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// branchPrefix starts the name of every settings branch.
const branchPrefix = "settings/serve-"

// gitTimeout bounds one git call.
const gitTimeout = 2 * time.Minute

// nameTries is how many names Set tries before it gives up on a free one.
const nameTries = 8

// git runs git in one directory.
type git struct {
	ctx context.Context
	run workplace.Runner
	dir string
}

// exec runs git and returns its stdout and exit code; err only when git could not run.
func (g git) exec(args ...string) (string, int, error) {
	out, code, err := g.run(g.ctx, gitTimeout, "git", append([]string{"-C", g.dir}, args...)...)
	if err != nil {
		return out, code, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return out, code, nil
}

// do runs git; a non-zero exit is an error too. It returns stdout without surrounding space.
func (g git) do(args ...string) (string, error) {
	out, code, err := g.exec(args...)
	if err == nil && code != 0 {
		err = fmt.Errorf("git %s exited %d", strings.Join(args, " "), code)
	}
	return strings.TrimSpace(out), err
}

// round is the settings branch of one checkout and its worktree.
type round struct {
	main   git // the main checkout
	work   git // the settings worktree
	loc    location
	branch string
	fresh  bool             // this call created the round: a failure removes it again
	back   string           // the commit a failure puts the branch back on; "" means HEAD
	open   *forge.PullHead  // the open settings PR on branch, nil without one
	now    func() time.Time // for a new name
	rand   func() string
}

// openRound decides which round a change goes on (spec of #873, *Welke ronde loopt*): the head
// of an open settings PR, else the local round unless its PR merged or closed, else a new round
// from a fresh origin/<default>. A local round is only thrown away without unpushed commits.
// Without start, openRound makes no new round and drops none: where it would, it refuses (409).
func openRound(ctx context.Context, d Deps, loc location, heads []forge.PullHead, start bool) (*round, error) {
	r := newRound(ctx, d, loc)
	if err := r.fetch(loc.defaultBranch); err != nil {
		return nil, err
	}
	local, err := r.localBranch()
	if err != nil {
		return nil, err
	}
	if open := openHead(heads); open != nil {
		return r, r.joinOpen(local, open)
	}
	if !start {
		return noStart(r, local, heads)
	}
	switch {
	case local != "" && ended(heads, local):
		if err := r.drop(local, "its pull request is merged or closed, so the next change starts a new round"); err != nil {
			return nil, err
		}
		return r, r.start()
	case local != "":
		r.branch = local
		return r, nil
	}
	return r, r.start()
}

// joinOpen makes the head of the open settings PR the round: the local round when it is that
// head, else a takeover.
func (r *round) joinOpen(local string, open *forge.PullHead) error {
	if open.HeadRef != local {
		return r.takeOver(local, open)
	}
	r.branch, r.open = local, open
	return r.fastForward()
}

// noStart is the local round when it may go on without a new one; it refuses (409) when there
// is none or its PR merged or closed.
func noStart(r *round, local string, heads []forge.PullHead) (*round, error) {
	switch {
	case local == "":
		return nil, errorf(http.StatusConflict, "there is no settings round; change a setting first")
	case ended(heads, local):
		return nil, errorf(http.StatusConflict, "the pull request of the settings round %s is merged or closed; change a setting to start a new round", local)
	}
	r.branch = local
	return r, nil
}

// newRound is the round of loc before openRound decides its branch.
func newRound(ctx context.Context, d Deps, loc location) *round {
	return &round{
		main: git{ctx, d.Run, loc.root}, work: git{ctx, d.Run, loc.wt}, loc: loc,
		now: d.Now, rand: d.Rand,
	}
}

// openHead is the first open pull request on a settings branch of this repository, nil without
// one. A pull request from a fork never is: its head is no branch of origin.
func openHead(heads []forge.PullHead) *forge.PullHead {
	for i, h := range heads {
		if h.State == "OPEN" && !h.CrossRepo && strings.HasPrefix(h.HeadRef, branchPrefix) {
			return &heads[i]
		}
	}
	return nil
}

// ended reports whether a pull request on branch of this repository (not a fork's) merged or
// closed.
func ended(heads []forge.PullHead, branch string) bool {
	for _, h := range heads {
		if h.HeadRef == branch && !h.CrossRepo && (h.State == "MERGED" || h.State == "CLOSED") {
			return true
		}
	}
	return false
}

// fetch updates origin/<branch>.
func (r *round) fetch(branch string) error {
	_, code, err := r.main.exec("fetch", "-q", "origin", "+refs/heads/"+branch+":refs/remotes/origin/"+branch)
	if err != nil || code != 0 {
		return errorf(http.StatusBadGateway, "git fetch origin %s failed (exit %d): %v", branch, code, err)
	}
	return nil
}

// localBranch is the branch of the settings worktree, "" when there is none.
func (r *round) localBranch() (string, error) {
	if _, err := os.Stat(r.loc.wt); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	branch, err := r.work.do("symbolic-ref", "--short", "HEAD")
	if err != nil || !strings.HasPrefix(branch, branchPrefix) {
		return "", errorf(http.StatusConflict, "%s is not a worktree on a settings branch (%q, %v)", r.loc.wt, branch, err)
	}
	return branch, nil
}

// fastForward brings the branch of an open PR up to origin/<branch>.
func (r *round) fastForward() error {
	if err := r.fetch(r.branch); err != nil {
		return err
	}
	if _, err := r.work.do("merge", "-q", "--ff-only", "origin/"+r.branch); err != nil {
		return errorf(http.StatusConflict, "%s cannot fast-forward to origin/%s: %v", r.branch, r.branch, err)
	}
	return nil
}

// takeOver makes the head of the open PR the round, after dropping another local round.
func (r *round) takeOver(local string, open *forge.PullHead) error {
	if local != "" {
		why := fmt.Sprintf("the open settings PR #%d is on %s", open.Number, open.HeadRef)
		if err := r.drop(local, why); err != nil {
			return err
		}
	}
	if err := r.fetch(open.HeadRef); err != nil {
		return err
	}
	if err := r.checkOut(open.HeadRef, "origin/"+open.HeadRef); err != nil {
		var refusal *Error
		if errors.As(err, &refusal) {
			return err
		}
		return errorf(http.StatusConflict, "cannot check out %s: %v", open.HeadRef, err)
	}
	r.branch, r.open = open.HeadRef, open
	return nil
}

// checkOut makes the settings worktree on branch at start, after pruning the registration of a
// worktree removed by hand. A local branch of that name is reused, reset to start, only when it
// has no commit that is not on origin; otherwise it refuses (409) with those commits.
func (r *round) checkOut(branch, start string, flags ...string) error {
	if _, err := r.main.do("worktree", "prune"); err != nil {
		return err
	}
	create := "-b"
	exists, err := r.localExists(branch)
	if err != nil {
		return err
	}
	if exists {
		commits, err := r.unpushed(branch)
		if err != nil {
			return err
		}
		if commits != "" {
			return errorf(http.StatusConflict, "the local branch %s has commits that are not on origin; push or discard them first:\n%s", branch, commits)
		}
		create = "-B"
	}
	args := append(append([]string{"worktree", "add", "-q"}, flags...), create, branch, r.loc.wt, start)
	_, err = r.main.do(args...)
	return err
}

// localExists reports whether branch is a local branch.
func (r *round) localExists(branch string) (bool, error) {
	_, code, err := r.main.exec("rev-parse", "--verify", "-q", "refs/heads/"+branch)
	return code == 0 && err == nil, err
}

// unpushed is every commit of branch that is on no branch of origin, one `<hash> <subject>` a line.
func (r *round) unpushed(branch string) (string, error) {
	return r.main.do("log", "--format=%h %s", branch, "--not", "--remotes=origin")
}

// drop removes the local round branch and its worktree, only when branch has no commit that is
// not on origin; otherwise it refuses with why and the commits.
func (r *round) drop(branch, why string) error {
	commits, err := r.unpushed(branch)
	if err != nil {
		return err
	}
	if commits != "" {
		return errorf(http.StatusConflict, "the settings round %s has commits that are not on origin, and %s; push or discard them first:\n%s", branch, why, commits)
	}
	return r.remove(branch)
}

// remove deletes the worktree and the local branch.
func (r *round) remove(branch string) error {
	if _, err := r.main.do("worktree", "remove", "--force", r.loc.wt); err != nil {
		return err
	}
	_, err := r.main.do("branch", "-D", branch)
	return err
}

// start makes a new round: a free branch name and a worktree on origin/<default>.
func (r *round) start() error {
	name, err := r.freeName()
	if err != nil {
		return err
	}
	if err := r.checkOut(name, "origin/"+r.loc.defaultBranch, "--no-track"); err != nil {
		return err
	}
	r.branch, r.fresh = name, true
	return nil
}

// freeName is a branch name that is in use neither locally nor on origin.
func (r *round) freeName() (string, error) {
	stamp := r.now().UTC().Format("20060102T150405")
	for range nameTries {
		name := branchPrefix + stamp + "-" + r.rand()
		taken, err := r.taken(name)
		if err != nil || !taken {
			return name, err
		}
	}
	return "", errorf(http.StatusConflict, "no free settings branch name after %d tries", nameTries)
}

// taken reports whether name is a local branch or a branch on origin.
func (r *round) taken(name string) (bool, error) {
	local, err := r.localExists(name)
	if err != nil || local {
		return local, err
	}
	_, code, err := r.main.exec("ls-remote", "--exit-code", "origin", "refs/heads/"+name)
	switch {
	case err != nil:
		return false, err
	case code == 2:
		return false, nil
	case code != 0:
		return false, errorf(http.StatusBadGateway, "git ls-remote origin exited %d", code)
	}
	return true, nil
}

// commit commits everything in the worktree as c.
func (r *round) commit(c change) error {
	if _, err := r.work.do("add", "-A"); err != nil {
		return err
	}
	staged, err := r.staged()
	if err != nil {
		return err
	}
	if !staged {
		return errorf(http.StatusUnprocessableEntity, "%s: already has this value", c.key)
	}
	_, err = r.work.do("commit", "-q", "-m", c.subject(), "-m", c.trailer())
	return err
}

// staged reports whether the index of the worktree differs from HEAD.
func (r *round) staged() (bool, error) {
	_, code, err := r.work.exec("diff", "--cached", "--quiet")
	switch {
	case err != nil:
		return false, err
	case code > 1:
		return false, fmt.Errorf("git diff --cached --quiet exited %d", code)
	}
	return code == 1, nil
}

// workflowRefusal is GitHub's refusal of a push token that may not change workflows, as
// internal/pusher recognizes it.
var workflowRefusal = regexp.MustCompile(`(?i)refusing to allow .* to create or update workflow`)

// push pushes the round to origin. A refused push is a 502; restore then puts the branch back.
func (r *round) push() error {
	out, code, err := r.work.exec("push", "--porcelain", "origin", "HEAD:refs/heads/"+r.branch)
	if err == nil && code == 0 {
		return nil
	}
	reason := strings.TrimSpace(out)
	if err != nil {
		reason = err.Error()
	}
	if workflowRefusal.MatchString(reason) {
		reason = "the push token may not change .github/workflows/; push the round with a token that may"
	}
	return errorf(http.StatusBadGateway, "git push of %s failed (exit %d): %s", r.branch, code, reason)
}

// mark records HEAD as the commit a failure puts the branch back on.
func (r *round) mark() error {
	head, err := r.work.do("rev-parse", "HEAD")
	r.back = head
	return err
}

// restore puts the worktree back after a failure: on its branch at the marked commit, every
// change and untracked file gone, and a round this call created removed altogether.
func (r *round) restore() error {
	back := r.back
	if back == "" {
		back = "HEAD"
	}
	_, err := r.work.do("checkout", "-q", "-f", r.branch)
	_, resetErr := r.work.do("reset", "-q", "--hard", back)
	err = errors.Join(err, resetErr)
	_, cleanErr := r.work.do("clean", "-q", "-fd")
	err = errors.Join(err, cleanErr)
	if r.fresh {
		err = errors.Join(err, r.remove(r.branch))
	}
	return err
}

// ahead is the number of commits of the round beyond origin/<default>.
func (r *round) ahead() (int, error) {
	out, err := r.main.do("rev-list", "--count", "origin/"+r.loc.defaultBranch+".."+r.branch)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}
