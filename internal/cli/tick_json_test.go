package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// tickCase is one fixture of tick: its environment, its database and the paths its output names,
// which differ per run and are replaced by <repo0>, <repo1>, ... and <host.toml>.
type tickCase struct {
	env   tickEnv
	db    string
	paths []string
}

// tickScenarioDef is one case of tick, with its golden and whether the tick ends red.
type tickScenarioDef struct {
	name    string
	golden  string
	wantErr bool
	setup   func(t *testing.T) tickCase
}

// tickScenarios are the cases of tick.
var tickScenarios = []tickScenarioDef{
	{name: "started", golden: "tick_started.json", setup: func(t *testing.T) tickCase {
		path := repoDir(t, completeRepo)
		env, db := tickFixture(t, path)
		startable(t, &env)
		return tickCase{env, db, []string{path}}
	}},
	{name: "transient", golden: "tick_transient.json", setup: func(t *testing.T) tickCase {
		path := repoDir(t, completeRepo)
		env, db := tickFixture(t, path)
		srv := fakeForge(t, &env)
		srv.Fail = map[string]int{"GET " + boardItemsPath: 502}
		return tickCase{env, db, []string{path}}
	}},
	{name: "skipped", golden: "tick_skipped.json", wantErr: true, setup: func(t *testing.T) tickCase {
		missing, path := repoDir(t, ""), repoDir(t, completeRepo)
		env, db := tickFixture(t, missing, path)
		srv := fakeForge(t, &env)
		srv.Fail = map[string]int{"GET " + boardItemsPath: 502}
		return tickCase{env, db, []string{missing, path}}
	}},
	{name: "busy", golden: "tick_busy.json", setup: func(t *testing.T) tickCase {
		env, db := tickFixture(t)
		holdTickLock(t, env)
		return tickCase{env: env, db: db}
	}},
	{name: "no repos", golden: "tick_no_repos.json", setup: func(t *testing.T) tickCase {
		env, db := tickFixture(t)
		return tickCase{env: env, db: db}
	}},
	{name: "failed", golden: "tick_failed.json", wantErr: true, setup: func(t *testing.T) tickCase {
		path := repoDir(t, completeRepo)
		env, db := tickFixture(t, path)
		srv, _ := startable(t, &env)
		srv.Fail = map[string]int{"POST /repos/o/r/issues/7/comments": 500}
		return tickCase{env, db, []string{path}}
	}},
}

// holdTickLock takes tick.lock of env for the rest of the test.
func holdTickLock(t *testing.T, env tickEnv) {
	t.Helper()
	dir := filepath.Join(env.Getenv("XDG_RUNTIME_DIR"), "lighthouse")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	held, err := flock.TryLock(filepath.Join(dir, "tick.lock"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })
}

// jsonPathPairs returns the replacer pairs for path: the raw form and the form inside a JSON
// string, which differ when the path holds a backslash (the CI TMPDIR does).
func jsonPathPairs(path, with string) []string {
	esc, _ := json.Marshal(path)
	return []string{path, with, strings.Trim(string(esc), `"`), with}
}

// tickScenario runs scenario i once, with or without --json, and returns its output with the
// paths and the forge port replaced.
func tickScenario(t *testing.T, i int, asJSON bool) runOutcome {
	t.Helper()
	c := tickScenarios[i].setup(t)
	var out, errOut bytes.Buffer
	err := tickWith(context.Background(), c.env, c.db, &out, &errOut, asJSON)
	pairs := jsonPathPairs(c.env.HostToml, "<host.toml>")
	for n, p := range c.paths {
		pairs = append(pairs, jsonPathPairs(p, fmt.Sprintf("<repo%d>", n))...)
	}
	clean := func(s string) string {
		return testHost.ReplaceAllString(strings.NewReplacer(pairs...).Replace(s), "http://forge")
	}
	return runOutcome{clean(out.String()), clean(errOut.String()), err}
}

// Red when `tick --json` stops writing the document of a case, writes none for a busy lock or a
// failed action, or changes its bytes.
func TestTickJSON_Golden(t *testing.T) {
	for i, sc := range tickScenarios {
		t.Run(sc.name, func(t *testing.T) {
			got := tickScenario(t, i, true)
			if errors.Is(got.err, errSilent) != sc.wantErr || (got.err != nil && !sc.wantErr) {
				t.Fatalf("err = %v, want failure %v\n%s", got.err, sc.wantErr, got.errOut)
			}
			compareGolden(t, sc.golden, got.out)
		})
	}
}

// Red when the document of a tick without repos encodes its repos as null instead of [].
func TestTickJSONNoReposIsEmptyList(t *testing.T) {
	i := slices.IndexFunc(tickScenarios, func(s tickScenarioDef) bool { return s.name == "no repos" })
	if got := tickScenario(t, i, true).out; !strings.Contains(got, `"repos":[]`) {
		t.Errorf("doc = %q, want \"repos\":[]", got)
	}
}

// Red when `--json` changes the stderr or the error of tick, or tick writes to stdout without
// the flag.
func TestTickTextUnchanged(t *testing.T) {
	for i, sc := range tickScenarios {
		t.Run(sc.name, func(t *testing.T) {
			checkSameRun(t, tickScenario(t, i, false), tickScenario(t, i, true), sc.wantErr, true)
		})
	}
}

// Red when tick loses its --json flag.
func TestTickHasJSONFlag(t *testing.T) {
	if newTickCommand().Flags().Lookup("json") == nil {
		t.Error("tick has no --json flag")
	}
}

// tickDocPath is the path of the repo in TestNewTickRepoDoc.
const tickDocPath = "/p"

// Red when newTickRepoDoc mixes up the states of a repo or loses the reason of a skip.
func TestNewTickRepoDoc(t *testing.T) {
	l := repoconfig.Loaded{Path: tickDocPath, Repo: repoconfig.Repo{Slug: runSlug}}
	for _, tc := range []struct {
		gathered bool
		err      error
		want     tickRepoDoc
	}{
		{false, nil, tickRepoDoc{Repo: runSlug, Path: tickDocPath, State: tickRepoChecked}},
		{true, nil, tickRepoDoc{Repo: runSlug, Path: tickDocPath, State: tickRepoGathered}},
		{true, errors.New("a\nb"), tickRepoDoc{Repo: runSlug, Path: tickDocPath, State: tickRepoSkipped, Reason: "a; b"}},
	} {
		if got := newTickRepoDoc(l, tc.gathered, tc.err); got != tc.want {
			t.Errorf("newTickRepoDoc(%v, %v) = %+v, want %+v", tc.gathered, tc.err, got, tc.want)
		}
	}
}
