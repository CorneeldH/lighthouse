package dirglob

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGlobBaseWithMetaCharacters(t *testing.T) {
	name := "a[b]*c ?"
	if runtime.GOOS == "windows" {
		name = "a[b]c "
	}
	base := filepath.Join(t.TempDir(), name)
	writeFile(t, filepath.Join(base, "x", "s1.jsonl"))
	writeFile(t, filepath.Join(base, "x", "s2.jsonl"))

	got, err := Glob(base, "x/*.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(base, "x", "s1.jsonl"), filepath.Join(base, "x", "s2.jsonl")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Glob = %v, want %v", got, want)
	}

	// Proves the test measures something: the plain filepath.Glob misreads the base.
	plain, _ := filepath.Glob(filepath.Join(base, "x", "*.jsonl"))
	if reflect.DeepEqual(plain, want) {
		t.Fatalf("filepath.Glob unexpectedly found both files; the base has no hostile characters: %v", plain)
	}
}

func TestGlobMissingOrNotADirBase(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	writeFile(t, file)
	for name, base := range map[string]string{"missing": filepath.Join(dir, "nope"), "file": file} {
		got, err := Glob(base, "*")
		if got != nil || err != nil {
			t.Errorf("%s: Glob = %v, %v; want nil, nil", name, got, err)
		}
	}
}

func TestGlobBadPattern(t *testing.T) {
	_, err := Glob(t.TempDir(), "[")
	if !errors.Is(err, filepath.ErrBadPattern) {
		t.Fatalf("err = %v, want filepath.ErrBadPattern", err)
	}
}

func TestGlobWildcardInMiddleSegmentFollowsDirSymlink(t *testing.T) {
	base := t.TempDir()
	writeFile(t, filepath.Join(base, "skills", "a", "SKILL.md"))
	writeFile(t, filepath.Join(base, "target", "SKILL.md"))
	if err := os.Symlink(filepath.Join(base, "target"), filepath.Join(base, "skills", "b")); err != nil {
		t.Skipf("symlink not available: %v", err)
	}
	got, err := Glob(base, "skills/*/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		filepath.Join(base, "skills", "a", "SKILL.md"),
		filepath.Join(base, "skills", "b", "SKILL.md"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Glob = %v, want %v", got, want)
	}
}

func TestQuoteMetaRoundTrips(t *testing.T) {
	base := t.TempDir()
	names := []string{"a[1]", "a*b", "a?b", "a b"}
	if runtime.GOOS == "windows" {
		names = []string{"a[1]", "a b"}
	}
	for _, n := range names {
		writeFile(t, filepath.Join(base, n))
	}
	// A decoy that an unquoted pattern would also match.
	writeFile(t, filepath.Join(base, "a1"))
	for _, n := range names {
		got, err := Glob(base, QuoteMeta(n))
		if err != nil {
			t.Fatalf("%q: %v", n, err)
		}
		want := []string{filepath.Join(base, n)}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q: Glob = %v, want %v", n, got, want)
		}
	}
}

func TestGlobNoMatchIsEmpty(t *testing.T) {
	got, err := Glob(t.TempDir(), "*.nothing")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("Glob = %v, want empty", got)
	}
}
