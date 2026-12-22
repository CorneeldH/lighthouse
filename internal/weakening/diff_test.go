package weakening

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func parseFixture(t *testing.T, name string) []FileDiff {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", "diff", name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	got, err := ParseDiff(f)
	if err != nil {
		t.Fatalf("ParseDiff(%s): %v", name, err)
	}
	return got
}

func TestParseDiffAddedRemoved(t *testing.T) {
	got := parseFixture(t, "c2.diff")
	want := []FileDiff{
		{Path: "a.go", Added: []string{"TWO"}, Removed: []string{"two", "four"}, AddedAt: []int{2}, RemovedAt: []int{2, 4}},
		{Path: "b.txt", Added: []string{"z"}, AddedAt: []int{3}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestParseDiffRename(t *testing.T) {
	got := parseFixture(t, "c3.diff")
	want := []FileDiff{{Path: "moved.txt", OldPath: "r.txt"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("R100: got %+v, want %+v", got, want)
	}
	got = parseFixture(t, "c4.diff")
	want = []FileDiff{{Path: "moved2.txt", OldPath: "moved.txt", Added: []string{"L5"}, Removed: []string{"l5"}, AddedAt: []int{5}, RemovedAt: []int{5}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("R88: got %+v, want %+v", got, want)
	}
}

func TestParseDiffBinary(t *testing.T) {
	got := parseFixture(t, "c5.diff")
	want := []FileDiff{{Path: "bin.dat", Binary: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	got = parseFixture(t, "c1.diff")
	var found bool
	for _, d := range got {
		if d.Path == "bin.dat" {
			found = true
			if !d.Binary || len(d.Added) != 0 {
				t.Errorf("new binary file: %+v", d)
			}
		}
	}
	if !found {
		t.Error("bin.dat missing from the root commit")
	}
}

func TestParseDiffDeletedFile(t *testing.T) {
	got := parseFixture(t, "c7.diff")
	want := []FileDiff{{Path: "b.txt", Deleted: true, Removed: []string{"x", "y", "z"}, RemovedAt: []int{1, 2, 3}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// The fixture is the real output of git diff-tree, which C-quotes a path
// with a newline, tab, quote or backslash even with core.quotepath=false.
func TestParseDiffSpacesUnicodeNewlinePath(t *testing.T) {
	got := parseFixture(t, "c6.diff")
	var paths []string
	for _, d := range got {
		paths = append(paths, d.Path)
		if len(d.Added) != 1 || d.Binary || d.OldPath != "" {
			t.Errorf("%q: %+v", d.Path, d)
		}
	}
	want := []string{"new\nline.txt", "sp ace.txt", "tab\tq\"u\\x.txt", "ünï.txt"}
	if !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %q, want %q", paths, want)
	}
}

func TestParseDiffHugeLine(t *testing.T) {
	// The 1 MiB fixture is generated here, so no such file is committed.
	big := filepath.Join(t.TempDir(), "huge.diff")
	body := "abc\ndiff --git a/big.go b/big.go\nindex 1..2 100644\n--- a/big.go\n+++ b/big.go\n" +
		"@@ -0,0 +1,2 @@\n+" + strings.Repeat("x", 1<<20) + "\n+tail\n"
	if err := os.WriteFile(big, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(big)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	got, err := ParseDiff(f)
	if err != nil {
		t.Fatalf("a 1 MiB line must not be fatal: %v", err)
	}
	if len(got) != 1 || len(got[0].Added) != 2 {
		t.Fatalf("got %d files: %+v", len(got), got)
	}
	// The cap counts the raw line, marker included.
	if n := len(got[0].Added[0]); n != maxLineBytes-1 {
		t.Errorf("long line kept %d bytes, want %d", n, maxLineBytes-1)
	}
	if got[0].Added[1] != "tail" || got[0].AddedAt[1] != 2 {
		t.Errorf("the line after the long one is lost: %+v", got[0].Added[1])
	}
}

func TestParseDiffContentLooksLikeHeader(t *testing.T) {
	diff := "diff --git a/x.md b/x.md\n--- a/x.md\n+++ b/x.md\n@@ -1 +1 @@\n--- a/y\n+++ b/y\n"
	got, err := ParseDiff(strings.NewReader(diff))
	if err != nil {
		t.Fatal(err)
	}
	want := []FileDiff{{Path: "x.md", Removed: []string{"-- a/y"}, Added: []string{"++ b/y"}, RemovedAt: []int{1}, AddedAt: []int{1}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestParseDiffEmpty(t *testing.T) {
	got, err := ParseDiff(strings.NewReader(""))
	if err != nil || len(got) != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestParseDiffCreatedFile(t *testing.T) {
	for _, d := range parseFixture(t, "c1.diff") {
		if !d.Created || d.Deleted {
			t.Errorf("%s: Created=%v Deleted=%v, want a created file", d.Path, d.Created, d.Deleted)
		}
	}
}
