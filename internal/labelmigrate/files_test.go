package labelmigrate

import (
	"os"
	"path/filepath"
	"testing"
)

func writeToml(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "lighthouse.toml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadOldNamesWithoutLabelsTable(t *testing.T) {
	got, named, err := ReadOldNames(writeToml(t, "[forge]\nrepo = \"a/b\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got != OldDefaults || named {
		t.Fatalf("got %+v, %v; want %+v, false", got, named, OldDefaults)
	}
}

func TestReadOldNamesCustom(t *testing.T) {
	got, named, err := ReadOldNames(writeToml(t, "[labels]\nneeds_mind = \"3-needs-mind\"\nneeds_action = \"x\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Mind != "3-needs-mind" || got.Hands != OldDefaults.Hands || !named {
		t.Fatalf("got %+v, %v", got, named)
	}
}

// A new key that still holds an old value (the keys were renamed by hand, the values not)
// names the old label on the forge.
func TestReadOldNamesFromStaleNewKeys(t *testing.T) {
	got, named, err := ReadOldNames(writeToml(t, "[labels]\nneeds_session = \"3-needs-mind\"\nneeds_action = \"3-needs-hands\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := (OldNames{"3-needs-mind", "3-needs-hands"}); got != want || !named {
		t.Fatalf("got %+v, %v; want %+v, true", got, named, want)
	}
}

func TestReadOldNamesMissingFile(t *testing.T) {
	if _, _, err := ReadOldNames(filepath.Join(t.TempDir(), "nope.toml")); err == nil {
		t.Fatal("want error for a missing file")
	}
}

func TestNewName(t *testing.T) {
	for _, c := range []struct{ old, want string }{
		{"3-needs-mind", "3-needs-session"},
		{"needs-mind", "needs-session"},
		{"needs-hands", "needs-action"},
		{"3-needs-hands", "3-needs-action"},
		{"custom-name", "custom-name"},
	} {
		if got := NewName(c.old); got != c.want {
			t.Errorf("NewName(%q) = %q, want %q", c.old, got, c.want)
		}
	}
}

const taxonomy = "# Labels\n\nintro line\n\n" +
	"| Soort | Label | Color | Meaning |\n|---|---|---|---|\n" +
	"| denken | `3-needs-mind` | `FBCA04` | think |\n" +
	"| doen | `3-needs-hands` | `FBCA04` | do |\n" +
	"| area | `2-area:web` | `AAAAAA` | web |\n\ntrailer with `3-needs-mind` in prose\n"

var old = OldNames{"3-needs-mind", "3-needs-hands"}

func TestRewriteTaxonomyRenamesRows(t *testing.T) {
	got, err := RewriteTaxonomy([]byte(taxonomy), old, "3-needs-session", "3-needs-action")
	if err != nil {
		t.Fatal(err)
	}
	want := "# Labels\n\nintro line\n\n" +
		"| Soort | Label | Color | Meaning |\n|---|---|---|---|\n" +
		"| denken | `3-needs-session` | `FBCA04` | think |\n" +
		"| doen | `3-needs-action` | `FBCA04` | do |\n" +
		"| area | `2-area:web` | `AAAAAA` | web |\n\ntrailer with `3-needs-mind` in prose\n"
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	again, _ := RewriteTaxonomy(got, old, "3-needs-session", "3-needs-action")
	if string(again) != string(got) {
		t.Fatalf("not idempotent:\n%s", again)
	}
}

// A table that already has the new row loses the old one instead of holding the name twice.
func TestRewriteTaxonomyDropsOldRowNextToNew(t *testing.T) {
	src := "| Label | Colour |\n|---|---|\n| `needs-mind` | `FBCA04` |\n| `needs-session` | `FBCA04` |\n"
	got, _ := RewriteTaxonomy([]byte(src), OldDefaults, "needs-session", "needs-action")
	if want := "| Label | Colour |\n|---|---|\n| `needs-session` | `FBCA04` |\n"; string(got) != want {
		t.Fatalf("got %q", got)
	}
}

func TestRewriteTaxonomyNoOldRowsUnchanged(t *testing.T) {
	src := "no table here\n| a | b |\n"
	got, _ := RewriteTaxonomy([]byte(src), old, "m", "h")
	if string(got) != src {
		t.Fatalf("got %q", got)
	}
}

func TestRewriteLabelsTable(t *testing.T) {
	src := "[forge]\nrepo = \"a/b\"\n\n[labels]\n# human labels\nneeds_mind = \"3-needs-mind\" # think\nneeds_hands = \"needs-hands\"\narea_prefix = \"2-area:\"\n\n[paths]\nneeds_mind = \"keep\"\n"
	got, err := RewriteLabelsTable([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := "[forge]\nrepo = \"a/b\"\n\n[labels]\n# human labels\nneeds_session = \"3-needs-session\" # think\nneeds_action = \"needs-action\"\narea_prefix = \"2-area:\"\n\n[paths]\nneeds_mind = \"keep\"\n"
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	again, _ := RewriteLabelsTable(got)
	if string(again) != string(got) {
		t.Fatalf("not idempotent:\n%s", again)
	}
}

func TestRewriteLabelsTableOtherValueKeepsName(t *testing.T) {
	src := "[labels] # human\nneeds_mind = \"custom-name\"\nneeds_hands = 'other'\n"
	got, err := RewriteLabelsTable([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if want := "[labels] # human\nneeds_session = \"custom-name\"\nneeds_action = \"other\"\n"; string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// Keys renamed by hand with the old values: only the values move.
func TestRewriteLabelsTableStaleNewKeys(t *testing.T) {
	src := "[labels]\nneeds_session = \"3-needs-mind\"\nneeds_action = \"3-needs-hands\"\n"
	got, _ := RewriteLabelsTable([]byte(src))
	if want := "[labels]\nneeds_session = \"3-needs-session\"\nneeds_action = \"3-needs-action\"\n"; string(got) != want {
		t.Fatalf("got %q", got)
	}
}

// An old key next to its new key is dropped: the new key wins.
func TestRewriteLabelsTableOldNextToNew(t *testing.T) {
	src := "[labels]\nneeds_session = \"9-needs-session\"\nneeds_mind = \"9-needs-mind\"\n"
	got, _ := RewriteLabelsTable([]byte(src))
	if want := "[labels]\nneeds_session = \"9-needs-session\"\n"; string(got) != want {
		t.Fatalf("got %q", got)
	}
}

func TestRewriteLabelsTableUnreadableValue(t *testing.T) {
	if _, err := RewriteLabelsTable([]byte("[labels]\nneeds_mind = 3\n")); err == nil {
		t.Fatal("want an error for a value that is not a string")
	}
}
