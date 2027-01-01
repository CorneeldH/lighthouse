package pusher

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// mergeTreeRepo is a repository with main (a), and two branches that either touch other files
// (clean) or the same line (conflict).
func mergeTreeRepo(t *testing.T) (dir, m, h string) {
	t.Helper()
	dir = t.TempDir()
	tgit(t, dir, "init", "-q")
	write(t, filepath.Join(dir, "a"), "one\n")
	tgit(t, dir, "add", ".")
	tgit(t, dir, "commit", "-qm", "base")
	tgit(t, dir, "branch", "-M", "main")
	tgit(t, dir, "checkout", "-qb", "side")
	write(t, filepath.Join(dir, "a"), "side\n")
	tgit(t, dir, "commit", "-qam", "side")
	h = tgit(t, dir, "rev-parse", "HEAD")
	tgit(t, dir, "checkout", "-q", "main")
	return dir, tgit(t, dir, "rev-parse", "HEAD"), h
}

// Red when a clean merge is reported as a conflict or the tree is not the first line.
func TestMergeTreeClean(t *testing.T) {
	dir, _, h := mergeTreeRepo(t)
	write(t, filepath.Join(dir, "b"), "b\n")
	tgit(t, dir, "add", ".")
	tgit(t, dir, "commit", "-qm", "main b")
	m := tgit(t, dir, "rev-parse", "HEAD")
	tree, conflict, err := mergeTree(context.Background(), dir, m, h)
	if err != nil || conflict {
		t.Fatalf("mergeTree = %q, %v, %v; want clean", tree, conflict, err)
	}
	if want := tgit(t, dir, "merge-tree", "--write-tree", m, h); tree != want {
		t.Errorf("tree = %q, want %q", tree, want)
	}
}

// Red when a conflict is an error or is reported clean.
func TestMergeTreeConflict(t *testing.T) {
	dir, _, h := mergeTreeRepo(t)
	write(t, filepath.Join(dir, "a"), "main\n")
	tgit(t, dir, "commit", "-qam", "main a")
	m := tgit(t, dir, "rev-parse", "HEAD")
	tree, conflict, err := mergeTree(context.Background(), dir, m, h)
	if err != nil || !conflict {
		t.Fatalf("mergeTree = %q, %v, %v; want conflict without error", tree, conflict, err)
	}
	if len(tree) != 40 {
		t.Errorf("tree = %q, want a tree-id", tree)
	}
}

// Red when an unknown object gives anything but an error, above all conflict=true (the exit code
// 1 of merge-tree must not be the way to tell).
func TestMergeTreeUnknownObject(t *testing.T) {
	dir, m, h := mergeTreeRepo(t)
	bad := strings.Repeat("1", 40)
	for name, args := range map[string][2]string{"m": {bad, h}, "h": {m, bad}} {
		_, conflict, err := mergeTree(context.Background(), dir, args[0], args[1])
		if err == nil || conflict {
			t.Errorf("unknown %s: err = %v, conflict = %v; want an error", name, err, conflict)
		}
	}
}

// Red when a git without --write-tree is read as a conflict or its message is lost.
func TestMergeTreeOldGit(t *testing.T) {
	dir, m, h := mergeTreeRepo(t)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	stub := "#!/bin/sh\nfor a in \"$@\"; do if [ \"$a\" = merge-tree ]; then echo 'error: unknown option `write-tree'\"'\" >&2; exit 129; fi; done\nexec " + realGit + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, conflict, err := mergeTree(context.Background(), dir, m, h)
	if err == nil || conflict || !strings.Contains(err.Error(), "unknown option") {
		t.Errorf("err = %v, conflict = %v; want git's error line", err, conflict)
	}
}

// Red when output that is not a tree-id is taken as a tree or, with exit 1, as a conflict.
func TestMergeTreeNoTreeID(t *testing.T) {
	dir, m, h := mergeTreeRepo(t)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	for name, exit := range map[string]string{"exit0": "0", "exit1": "1"} {
		bin := t.TempDir()
		stub := "#!/bin/sh\nfor a in \"$@\"; do if [ \"$a\" = merge-tree ]; then echo 'CONFLICT (content)'; exit " + exit + "; fi; done\nexec " + realGit + " \"$@\"\n"
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		tree, conflict, err := mergeTree(context.Background(), dir, m, h)
		if err == nil || conflict || tree != "" {
			t.Errorf("%s: = %q, %v, %v; want an error", name, tree, conflict, err)
		}
	}
}
