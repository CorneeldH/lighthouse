package settingspr

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/CorneeldH/lighthouse/internal/flock"
)

// Refresh is one tick of the refresher of serve for repo (spec of #873, *Hoe vers Read is*). Under
// the repo lock it fetches origin/<default> and, with a settings worktree, asks the forge for the
// PR of its branch and runs the pack proof; it notes both in d.Status. A held lock skips the tick:
// no fetch, no forge call, no init run and no write. A repo without a checkout has nothing to
// refresh.
func Refresh(ctx context.Context, d Deps, repo Repo) error {
	if repo.Root == "" {
		return nil
	}
	d = d.withDefaults()
	loc, err := locate(repo.Root)
	if err != nil {
		return err
	}
	if err := checkWritable(loc); err != nil {
		return err
	}
	unlock, ok, err := refreshLock(loc)
	if err != nil || !ok {
		return err
	}
	defer unlock()
	r := newRound(ctx, d, loc)
	if err := r.fetch(loc.defaultBranch); err != nil {
		return err
	}
	if r.branch, err = r.localBranch(); err != nil {
		return err
	}
	return r.readLive(d, repo, &Settings{}, r.proofLocked)
}

// refreshLock takes the repo lock without waiting; ok is false when another process holds it.
// Without the worktree root there is no round to lock, and refreshLock creates nothing.
func refreshLock(loc location) (unlock func(), ok bool, err error) {
	if _, err := os.Stat(filepath.Dir(loc.lock)); errors.Is(err, fs.ErrNotExist) {
		return func() {}, true, nil
	}
	f, err := flock.TryLock(loc.lock)
	if errors.Is(err, flock.ErrHeld) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return func() { _ = flock.Release(f) }, true, nil
}
