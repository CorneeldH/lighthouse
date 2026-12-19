package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
)

// Red when `state show --json` changes its bytes or stops printing the document.
func TestStateShowJSON_Golden(t *testing.T) {
	stateToml(t, stateLabels, true)
	srv := stateServer(t, nil, "opt-todo", "To do")
	srv.BlockedBy[7] = []map[string]any{{"number": 5, "state": "open", "repository_url": srv.URL() + "/repos/Owner/repo"}}
	code, out, errOut := runState(t, srv, nil, "show", "--json", "7")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	golden := filepath.Join("testdata", "golden", "state_show.json")
	if *update {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run with -update)", err)
	}
	if out != string(want) {
		t.Errorf("output differs from %s (run with -update and review):\n%s", golden, out)
	}
}

const (
	stateShowCmd = "show"
	stateJSONArg = "--json"
	stateNr      = "7"
)

// runStateShow runs `state` with args against srv, with or without a token.
func runStateShow(srv *forgetest.Server, noToken bool, args ...string) (int, string, string) {
	o := newForgeOpener(func(string) string { return "" }, srv.URL())
	if !noToken {
		o.tokenFallback = func(context.Context, string, string) string { return "gh-token" }
	}
	cmd := newStateCommandWith(o, func(context.Context, string, int) (string, error) { return "", nil })
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(args)
	code := execute(cmd, &errOut)
	return code, out.String(), errOut.String()
}

// Red when `--json` changes the stderr or the exit code of `state show`: an error line stays text
// on stdout with its exit code, whether or not the flag is set.
func TestStateShowJSONKeepsErrorsAndExit(t *testing.T) {
	for _, tc := range []struct {
		name     string
		nr       string
		fail     map[string]int
		noToken  bool
		wantCode int
	}{
		{name: "success", nr: stateNr, wantCode: 0},
		{name: "usage error", nr: "x", wantCode: 1},
		{name: "forge error", nr: stateNr, fail: map[string]int{"GET /repos/Owner/repo/issues/7": 500}, wantCode: 1},
		{name: "missing token", nr: stateNr, noToken: true, wantCode: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stateToml(t, stateLabels, true)
			t.Setenv("GH_TOKEN", "")
			t.Setenv("GITHUB_TOKEN", "")
			srv := stateServer(t, nil, "opt-todo", "To do")
			srv.Fail = tc.fail
			plainCode, plainOut, plainErr := runStateShow(srv, tc.noToken, stateShowCmd, tc.nr)
			jsonCode, jsonOut, jsonErr := runStateShow(srv, tc.noToken, stateShowCmd, stateJSONArg, tc.nr)
			if plainCode != tc.wantCode || jsonCode != tc.wantCode {
				t.Errorf("exit = %d without and %d with --json; want %d for both", plainCode, jsonCode, tc.wantCode)
			}
			if plainErr != jsonErr {
				t.Errorf("stderr differs: %q without, %q with --json", plainErr, jsonErr)
			}
			if same := plainOut == jsonOut; same != (tc.wantCode != 0) {
				t.Errorf("stdout %q without, %q with --json; want them equal only for an error", plainOut, jsonOut)
			}
		})
	}
}
