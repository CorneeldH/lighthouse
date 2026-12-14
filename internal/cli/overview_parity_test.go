package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/server"
	"github.com/CorneeldH/lighthouse/internal/web"
)

// decodeMap decodes a JSON body into a generic map, so envelope and null-versus-[] show.
func decodeMap(t *testing.T, what, raw string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("decode %s %q: %v", what, raw, err)
	}
	return m
}

// endpointBody serves path from the real server handler, fed by repos, and returns the body.
func endpointBody(t *testing.T, repos []overview.RepoSource, path string) string {
	t.Helper()
	h := server.New(web.FS(), server.Deps{Overview: func(ctx context.Context) (overview.Overview, error) {
		return overview.BuildAll(ctx, repos)
	}})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.URL.Path = path
	req.Host = "127.0.0.1" // New refuses any other Host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, body %q", path, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// TestOverviewCLIMatchesEndpoint feeds one fake forge to the real server handler and to the
// real command and requires the same JSON, for a filled and an empty fixture.
func TestOverviewCLIMatchesEndpoint(t *testing.T) {
	cases := []struct{ name, command, path, body string }{
		{"questions filled", "questions", "/api/questions", questionBody},
		{"questions empty", "questions", "/api/questions", ""},
		{"returned filled", "returned", "/api/returned", returnedBody},
		{"returned empty", "returned", "/api/returned", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := overviewFake(t, c.body)
			env := overviewTestEnv(t, "t")
			repos, _, err := forgeRepos(env.HostToml, "o/r", fake.URL, env.Getenv, io.Discard)
			if err != nil {
				t.Fatalf("forgeRepos: %v", err)
			}
			api := decodeMap(t, "API body", endpointBody(t, repos, c.path))

			out, errOut, code := runOverview(t, env, c.command, "--repo", "o/r", "--forge-url", fake.URL, "--json")
			if code != 0 {
				t.Fatalf("%s --json = %d, stderr %q", c.command, code, errOut)
			}
			if list, _ := api[c.command].([]any); c.body != "" && len(list) != 1 {
				// A filled fixture must show its item on the endpoint side: no vacuous both-empty pass.
				t.Fatalf("endpoint %s list = %v, want exactly 1 item", c.command, api[c.command])
			}
			if cli := decodeMap(t, "CLI output", out); !reflect.DeepEqual(api, cli) {
				t.Errorf("CLI %v differs from endpoint %v", cli, api)
			}
		})
	}
}
