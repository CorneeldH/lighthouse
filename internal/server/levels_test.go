package server

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/steer"
)

// Classification: cli-output (status and body of the level endpoints). These tests fail when an
// unknown repo stops being 404, an unavailable repo stops being 200 with a reason, an empty list
// becomes null, the default limit changes, or the moment rules differ from the CLI's.

const (
	levelsRepoOK   = "o/ok"
	levelsRepoDown = "o/down"
)

type fakeLevels struct {
	repos     []LevelRepo
	gotSince  time.Time
	gotFilter levellog.Filter
	entries   []levellog.Entry
}

func (f *fakeLevels) Repos() []LevelRepo { return f.repos }

func (f *fakeLevels) check(repo string) error {
	for _, r := range f.repos {
		if r.Repo != repo {
			continue
		}
		if !r.Available {
			return fmt.Errorf("%w: %s", ErrLevelUnavailable, r.Reason)
		}
		return nil
	}
	return ErrUnknownLevelRepo
}

func (f *fakeLevels) Report(repo string, since time.Time) (levelreport.LevelReport, error) {
	f.gotSince = since
	if err := f.check(repo); err != nil {
		return levelreport.LevelReport{}, err
	}
	return levelreport.LevelReport{Installed: true, Level: "strict"}, nil
}

func (f *fakeLevels) Steer(_ context.Context, repo string) (steer.SteerReport, error) {
	if err := f.check(repo); err != nil {
		return steer.SteerReport{}, err
	}
	return steer.SteerReport{Repo: repo, Installed: true, Scope: steer.ScopeLocal}, nil
}

func (f *fakeLevels) Log(repo string, fl levellog.Filter) ([]levellog.Entry, int, error) {
	f.gotFilter = fl
	if err := f.check(repo); err != nil {
		return nil, 0, err
	}
	return f.entries, len(f.entries), nil
}

func newFakeLevels() *fakeLevels {
	return &fakeLevels{repos: []LevelRepo{
		{Repo: levelsRepoOK, Available: true},
		{Repo: levelsRepoDown, Available: false, Reason: "no checkout"},
	}}
}

func levelsGet(f *fakeLevels, target string) *httptest.ResponseRecorder {
	d := testDeps(populated(), nil)
	d.Levels = f
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Host = "127.0.0.1"
	rec := httptest.NewRecorder()
	New(testSite(), d).ServeHTTP(rec, req)
	return rec
}

func wantBody(t *testing.T, rec *httptest.ResponseRecorder, code int, part string) {
	t.Helper()
	if body := rec.Body.String(); rec.Code != code || !strings.Contains(body, part) {
		t.Errorf("got %d %s, want %d containing %s", rec.Code, body, code, part)
	}
}

func TestLevelReposListsRepos(t *testing.T) {
	rec := levelsGet(newFakeLevels(), "/api/levels/repos")
	want := `{"repos":[{"repo":"o/ok","available":true,"reason":""},{"repo":"o/down","available":false,"reason":"no checkout"}]}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != want {
		t.Errorf("got %d %s, want 200 %s", rec.Code, got, want)
	}
}

func TestLevelReposEmptyIsArray(t *testing.T) {
	rec := levelsGet(&fakeLevels{}, "/api/levels/repos")
	wantBody(t, rec, 200, `"repos":[]`)
}

func TestLevelsReportNestedUnderReport(t *testing.T) {
	rec := levelsGet(newFakeLevels(), "/api/levels?repo=o/ok")
	wantBody(t, rec, 200, `"available":true`)
	wantBody(t, rec, 200, `"report":{"installed":true,"level":"strict"`)
}

func TestLevelsUnknownRepoIs404(t *testing.T) {
	for _, target := range []string{"/api/levels?repo=o/none", "/api/levels/log?repo=o/none"} {
		if rec := levelsGet(newFakeLevels(), target); rec.Code != 404 {
			t.Errorf("%s: got %d, want 404", target, rec.Code)
		}
	}
}

func TestLevelsRepoRequired(t *testing.T) {
	if rec := levelsGet(newFakeLevels(), "/api/levels"); rec.Code == 200 {
		t.Errorf("got 200 without repo, want an error")
	}
}

func TestLevelsUnavailableIs200WithReason(t *testing.T) {
	rec := levelsGet(newFakeLevels(), "/api/levels?repo=o/down")
	wantBody(t, rec, 200, `"available":false`)
	wantBody(t, rec, 200, `"reason":"no checkout"`)
	wantBody(t, rec, 200, `"report":null`)
	rec = levelsGet(newFakeLevels(), "/api/levels/log?repo=o/down")
	wantBody(t, rec, 200, `"available":false`)
	wantBody(t, rec, 200, `"reason":"no checkout"`)
	wantBody(t, rec, 200, `"entries":[]`)
}

func TestLevelsSincePassedThrough(t *testing.T) {
	f := newFakeLevels()
	levelsGet(f, "/api/levels?repo=o/ok&since=2026-12-01")
	if want := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC); !f.gotSince.Equal(want) {
		t.Errorf("since = %v, want %v", f.gotSince, want)
	}
	if rec := levelsGet(f, "/api/levels?repo=o/ok&since=nonsense"); rec.Code != 422 {
		t.Errorf("bad since: got %d, want 422", rec.Code)
	}
}

func TestLevelLogDefaultLimit200(t *testing.T) {
	f := newFakeLevels()
	levelsGet(f, "/api/levels/log?repo=o/ok")
	if f.gotFilter.Limit != 200 {
		t.Errorf("limit = %d, want 200", f.gotFilter.Limit)
	}
	levelsGet(f, "/api/levels/log?repo=o/ok&limit=7&component=gate")
	if f.gotFilter.Limit != 7 || f.gotFilter.Component != "gate" {
		t.Errorf("filter = %+v, want limit 7 component gate", f.gotFilter)
	}
}

func TestLevelLogLimitOutOfRangeIs422(t *testing.T) {
	for _, l := range []string{"0", "5001"} {
		if rec := levelsGet(newFakeLevels(), "/api/levels/log?repo=o/ok&limit="+l); rec.Code != 422 {
			t.Errorf("limit %s: got %d, want 422", l, rec.Code)
		}
	}
}

func TestLevelLogEmptyIsArray(t *testing.T) {
	rec := levelsGet(newFakeLevels(), "/api/levels/log?repo=o/ok")
	wantBody(t, rec, 200, `"entries":[]`)
	wantBody(t, rec, 200, `"total":0`)
}

func TestLevelLogReturnsEntries(t *testing.T) {
	f := newFakeLevels()
	f.entries = []levellog.Entry{{Component: "gate", At: time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC), Line: "x"}}
	rec := levelsGet(f, "/api/levels/log?repo=o/ok")
	wantBody(t, rec, 200, `"entries":[{"component":"gate","at":"2026-12-02T08:00:00Z","line":"x"}]`)
	wantBody(t, rec, 200, `"total":1`)
}

func TestLevelLogBadMomentIs422(t *testing.T) {
	for _, q := range []string{"since=nope", "until=nope"} {
		if rec := levelsGet(newFakeLevels(), "/api/levels/log?repo=o/ok&"+q); rec.Code != 422 {
			t.Errorf("%s: got %d, want 422", q, rec.Code)
		}
	}
}

func TestLevelLogSinceAfterUntilIs422(t *testing.T) {
	rec := levelsGet(newFakeLevels(), "/api/levels/log?repo=o/ok&since=2026-12-05&until=2026-12-01")
	if rec.Code != 422 {
		t.Errorf("got %d, want 422", rec.Code)
	}
}

func TestLevelLogSameDayUntilIsInclusive(t *testing.T) {
	f := newFakeLevels()
	rec := levelsGet(f, "/api/levels/log?repo=o/ok&since=2026-12-05&until=2026-12-05")
	if want := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC); rec.Code != 200 || !f.gotFilter.Until.Equal(want) {
		t.Errorf("got %d until %v, want 200 until %v", rec.Code, f.gotFilter.Until, want)
	}
}

func TestLevelRoutesAbsentWithoutLevels(t *testing.T) {
	d := testDeps(populated(), nil)
	d.Levels = nil
	req := httptest.NewRequest(http.MethodGet, "/api/levels/repos", nil)
	req.Host = "127.0.0.1"
	rec := httptest.NewRecorder()
	New(testSite(), d).ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Errorf("got %d, want 404", rec.Code)
	}
}
