package cli

import (
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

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
		{"contradiction", &inboxFake{contradict: true}},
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
			requireBlockedCounts(t, api, c.fake)
			if c.fake.contradict {
				requireFindings(t, api)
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
	h := server.New(fstest.MapFS{}, d)
	rec := readyRequest(t, h, "/api/inbox")
	for deadline := time.Now().Add(5 * time.Second); strings.Contains(rec.Body.String(), "nog niet gelezen"); {
		if time.Now().After(deadline) {
			t.Fatalf("contradictions not built after 5s: %s", rec.Body)
		}
		time.Sleep(10 * time.Millisecond)
		rec = readyRequest(t, h, "/api/inbox")
	}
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

// requireFindings fails unless the endpoint shows the finding: no vacuous empty-stack pass.
func requireFindings(t *testing.T, api map[string]any) {
	t.Helper()
	if list, _ := api["contradictions"].([]any); len(list) != 1 {
		t.Fatalf("endpoint contradictions = %v, want 1 finding", api["contradictions"])
	}
}

// requireBlockedCounts fails unless the endpoint carries the blockade counts the CLI also prints:
// the filled forge hides one needs_session issue, the empty one hides nothing.
func requireBlockedCounts(t *testing.T, api map[string]any, f *inboxFake) {
	t.Helper()
	want := map[string]float64{"needs_action_blocked": 0, "needs_session_blocked": 1}
	if f.empty {
		want["needs_session_blocked"] = 0
	}
	for key, n := range want {
		if got, ok := api[key].(float64); !ok || got != n {
			t.Errorf("endpoint %s = %v, want %v", key, api[key], n)
		}
	}
}
