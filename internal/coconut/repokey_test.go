package coconut

import (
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
	if a, b := RepoKey(first), RepoKey(second); a != want || b != want {
		t.Errorf("RepoKey = %q and %q, want %q for both", a, b, want)
	}
}

func TestRepoKeyIsEmptyWithoutAnOrigin(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if got := RepoKey(dir); got != "" {
		t.Errorf("RepoKey without origin = %q, want empty", got)
	}
}
