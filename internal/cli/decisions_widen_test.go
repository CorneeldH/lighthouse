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

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const (
	tomlMergeRule  = "[decisions.workflow-merge]\ndecider = \"rule\"\n"
	tomlMergeHuman = "[decisions.workflow-merge]\ndecider = \"human\"\n"
	tomlPushAgent  = "[decisions.workflow-push]\ndecider = \"agent\"\n"
)

// reviewed is a host whose workflow pusher has reviewers, so an agent decider is in effect.
var reviewed = &hostconfig.WorkflowPush{Reviewers: []hostconfig.Reviewer{{}}}

func decGitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func writeToml(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "lighthouse.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// widenRepo is a clone of an origin whose main holds baseToml and whose branch feat changes
// lighthouse.toml to headToml, or with headToml "-" touches only another file. after, when not
// empty, is what main's lighthouse.toml says after feat branched off. The clone has fetched main
// only; the PR is #57 on feat at its head.
func widenRepo(t *testing.T, baseToml, headToml, after string) (string, forge.PR) {
	t.Helper()
	origin, clone := t.TempDir(), t.TempDir()
	decGit(t, origin, "init", "-q", "-b", "main")
	writeToml(t, origin, baseToml)
	decGit(t, origin, "add", "-A")
	decGit(t, origin, "commit", "-q", "-m", "base")
	decGit(t, origin, "checkout", "-q", "-b", "feat")
	if headToml == "-" {
		if err := os.WriteFile(filepath.Join(origin, "other"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	} else {
		writeToml(t, origin, headToml)
	}
	decGit(t, origin, "add", "-A")
	decGit(t, origin, "commit", "-q", "-m", "head")
	head := decGitOut(t, origin, "rev-parse", "HEAD")
	decGit(t, origin, "checkout", "-q", "main")
	if after != "" {
		writeToml(t, origin, after)
		decGit(t, origin, "add", "-A")
		decGit(t, origin, "commit", "-q", "-m", "after")
	}
	decGit(t, clone, "init", "-q", "-b", "main")
	decGit(t, clone, "remote", "add", "origin", origin)
	decGit(t, clone, "fetch", "-q", "origin", "main")
	return clone, forge.PR{Number: 57, State: "OPEN", HeadRef: "feat", HeadSHA: head}
}

func measureWidens(t *testing.T, baseToml, headToml, after string) bool {
	t.Helper()
	clone, pr := widenRepo(t, baseToml, headToml, after)
	w, _ := widens(context.Background(), workplace.ExecRunner(), clone, "main", pr, hostconfig.Dispatch{WorkflowPush: reviewed})
	return w == widensYes
}

// Red when widens stops comparing the deciders of head and merge base (always false), or compares
// them the wrong way round (a human-to-agent change would read as narrowing).
func TestWidensHumanToAgent(t *testing.T) {
	if !measureWidens(t, tomlHuman, tomlPushAgent, "") {
		t.Error("workflow-push human -> agent: false, want true")
	}
}

// Red when widens counts every change of lighthouse.toml as wider instead of comparing the
// effective deciders: a table that only states the default changes nothing.
func TestWidensTableEqualToDefaultIsNot(t *testing.T) {
	if measureWidens(t, "[project]\nlanguage = \"nl\"\n", "[project]\nlanguage = \"nl\"\n\n"+tomlMergeRule, "") {
		t.Error("head adds the default decider: true, want false")
	}
}

// Red when widens counts a narrowing (rule -> human) as wider, e.g. by comparing with != instead of >.
func TestWidensNarrowingIsNot(t *testing.T) {
	if measureWidens(t, tomlMergeRule, tomlMergeHuman, "") {
		t.Error("workflow-merge rule -> human: true, want false")
	}
}

// Red when widens drops the diff against the merge base and compares the head with origin/<default>:
// main narrowed after the PR branched, and the PR does not touch lighthouse.toml.
func TestWidensUntouchedWhileMainNarrowed(t *testing.T) {
	if measureWidens(t, tomlMergeRule, "-", tomlMergeHuman) {
		t.Error("untouched PR on a main that narrowed: true, want false")
	}
}

// A PR that touches lighthouse.toml but keeps the decider of its merge base is not wider, also when
// main narrowed after it branched. Red when widens compares the head with origin/<default>
// instead of the merge base.
func TestWidensTouchedComparesMergeBase(t *testing.T) {
	if measureWidens(t, tomlMergeRule, "[project]\nlanguage = \"nl\"\n\n"+tomlMergeRule, tomlMergeHuman) {
		t.Error("touched PR that keeps rule, main narrowed to human: true, want false")
	}
}

// A fault once the PR touches lighthouse.toml fails closed, with why. Red when widens maps an
// unreadable head lighthouse.toml, or a fault in one of its points, to not wider (the defaults) or
// to unknown, or drops why.
func TestWidensUnreadableHeadCounts(t *testing.T) {
	for name, head := range map[string]string{
		"invalid TOML":  "[decisions\n",
		"[decisions.x]": tomlMergeRule + "\n[decisions.x]\ndecider = \"rule\"\n",
	} {
		clone, pr := widenRepo(t, tomlMergeRule, head, "")
		if w, why := widens(context.Background(), workplace.ExecRunner(), clone, "main", pr, hostconfig.Dispatch{WorkflowPush: reviewed}); w != widensYes || why == "" {
			t.Errorf("%s on head: %v %q, want widensYes with why", name, w, why)
		}
	}
}

// A git failure before the tick knows whether the PR touches lighthouse.toml is unknown, not
// wider: one network blip must not turn every mergeable PR into a decisions-change Question or
// fail a scheduled run. Red when widens maps a failed fetch, merge-base or diff to widensYes or
// widensNot, or drops why.
func TestWidensGitFailureBeforeTouchIsUnknown(t *testing.T) {
	pr := forge.PR{Number: 57, State: "OPEN", HeadRef: "feat", HeadSHA: "abc1234"}
	for _, step := range []string{"fetch", "merge-base", "diff"} {
		run := func(_ context.Context, _ time.Duration, _ string, args ...string) (string, int, error) {
			switch {
			case slices.Contains(args, step), slices.Contains(args, "cat-file"):
				return "", 128, nil
			case slices.Contains(args, "merge-base"):
				return "def5678\n", 0, nil
			}
			return "", 0, nil
		}
		if w, why := widens(context.Background(), run, "/r", "main", pr, hostconfig.Dispatch{}); w != widensUnknown || why == "" {
			t.Errorf("%s fails: %v %q, want widensUnknown with why", step, w, why)
		}
	}
}

// A head commit the clone already has is not fetched again. Red when widens fetches the head
// branch although cat-file finds the head commit.
func TestWidensSkipsFetchWhenHeadIsHere(t *testing.T) {
	clone, pr := widenRepo(t, tomlHuman, tomlPushAgent, "")
	decGit(t, clone, "fetch", "-q", "origin", "feat")
	var fetched bool
	real := workplace.ExecRunner()
	run := func(ctx context.Context, d time.Duration, name string, args ...string) (string, int, error) {
		fetched = fetched || slices.Contains(args, "fetch")
		return real(ctx, d, name, args...)
	}
	if w, _ := widens(context.Background(), run, clone, "main", pr, hostconfig.Dispatch{WorkflowPush: reviewed}); w != widensYes || fetched {
		t.Errorf("widens = %v, fetched %v; want widensYes without a fetch", w, fetched)
	}
}

// Red when withWidening measures a PR the tick does not merge this tick (another repository, a
// branch git must not see, a closed PR, a draft, a PR with checks pending), or stops setting the
// unknown flag and its report line on the PRs it measures (items and scheduled runs).
func TestWidensSkipsForeignPRs(t *testing.T) {
	var calls []string
	run := func(_ context.Context, _ time.Duration, _ string, args ...string) (string, int, error) {
		calls = append(calls, strings.Join(args, " "))
		return "", 0, errors.New("no git here")
	}
	ready := func(n int, ref string) forge.PR {
		return forge.PR{Number: n, State: "OPEN", HeadRef: ref, HeadSHA: "abc1234", Mergeable: "MERGEABLE", Checks: "SUCCESS"}
	}
	fork, bad, closed, draft, pending := ready(1, "fork"), ready(2, "-x"), ready(3, "old"), ready(6, "draft"), ready(7, "ci")
	fork.CrossRepo, closed.State, draft.Draft, pending.Checks = true, "CLOSED", true, "PENDING"
	in := dispatch.RepoInput{Snapshot: dispatch.Snapshot{
		Items: []dispatch.Item{{Issue: 1, PRs: []forge.PR{fork, bad, closed, draft, pending}}},
	}}
	repo := repoconfig.Repo{Slug: "o/r", Dir: "/r", DefaultBranch: "main"}
	var report strings.Builder
	tickEnv{Run: run}.withWidening(context.Background(), hostconfig.Dispatch{}, repo, &in, &report)
	if len(calls) != 0 {
		t.Errorf("git calls %q, want none for PRs the tick does not merge", calls)
	}
	for _, pr := range in.Snapshot.Items[0].PRs {
		if pr.WidensDecisions || pr.WideningUnknown {
			t.Errorf("PR #%d marked without a measurement", pr.Number)
		}
	}
	in.Snapshot.Items[0].PRs = append(in.Snapshot.Items[0].PRs, ready(4, "feat"))
	in.Snapshot.ScheduledPRs = map[string][]forge.PR{"job": {ready(5, "job")}}
	tickEnv{Run: run}.withWidening(context.Background(), hostconfig.Dispatch{}, repo, &in, &report)
	own, job := in.Snapshot.Items[0].PRs[5], in.Snapshot.ScheduledPRs["job"][0]
	if !own.WideningUnknown || own.WidensDecisions || !job.WideningUnknown || job.WidensDecisions {
		t.Errorf("own PRs with a failing git: %+v, %+v, want both unknown, not widening", own, job)
	}
	if !strings.Contains(report.String(), "PR #4") || !strings.Contains(report.String(), "no merge this tick") {
		t.Errorf("report = %q, want a line for PR #4", report.String())
	}
}

// The tick measures the open PR of an item before it decides: a PR that touches lighthouse.toml
// at a head whose file does not read reaches decide as widening. Red when gatherRepo stops
// calling withWidening.
func TestTickMarksWideningPR(t *testing.T) {
	dir := repoDir(t, completeRepo)
	env, db := tickFixture(t, dir)
	srv, _ := startable(t, &env)
	head := strings.Repeat("c", 40)
	pr := map[string]any{"number": 30, "state": "OPEN", "isDraft": false, "mergeable": "MERGEABLE",
		"headRefOid": head, "headRefName": "issue-7-issue", "statusCheckRollup": map[string]any{"state": "SUCCESS"},
		"url": "https://github.com/o/r/pull/30"}
	srv.BoardNodes = []map[string]any{boardNode("I7", "c1", issueContent(7, "Issue", map[string]any{
		"closedByPullRequestsReferences": map[string]any{"nodes": []any{pr}},
	}))}
	srv.Branches = map[string][]map[string]any{"issue-7-issue": {pr}}
	base := env.Run
	env.Run = func(ctx context.Context, d time.Duration, name string, args ...string) (string, int, error) {
		joined := strings.Join(args, " ")
		switch {
		case strings.Contains(joined, " diff --name-only "):
			return "lighthouse.toml\n", 0, nil
		case strings.Contains(joined, "rev-parse --verify -q "+head):
			return "", 1, nil
		}
		return base(ctx, d, name, args...)
	}
	conn := openStore(t, db)
	ctx := context.Background()
	if _, err := runs.Take(ctx, conn, runs.Claim{Repo: "o/r", Issue: 7, Mode: "start", Trigger: "handoff",
		TriggerKey: "start:7", Branch: "issue-7-issue", Now: t0.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	repo, err := repoconfig.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var errOut strings.Builder
	in, _, _, err := gatherRepo(ctx, env, conn, hostconfig.Dispatch{}, hostFacts{}, repo, botForge(t, env, repo), &errOut)
	if err != nil || in == nil || len(in.Snapshot.Items) != 1 {
		t.Fatalf("gatherRepo = %v, %v\n%s", in, err, errOut.String())
	}
	prs := in.Snapshot.Items[0].PRs
	if len(prs) == 0 || !prs[0].WidensDecisions {
		t.Errorf("PRs = %+v, want PR #30 widening", prs)
	}
}

const (
	tomlAdoptReflect = "[decisions.adopt]\ndecider = \"agent\"\nkinds = [\"reflect\"]\n"
	tomlAdoptBoth    = "[decisions.adopt]\ndecider = \"agent\"\nkinds = [\"reflect\", \"architecture-scan\"]\n"
)

// adoptJudgeCfg is a host with only [dispatch.judges.adopt] and no shared question judge.
var adoptJudgeCfg = hostconfig.Dispatch{Judges: map[string]*hostconfig.QuestionJudge{"adopt": {}}}

func measureWidensCfg(t *testing.T, cfg hostconfig.Dispatch, baseToml, headToml string) bool {
	t.Helper()
	clone, pr := widenRepo(t, baseToml, headToml, "")
	w, _ := widens(context.Background(), workplace.ExecRunner(), clone, "main", pr, cfg)
	return w == widensYes
}

// Red when the measure takes cfg.QuestionJudge instead of cfg.JudgeOf(point): a PR then turns
// adopt on without the human decisions-change question, or a larger kinds set slips through.
func TestWidensUsesJudgeOf(t *testing.T) {
	if !measureWidensCfg(t, adoptJudgeCfg, "[project]\nlanguage = \"nl\"\n", tomlAdoptReflect) {
		t.Error("adopt human -> agent with only a point judge: false, want true")
	}
	if !measureWidensCfg(t, adoptJudgeCfg, tomlAdoptReflect, tomlAdoptBoth) {
		t.Error("adopt agent with more kinds: false, want true")
	}
	if measureWidensCfg(t, adoptJudgeCfg, tomlAdoptBoth, tomlAdoptReflect) {
		t.Error("adopt agent with fewer kinds: true, want false")
	}
}

// Red when a per-kind merge-auto change to rule is not counted as widening.
func TestMergeAutoPerKindRuleWidens(t *testing.T) {
	base := "[project]\nlanguage = \"nl\"\n"
	head := base + "\n[decisions.merge-auto.dependabot]\ndecider = \"rule\"\n"
	if !measureWidens(t, base, head, "") {
		t.Error("merge-auto.dependabot human -> rule: false, want true")
	}
	if measureWidens(t, head, base, "") {
		t.Error("merge-auto.dependabot rule -> human: true, want false")
	}
	human := base + "\n[decisions.merge-auto.dependabot]\ndecider = \"human\"\n"
	if !measureWidens(t, human, head, "") {
		t.Error("merge-auto.dependabot explicit human -> rule: false, want true")
	}
}
