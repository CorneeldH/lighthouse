package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/usage"
	"github.com/CorneeldH/lighthouse/internal/version"
	"github.com/CorneeldH/lighthouse/internal/web"
)

func testSite() fs.FS {
	return fstest.MapFS{
		"index.html":    {Data: []byte("<p>placeholder</p>")},
		"assets/app.js": {Data: []byte("js")},
	}
}

// stubSource yields no issues, so both lists are empty.
type stubSource struct{ forge.Forge }

func (stubSource) OpenIssues(context.Context) ([]forge.Issue, error) { return nil, nil }

func (stubSource) Comments(context.Context, int) ([]protocol.Comment, error) { return nil, nil }

func intp(n int) *int { return &n }

// fakeReport is a fixed report: Claude measured, Codex not.
func fakeReport(context.Context) usage.Report {
	notMeasurable := usage.WindowReport{State: usage.StateNotMeasurable, Reason: "no codex"}
	return usage.Report{
		Claude: usage.SourceReport{
			Session: usage.WindowReport{State: usage.StateOK, Pct: intp(99), AgeS: intp(5)},
			Week:    usage.WindowReport{State: usage.StateStale, Pct: intp(48), AgeS: intp(1000)},
		},
		Codex: usage.CodexReport{Session: notMeasurable, Week: notMeasurable},
	}
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = path
	req.Host = "127.0.0.1" // New refuses any other Host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// routeCase is one request of TestRoutes and what its response must look like.
type routeCase struct {
	path    string
	status  []int
	contain string
	absent  string
}

// statusAllowed reports whether code is one of the wanted statuses.
func statusAllowed(code int, want []int) bool {
	for _, s := range want {
		if code == s {
			return true
		}
	}
	return false
}

// checkRoute requests tc.path and checks status, body, redirect and the escape path.
func checkRoute(t *testing.T, h http.Handler, tc routeCase) {
	t.Helper()
	rec := get(h, tc.path)
	if !statusAllowed(rec.Code, tc.status) {
		t.Fatalf("status = %d, want one of %v", rec.Code, tc.status)
	}
	body := rec.Body.String()
	if tc.contain != "" && !strings.Contains(body, tc.contain) {
		t.Errorf("body %q lacks %q", body, tc.contain)
	}
	if tc.absent != "" && strings.Contains(body, tc.absent) {
		t.Errorf("body %q contains %q", body, tc.absent)
	}
	if rec.Code == 301 || rec.Code == 307 {
		loc := rec.Header().Get("Location")
		if !strings.HasPrefix(loc, "/") || strings.Contains(loc, "..") {
			t.Errorf("Location = %q", loc)
		}
	}
	if rec.Code == 200 && tc.path == "/../../etc/passwd" && !strings.Contains(rec.Body.String(), "placeholder") {
		t.Errorf("200 without placeholder: %q", rec.Body.String())
	}
}

func TestRoutes(t *testing.T) {
	h := New(testSite(), testDeps(stubSource{}, nil))
	tests := []routeCase{
		{"/api/onbekend", []int{404}, "", "placeholder"},
		{"/", []int{200}, "placeholder", ""},
		{"/runs/42", []int{200}, "placeholder", ""},
		{"/assets/app.js", []int{200}, "js", "placeholder"},
		{"/assets/", []int{200}, "placeholder", ""},
		{"/api/usage", []int{200}, "", "placeholder"},
		{"/api/runs", []int{200}, "runs", "placeholder"},
		{"/api/docs", []int{200}, "", "placeholder"},
		{"/api/levels/repos", []int{200}, "repos", "placeholder"},
		{"/api/levels", []int{422}, "repo", "placeholder"},
		{"/api/levels/log", []int{422}, "repo", "placeholder"},
		{"/../../etc/passwd", []int{200, 301, 307, 404}, "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) { checkRoute(t, h, tc) })
	}
}

func TestHealth(t *testing.T) {
	rec := get(New(testSite(), testDeps(stubSource{}, nil)), "/api/health")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body) != 3 || body["version"] != version.String() || body["ui_commit"] != "" || body["ui_status"] != "" {
		t.Errorf("body = %v, want version=%q and empty ui_commit and ui_status", body, version.String())
	}
}

func TestHealthReportsUI(t *testing.T) {
	d := testDeps(stubSource{}, nil)
	d.UI = web.Info{Commit: "abc", Status: web.StatusStale}
	rec := get(New(testSite(), d), "/api/health")
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body["ui_commit"] != "abc" || body["ui_status"] != "stale" {
		t.Errorf("body = %v, want ui_commit=abc ui_status=stale", body)
	}
}

func TestUsage(t *testing.T) {
	rec := get(New(testSite(), testDeps(stubSource{}, nil)), "/api/usage")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]map[string]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	cs := body["claude"]["session"]
	if cs["state"] != "ok" || cs["pct"] != float64(99) {
		t.Errorf("claude.session = %v, want state ok, pct 99", cs)
	}
	cw := body["codex"]["week"]
	if cw["state"] != "not_measurable" {
		t.Errorf("codex.week.state = %v", cw["state"])
	}
	for _, k := range []string{"pct", "age_s"} {
		if v, ok := cw[k]; !ok || v != nil {
			t.Errorf("codex.week.%s = %v (present %v), want present null", k, v, ok)
		}
	}
}

func TestOpenAPI(t *testing.T) {
	h := New(testSite(), testDeps(stubSource{}, nil))
	rec := get(h, "/api/openapi.json")
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	var doc struct {
		Paths      map[string]any `json:"paths"`
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Type any   `json:"type"`
					Enum []any `json:"enum"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	window := doc.Components.Schemas["WindowReport"].Properties
	if got := fmt.Sprint(window["state"].Enum); got != "[ok stale not_measurable absent]" {
		t.Errorf("WindowReport.state enum = %s, want [ok stale not_measurable absent]", got)
	}
	for _, f := range []string{"pct", "age_s"} {
		if got := fmt.Sprint(window[f].Type); got != "[integer null]" {
			t.Errorf("WindowReport.%s type = %s, want [integer null]", f, got)
		}
	}
	for _, p := range []string{"/api/health", "/api/usage"} {
		if _, ok := doc.Paths[p]; !ok {
			t.Errorf("paths lack %s: %v", p, doc.Paths)
		}
	}
	for _, p := range []string{"/api/questions", "/api/returned", "/api/runs"} {
		if _, ok := doc.Paths[p]; !ok {
			t.Errorf("paths lack %s: %v", p, doc.Paths)
		}
	}
	if rec := get(h, "/api/openapi.yaml"); rec.Code != 200 {
		t.Errorf("openapi.yaml status = %d", rec.Code)
	}
}

func TestSPAEscapes(t *testing.T) {
	h := spa(testSite())
	for _, p := range []string{"/../../etc/passwd", "/assets/../../etc/passwd", "/assets/"} {
		rec := get(h, p)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "placeholder") {
			t.Errorf("%s: status %d body %q", p, rec.Code, rec.Body.String())
		}
	}
}

func TestUnbuiltSiteServesPlaceholder(t *testing.T) {
	h := New(web.Choose(fstest.MapFS{
		"dist/.gitkeep":          {},
		"placeholder/index.html": {Data: []byte("<p>placeholder</p>")},
	}), testDeps(stubSource{}, nil))
	for _, path := range []string{"/", "/runs/42"} {
		rec := get(h, path)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "placeholder") {
			t.Errorf("%s: status %d body %q", path, rec.Code, rec.Body.String())
		}
	}
}

func TestEmbeddedSiteHasIndex(t *testing.T) {
	if _, err := fs.ReadFile(web.FS(), "index.html"); err != nil {
		t.Fatal(err)
	}
}

// TestNodeRoutesAbsentWithoutNode: without [node], /api/node/ is a 404 like any unknown API
// path; with a node handler the request reaches it.
func TestNodeRoutesAbsentWithoutNode(t *testing.T) {
	if rec := get(New(testSite(), testDeps(stubSource{}, nil)), "/api/node/v1/info"); rec.Code != http.StatusNotFound {
		t.Fatalf("without node: status = %d, want 404", rec.Code)
	}
	d := testDeps(stubSource{}, nil)
	d.Node = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("node:" + r.URL.Path))
	})
	rec := get(New(testSite(), d), "/api/node/v1/info")
	if rec.Code != http.StatusOK || rec.Body.String() != "node:/api/node/v1/info" {
		t.Fatalf("with node: %d %q, want 200 \"node:/api/node/v1/info\"", rec.Code, rec.Body.String())
	}
}

func TestUsageResetCredits(t *testing.T) {
	cases := []struct {
		name    string
		credits *usage.ResetCredits
		want    string
	}{
		{"value", &usage.ResetCredits{Available: 2, Expires: []string{"2026-09-07T00:00:00Z"}}, `{"available":2,"expires":["2026-09-07T00:00:00Z"]}`},
		{"zero", &usage.ResetCredits{Available: 0, Expires: []string{}}, `{"available":0,"expires":[]}`},
		{"unknown", nil, `null`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := testDeps(stubSource{}, nil)
			d.Report = func(ctx context.Context) usage.Report {
				r := fakeReport(ctx)
				r.Codex.ResetCredits = c.credits
				return r
			}
			rec := get(New(testSite(), d), "/api/usage")
			var body struct {
				Codex  map[string]json.RawMessage `json:"codex"`
				Claude map[string]json.RawMessage `json:"claude"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if got := string(body.Codex["reset_credits"]); got != c.want {
				t.Errorf("reset_credits = %s, want %s", got, c.want)
			}
			if _, ok := body.Claude["reset_credits"]; ok {
				t.Error("claude has reset_credits")
			}
		})
	}
}
