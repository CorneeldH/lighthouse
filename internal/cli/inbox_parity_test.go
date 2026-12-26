package cli

import (
	"reflect"
	"testing"
	"testing/fstest"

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
			cli := decodeMap(t, "CLI output", sameBuiltAt(out))
			if !reflect.DeepEqual(api, cli) {
				t.Errorf("CLI %v differs from endpoint %v", cli, api)
			}
		})
	}
}

// inboxEndpoint serves GET /api/inbox from the real handler over a RepoCache of f that finished
// its first builds, as serve would, and returns the decoded body with sameBuiltAt.
func inboxEndpoint(t *testing.T, f *inboxFake) map[string]any {
	t.Helper()
	var d server.Deps
	readyCache(t, &d, inboxSources(f))
	rec := readyRequest(t, server.New(fstest.MapFS{}, d), "/api/inbox")
	return decodeMap(t, "API body", sameBuiltAt(rec.Body.String()))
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
