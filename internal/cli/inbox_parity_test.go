package cli

import (
	"context"
	"net/http"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/server"
)

// Classification: cli-output against the HTTP endpoint. This test fails when `lighthouse inbox
// --json` prints other JSON than GET /api/inbox, fed through the inbox source of serve, for the
// same forge state.

func TestInboxCLIMatchesEndpoint(t *testing.T) {
	cases := []struct {
		name string
		fake *inboxFake
	}{
		{"filled", &inboxFake{}},
		{"empty", &inboxFake{empty: true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			api := inboxEndpoint(t, c.fake)
			out, errOut, code := runInbox(inboxTestEnv(t, c.fake), "--json")
			if code != 0 {
				t.Fatalf("inbox --json = %d, stderr %q", code, errOut)
			}
			if !c.fake.empty {
				requireFilledStacks(t, api)
			}
			if cli := decodeMap(t, "CLI output", out); !reflect.DeepEqual(api, cli) {
				t.Errorf("CLI %v differs from endpoint %v", cli, api)
			}
		})
	}
}

// inboxEndpoint serves GET /api/inbox from the real handler, fed by serveInbox over f as the
// caches of serve would be, and returns the decoded body.
func inboxEndpoint(t *testing.T, f *inboxFake) map[string]any {
	t.Helper()
	repos := inboxSources(f)
	srcs, _ := prioritySources(repos)
	read := func(ctx context.Context) (overview.Overview, error) { return overview.BuildAll(ctx, repos) }
	prioRead := func(ctx context.Context) ([]priorities.Repo, error) {
		ov, err := read(ctx)
		if err != nil {
			return nil, err
		}
		return priorities.Build(ctx, srcs, ov)
	}
	h := server.New(fstest.MapFS{}, server.Deps{Inbox: serveInbox(repos, read, prioRead)})
	rec := serveRequest(h, http.MethodGet, "/api/inbox", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("endpoint status %d: %s", rec.Code, rec.Body)
	}
	return decodeMap(t, "API body", rec.Body.String())
}

// requireFilledStacks fails unless all three groups hold an item: no vacuous all-empty pass.
func requireFilledStacks(t *testing.T, api map[string]any) {
	t.Helper()
	for _, key := range []string{"needs_action", "needs_session", "empty_milestones"} {
		if list, _ := api[key].([]any); len(list) == 0 {
			t.Fatalf("endpoint %s = %v, want at least 1 item", key, api[key])
		}
	}
}
