package server

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/CorneeldH/lighthouse/internal/contradiction"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// WakeWindow is how long one request keeps the repos it asks for awake: twice the poll of
// the Priorities page (FORGE_INTERVAL_MS, 300 s).
const WakeWindow = 10 * time.Minute

// Unopenable is a configured repo serve cannot open, with the reason. Slug is the path from
// the configuration when the slug is unknown or a duplicate. Pos is its index among all
// configured repos, openable or not (the configuration order), so NewRepoCache can put it
// back between the repos that open.
type Unopenable struct {
	Slug, Reason string
	Pos          int
}

// RepoCacheOptions are the timings of a RepoCache (zero is the default constant) and its
// hooks. Log gets one line per finished build; Calls is the number of forge calls of a repo
// so far, from which the line takes the calls of the build. Both may be nil.
type RepoCacheOptions struct {
	Wake               time.Duration
	RefreshInterval    time.Duration
	RefreshRetry       time.Duration
	PrioritiesInterval time.Duration
	PrioritiesRetry    time.Duration
	BuildTimeout       time.Duration
	Log                func(string)
	Calls              func(slug string) int64
	// DB is the runs database the contradictions rules read the open runs from; nil leaves those
	// rules unchecked.
	DB *sql.DB
}

// withDefaults fills every zero timing with its constant.
func (o RepoCacheOptions) withDefaults() RepoCacheOptions {
	o.Wake = cmp.Or(o.Wake, WakeWindow)
	o.RefreshInterval = cmp.Or(o.RefreshInterval, RefreshInterval)
	o.RefreshRetry = cmp.Or(o.RefreshRetry, RefreshRetry)
	o.PrioritiesInterval = cmp.Or(o.PrioritiesInterval, PrioritiesInterval)
	o.PrioritiesRetry = cmp.Or(o.PrioritiesRetry, PrioritiesRetry)
	o.BuildTimeout = cmp.Or(o.BuildTimeout, BuildTimeout)
	return o
}

// staleAfter is the refreshing threshold per kind: the interval plus the build timeout.
func (o RepoCacheOptions) staleAfter() priorities.StaleAfter {
	return priorities.StaleAfter{Overview: o.RefreshInterval + o.BuildTimeout, Planning: o.PrioritiesInterval + o.BuildTimeout,
		Contradictions: o.PrioritiesInterval + o.BuildTimeout}
}

// cachedRepo holds the three refreshers of one repo.
type cachedRepo struct {
	slug           string
	labels         repoconfig.Labels
	overview       *Refresher[overview.Overview]
	planning       *Refresher[priorities.Repo]
	contradictions *Refresher[contradiction.Result]
}

// RepoCache keeps an overview and a planning per repo, each in its own on-demand Refresher
// with its own deadline, so one slow or failing repo costs only itself. A repo nobody asks for
// (Want) is never read.
type RepoCache struct {
	opts       RepoCacheOptions
	order      []string
	repos      map[string]*cachedRepo
	unopenable map[string]string
}

// NewRepoCache returns a cache of srcs, which has built nothing yet; Run starts it. srcs are
// in configuration order; each repo of unopenable goes in at its Pos, so Slugs (and with it
// sources) is the configuration order. Those repos have no refreshers and show as failed
// with their reason.
func NewRepoCache(srcs []overview.RepoSource, unopenable []Unopenable, opts RepoCacheOptions) *RepoCache {
	c := &RepoCache{opts: opts.withDefaults(), repos: make(map[string]*cachedRepo, len(srcs))}
	for _, s := range srcs {
		c.repos[s.Slug] = c.newRepo(s)
	}
	c.order, c.unopenable = SourceOrder(srcs, unopenable)
	return c
}

// SourceOrder is the configuration order of the slugs of srcs and unopenable, each repo of
// unopenable at its Pos, and the reason of every unopenable slug. The same path configured
// twice is one source. Serve and the read commands both order their sources by it.
func SourceOrder(srcs []overview.RepoSource, unopenable []Unopenable) (order []string, reasons map[string]string) {
	reasons = make(map[string]string, len(unopenable))
	for _, s := range srcs {
		order = append(order, s.Slug)
	}
	byPos := slices.SortedStableFunc(slices.Values(unopenable), func(a, b Unopenable) int { return cmp.Compare(a.Pos, b.Pos) })
	for _, u := range byPos {
		if slices.Contains(order, u.Slug) {
			continue
		}
		order = slices.Insert(order, min(max(u.Pos, 0), len(order)), u.Slug)
		reasons[u.Slug] = u.Reason
	}
	return order, reasons
}

// newRepo makes the three on-demand refreshers of s.
func (c *RepoCache) newRepo(s overview.RepoSource) *cachedRepo {
	o := c.opts
	// BuildRepo may leave lists nil; Assemble and Strict join into non-nil lists.
	buildOv := func(ctx context.Context) (overview.Overview, error) { return overview.BuildRepo(ctx, s) }
	ps := priorities.Source{Slug: s.Slug, Src: s.Src, Labels: s.Labels}
	buildPl := func(ctx context.Context) (priorities.Repo, error) { return priorities.Plan(ctx, ps) }
	buildCo := func(ctx context.Context) (contradiction.Result, error) {
		return contradiction.LoadRepo(ctx, ContradictionSource(s, o.DB))
	}
	r := &cachedRepo{
		slug:     s.Slug,
		labels:   s.Labels,
		overview: NewRefresher(logged(c, s.Slug, "overview", buildOv), o.RefreshInterval, o.RefreshRetry, o.BuildTimeout),
		planning: NewRefresher(logged(c, s.Slug, "planning", buildPl), o.PrioritiesInterval, o.PrioritiesRetry, o.BuildTimeout),
		contradictions: NewRefresher(logged(c, s.Slug, "contradictions", buildCo), o.PrioritiesInterval, o.PrioritiesRetry,
			o.BuildTimeout),
	}
	r.overview.OnDemand(o.Wake)
	r.planning.OnDemand(o.Wake)
	r.contradictions.OnDemand(o.Wake)
	return r
}

// logged wraps build so every finished build writes one line through opts.Log.
func logged[T any](c *RepoCache, slug, kind string, build BuildFunc[T]) BuildFunc[T] {
	if c.opts.Log == nil {
		return build
	}
	return func(ctx context.Context) (T, error) {
		start, before := time.Now(), c.calls(slug)
		v, err := build(ctx)
		line := fmt.Sprintf("lighthouse: %s %s build: %s, %d calls", slug, kind, time.Since(start), c.calls(slug)-before)
		if err != nil {
			line += ", error: " + err.Error()
		}
		c.opts.Log(line)
		return v, err
	}
}

// calls is the forge calls of slug so far, 0 without opts.Calls.
func (c *RepoCache) calls(slug string) int64 {
	if c.opts.Calls == nil {
		return 0
	}
	return c.opts.Calls(slug)
}

// Run runs every refresher, all in parallel, until ctx is done, and returns when all have.
func (c *RepoCache) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for _, r := range c.opened() {
		wg.Go(func() { r.overview.Run(ctx) })
		wg.Go(func() { r.planning.Run(ctx) })
		wg.Go(func() { r.contradictions.Run(ctx) })
	}
	wg.Wait()
}

// opened is the repos with refreshers, in order.
func (c *RepoCache) opened() []*cachedRepo {
	out := make([]*cachedRepo, 0, len(c.repos))
	for _, s := range c.order {
		if r := c.repos[s]; r != nil {
			out = append(out, r)
		}
	}
	return out
}

// Want keeps the repos of slugs awake for another wake window; an unknown slug is ignored. It
// calls no forge: a due build starts in the background.
func (c *RepoCache) Want(slugs []string) {
	for _, s := range slugs {
		if r := c.repos[s]; r != nil {
			r.overview.Want()
			r.planning.Want()
			r.contradictions.Want()
		}
	}
}

// configured reports whether c has a configured repo, openable or not; false for a nil c.
func (c *RepoCache) configured() bool {
	return c != nil && len(c.order) > 0
}

// read keeps the repos of wanted awake and assembles at once what c holds of every configured
// repo for kind: the repos and overview to show and the sources, refreshing past the
// intervals of c plus its build timeout.
func (c *RepoCache) read(kind priorities.Endpoint, wanted []string) ([]priorities.Repo, overview.Overview, []priorities.SourceStatus) {
	c.Want(wanted)
	set := make(map[string]bool, len(wanted))
	for _, s := range wanted {
		set[s] = true
	}
	return priorities.Assemble(time.Now(), kind, c.opts.staleAfter(), c.Inputs(c.Slugs(), set))
}

// labels maps the slug of every repo that opens to its blocking label names.
func (c *RepoCache) labels() map[string]repoconfig.Labels {
	out := make(map[string]repoconfig.Labels, len(c.repos))
	for s, r := range c.repos {
		out[s] = r.labels
	}
	return out
}

// Slugs is every configured repo, unopenable ones included.
func (c *RepoCache) Slugs() []string {
	return slices.Clone(c.order)
}

// Inputs is what the cache holds now of each known repo of slugs, in that order, for
// priorities.Assemble; an unknown slug is left out. It never waits and calls no forge.
func (c *RepoCache) Inputs(slugs []string, wanted map[string]bool) []priorities.RepoInput {
	in := make([]priorities.RepoInput, 0, len(slugs))
	for _, s := range slugs {
		reason, unopenable := c.unopenable[s]
		r := c.repos[s]
		if r == nil && !unopenable {
			continue
		}
		ri := priorities.RepoInput{Slug: s, Wanted: wanted[s], Unopenable: reason}
		if r != nil {
			ri.Overview, ri.Planning = part(r.overview.Snapshot()), part(r.planning.Snapshot())
		}
		in = append(in, ri)
	}
	return in
}

// part is s as priorities.Assemble reads it.
func part[T any](s Snapshot[T]) priorities.Part[T] {
	return priorities.Part[T]{Val: s.Val, Has: s.Has, BuiltAt: s.BuiltAt, Err: s.Err}
}

// Strict is the overview of every repo that opens, each no older than its interval plus the
// build timeout: it waits for a new build when a repo has no data or older data. A repo whose
// last overview build failed fails it, named, never with older data. Without such repos it
// returns forge.ErrNotConfigured.
func (c *RepoCache) Strict(ctx context.Context) (overview.Overview, error) {
	open := c.opened()
	if len(open) == 0 {
		return overview.Overview{}, forge.ErrNotConfigured
	}
	maxAge := c.opts.RefreshInterval + c.opts.BuildTimeout
	vals, errs := make([]overview.Overview, len(open)), make([]error, len(open))
	var wg sync.WaitGroup
	for k, r := range open {
		wg.Go(func() { vals[k], errs[k] = r.overview.Fresh(ctx, maxAge) })
	}
	wg.Wait()
	all := overview.Overview{Questions: []overview.Question{}, Returned: []overview.Returned{}, Statuses: []overview.IssueStatus{}}
	for k, r := range open {
		if errs[k] != nil {
			return overview.Overview{}, named(r.slug, errs[k])
		}
		all.Questions = append(all.Questions, vals[k].Questions...)
		all.Returned = append(all.Returned, vals[k].Returned...)
		all.Statuses = append(all.Statuses, vals[k].Statuses...)
	}
	return all, nil
}

// named prefixes err with slug, unless it already starts with it.
func named(slug string, err error) error {
	if strings.HasPrefix(err.Error(), slug+": ") {
		return err
	}
	return fmt.Errorf("%s: %w", slug, err)
}

// PatchPlanning applies fn to the cached planning of slug (see Refresher.Modify). It reports
// false for an unknown slug or one without a good planning.
func (c *RepoCache) PatchPlanning(slug string, fn func(priorities.Repo) priorities.Repo) bool {
	r := c.repos[slug]
	return r != nil && r.planning.Modify(fn)
}

// PatchOverview applies fn to the cached overview of slug (see Refresher.Modify). It reports
// false for an unknown slug or one without a good overview.
func (c *RepoCache) PatchOverview(slug string, fn func(overview.Overview) overview.Overview) bool {
	r := c.repos[slug]
	return r != nil && r.overview.Modify(fn)
}
