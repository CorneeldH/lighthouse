package cli

import (
	"bytes"
	"context"
	"io"
	"testing"
	"testing/fstest"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/server"
)

// Classification: cli-output. These tests fail when writeJSON indents, escapes <, > or & again,
// or leaves out the closing newline.

func TestWriteJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := writeJSON(&buf, map[string]string{"t": "a<&>b"}); err != nil {
		t.Fatal(err)
	}
	if want := `{"t":"a<&>b"}` + "\n"; buf.String() != want {
		t.Errorf("writeJSON = %q, want %q", buf.String(), want)
	}
}

// Fails when `lighthouse priorities --json` is not byte-equal to the endpoint for a title with <, > and &.
func TestPrioritiesEscapeParity(t *testing.T) {
	env := prioritiesTestEnv(t, &prioritiesFake{})
	served, err := env.Repos(nil)
	if err != nil {
		t.Fatal(err)
	}
	d := server.Deps{
		Runs: func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error) {
			return nil, nil, nil, nil
		},
	}
	readyCache(t, &d, served.sources)
	rec := readyRequest(t, server.New(fstest.MapFS{}, d), "/api/priorities")
	out, errOut, code := runPriorities(env, prioJSONFlag)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if sameBuiltAt(out) != sameBuiltAt(rec.Body.String()) {
		t.Errorf("command %q\nendpoint %q", out, rec.Body.String())
	}
}

// Fails when `lighthouse questions --json` is not byte-equal to the endpoint for a title with <, > and &.
func TestQuestionsEscapeParity(t *testing.T) {
	const title = "A <b> & c"
	fake := overviewFakeTitled(t, questionBody, title)
	env := overviewTestEnv(t, "t")
	repos, _, err := forgeRepos(env.HostToml, "o/r", fake.URL, env.Getenv, io.Discard)
	if err != nil {
		t.Fatalf("forgeRepos: %v", err)
	}
	api := endpointBody(t, repos, "/api/questions")
	out, errOut, code := runOverview(t, env, "questions", "--repo", "o/r", "--forge-url", fake.URL, "--json")
	if code != 0 {
		t.Fatalf("questions --json = %d, stderr %q", code, errOut)
	}
	if out != api {
		t.Errorf("command %q\nendpoint %q", out, api)
	}
}
