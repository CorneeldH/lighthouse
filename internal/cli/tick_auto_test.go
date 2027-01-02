package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const tomlAutoDependabotRule = "[decisions.merge-auto.dependabot]\ndecider = \"rule\"\n"

// autoOriginRunner answers the reads of lighthouse.toml on origin/main with originToml ("" is no
// file) and every other command as base does.
func autoOriginRunner(base func(context.Context, time.Duration, string, ...string) (string, int, error),
	originToml string) func(context.Context, time.Duration, string, ...string) (string, int, error) {
	return func(ctx context.Context, d time.Duration, name string, args ...string) (string, int, error) {
		joined := strings.Join(args, " ")
		switch {
		case originToml != "" && strings.HasSuffix(joined, "cat-file -e origin/main:lighthouse.toml"):
			return "", 0, nil
		case originToml != "" && strings.HasSuffix(joined, "show origin/main:lighthouse.toml"):
			return originToml, 0, nil
		}
		return base(ctx, d, name, args...)
	}
}

// autoGather runs gatherRepo for a repo with [ci] bot_login whose origin/main holds originToml and
// whose forge has one open, green Dependabot PR #41 without a run, with a stored decision on its
// head.
func autoGather(t *testing.T, originToml string) (*dispatch.RepoInput, int) {
	t.Helper()
	// config.Load, the reader of [ci] bot_login, wants every status option the board uses.
	toml := strings.Replace(completeRepo, `"To do" = "t1"`, "\"To do\" = \"t1\"\n\"In progress\" = \"p1\"\n\"Done\" = \"d1\"", 1)
	dir := repoDir(t, toml+"\n[ci]\nbot_login = \"paia-bot[bot]\"\n")
	env, db := tickFixture(t, dir)
	srv, _ := startable(t, &env)
	head := strings.Repeat("d", 40)
	srv.OpenPullNodes = []map[string]any{{"number": 41, "state": "OPEN", "mergeable": "MERGEABLE", "headRefOid": head,
		"headRefName": "dependabot/go_modules/x-1.2", "baseRefName": "main", "author": "dependabot[bot]",
		"statusCheckRollup": map[string]any{"state": "SUCCESS"}}}
	env.Run = autoOriginRunner(env.Run, originToml)
	conn := openStore(t, db)
	ctx := context.Background()
	stored := store.PRDecision{Repo: "o/r", PR: 41, Head: head, Point: decision.PointMergeAuto, Kind: string(decision.KindDependabot),
		Decision: decision.Decision{Point: decision.PointMergeAuto, Answer: decision.AnswerYes}, At: t0}
	if err := store.PutPRDecision(ctx, conn, stored); err != nil {
		t.Fatal(err)
	}
	repo, err := repoconfig.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var errOut strings.Builder
	in, _, _, err := gatherRepo(ctx, env, conn, hostconfig.Dispatch{}, hostFacts{}, repo, botForge(t, env, repo), &errOut)
	if err != nil || in == nil {
		t.Fatalf("gatherRepo = %v, %v\n%s", in, err, errOut.String())
	}
	return in, srv.Count("/repos/o/r/pulls")
}

// A Dependabot PR without a run goes from the forge to RepoInput: as an automatic PR with its
// author and comments, with its stored decision and the bot logins, under the merge-auto deciders
// of origin/main (the autoDeciders fill). Red when the tick drops any link of that chain.
func TestTickFollowsDependabotPRToRepoInput(t *testing.T) {
	in, _ := autoGather(t, tomlAutoDependabotRule)
	prs := in.Snapshot.AutoPRs
	if len(prs) != 1 || prs[0].Author != "dependabot[bot]" || prs[0].Checks != "SUCCESS" {
		t.Fatalf("AutoPRs = %+v, want the green Dependabot PR #41", prs)
	}
	if d, ok := in.PRDecisions[dispatch.PRKey{PR: 41, Head: prs[0].HeadSHA}]; !ok || d.Decision.Answer != decision.AnswerYes {
		t.Errorf("PRDecisions = %+v, want the stored yes on #41", in.PRDecisions)
	}
	if in.AutoDeciders[decision.KindDependabot] != decision.KindRule {
		t.Errorf("AutoDeciders = %v, want dependabot rule from origin/main", in.AutoDeciders)
	}
	_, read := in.Snapshot.AutoPRComments[41]
	if want := (decision.BotIdentities{CIBot: "paia-bot[bot]", Operator: "lh-bot"}); in.Bots != want || !read {
		t.Errorf("Bots = %+v, comments of #41 read %v; want %+v and read", in.Bots, read, want)
	}
}

// Without [decisions.merge-auto] on origin/main the tick lists no open PRs at all: merge-auto
// cannot touch one. Red when the gate of withAutoPRs is gone.
func TestTickListsNoOpenPRsWithoutMergeAuto(t *testing.T) {
	in, lists := autoGather(t, "")
	if len(in.Snapshot.AutoPRs) != 0 || lists != 0 {
		t.Errorf("AutoPRs %+v, %d list calls; want none", in.Snapshot.AutoPRs, lists)
	}
}

// The widening and the [merge] ordered_paths of an automatic PR are measured like those of an
// item's PR, and a measurement that cannot tell holds the fingerprint (mustRegather). Red when
// withWidening, withOrder or mustRegather leave Snapshot.AutoPRs out.
func TestWidenAndOrderMeasureAutoPRs(t *testing.T) {
	failing := func(context.Context, time.Duration, string, ...string) (string, int, error) {
		return "", 128, nil
	}
	ready := forge.PR{Number: 41, State: "OPEN", HeadRef: "dependabot/go/x", HeadSHA: "abc1234", Mergeable: "MERGEABLE",
		Checks: "SUCCESS"}
	in := dispatch.RepoInput{Snapshot: dispatch.Snapshot{AutoPRs: []forge.PR{ready}}}
	repo := repoconfig.Repo{Slug: "o/r", Dir: "/r", DefaultBranch: "main", OrderedPaths: []string{migrationsDir + "/"}}
	var report strings.Builder
	env := tickEnv{Run: failing}
	env.withWidening(context.Background(), hostconfig.Dispatch{}, repo, &in, &report)
	env.withOrder(context.Background(), repo, &in, &report)
	if got := in.Snapshot.AutoPRs[0]; !got.WideningUnknown || !got.OrderUnknown {
		t.Errorf("AutoPR after measuring = %+v, want widening and order unknown", got)
	}
	if !mustRegather(dispatch.Pre{}, in) {
		t.Error("mustRegather = false with an unknown measurement of an automatic PR")
	}
}
