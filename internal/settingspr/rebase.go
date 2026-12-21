package settingspr

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// catchUp makes the round hold the current origin/<default> before a push (spec of #873, the
// base catch-up). When the base moved, the pack proof runs on the new base first; then a round that is
// not on origin is rebuilt on it from the trailers of its commits, and a pushed round merges it
// (never a rebase). A failure leaves the cleanup to restore.
func (r *round) catchUp(d Deps, repo Repo) error {
	holds, err := r.holdsBase()
	if err != nil || holds {
		return err
	}
	if err := r.proofOnBase(d, repo); err != nil {
		return err
	}
	pushed, err := r.pushed()
	if err != nil {
		return err
	}
	if pushed {
		return r.mergeBase(d)
	}
	return r.rebuild(d)
}

// proofOnBase runs the pack proof on origin/<default> itself, in the worktree, and puts the
// worktree back on its branch afterwards.
func (r *round) proofOnBase(d Deps, repo Repo) error {
	if _, err := r.work.do("checkout", "-q", "--detach", "origin/"+r.loc.defaultBranch); err != nil {
		return err
	}
	proofErr := packProof(d, repo, r)
	_, resetErr := r.work.do("reset", "-q", "--hard", "HEAD")
	_, cleanErr := r.work.do("clean", "-q", "-fd")
	_, checkoutErr := r.work.do("checkout", "-q", r.branch)
	return errors.Join(proofErr, resetErr, cleanErr, checkoutErr)
}

// proofWhereItLands runs the pack proof on the round when it holds origin/<default>, else on
// origin/<default> itself: the catch-up of the next Set or CreatePR brings that pack in, so a
// round that is only behind an upgraded base is no pack failure. It changes no branch.
func (r *round) proofWhereItLands(d Deps, repo Repo) error {
	holds, err := r.holdsBase()
	switch {
	case err != nil:
		return err
	case holds:
		return packProof(d, repo, r)
	}
	return r.proofOnBase(d, repo)
}

// pushed reports whether origin has the branch of the round.
func (r *round) pushed() (bool, error) {
	_, code, err := r.main.exec("ls-remote", "--exit-code", "origin", "refs/heads/"+r.branch)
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

// mergeBase merges origin/<default> into the round, runs init and commits what it writes. A
// conflict aborts the merge and is a 409 with the conflicting paths.
func (r *round) mergeBase(d Deps) error {
	base := "origin/" + r.loc.defaultBranch
	_, code, err := r.work.exec("merge", "-q", "--no-edit", base)
	if err != nil {
		return err
	}
	if code != 0 {
		paths, _ := r.work.do("diff", "--name-only", "--diff-filter=U")
		_, abortErr := r.work.do("merge", "--abort")
		where := ""
		if paths != "" {
			where = " in " + strings.Join(strings.Fields(paths), ", ")
		}
		return errors.Join(errorf(http.StatusConflict,
			"merging %s into %s conflicts%s; resolve it in the pull request", base, r.branch, where), abortErr)
	}
	if code, _, errOut := runInit(d, r.loc.wt); code != 0 {
		return errorf(http.StatusConflict, "init --upgrade after merging %s failed: %s", base, initError(errOut))
	}
	if _, err := r.work.do("add", "-A"); err != nil {
		return err
	}
	staged, err := r.staged()
	if err != nil || !staged {
		return err
	}
	_, err = r.work.do("commit", "-q", "-m", "chore(settings): init --upgrade after merging "+base)
	return err
}

// rebuild puts the round on origin/<default> and replays every change of its commits. A change
// the new base already has gives no commit. A commit without a Lighthouse-Setting trailer cannot
// be replayed: rebuild refuses (409) with it rather than drop it.
func (r *round) rebuild(d Deps) error {
	bare, err := r.work.do("log", "--format=%h %s", "--invert-grep", "--grep=^Lighthouse-Setting: ",
		"origin/"+r.loc.defaultBranch+"..HEAD")
	if err != nil {
		return err
	}
	if bare != "" {
		return errorf(http.StatusConflict, "origin/%s moved and the settings round %s has commits without a Lighthouse-Setting trailer, which a rebuild on the new base would drop; discard the round or move them yourself:\n%s", r.loc.defaultBranch, r.branch, bare)
	}
	changes, err := r.changes()
	if err != nil {
		return err
	}
	if _, err := r.work.do("reset", "-q", "--hard", "origin/"+r.loc.defaultBranch); err != nil {
		return err
	}
	for _, c := range changes {
		if err := r.replay(d, c); err != nil {
			return err
		}
	}
	return nil
}

// replay writes c on the round as Set does, without the pack proof the round already passed.
func (r *round) replay(d Deps, c change) error {
	if err := writeChange(r.loc.wt, c); err != nil {
		return err
	}
	if code, _, errOut := runInit(d, r.loc.wt); code != 0 {
		return errorf(http.StatusConflict, "%s: init --upgrade on the new base refused the change: %s", c.key, initError(errOut))
	}
	if _, err := r.work.do("add", "-A"); err != nil {
		return err
	}
	staged, err := r.staged()
	if err != nil || !staged {
		return err
	}
	_, err = r.work.do("commit", "-q", "-m", c.subject(), "-m", c.trailer())
	return err
}

// changes are the changes of the round beyond origin/<default>, oldest first, read back from the
// Lighthouse-Setting trailers of its commits.
func (r *round) changes() ([]change, error) {
	out, err := r.work.do("log", "--reverse", "--format=%(trailers:key=Lighthouse-Setting,valueonly)",
		"origin/"+r.loc.defaultBranch+"..HEAD")
	if err != nil {
		return nil, err
	}
	var changes []change
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		c, err := parseTrailer(line)
		if err != nil {
			return nil, err
		}
		changes = append(changes, c)
	}
	return changes, nil
}

// parseTrailer reads the value of a Lighthouse-Setting trailer: `<layer> <key>=<literal>`, or
// `<layer> <key>` for an unset.
func parseTrailer(value string) (change, error) {
	layer, rest, ok := strings.Cut(value, " ")
	if !ok || (Layer(layer) != LayerProject && Layer(layer) != LayerStand) {
		return change{}, fmt.Errorf("unreadable Lighthouse-Setting trailer %q", value)
	}
	key, lit, set := strings.Cut(rest, "=")
	if key == "" {
		return change{}, fmt.Errorf("unreadable Lighthouse-Setting trailer %q", value)
	}
	return change{layer: Layer(layer), key: key, lit: lit, unset: !set}, nil
}
