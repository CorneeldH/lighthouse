package settingspr

import (
	"context"
	"errors"
	"os"
	"testing"
)

// Red when Discard leaves the worktree or the branch, also with commits that never left.
func TestDiscardRemovesWorktreeAndBranch(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	f.deps.Status.Put("owner/repo", Cached{PackOK: true})
	if err := Discard(context.Background(), f.deps, f.repo); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f.wt()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worktree stays: %v", err)
	}
	if f.sha("refs/heads/"+roundA) != "" {
		t.Error("branch stays")
	}
	if s := mustRead(t, f, false); s.Branch.Exists {
		t.Errorf("Branch = %+v after Discard", s.Branch)
	}
}

// Red when Discard throws away the round of an open PR.
func TestDiscardRefusesWithOpenPR(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	pushedOpenRound(t, f)
	before := f.sha("refs/heads/" + roundA)
	if err := Discard(context.Background(), f.deps, f.repo); code(err) != 409 {
		t.Fatalf("err = %v, want 409", err)
	}
	if f.sha("refs/heads/"+roundA) != before || f.wtBranch() != roundA {
		t.Error("the round of the open PR was touched")
	}
}

// Red when Discard without a round fails, or without a checkout succeeds.
func TestDiscardEdges(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if err := Discard(context.Background(), f.deps, f.repo); err != nil {
		t.Errorf("without a round: %v, want nil", err)
	}
	if err := Discard(context.Background(), f.deps, Repo{Slug: "owner/repo"}); code(err) != 409 {
		t.Errorf("without a checkout: %v, want 409", err)
	}
}
