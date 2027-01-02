package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

const (
	pathPriorities = "/api/priorities"
	pathInbox      = "/api/inbox"
	cacheC         = "o/c"
	seedSlug       = "o/r"
)

// canned is a build that returns val, or err once set; builds counts its calls.
type canned[T any] struct {
	mu     sync.Mutex
	val    T
	err    error
	builds int
}

func (c *canned[T]) build(context.Context) (T, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.builds++
	return c.val, c.err
}

func (c *canned[T]) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.err = err
}

func (c *canned[T]) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.builds
}

// seed is the canned overview and planning of one repo of seededCache.
type seed struct {
	slug string
	ov   overview.Overview
	pl   priorities.Repo
}

// seededRepo holds the canned builds of one repo of seededCache.
type seededRepo struct {
	ov *canned[overview.Overview]
	pl *canned[priorities.Repo]
}

// seededCache is a RepoCache over seeds, in that order, whose builds return the canned data.
// Each repo has built once; nothing runs, so a new build happens only through rebuild.
func seededCache(t *testing.T, seeds ...seed) (*RepoCache, map[string]*seededRepo) {
	t.Helper()
	srcs := make([]overview.RepoSource, 0, len(seeds))
	for _, s := range seeds {
		srcs = append(srcs, overview.RepoSource{Slug: s.slug, Labels: repoconfig.DefaultLabels()})
	}
	c := NewRepoCache(srcs, nil, RepoCacheOptions{})
	out := make(map[string]*seededRepo, len(seeds))
	for _, s := range seeds {
		sr := &seededRepo{ov: &canned[overview.Overview]{val: s.ov}, pl: &canned[priorities.Repo]{val: s.pl}}
		r := c.repos[s.slug]
		r.overview = NewRefresher(sr.ov.build, time.Hour, time.Hour, time.Minute)
		r.planning = NewRefresher(sr.pl.build, time.Hour, time.Hour, time.Minute)
		out[s.slug] = sr
		rebuild(c, s.slug)
	}
	return c, out
}

// rebuild runs one overview and one planning build of slug.
func rebuild(c *RepoCache, slug string) {
	r := c.repos[slug]
	r.overview.refresh(context.Background())
	r.planning.refresh(context.Background())
}

// sourcesIn decodes the sources of an endpoint body by slug, and their order.
func sourcesIn(t *testing.T, rec *httptest.ResponseRecorder) (map[string]priorities.SourceStatus, []string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	var body struct {
		Sources []priorities.SourceStatus `json:"sources"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	out, order := map[string]priorities.SourceStatus{}, []string{}
	for _, s := range body.Sources {
		out[s.Slug] = s
		order = append(order, s.Slug)
	}
	return out, order
}

// repoSlugs is the slugs of the repos in a /api/priorities body.
func repoSlugs(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	var body struct {
		Repos []priorities.Repo `json:"repos"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	out := []string{}
	for _, r := range body.Repos {
		out = append(out, r.Slug)
	}
	return out
}

// cacheDeps serves c with runs as the runs of the tick state.
func cacheDeps(c *RepoCache, runs func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error)) Deps {
	d := testDeps(populated(), nil)
	d.Cache = c
	d.Runs = runs
	d.Now = func() time.Time { return time.Date(2027, 1, 2, 12, 0, 0, 0, time.Local) }
	return d
}

// testToday is the local date of the clock of cacheDeps.
const testToday = "2027-01-02"

func TestPrioritiesReturnsReposAndRuns(t *testing.T) {
	planned := priorities.Repo{
		Slug: seedSlug,
		Issues: []priorities.Issue{{
			Number: 3, Title: "three", URL: "https://x/3", Labels: []string{"needs_session", "blocked_external"}, PrioWeight: 5, Factor: 2,
			Milestone: &priorities.MilestoneRef{Number: 1, Title: "M1", State: "open", URL: "https://x/m/1"},
			BlockedBy: []priorities.Blocker{{Repo: "o/s", Issue: 9}},
		}},
		Milestones: []priorities.Milestone{
			{Number: 1, Title: "M1", Description: "d", URL: "https://x/m/1", Open: 2, Done: 1, Closed: []priorities.ClosedIssue{{Number: 4, Title: "four", URL: "https://x/4"}}},
			{Number: 2, Title: "M2", Closed: []priorities.ClosedIssue{}},
		},
	}
	ov := overview.Overview{
		Questions: []overview.Question{{Repo: seedSlug, Number: 3, Need: "do"}},
		Statuses:  []overview.IssueStatus{{Repo: seedSlug, Issue: 3, Status: "Ready"}},
	}
	c, _ := seededCache(t, seed{slug: seedSlug, ov: ov, pl: planned})
	rec := get(New(testSite(), cacheDeps(c, noRuns)), pathPriorities)
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	body := decode(t, rec.Body.Bytes())
	if string(body["runs"]) != "[]" {
		t.Errorf("runs = %s, want []", body["runs"])
	}
	var got []priorities.Repo
	if err := json.Unmarshal(body["repos"], &got); err != nil {
		t.Fatal(err)
	}
	want := priorities.Join(planned, ov)
	if !reflect.DeepEqual(got, []priorities.Repo{want}) {
		t.Errorf("repos = %+v, want %+v", got, want)
	}
	var raw []map[string]json.RawMessage
	_ = json.Unmarshal(body["repos"], &raw)
	var issues, milestones []map[string]json.RawMessage
	_ = json.Unmarshal(raw[0]["issues"], &issues)
	_ = json.Unmarshal(raw[0]["milestones"], &milestones)
	if string(issues[0]["labels"]) != `["needs_session","blocked_external"]` || string(issues[0]["open_question"]) != "true" ||
		string(issues[0]["question_need"]) != `"do"` || string(issues[0]["status"]) != `"Ready"` {
		t.Errorf("issue = %s, want the labels, the open question of the overview and its status", raw[0]["issues"])
	}
	if string(milestones[0]["closed"]) != `[{"number":4,"title":"four","url":"https://x/4"}]` {
		t.Errorf("closed = %s", milestones[0]["closed"])
	}
	if string(milestones[1]["closed"]) != "[]" {
		t.Errorf("empty closed = %s, want [] and never null", milestones[1]["closed"])
	}
}

func TestPrioritiesEmptyListsAreArrays(t *testing.T) {
	c, _ := seededCache(t, seed{slug: seedSlug})
	rec := getURL(New(testSite(), cacheDeps(c, noRuns)), pathPriorities+"?repos=none")
	body := decode(t, rec.Body.Bytes())
	if string(body["repos"]) != "[]" || string(body["runs"]) != "[]" {
		t.Errorf("body = %s, want both lists as []", rec.Body)
	}
}

// Production change that turns it red: a missing cache or one without repos answered as an
// empty 200, or a cache of only unopenable repos answered 503 so its failed source is hidden.
func TestPrioritiesNoForgeConfiguredIs503(t *testing.T) {
	for _, path := range []string{pathPriorities, pathInbox} {
		for name, c := range map[string]*RepoCache{"nil": nil, "no repos": NewRepoCache(nil, nil, RepoCacheOptions{})} {
			if rec := get(New(testSite(), cacheDeps(c, noRuns)), path); rec.Code != http.StatusServiceUnavailable {
				t.Errorf("%s with %s cache: status = %d, want 503, body %s", path, name, rec.Code, rec.Body)
			}
		}
		only := NewRepoCache(nil, []Unopenable{{Slug: cacheBroken, Reason: cacheNoToken}}, RepoCacheOptions{})
		got, _ := sourcesIn(t, get(New(testSite(), cacheDeps(only, noRuns)), path))
		if s := got[cacheBroken]; s.State != priorities.StateFailed || s.Error != cacheNoToken {
			t.Errorf("%s: unopenable source = %+v, want failed with %q", path, s, cacheNoToken)
		}
	}
}

func TestPrioritiesRunsComeFromRunsDep(t *testing.T) {
	runs := func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error) {
		return []dispatch.RunView{
			{Repo: "o/r", Issue: 3, State: "open", Phase: "build", Title: "ignored"},
			{Repo: "o/s", Issue: 4, State: "parked", Phase: "plan"},
		}, nil, nil, nil
	}
	c, _ := seededCache(t, seed{slug: seedSlug})
	rec := get(New(testSite(), cacheDeps(c, runs)), pathPriorities)
	var body struct {
		Runs []priorities.Run `json:"runs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	want := []priorities.Run{
		{Repo: "o/r", Issue: 3, State: "open", Phase: "build"},
		{Repo: "o/s", Issue: 4, State: "parked", Phase: "plan"},
	}
	if !reflect.DeepEqual(body.Runs, want) {
		t.Errorf("runs = %+v, want %+v", body.Runs, want)
	}
}

func TestPrioritiesRunsErrorIs500(t *testing.T) {
	runs := func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error) {
		return nil, nil, nil, errors.New("db closed")
	}
	c, _ := seededCache(t, seed{slug: seedSlug})
	rec := get(New(testSite(), cacheDeps(c, runs)), pathPriorities)
	if rec.Code != 500 {
		t.Fatalf("status = %d, want 500, body %s", rec.Code, rec.Body)
	}
}

// liveCache is a running RepoCache over fakes in the order of slugs, served by a handler.
func liveCache(slugs []string, fakes map[string]*cacheForge) (http.Handler, func()) {
	c := cacheOf(slugs, fakes, nil, RepoCacheOptions{})
	return New(testSite(), cacheDeps(c, noRuns)), running(c)
}

// Production change that turns it red: repos=none read as "every repo" (or as absent), or the
// endpoint calling Want for repos it was not asked for.
func TestPrioritiesReposNoneMakesNoForgeCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fakes := map[string]*cacheForge{cacheA: {}, cacheB: {}}
		h, stop := liveCache([]string{cacheA, cacheB}, fakes)
		defer stop()
		var rec *httptest.ResponseRecorder
		for range 3 {
			rec = getURL(h, pathPriorities+"?repos=none")
			time.Sleep(5 * time.Minute)
		}
		got, order := sourcesIn(t, rec)
		if !reflect.DeepEqual(order, []string{cacheA, cacheB}) {
			t.Errorf("sources = %v, want every repo", order)
		}
		for _, s := range []string{cacheA, cacheB} {
			wantState(t, got, s, priorities.StateOff)
			if n := fakes[s].calls.Load(); n != 0 {
				t.Errorf("forge calls of %s = %d, want 0", s, n)
			}
		}
	})
}

// Production change that turns it red: the repos or hidden parameter ignored, so every repo is read and
// shown, or the sources narrowed to the asked repos.
func TestPrioritiesParamsSelectOnly(t *testing.T) {
	for _, query := range []string{"?repos=" + cacheA, "?hidden=" + cacheB, "?repos=" + cacheA + "," + cacheB + "&hidden=" + cacheB} {
		t.Run(query, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fakes := map[string]*cacheForge{cacheA: {ovDelay: time.Second}, cacheB: {}}
				h, stop := liveCache([]string{cacheA, cacheB}, fakes)
				defer stop()
				getURL(h, pathPriorities+query)
				time.Sleep(2 * time.Second)
				rec := getURL(h, pathPriorities+query)
				got, _ := sourcesIn(t, rec)
				wantState(t, got, cacheA, priorities.StateReady)
				wantState(t, got, cacheB, priorities.StateOff)
				if s := repoSlugs(t, rec); !reflect.DeepEqual(s, []string{cacheA}) {
					t.Errorf("repos = %v, want only %s", s, cacheA)
				}
				if n := fakes[cacheB].calls.Load(); n != 0 {
					t.Errorf("forge calls of %s = %d, want 0", cacheB, n)
				}
			})
		})
	}
}

// Production change that turns it red: an unknown, repeated or empty slug in repos or hidden
// refused with a 4xx, or an unknown slug added to the sources.
func TestPrioritiesUnknownSlugIgnored(t *testing.T) {
	for _, target := range []string{
		pathPriorities + "?repos=o/gone,%20" + cacheA + ",%20" + cacheA + ",,",
		pathInbox + "?hidden=o/gone,%20" + cacheB + ",%20" + cacheB + ",,",
	} {
		t.Run(target, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fakes := map[string]*cacheForge{cacheA: {ovDelay: time.Second}, cacheB: {}}
				h, stop := liveCache([]string{cacheA, cacheB}, fakes)
				defer stop()
				getURL(h, target)
				time.Sleep(2 * time.Second)
				got, order := sourcesIn(t, getURL(h, target))
				if !reflect.DeepEqual(order, []string{cacheA, cacheB}) {
					t.Errorf("sources = %v, want only the configured repos", order)
				}
				wantState(t, got, cacheA, priorities.StateReady)
				wantState(t, got, cacheB, priorities.StateOff)
			})
		})
	}
}

// Production change that turns it red: one failing or hanging repo failing the whole endpoint
// (502), or hiding the repo that did build.
func TestPrioritiesFailedRepoIsNot502AndOtherRepoShows(t *testing.T) {
	for _, path := range []string{pathPriorities, pathInbox} {
		t.Run(path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fakes := map[string]*cacheForge{cacheA: {}, cacheB: {hang: true}, cacheC: {ovDelay: time.Second}}
				fakes[cacheA].ovFail.Store(true)
				h, stop := liveCache([]string{cacheA, cacheB, cacheC}, fakes)
				defer stop()
				getURL(h, path)
				time.Sleep(BuildTimeout + time.Second)
				rec := getURL(h, path)
				got, _ := sourcesIn(t, rec)
				wantState(t, got, cacheA, priorities.StateFailed)
				wantState(t, got, cacheB, priorities.StateFailed)
				wantState(t, got, cacheC, priorities.StateReady)
				if !strings.Contains(got[cacheA].Error, cacheDown) || !strings.Contains(got[cacheB].Error, "deadline") {
					t.Errorf("errors = %q / %q, want the forge error and the deadline", got[cacheA].Error, got[cacheB].Error)
				}
				if s := repoSlugs(t, rec); path == pathPriorities && !reflect.DeepEqual(s, []string{cacheC}) {
					t.Errorf("repos = %v, want only %s", s, cacheC)
				}
			})
		})
	}
}

// Production change that turns it red: an endpoint waiting for the first build of a wanted
// repo (as Strict does), so a slow or hanging forge holds the page.
func TestEndpointsNeverWaitForTheForge(t *testing.T) {
	for _, path := range []string{pathPriorities, pathInbox} {
		t.Run(path, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fakes := map[string]*cacheForge{cacheA: {hang: true}, cacheB: {ovDelay: 30 * time.Second, plDelay: 30 * time.Second}}
				h, stop := liveCache([]string{cacheA, cacheB}, fakes)
				defer stop()
				start := time.Now()
				rec := getURL(h, path)
				if took := time.Since(start); took != 0 {
					t.Errorf("request took %s, want 0: it must not wait for the forge", took)
				}
				got, _ := sourcesIn(t, rec)
				wantState(t, got, cacheA, priorities.StateLoading)
				wantState(t, got, cacheB, priorities.StateLoading)
			})
		})
	}
}

// Production change that turns it red: a list that is empty after splitting and trimming read
// as "no repo" (only the literal none is), or as hiding every repo.
func TestEmptyRepoListIsEveryRepo(t *testing.T) {
	for _, target := range []string{
		pathPriorities + "?repos=,", pathPriorities + "?repos=,,", pathPriorities + "?repos=%20",
		pathInbox + "?hidden=,", pathInbox + "?hidden=,,", pathInbox + "?hidden=%20",
	} {
		c, _ := seededCache(t, seed{slug: seedSlug})
		got, _ := sourcesIn(t, getURL(New(testSite(), cacheDeps(c, noRuns)), target))
		if got[seedSlug].State != priorities.StateReady {
			t.Errorf("%s: %s = %+v, want ready (asked for)", target, seedSlug, got[seedSlug])
		}
	}
}
