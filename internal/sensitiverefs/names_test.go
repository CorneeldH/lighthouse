package sensitiverefs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

func TestParseList_Valid(t *testing.T) {
	in := "# comment\n\n  person: Alice Example \nclient:Acme\n"
	got, err := ParseList(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := []Name{{"person", "Alice Example"}, {"client", "Acme"}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("name %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestParseList_BadLineNamesLineNumberOnly(t *testing.T) {
	_, err := ParseList(strings.NewReader("person: A\n\nsecretvalue without colon\n"))
	var pe *ParseError
	if !errors.As(err, &pe) || pe.Line != 3 {
		t.Fatalf("want ParseError line 3, got %v", err)
	}
	if !strings.Contains(err.Error(), "line 3") {
		t.Errorf("error lacks line number: %q", err.Error())
	}
	if strings.Contains(err.Error(), "secretvalue") {
		t.Errorf("error leaks line content: %q", err.Error())
	}
	for _, bad := range []string{": x\n", "kind:\n", "kind:   \n"} {
		if _, err := ParseList(strings.NewReader(bad)); !errors.As(err, &pe) {
			t.Errorf("%q: want ParseError, got %v", bad, err)
		}
	}
}

func writeList(t *testing.T, dir, content string) {
	t.Helper()
	p := ListPath(dir, "o/r")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadList_Missing(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadList(dir, "o/r", ""); !errors.Is(err, ErrMissing) {
		t.Errorf("missing: got %v", err)
	}
}

func TestLoadList_ListPath(t *testing.T) {
	p := ListPath(t.TempDir(), "o/r")
	if filepath.Base(p) != "o__r.txt" || filepath.Base(filepath.Dir(p)) != "sensitive-refs" {
		t.Errorf("ListPath = %q", p)
	}
}

func TestLoadList_EmptyFileBeatsSecret(t *testing.T) {
	dir := t.TempDir()
	writeList(t, dir, "# only comment\n")
	if _, err := LoadList(dir, "o/r", "person: Bob"); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty file must win over the secret: got %v", err)
	}
}

func TestLoadList_FileBeatsSecret(t *testing.T) {
	dir := t.TempDir()
	writeList(t, dir, "person: Alice\n")
	got, err := LoadList(dir, "o/r", "person: Bob")
	if err != nil || len(got) != 1 || got[0].Value != "Alice" {
		t.Errorf("file first: got %v, %v", got, err)
	}
}

func TestLoadList_Unreadable(t *testing.T) {
	dir := t.TempDir()
	// The path is a directory.
	if err := os.MkdirAll(ListPath(dir, "o/r"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := LoadList(dir, "o/r", "person: Bob")
	if err == nil || errors.Is(err, ErrMissing) || errors.Is(err, ErrEmpty) {
		t.Errorf("unreadable: got %v", err)
	}
}

func TestLoadList_SecretFallback(t *testing.T) {
	dir := t.TempDir()
	got, err := LoadList(dir, "o/r", "person: Bob\n")
	if err != nil || len(got) != 1 || got[0].Value != "Bob" {
		t.Errorf("got %v, %v", got, err)
	}
	if _, err := LoadList(dir, "o/r", "# nothing\n"); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty secret: got %v", err)
	}
}

func TestMatch_WholeWordCaseInsensitive(t *testing.T) {
	cases := []struct {
		name, line string
		want       bool
	}{
		{"Alice", "hello alice, hi", true},
		{"Alice", "ALICE", true},
		{"Alice", "malice", false},
		{"Alice", "alice_2", false},
		{"Alice", "aliceb", false},
		{"René", "met rené gesproken", true},
		{"René", "RENÉ", true},
		{"René", "irené", false},
		{"c++", "I like C++ a lot", true},
		{"c++", "c++11", false},
		{"a.b", "axb", false},
		{"Acme", "", false},
		{"", "a b", false},
		{"", "", false},
	}
	for _, c := range cases {
		if got := (Name{"x", c.name}).Match(c.line); got != c.want {
			t.Errorf("Match(%q in %q) = %v, want %v", c.name, c.line, got, c.want)
		}
	}
}

func TestHostDirFromHostconfig(t *testing.T) {
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join("/x", "cfg", "host.toml"))
	if got, want := HostDir(), filepath.Dir(hostconfig.Path()); got != want || got != filepath.Join("/x", "cfg") {
		t.Errorf("HostDir = %q", got)
	}
}

// Classification: io (temp files). Fails when the state copy is read from another path than
// ListPath(stateDir, repo), when no copy or the tick's marker is not ErrMissing, or when the
// copy does not read back what RenderList wrote.
func TestLoadStateList(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadStateList(dir, "o/r"); !errors.Is(err, ErrMissing) {
		t.Errorf("no copy: got %v, want ErrMissing", err)
	}
	want := []Name{{"person", "Alice Example"}, {"client", "Acme"}}
	writeList(t, dir, string(RenderList(want)))
	got, err := LoadStateList(dir, "o/r")
	if err != nil || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("copy: got %v, %v; want %v", got, err, want)
	}
	writeList(t, dir, StateMarker+`"name list missing"`+"\n")
	if _, err := LoadStateList(dir, "o/r"); !errors.Is(err, ErrMissing) {
		t.Errorf("marker: got %v, want ErrMissing", err)
	}
	writeList(t, dir, "# nothing\n")
	if _, err := LoadStateList(dir, "o/r"); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty copy: got %v, want ErrEmpty", err)
	}
}
