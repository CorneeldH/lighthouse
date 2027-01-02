package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/prompt"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/telemetry/recovery"
	"github.com/CorneeldH/lighthouse/internal/telemetry/recovery/recoverytest"
	"github.com/CorneeldH/lighthouse/internal/telemetry/validation"
)

// Classification: cli-output (exit code, stdout) and stored scores over git and
// SQLite with a fake forge. These tests fail if a command stops drawing,
// asking, storing or reporting the sample, or shows the labeller the heuristic.

type rvRig struct {
	*recoverytest.Rig
	t   *testing.T
	now time.Time
}

var rvNow = recoverytest.Merge8.Add(30 * 24 * time.Hour)

// newRVRig measures #7 (recovered), #8 (none) and #9 (none, with a title that
// must not leak into the report).
func newRVRig(t *testing.T) *rvRig {
	t.Helper()
	r := &rvRig{Rig: recoverytest.NewRig(t), t: t, now: rvNow}
	recoverytest.Git(t, r.Clone, nil, "pull", "-q", "origin", "main")
	merge9 := recoverytest.Merge8.Add(24 * time.Hour)
	if err := os.WriteFile(filepath.Join(r.Clone, "c.txt"), []byte("c\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	date := []string{"GIT_AUTHOR_DATE=" + merge9.Format(time.RFC3339), "GIT_COMMITTER_DATE=" + merge9.Format(time.RFC3339)}
	recoverytest.Git(t, r.Clone, nil, "add", "c.txt")
	recoverytest.Git(t, r.Clone, date, "-c", "user.name=T", "-c", "user.email=t@example.com",
		"commit", "-q", "-m", "feat: secret title (#9)")
	recoverytest.Git(t, r.Clone, nil, "push", "-q", "origin", "main")
	r.Fake.Merged = []forge.PRSummary{
		{Number: 7, MergedAt: recoverytest.Merge7},
		{Number: 8, MergedAt: recoverytest.Merge8},
		{Number: 9, MergedAt: merge9},
	}
	r.Fake.Heads = append(r.Fake.Heads,
		forge.PullHead{Number: 8, HeadRef: "issue-4-tweede"}, forge.PullHead{Number: 9, HeadRef: "issue-5-derde"})
	r.Fake.Issues = []forge.Issue{{Number: 20, Title: "kapot na #7", CreatedAt: recoverytest.Merge7.Add(time.Hour)}}
	repo, err := repoconfig.Load(r.Clone)
	if err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := execRecovery(t, r.env(), "", "measure-recovery", "--repo-dir", repo.Dir, "--days", "60", "--db", r.DB); code != 0 {
		t.Fatalf("measure: %s", errOut)
	}
	return r
}

func (r *rvRig) env() measureRecoveryEnv {
	return measureRecoveryEnv{
		Getenv: func(string) string { return "" },
		Now:    func() time.Time { return r.now },
		Open:   func(context.Context, repoconfig.Repo) (recovery.Forge, error) { return r.Fake, nil },
	}
}

func execRecovery(t *testing.T, env measureRecoveryEnv, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	tel := &cobra.Command{Use: "telemetry"}
	tel.AddCommand(newTelemetryRecoveryCommand(env))
	root.AddCommand(tel, newMeasureRecoveryCommand(env))
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	return execute(root, &errOut), out.String(), errOut.String()
}

// run runs `telemetry recovery <args>` on the database of the rig.
func (r *rvRig) run(stdin string, args ...string) (int, string, string) {
	r.t.Helper()
	all := append([]string{"telemetry", "recovery"}, args...)
	all = append(all, "--db", r.DB)
	if args[0] != "report" {
		all = append(all, "--repo-dir", r.Clone)
	}
	return execRecovery(r.t, r.env(), stdin, all...)
}

func (r *rvRig) ok(stdin string, args ...string) string {
	r.t.Helper()
	code, out, errOut := r.run(stdin, args...)
	if code != 0 {
		r.t.Fatalf("%v: exit %d, stderr %q", args, code, errOut)
	}
	return out
}

func (r *rvRig) sampled() *rvRig {
	r.t.Helper()
	r.ok("", "sample")
	return r
}

func terminal(t *testing.T) {
	t.Helper()
	t.Cleanup(prompt.SetTerminalCheck(func(int) bool { return true }))
}

const (
	rvScores = `SELECT count(*) FROM scores WHERE name = 'recovered.label' AND annotator_kind = 'HUMAN'`
	rvFirst  = `SELECT group_concat(subject_id || ':' || label) FROM scores WHERE name = 'recovered.label'`
)

func TestRecoverySamplePrintsCountsOnly(t *testing.T) {
	r := newRVRig(t)
	if got, want := r.ok("", "sample"), "o/r: 3 PRs (1 + 2) from 1 + 2\n"; got != want {
		t.Errorf("out = %q, want %q", got, want)
	}
	if code, _, _ := r.run("", "sample", "--per-class", "0"); code != 2 {
		t.Errorf("--per-class 0: exit %d, want 2", code)
	}
}

func TestRecoveryLabelStoresHumanLabelsAndResumes(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	first := r.ok("f\nq\n", "label")
	if n := r.Count(rvScores); n != 1 {
		t.Fatalf("scores = %d, want 1", n)
	}
	pr, kind, _ := strings.Cut(r.Text(rvFirst), ":")
	if kind != "fix" || !strings.Contains(first, "[1/3] PR #"+pr+" https://github.com/o/r/pull/"+pr+"\n") {
		t.Fatalf("score = %s:%s, out:\n%s", pr, kind, first)
	}
	second := r.ok("n\nq\n", "label")
	if !strings.Contains(second, "[2/3] ") || strings.Contains(second, "PR #"+pr+" ") {
		t.Errorf("the second run does not start at the next PR:\n%s", second)
	}
	if n := r.Count(rvScores); n != 2 {
		t.Errorf("scores = %d, want 2", n)
	}
}

func TestRecoveryLabelShowsTheEvidenceAndHidesHeuristic(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	out := r.ok("s\ns\ns\n", "label")
	for _, want := range []string{
		"did something wrong or broke something", "revert > reopen > fix",
		"feat(a): maak a (#7)", "  a.txt\n", "fix(a): herstel a [a.txt]\n", "#20 kapot na #7",
		"other commits in the window: ", "n)one f)ix r)evert o)pened-again m)ore s)kip q)uit > ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q:\n%s", want, out)
		}
	}
	for _, hidden := range []string{"recovered", "stratum"} {
		if strings.Contains(strings.ToLower(out), hidden) {
			t.Errorf("out shows %q:\n%s", hidden, out)
		}
	}
	if n := r.Count(rvScores); n != 0 {
		t.Errorf("scores after three skips = %d, want 0", n)
	}
}

func TestRecoveryLabelMoreAndUnknownAnswerAskAgain(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	out := r.ok("m\nx\n\no\nq\n", "label")
	first, _, _ := strings.Cut(out, "[2/3]")
	if n := strings.Count(first, "q)uit > "); n != 4 {
		t.Errorf("the first PR was asked %d times, want 4:\n%s", n, out)
	}
	if !strings.Contains(first, "other commits:\n") {
		t.Errorf("m does not list the other commits:\n%s", out)
	}
	if _, kind, _ := strings.Cut(r.Text(rvFirst), ":"); kind != "reopen" {
		t.Errorf("label = %q, want reopen", kind)
	}
}

func TestRecoveryLabelRefusesPipe(t *testing.T) {
	r := newRVRig(t).sampled()
	code, _, errOut := r.run("f\n", "label")
	if code != 1 || !strings.Contains(errOut, "label needs a terminal: a human judges these") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if n := r.Count(rvScores); n != 0 {
		t.Errorf("scores = %d, want 0", n)
	}
}

func TestRecoveryLabelEOFStops(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	r.ok("f\n", "label")
	if n := r.Count(rvScores); n != 1 {
		t.Errorf("scores = %d, want 1", n)
	}
}

func TestRecoveryLabelWithoutSample(t *testing.T) {
	r := newRVRig(t)
	terminal(t)
	code, _, errOut := r.run("q\n", "label")
	if code != 1 || !strings.Contains(errOut, "telemetry recovery sample") {
		t.Errorf("exit %d, stderr %q; want 1 naming the sample command", code, errOut)
	}
}

func TestRecoveryReportPrintsNoTitles(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	if out := r.ok("", "report"); !strings.HasSuffix(out, "o/r: niet gevalideerd (0/3)\n") {
		t.Errorf("out does not end in the not validated line:\n%s", out)
	}
	r.ok("f\nn\nn\n", "label")
	out := r.ok("", "report")
	for _, hidden := range []string{"secret title", "#9", "#7"} {
		if strings.Contains(out, hidden) {
			t.Errorf("report shows %q:\n%s", hidden, out)
		}
	}
	for _, want := range []string{"o/r (sample 829): 3/3 labelled", "raw", "weighted", "kinds: fix 1, none 2", "route "} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	var got []validation.Report
	if err := json.Unmarshal([]byte(r.ok("", "report", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Repo != "o/r" || got[0].Labeled != 3 {
		t.Errorf("json = %+v", got)
	}
}

func TestRecoveryReportOfAHalfLabelledSampleShowsProgressOnly(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	r.ok("f\nq\n", "label")
	if got, want := r.ok("", "report"), "o/r (sample 829): 1/3 labelled\no/r: niet gevalideerd (1/3)\n"; got != want {
		t.Errorf("report = %q, want %q", got, want)
	}
	var got []validation.Report
	if err := json.Unmarshal([]byte(r.ok("", "report", "--json")), &got); err != nil {
		t.Fatal(err)
	}
	want := validation.Report{Repo: "o/r", Sample: "829", Total: 3, Labeled: 1, Date: rvNow.Format(time.DateOnly),
		Verdict: "not_validated", Kinds: map[validation.Kind]int{}, Routes: map[string]validation.Cells{}}
	if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Errorf("json = %+v, want %+v", got, want)
	}
}

func TestRecoveryLabelShowsReopenings(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	r.Fake.ReopenList = map[int][]forge.Reopen{3: {
		{At: recoverytest.Merge7.Add(48 * time.Hour)},
		{At: recoverytest.Merge7.Add(72 * time.Hour), Closer: 7},
	}}
	out := r.ok("s\ns\ns\n", "label")
	want := "reopenings of its issue:\n  2026-11-12, closed before by hand or a commit\n  2026-11-13, closed before by #7\n"
	if !strings.Contains(out, want) {
		t.Errorf("out lacks %q:\n%s", want, out)
	}
}

func TestRecoveryLabelSaysWhenAllAreLabelled(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	r.ok("n\nn\nn\n", "label")
	if got, want := r.ok("", "label"), "all 3 PRs are labelled\n"; got != want {
		t.Errorf("out = %q, want %q", got, want)
	}
}

func TestRecoveryLabelShowsOnlyCommitsThatShareAFileUntilM(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	out := r.ok("m\nq\n", "label", "--pr", "7")
	before, after, ok := strings.Cut(out, "other commits:\n")
	if !ok {
		t.Fatalf("m lists nothing:\n%s", out)
	}
	if want := "other commits in the window: 1 (m lists them; 1 share only a directory)\n"; !strings.Contains(before, want) {
		t.Errorf("out lacks %q:\n%s", want, before)
	}
	if subject := "feat(b): maak b (#8)"; strings.Contains(before, subject) || !strings.Contains(after, subject) {
		t.Errorf("%q must show after m only:\n%s", subject, out)
	}
}

func TestRecoveryLabelPRJudgesOnePRAgain(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	if out := r.ok("f\n", "label", "--pr", "7"); !strings.Contains(out, "PR #7: fix\n") {
		t.Errorf("the answer is not echoed:\n%s", out)
	}
	r.now = rvNow.Add(time.Hour)
	out := r.ok("n\n", "label", "--pr", "7")
	if !strings.Contains(out, "PR #7: none\n") || strings.Contains(out, "PR #8 https") || strings.Contains(out, "PR #9 https") {
		t.Errorf("--pr 7 must judge #7 only:\n%s", out)
	}
	if !strings.HasSuffix(out, "1/3 labelled\n") {
		t.Errorf("out does not end in the count:\n%s", out)
	}
	if got := r.Text(`SELECT label FROM scores WHERE name = 'recovered.label' ORDER BY recorded_at DESC, id DESC LIMIT 1`); got != "none" {
		t.Errorf("newest label = %q, want none", got)
	}
	if report := r.ok("", "report"); !strings.Contains(report, "1/3 labelled") {
		t.Errorf("the correction counts twice:\n%s", report)
	}
}

func TestRecoveryLabelPRRefusesAnUnsampledPR(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	code, _, errOut := r.run("f\n", "label", "--pr", "99")
	if code != 1 || !strings.Contains(errOut, "PR #99 is not in sample") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if code, _, _ := r.run("f\n", "label", "--pr", "0"); code != 2 {
		t.Errorf("--pr 0: exit %d, want 2", code)
	}
	if n := r.Count(rvScores); n != 0 {
		t.Errorf("scores = %d, want 0", n)
	}
}

func TestRecoveryLabelEndsWithTheCountAfterSkips(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	if out := r.ok("s\nn\ns\n", "label"); !strings.HasSuffix(out, "> 1/3 labelled\n") {
		t.Errorf("out does not end in the count:\n%s", out)
	}
}

// brokenReopens fails the reopenings of issue 3, that of PR #7.
type brokenReopens struct {
	*recoverytest.Forge
	onFail func()
}

func (f brokenReopens) Reopens(ctx context.Context, issue int) ([]forge.Reopen, error) {
	if issue == 3 {
		f.onFail()
		return nil, errors.New("forge says no")
	}
	return f.Forge.Reopens(ctx, issue)
}

func TestRecoveryLabelPassesOverAPRWithoutEvidence(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	env := r.env()
	env.Open = func(context.Context, repoconfig.Repo) (recovery.Forge, error) {
		return brokenReopens{Forge: r.Fake, onFail: func() {}}, nil
	}
	code, out, errOut := execRecovery(t, env, "n\nn\n", "telemetry", "recovery", "label", "--repo-dir", r.Clone, "--db", r.DB)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{"PR #7 https://github.com/o/r/pull/7: ", "forge says no", "PR #8: none\n", "PR #9: none\n", "2/3 labelled\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q:\n%s", want, out)
		}
	}
}

func TestRecoveryLabelStopsOnACancelledContext(t *testing.T) {
	r := newRVRig(t).sampled()
	terminal(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	env := r.env()
	env.Open = func(context.Context, repoconfig.Repo) (recovery.Forge, error) {
		return brokenReopens{Forge: r.Fake, onFail: cancel}, nil
	}
	var out bytes.Buffer
	err := runRecoveryLabel(ctx, env, recoveryOpts{repoDir: r.Clone, db: r.DB, sample: validation.DefaultSample},
		7, strings.NewReader("n\n"), &out)
	if err == nil || !strings.Contains(err.Error(), "forge says no") {
		t.Errorf("err = %v, want the evidence error; out:\n%s", err, out.String())
	}
}

func TestReportTextOfAnUndefinedKappa(t *testing.T) {
	got := reportText(validation.Report{Repo: "o/r", Sample: "829", Total: 30, Labeled: 30, Validated: true, Verdict: "undefined"})
	if !strings.HasSuffix(got, "\no/r: kappa niet te berekenen (30/30)\n") || strings.Contains(got, "niet gevalideerd") {
		t.Errorf("report = %q", got)
	}
}
