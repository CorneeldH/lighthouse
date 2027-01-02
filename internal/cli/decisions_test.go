package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/testpath"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

func decGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// decisionsRepo is a real clone whose origin/main holds originToml (none when empty) and whose
// worktree lighthouse.toml says worktreeToml.
func decisionsRepo(t *testing.T, originToml, worktreeToml string) (clone, origin string) {
	t.Helper()
	origin, clone = t.TempDir(), t.TempDir()
	decGit(t, origin, "init", "-q", "-b", "main")
	if originToml != "" {
		if err := os.WriteFile(filepath.Join(origin, "lighthouse.toml"), []byte(originToml), 0o644); err != nil {
			t.Fatal(err)
		}
	} else if err := os.WriteFile(filepath.Join(origin, "README"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	decGit(t, origin, "add", "-A")
	decGit(t, origin, "commit", "-q", "-m", "init")
	decGit(t, clone, "init", "-q", "-b", "main")
	decGit(t, clone, "remote", "add", "origin", origin)
	decGit(t, clone, "fetch", "-q", "origin", "main")
	if worktreeToml != "" {
		if err := os.WriteFile(filepath.Join(clone, "lighthouse.toml"), []byte(worktreeToml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return clone, origin
}

const (
	tomlRule  = "[decisions.workflow-push]\ndecider = \"rule\"\n"
	tomlHuman = "[decisions.workflow-push]\ndecider = \"human\"\n"
)

// Red when readDecisionSettings reads lighthouse.toml from the worktree instead of the ref.
func TestReadDecisionsFromOriginNotWorktree(t *testing.T) {
	clone, _ := decisionsRepo(t, tomlHuman, tomlRule)
	at := readDecisionSettings(context.Background(), workplace.ExecRunner(), clone, "origin/main")
	if at.err != nil || at.settings.Deciders[decision.PointWorkflowPush] != decision.KindHuman {
		t.Errorf("got %+v, want human from origin/main, not rule from the worktree", at)
	}
}

// Red when originDecisions stops going on after a failed fetch (it returns the error, or reads
// nothing), or stops reporting the failure.
func TestFetchFailsReadsLastFetchedRef(t *testing.T) {
	clone, origin := decisionsRepo(t, tomlHuman, "")
	if err := os.RemoveAll(origin); err != nil {
		t.Fatal(err)
	}
	var report strings.Builder
	s, err := originDecisions(context.Background(), workplace.ExecRunner(), clone, "main", &report)
	if err != nil || s.Deciders[decision.PointWorkflowPush] != decision.KindHuman {
		t.Errorf("got %+v, %v, want human from the last fetched origin/main", s, err)
	}
	if !strings.Contains(report.String(), "fetch of origin/main failed") {
		t.Errorf("report = %q, want a fetch line", report.String())
	}
}

// Red when readDecisionSettings treats a missing file as an error, or a missing ref as no error.
func TestReadDecisionsRefWithoutFile(t *testing.T) {
	clone, _ := decisionsRepo(t, "", "")
	run := workplace.ExecRunner()
	if at := readDecisionSettings(context.Background(), run, clone, "origin/main"); at.err != nil || len(at.settings.Deciders) != 0 {
		t.Errorf("no file: %+v, want empty settings and no error", at)
	}
	if at := readDecisionSettings(context.Background(), run, clone, "origin/nope"); at.err == nil {
		t.Error("missing ref: no error, want one")
	}
}

// Red when withDecisions stops setting DecisionsErr for an unreadable origin/<default> (the repo
// would then decide with empty deciders), or sets Deciders next to it.
func TestShowFailsNoDecisionForRepo(t *testing.T) {
	clone, _ := decisionsRepo(t, "", "")
	var in dispatch.RepoInput
	var report strings.Builder
	repo := repoconfig.Repo{Slug: "o/r", Dir: clone, DefaultBranch: "nope"}
	tickEnv{}.withDecisions(context.Background(), hostconfig.Dispatch{}, repo, &in, &report)
	if in.DecisionsErr == "" || in.Deciders != nil {
		t.Errorf("in = %+v, want DecisionsErr set and no deciders", in)
	}
	if !strings.Contains(report.String(), "o/r") {
		t.Errorf("report = %q, want a line naming the repo", report.String())
	}
}

// Red when effectiveDeciders reports the conflict per point instead of once, or not at all.
func TestEffectiveDecidersReportsConflictOnce(t *testing.T) {
	s, err := decision.ParseSettings([]byte(tomlRule))
	if err != nil {
		t.Fatal(err)
	}
	host := &hostconfig.WorkflowPush{Review: hostconfig.ReviewEnforce, Reviewers: []hostconfig.Reviewer{{}}}
	var report strings.Builder
	got := effectiveDeciders(s, hostconfig.Dispatch{WorkflowPush: host}, &report, "o/r")
	if lines := strings.Count(report.String(), "\n"); lines != 1 || !strings.Contains(report.String(), "review") {
		t.Errorf("report = %q, want exactly one conflict line", report.String())
	}
	if got[decision.PointWorkflowPush] != decision.KindRule {
		t.Errorf("deciders = %v, want workflow-push rule", got)
	}
}

// A git that cannot run (exec error) is no proof that lighthouse.toml is absent: only a clean
// non-zero exit of cat-file means no file. Red when readDecisionSettings maps an error of the
// cat-file call to empty settings (the repo would then decide with the default deciders).
func TestReadDecisionsCatFileExecErrorIsAnError(t *testing.T) {
	run := func(_ context.Context, _ time.Duration, _ string, args ...string) (string, int, error) {
		if slices.Contains(args, "cat-file") {
			return "", -1, errors.New("timeout")
		}
		return "abc\n", 0, nil
	}
	if at := readDecisionSettings(context.Background(), run, "/r", "origin/main"); at.err == nil {
		t.Errorf("got %+v, want an error for a cat-file that did not run", at)
	}
}

// Without [decisions] the tick must behave as before the decision points (spec §5.9): no point
// gets a decider, so the pusher derives its own. Red when effectiveDeciders fills an unset point
// through decision.Effective (workflow-merge would become rule, workflow-push agent under enforce).
func TestEffectiveDecidersEmptyWithoutDecisions(t *testing.T) {
	host := &hostconfig.WorkflowPush{Review: hostconfig.ReviewEnforce, Reviewers: []hostconfig.Reviewer{{}}}
	var report strings.Builder
	if got := effectiveDeciders(decision.Settings{}, hostconfig.Dispatch{WorkflowPush: host}, &report, "o/r"); len(got) != 0 {
		t.Errorf("deciders = %v, want none without [decisions]", got)
	}
	if report.Len() != 0 {
		t.Errorf("report = %q, want nothing", report.String())
	}
}

// A point that [decisions] sets keeps its decider, and a faulty point falls back to human; a point
// left out stays out. Red when effectiveDeciders drops an explicit or faulty point, or fills the
// unset workflow-merge.
func TestEffectiveDecidersOnlyNamedPoints(t *testing.T) {
	s, err := decision.ParseSettings([]byte("[decisions.workflow-push]\ndecider = \"bogus\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	var report strings.Builder
	got := effectiveDeciders(s, hostconfig.Dispatch{WorkflowPush: nil}, &report, "o/r")
	want := map[string]decision.DeciderKind{decision.PointWorkflowPush: decision.KindHuman}
	if len(got) != 1 || got[decision.PointWorkflowPush] != want[decision.PointWorkflowPush] {
		t.Errorf("deciders = %v, want %v", got, want)
	}
	if !strings.Contains(report.String(), "o/r") {
		t.Errorf("report = %q, want the fault named", report.String())
	}
}

// A repo without [decisions] starts the pusher with no --decider, as before the decision points,
// so the merge Done and the push stay byte for byte today's (spec §5.9). Red when
// effectiveDeciders fills an unset point (workflow-merge would be passed as --decider rule).
func TestNoDecisionsStartsPusherWithoutDecider(t *testing.T) {
	clone, _ := decisionsRepo(t, "", "")
	var in dispatch.RepoInput
	var report strings.Builder
	host := hostconfig.Dispatch{WorkflowPush: &hostconfig.WorkflowPush{Review: hostconfig.ReviewEnforce,
		Reviewers: []hostconfig.Reviewer{{}}}}
	repo := repoconfig.Repo{Slug: "o/r", Dir: clone, DefaultBranch: "main"}
	tickEnv{}.withDecisions(context.Background(), host, repo, &in, &report)
	if in.DecisionsErr != "" {
		t.Fatalf("DecisionsErr = %q, want none", in.DecisionsErr)
	}
	home := t.TempDir()
	vars := map[string]string{"HOME": home}
	for _, point := range []string{decision.PointWorkflowPush, decision.PointWorkflowMerge} {
		var args []string
		te := tickEnv{Getenv: func(k string) string { return vars[k] }, HostToml: testpath.Abs("h", "host.toml"),
			DBPath: testpath.Abs("d", "l.db"), Spawn: func(_ context.Context, a, _ []string) error { args = a; return nil }}
		spec := dispatch.PusherSpec{Repo: "o/r", Issue: 7, RunID: 3, Merge: true, PR: 12,
			HeadSHA: strings.Repeat("c", 40), Decider: string(in.Deciders[point])}
		if err := te.startPusher(testpath.Abs("s"))(context.Background(), spec); err != nil {
			t.Fatalf("startPusher: %v", err)
		}
		if slices.Contains(args, "--decider") {
			t.Errorf("%s: args %q carry --decider, want none without [decisions]", point, args)
		}
	}
}

const (
	ciRerunHeader = "[decisions.ci-rerun]\n"
	ciRerunOwner  = "o/r"
)

// The ci-rerun point follows [decisions]: no table leaves it out (behaviour rule), human is kept,
// and agent is reported as a setting fault of this point and falls back to human. Red when the
// point drops out of decision.Points(), or effectiveDeciders fills it unset or lets agent through.
func TestDecisionsCIRerunSettings(t *testing.T) {
	tests := []ciRerunSettingsCase{
		{name: "no table", toml: "", wantAbsent: true},
		{name: "human", toml: ciRerunHeader + "decider = \"human\"\n", want: decision.KindHuman},
		{name: "agent", toml: ciRerunHeader + "decider = \"agent\"\n", want: decision.KindHuman,
			wantReport: []string{decision.PointCIRerun, "agent", "needs [dispatch.question_judge]"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, tc.check)
	}
}

// ciRerunSettingsCase is one [decisions] text and the effective ci-rerun decider and report it
// gives.
type ciRerunSettingsCase struct {
	name       string
	toml       string
	want       decision.DeciderKind
	wantAbsent bool
	wantReport []string
}

// check fails unless effectiveDeciders gives tc's decider (or none) and report for tc.toml.
func (tc ciRerunSettingsCase) check(t *testing.T) {
	s, err := decision.ParseSettings([]byte(tc.toml))
	if err != nil {
		t.Fatal(err)
	}
	var report strings.Builder
	got := effectiveDeciders(s, hostconfig.Dispatch{WorkflowPush: nil}, &report, ciRerunOwner)
	kind, present := got[decision.PointCIRerun]
	if present == tc.wantAbsent || (present && kind != tc.want) {
		t.Errorf("deciders = %v, want %v (absent %v)", got, tc.want, tc.wantAbsent)
	}
	for _, part := range tc.wantReport {
		if !strings.Contains(report.String(), part) {
			t.Errorf("report = %q, want it to contain %q", report.String(), part)
		}
	}
	if len(tc.wantReport) == 0 && report.Len() != 0 {
		t.Errorf("report = %q, want nothing", report.String())
	}
}

// withDecisions hands the adopt kinds of origin/<default> to the repo input next to the decider;
// without an adopt entry both stay empty. Red when AdoptKinds is not copied or appears unasked.
func TestAdoptKindsReachRepoInput(t *testing.T) {
	repo := func(toml string) repoconfig.Repo {
		clone, _ := decisionsRepo(t, toml, "")
		return repoconfig.Repo{Slug: "o/r", Dir: clone, DefaultBranch: "main"}
	}
	var in dispatch.RepoInput
	var report strings.Builder
	host := hostconfig.Dispatch{QuestionJudge: &hostconfig.QuestionJudge{Settings: "/x"}}
	tickEnv{}.withDecisions(context.Background(), host,
		repo("[decisions.adopt]\ndecider = \"agent\"\nkinds = [\"reflect\"]\n"), &in, &report)
	if in.Deciders[decision.PointAdopt] != decision.KindAgent || !slices.Equal(in.AdoptKinds, []string{"reflect"}) {
		t.Errorf("deciders %v, kinds %v; want adopt agent and [reflect]", in.Deciders, in.AdoptKinds)
	}
	in = dispatch.RepoInput{}
	tickEnv{}.withDecisions(context.Background(), hostconfig.Dispatch{}, repo(tomlRule), &in, &report)
	if _, ok := in.Deciders[decision.PointAdopt]; ok || len(in.AdoptKinds) != 0 {
		t.Errorf("deciders %v, kinds %v; want no adopt", in.Deciders, in.AdoptKinds)
	}
}
