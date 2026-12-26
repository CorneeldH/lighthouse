package initcmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/packs"
)

func excludeFile(t *testing.T, root string) string {
	t.Helper()
	dir, err := commonGitDir(root)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "info", "exclude")
}

func readExclude(t *testing.T, root string) string {
	t.Helper()
	b, err := os.ReadFile(excludeFile(t, root))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeExclude(t *testing.T, root, content string) {
	t.Helper()
	p := excludeFile(t, root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExcludeBlockKeepsUserLines(t *testing.T) {
	root := newRepo(t)
	writeExclude(t, root, "# mine\n*.swp\n")
	if err := reconcileExclude(root, []string{"/a", "/b/"}); err != nil {
		t.Fatal(err)
	}
	got := readExclude(t, root)
	want := "# mine\n*.swp\n# lighthouse:begin\n/a\n/b/\n# lighthouse:end\n"
	if got != want {
		t.Errorf("exclude = %q, want %q", got, want)
	}
	// A changed set replaces the block, the user lines stay.
	if err := reconcileExclude(root, []string{"/c"}); err != nil {
		t.Fatal(err)
	}
	want = "# mine\n*.swp\n# lighthouse:begin\n/c\n# lighthouse:end\n"
	if got := readExclude(t, root); got != want {
		t.Errorf("exclude = %q, want %q", got, want)
	}
}

func TestExcludeBlockIdempotent(t *testing.T) {
	root := newRepo(t)
	paths := []string{"/a", "/b/"}
	if err := reconcileExclude(root, paths); err != nil {
		t.Fatal(err)
	}
	first := readExclude(t, root)
	if err := reconcileExclude(root, paths); err != nil {
		t.Fatal(err)
	}
	if second := readExclude(t, root); second != first {
		t.Errorf("second run changed the file:\n%q\n%q", first, second)
	}
	if n := strings.Count(first, "# lighthouse:begin"); n != 1 {
		t.Errorf("%d begin markers, want 1", n)
	}
}

func TestExcludeMissingFileOrNoTrailingNewline(t *testing.T) {
	root := newRepo(t)
	if err := os.Remove(excludeFile(t, root)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := reconcileExclude(root, []string{"/a"}); err != nil {
		t.Fatalf("missing file: %v", err)
	}
	if got, want := readExclude(t, root), "# lighthouse:begin\n/a\n# lighthouse:end\n"; got != want {
		t.Errorf("missing file: exclude = %q, want %q", got, want)
	}

	writeExclude(t, root, "*.swp")
	if err := reconcileExclude(root, []string{"/a"}); err != nil {
		t.Fatal(err)
	}
	if got, want := readExclude(t, root), "*.swp\n# lighthouse:begin\n/a\n# lighthouse:end\n"; got != want {
		t.Errorf("no trailing newline: exclude = %q, want %q", got, want)
	}
}

func TestExcludeInLinkedWorktreeWritesCommonDir(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "init")
	wt := filepath.Join(t.TempDir(), "wt")
	gitIn(t, root, "worktree", "add", "-q", "-b", "side", wt)
	if err := reconcileExclude(wt, []string{"/a"}); err != nil {
		t.Fatal(err)
	}
	if got := readExclude(t, root); !strings.Contains(got, "/a") {
		t.Errorf("common-dir exclude lacks the block: %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "worktrees")); err != nil {
		t.Fatalf("expected a linked worktree: %v", err)
	}
	entries, _ := filepath.Glob(filepath.Join(root, ".git", "worktrees", "*", "info", "exclude"))
	if len(entries) != 0 {
		t.Errorf("exclude written into the worktree git dir: %v", entries)
	}
}

func TestRemoveExcludeLeavesUserLines(t *testing.T) {
	root := newRepo(t)
	writeExclude(t, root, "# mine\n*.swp\n# lighthouse:begin\n/a\n# lighthouse:end\ntail\n")
	if err := removeExclude(root); err != nil {
		t.Fatal(err)
	}
	if got, want := readExclude(t, root), "# mine\n*.swp\ntail\n"; got != want {
		t.Errorf("exclude = %q, want %q", got, want)
	}
	// Nothing to remove: no error, no file created.
	other := newRepo(t)
	_ = os.Remove(excludeFile(t, other))
	if err := removeExclude(other); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(excludeFile(t, other)); err == nil {
		t.Errorf("removeExclude created a file")
	}
}

func TestRemoveExcludeDeletesFileWhenOnlyBlock(t *testing.T) {
	root := newRepo(t)
	if err := reconcileExclude(root, []string{"/a"}); err != nil {
		t.Fatal(err)
	}
	if err := removeExclude(root); err != nil {
		t.Fatal(err)
	}
	if got := readExclude(t, root); strings.Contains(got, "lighthouse") {
		t.Errorf("block still there: %q", got)
	}
}

func TestExcludePaths(t *testing.T) {
	desired := []packs.Unit{
		{Kind: packs.KindFile, Path: ".claude/skills/lighthouse-write-pr/SKILL.md"},
		{Kind: packs.KindFile, Path: ".claude/skills/lighthouse-fix-pr/SKILL.md"},
		{Kind: packs.KindFile, Path: ".claude/agents/lighthouse-x.md"},
		{Kind: packs.KindFile, Path: ".agents/skills/lighthouse-write-pr/SKILL.md"},
		{Kind: packs.KindFile, Path: ".claude/hooks/lighthouse/run.sh"},
		{Kind: packs.KindFile, Path: "notes/extra.md"},
		{Kind: packs.KindBlock, Path: "AGENTS.md", ID: "core"},
	}
	got := excludePaths(desired, []string{"/.claude/worktrees/", "", "/.lighthouse/work/"})
	want := []string{
		"/.agents/skills/lighthouse-*",
		"/.claude/agents/lighthouse-*",
		"/.claude/hooks/lighthouse/",
		"/.claude/settings.local.json",
		"/.claude/skills/lighthouse-*",
		"/.claude/worktrees/",
		"/.lighthouse/",
		"/.lighthouse/work/",
		"/CLAUDE.local.md",
		"/lighthouse.toml",
		"/notes/extra.md",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("excludePaths =\n%v\nwant\n%v", got, want)
	}
}

func TestExcludeCoversWorktreeRoot(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "init")
	paths := excludePaths(nil, []string{worktreeIgnoreRule(""), workIgnoreRule})
	if err := reconcileExclude(root, paths); err != nil {
		t.Fatal(err)
	}
	gitIn(t, root, "worktree", "add", "-q", "-b", "side", filepath.Join(root, ".claude", "worktrees", "side"))
	out, err := exec.Command("git", "-C", root, "status", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Errorf("git status not clean:\n%s", out)
	}
}
