package settingspr

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/flock"
)

// Red when Set from a linked worktree (an issue worktree, where --show-toplevel is that worktree)
// takes another lock than the main checkout's, or builds a second settings worktree inside it.
func TestSetFromLinkedWorktreeUsesMainCheckoutRound(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	issue := filepath.Join(f.root, ".claude", "worktrees", "issue-1")
	f.git(f.root, "worktree", "add", "-q", "-b", "issue-1", issue)
	f.repo.Root = issue
	f.rands = []string{"abcd"}

	lockPath := filepath.Join(f.root, ".claude", "worktrees", "settings-serve.lock")
	lock, err := flock.TryLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.set(LayerProject, "project.language", "nl", false)(); code(err) != 409 {
		t.Errorf("Set with the main checkout's lock held: err = %v, want 409", err)
	}
	if err := flock.Release(lock); err != nil {
		t.Fatal(err)
	}

	mustSet(t, f, LayerProject, "project.language", "nl")
	if got := f.wtBranch(); got != roundA {
		t.Errorf("settings worktree of the main checkout on %q, want %q", got, roundA)
	}
	inner := filepath.Join(issue, ".claude", "worktrees", "settings-serve")
	if _, err := os.Stat(inner); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a second settings worktree exists inside the linked worktree: %v", err)
	}
}
