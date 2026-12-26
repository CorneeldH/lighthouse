package otel

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	lineA = `{"a":1}`
	lineB = `{"b":2}`
	lineC = `{"c":3}`
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendFile(t *testing.T, path, content string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
}

func readNew(t *testing.T, path string, state FileState, known bool) ([]string, FileState) {
	t.Helper()
	lines, next, err := ReadNew(path, state, known)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, len(lines))
	for i, l := range lines {
		got[i] = string(l)
	}
	return got, next
}

func wantLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

func newPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "f.jsonl")
}

func TestReadNewIncremental(t *testing.T) {
	p := newPath(t)
	writeFile(t, p, lineA+"\n"+lineB+"\n")
	got, next := readNew(t, p, FileState{}, false)
	wantLines(t, got, lineA, lineB)
	got, next = readNew(t, p, next, true)
	wantLines(t, got)
	appendFile(t, p, lineC+"\n")
	got, _ = readNew(t, p, next, true)
	wantLines(t, got, lineC)
}

func TestReadNewPartialLastLine(t *testing.T) {
	p := newPath(t)
	writeFile(t, p, lineA+"\n"+lineB)
	got, next := readNew(t, p, FileState{}, false)
	wantLines(t, got, lineA)
	if next.Offset != int64(len(lineA)+1) {
		t.Fatalf("offset %d", next.Offset)
	}
	appendFile(t, p, "\n")
	got, _ = readNew(t, p, next, true)
	wantLines(t, got, lineB)
}

func TestReadNewTruncatedWithNULs(t *testing.T) {
	p := newPath(t)
	writeFile(t, p, lineA+"\n"+lineB+"\n"+strings.Repeat("x", 100)+"\n")
	_, next := readNew(t, p, FileState{Untranslated: 2, Ignored: 1}, false)
	next.Untranslated, next.Ignored = 2, 1
	if err := os.Truncate(p, 0); err != nil {
		t.Fatal(err)
	}
	writeFile(t, p, "\x00\x00\x00\x00\x00\x00\x00\x00"+lineA+"\n"+"{\"b\x00\":2}\n\x00\x00\n")
	got, after := readNew(t, p, next, true)
	wantLines(t, got, lineA, `{"b":2}`)
	if after.Untranslated != 0 || after.Ignored != 0 {
		t.Fatalf("counters not reset: %+v", after)
	}
}

func TestReadNewKeepsCounters(t *testing.T) {
	p := newPath(t)
	writeFile(t, p, lineA+"\n")
	_, next := readNew(t, p, FileState{}, false)
	next.Untranslated, next.Ignored = 3, 4
	appendFile(t, p, lineB+"\n")
	_, after := readNew(t, p, next, true)
	if after.Untranslated != 3 || after.Ignored != 4 {
		t.Fatalf("counters lost: %+v", after)
	}
}

func TestReadNewReplacedFile(t *testing.T) {
	p := newPath(t)
	writeFile(t, p, lineA+"\n")
	_, next := readNew(t, p, FileState{}, false)
	if next.Inode == 0 {
		t.Skip("no inode on this platform: a replaced file is only seen when it shrinks")
	}
	// Keep the old inode occupied so the replacement cannot reuse it.
	old := p + ".old"
	if err := os.Rename(p, old); err != nil {
		t.Fatal(err)
	}
	writeFile(t, p, lineB+"\n"+lineC+"\n"+lineA+"\n")
	got, after := readNew(t, p, next, true)
	wantLines(t, got, lineB, lineC, lineA)
	if after.Inode == next.Inode && next.Inode != 0 {
		t.Fatal("inode did not change")
	}
}

func TestReadNewMissingFile(t *testing.T) {
	_, _, err := ReadNew(newPath(t), FileState{}, false)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err %v", err)
	}
}
