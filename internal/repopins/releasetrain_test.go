package repopins

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const trainFile = "release-train.yml"

// A push trigger on release/* runs the frozen copy of the train from the release branch, so a fix
// of the release logic would need a cherry-pick and a new rc; without the cron and the dispatch the
// train never starts. A milestone trigger would bring back a release that waits for a person.
func TestTrainTriggers(t *testing.T) {
	on := onBlock(t, workflow(t, "release-train.yml"))
	mustContain(t, "release-train.yml on:", on, "schedule:", "workflow_dispatch:")
	mustNotContain(t, "release-train.yml on:", on, "push", "pull_request", "milestone")
	mustMatch(t, "release-train.yml on:", on, `(?s)action:.*options: \[split, reconcile, release\]`)
	mustMatch(t, "release-train.yml on:", on, `(?s)kind:.*options: \[minor, major\]`)
	mustContain(t, "release-train.yml", workflow(t, "release-train.yml"), "group: release-train", "cancel-in-progress: false")
}

// A train that takes its logic from the release branch uses the version frozen at the split.
func TestTrainChecksOutLogicFromMain(t *testing.T) {
	text := workflow(t, "release-train.yml")
	for _, name := range []string{"split", "plan"} {
		checkout := stepUsing(t, jobOf(t, "release-train.yml", name), "actions/checkout@")
		mustMatch(t, name+" checkout", checkout, `^\s+ref: main\s*$`)
	}
	pr := jobOf(t, "release-train.yml", "pr")
	var logic, branch string
	for _, s := range steps(pr) {
		switch {
		case strings.Contains(s, "path: logic"):
			logic = s
		case strings.Contains(s, "path: branch"):
			branch = s
		}
	}
	mustMatch(t, "pr logic checkout", logic, `^\s+ref: main\s*$`)
	mustMatch(t, "pr branch checkout", branch, `^\s+ref: \$\{\{ matrix\.branch \}\}\s*$`)
	// The Go code that decides always runs from the checkout of main.
	mustContain(t, "pr", pr, `cd "$GITHUB_WORKSPACE/logic" && go run ./ci/changelog`)
	mustNotContain(t, "release-train.yml", text, "ref: release/")
}

// A release PR opened with GITHUB_TOKEN starts no CI run and can never merge; the token is that of
// the GitHub App of `[ci]`, and the PR is made with it.
func TestTrainOpensPRsWithBotToken(t *testing.T) {
	pr := jobOf(t, "release-train.yml", "pr")
	mustContain(t, "pr job", pr, "actions/create-github-app-token@",
		"client-id: ${{ vars.PAIA_BOT_CLIENT_ID }}", "private-key: ${{ secrets.PAIA_BOT_PRIVATE_KEY }}",
		"GH_TOKEN: ${{ steps.app.outputs.token }}", "token: ${{ steps.app.outputs.token }}")
	mustNotContain(t, "pr job", pr, "github.token", "secrets.GITHUB_TOKEN")
	run := strings.Join(runBlocks(pr), "\n")
	mustContain(t, "pr run", run, "gh pr create", `--title "chore(release): $version"`, "--body-file")
	mustMatch(t, "pr run", run, `gh pr close`)
}

// The daily cut comes from the hourly schedule, not from a closed milestone: a split that still
// waits for a milestone or a `Release: ja` line never cuts on its own. `plan` runs after the cut,
// also when the cut was skipped, and the jobs behind `plan` must then still run.
func TestTrainSplitRunsOnScheduleNotOnMilestone(t *testing.T) {
	const where = "split job"
	split := jobOf(t, trainFile, "split")
	mustContain(t, where, split, "github.event_name == 'schedule'", "inputs.action == 'split'")
	mustNotContain(t, where, split, "milestone-release", "DESCRIPTION", "github.event.milestone", "git merge", "merge)")
	inOrder(t, where, split, "ci/changelog split", "git push origin")
	plan := jobOf(t, trainFile, "plan")
	mustContain(t, "plan job", plan, "needs: [split, split-rc]", "always()", "!cancelled()")
	for _, name := range []string{"plan", "pr", "tag-rc", "release"} {
		job := jobOf(t, trainFile, name)
		mustNotContain(t, "job "+name, job, "github.event.milestone")
		if name != "plan" {
			mustContain(t, "job "+name, job, "!cancelled()", "needs.plan.result == 'success'")
		}
	}
}

// A workflow or changelog command that still knows the milestone marker keeps a second way to
// release next to the daily train.
func TestTrainHasNoMilestoneMarker(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "ci", "changelog", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go files under ci/changelog: %v", err)
	}
	texts := map[string]string{trainFile: workflow(t, trainFile)}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		texts[f] = read(t, "ci", "changelog", filepath.Base(f))
	}
	for where, text := range texts {
		mustNotContain(t, where, text, "Release: ja", "milestone-release")
	}
}

// A release.yml that still releases on a push to main or on a schedule releases on a `fixed` merge
// again, which is what the new policy removes.
func TestReleaseHasNoPushOrScheduleTrigger(t *testing.T) {
	on := onBlock(t, workflow(t, "release.yml"))
	mustContain(t, "release.yml on:", on, "workflow_call:", "workflow_dispatch:")
	mustNotContain(t, "release.yml on:", on, "push", "schedule", "cron")
	mustMatch(t, "release.yml on:", on, `(?s)workflow_dispatch:\s*\n\s+inputs:\s*\n\s+branch:`)
	mustNotContain(t, "release.yml", workflow(t, "release.yml"), "--event", "--bump", "branches: [main]")
}

// A milestone release (vX.Y.0) that takes work merged after the rc was built ships code nobody
// soaked; a patch release has no rc and no such check.
func TestReleaseRefusesWhenParentIsNotTheRCSource(t *testing.T) {
	release := jobOf(t, "release.yml", "release")
	mustContain(t, "release job", release, `*.0)`, `git rev-parse HEAD^`, `"$tag-rc.$rc^"`, "something was merged after the soak")
	inOrder(t, "release job", release, "*.0)", "git rev-parse HEAD^", tagWithUI, "git push --atomic")
	mustMatch(t, "release job", release, `(?s)\*\.0\).*?exit 1.*?;;`)
}

// A sync folded into the tag step fails the release when main refuses the push; the sync stays a
// job of its own after the tag, with its own retry, and works only from the tag.
func TestReleaseSyncIsSeparateStep(t *testing.T) {
	sync := jobOf(t, "release.yml", "sync")
	mustMatch(t, "sync job", sync, `^    needs: \[resolve, release\]\s*$`)
	mustContain(t, "sync job", sync, "for attempt in 1 2 3", "go run ./ci/changelog sync", `refs/tags/${{ needs.resolve.outputs.version }}`,
		"git push origin HEAD:refs/heads/main", "contents: read")
	release := jobOf(t, "release.yml", "release")
	mustNotContain(t, "release job", release, "changelog sync", "refs/heads/main")
	inOrder(t, "sync job", sync, "git reset --hard origin/main", "go run ./ci/changelog sync", "git push origin HEAD:refs/heads/main")
	// build and sync do not wait for one another
	mustNotContain(t, "sync job", sync, "needs.build")
	mustNotContain(t, "build job", jobOf(t, "release.yml", "build"), "sync")
}

// A sync that pushes with the default token is refused by the ruleset of main: only the App may go
// around it. A called workflow sees no secrets of its own, so without the hand-over of the key only
// the normal route, the release train, fails.
func TestReleaseSyncPushesAsTheBypassApp(t *testing.T) {
	sync := jobOf(t, "release.yml", "sync")
	mustContain(t, "sync job", sync, "actions/create-github-app-token@",
		"client-id: ${{ vars.PAIA_BOT_CLIENT_ID }}", "private-key: ${{ secrets.PAIA_BOT_PRIVATE_KEY }}",
		"permission-contents: write")
	inOrder(t, "sync job", sync, "actions/create-github-app-token@", "actions/checkout@")
	// The token must sit in the checkout that the push uses, not in the one of the tag.
	for _, s := range steps(sync) {
		if strings.Contains(s, "ref: main") {
			mustContain(t, "checkout of main", s, "token: ${{ steps.app.outputs.token }}", "persist-credentials: true")
		}
	}
	mustContain(t, "sync job", sync, "token: ${{ steps.app.outputs.token }}")
	mustMatch(t, "release.yml on:", onBlock(t, workflow(t, "release.yml")),
		`(?s)workflow_call:.*secrets:\s*\n\s+PAIA_BOT_PRIVATE_KEY:\s*\n(?:\s+description: [^\n]+\n)?\s+required: true`)
	mustContain(t, "train release job", jobOf(t, trainFile, "release"),
		"PAIA_BOT_PRIVATE_KEY: ${{ secrets.PAIA_BOT_PRIVATE_KEY }}")
}

// A recovery dispatch without the branch input cannot repeat the release of a merged release PR
// that got no tag, and one that takes a tip which is no release commit tags the wrong thing.
func TestReleaseRecoveryDispatchTakesBranch(t *testing.T) {
	text := workflow(t, "release.yml")
	mustMatch(t, "release.yml", text, `(?s)workflow_dispatch:\s*\n\s+inputs:\s*\n\s+branch:\s*\n\s+description: [^\n]+\n\s+type: string\n\s+required: true`)
	resolve := jobOf(t, "release.yml", "resolve")
	mustContain(t, "resolve job", resolve, `^release/v[0-9]+\.[0-9]+$`, "not a chore(release) commit", "BRANCH: ${{ inputs.branch }}")
	// The tag is the version of the release commit on the tip, nothing else.
	mustMatch(t, "resolve job", resolve, `chore\\\(release\\\): v`)
	if regexp.MustCompile(`\$\{\{\s*inputs\.branch`).MatchString(strings.Join(runBlocks(text), "\n")) {
		t.Error("release.yml interpolates the branch input in a run script")
	}
	train := jobOf(t, "release-train.yml", "plan")
	mustContain(t, "plan job", train, "ACTION: ${{ inputs.action }}", "action release needs a branch")
}

// A release PR that CI turns red (it only removes fragments) can never merge; the exemption must
// hold for the bot's own PR only, not for any PR that picks a branch name.
func TestCIChangelogExemptsOnlyTheBotReleasePR(t *testing.T) {
	job := ciJob(t, "changelog")
	assertContains(t, "changelog", job, "release-bot/*)", `"$HEAD_REPO" = "$REPO"`,
		"HEAD_REPO: ${{ github.event.pull_request.head.repo.full_name }}",
		"TITLE: ${{ github.event.pull_request.title }}", `chore\(release\): v[0-9]+\.[0-9]+\.[0-9]+$`)
	inOrder(t, "changelog", job, "release-bot/*)", "go run ./ci/changelog check")
}

// A patch PR that a later fix overtakes ships the code without its entry; one the bot closed itself
// must not look closed by hand, or the next patch PR never opens.
func TestTrainClosesStalePRsAndMarksItsOwnClose(t *testing.T) {
	plan := jobOf(t, "release-train.yml", "plan")
	mustContain(t, "plan job", plan, `--pr-stale "$stale"`, `--pr-overtaken "$overtaken"`, "headRefOid", "release-train:auto-closed")
	pr := jobOf(t, "release-train.yml", "pr")
	mustContain(t, "pr job", pr, "<!-- release-train:auto-closed -->", "gh pr close")
	// on a released branch a PR closed by hand counts from the newest commit, not the newest tag
	mustContain(t, "plan job", plan, `git log -1 --format=%cI "origin/$branch"`)
}

// A branch whose release commit can never be tagged must not start a macOS run every hour.
func TestTrainDoesNotReleaseABlockedBranch(t *testing.T) {
	plan := jobOf(t, "release-train.yml", "plan")
	mustMatch(t, "plan job", plan, `(?s)blocked\)\s*\n\s+echo "::warning::`)
	mustMatch(t, "plan job", plan, `(?s)blocked\).*?;;`)
	if i, j := strings.Index(plan, "blocked)"), strings.Index(plan, "release-tip|recover)"); i >= 0 && j >= 0 && strings.Contains(plan[i:], "rel=") && strings.Index(plan[i:], "rel=") < strings.Index(plan[i:], ";;") {
		t.Error("the blocked case adds the branch to the release matrix")
	}
}

// The docs name the daily calver train: no milestone trigger is left, the version shape, the UTC
// day and the `Breaking:` convention that marks a breaking change in the changelog.
func TestDocsHaveNoMilestoneReleaseTrigger(t *testing.T) {
	const marker = "Release: " + "ja"
	releasing := read(t, "docs", "releasing.md")
	product := read(t, "docs", "architecture", "product.md")
	mustNotContain(t, "docs/releasing.md", releasing, marker, "merged into it")
	mustNotContain(t, "docs/architecture/product.md", product, marker)
	mustContain(t, "docs/releasing.md", releasing, "v0.JJMMDD.PATCH", "UTC day", "Breaking:")
}
