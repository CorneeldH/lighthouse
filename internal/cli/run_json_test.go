package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
)

const (
	runTargetSeven = "o/r#7"
	runSlug        = "o/r"
	runNight       = "night"
)

// Red when newRunDoc decides an outcome in another order than runResult prints it, or loses the
// deferrals, the pause or the error.
func TestNewRunDoc(t *testing.T) {
	until := time.Date(2026, 12, 19, 22, 0, 0, 0, time.UTC)
	deferral := dispatch.Action{Kind: dispatch.KindDefer, Repo: runSlug, Issue: 7, Reason: runNight}
	deferred := dispatch.Result{Deferred: []string{"o/r#7: night"}, DeferredActions: []dispatch.Action{deferral}}
	for _, tc := range []struct {
		name      string
		res       dispatch.Result
		pause     time.Time
		pusher    bool
		want      string
		wantDefer int
		wantErr   bool
	}{
		{name: "started", res: dispatch.Result{Started: 1}, want: runStarted},
		{name: "started beats failed", res: dispatch.Result{Started: 1, Failed: map[string]error{runSlug: errors.New("x")}}, want: runStarted, wantErr: true},
		{name: "not accepted", res: dispatch.Result{NotAccepted: []string{runTargetSeven}}, want: runNotAccepted},
		{name: "pusher", res: dispatch.Result{}, pusher: true, want: runPusherNext},
		{name: "pusher beats pause", res: dispatch.Result{}, pusher: true, pause: until, want: runPusherNext},
		{name: "paused", res: dispatch.Result{}, pause: until, want: runPaused},
		{name: "deferred", res: deferred, pusher: true, pause: until, want: runDeferred, wantDefer: 1},
		{name: "failed", res: dispatch.Result{Failed: map[string]error{runSlug: errors.New("boom\nline")}}, want: runFailed, wantErr: true},
		{name: "nothing", res: dispatch.Result{}, want: runNothingStart},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkRunDoc(t, newRunDoc(tc.res, runSlug, 7, tc.pause, tc.pusher), tc.want, tc.wantDefer, tc.wantErr)
		})
	}
}

// checkRunDoc asserts the outcome, the number of deferrals (a list, never nil), the pause (set
// only for paused) and the one-line error of doc.
func checkRunDoc(t *testing.T, doc runDoc, want string, wantDefer int, wantErr bool) {
	t.Helper()
	if doc.Outcome != want {
		t.Errorf("outcome = %q, want %q", doc.Outcome, want)
	}
	if doc.Deferred == nil || len(doc.Deferred) != wantDefer {
		t.Errorf("deferred = %#v, want %d entries and not nil", doc.Deferred, wantDefer)
	}
	if doc.PausedUntil.IsZero() == (want == runPaused) {
		t.Errorf("paused_until = %v, set only for paused", doc.PausedUntil)
	}
	if (doc.Error != "") != wantErr || strings.Contains(doc.Error, "\n") {
		t.Errorf("error = %q, want one line and set only when an action failed", doc.Error)
	}
}

// compareGolden compares got with testdata/golden/name, which -update rewrites.
func compareGolden(t *testing.T, name, got string) {
	t.Helper()
	golden := filepath.Join("testdata", "golden", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run with -update)", err)
	}
	if got != string(want) {
		t.Errorf("output differs from %s (run with -update and review):\n%s", golden, got)
	}
}

// runScenarios are the cases of run, each with its fixture; a case may fail the start.
var runScenarios = []struct {
	name    string
	golden  string
	target  string
	wantErr bool
	setup   func(t *testing.T, env *tickEnv)
}{
	{name: "started", golden: "run_started.json", target: runTargetSeven, setup: func(t *testing.T, env *tickEnv) {
		startable(t, env)
	}},
	{name: "deferred", golden: "run_deferred.json", target: runTargetSeven, setup: func(t *testing.T, env *tickEnv) {
		srv, _ := startable(t, env)
		srv.Comments = map[int][]map[string]any{7: {handoffComment("/superpowers:subagent-driven-development /work/issue-7-issue/plans/plan.md", runNight)}}
	}},
	{name: "failed", golden: "run_failed.json", target: runTargetSeven, wantErr: true, setup: func(t *testing.T, env *tickEnv) {
		srv, _ := startable(t, env)
		srv.Fail = map[string]int{"POST /repos/o/r/issues/7/comments": 500}
	}},
	{name: "usage error", target: "o/r#x", wantErr: true, setup: func(t *testing.T, env *tickEnv) {
		startable(t, env)
	}},
}

// testHost matches the port of the fake forge, which differs per run.
var testHost = regexp.MustCompile(`http://127\.0\.0\.1:[0-9]+`)

type runOutcome struct {
	out, errOut string
	err         error
}

func runScenario(t *testing.T, i int, asJSON bool) runOutcome {
	t.Helper()
	sc := runScenarios[i]
	env, db := tickFixture(t, repoDir(t, completeRepo))
	sc.setup(t, &env)
	var out, errOut bytes.Buffer
	err := runIssue(context.Background(), env, sc.target, db, &out, &errOut, asJSON)
	return runOutcome{testHost.ReplaceAllString(out.String(), "http://forge"), testHost.ReplaceAllString(errOut.String(), "http://forge"), err}
}

// Red when `run --json` stops writing the document of an outcome, writes none for a failed
// action, or changes its bytes.
func TestRunJSON_Golden(t *testing.T) {
	for i, sc := range runScenarios {
		if sc.golden == "" {
			continue
		}
		t.Run(sc.name, func(t *testing.T) {
			got := runScenario(t, i, true)
			if errors.Is(got.err, errSilent) != sc.wantErr {
				t.Fatalf("err = %v, want failure %v", got.err, sc.wantErr)
			}
			compareGolden(t, sc.golden, got.out)
		})
	}
}

// Red when `--json` changes the stderr or the error of `run`, writes to stdout without the flag,
// or writes a document where run fails before it has a result (a usage error).
func TestRunJSONKeepsErrorsAndExit(t *testing.T) {
	for i, sc := range runScenarios {
		t.Run(sc.name, func(t *testing.T) {
			checkSameRun(t, runScenario(t, i, false), runScenario(t, i, true), sc.wantErr, sc.golden != "")
		})
	}
}

// checkSameRun asserts that run ends the same with and without --json, except for the document.
func checkSameRun(t *testing.T, plain, withJSON runOutcome, wantErr, wantDoc bool) {
	t.Helper()
	if (plain.err != nil) != wantErr || (withJSON.err != nil) != wantErr {
		t.Errorf("err = %v without and %v with --json; want failure %v for both", plain.err, withJSON.err, wantErr)
	}
	if plain.err != nil && withJSON.err != nil && plain.err.Error() != withJSON.err.Error() {
		t.Errorf("error differs: %q without, %q with --json", plain.err, withJSON.err)
	}
	if plain.errOut != withJSON.errOut {
		t.Errorf("stderr differs: %q without, %q with --json", plain.errOut, withJSON.errOut)
	}
	if plain.out != "" {
		t.Errorf("stdout without --json = %q, want empty", plain.out)
	}
	if (withJSON.out != "") != wantDoc {
		t.Errorf("stdout with --json = %q, want a document only when run has a result (%v)", withJSON.out, wantDoc)
	}
}

// Red when run loses its --json flag.
func TestRunHasJSONFlag(t *testing.T) {
	if newRunCommand().Flags().Lookup("json") == nil {
		t.Error("run has no --json flag")
	}
}

// Red when the paused outcome stops carrying its time as RFC3339, or a deferral encodes as null.
func TestRunDocEncoding(t *testing.T) {
	var buf bytes.Buffer
	until := time.Date(2026, 12, 19, 22, 0, 0, 0, time.UTC)
	if err := writeJSON(&buf, newRunDoc(dispatch.Result{}, runSlug, 7, until, false)); err != nil {
		t.Fatal(err)
	}
	want := `{"repo":"o/r","issue":7,"outcome":"paused","deferred":[],"paused_until":"2026-12-19T22:00:00Z"}` + "\n"
	if buf.String() != want {
		t.Errorf("doc = %q, want %q", buf.String(), want)
	}
}
