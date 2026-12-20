package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/flock"
)

// triageArea is the area label every candidate of the triage scenarios carries.
const triageArea = "2-area:cli"

// candidate adds open issue n with an area label, on the board as To do.
func (fx *triageFix) candidate(n int) {
	fx.issue(n, triageArea)
	fx.onBoard(n, "t1", nil)
}

// triageScenarioDef is one case of triage: its golden ("" when it writes no document), its exit
// code, whether it writes route lines to stdout without --json (a dry run) and its fixture with
// the options of the round.
type triageScenarioDef struct {
	name   string
	golden string
	code   int
	routes bool
	setup  func(t *testing.T) (*triageFix, triageOpts)
}

// triageScenarios are the cases of triage.
var triageScenarios = []triageScenarioDef{
	{name: "dry run", golden: "triage_dryrun.json", routes: true, setup: func(t *testing.T) (*triageFix, triageOpts) {
		fx := triageFixture(t, triageToml)
		fx.candidate(7)
		fx.issue(12) // breaks the invariant
		fx.judge.answers[7] = forward(7)
		return fx, triageOpts{DryRun: true}
	}},
	{name: "round", golden: "triage_round.json", setup: func(t *testing.T) (*triageFix, triageOpts) {
		fx := triageFixture(t, triageToml)
		for _, n := range []int{7, 8, 9} {
			fx.candidate(n)
		}
		fx.issue(12) // breaks the invariant
		fx.onBoard(12, "t1", nil)
		fx.judge.answers[7] = forward(7)
		fx.judge.answers[8] = answerWith("#8 Poort 4c: brainstorming — richting open", 4, "c", map[string]any{
			"design_questions": []any{map[string]any{"question": "Welke kant?", "options": []any{"Links", "Rechts"}, "recommended": 0}}})
		fx.judge.answers[9] = stopAt1(9)
		return fx, triageOpts{}
	}},
	{name: "skipped", golden: "triage_skipped.json", code: 2, setup: func(t *testing.T) (*triageFix, triageOpts) {
		fx := triageFixture(t, strings.Replace(triageToml, "\"To do\" = \"t1\"\n", "", 1))
		fx.issue(7, triageArea)
		return fx, triageOpts{}
	}},
	{name: "stopped", golden: "triage_stopped.json", code: 1, setup: func(t *testing.T) (*triageFix, triageOpts) {
		fx := triageFixture(t, triageToml)
		fx.candidate(7)
		fx.brake.closeAfter, fx.brake.reason = 0, "usage: not measured"
		return fx, triageOpts{}
	}},
	{name: "stopped mid-round", golden: "triage_stopped_mid_round.json", setup: func(t *testing.T) (*triageFix, triageOpts) {
		fx := triageFixture(t, triageToml)
		for _, n := range []int{7, 8} {
			fx.candidate(n)
			fx.judge.answers[n] = stopAt1(n)
		}
		fx.brake.closeAfter, fx.brake.reason = 2, "usage: session 87%, week 10%"
		return fx, triageOpts{}
	}},
	{name: "lock held", golden: "triage_lock_held.json", code: 1, setup: func(t *testing.T) (*triageFix, triageOpts) {
		fx := triageFixture(t, triageToml)
		dir := filepath.Join(fx.env.Getenv("XDG_RUNTIME_DIR"), "lighthouse")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		held, err := flock.TryLock(filepath.Join(dir, "triage.lock"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = held.Close() })
		return fx, triageOpts{}
	}},
	{name: "no repo", golden: "triage_no_repo.json", code: 1, setup: func(t *testing.T) (*triageFix, triageOpts) {
		return triageFixture(t, strings.Replace(triageToml, "[controller.triage]\n", "", 1)), triageOpts{}
	}},
	{name: "issue of no repo", golden: "triage_issue_no_repo.json", code: 2, routes: true, setup: func(t *testing.T) (*triageFix, triageOpts) {
		fx := triageFixture(t, triageToml)
		fx.issue(7, triageArea)
		fx.judge.answers[7] = forward(7)
		return fx, triageOpts{DryRun: true, Issues: []issueRef{{Repo: "o/r", Number: 7}, {Repo: "x/y", Number: 1}}}
	}},
	{name: "setup error", code: 2, setup: func(t *testing.T) (*triageFix, triageOpts) {
		return triageFixture(t, triageToml), triageOpts{Issues: []issueRef{{Repo: "o/r", Number: 7}}}
	}},
}

// triageScenario runs scenario i once, with or without --json, and returns its output with the
// checkout, host.toml and the forge port replaced.
func triageScenario(t *testing.T, i int, asJSON bool) runOutcome {
	t.Helper()
	fx, opts := triageScenarios[i].setup(t)
	opts.JSON = asJSON
	var out, errOut bytes.Buffer
	err := triage(context.Background(), fx.env, opts, fx.db, &out, &errOut)
	r := strings.NewReplacer(append(jsonPathPairs(fx.dir, "<repo0>"), jsonPathPairs(fx.env.HostToml, "<host.toml>")...)...)
	clean := func(s string) string { return testHost.ReplaceAllString(r.Replace(s), "http://forge") }
	return runOutcome{clean(out.String()), clean(errOut.String()), err}
}

// Red when `triage --json` stops writing the document of a case, writes one for a setup error,
// or changes its bytes or exit code.
func TestTriageJSON_Golden(t *testing.T) {
	for i, sc := range triageScenarios {
		t.Run(sc.name, func(t *testing.T) {
			got := triageScenario(t, i, true)
			if exitCode(got.err) != sc.code {
				t.Fatalf("exit code = %d (%v), want %d\n%s", exitCode(got.err), got.err, sc.code, got.errOut)
			}
			if sc.golden == "" {
				if got.out != "" {
					t.Errorf("stdout = %q, want no document for a setup error", got.out)
				}
				return
			}
			compareGolden(t, sc.golden, got.out)
		})
	}
}

// Red when `--json` changes the exit code, the error or the stderr of triage, when triage writes
// to stdout without the flag outside --dry-run, or when it writes no document with the flag.
func TestTriageExitCodesUnchangedWithJSON(t *testing.T) {
	for i, sc := range triageScenarios {
		t.Run(sc.name, func(t *testing.T) {
			plain, withJSON := triageScenario(t, i, false), triageScenario(t, i, true)
			if exitCode(plain.err) != sc.code || exitCode(withJSON.err) != sc.code {
				t.Errorf("exit code = %d without and %d with --json, want %d", exitCode(plain.err), exitCode(withJSON.err), sc.code)
			}
			if sc.routes {
				plain.out = "" // the route lines; TestTriageDryRunTextUnchanged checks them
			}
			checkSameRun(t, plain, withJSON, sc.code != 0, sc.golden != "")
		})
	}
}

// triageScenarioIndex is the index of the scenario named name.
func triageScenarioIndex(t *testing.T, name string) int {
	t.Helper()
	i := slices.IndexFunc(triageScenarios, func(s triageScenarioDef) bool { return s.name == name })
	if i < 0 {
		t.Fatalf("no triage scenario %q", name)
	}
	return i
}

// Red when --dry-run without --json loses its route lines on stdout or writes a document, or
// when --dry-run --json still writes the route lines beside the document.
func TestTriageDryRunTextUnchanged(t *testing.T) {
	i := triageScenarioIndex(t, "dry run")
	want := "o/r #7 Poort 4b: writing-plans — plan ligt klaar\no/r #12 invariant\n"
	if got := triageScenario(t, i, false).out; got != want {
		t.Errorf("stdout without --json = %q, want %q", got, want)
	}
	got := triageScenario(t, i, true).out
	if !strings.HasPrefix(got, "{") || strings.Count(got, "\n") != 1 {
		t.Errorf("stdout with --json = %q, want one JSON document", got)
	}
}

// Red when a document without repos or issues encodes them as null instead of [].
func TestTriageJSONEmptyLists(t *testing.T) {
	got := triageScenario(t, triageScenarioIndex(t, "no repo"), true).out
	for _, want := range []string{`"repos":[]`, `"issues":[]`} {
		if !strings.Contains(got, want) {
			t.Errorf("doc = %q, want %s", got, want)
		}
	}
}

// Red when triage loses its --json flag, or the flag does not reach the round.
func TestTriageCommandJSONFlag(t *testing.T) {
	fx := triageFixture(t, strings.Replace(triageToml, "[controller.triage]\n", "", 1))
	var out, errOut bytes.Buffer
	if code := execute(triageRoot(fx, &out, &errOut, "--json"), &errOut); code != 1 {
		t.Errorf("exit code = %d, want 1\n%s", code, errOut.String())
	}
	if !strings.HasPrefix(out.String(), `{"dry_run":false,`) {
		t.Errorf("stdout = %q, want a triage document", out.String())
	}
}

// Red when a counter of the summary line lands under another key of the repo document.
func TestTriageDocCounters(t *testing.T) {
	doc := newTriageDoc(false)
	doc.triaged(runSlug, tickDocPath, counts{candidates: 1, judgments: 2, forwarded: 3, design: 4, other: 5,
		invalid: 6, work: 7, skipped: 8, errors: 9})
	want := triageRepoDoc{Repo: runSlug, Path: tickDocPath, State: triageRepoTriaged, Candidates: 1, Judgments: 2,
		Forwarded: 3, Design: 4, Other: 5, Invalid: 6, RunningWork: 7, Skipped: 8, Errors: 9}
	if len(doc.Repos) != 1 || doc.Repos[0] != want {
		t.Errorf("repos = %+v, want [%+v]", doc.Repos, want)
	}
}

// A failed write of the document is exit 2, not 1: for triage 1 means "skipped".
func TestWriteTriageDocWriteFailureExits2(t *testing.T) {
	err := writeTriageDoc(failWriter{}, true, &triageDoc{}, nil)
	var ee *exitError
	if !errors.As(err, &ee) || ee.code != 2 {
		t.Fatalf("err = %v, want exitError code 2", err)
	}
}
