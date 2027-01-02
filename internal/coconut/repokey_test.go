package coconut

import (
	"context"
	"os/exec"
	"testing"
)

func TestRepoKeyIsTheSameForEveryCheckoutOfTheRemote(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	for dir, url := range map[string]string{first: "git@github.com:Acme/Widgets.git", second: "https://github.com/acme/widgets"} {
		for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", url}} {
			if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
	}
	const want = "github.com/acme/widgets"
	if a, b := RepoKey(context.Background(), first), RepoKey(context.Background(), second); a != want || b != want {
		t.Errorf("RepoKey = %q and %q, want %q for both", a, b, want)
	}
}

// At risk: a git call that outlives the 1s budget of the gate recorder.
func TestRepoKeyGivesUpWhenItsContextEnds(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "git@github.com:Acme/Widgets.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := RepoKey(ctx, dir); got != "" {
		t.Errorf("RepoKey with an ended context = %q, want empty", got)
	}
}

func TestRepoKeyIsEmptyWithoutAnOrigin(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if got := RepoKey(context.Background(), dir); got != "" {
		t.Errorf("RepoKey without origin = %q, want empty", got)
	}
}
