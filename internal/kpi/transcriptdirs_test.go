package kpi

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// Classification: io/filesystem. Fails when a directory without the encoded prefix is listed,
// when the result is unsorted or duplicated, or when a file is listed as a directory.
func TestTranscriptDirsWithPrefix(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	projects := filepath.Join(home, ".claude", "projects")
	mkdirs(t,
		filepath.Join(projects, "-code-repo"),
		filepath.Join(projects, "-code-repo--claude-worktrees-gone"),
		filepath.Join(projects, "-forge-repo-wt-old"),
		filepath.Join(projects, "-code-other"),
	)
	if err := os.WriteFile(filepath.Join(projects, "-code-repo-file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := TranscriptDirsWithPrefix([]string{"/code/repo", "/forge/repo", "/code/repo/.claude/worktrees", ""})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(projects, "-code-repo"),
		filepath.Join(projects, "-code-repo--claude-worktrees-gone"),
		filepath.Join(projects, "-forge-repo-wt-old"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

// Classification: io/filesystem. Fails when a machine without ~/.claude/projects is an error.
func TestTranscriptDirsWithPrefixNoProjectsDir(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	got, err := TranscriptDirsWithPrefix([]string{"/code/repo"})
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v; want no directories and no error", got, err)
	}
}
