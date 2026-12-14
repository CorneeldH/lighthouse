package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/server"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// Classification: cli-output against the HTTP endpoint. These tests fail when `lighthouse
// priorities` or `priorities set-rank --json` prints other JSON than the endpoint for the same
// forge state.

const parityHost = "127.0.0.1:8127"

// mustCompactJSON removes the insignificant whitespace of s, so a pretty-printed body equals a compact one.
func mustCompactJSON(t *testing.T, s string) string {
	t.Helper()
	var b bytes.Buffer
	if err := json.Compact(&b, []byte(s)); err != nil {
		t.Fatalf("%q is no JSON: %v", s, err)
	}
	return b.String()
}

// serveRequest sends one request with Host parityHost and an Origin that matches it.
func serveRequest(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = parityHost
	req.Header.Set("Origin", "http://"+parityHost)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPrioritiesCommandMatchesEndpoint(t *testing.T) {
	env := prioritiesTestEnv(t, &prioritiesFake{})
	repos, slugs, err := env.Repos(nil)
	if err != nil {
		t.Fatal(err)
	}
	path, _ := env.DBPath()
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	h := server.New(fstest.MapFS{}, server.Deps{
		Priorities: func(ctx context.Context) ([]priorities.Repo, error) { return buildPriorities(ctx, repos) },
		Runs: func(ctx context.Context) ([]dispatch.RunView, []dispatch.DeferredView, error) {
			return dispatch.LoadView(ctx, st.DB, slugs)
		},
	})
	rec := serveRequest(h, http.MethodGet, "/api/priorities", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("endpoint status %d: %s", rec.Code, rec.Body)
	}
	// The command takes the database lock itself, so release it first.
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := runPriorities(env, prioJSONFlag)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	got, want := mustCompactJSON(t, out), mustCompactJSON(t, rec.Body.String())
	if got != want {
		t.Errorf("command %s\nendpoint %s", got, want)
	}
	if !strings.Contains(want, prioRunsKey) || !strings.Contains(want, prioTitle) {
		t.Errorf("body %s lacks %s or %q", want, prioRunsKey, prioTitle)
	}
}

func TestSetRankCommandMatchesEndpoint(t *testing.T) {
	viaEndpoint := &rankFake{desc: map[int]string{3: rankDescOne}}
	viaCommand := &rankFake{desc: map[int]string{3: rankDescOne}}
	h := server.New(fstest.MapFS{}, server.Deps{
		Priorities:      func(context.Context) ([]priorities.Repo, error) { return nil, nil },
		Runs:            func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, error) { return nil, nil, nil },
		PriorityForges:  map[string]forge.Forge{prioSlug: viaEndpoint},
		PatchPriorities: func(func([]priorities.Repo) []priorities.Repo) bool { return true },
	})
	rec := serveRequest(h, http.MethodPost, "/api/priorities/milestone-ranks",
		`{"repo":"o/r","changes":[{"number":3,"from":1,"to":2}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("endpoint status %d: %s", rec.Code, rec.Body)
	}
	out, errOut, code := runPriorities(prioritiesTestEnv(t, viaCommand), rankCmd, rankRepoFlag, prioSlug, rankArgOK, prioJSONFlag)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if got, want := mustCompactJSON(t, out), mustCompactJSON(t, rec.Body.String()); got != want {
		t.Errorf("command %s\nendpoint %s", got, want)
	}
	if viaEndpoint.desc[3] != rankDescTwo || viaCommand.desc[3] != rankDescTwo {
		t.Errorf("descriptions: endpoint %q, command %q, want both %q", viaEndpoint.desc[3], viaCommand.desc[3], rankDescTwo)
	}
}
