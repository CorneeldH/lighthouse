package settingspr

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

func (f *fixture) createPR() (PRInfo, error) {
	return CreatePR(context.Background(), f.deps, f.repo)
}

func mustCreatePR(t *testing.T, f *fixture) PRInfo {
	t.Helper()
	pr, err := f.createPR()
	if err != nil {
		t.Fatalf("CreatePR: %v", err)
	}
	return pr
}

// AC "two changes, one branch, one PR": red when CreatePR opens a PR per change, or names it
// otherwise.
func TestTwoSetsOneCreatePROneNewPR(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	mustSet(t, f, LayerProject, "controller.spec_review", true)
	pr := mustCreatePR(t, f)
	if pr.Number != 42 || pr.State != "OPEN" || pr.URL == "" {
		t.Errorf("PRInfo = %+v, want #42 open with a URL", pr)
	}
	created := f.forge.createdPRs()
	if len(created) != 1 {
		t.Fatalf("NewPR calls = %d, want 1", len(created))
	}
	mustNewPR(t, created[0], "chore(settings): 2 settings",
		"`project.language`", "`\"nl\"`", "`controller.spec_review`", "`true`", "|---|---|---|")
	f.mustCommits(roundA, "2")
	f.mustBePushed(roundA)
	if c, _ := f.deps.Status.Get("owner/repo"); c.PR == nil || c.PR.Number != 42 {
		t.Errorf("status cache PR = %+v, want #42", c.PR)
	}
}

// mustNewPR checks the title, head, base and body of a NewPR of round A: the body starts with
// No issue: and holds every text of want.
func mustNewPR(t *testing.T, got forge.NewPR, title string, want ...string) {
	t.Helper()
	if got.Title != title || got.Head != roundA || got.Base != "main" {
		t.Errorf("NewPR = %+v, want title %q", got, title)
	}
	if !strings.HasPrefix(got.Body, "No issue: ") {
		t.Errorf("body does not start with No issue:\n%s", got.Body)
	}
	for _, w := range want {
		if !strings.Contains(got.Body, w) {
			t.Errorf("body lacks %s:\n%s", w, got.Body)
		}
	}
}

// mustBePushed checks that origin has branch at the local commit.
func (f *fixture) mustBePushed(branch string) {
	f.t.Helper()
	if local, remote := f.sha("refs/heads/"+branch), f.remoteSHA(branch); local != remote {
		f.t.Errorf("local %s, origin %s: not pushed", local, remote)
	}
}

// Red when one change gets the count title, or the body is in another language than the repo.
func TestCreatePRSingleTitle(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	mustCreatePR(t, f)
	got := f.forge.createdPRs()[0]
	if got.Title != `chore(settings): project.language = "nl"` {
		t.Errorf("title = %q", got.Title)
	}
	if !strings.HasPrefix(got.Body, "No issue: instellingen gewijzigd vanuit lighthouse serve\n") {
		t.Errorf("body is not in the language of the round (nl):\n%s", got.Body)
	}
}

// AC "another pack, no PR": red when CreatePR reaches the forge or pushes with a differing pack.
func TestCreatePRDifferingPackCallsNoForge(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	f.deps.Packs = differingPacks(t)
	if _, err := f.createPR(); code(err) != 409 {
		t.Fatalf("err = %v, want 409", err)
	}
	if n := len(f.forge.createdPRs()); n != 0 {
		t.Errorf("NewPR calls = %d, want 0", n)
	}
	if f.originHas(roundA) {
		t.Error("the round was pushed")
	}
	f.mustBeClean(f.wt())
	if f.wtBranch() != roundA {
		t.Error("the worktree left its branch")
	}
}

// shiftBase pushes a commit to origin/main from another clone; with edit it also changes
// lighthouse.toml there.
func shiftBase(t *testing.T, f *fixture, edit func(text string) string) {
	t.Helper()
	other := f.clone()
	if err := os.WriteFile(filepath.Join(other, "base.txt"), []byte("moved\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		path := filepath.Join(other, "lighthouse.toml")
		if err := os.WriteFile(path, []byte(edit(readRel(t, other, "lighthouse.toml"))), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitT(t, other, "add", "-A")
	gitT(t, other, "commit", "-q", "-m", "base moves")
	gitT(t, other, "push", "-q", "origin", "main")
}

// Red when an unpushed round is merged or left on the old base instead of rebuilt.
func TestCreatePRRebuildsRoundOnShiftedBaseNotPushed(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	mustSet(t, f, LayerProject, "controller.spec_review", true)
	shiftBase(t, f, nil)
	mustCreatePR(t, f)
	f.git(f.root, "fetch", "-q", "origin")
	if _, code, _ := workplace.ExecRunner()(context.Background(), time.Minute, "git", "-C", f.root, "merge-base", "--is-ancestor", "origin/main", roundA); code != 0 {
		t.Fatal("the round does not hold the new origin/main")
	}
	f.mustCommits(roundA, "2")
	if merges := f.git(f.root, "rev-list", "--merges", "origin/main.."+roundA); merges != "" {
		t.Errorf("the rebuilt round has merge commits: %s", merges)
	}
	trailers := f.git(f.wt(), "log", "--format=%(trailers:key=Lighthouse-Setting,valueonly)", "origin/main..HEAD")
	if want := "lighthouse.toml controller.spec_review=true\n\nlighthouse.toml project.language=\"nl\""; trailers != want {
		t.Errorf("trailers = %q, want %q", trailers, want)
	}
	if local, remote := f.sha("refs/heads/"+roundA), f.remoteSHA(roundA); local != remote {
		t.Errorf("local %s, origin %s", local, remote)
	}
}

// pushedRound makes round A and pushes it without a PR.
func pushedRound(t *testing.T, f *fixture) string {
	t.Helper()
	firstRound(t, f)
	f.git(f.wt(), "push", "-q", "origin", roundA)
	return f.sha("refs/heads/" + roundA)
}

// Red when a pushed round is rebased instead of merged.
func TestCreatePRMergesShiftedBaseWhenPushed(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	pushed := pushedRound(t, f)
	shiftBase(t, f, nil)
	mustCreatePR(t, f)
	f.git(f.root, "fetch", "-q", "origin")
	if got := f.git(f.root, "rev-list", "--count", "--merges", "origin/main.."+roundA); got != "1" {
		t.Errorf("merge commits = %s, want 1", got)
	}
	if _, code, _ := workplace.ExecRunner()(context.Background(), time.Minute, "git", "-C", f.root, "merge-base", "--is-ancestor", pushed, roundA); code != 0 {
		t.Error("the pushed commit is no longer on the round: it was rewritten")
	}
	if local, remote := f.sha("refs/heads/"+roundA), f.remoteSHA(roundA); local != remote {
		t.Errorf("local %s, origin %s", local, remote)
	}
	f.mustBeClean(f.wt())
}

// Red when a conflicting merge is left half-done, moves the branch, or answers another code.
func TestCreatePRMergesShiftedBaseWhenPushedConflictAbortsAnd409(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	pushed := pushedRound(t, f)
	shiftBase(t, f, func(text string) string {
		line := text[strings.Index(text, "language = "):]
		line = line[:strings.Index(line, "\n")]
		return strings.Replace(text, line, line+" # base", 1)
	})
	_, err := f.createPR()
	if code(err) != 409 || !strings.Contains(err.Error(), "lighthouse.toml") {
		t.Fatalf("err = %v, want 409 naming lighthouse.toml", err)
	}
	if got := f.sha("refs/heads/" + roundA); got != pushed {
		t.Errorf("branch at %s, want %s", got, pushed)
	}
	f.mustBeClean(f.wt())
	if n := len(f.forge.createdPRs()); n != 0 {
		t.Errorf("NewPR calls = %d, want 0", n)
	}
}

// Red when CreatePR opens a second PR beside the open one, or leaves commits unpushed.
func TestCreatePRExistingOpenPRPushesAndReturnsIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	pushedOpenRound(t, f)
	f.forge.setHeads()
	mustSet(t, f, LayerProject, "controller.spec_review", true)
	f.forge.setHeads(forge.PullHead{Number: 5, State: "OPEN", HeadRef: roundA})
	pr := mustCreatePR(t, f)
	if pr.Number != 5 || pr.State != "OPEN" {
		t.Errorf("PRInfo = %+v, want #5 open", pr)
	}
	if n := len(f.forge.createdPRs()); n != 0 {
		t.Errorf("NewPR calls = %d, want 0", n)
	}
	if local, remote := f.sha("refs/heads/"+roundA), f.remoteSHA(roundA); local != remote {
		t.Errorf("local %s, origin %s: not pushed", local, remote)
	}
}

// Red when a refused workflow push gets the generic reason, opens a PR or loses the round.
func TestCreatePRWorkflowPushRefusedGivesOwnReason(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	before := f.sha("refs/heads/" + roundA)
	run := workplace.ExecRunner()
	f.deps.Run = func(ctx context.Context, timeout time.Duration, name string, args ...string) (string, int, error) {
		if slices.Contains(args, "push") {
			return "To origin\n!\tHEAD:refs/heads/" + roundA + "\t[remote rejected] (refusing to allow an OAuth App to create or update workflow `.github/workflows/ci.yml` without `workflow` scope)\nDone\n", 1, nil
		}
		return run(ctx, timeout, name, args...)
	}
	_, err := f.createPR()
	if code(err) != 502 || !strings.Contains(err.Error(), ".github/workflows/") {
		t.Fatalf("err = %v, want 502 about .github/workflows/", err)
	}
	if n := len(f.forge.createdPRs()); n != 0 {
		t.Errorf("NewPR calls = %d, want 0", n)
	}
	if got := f.sha("refs/heads/" + roundA); got != before || f.wtBranch() != roundA {
		t.Errorf("round moved: %s, want %s", got, before)
	}
	f.mustBeClean(f.wt())
}

// Red when CreatePR opens a PR for nothing.
func TestCreatePRWithoutRoundIs409(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if _, err := f.createPR(); code(err) != 409 {
		t.Fatalf("err = %v, want 409", err)
	}
	if _, err := os.Stat(f.wt()); !os.IsNotExist(err) {
		t.Errorf("CreatePR made a worktree: %v", err)
	}
}

// Carry-forward of #873 T6: red when Set with an open PR pushes without origin/<default>.
func TestSetWithOpenPRMergesShiftedBaseBeforePush(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	pushedOpenRound(t, f)
	shiftBase(t, f, nil)
	mustSet(t, f, LayerProject, "controller.spec_review", true)
	f.git(f.root, "fetch", "-q", "origin")
	if _, code, _ := workplace.ExecRunner()(context.Background(), time.Minute, "git", "-C", f.root, "merge-base", "--is-ancestor", "origin/main", "origin/"+roundA); code != 0 {
		t.Error("the pushed round does not hold the new origin/main")
	}
	f.mustBeClean(f.wt())
}

// Red when the rebuild of an unpushed round on a moved base silently drops a commit without a
// Lighthouse-Setting trailer instead of refusing (409) with that commit, or moves the branch.
func TestCreatePRRebuildRefusesCommitWithoutTrailer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	if err := os.WriteFile(filepath.Join(f.wt(), "by-hand.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.git(f.wt(), "add", "by-hand.txt")
	f.git(f.wt(), "commit", "-q", "-m", "by hand")
	byHand := f.git(f.wt(), "rev-parse", "--short", "HEAD")
	before := f.sha("refs/heads/" + roundA)
	shiftBase(t, f, nil)

	_, err := f.createPR()
	if code(err) != 409 || !strings.Contains(err.Error(), byHand+" by hand") {
		t.Fatalf("err = %v, want 409 naming %s", err, byHand)
	}
	if f.sha("refs/heads/"+roundA) != before {
		t.Error("the round moved")
	}
	if f.originHas(roundA) {
		t.Error("the round was pushed")
	}
	f.mustBeClean(f.wt())
}
