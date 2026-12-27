//go:build unix

package scratch

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var cleanNow = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

const term = 3 * 24 * time.Hour

func dead(string) Liveness    { return Dead }
func alive(string) Liveness   { return Alive }
func unknown(string) Liveness { return Unknown }

// mkSession creates root/claude-1000/proj/<sid>/scratchpad/f aged by age and returns the session dir.
func mkSession(t *testing.T, root, sid string, age time.Duration) string {
	t.Helper()
	dir := filepath.Join(root, "claude-1000", "proj", sid)
	file := filepath.Join(dir, "scratchpad", "f")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	age0(t, dir, age)
	return dir
}

// age0 sets the mtime of every entry under dir to age before cleanNow.
func age0(t *testing.T, dir string, age time.Duration) {
	t.Helper()
	ts := cleanNow.Add(-age)
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.Type()&os.ModeSymlink != 0 {
			return err
		}
		return os.Chtimes(p, ts, ts)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func TestClean_DeadOlderThan3DaysRemoved(t *testing.T) {
	root := t.TempDir()
	s := mkSession(t, root, "s1", term+time.Hour)
	removed, err := Clean(root, term, cleanNow, dead)
	if err != nil {
		t.Fatal(err)
	}
	if exists(s) || len(removed) != 1 || removed[0] != s {
		t.Fatalf("removed=%v exists=%v", removed, exists(s))
	}
}

func TestClean_DeadYoungerKept(t *testing.T) {
	root := t.TempDir()
	s := mkSession(t, root, "s1", term-time.Hour)
	removed, err := Clean(root, term, cleanNow, dead)
	if err != nil || len(removed) != 0 || !exists(s) {
		t.Fatalf("removed=%v err=%v exists=%v", removed, err, exists(s))
	}
}

func TestClean_AliveKeptAfter3Days(t *testing.T) {
	root := t.TempDir()
	s := mkSession(t, root, "s1", 10*24*time.Hour)
	if _, err := Clean(root, term, cleanNow, alive); err != nil || !exists(s) {
		t.Fatalf("err=%v exists=%v", err, exists(s))
	}
}

func TestClean_UnknownKeptAfter3Days(t *testing.T) {
	root := t.TempDir()
	s := mkSession(t, root, "s1", 10*24*time.Hour)
	if _, err := Clean(root, term, cleanNow, unknown); err != nil || !exists(s) {
		t.Fatalf("err=%v exists=%v", err, exists(s))
	}
}

func TestClean_ZeroLivenessIsUnknown(t *testing.T) {
	var l Liveness
	if l != Unknown {
		t.Fatalf("zero value = %v, want Unknown", l)
	}
}

func TestClean_NewestMtimeOfTreeCounts(t *testing.T) {
	root := t.TempDir()
	s := mkSession(t, root, "s1", 10*24*time.Hour)
	fresh := filepath.Join(s, "scratchpad", "f")
	ts := cleanNow.Add(-time.Hour)
	if err := os.Chtimes(fresh, ts, ts); err != nil {
		t.Fatal(err)
	}
	removed, err := Clean(root, term, cleanNow, dead)
	if err != nil || len(removed) != 0 || !exists(s) {
		t.Fatalf("removed=%v err=%v exists=%v", removed, err, exists(s))
	}
}

func TestClean_SymlinkChildNotFollowed(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	old := filepath.Join(outside, "old")
	if err := os.WriteFile(old, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	age0(t, outside, 10*24*time.Hour)
	s := mkSession(t, root, "s1", 10*24*time.Hour)
	link := filepath.Join(s, "scratchpad", "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	ts := cleanNow.Add(-10 * 24 * time.Hour)
	lchtimes(t, link, ts)
	if err := os.Chtimes(filepath.Dir(link), ts, ts); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(s, ts, ts); err != nil {
		t.Fatal(err)
	}
	if _, err := Clean(root, term, cleanNow, dead); err != nil {
		t.Fatal(err)
	}
	if exists(s) || !exists(old) {
		t.Fatalf("session exists=%v, outside file exists=%v", exists(s), exists(old))
	}
}

func TestClean_SymlinkedSessionNotConsidered(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	old := filepath.Join(outside, "old")
	if err := os.WriteFile(old, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	age0(t, outside, 10*24*time.Hour)
	slug := filepath.Join(root, "claude-1000", "proj")
	if err := os.MkdirAll(slug, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(slug, "sid")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	removed, err := Clean(root, term, cleanNow, dead)
	if err != nil || len(removed) != 0 || !exists(link) || !exists(old) {
		t.Fatalf("removed=%v err=%v", removed, err)
	}
}

func TestClean_RootIsSymlinkNoop(t *testing.T) {
	real := t.TempDir()
	s := mkSession(t, real, "s1", 10*24*time.Hour)
	link := filepath.Join(t.TempDir(), "root")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	removed, err := Clean(link, term, cleanNow, dead)
	if err != nil || len(removed) != 0 || !exists(s) {
		t.Fatalf("removed=%v err=%v exists=%v", removed, err, exists(s))
	}
}

func TestClean_MissingRootNoError(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	removed, err := Clean(root, term, cleanNow, dead)
	if err != nil || removed != nil || exists(root) {
		t.Fatalf("removed=%v err=%v exists=%v", removed, err, exists(root))
	}
}

func TestClean_OnlySessionDepthUnderClaudeDirs(t *testing.T) {
	root := t.TempDir()
	old := 10 * 24 * time.Hour
	socks := filepath.Join(root, "cc-socks", "a", "b")
	other := filepath.Join(root, "other-1000", "proj", "sid")
	shallow := filepath.Join(root, "claude-1000", "proj")
	deep := filepath.Join(root, "claude-1000", "proj", "sid", "scratchpad")
	for _, d := range []string{socks, other, deep} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	age0(t, root, old)
	removed, err := Clean(root, term, cleanNow, dead)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(shallow, "sid")
	if len(removed) != 1 || removed[0] != want {
		t.Fatalf("removed=%v, want [%s]", removed, want)
	}
	for _, p := range []string{socks, other, shallow, filepath.Join(root, "claude-1000")} {
		if !exists(p) {
			t.Errorf("%s was removed", p)
		}
	}
}

func TestClean_ErrorOnOneSessionDoesNotStopOthers(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	root := t.TempDir()
	old := 10 * 24 * time.Hour
	locked := filepath.Join(root, "claude-1000", "locked")
	free := filepath.Join(root, "claude-1000", "free")
	for _, d := range []string{filepath.Join(locked, "s"), filepath.Join(free, "s")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		age0(t, d, old)
	}
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	removed, err := Clean(root, term, cleanNow, dead)
	if err == nil {
		t.Fatal("want an error for the session that cannot be removed")
	}
	if len(removed) != 1 || removed[0] != filepath.Join(free, "s") || exists(filepath.Join(free, "s")) {
		t.Fatalf("removed=%v", removed)
	}
}

func TestClean_YoungDirDoesNotAskLiveness(t *testing.T) {
	root := t.TempDir()
	mkSession(t, root, "young", time.Hour)
	asked := 0
	if _, err := Clean(root, term, cleanNow, func(string) Liveness { asked++; return Dead }); err != nil {
		t.Fatal(err)
	}
	if asked != 0 {
		t.Fatalf("liveness asked %d times for a young dir, want 0", asked)
	}
}
