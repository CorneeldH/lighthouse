package settingspr

import (
	"context"
	"net/http"

	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
)

// Discard removes the local settings round of repo, its worktree and its branch, also with
// commits that never left this machine. With an open PR on the round it refuses (409): the human
// closes that PR on the forge. Without a round it does nothing.
func Discard(ctx context.Context, d Deps, repo Repo) error {
	d = d.withDefaults()
	if repo.Root == "" {
		return errorf(http.StatusConflict, "%s has no checkout on this machine", repo.Slug)
	}
	loc, err := locate(repo.Root)
	if err != nil {
		return err
	}
	lock, err := lockRepo(loc)
	if err != nil {
		return err
	}
	defer func() { _ = flock.Release(lock) }()
	heads, err := d.Forge.PullHeads(ctx)
	if err != nil {
		return errorf(http.StatusBadGateway, "forge: %v", err)
	}
	r := newRound(ctx, d, loc)
	if err := r.fetch(loc.defaultBranch); err != nil {
		return err
	}
	local, err := r.localBranch()
	if err != nil || local == "" {
		return err
	}
	if err := refuseOpenPR(heads, local); err != nil {
		return err
	}
	if err := r.remove(local); err != nil {
		return err
	}
	d.Status.update(repo.Slug, func(c *Cached) { *c = Cached{CheckedAt: d.Now()} })
	return nil
}

// refuseOpenPR is a 409 when an open pull request of this repository (not a fork's) has branch
// as its head.
func refuseOpenPR(heads []forge.PullHead, branch string) error {
	for _, h := range heads {
		if h.State == "OPEN" && !h.CrossRepo && h.HeadRef == branch {
			return errorf(http.StatusConflict, "the settings round %s has the open pull request #%d; close it on the forge", branch, h.Number)
		}
	}
	return nil
}
