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

// sid1 and sid2 are session ids with the short id that Claude Code 2.1.358 gave them (#1255).
const (
	sid1   = "6d9fc8dd-1a43-47f3-b286-cdf2c531188e"
	short1 = "401234063113"
	sid2   = "e33ab10c-04ed-4acf-bce5-e276e16290ab"
	short2 = "131313050409"
)

func dead(Session) Liveness    { return Dead }
func alive(Session) Liveness   { return Alive }
func unknown(Session) Liveness { return Unknown }

// mkShort creates root/claude-1000/s/<short>/scratchpad/f aged by age and returns the short dir.
func mkShort(t *testing.T, root, short string, age time.Duration) string {
	t.Helper()
	dir := filepath.Join(root, "claude-1000", "s", short)
	if err := os.MkdirAll(filepath.Join(dir, "scratchpad"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scratchpad", "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	age0(t, dir, age)
	return dir
}

// mkSession creates root/claude-1000/-proj/<sid>/scratchpad/f aged by age and returns the session dir.
func mkSession(t *testing.T, root, sid string, age time.Duration) string {
	t.Helper()
	dir := filepath.Join(root, "claude-1000", "-proj", sid)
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
	s := mkSession(t, root, sid1, term+time.Hour)
	removed, err := Clean(root, term, cleanNow, nil, dead)
	if err != nil {
		t.Fatal(err)
	}
	if exists(s) || len(removed) != 1 || removed[0] != s {
		t.Fatalf("removed=%v exists=%v", removed, exists(s))
	}
}

func TestClean_DeadYoungerKept(t *testing.T) {
	root := t.TempDir()
	s := mkSession(t, root, sid1, term-time.Hour)
	removed, err := Clean(root, term, cleanNow, nil, dead)
	if err != nil || len(removed) != 0 || !exists(s) {
		t.Fatalf("removed=%v err=%v exists=%v", removed, err, exists(s))
	}
}

func TestClean_AliveKeptAfter3Days(t *testing.T) {
	root := t.TempDir()
	s := mkSession(t, root, sid1, 10*24*time.Hour)
	if _, err := Clean(root, term, cleanNow, nil, alive); err != nil || !exists(s) {
		t.Fatalf("err=%v exists=%v", err, exists(s))
	}
}

func TestClean_UnknownKeptAfter3Days(t *testing.T) {
	root := t.TempDir()
	s := mkSession(t, root, sid1, 10*24*time.Hour)
	if _, err := Clean(root, term, cleanNow, nil, unknown); err != nil || !exists(s) {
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
	s := mkSession(t, root, sid1, 10*24*time.Hour)
	fresh := filepath.Join(s, "scratchpad", "f")
	ts := cleanNow.Add(-time.Hour)
	if err := os.Chtimes(fresh, ts, ts); err != nil {
		t.Fatal(err)
	}
	removed, err := Clean(root, term, cleanNow, nil, dead)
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
	s := mkSession(t, root, sid1, 10*24*time.Hour)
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
	if _, err := Clean(root, term, cleanNow, nil, dead); err != nil {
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
	slug := filepath.Join(root, "claude-1000", "-proj")
	if err := os.MkdirAll(slug, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(slug, sid1)
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	removed, err := Clean(root, term, cleanNow, nil, dead)
	if err != nil || len(removed) != 0 || !exists(link) || !exists(old) {
		t.Fatalf("removed=%v err=%v", removed, err)
	}
}

func TestClean_RootIsSymlinkNoop(t *testing.T) {
	real := t.TempDir()
	s := mkSession(t, real, sid1, 10*24*time.Hour)
	link := filepath.Join(t.TempDir(), "root")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	removed, err := Clean(link, term, cleanNow, nil, dead)
	if err != nil || len(removed) != 0 || !exists(s) {
		t.Fatalf("removed=%v err=%v exists=%v", removed, err, exists(s))
	}
}

func TestClean_MissingRootNoError(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	removed, err := Clean(root, term, cleanNow, nil, dead)
	if err != nil || removed != nil || exists(root) {
		t.Fatalf("removed=%v err=%v exists=%v", removed, err, exists(root))
	}
}

func TestClean_OnlySessionDepthUnderClaudeDirs(t *testing.T) {
	root := t.TempDir()
	old := 10 * 24 * time.Hour
	socks := filepath.Join(root, "cc-socks", "a", "b")
	other := filepath.Join(root, "other-1000", "-proj", sid1)
	shallow := filepath.Join(root, "claude-1000", "-proj")
	deep := filepath.Join(root, "claude-1000", "-proj", sid1, "scratchpad")
	for _, d := range []string{socks, other, deep} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	age0(t, root, old)
	removed, err := Clean(root, term, cleanNow, nil, dead)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(shallow, sid1)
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
	locked := filepath.Join(root, "claude-1000", "-locked")
	free := filepath.Join(root, "claude-1000", "-free")
	for _, d := range []string{filepath.Join(locked, sid1), filepath.Join(free, sid2)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		age0(t, d, old)
	}
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	removed, err := Clean(root, term, cleanNow, nil, dead)
	if err == nil {
		t.Fatal("want an error for the session that cannot be removed")
	}
	if len(removed) != 1 || removed[0] != filepath.Join(free, sid2) || exists(filepath.Join(free, sid2)) {
		t.Fatalf("removed=%v", removed)
	}
}

func TestClean_YoungDirDoesNotAskLiveness(t *testing.T) {
	root := t.TempDir()
	mkSession(t, root, sid1, time.Hour)
	asked := 0
	if _, err := Clean(root, term, cleanNow, nil, func(Session) Liveness { asked++; return Dead }); err != nil {
		t.Fatal(err)
	}
	if asked != 0 {
		t.Fatalf("liveness asked %d times for a young dir, want 0", asked)
	}
}

func TestClean_ScratchpadUnderShortID(t *testing.T) {
	root := t.TempDir()
	old := 10 * 24 * time.Hour
	project, scratchpad := mkSession(t, root, sid1, old), mkShort(t, root, short1, old)
	var asked []Session
	removed, err := Clean(root, term, cleanNow, nil, func(s Session) Liveness { asked = append(asked, s); return Dead })
	if err != nil {
		t.Fatal(err)
	}
	if exists(project) || exists(scratchpad) || len(removed) != 2 {
		t.Fatalf("removed=%v, want both directories of the session", removed)
	}
	if len(asked) != 1 || asked[0].ID != sid1 || len(asked[0].Dirs) != 2 {
		t.Fatalf("liveness asked for %+v, want one session with both directories", asked)
	}
}

func TestClean_ScratchpadOfTranscriptOnly(t *testing.T) {
	root := t.TempDir()
	scratchpad := mkShort(t, root, short1, 10*24*time.Hour)
	if _, err := Clean(root, term, cleanNow, []string{sid2, sid1}, dead); err != nil || exists(scratchpad) {
		t.Fatalf("err=%v exists=%v, want the scratchpad of a known session removed", err, exists(scratchpad))
	}
}

func TestClean_ScratchpadWithoutKnownSessionKept(t *testing.T) {
	root := t.TempDir()
	mkSession(t, root, sid1, 10*24*time.Hour)
	scratchpad := mkShort(t, root, short2, 10*24*time.Hour)
	if _, err := Clean(root, term, cleanNow, nil, dead); err != nil || !exists(scratchpad) {
		t.Fatalf("err=%v exists=%v, want the scratchpad of an unknown session kept", err, exists(scratchpad))
	}
}

func TestClean_FreshScratchpadKeepsWholeSession(t *testing.T) {
	root := t.TempDir()
	project, scratchpad := mkSession(t, root, sid1, 10*24*time.Hour), mkShort(t, root, short1, time.Hour)
	removed, err := Clean(root, term, cleanNow, nil, dead)
	if err != nil || len(removed) != 0 || !exists(project) || !exists(scratchpad) {
		t.Fatalf("removed=%v err=%v, want nothing removed", removed, err)
	}
}

func TestClean_SymlinkedShortDirsNotFollowed(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	target := filepath.Join(outside, short1)
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	age0(t, outside, 10*24*time.Hour)
	// The s directory of one user and one short id of another are symlinks to outside.
	if err := os.MkdirAll(filepath.Join(root, "claude-1000"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "claude-1000", "s")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "claude-1001", "s"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "claude-1001", "s", short1)
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	removed, err := Clean(root, term, cleanNow, []string{sid1}, dead)
	if err != nil || len(removed) != 0 || !exists(target) || !exists(link) {
		t.Fatalf("removed=%v err=%v target=%v link=%v", removed, err, exists(target), exists(link))
	}
}

func TestClean_ReadOnlyTreeRemoved(t *testing.T) {
	root := t.TempDir()
	dir := mkShort(t, root, short1, 10*24*time.Hour)
	if err := os.Chmod(filepath.Join(dir, "scratchpad"), 0o555); err != nil {
		t.Fatal(err)
	}
	if _, err := Clean(root, term, cleanNow, []string{sid1}, dead); err != nil || exists(dir) {
		t.Fatalf("err=%v exists=%v, want a read-only tree removed", err, exists(dir))
	}
}

func TestClean_FailedScratchpadKeepsProjectDir(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	root := t.TempDir()
	project, scratchpad := mkSession(t, root, sid1, 10*24*time.Hour), mkShort(t, root, short1, 10*24*time.Hour)
	parent := filepath.Dir(scratchpad)
	if err := os.Chmod(parent, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0o755) })
	if _, err := Clean(root, term, cleanNow, nil, dead); err == nil || !exists(project) {
		t.Fatalf("err=%v project exists=%v, want an error and the project directory kept", err, exists(project))
	}
}

func TestTranscriptIDs(t *testing.T) {
	config := t.TempDir()
	project := filepath.Join(config, "projects", "-proj")
	if err := os.MkdirAll(filepath.Join(project, sid2), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{sid1 + ".jsonl", "notes.jsonl", sid2 + ".txt"} {
		if err := os.WriteFile(filepath.Join(project, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := TranscriptIDs(config); len(got) != 1 || got[0] != sid1 {
		t.Errorf("TranscriptIDs = %v, want [%s]", got, sid1)
	}
	if got := TranscriptIDs(filepath.Join(config, "absent")); got != nil {
		t.Errorf("TranscriptIDs without projects = %v, want none", got)
	}
}

func TestClean_UnreadableDirDoesNotStopOthers(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	for _, unreadable := range []string{"claude-0", filepath.Join("claude-1000", "-hidden")} {
		t.Run(unreadable, func(t *testing.T) {
			root := t.TempDir()
			s := mkSession(t, root, sid1, 10*24*time.Hour)
			hidden := filepath.Join(root, unreadable)
			if err := os.Mkdir(hidden, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(hidden, 0o700) })
			if _, err := Clean(root, term, cleanNow, nil, dead); err == nil || exists(s) {
				t.Fatalf("err=%v exists=%v, want an error and the readable session removed", err, exists(s))
			}
		})
	}
}

func TestClean_UnreadableDirInSessionRemoved(t *testing.T) {
	root := t.TempDir()
	s := mkSession(t, root, sid1, 10*24*time.Hour)
	if err := os.Chmod(filepath.Join(s, "scratchpad"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(s, "scratchpad"), 0o700) })
	if _, err := Clean(root, term, cleanNow, nil, dead); err != nil || exists(s) {
		t.Fatalf("err=%v exists=%v, want the session removed", err, exists(s))
	}
}
