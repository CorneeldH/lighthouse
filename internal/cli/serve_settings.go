package cli

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/server"
	"github.com/CorneeldH/lighthouse/internal/settingspr"
)

// settingsInterval is the time between two refreshes of the settings round of one repo: the
// fetch, the PR state and the pack proof (spec of #873, *Hoe vers Read is*).
const settingsInterval = 5 * time.Minute

// settingsAdapter implements server.SettingsAPI over the repos of the level reader: the same
// slugs, the same checkouts and the same reason when a checkout cannot be read. One StatusCache
// is shared by Read, the mutations and the refresher.
type settingsAdapter struct {
	repos  []checkout
	forges map[string]forge.Forge // the forge per slug; a repo without one cannot change its round
	status *settingspr.StatusCache
	// logged is the last refresh failure written per slug: the same failure is not written again
	// every tick, so a checkout serve cannot write costs one journal line per start.
	logged map[string]string
	base   settingspr.Deps // Forge and Status are set per call
	// live makes Settings read the PR state and run the pack proof now: the CLI has no refresher.
	live bool
	// uiOnly refuses a key the UI shows read-only: serve answers the UI, the CLI runs as the
	// human and may set it (spec of #873).
	uiOnly bool
}

// newSettingsAdapter serves the repos of lr, each with its forge from forges.
func newSettingsAdapter(lr *levelReader, forges map[string]forge.Forge) *settingsAdapter {
	return &settingsAdapter{repos: lr.repos, forges: forges, status: &settingspr.StatusCache{}, uiOnly: true}
}

// deps are the settingspr.Deps of slug.
func (a *settingsAdapter) deps(slug string) settingspr.Deps {
	d := a.base
	d.Forge, d.Status, d.UIOnly = a.forges[slug], a.status, a.uiOnly
	return d
}

// find is the repo of slug, its Root "" when the checkout cannot be read, with that reason; an
// unlisted slug is a 404.
func (a *settingsAdapter) find(slug string) (settingspr.Repo, string, error) {
	for _, c := range a.repos {
		if c.slug != slug {
			continue
		}
		if reason := c.unavailable(); reason != "" {
			return settingspr.Repo{Slug: slug}, reason, nil
		}
		return settingspr.Repo{Slug: slug, Root: c.root}, "", nil
	}
	return settingspr.Repo{}, "", &settingspr.Error{Code: http.StatusNotFound, Msg: "unknown repository " + slug}
}

// changeable is the repo of slug when its round can change: a readable checkout (else 409 with
// the reason) and a forge (else 502).
func (a *settingsAdapter) changeable(slug string) (settingspr.Repo, error) {
	repo, reason, err := a.find(slug)
	switch {
	case err != nil:
		return repo, err
	case reason != "":
		return repo, &settingspr.Error{Code: http.StatusConflict, Msg: reason}
	case a.forges[slug] == nil:
		return repo, &settingspr.Error{Code: http.StatusBadGateway, Msg: slug + ": no forge: serve has no token for it"}
	}
	return repo, nil
}

func (a *settingsAdapter) Settings(ctx context.Context, slug string) (settingspr.Settings, error) {
	repo, reason, err := a.find(slug)
	if err != nil {
		return settingspr.Settings{}, err
	}
	s, err := settingspr.Read(ctx, a.deps(slug), repo, a.live)
	return withReason(s, reason), err
}

// SetSetting writes host.toml without a checkout (spec of #873, decision 1); the other layers
// need a readable checkout and a forge.
func (a *settingsAdapter) SetSetting(ctx context.Context, slug, layer, key string, value any, unset bool) (settingspr.Settings, error) {
	if settingspr.Layer(layer) == settingspr.LayerHost {
		repo, reason, err := a.find(slug)
		if err != nil {
			return settingspr.Settings{}, err
		}
		s, err := settingspr.Set(ctx, a.deps(slug), repo, settingspr.LayerHost, key, value, unset)
		return withReason(s, reason), err
	}
	repo, err := a.changeable(slug)
	if err != nil {
		return settingspr.Settings{}, err
	}
	return settingspr.Set(ctx, a.deps(slug), repo, settingspr.Layer(layer), key, value, unset)
}

func (a *settingsAdapter) MakePR(ctx context.Context, slug string) (settingspr.PRInfo, error) {
	repo, err := a.changeable(slug)
	if err != nil {
		return settingspr.PRInfo{}, err
	}
	return settingspr.CreatePR(ctx, a.deps(slug), repo)
}

func (a *settingsAdapter) Discard(ctx context.Context, slug string) error {
	repo, err := a.changeable(slug)
	if err != nil {
		return err
	}
	return settingspr.Discard(ctx, a.deps(slug), repo)
}

// withReason puts the reason of the level reader on s: it says more than "no checkout".
func withReason(s settingspr.Settings, reason string) settingspr.Settings {
	if reason != "" {
		s.Reason = reason
	}
	return s
}

// refreshAll is one tick of the refresher: settingspr.Refresh for every repo with a readable
// checkout and a forge, one after the other. A failure is one line on errOut.
func (a *settingsAdapter) refreshAll(ctx context.Context, errOut io.Writer) {
	for _, c := range a.repos {
		repo, err := a.changeable(c.slug)
		if err != nil {
			continue
		}
		err = settingspr.Refresh(ctx, a.deps(c.slug), repo)
		if err == nil {
			delete(a.logged, c.slug) // a later failure is news again
			continue
		}
		if msg := oneLine(err); a.logged[c.slug] != msg {
			if a.logged == nil {
				a.logged = map[string]string{}
			}
			a.logged[c.slug] = msg
			_, _ = fmt.Fprintf(errOut, "lighthouse: settings refresh %s: %s\n", c.slug, msg)
		}
	}
}

// startRefresh runs refreshAll at once and then every interval until ctx is done; stopped
// blocks until it has returned.
func (a *settingsAdapter) startRefresh(ctx context.Context, interval time.Duration, errOut io.Writer) (stopped func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			a.refreshAll(ctx, errOut)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return func() { <-done }
}

// startSettings is the settings API over the repos of levels, with its refresher started on ctx;
// stopped blocks until the refresher has returned. Without a level reader of serve there are no
// repos: the API is nil, which leaves the endpoints out, and nothing starts.
func startSettings(ctx context.Context, levels server.LevelReader, forges map[string]forge.Forge, errOut io.Writer) (api server.SettingsAPI, stopped func()) {
	lr, ok := levels.(*levelReader)
	if !ok {
		return nil, func() {}
	}
	a := newSettingsAdapter(lr, forges)
	return a, a.startRefresh(ctx, settingsInterval, errOut)
}
