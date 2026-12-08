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

	"github.com/CorneeldH/lighthouse/internal/brakefaults"
)

// Classification: cli-output (status and body of the brake endpoints). These tests fail when a
// fault loses a field, an empty list becomes null, the seen POST skips the 415/403 or id guards,
// passes the wrong id, or maps a refused mark to anything but 422.

type fakeBrakeMark struct {
	mu    sync.Mutex
	calls []int64
	list  []brakefaults.Fault
	err   error
}

func (f *fakeBrakeMark) mark(_ context.Context, id int64) ([]brakefaults.Fault, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, id)
	return f.list, f.err
}

func (f *fakeBrakeMark) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

var oneBrakeFault = []brakefaults.Fault{{ID: 3, Brake: "markers", Node: "n1", NodeName: "mini", Reason: "markers not readable: boom",
	StartedAt: "2026-12-08T08:00:00Z", CheckedAt: "2026-12-08T10:00:00Z", EndedAt: "2026-12-08T10:30:00Z", Stale: false}}

const oneBrakeFaultJSON = `{"faults":[{"id":3,"brake":"markers","node":"n1","node_name":"mini","reason":"markers not readable: boom","started_at":"2026-12-08T08:00:00Z","checked_at":"2026-12-08T10:00:00Z","ended_at":"2026-12-08T10:30:00Z","stale":false}]}`

func brakeHandler(list []brakefaults.Fault, mark *fakeBrakeMark) http.Handler {
	d := testDeps(populated(), nil)
	d.BrakeFaults = func(context.Context) ([]brakefaults.Fault, error) { return list, nil }
	d.MarkBrakeFault = mark.mark
	return New(testSite(), d)
}

func getBrake(h http.Handler) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/brake/faults", nil)
	req.Host = rankHost
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func postBrakeSeen(h http.Handler, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/brake/seen", strings.NewReader(body))
	req.Host = rankHost
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestBrakeFaultsGet(t *testing.T) {
	rec := getBrake(brakeHandler(oneBrakeFault, &fakeBrakeMark{}))
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != oneBrakeFaultJSON {
		t.Errorf("got %d %s, want 200 %s", rec.Code, got, oneBrakeFaultJSON)
	}
	rec = getBrake(brakeHandler(nil, &fakeBrakeMark{}))
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != `{"faults":[]}` {
		t.Errorf("empty: got %d %s, want 200 {\"faults\":[]}", rec.Code, got)
	}
}

func TestBrakeFaultsGetError(t *testing.T) {
	d := testDeps(populated(), nil)
	d.BrakeFaults = func(context.Context) ([]brakefaults.Fault, error) { return nil, errors.New("disk gone") }
	d.MarkBrakeFault = (&fakeBrakeMark{}).mark
	rec := getBrake(New(testSite(), d))
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "disk gone") {
		t.Errorf("got %d %s, want 500 naming the error", rec.Code, rec.Body)
	}
}

func TestBrakeSeenOK(t *testing.T) {
	mark := &fakeBrakeMark{list: oneBrakeFault}
	rec := postBrakeSeen(brakeHandler(nil, mark), `{"id":7}`, okHeaders)
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != oneBrakeFaultJSON {
		t.Errorf("got %d %s, want 200 %s", rec.Code, got, oneBrakeFaultJSON)
	}
	if len(mark.calls) != 1 || mark.calls[0] != 7 {
		t.Errorf("calls = %v, want [7]", mark.calls)
	}
	rec = postBrakeSeen(brakeHandler(nil, &fakeBrakeMark{}), `{"id":7}`, okHeaders)
	if got := strings.TrimSpace(rec.Body.String()); got != `{"faults":[]}` {
		t.Errorf("empty = %s, want {\"faults\":[]}", got)
	}
}

func TestBrakeSeenRefusals(t *testing.T) {
	notJSON := map[string]string{"Origin": "http://" + rankHost, "Content-Type": "text/plain"}
	evil := map[string]string{"Origin": "http://evil.example", "Content-Type": "application/json"}
	tests := []struct {
		name    string
		body    string
		headers map[string]string
		err     error
		want    int
		called  bool
	}{
		{"not json", `{"id":1}`, notJSON, nil, 415, false},
		{"foreign origin", `{"id":1}`, evil, nil, 403, false},
		{"missing id", `{}`, okHeaders, nil, 422, false},
		{"id zero", `{"id":0}`, okHeaders, nil, 422, false},
		{"still open", `{"id":1}`, okHeaders, fmt.Errorf("%w: 1", brakefaults.ErrStillOpen), 422, true},
		{"unknown", `{"id":1}`, okHeaders, fmt.Errorf("%w: 1", brakefaults.ErrUnknown), 422, true},
		{"other error", `{"id":1}`, okHeaders, errors.New("database is locked"), 500, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mark := &fakeBrakeMark{err: tt.err}
			rec := postBrakeSeen(brakeHandler(nil, mark), tt.body, tt.headers)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d, body %s", rec.Code, tt.want, rec.Body)
			}
			if got := mark.callCount() > 0; got != tt.called {
				t.Errorf("mark called = %v, want %v", got, tt.called)
			}
		})
	}
}

func TestBrakeEndpointsAbsentWithoutDeps(t *testing.T) {
	d := testDeps(populated(), nil)
	d.BrakeFaults, d.MarkBrakeFault = nil, nil
	h := New(testSite(), d)
	if rec := getBrake(h); rec.Code != 404 {
		t.Errorf("GET status = %d, want 404", rec.Code)
	}
	if rec := postBrakeSeen(h, `{"id":1}`, okHeaders); rec.Code != 404 && rec.Code != 405 {
		t.Errorf("POST status = %d, want 404 or 405", rec.Code)
	}
}
