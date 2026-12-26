package cli

import (
	"bytes"
	"context"
	"io"
	"testing"
	"testing/fstest"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/checkjson"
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

// Fails when writeCheckJSON escapes <, > or &, writes more than one line, or writes to anything but
// the command's stdout; and when addCheckJSONFlag changes the flag name or help text.
func TestWriteCheckJSON(t *testing.T) {
	cmd := &cobra.Command{Use: "x"}
	var asJSON bool
	addCheckJSONFlag(cmd, &asJSON)
	f := cmd.Flags().Lookup("json")
	if f == nil || f.Usage != "Print the findings as JSON (one shared shape)" {
		t.Fatalf("json flag = %+v", f)
	}
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	env := checkjson.New([]checkjson.Finding{{Key: "k", Path: "a.go", Line: 3, Message: "a<&>b"}}, nil)
	if err := writeCheckJSON(cmd, env); err != nil {
		t.Fatal(err)
	}
	want := `{"status":"findings","findings":[{"key":"k","path":"a.go","line":3,"message":"a<&>b"}]}` + "\n"
	if buf.String() != want {
		t.Errorf("writeCheckJSON = %q, want %q", buf.String(), want)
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
