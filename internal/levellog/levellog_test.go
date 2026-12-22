package levellog

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir,
		"-c", "user.email=t@example.com", "-c", "user.name=t"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// repoWithWorktree makes a main checkout and a linked worktree of it, and points the state
// directory at a fresh temp dir.
func repoWithWorktree(t *testing.T) (main, linked string) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	base := t.TempDir()
	main = filepath.Join(base, "main")
	linked = filepath.Join(base, "linked")
	if err := os.Mkdir(main, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, main, "init", "-q", "-b", "main")
	git(t, main, "commit", "-q", "--allow-empty", "-m", "init")
	git(t, main, "worktree", "add", "-q", "-b", "other", linked)
	return main, linked
}

// Fails when Append keys the file on the worktree path (--show-toplevel) instead of the
// absolute --git-common-dir: the two roots would then count separately.
func TestWorktreesShareOneLog(t *testing.T) {
	main, linked := repoWithWorktree(t)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := Append(main, "main-commit-gate", "blocked", at); err != nil {
		t.Fatal(err)
	}
	if err := Append(linked, "main-commit-gate", "blocked again", at); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{main, linked} {
		got, err := Count(root, at.Add(-time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if got["main-commit-gate"] != 2 || len(got) != 1 {
			t.Errorf("Count(%s) = %v, want 2 for main-commit-gate", root, got)
		}
	}
}

// Fails when Count ignores since, or compares with > instead of >= on the boundary.
func TestCountIgnoresBeforeSince(t *testing.T) {
	main, _ := repoWithWorktree(t)
	since := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	for _, at := range []time.Time{since.Add(-time.Second), since, since.Add(time.Hour)} {
		if err := Append(main, "a", "x", at); err != nil {
			t.Fatal(err)
		}
	}
	if err := Append(main, "b", "x", since.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := Count(main, since)
	if err != nil {
		t.Fatal(err)
	}
	if got["a"] != 2 || got["b"] != 0 {
		t.Errorf("Count = %v, want a=2 and no b", got)
	}
}

// Fails when Append swallows a write failure: the hook then claims a measurement it did not make.
func TestAppendWithoutWritableDirIsAnError(t *testing.T) {
	main, _ := repoWithWorktree(t)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", blocker) // a file, so no directory can be made below it
	if err := Append(main, "a", "x", time.Now()); err == nil {
		t.Error("Append into an unwritable state dir returned nil")
	}
}

// Fails when Dir accepts a relative base: a log would then land in whatever cwd a hook has.
func TestDirNeedsAnAbsoluteBase(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "relative/state")
	t.Setenv("HOME", "relative/home")
	t.Setenv("LOCALAPPDATA", "relative/local")
	t.Setenv("USERPROFILE", "relative/home")
	if dir, err := Dir(); err == nil {
		t.Errorf("Dir() = %q, want an error", dir)
	}
}

// Fails when Dir ignores XDG_STATE_HOME or drops the lighthouse/level-log suffix.
func TestDirUsesXDGStateHome(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_STATE_HOME", base)
	got, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(base, "lighthouse", "level-log"); got != want {
		t.Errorf("Dir() = %q, want %q", got, want)
	}
}

// Fails when the key depends on anything but the repository, e.g. on time or a counter.
func TestKeyIsStableAcrossCalls(t *testing.T) {
	main, linked := repoWithWorktree(t)
	first, err := logPath(main)
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{main, linked, main} {
		got, err := logPath(root)
		if err != nil {
			t.Fatal(err)
		}
		if got != first {
			t.Errorf("logPath(%s) = %q, want %q", root, got, first)
		}
	}
	if runtime.GOOS != "windows" && len(filepath.Base(first)) < 16 {
		t.Errorf("key too short: %q", first)
	}
}

// Fails when Append stops capping the line: a first line of 100 KiB then makes bufio.Scanner
// return ErrTooLong, and Count (so `lighthouse level`) fails from then on. The multi-byte rune
// at the cap checks the cut lies on a rune boundary.
func TestAppendCapsALongLine(t *testing.T) {
	main, _ := repoWithWorktree(t)
	at := time.Now()
	long := strings.Repeat("é", 50*1024) // 100 KiB
	if err := Append(main, "md-link-check", long, at); err != nil {
		t.Fatal(err)
	}
	if err := Append(main, "md-link-check", "short", at); err != nil {
		t.Fatal(err)
	}
	counts, err := Count(main, at.Add(-time.Hour))
	if err != nil {
		t.Fatalf("Count after a long line: %v", err)
	}
	if counts["md-link-check"] != 2 {
		t.Errorf("counts = %v, want 2 for md-link-check", counts)
	}
	path, err := logPath(main)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	first, _, _ := strings.Cut(string(data), "\n")
	var e Entry
	if err := json.Unmarshal([]byte(first), &e); err != nil {
		t.Fatal(err)
	}
	if len(e.Line) > 500 || !utf8.ValidString(e.Line) || e.Line == "" {
		t.Errorf("logged line is %d bytes, valid utf8 %v; want a non-empty rune-clean cap of 500", len(e.Line), utf8.ValidString(e.Line))
	}
}

func appendAll(t *testing.T, root string, entries []Entry) {
	t.Helper()
	for _, e := range entries {
		if err := Append(root, e.Component, e.Line, e.At); err != nil {
			t.Fatal(err)
		}
	}
}

func day(h int) time.Time { return time.Date(2026, 12, 1, h, 0, 0, 0, time.UTC) }

// Fails when Entries ignores the component or Since filter, or loses the entry's fields.
func TestEntriesFiltersComponentAndPeriod(t *testing.T) {
	main, _ := repoWithWorktree(t)
	appendAll(t, main, []Entry{{"a", day(10), "one"}, {"b", day(11), "two"}, {"a", day(12), "three"}})
	got, total, err := Entries(main, Filter{Component: "a", Since: day(10).Add(30 * time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(got) != 1 || !got[0].At.Equal(day(12)) || got[0].Line != "three" || got[0].Component != "a" {
		t.Errorf("Entries = %v total %d, want only a@12:00 three", got, total)
	}
}

// Fails when Until becomes inclusive.
func TestEntriesUntilIsExclusive(t *testing.T) {
	main, _ := repoWithWorktree(t)
	appendAll(t, main, []Entry{{"a", day(10), "x"}, {"a", day(12), "y"}})
	got, total, err := Entries(main, Filter{Until: day(12)})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(got) != 1 || !got[0].At.Equal(day(10)) {
		t.Errorf("Entries = %v total %d, want only a@10:00", got, total)
	}
}

// Fails when Limit keeps the oldest lines, reorders them, or total counts after the cut.
func TestEntriesLimitKeepsNewest(t *testing.T) {
	main, _ := repoWithWorktree(t)
	appendAll(t, main, []Entry{{"a", day(10), "1"}, {"a", day(11), "2"}, {"a", day(12), "3"}})
	got, total, err := Entries(main, Filter{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || len(got) != 2 || got[0].Line != "2" || got[1].Line != "3" {
		t.Errorf("Entries = %v total %d, want lines 2,3 and total 3", got, total)
	}
}

// Fails when a missing logbook returns nil (JSON null) or an error.
func TestEntriesWithoutLogIsEmpty(t *testing.T) {
	main, _ := repoWithWorktree(t)
	got, total, err := Entries(main, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got) != 0 || total != 0 {
		t.Errorf("Entries = %#v total %d, want empty non-nil and 0", got, total)
	}
}

// Fails when a broken line, or a line without component, is returned or aborts the read.
func TestEntriesSkipsBrokenLines(t *testing.T) {
	main, _ := repoWithWorktree(t)
	appendAll(t, main, []Entry{{"a", day(10), "good"}})
	path, err := logPath(main)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("not json\n{}\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	appendAll(t, main, []Entry{{"a", day(11), "after"}})
	got, total, err := Entries(main, Filter{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(got) != 2 || got[0].Line != "good" || got[1].Line != "after" {
		t.Errorf("Entries = %v total %d, want good and after", got, total)
	}
}

func TestParseMoment(t *testing.T) {
	for _, c := range []struct {
		in    string
		end   bool
		want  time.Time
		zero  bool
		fails bool
	}{
		{in: "2026-12-01", want: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
		{in: "2026-12-01", end: true, want: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)},
		{in: "2026-12-01T10:00:00+01:00", want: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)},
		{in: "2026-12-01T10:00:00+01:00", end: true, want: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)},
		{in: "", zero: true},
		{in: "gisteren", fails: true},
	} {
		got, err := ParseMoment(c.in, c.end)
		if c.fails {
			if err == nil || !strings.Contains(err.Error(), "gisteren") {
				t.Errorf("ParseMoment(%q) error = %v, want one naming the input", c.in, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseMoment(%q, %v): %v", c.in, c.end, err)
			continue
		}
		if c.zero && !got.IsZero() || !c.zero && !got.Equal(c.want) {
			t.Errorf("ParseMoment(%q, %v) = %v, want %v", c.in, c.end, got, c.want)
		}
	}
}

// red if AppendFile does not create the directory and append one JSON line per call.
func TestAppendFileCreatesDirAndAppends(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", RunFileName)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, l := range []string{"one", strings.Repeat("x", maxLine+10)} {
		if err := AppendFile(path, "comp", l, at); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d, want 2", len(lines))
	}
	var e Entry
	if err := json.Unmarshal([]byte(lines[1]), &e); err != nil || e.Component != "comp" || len(e.Line) != maxLine {
		t.Fatalf("second entry = %+v err=%v, want component comp and a line cut to %d", e, err, maxLine)
	}
}

// firstComponent is the component the ReadFrom tests append their first line under.
const firstComponent = "a"

func logFile(t *testing.T, root string) string {
	t.Helper()
	p, err := logPath(root)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func appendRaw(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// Fails when ReadFrom hands out a line that has no newline yet, or lets next pass it.
func TestReadFromFullLinesOnly(t *testing.T) {
	main, _ := repoWithWorktree(t)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := Append(main, "a", "one", at); err != nil {
		t.Fatal(err)
	}
	path := logFile(t, main)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	appendRaw(t, path, `{"component":"b","at":"2026-01-02T03:04:05Z","line":"partial"}`)
	lines, next, err := ReadFrom(main, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].Text != "one" || lines[0].Component != firstComponent || !lines[0].At.Equal(at) {
		t.Errorf("lines = %+v, want only the full line", lines)
	}
	if next != info.Size() {
		t.Errorf("next = %d, want %d", next, info.Size())
	}
}

// Fails when Offset is not the byte offset of the start of each line, or next is not kept.
func TestReadFromResumes(t *testing.T) {
	main, _ := repoWithWorktree(t)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, s := range []string{"one", "two"} {
		if err := Append(main, "a", s, at); err != nil {
			t.Fatal(err)
		}
	}
	first, next := mustReadFrom(t, main, 0)
	assertTwoOffsets(t, first, next)
	if err := Append(main, "a", "three", at); err != nil {
		t.Fatal(err)
	}
	more, next2 := mustReadFrom(t, main, next)
	if len(more) != 1 || more[0].Text != "three" || more[0].Offset != next {
		t.Errorf("more = %+v, want three at %d", more, next)
	}
	assertNothingNew(t, main, next2)
}

func assertTwoOffsets(t *testing.T, lines []Line, next int64) {
	t.Helper()
	if len(lines) != 2 || lines[0].Offset != 0 || lines[1].Offset <= 0 || lines[1].Offset >= next {
		t.Fatalf("lines = %+v, next %d", lines, next)
	}
}

func assertNothingNew(t *testing.T, root string, offset int64) {
	t.Helper()
	lines, next := mustReadFrom(t, root, offset)
	if len(lines) != 0 || next != offset {
		t.Errorf("lines = %+v, next %d, want none and %d", lines, next, offset)
	}
}

func mustReadFrom(t *testing.T, root string, offset int64) ([]Line, int64) {
	t.Helper()
	lines, next, err := ReadFrom(root, offset)
	if err != nil {
		t.Fatal(err)
	}
	return lines, next
}

// Fails when an offset beyond the end of the file is trusted instead of restarting at 0.
func TestReadFromShrunkFileRestarts(t *testing.T) {
	main, _ := repoWithWorktree(t)
	if err := Append(main, "a", "one", time.Now()); err != nil {
		t.Fatal(err)
	}
	lines, _, err := ReadFrom(main, 10000)
	if err != nil || len(lines) != 1 || lines[0].Offset != 0 {
		t.Errorf("lines = %+v, %v, want one line from 0", lines, err)
	}
}

// Fails when a garbage line is returned, or when it blocks next from moving past it.
func TestReadFromSkipsGarbageButAdvances(t *testing.T) {
	main, _ := repoWithWorktree(t)
	path := logFile(t, main)
	appendRaw(t, path, "garbage\n")
	if err := Append(main, "a", "ok", time.Now()); err != nil {
		t.Fatal(err)
	}
	lines, next, err := ReadFrom(main, 0)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if len(lines) != 1 || lines[0].Text != "ok" || lines[0].Offset != int64(len("garbage\n")) || next != info.Size() {
		t.Errorf("lines = %+v, next %d", lines, next)
	}
}

func TestReadFromNoFile(t *testing.T) {
	main, _ := repoWithWorktree(t)
	lines, next, err := ReadFrom(main, 5)
	if err != nil || lines != nil || next != 0 {
		t.Errorf("= %+v, %d, %v", lines, next, err)
	}
}

// Fails when FileKey and logPath derive the name differently.
func TestFileKeyMatchesLogPath(t *testing.T) {
	main, _ := repoWithWorktree(t)
	key, err := FileKey(main)
	if err != nil {
		t.Fatal(err)
	}
	if got := filepath.Base(logFile(t, main)); got != key+".jsonl" {
		t.Errorf("logPath base %q, key %q", got, key)
	}
}

// Fails when Head hashes something other than the first complete line: a part without a newline,
// a later line, or nothing.
func TestHeadIsTheFirstFullLine(t *testing.T) {
	main, _ := repoWithWorktree(t)
	head := func() string {
		t.Helper()
		h, err := Head(main)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	if h := head(); h != "" {
		t.Errorf("head without a logbook = %q, want empty", h)
	}
	path := logFile(t, main)
	appendRaw(t, path, "garbage")
	if h := head(); h != "" {
		t.Errorf("head of a part without newline = %q, want empty", h)
	}
	appendRaw(t, path, "\nnext\n")
	if h := head(); h != "233d4809" {
		t.Errorf("head = %q, want 233d4809 (sha256 of \"garbage\\n\")", h)
	}
	if err := os.WriteFile(path, []byte("other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if h := head(); h != "7e4fa2eb" {
		t.Errorf("head of the new file = %q, want 7e4fa2eb", h)
	}
}
