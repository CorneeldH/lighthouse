package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/CorneeldH/lighthouse/internal/direction"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/backlogjudge"
	"github.com/CorneeldH/lighthouse/internal/brakefaults"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hubsync"
	"github.com/CorneeldH/lighthouse/internal/inboxact"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

func noLeftovers(context.Context) ([]workplace.Leftover, error) { return []workplace.Leftover{}, nil }

func noRuns(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error) {
	return nil, nil, nil, nil
}

// testDeps serves src as the one repo o/r, with no leftovers and no runs. A non-nil board
// puts the repo on a board and narrows it to the issues in Status Controller.
func testDeps(src forge.Forge, board *fakeBoard) Deps {
	repo := overview.RepoSource{Slug: "o/r", Src: src}
	if board != nil {
		repo.Src = boardedSource{src, board}
		repo.Board, repo.Controller = true, true
	}
	repos := []overview.RepoSource{repo}
	return Deps{
		Report:    fakeReport,
		Forge:     repos,
		Overview:  func(ctx context.Context) (overview.Overview, error) { return overview.BuildAll(ctx, repos) },
		Leftovers: noLeftovers,
		Runs:      noRuns,
		// Not running: a test that reads it seeds or runs its own. Set so the OpenAPI snapshot
		// includes the milestone-rank endpoint.
		Cache:          NewRepoCache(repos, nil, RepoCacheOptions{}),
		PriorityForges: map[string]forge.Forge{},
		// Set so the OpenAPI snapshot includes the telemetry endpoints.
		Telemetry: &fakeTelemetry{},
		// Set so the OpenAPI snapshot includes the level endpoints.
		Levels: newFakeLevels(),
		// Set so the OpenAPI snapshot includes the direction endpoint.
		Direction: func(context.Context, string) (direction.Direction, error) { return direction.Direction{}, nil },
		// Set so the OpenAPI snapshot includes the scheduled endpoints.
		ScheduledFailures: func(context.Context) ([]runs.Failure, error) { return nil, nil },
		MarkScheduledSeen: func(context.Context, string, string, string) ([]runs.Failure, error) { return nil, nil },
		// Set so the OpenAPI snapshot includes the brake endpoints.
		BrakeFaults:    func(context.Context) ([]brakefaults.Fault, error) { return nil, nil },
		MarkBrakeFault: func(context.Context, int64) ([]brakefaults.Fault, error) { return nil, nil },
		// Set so the OpenAPI snapshot includes the hub endpoints.
		HubIngest: http.NotFoundHandler(),
		HubLevel:  func(context.Context, string) (hubsync.HubLevelReport, error) { return hubsync.HubLevelReport{}, nil },
		// Set so the OpenAPI snapshot includes the settings endpoints.
		Settings: &fakeSettings{},
		// Set so the OpenAPI snapshot includes the inbox action endpoints.
		AnswerInbox: func(context.Context, string, inboxact.AnswerRequest) (inboxact.Result, error) {
			return inboxact.Result{}, nil
		},
		DoneInbox:  func(context.Context, string, int, int64) (inboxact.Result, error) { return inboxact.Result{}, nil },
		AnswerRole: func(context.Context) InboxRole { return InboxRole{} },
		// Set so the OpenAPI snapshot includes the backlog endpoints.
		BacklogSuggestions: func(context.Context, string) (backlogjudge.Report, error) { return backlogjudge.Report{}, nil },
		BacklogJudge:       func(context.Context, string) error { return nil },
	}
}

// fakeSource serves canned issues and comments, or err from OpenIssues.
type fakeSource struct {
	forge.Forge
	issues   []forge.Issue
	comments map[int][]protocol.Comment
	err      error
}

func (f fakeSource) OpenIssues(context.Context) ([]forge.Issue, error) { return f.issues, f.err }

func (f fakeSource) OpenPRs(context.Context) ([]forge.OpenPR, error) { return nil, nil }

func (f fakeSource) Comments(_ context.Context, n int) ([]protocol.Comment, error) {
	return f.comments[n], nil
}

func populated() fakeSource {
	return fakeSource{
		issues: []forge.Issue{
			{Number: 1, Title: "one", URL: "https://x/issues/1", Comments: 1},
			{Number: 2, Title: "two", URL: "https://x/issues/2", Comments: 1},
		},
		comments: map[int][]protocol.Comment{
			1: {{Body: "🤖 Question\n\nWhich port?", CreatedAt: "2026-01-01T00:00:00Z", URL: "https://x/c1"}},
			2: {{Body: "🤖 Returned\nreason: too big", CreatedAt: "2026-01-01T00:00:00Z", URL: "https://x/c2"}},
		},
	}
}

func decode(t *testing.T, body []byte) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	return m
}

func TestQuestionsEndpoint(t *testing.T) {
	rec := get(New(testSite(), testDeps(populated(), nil)), "/api/questions")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	var body struct {
		Questions []map[string]any `json:"questions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Questions) != 1 {
		t.Fatalf("questions = %v, want one", body.Questions)
	}
	q := body.Questions[0]
	want := map[string]any{"number": 1.0, "title": "one", "url": "https://x/issues/1", "answer_url": "https://x/c1"}
	for k, v := range want {
		if q[k] != v {
			t.Errorf("%s = %v, want %v", k, q[k], v)
		}
	}
	if s, _ := q["question"].(string); !strings.Contains(s, "Which port?") {
		t.Errorf("question = %v", q["question"])
	}
}

func TestReturnedEndpoint(t *testing.T) {
	rec := get(New(testSite(), testDeps(populated(), nil)), "/api/returned")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	var body struct {
		Returned []map[string]any `json:"returned"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Returned) != 1 {
		t.Fatalf("returned = %v, want one", body.Returned)
	}
	r := body.Returned[0]
	want := map[string]any{"number": 2.0, "title": "two", "url": "https://x/issues/2", "reason": "too big"}
	for k, v := range want {
		if r[k] != v {
			t.Errorf("%s = %v, want %v", k, r[k], v)
		}
	}
}

var listRoutes = []struct{ path, key string }{{"/api/questions", "questions"}, {"/api/returned", "returned"}}

func TestEmptyListIsArray(t *testing.T) {
	for _, route := range listRoutes {
		rec := get(New(testSite(), testDeps(stubSource{}, nil)), route.path)
		if rec.Code != 200 {
			t.Fatalf("%s: status = %d", route.path, rec.Code)
		}
		if got := string(decode(t, rec.Body.Bytes())[route.key]); got != "[]" {
			t.Errorf("%s: %s = %s, want []", route.path, route.key, got)
		}
	}
}

func TestQuestionsEmptyOverviewSerialisesEmptyArray(t *testing.T) {
	d := testDeps(stubSource{}, nil)
	d.Overview = func(context.Context) (overview.Overview, error) { return overview.Overview{}, nil }
	h := New(testSite(), d)
	for _, route := range listRoutes {
		rec := get(h, route.path)
		if rec.Code != 200 {
			t.Fatalf("%s: status = %d", route.path, rec.Code)
		}
		if got := strings.TrimSpace(rec.Body.String()); got != `{"`+route.key+`":[]}` {
			t.Errorf("%s: body = %s, want {%q:[]}", route.path, got, route.key)
		}
	}
}

func TestEndpointNotConfigured(t *testing.T) {
	assertEndpointError(t, fmt.Errorf("forge: %w", forge.ErrNotConfigured), 503)
}

func TestEndpointForgeDown(t *testing.T) {
	assertEndpointError(t, errors.New("dial tcp: connection refused"), 502)
}

func assertEndpointError(t *testing.T, err error, status int) {
	t.Helper()
	for _, route := range listRoutes {
		rec := get(New(testSite(), testDeps(fakeSource{err: err}, nil)), route.path)
		if rec.Code != status {
			t.Fatalf("%s: status = %d, want %d, body %s", route.path, rec.Code, status, rec.Body)
		}
		if _, ok := decode(t, rec.Body.Bytes())[route.key]; ok {
			t.Errorf("%s: error body has key %q: %s", route.path, route.key, rec.Body)
		}
	}
}

func TestCleanupEndpoint(t *testing.T) {
	want := workplace.Leftover{Repo: "o/r", Issue: 7, WorkspaceID: "ws-1", Path: "/w/ws-1", Reason: "dirty worktree"}
	leftovers := func(context.Context) ([]workplace.Leftover, error) { return []workplace.Leftover{want}, nil }
	d := testDeps(stubSource{}, nil)
	d.Leftovers = leftovers
	rec := get(New(testSite(), d), "/api/cleanup")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	got := string(decode(t, rec.Body.Bytes())["cleanup"])
	const wantJSON = `[{"repo":"o/r","issue":7,"workspace_id":"ws-1","path":"/w/ws-1","reason":"dirty worktree"}]`
	if got != wantJSON {
		t.Errorf("cleanup = %s, want %s", got, wantJSON)
	}
}

func TestCleanupEndpointEmptyIsArray(t *testing.T) {
	nilList := func(context.Context) ([]workplace.Leftover, error) { return nil, nil }
	d := testDeps(stubSource{}, nil)
	d.Leftovers = nilList
	rec := get(New(testSite(), d), "/api/cleanup")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := string(decode(t, rec.Body.Bytes())["cleanup"]); got != "[]" {
		t.Errorf("cleanup = %s, want []", got)
	}
}

func TestCleanupEndpointError(t *testing.T) {
	leftovers := func(context.Context) ([]workplace.Leftover, error) { return nil, errors.New("db closed") }
	d := testDeps(stubSource{}, nil)
	d.Leftovers = leftovers
	rec := get(New(testSite(), d), "/api/cleanup")
	if rec.Code != 500 {
		t.Fatalf("status = %d, want 500, body %s", rec.Code, rec.Body)
	}
	if _, ok := decode(t, rec.Body.Bytes())["cleanup"]; ok {
		t.Errorf("error body has key cleanup: %s", rec.Body)
	}
}

// fakeBoard serves the given issue numbers as o/r issues in Status Controller.
type fakeBoard struct{ controller []int }

// only is a board with just the given issues in Status Controller.
func only(numbers ...int) *fakeBoard { return &fakeBoard{controller: numbers} }

// boardedSource is src with the board of b.
type boardedSource struct {
	forge.Forge
	b *fakeBoard
}

func (s boardedSource) BoardStatuses(ctx context.Context) ([]forge.BoardItem, error) {
	return s.BoardItems(ctx)
}

func (s boardedSource) BoardItems(context.Context) ([]forge.BoardItem, error) {
	items := []forge.BoardItem{}
	for _, n := range s.b.controller {
		items = append(items, forge.BoardItem{Repo: "o/r", Issue: n, Status: "Controller"})
	}
	return items, nil
}

// listLen returns the length of the JSON list under key in an endpoint body.
func listLen(t *testing.T, body []byte, key string) int {
	t.Helper()
	var list []json.RawMessage
	if err := json.Unmarshal(decode(t, body)[key], &list); err != nil {
		t.Fatalf("%s in %s: %v", key, body, err)
	}
	if list == nil {
		t.Fatalf("%s is null in %s, want a list", key, body)
	}
	return len(list)
}

func TestQuestionsEndpointFilter(t *testing.T) {
	// Issue 1 has the open question; the filter keeps only 2.
	rec := get(New(testSite(), testDeps(populated(), only(2))), "/api/questions")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if n := listLen(t, rec.Body.Bytes(), "questions"); n != 0 {
		t.Errorf("questions = %s, want empty", rec.Body)
	}
	rec = get(New(testSite(), testDeps(populated(), nil)), "/api/questions")
	if n := listLen(t, rec.Body.Bytes(), "questions"); n != 1 {
		t.Errorf("questions without filter = %s, want one", rec.Body)
	}
}

func TestReturnedEndpointFilter(t *testing.T) {
	// Issue 2 is returned; the filter keeps only 1.
	rec := get(New(testSite(), testDeps(populated(), only(1))), "/api/returned")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if n := listLen(t, rec.Body.Bytes(), "returned"); n != 0 {
		t.Errorf("returned = %s, want empty", rec.Body)
	}
	rec = get(New(testSite(), testDeps(populated(), nil)), "/api/returned")
	if n := listLen(t, rec.Body.Bytes(), "returned"); n != 1 {
		t.Errorf("returned without filter = %s, want one", rec.Body)
	}
}

func TestRunsList(t *testing.T) {
	at := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	d := testDeps(stubSource{}, nil)
	d.Runs = func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error) {
		return []dispatch.RunView{{Repo: "o/r", Issue: 7, Title: "zeven", State: "open", Command: "/lighthouse-start-issue 7",
				Phase: "start-issue", Trigger: "board", Profile: "software", WorkspaceID: "ws-7", StartedAt: at, Stand: "working", At: at}},
			[]dispatch.DeferredView{{Repo: "o/r", Issue: 8, Title: "acht", Reason: "no slot", At: at}}, nil, nil
	}
	rec := get(New(testSite(), d), "/api/runs")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	body := decode(t, rec.Body.Bytes())
	const wantRuns = `[{"repo":"o/r","issue":7,"title":"zeven","state":"open","command":"/lighthouse-start-issue 7",` +
		`"phase":"start-issue","task":0,"tasks":0,"step":"",` +
		`"trigger":"board","profile":"software","workspace_id":"ws-7","started_at":"2026-11-01T09:00:00Z",` +
		`"stand":"working","at":"2026-11-01T09:00:00Z"}]`
	if got := string(body["runs"]); got != wantRuns {
		t.Errorf("runs = %s, want %s", got, wantRuns)
	}
	const wantDeferred = `[{"repo":"o/r","issue":8,"title":"acht","reason":"no slot","at":"2026-11-01T09:00:00Z"}]`
	if got := string(body["deferred"]); got != wantDeferred {
		t.Errorf("deferred = %s, want %s", got, wantDeferred)
	}
}

// A busy workplace shows in /api/runs as a deferred row, and a question answered only by an
// author the repo does not trust stays in /api/questions.
func TestRunsDeferredAndUntrustedAnswerStayVisible(t *testing.T) {
	at := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	src := fakeSource{
		issues: []forge.Issue{{Number: 1, Title: "one", URL: "https://x/issues/1", Comments: 2}},
		comments: map[int][]protocol.Comment{1: {
			{Body: "🤖 Question\n\nWhich port?", CreatedAt: "2026-01-01T00:00:00Z", URL: "https://x/c1"},
			{Author: "stranger", Body: "8080", CreatedAt: "2026-01-02T00:00:00Z"},
		}},
	}
	d := testDeps(src, nil)
	repos := d.Forge
	repos[0].NewTrusted = func() overview.Trusted {
		return func(context.Context, string) (bool, error) { return false, nil }
	}
	d.Runs = func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error) {
		return nil, []dispatch.DeferredView{{Repo: "o/r", Issue: 1, Title: "one", Reason: "workplace busy: session other", At: at}}, nil, nil
	}
	h := New(testSite(), d)
	rec := get(h, "/api/runs")
	if got := string(decode(t, rec.Body.Bytes())["deferred"]); !strings.Contains(got, `"reason":"workplace busy: session other"`) {
		t.Errorf("deferred = %s, want the busy workplace", got)
	}
	rec = get(h, "/api/questions")
	if n := listLen(t, rec.Body.Bytes(), "questions"); n != 1 {
		t.Errorf("questions = %s, want the question open", rec.Body)
	}
}

// AC 4 (#121): GET /api/runs lists two open scheduled runs of one repo in the same list as an
// issue run, each with its schedule, and a scheduled deferral in the deferred list.
func TestRunsListScheduled(t *testing.T) {
	at := time.Date(2026, 11, 16, 5, 0, 0, 0, time.UTC)
	prAt := time.Date(2026, 11, 16, 4, 40, 0, 0, time.UTC)
	d := testDeps(stubSource{}, nil)
	d.Runs = func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error) {
		return []dispatch.RunView{
				{Repo: "o/r", Schedule: "codebase-map", State: "open", Trigger: "scheduled", StartedAt: at, PRAt: prAt, At: at},
				{Repo: "o/r", Schedule: "reflect", State: "open", Trigger: "scheduled", StartedAt: at, At: at},
				{Repo: "o/r", Issue: 7, Title: "zeven", State: "open", Trigger: "board", StartedAt: at, At: at},
			},
			[]dispatch.DeferredView{{Repo: "o/r", Schedule: "nightly", Reason: "usage", At: at}}, nil, nil
	}
	rec := get(New(testSite(), d), "/api/runs")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	var body struct {
		Runs []struct {
			Issue    int     `json:"issue"`
			Schedule *string `json:"schedule"`
			PRAt     *string `json:"pr_at"`
		} `json:"runs"`
		Deferred []struct {
			Issue    int    `json:"issue"`
			Schedule string `json:"schedule"`
		} `json:"deferred"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Runs) != 3 {
		t.Fatalf("runs = %s, want 3", rec.Body)
	}
	str := func(p *string) string {
		if p == nil {
			return "<absent>"
		}
		return *p
	}
	got := []string{}
	for _, r := range body.Runs {
		got = append(got, fmt.Sprintf("%d %s %s", r.Issue, str(r.Schedule), str(r.PRAt)))
	}
	want := []string{"0 codebase-map 2026-11-16T04:40:00Z", "0 reflect <absent>", "7 <absent> <absent>"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("runs = %q, want %q", got, want)
	}
	if len(body.Deferred) != 1 || body.Deferred[0].Schedule != "nightly" || body.Deferred[0].Issue != 0 {
		t.Errorf("deferred = %s, want the deferral of nightly", rec.Body)
	}
}

func TestRunsMeta(t *testing.T) {
	d := testDeps(stubSource{}, nil)
	d.RunsMeta = RunsMeta{WorkspaceURL: "http://127.0.0.1:8091", Night: "21:00-08:00"}
	rec := get(New(testSite(), d), "/api/runs")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	body := decode(t, rec.Body.Bytes())
	if got := string(body["workspace_url"]); got != `"http://127.0.0.1:8091"` {
		t.Errorf("workspace_url = %s", got)
	}
	if got := string(body["night"]); got != `"21:00-08:00"` {
		t.Errorf("night = %s", got)
	}
}

func TestRunsEmpty(t *testing.T) {
	rec := get(New(testSite(), testDeps(stubSource{}, nil)), "/api/runs")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"runs":[],"deferred":[],"waiting":[],"workspace_url":"","night":""}` {
		t.Errorf("body = %s, want empty runs, deferred, workspace_url and night", got)
	}
}

func TestRunsError(t *testing.T) {
	d := testDeps(stubSource{}, nil)
	d.Runs = func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error) {
		return nil, nil, nil, errors.New("db closed")
	}
	rec := get(New(testSite(), d), "/api/runs")
	if rec.Code != 500 {
		t.Fatalf("status = %d, want 500, body %s", rec.Code, rec.Body)
	}
	if _, ok := decode(t, rec.Body.Bytes())["runs"]; ok {
		t.Errorf("error body has key runs: %s", rec.Body)
	}
}

// Production change that turns it red: the strict endpoints building per request instead of
// reading the overview refresher of the cache.
func TestEndpointsShareOneBuild(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fakes := map[string]*cacheForge{cacheA: {ovDelay: time.Second}}
		c := cacheOf([]string{cacheA}, fakes, nil, RepoCacheOptions{})
		stop := running(c)
		defer stop()
		d := testDeps(stubSource{}, nil)
		d.Overview = c.Strict
		h := New(testSite(), d)
		for _, path := range []string{"/api/questions", "/api/returned", "/api/questions", "/api/returned"} {
			if rec := get(h, path); rec.Code != 200 {
				t.Fatalf("%s: status %d, body %s", path, rec.Code, rec.Body)
			}
		}
		if got := fakes[cacheA].calls.Load(); got != 1 {
			t.Errorf("forge calls = %d, want 1", got)
		}
	})
}

// Production change that turns it red: Strict giving the last good overview after a failed
// build, as /api/priorities may.
func TestQuestionsReturnsBadGatewayAfterGoodThenFailedBuild(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fakes := map[string]*cacheForge{cacheA: {ovDelay: time.Second}}
		c := cacheOf([]string{cacheA}, fakes, nil, RepoCacheOptions{})
		stop := running(c)
		defer stop()
		d := testDeps(stubSource{}, nil)
		d.Overview = c.Strict
		h := New(testSite(), d)
		for _, route := range listRoutes {
			if rec := get(h, route.path); rec.Code != 200 {
				t.Fatalf("%s: status %d before the failure, body %s", route.path, rec.Code, rec.Body)
			}
		}
		fakes[cacheA].ovFail.Store(true)
		time.Sleep(RefreshInterval + 2*time.Second)
		for _, route := range listRoutes {
			rec := get(h, route.path)
			if rec.Code != 502 {
				t.Errorf("%s: status %d, want 502", route.path, rec.Code)
			}
			if _, ok := decode(t, rec.Body.Bytes())[route.key]; ok {
				t.Errorf("%s: body has %q: %s", route.path, route.key, rec.Body)
			}
		}
	})
}

// Production change that turns it red: Strict reading the snapshot without waiting, so a repo
// that slept past its wake window answers with old data.
func TestQuestionsWaitsForBuildWhenOlderThanIntervalPlusTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const build = 5 * time.Second
		fakes := map[string]*cacheForge{cacheA: {ovDelay: build}}
		c := cacheOf([]string{cacheA}, fakes, nil, RepoCacheOptions{})
		stop := running(c)
		defer stop()
		d := testDeps(stubSource{}, nil)
		d.Overview = c.Strict
		h := New(testSite(), d)
		get(h, "/api/questions")
		time.Sleep(WakeWindow + RefreshInterval + BuildTimeout)
		before, start := fakes[cacheA].calls.Load(), time.Now()
		if rec := get(h, "/api/questions"); rec.Code != 200 {
			t.Fatalf("status %d, body %s", rec.Code, rec.Body)
		}
		if waited := time.Since(start); waited != build {
			t.Errorf("waited %s, want the %s of a new build", waited, build)
		}
		if n := fakes[cacheA].calls.Load() - before; n != 1 {
			t.Errorf("forge calls = %d, want 1 new build", n)
		}
	})
}
