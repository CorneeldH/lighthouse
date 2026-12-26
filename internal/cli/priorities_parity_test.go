package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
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

// builtAtPattern is the built_at of a source in a compact body: the CLI has the time of its
// read, serve the start of its build, so a parity test gives both sides one value.
var builtAtPattern = regexp.MustCompile(`"built_at":"[^"]*"`)

// sameBuiltAt is body with every built_at set to one value; the rest of sources stays.
func sameBuiltAt(body string) string { return builtAtPattern.ReplaceAllString(body, `"built_at":"T"`) }

// readyCache sets on d a running RepoCache over repos, stopped at the end of the test.
func readyCache(t *testing.T, d *server.Deps, repos []overview.RepoSource) {
	t.Helper()
	c := server.NewRepoCache(repos, nil, server.RepoCacheOptions{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); c.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	d.Cache = c
}

// readyRequest sends GET path to h until every source in the body is ready: the cache then
// finished its first builds. It fails after 5 s.
func readyRequest(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		rec := serveRequest(h, http.MethodGet, path, "")
		var body struct {
			Sources []priorities.SourceStatus `json:"sources"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		ready := rec.Code == http.StatusOK && len(body.Sources) > 0
		for _, s := range body.Sources {
			ready = ready && s.State == priorities.StateReady
		}
		if ready {
			return rec
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s not ready after 5s: %d %s", path, rec.Code, rec.Body)
		}
	}
}

func TestPrioritiesCommandMatchesEndpoint(t *testing.T) {
	env := prioritiesTestEnv(t, &prioritiesFake{})
	served, err := env.Repos(nil)
	if err != nil {
		t.Fatal(err)
	}
	path, _ := env.DBPath()
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	d := server.Deps{
		Runs: func(ctx context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error) {
			return dispatch.LoadView(ctx, st.DB, served.slugs)
		},
	}
	readyCache(t, &d, served.sources)
	rec := readyRequest(t, server.New(fstest.MapFS{}, d), "/api/priorities")
	// The command takes the database lock itself, so release it first.
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	out, errOut, code := runPriorities(env, prioJSONFlag)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	got, want := sameBuiltAt(mustCompactJSON(t, out)), sameBuiltAt(mustCompactJSON(t, rec.Body.String()))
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
		Runs: func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error) {
			return nil, nil, nil, nil
		},
		PriorityForges: map[string]forge.Forge{prioSlug: viaEndpoint},
		Cache:          server.NewRepoCache(nil, nil, server.RepoCacheOptions{}),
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
