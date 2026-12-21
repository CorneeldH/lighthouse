package settingspr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// leftoverBranch fetches round O of another machine and makes it a local branch one commit behind
// origin, without a worktree: what a settings worktree removed by hand leaves behind.
func leftoverBranch(t *testing.T, f *fixture) {
	t.Helper()
	otherRound(t, f)
	f.git(f.root, "fetch", "-q", "origin", "+refs/heads/"+roundO+":refs/remotes/origin/"+roundO)
	f.git(f.root, "branch", "-q", "--no-track", roundO, "origin/"+roundO+"~1")
}

// Red when a takeover fails (or answers 500) because a local branch of the open PR's head already
// exists, or keeps that branch behind origin instead of on the head of the PR.
func TestSetTakeOverReusesLeftoverLocalBranch(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	leftoverBranch(t, f)
	f.forge.setHeads(forge.PullHead{Number: 7, State: "OPEN", HeadRef: roundO})
	mustSet(t, f, LayerProject, "project.language", "nl")
	if got := f.wtBranch(); got != roundO {
		t.Errorf("branch = %s, want %s", got, roundO)
	}
	f.mustCommits(roundO, "2")
	if local, remote := f.sha("refs/heads/"+roundO), f.remoteSHA(roundO); local != remote {
		t.Errorf("local %s, origin %s", local, remote)
	}
}

// Red when a takeover throws away commits of a leftover local branch that never reached origin.
func TestSetTakeOverRefusesLeftoverBranchWithUnpushedCommits(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	leftoverBranch(t, f)
	tmp := filepath.Join(t.TempDir(), "tmp")
	f.git(f.root, "worktree", "add", "-q", tmp, roundO)
	if err := os.WriteFile(filepath.Join(tmp, "mine.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.git(tmp, "add", "mine.txt")
	f.git(tmp, "commit", "-q", "-m", "only here")
	f.git(f.root, "worktree", "remove", tmp)
	before := f.sha("refs/heads/" + roundO)
	unpushed := f.git(f.root, "rev-parse", "--short", roundO)

	f.forge.setHeads(forge.PullHead{Number: 7, State: "OPEN", HeadRef: roundO})
	err := f.set(LayerProject, "project.language", "nl", false)()
	if code(err) != 409 || !strings.Contains(err.Error(), unpushed) {
		t.Fatalf("err = %v, want 409 naming %s", err, unpushed)
	}
	if f.sha("refs/heads/"+roundO) != before {
		t.Error("the leftover branch with unpushed commits moved")
	}
}

// Red when a settings worktree removed by hand (its registration left in .git/worktrees) blocks
// every next round.
func TestSetAfterWorktreeRemovedByHandStartsRound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	if err := os.RemoveAll(f.wt()); err != nil {
		t.Fatal(err)
	}
	f.rands = []string{"bcde"}
	mustSet(t, f, LayerProject, "controller.spec_review", true)
	if got := f.wtBranch(); got != roundB {
		t.Errorf("branch = %s, want %s", got, roundB)
	}
}
