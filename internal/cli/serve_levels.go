package cli

import (
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/server"
)

// noCheckoutReason is why a --repo without [dispatch] repos has no level to show.
const noCheckoutReason = "not in [dispatch] repos: serve has no checkout path"

// checkout is one repo of the level reader: its slug and its checkout, "" without one.
type checkout struct {
	slug string
	root string
}

// levelReader implements server.LevelReader over the checkouts of [dispatch] repos.
type levelReader struct{ repos []checkout }

// newLevelReader lists the repos of cfg.Repos that load, in order, each with its checkout. Without
// cfg.Repos, repo alone is listed, unavailable: serve knows no checkout path for it.
func newLevelReader(cfg hostconfig.Dispatch, repo string) server.LevelReader {
	r := &levelReader{}
	if len(cfg.Repos) == 0 {
		if repo != "" {
			r.repos = []checkout{{slug: repo}}
		}
		return r
	}
	for _, l := range repoconfig.LoadAll(cfg.Repos) {
		if l.Err == nil && l.Repo.Slug != "" {
			r.repos = append(r.repos, checkout{slug: l.Repo.Slug, root: l.Path})
		}
	}
	return r
}

// unavailable is the reason the checkout of lr cannot be read, "" when it can: the path exists and
// git finds a common dir there.
func (lr checkout) unavailable() string {
	if lr.root == "" {
		return noCheckoutReason
	}
	if _, err := os.Stat(lr.root); err != nil {
		return lr.root + ": no git repository"
	}
	out, err := exec.Command("git", "--no-optional-locks", "-C", lr.root, "rev-parse", "--git-common-dir").Output()
	if err != nil || gitpath.Native(string(out)) == "" {
		return lr.root + ": no git repository"
	}
	return ""
}

func (r *levelReader) Repos() []server.LevelRepo {
	out := make([]server.LevelRepo, 0, len(r.repos))
	for _, lr := range r.repos {
		reason := lr.unavailable()
		out = append(out, server.LevelRepo{Repo: lr.slug, Available: reason == "", Reason: reason})
	}
	return out
}

// readable returns the checkout of slug: ErrUnknownLevelRepo when it is not listed, and
// ErrLevelUnavailable with the reason when it cannot be read now.
func (r *levelReader) readable(slug string) (string, error) {
	for _, lr := range r.repos {
		if lr.slug != slug {
			continue
		}
		if reason := lr.unavailable(); reason != "" {
			return "", fmt.Errorf("%w: %s", server.ErrLevelUnavailable, reason)
		}
		return lr.root, nil
	}
	return "", fmt.Errorf("%w: %s", server.ErrUnknownLevelRepo, slug)
}

func (r *levelReader) Report(repo string, since time.Time) (levelreport.LevelReport, error) {
	root, err := r.readable(repo)
	if err != nil {
		return levelreport.LevelReport{}, err
	}
	rep, err := levelreport.Build(root, since)
	return rep, unavailableOnError(root, err)
}

func (r *levelReader) Log(repo string, f levellog.Filter) ([]levellog.Entry, int, error) {
	root, err := r.readable(repo)
	if err != nil {
		return nil, 0, err
	}
	entries, total, err := levellog.Entries(root, f)
	return entries, total, unavailableOnError(root, err)
}

// unavailableOnError turns a failure to read one repo (a rejected lighthouse.toml, a malformed
// components.toml, an unreadable logbook) into ErrLevelUnavailable with the checkout and the
// error text as reason: for serve that is an ordinary state of a watched repo, not a server fault.
func unavailableOnError(root string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %s: %s", server.ErrLevelUnavailable, root, err)
}
