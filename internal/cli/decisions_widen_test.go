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
	return widens(context.Background(), workplace.ExecRunner(), clone, "main", pr, reviewed)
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

// Red when widens maps an unreadable head lighthouse.toml, or a fault in one of its points, to
// false (the defaults) instead of true.
func TestWidensUnreadableHeadCounts(t *testing.T) {
	if !measureWidens(t, tomlMergeRule, "[decisions\n", "") {
		t.Error("invalid TOML on head: false, want true")
	}
	if !measureWidens(t, tomlMergeRule, tomlMergeRule+"\n[decisions.x]\ndecider = \"rule\"\n", "") {
		t.Error("[decisions.x] on head: false, want true")
	}
}

// Red when widens reads a failed git call (fetch, merge-base, diff) as "untouched" instead of true.
func TestWidensGitFailureCounts(t *testing.T) {
	pr := forge.PR{Number: 57, State: "OPEN", HeadRef: "feat", HeadSHA: "abc1234"}
	for _, step := range []string{"fetch", "merge-base", "diff"} {
		run := func(_ context.Context, _ time.Duration, _ string, args ...string) (string, int, error) {
			if slices.Contains(args, step) {
				return "", 128, nil
			}
			if slices.Contains(args, "merge-base") {
				return "def5678\n", 0, nil
			}
			return "", 0, nil
		}
		if !widens(context.Background(), run, "/r", "main", pr, nil) {
			t.Errorf("%s fails: false, want true", step)
		}
	}
}

// Red when withWidening measures a PR the tick never merges (another repository, a branch git
// must not see, a closed PR), or stops setting the flag on the PRs it measures (items and
// scheduled runs).
func TestWidensSkipsForeignPRs(t *testing.T) {
	var calls []string
	run := func(_ context.Context, _ time.Duration, _ string, args ...string) (string, int, error) {
		calls = append(calls, strings.Join(args, " "))
		return "", 0, errors.New("no git here")
	}
	in := dispatch.RepoInput{Snapshot: dispatch.Snapshot{
		Items: []dispatch.Item{{Issue: 1, PRs: []forge.PR{
			{Number: 1, State: "OPEN", HeadRef: "fork", HeadSHA: "abc1234", CrossRepo: true},
			{Number: 2, State: "OPEN", HeadRef: "-x", HeadSHA: "abc1234"},
			{Number: 3, State: "CLOSED", HeadRef: "old", HeadSHA: "abc1234"},
		}}},
	}}
	repo := repoconfig.Repo{Slug: "o/r", Dir: "/r", DefaultBranch: "main"}
	tickEnv{Run: run}.withWidening(context.Background(), hostconfig.Dispatch{}, repo, &in)
	if len(calls) != 0 {
		t.Errorf("git calls %q, want none for foreign PRs", calls)
	}
	for _, pr := range in.Snapshot.Items[0].PRs {
		if pr.WidensDecisions {
			t.Errorf("PR #%d marked widening without a measurement", pr.Number)
		}
	}
	in.Snapshot.Items[0].PRs = append(in.Snapshot.Items[0].PRs, forge.PR{Number: 4, State: "OPEN", HeadRef: "feat", HeadSHA: "abc1234"})
	in.Snapshot.ScheduledPRs = map[string][]forge.PR{"job": {{Number: 5, State: "OPEN", HeadRef: "job", HeadSHA: "abc1234"}}}
	tickEnv{Run: run}.withWidening(context.Background(), hostconfig.Dispatch{}, repo, &in)
	if !in.Snapshot.Items[0].PRs[3].WidensDecisions || !in.Snapshot.ScheduledPRs["job"][0].WidensDecisions {
		t.Errorf("own PRs with a failing git: %+v, %+v, want both widening", in.Snapshot.Items[0].PRs[3], in.Snapshot.ScheduledPRs["job"][0])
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
