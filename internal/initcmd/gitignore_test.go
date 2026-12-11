package initcmd

import (
	"github.com/BurntSushi/toml"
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
	write(t, root, ".gitignore", ".claude/\n.lighthouse/work/\n")
	r := run(t, root, "", all(yes))
	if r.code != 0 {
		t.Fatalf("init: %s", r.err)
	}
	if got := read(t, root, ".gitignore"); got != ".claude/\n.lighthouse/work/\n" {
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

// loadPaths reads [paths] of lighthouse.toml in root.
func loadPaths(t *testing.T, root string) map[string]string {
	t.Helper()
	var v struct {
		Paths map[string]string `toml:"paths"`
	}
	if _, err := toml.Decode(read(t, root, "lighthouse.toml"), &v); err != nil {
		t.Fatalf("lighthouse.toml: %v", err)
	}
	return v.Paths
}

func TestInitSetsWorkPathsAndIgnoreRule(t *testing.T) {
	root := newRepo(t)
	write(t, root, "lighthouse.toml", "# my comment\n[project]\nlanguage = \"nl\"\n\n[paths]\nlabels = \"x.md\"\n")
	initYes(t, root)
	r := run(t, root, "", all(yes, upgrade))
	if r.code != 0 {
		t.Fatalf("upgrade: %s", r.err)
	}
	p := loadPaths(t, root)
	if p["specs"] != ".lighthouse/work/specs" || p["plans"] != ".lighthouse/work/plans" {
		t.Errorf("paths = %v", p)
	}
	if p["labels"] != "x.md" {
		t.Errorf("paths.labels changed: %v", p)
	}
	if got := read(t, root, "lighthouse.toml"); !strings.HasPrefix(got, "# my comment\n[project]\nlanguage = \"nl\"\n") {
		t.Errorf("rest of lighthouse.toml touched:\n%s", got)
	}
	if got := read(t, root, ".gitignore"); !strings.Contains(got, "\n/.lighthouse/work/\n") {
		t.Errorf(".gitignore lacks the work rule:\n%s", got)
	}
	if err := exec.Command("git", "-C", root, "check-ignore", "-q", ".lighthouse/work/specs/x.md").Run(); err != nil {
		t.Errorf("git does not ignore the work directory: %v", err)
	}
}

func TestInitKeepsExistingPathsValues(t *testing.T) {
	root := newRepo(t)
	write(t, root, "lighthouse.toml", "[paths]\nspecs = \"notes/my-specs\"\n")
	initYes(t, root)
	run(t, root, "", all(yes, upgrade))
	p := loadPaths(t, root)
	if p["specs"] != "notes/my-specs" || p["plans"] != ".lighthouse/work/plans" {
		t.Errorf("paths = %v", p)
	}
}

func TestInitIsIdempotent(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	run(t, root, "", all(yes, upgrade))
	before := snapshot(t, root)
	r := run(t, root, "", all(yes, upgrade))
	if r.code != 0 || !strings.Contains(r.out, "No changes.") {
		t.Errorf("second upgrade rc %d:\n%s%s", r.code, r.out, r.err)
	}
	if !sameSnapshot(before, snapshot(t, root)) {
		t.Error("files changed on the second run")
	}
	if n := strings.Count(read(t, root, ".gitignore"), "/.lighthouse/work/"); n != 1 {
		t.Errorf("work rule appears %d times", n)
	}
}

func TestInitLeavesRestOfLighthouseDirTracked(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	run(t, root, "", all(yes, upgrade))
	if err := exec.Command("git", "-C", root, "check-ignore", "-q", ".lighthouse/headings.toml").Run(); err == nil {
		t.Error("git ignores .lighthouse/headings.toml")
	}
}
