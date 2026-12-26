package server

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

const (
	cacheA       = "o/a"
	cacheB       = "o/b"
	cacheBroken  = "o/broken"
	cacheNoToken = "no token"
	cacheDown    = "forge down"
	kindOverview = "overview"
	kindPlanning = "planning"
	kindContr    = "contradictions"
)

// cacheForge is a counting forge for one repo: OpenIssues feeds the overview and Planning the
// planning. Each waits its delay; with hang set it waits until ctx ends; with fail set it fails.
type cacheForge struct {
	forge.Forge
	calls   atomic.Int64
	ovDelay time.Duration
	plDelay time.Duration
	hang    bool
	ovFail  atomic.Bool
	plFail  atomic.Bool
}

func (f *cacheForge) wait(ctx context.Context, d time.Duration) error {
	f.calls.Add(1)
	if f.hang {
		<-ctx.Done()
		return ctx.Err()
	}
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f *cacheForge) Kind() string { return "github" }

func (f *cacheForge) OpenIssues(ctx context.Context) ([]forge.Issue, error) {
	if err := f.wait(ctx, f.ovDelay); err != nil {
		return nil, err
	}
	if f.ovFail.Load() {
		return nil, errors.New(cacheDown)
	}
	return []forge.Issue{}, nil
}

func (f *cacheForge) Planning(ctx context.Context) (forge.Planning, error) {
	if err := f.wait(ctx, f.plDelay); err != nil {
		return forge.Planning{}, err
	}
	if f.plFail.Load() {
		return forge.Planning{}, errors.New(cacheDown)
	}
	return forge.Planning{Issues: []forge.PlanIssue{{Number: 1}}}, nil
}

// cacheOf is a RepoCache over the fakes, keyed by slug, in the order of slugs.
func cacheOf(slugs []string, fakes map[string]*cacheForge, unopenable []Unopenable, opts RepoCacheOptions) *RepoCache {
	srcs := make([]overview.RepoSource, 0, len(slugs))
	for _, s := range slugs {
		srcs = append(srcs, overview.RepoSource{Slug: s, Src: fakes[s], Labels: repoconfig.DefaultLabels()})
	}
	return NewRepoCache(srcs, unopenable, opts)
}

// running starts c.Run and returns a stop that cancels it and waits until it returned.
func running(c *RepoCache) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Run(ctx)
	}()
	return func() {
		cancel()
		<-done
	}
}

// sourcesOf assembles the Priorities sources of every slug of c, with wanted asked for.
func sourcesOf(c *RepoCache, wanted ...string) map[string]priorities.SourceStatus {
	w := map[string]bool{}
	for _, s := range wanted {
		w[s] = true
	}
	_, _, srcs := priorities.Assemble(time.Now(), priorities.ForPriorities, priorities.DefaultStaleAfter, c.Inputs(c.Slugs(), w))
	out := map[string]priorities.SourceStatus{}
	for _, s := range srcs {
		out[s.Slug] = s
	}
	return out
}

func wantState(t *testing.T, got map[string]priorities.SourceStatus, slug, state string) {
	t.Helper()
	if got[slug].State != state {
		t.Errorf("%s = %+v, want state %s", slug, got[slug], state)
	}
}

// Production change that turns it red: Want or Inputs waking every repo, or the refreshers not
// on demand, so the repo nobody asks for is read anyway; or an off repo left out of sources.
func TestRepoCacheOffRepoMakesNoForgeCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fakes := map[string]*cacheForge{cacheA: {ovDelay: time.Second}, cacheB: {ovDelay: time.Second}}
		c := cacheOf([]string{cacheA, cacheB}, fakes, nil, RepoCacheOptions{})
		stop := running(c)
		defer stop()
		for range 3 {
			c.Want([]string{cacheA})
			time.Sleep(5 * time.Minute)
		}
		got := sourcesOf(c, cacheA)
		wantState(t, got, cacheA, priorities.StateReady)
		wantState(t, got, cacheB, priorities.StateOff)
		if n := fakes[cacheB].calls.Load(); n != 0 {
			t.Errorf("forge calls of the off repo = %d, want 0", n)
		}
	})
}

// Production change that turns it red: one deadline or one build for all repos, so a hanging
// repo keeps the other loading.
func TestRepoCacheHangingRepoDoesNotDelayOther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fakes := map[string]*cacheForge{cacheA: {hang: true}, cacheB: {ovDelay: 5 * time.Second, plDelay: 5 * time.Second}}
		c := cacheOf([]string{cacheA, cacheB}, fakes, nil, RepoCacheOptions{})
		stop := running(c)
		defer stop()
		c.Want([]string{cacheA, cacheB})
		time.Sleep(6 * time.Second)
		got := sourcesOf(c, cacheA, cacheB)
		wantState(t, got, cacheB, priorities.StateReady)
		wantState(t, got, cacheA, priorities.StateLoading)
		time.Sleep(BuildTimeout)
		wantState(t, sourcesOf(c, cacheA, cacheB), cacheA, priorities.StateFailed)
	})
}

// Production change that turns it red: a failed build dropping the last good value, or
// built_at taken from the failed build instead of the good one.
func TestRepoCacheFailureKeepsLastGoodWithBuiltAt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fakes := map[string]*cacheForge{cacheA: {ovDelay: time.Second, plDelay: time.Second}}
		c := cacheOf([]string{cacheA}, fakes, nil, RepoCacheOptions{})
		stop := running(c)
		defer stop()
		goodStart := time.Now()
		c.Want([]string{cacheA})
		time.Sleep(2 * time.Second)
		fakes[cacheA].ovFail.Store(true)
		time.Sleep(RefreshInterval)
		c.Want([]string{cacheA})
		time.Sleep(2 * time.Second)
		w := map[string]bool{cacheA: true}
		repos, _, srcs := priorities.Assemble(time.Now(), priorities.ForPriorities, priorities.DefaultStaleAfter, c.Inputs(c.Slugs(), w))
		s := srcs[0]
		if s.State != priorities.StateFailed || !strings.Contains(s.Error, cacheDown) {
			t.Fatalf("source = %+v, want failed with %q", s, cacheDown)
		}
		if s.BuiltAt == nil || !s.BuiltAt.Equal(goodStart) {
			t.Errorf("built_at = %v, want %v (start of the good build)", s.BuiltAt, goodStart)
		}
		if len(repos) != 1 {
			t.Errorf("repos = %+v, want the last good planning", repos)
		}
	})
}

// strictCase runs Strict over two repos of which o/b fails: from the start, or with goodFirst
// only after a good overview that Strict already read.
func strictCase(t *testing.T, goodFirst bool) {
	synctest.Test(t, func(t *testing.T) {
		fakes := map[string]*cacheForge{cacheA: {ovDelay: time.Second}, cacheB: {ovDelay: time.Second}}
		fakes[cacheB].ovFail.Store(!goodFirst)
		c := cacheOf([]string{cacheA, cacheB}, fakes, nil, RepoCacheOptions{})
		stop := running(c)
		defer stop()
		if goodFirst {
			if _, err := c.Strict(context.Background()); err != nil {
				t.Fatalf("first Strict: %v", err)
			}
			fakes[cacheB].ovFail.Store(true)
			time.Sleep(RefreshInterval + time.Second)
			c.Want([]string{cacheB})
			time.Sleep(2 * time.Second)
		}
		ov, err := c.Strict(context.Background())
		if err == nil || !strings.Contains(err.Error(), cacheB) || !strings.Contains(err.Error(), cacheDown) {
			t.Fatalf("Strict = %+v, %v, want the error of %s", ov, err, cacheB)
		}
	})
}

// Production change that turns it red: Strict skipping a failing repo, or an error without
// the name of the repo.
func TestRepoCacheStrictFailsOnFailedOverview(t *testing.T) { strictCase(t, false) }

// Production change that turns it red: Strict reading the Snapshot instead of Fresh, so it
// gives the old good overview after a failed build.
func TestRepoCacheStrictIgnoresOldDataAfterError(t *testing.T) { strictCase(t, true) }

// Production change that turns it red: a nil list in the joined overview (BuildRepo leaves
// Statuses and Returned nil without a board), or an unopenable repo counted by Strict.
func TestRepoCacheStrictJoinsReposWithoutNull(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fakes := map[string]*cacheForge{cacheA: {}, cacheB: {}}
		c := cacheOf([]string{cacheA, cacheB}, fakes, []Unopenable{{Slug: cacheBroken, Reason: cacheNoToken}}, RepoCacheOptions{})
		stop := running(c)
		defer stop()
		ov, err := c.Strict(context.Background())
		if err != nil {
			t.Fatalf("Strict: %v", err)
		}
		b, _ := json.Marshal(ov)
		if strings.Contains(string(b), "null") {
			t.Errorf("overview = %s, want no null", b)
		}
	})
}

// Production change that turns it red: Strict without any opened repo reporting no error.
func TestRepoCacheStrictWithoutReposIsNotConfigured(t *testing.T) {
	c := NewRepoCache(nil, []Unopenable{{Slug: cacheBroken, Reason: cacheNoToken}}, RepoCacheOptions{})
	if _, err := c.Strict(context.Background()); !errors.Is(err, forge.ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
}

// Production change that turns it red: an unopenable repo left out of Slugs, or not failed
// with its reason.
func TestRepoCacheUnopenableIsFailedSource(t *testing.T) {
	c := cacheOf([]string{cacheA}, map[string]*cacheForge{cacheA: {}}, []Unopenable{{Slug: cacheBroken, Reason: cacheNoToken, Pos: 1}}, RepoCacheOptions{})
	if got := c.Slugs(); len(got) != 2 || got[0] != cacheA || got[1] != cacheBroken {
		t.Fatalf("Slugs = %v", got)
	}
	got := sourcesOf(c, cacheA, cacheBroken)
	wantState(t, got, cacheBroken, priorities.StateFailed)
	if got[cacheBroken].Error != cacheNoToken {
		t.Errorf("error = %q, want %q", got[cacheBroken].Error, cacheNoToken)
	}
	if in := c.Inputs([]string{"o/unknown"}, map[string]bool{"o/unknown": true}); len(in) != 0 {
		t.Errorf("Inputs of an unknown slug = %+v, want none", in)
	}
}

// Production change that turns it red: the planning build reading the overview first (or
// the other way round), so one kind waits for the other.
func TestRepoCacheOverviewAndPlanningDoNotWaitOnEachOther(t *testing.T) {
	cases := []struct {
		name           string
		ovDelay        time.Duration
		plDelay        time.Duration
		wantOv, wantPl bool
	}{
		{"slow overview", 50 * time.Second, time.Second, false, true},
		{"slow planning", time.Second, 50 * time.Second, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fakes := map[string]*cacheForge{cacheA: {ovDelay: tc.ovDelay, plDelay: tc.plDelay}}
				c := cacheOf([]string{cacheA}, fakes, nil, RepoCacheOptions{})
				stop := running(c)
				defer stop()
				c.Want([]string{cacheA})
				time.Sleep(2 * time.Second)
				in := c.Inputs([]string{cacheA}, nil)[0]
				if in.Overview.Has != tc.wantOv || in.Planning.Has != tc.wantPl {
					t.Errorf("overview %v planning %v, want %v %v", in.Overview.Has, in.Planning.Has, tc.wantOv, tc.wantPl)
				}
			})
		})
	}
}

// Production change that turns it red: no log line, one line for both kinds, or a line
// without repo, kind, duration, calls or error.
func TestRepoCacheLogsOneLinePerBuild(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fakes := map[string]*cacheForge{cacheA: {ovDelay: 2 * time.Second, plDelay: 2 * time.Second}}
		fakes[cacheA].plFail.Store(true)
		var mu sync.Mutex
		var lines []string
		opts := RepoCacheOptions{
			Log:   func(s string) { mu.Lock(); defer mu.Unlock(); lines = append(lines, s) },
			Calls: func(slug string) int64 { return fakes[slug].calls.Load() * 7 },
		}
		c := cacheOf([]string{cacheA}, fakes, nil, opts)
		stop := running(c)
		c.Want([]string{cacheA})
		time.Sleep(3 * time.Second)
		stop()
		mu.Lock()
		defer mu.Unlock()
		if len(lines) != 3 {
			t.Fatalf("lines = %q, want three", lines)
		}
		checkLine(t, lines, kindOverview, "")
		checkLine(t, lines, kindPlanning, cacheDown)
		checkLine(t, lines, kindContr, cacheDown)
	})
}

// checkLine finds the one line of kind and checks its parts; errText "" means no error.
func checkLine(t *testing.T, lines []string, kind, errText string) {
	t.Helper()
	for _, l := range lines {
		if !strings.Contains(l, kind) {
			continue
		}
		// The three builds ran at the same time, each with one call of 7 counts: their calls
		// overlap, so the count is 7, 14 or 21.
		for _, part := range []string{cacheA, "2s", "calls"} {
			if !strings.Contains(l, part) {
				t.Errorf("line %q lacks %q", l, part)
			}
		}
		if !strings.Contains(l, " 7 calls") && !strings.Contains(l, " 14 calls") && !strings.Contains(l, " 21 calls") {
			t.Errorf("line %q lacks the calls of the gate", l)
		}
		if hasErr := strings.Contains(l, "error"); hasErr != (errText != "") || !strings.Contains(l, errText) {
			t.Errorf("line %q, want error %q", l, errText)
		}
		return
	}
	t.Errorf("no %s line in %q", kind, lines)
}

// Production change that turns it red: PatchPlanning changing another repo, or doing
// nothing on the own one.
func TestRepoCachePatchPlanningChangesOnlyOwnRepo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fakes := map[string]*cacheForge{cacheA: {}, cacheB: {}}
		c := cacheOf([]string{cacheA, cacheB}, fakes, nil, RepoCacheOptions{})
		stop := running(c)
		defer stop()
		c.Want([]string{cacheA, cacheB})
		time.Sleep(time.Second)
		rename := func(r priorities.Repo) priorities.Repo {
			r.Milestones = []priorities.Milestone{{Title: "patched"}}
			return r
		}
		if !c.PatchPlanning(cacheA, rename) || c.PatchPlanning("o/unknown", rename) {
			t.Fatal("PatchPlanning: want true for a known repo with data, false for an unknown one")
		}
		in := c.Inputs([]string{cacheA, cacheB}, nil)
		if len(in[0].Planning.Val.Milestones) != 1 || len(in[1].Planning.Val.Milestones) != 0 {
			t.Errorf("planning = %+v / %+v, want only %s patched", in[0].Planning.Val, in[1].Planning.Val, cacheA)
		}
	})
}

// Production change that turns it red: refreshing thresholds in priorities that drift from
// the intervals of the server.
func TestRepoCacheStaleThresholdsMatchIntervals(t *testing.T) {
	if priorities.OverviewStaleAfter != RefreshInterval+BuildTimeout || priorities.PlanningStaleAfter != PrioritiesInterval+BuildTimeout {
		t.Fatalf("thresholds %v / %v, want %v / %v", priorities.OverviewStaleAfter, priorities.PlanningStaleAfter,
			RefreshInterval+BuildTimeout, PrioritiesInterval+BuildTimeout)
	}
}

// Production change that turns it red: read assembling with the default thresholds instead of
// the interval of the cache plus its build timeout, so a repo with a longer interval (serve
// --overview-interval) shows as refreshing part of every cycle.
func TestRepoCacheReadThresholdsFollowCustomInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const interval = 5 * time.Minute
		fakes := map[string]*cacheForge{cacheA: {ovDelay: time.Second, plDelay: time.Second}}
		// A short wake window: no build comes on its own after the one a read starts.
		c := cacheOf([]string{cacheA}, fakes, nil, RepoCacheOptions{RefreshInterval: interval, Wake: time.Second})
		stop := running(c)
		defer stop()
		c.Want([]string{cacheA})
		time.Sleep(2 * time.Second)
		// 200 s old: past the default 150 s, within 300 s + BuildTimeout.
		time.Sleep(200 * time.Second)
		_, _, srcs := c.read(priorities.ForPriorities, []string{cacheA})
		if s := srcs[0]; s.State != priorities.StateReady || s.Refreshing {
			t.Errorf("source = %+v, want ready and not refreshing with interval %v", s, interval)
		}
		// Past 300 s + BuildTimeout without a new build: refreshing.
		time.Sleep(interval + BuildTimeout - 200*time.Second)
		_, _, srcs = c.read(priorities.ForPriorities, []string{cacheA})
		if s := srcs[0]; !s.Refreshing {
			t.Errorf("source = %+v, want refreshing past %v", s, interval+BuildTimeout)
		}
	})
}

// Production change that turns it red: Slugs, Inputs or the sources listing the repos that
// open first and the unopenable ones after, instead of the configuration order.
func TestRepoCacheKeepsConfigurationOrder(t *testing.T) {
	const cacheC, cacheD, cacheX = "o/c", "o/d", "o/x"
	fakes := map[string]*cacheForge{cacheA: {}, cacheC: {}, cacheD: {}}
	// Out of order on purpose: the cache must place them by Pos.
	unopenable := []Unopenable{{Slug: cacheX, Reason: cacheNoToken, Pos: 2}, {Slug: cacheBroken, Reason: cacheNoToken, Pos: 1}}
	c := cacheOf([]string{cacheA, cacheC, cacheD}, fakes, unopenable, RepoCacheOptions{})
	want := []string{cacheA, cacheBroken, cacheX, cacheC, cacheD}
	if got := c.Slugs(); !slices.Equal(got, want) {
		t.Fatalf("Slugs = %v, want %v", got, want)
	}
	_, _, srcs := priorities.Assemble(time.Now(), priorities.ForInbox, priorities.DefaultStaleAfter, c.Inputs(c.Slugs(), nil))
	got := make([]string, 0, len(srcs))
	for _, s := range srcs {
		got = append(got, s.Slug)
	}
	if !slices.Equal(got, want) {
		t.Errorf("sources = %v, want %v", got, want)
	}
}

// Production change that turns it red: Strict with a maxAge other than RefreshInterval +
// BuildTimeout (150 s), or reading Latest, so it waits for fresh data or gives stale data.
func TestRepoCacheStrictWaitsWhenOlderThanIntervalPlusTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const build = 5 * time.Second
		fakes := map[string]*cacheForge{cacheA: {ovDelay: build}}
		// A short wake window: no build comes on its own after the one a Strict starts.
		c := cacheOf([]string{cacheA}, fakes, nil, RepoCacheOptions{Wake: time.Second})
		stop := running(c)
		defer stop()
		strictTook := func() time.Duration {
			t.Helper()
			start := time.Now()
			if _, err := c.Strict(context.Background()); err != nil {
				t.Fatalf("Strict: %v", err)
			}
			return time.Since(start)
		}
		strictTook()
		// 140 s old: given at once; its Want starts a build in the background.
		time.Sleep(140*time.Second - build)
		if d := strictTook(); d != 0 {
			t.Fatalf("Strict on data of 140 s took %v, want at once", d)
		}
		// That build started at 140 s; 151 s later its data is too old.
		time.Sleep(151 * time.Second)
		if d := strictTook(); d != build {
			t.Errorf("Strict on data of 151 s took %v, want %v for a new build", d, build)
		}
	})
}

// Production change that turns it red: NewRepoCache inserting an unopenable path once per
// occurrence, so sources repeat the entry.
func TestRepoCacheUnopenableTwiceIsOneSource(t *testing.T) {
	unopenable := []Unopenable{{Slug: cacheBroken, Reason: cacheNoToken, Pos: 0}, {Slug: cacheBroken, Reason: cacheNoToken, Pos: 2}}
	c := cacheOf([]string{cacheA}, map[string]*cacheForge{cacheA: {}}, unopenable, RepoCacheOptions{})
	if got, want := c.Slugs(), []string{cacheBroken, cacheA}; !slices.Equal(got, want) {
		t.Errorf("Slugs = %v, want %v", got, want)
	}
}
