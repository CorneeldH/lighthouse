package initcmd

import (
	"os/exec"
	"strings"
	"testing"
)

func TestInitIgnoresWorktreeRoot(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", all(yes))
	if r.code != 0 {
		t.Fatalf("init: %s", r.err)
	}
	if got := read(t, root, ".gitignore"); !strings.Contains(got, "/.claude/worktrees/\n") {
		t.Errorf(".gitignore lacks the worktree root:\n%s", got)
	}
	if err := exec.Command("git", "-C", root, "check-ignore", "-q", ".claude/worktrees/x").Run(); err != nil {
		t.Errorf("git does not ignore the worktree root: %v", err)
	}
	r = run(t, root, "", all(yes, upgrade))
	if r.code != 0 || !strings.Contains(r.out, "No changes.") {
		t.Errorf("upgrade rc %d, want No changes.:\n%s%s", r.code, r.out, r.err)
	}
}

func TestInitKeepsIgnoredWorktreeRoot(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".gitignore", ".claude/\n")
	r := run(t, root, "", all(yes))
	if r.code != 0 {
		t.Fatalf("init: %s", r.err)
	}
	if got := read(t, root, ".gitignore"); got != ".claude/\n" {
		t.Errorf(".gitignore changed although git already ignores the root:\n%s", got)
	}
}

func TestWorktreeIgnoreRule(t *testing.T) {
	for _, tc := range []struct{ name, root, want string }{
		{"default", "", "/.claude/worktrees/"},
		{"relative", "wt/trees", "/wt/trees/"},
		{"dot slash", "./wt", "/wt/"},
		{"absolute outside", "/tmp/elsewhere", ""},
		{"parent", "../wt", ""},
		{"repo itself", ".", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := worktreeIgnoreRule(tc.root); got != tc.want {
				t.Errorf("worktreeIgnoreRule(%q) = %q, want %q", tc.root, got, tc.want)
			}
		})
	}
}
