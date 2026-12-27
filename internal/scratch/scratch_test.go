package scratch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestDir_XDGAbsolute(t *testing.T) {
	got, err := Dir(envOf(map[string]string{"XDG_CACHE_HOME": "/x", "HOME": "/h"}))
	if err != nil {
		t.Fatal(err)
	}
	if want := "/x/lighthouse/scratch"; got != want {
		t.Errorf("Dir() = %q, want %q", got, want)
	}
}

func TestDir_XDGRelativeIgnored(t *testing.T) {
	got, err := Dir(envOf(map[string]string{"XDG_CACHE_HOME": "relative/cache", "HOME": "/h"}))
	if err != nil {
		t.Fatal(err)
	}
	if want := "/h/.cache/lighthouse/scratch"; got != want {
		t.Errorf("Dir() = %q, want %q", got, want)
	}
}

func TestDir_NoHomeErrors(t *testing.T) {
	if got, err := Dir(envOf(map[string]string{})); err == nil {
		t.Errorf("Dir() = %q, want an error without XDG_CACHE_HOME or HOME", got)
	}
}

// mountinfo builds a /proc/self/mountinfo fixture from "mountpoint fstype" pairs.
func mountinfo(entries ...string) *strings.Reader {
	var b strings.Builder
	for i, e := range entries {
		mp, fs, _ := strings.Cut(e, " ")
		fmt.Fprintf(&b, "%d 1 0:%d / %s rw,relatime shared:1 - %s dev rw\n", 30+i, 4+i, mp, fs)
	}
	return strings.NewReader(b.String())
}

// realRoot is a symlink-free temp directory with a child x, so the fixture
// mountpoints are real prefixes of the paths under test.
func realRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestOnTmpfs_Tmpfs(t *testing.T) {
	root := realRoot(t)
	got, err := OnTmpfs(filepath.Join(root, "x", "scratch"), mountinfo(root+" tmpfs"))
	if err != nil {
		t.Fatal(err)
	}
	if !got {
		t.Errorf("OnTmpfs() = false, want true for a path under a tmpfs mount")
	}
}

func TestOnTmpfs_Disk(t *testing.T) {
	root := realRoot(t)
	got, err := OnTmpfs(filepath.Join(root, "x", "scratch"), mountinfo(root+" ext4"))
	if err != nil {
		t.Fatal(err)
	}
	if got {
		t.Errorf("OnTmpfs() = true, want false for a path on ext4")
	}
}

func TestOnTmpfs_LongestPrefixWins(t *testing.T) {
	root := realRoot(t)
	mounts := mountinfo(root+" tmpfs", root+"/x ext4")

	inner, err := OnTmpfs(filepath.Join(root, "x", "scratch"), mounts)
	if err != nil {
		t.Fatal(err)
	}
	if inner {
		t.Errorf("OnTmpfs() = true, want false: the deeper ext4 mount wins")
	}

	outer, err := OnTmpfs(filepath.Join(root, "other"), mountinfo(root+" tmpfs", root+"/x ext4"))
	if err != nil {
		t.Fatal(err)
	}
	if !outer {
		t.Errorf("OnTmpfs() = false, want true for a path outside the ext4 mount")
	}
}
