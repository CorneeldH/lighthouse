package agentsview

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func serveJSON(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// recorder keeps the queries of the requests a test server saw.
type recorder struct {
	mu      sync.Mutex
	queries []url.Values
}

func (r *recorder) add(q url.Values) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.queries = append(r.queries, q)
}

func sessionsServer(t *testing.T, rec *recorder) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r.URL.Query())
		if r.URL.Path != "/api/v1/sessions" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Query().Get("cursor") == "opaque-cursor-1" {
			serveJSON(w, fixture(t, "sessions_page2.json"))
			return
		}
		serveJSON(w, fixture(t, "sessions_page1.json"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestSessionsPaginates(t *testing.T) {
	srv := sessionsServer(t, &recorder{})
	got, err := Client{BaseURL: srv.URL}.Sessions(context.Background(), []string{"codex"}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	assertSessionIDs(t, got)
	assertFirstSession(t, got[0])
	if got[1].ParentID != got[0].ID {
		t.Fatalf("parent = %q", got[1].ParentID)
	}
}

func assertSessionIDs(t *testing.T, got []Session) {
	t.Helper()
	want := []string{"0197aaaa-0000-7000-8000-000000000001", "0197aaaa-0000-7000-8000-000000000002"}
	if len(got) != len(want) {
		t.Fatalf("sessions = %+v", got)
	}
	for i, w := range want {
		if got[i].SourceSessionID != w {
			t.Fatalf("session %d = %q, want %q", i, got[i].SourceSessionID, w)
		}
	}
}

func assertFirstSession(t *testing.T, s Session) {
	t.Helper()
	want := Session{
		ID: "codex:0197aaaa-0000-7000-8000-000000000001", SourceSessionID: "0197aaaa-0000-7000-8000-000000000001",
		Agent: "codex", SourceVersion: "0.50.0", GitBranch: "issue-1-example", Cwd: "/work/example",
		StartedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		EndedAt:   time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC),
	}
	if s != want {
		t.Fatalf("session = %+v, want %+v", s, want)
	}
}

func TestSessionsRequestsHiddenKinds(t *testing.T) {
	rec := &recorder{}
	srv := sessionsServer(t, rec)
	since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if _, err := (Client{BaseURL: srv.URL}).Sessions(context.Background(), []string{"codex"}, since); err != nil {
		t.Fatal(err)
	}
	q := rec.queries[0]
	for _, k := range []string{"include_one_shot", "include_automated", "include_children", "flat"} {
		if q.Get(k) != "true" {
			t.Errorf("%s = %q, want true", k, q.Get(k))
		}
	}
	if q.Get("agent") != "codex" || q.Get("active_since") != "2026-12-01T00:00:00Z" {
		t.Errorf("query = %v", q)
	}
}

func TestSessionsNoSinceOmitsFilter(t *testing.T) {
	rec := &recorder{}
	srv := sessionsServer(t, rec)
	if _, err := (Client{BaseURL: srv.URL}).Sessions(context.Background(), []string{"codex"}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if rec.queries[0].Has("active_since") {
		t.Errorf("active_since sent for a zero since: %v", rec.queries[0])
	}
}

func TestSessionsFiltersAgents(t *testing.T) {
	srv := sessionsServer(t, &recorder{})
	got, err := Client{BaseURL: srv.URL}.Sessions(context.Background(), []string{"codex", "opencode"}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range got {
		if s.Agent == "claude" {
			t.Fatalf("claude session leaked: %+v", s)
		}
	}
	if len(got) != 2 {
		t.Fatalf("got %d sessions, want 2 (deduplicated across agents)", len(got))
	}
}

func TestSessionsServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	_, err := Client{BaseURL: srv.URL}.Sessions(context.Background(), []string{"codex"}, time.Time{})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
}

func TestMessagesPaginates(t *testing.T) {
	rec := &recorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.add(r.URL.Query())
		if r.URL.Path != "/api/v1/sessions/codex:0197aaaa-0000-7000-8000-000000000001/messages" {
			http.NotFound(w, r)
			return
		}
		switch r.URL.Query().Get("from") {
		case "0":
			serveJSON(w, fixture(t, "messages_page1.json"))
		case "2":
			serveJSON(w, fixture(t, "messages_page2.json"))
		default:
			serveJSON(w, []byte(`{"messages":[],"count":0}`))
		}
	}))
	defer srv.Close()
	got, err := Client{BaseURL: srv.URL}.Messages(context.Background(), "codex:0197aaaa-0000-7000-8000-000000000001")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("messages = %d, want 3", len(got))
	}
	want := Message{
		ID: 102, Ordinal: 1, Role: "assistant", Model: "gpt-5", ReasoningEffort: "high",
		Timestamp:   time.Date(2026, 12, 1, 10, 0, 5, 0, time.UTC),
		InputTokens: 1000, OutputTokens: 40, CacheReadTokens: 800,
	}
	assertMessage(t, got[1], want)
	assertSidechain(t, got[2])
}

func assertSidechain(t *testing.T, m Message) {
	t.Helper()
	if !m.IsSidechain || m.CacheCreationTokens != 5 || m.ID != 103 {
		t.Fatalf("sidechain message = %+v", m)
	}
	if string(m.ToolCalls[0].InputJSON) != `{"path":"a.go"}` {
		t.Fatalf("input_json = %s", m.ToolCalls[0].InputJSON)
	}
}

func assertMessage(t *testing.T, got, want Message) {
	t.Helper()
	if len(got.ToolCalls) > 0 && got.ToolCalls[0].SkillName != "example:skill" {
		t.Fatalf("tool calls = %+v", got.ToolCalls)
	}
	got.ToolCalls = nil
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("message = %+v, want %+v", got, want)
	}
}

func pingServer(t *testing.T, ping, version func(http.ResponseWriter)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case ProbePath:
			ping(w)
		case VersionPath:
			version(w)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func okPing(t *testing.T) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { serveJSON(w, fixture(t, "ping.json")) }
}

func TestPingOK(t *testing.T) {
	srv := pingServer(t, okPing(t), func(w http.ResponseWriter) { serveJSON(w, fixture(t, "version.json")) })
	if st, err := (Client{BaseURL: srv.URL}).Ping(context.Background()); err != nil || st != StateOK {
		t.Fatalf("Ping = %v, %v", st, err)
	}
}

func TestPingAuthRequired(t *testing.T) {
	srv := pingServer(t, func(w http.ResponseWriter) {
		http.Error(w, string(fixture(t, "unauthorized.txt")), http.StatusUnauthorized)
	}, nil)
	if st, _ := (Client{BaseURL: srv.URL}).Ping(context.Background()); st != StateAuthRequired {
		t.Fatalf("Ping = %v, want StateAuthRequired", st)
	}
}

func TestPingTooOld(t *testing.T) {
	srv := pingServer(t, okPing(t), func(w http.ResponseWriter) { serveJSON(w, fixture(t, "version_old.json")) })
	if st, _ := (Client{BaseURL: srv.URL}).Ping(context.Background()); st != StateTooOld {
		t.Fatalf("Ping = %v, want StateTooOld", st)
	}
}

func TestPingUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	if st, err := (Client{BaseURL: srv.URL}).Ping(context.Background()); st != StateUnreachable || err == nil {
		t.Fatalf("Ping = %v, %v", st, err)
	}
}

func TestUnknownFieldsIgnored(t *testing.T) {
	// sessions_page1.json and version.json carry fields the client does not model.
	srv := sessionsServer(t, &recorder{})
	if _, err := (Client{BaseURL: srv.URL}).Sessions(context.Background(), []string{"codex"}, time.Time{}); err != nil {
		t.Fatalf("unknown fields: %v", err)
	}
}
