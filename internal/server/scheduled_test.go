package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/runs"
)

// Classification: cli-output (status and body of the scheduled endpoints). These tests fail when
// a failure loses a field, an empty list becomes null, the seen POST passes the wrong arguments,
// skips the 415/403 guards or the through check, or maps a refused mark to anything but 422.

// seenCall is one call of the fake MarkScheduledSeen.
type seenCall struct{ repo, schedule, through string }

// fakeSeen records its calls and answers with list, or with err.
type fakeSeen struct {
	mu    sync.Mutex
	calls []seenCall
	list  []runs.Failure
	err   error
}

func (f *fakeSeen) mark(_ context.Context, repo, schedule, through string) ([]runs.Failure, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, seenCall{repo, schedule, through})
	return f.list, f.err
}

func (f *fakeSeen) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

var twoFailures = []runs.Failure{
	{Repo: "o/a", Schedule: "reflect", Slot: "20261116T0300", Reason: "session timed out",
		EndedAt: "2026-11-16T03:10:00Z", RunID: 2, Count: 2, SeenAt: ""},
	{Repo: "o/b", Schedule: "map-refresh", Slot: "20261114T0300", Reason: "boom",
		EndedAt: "2026-11-14T03:10:00Z", RunID: 1, Count: 1, SeenAt: "2026-11-13T08:00:00Z"},
}

const twoFailuresJSON = `{"failures":[` +
	`{"repo":"o/a","schedule":"reflect","slot":"20261116T0300","reason":"session timed out","ended_at":"2026-11-16T03:10:00Z","run_id":2,"count":2,"seen_at":""},` +
	`{"repo":"o/b","schedule":"map-refresh","slot":"20261114T0300","reason":"boom","ended_at":"2026-11-14T03:10:00Z","run_id":1,"count":1,"seen_at":"2026-11-13T08:00:00Z"}]}`

// scheduledHandler serves list from ScheduledFailures and seen as MarkScheduledSeen.
func scheduledHandler(list []runs.Failure, seen *fakeSeen) http.Handler {
	d := testDeps(populated(), nil)
	d.ScheduledFailures = func(context.Context) ([]runs.Failure, error) { return list, nil }
	d.MarkScheduledSeen = seen.mark
	return New(testSite(), d)
}

func getFailures(t *testing.T, h http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/scheduled/failures", nil)
	req.Host = rankHost
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func postSeen(h http.Handler, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/scheduled/seen", strings.NewReader(body))
	req.Host = rankHost
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const seenBody = `{"repo":"o/a","schedule":"reflect","through":"2026-11-16T03:10:00Z"}`

func TestScheduledFailuresList(t *testing.T) {
	rec := getFailures(t, scheduledHandler(twoFailures, &fakeSeen{}))
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != twoFailuresJSON {
		t.Errorf("body =\n%s\nwant\n%s", got, twoFailuresJSON)
	}
}

func TestScheduledFailuresEmptyIsArray(t *testing.T) {
	rec := getFailures(t, scheduledHandler(nil, &fakeSeen{}))
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != `{"failures":[]}` {
		t.Errorf("got %d %s, want 200 {\"failures\":[]}", rec.Code, got)
	}
}

func TestScheduledFailuresError(t *testing.T) {
	d := testDeps(populated(), nil)
	d.ScheduledFailures = func(context.Context) ([]runs.Failure, error) { return nil, errors.New("disk gone") }
	d.MarkScheduledSeen = (&fakeSeen{}).mark
	rec := getFailures(t, New(testSite(), d))
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "disk gone") {
		t.Errorf("got %d %s, want 500 naming the error", rec.Code, rec.Body)
	}
}

func TestScheduledSeenPost(t *testing.T) {
	seen := &fakeSeen{list: twoFailures[1:]}
	rec := postSeen(scheduledHandler(nil, seen), seenBody, okHeaders)
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	const want = `{"failures":[{"repo":"o/b","schedule":"map-refresh","slot":"20261114T0300","reason":"boom","ended_at":"2026-11-14T03:10:00Z","run_id":1,"count":1,"seen_at":"2026-11-13T08:00:00Z"}]}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Errorf("body =\n%s\nwant\n%s", got, want)
	}
	wantCall := seenCall{"o/a", "reflect", "2026-11-16T03:10:00Z"}
	if len(seen.calls) != 1 || seen.calls[0] != wantCall {
		t.Errorf("calls = %+v, want [%+v]", seen.calls, wantCall)
	}
}

func TestScheduledSeenEmptyIsArray(t *testing.T) {
	rec := postSeen(scheduledHandler(nil, &fakeSeen{}), seenBody, okHeaders)
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != `{"failures":[]}` {
		t.Errorf("got %d %s, want 200 {\"failures\":[]}", rec.Code, got)
	}
}

func TestScheduledSeenNotJSON(t *testing.T) {
	for _, ct := range []string{"", "text/plain"} {
		t.Run(fmt.Sprintf("%q", ct), func(t *testing.T) {
			seen := &fakeSeen{}
			headers := map[string]string{"Origin": "http://" + rankHost}
			if ct != "" {
				headers["Content-Type"] = ct
			}
			rec := postSeen(scheduledHandler(nil, seen), seenBody, headers)
			if rec.Code != 415 {
				t.Errorf("status = %d, want 415, body %s", rec.Code, rec.Body)
			}
			if n := seen.callCount(); n != 0 {
				t.Errorf("calls = %d, want 0", n)
			}
		})
	}
}

func TestScheduledSeenWrongOrigin(t *testing.T) {
	for _, origin := range []string{"", "http://evil.example", "http://127.0.0.1:9999"} {
		t.Run(origin, func(t *testing.T) {
			seen := &fakeSeen{}
			headers := map[string]string{"Content-Type": "application/json"}
			if origin != "" {
				headers["Origin"] = origin
			}
			rec := postSeen(scheduledHandler(nil, seen), seenBody, headers)
			if rec.Code != 403 {
				t.Errorf("status = %d, want 403, body %s", rec.Code, rec.Body)
			}
			if n := seen.callCount(); n != 0 {
				t.Errorf("calls = %d, want 0", n)
			}
		})
	}
}

func TestScheduledSeenInvalidThrough(t *testing.T) {
	err := fmt.Errorf("%w: o/a reflect", runs.ErrNotAFailure)
	rec := postSeen(scheduledHandler(nil, &fakeSeen{err: err}), seenBody, okHeaders)
	if rec.Code != 422 {
		t.Errorf("status = %d, want 422, body %s", rec.Code, rec.Body)
	}
}

func TestScheduledSeenUnknownRepo(t *testing.T) {
	rec := postSeen(scheduledHandler(nil, &fakeSeen{err: ErrUnknownRepo}), seenBody, okHeaders)
	if rec.Code != 422 {
		t.Errorf("status = %d, want 422, body %s", rec.Code, rec.Body)
	}
}

func TestScheduledSeenOtherErrorIs500(t *testing.T) {
	rec := postSeen(scheduledHandler(nil, &fakeSeen{err: errors.New("database is locked")}), seenBody, okHeaders)
	if rec.Code != 500 {
		t.Errorf("status = %d, want 500, body %s", rec.Code, rec.Body)
	}
}

func TestScheduledSeenMalformedThrough(t *testing.T) {
	for _, through := range []string{"yesterday", "", "2026-11-16"} {
		t.Run(through, func(t *testing.T) {
			seen := &fakeSeen{}
			body := fmt.Sprintf(`{"repo":"o/a","schedule":"reflect","through":%q}`, through)
			rec := postSeen(scheduledHandler(nil, seen), body, okHeaders)
			if rec.Code != 422 {
				t.Errorf("status = %d, want 422, body %s", rec.Code, rec.Body)
			}
			if n := seen.callCount(); n != 0 {
				t.Errorf("calls = %d, want 0", n)
			}
		})
	}
}

func TestScheduledEndpointsOffWithoutDeps(t *testing.T) {
	d := testDeps(populated(), nil)
	d.ScheduledFailures, d.MarkScheduledSeen = nil, nil
	h := New(testSite(), d)
	if rec := getFailures(t, h); rec.Code != 404 {
		t.Errorf("GET = %d, want 404", rec.Code)
	}
	if rec := postSeen(h, seenBody, okHeaders); rec.Code != 404 && rec.Code != 405 {
		t.Errorf("POST = %d, want 404 or 405", rec.Code)
	}
}
