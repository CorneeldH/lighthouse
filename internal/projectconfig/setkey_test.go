package projectconfig

import (
	"errors"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestSetKeyReplacesKeepsComment(t *testing.T) {
	src := "[core]\nlevel = \"light\" # why\nother = 1\n"
	got, err := SetKey([]byte(src), "core.level", `"strict"`)
	if err != nil {
		t.Fatal(err)
	}
	want := "[core]\nlevel = \"strict\" # why\nother = 1\n"
	if string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSetKeyInsertsInSection(t *testing.T) {
	src := "[core]\nlevel = \"light\"\n\n[other]\nx = 1\n"
	got, err := SetKey([]byte(src), "core.mode", `"a"`)
	if err != nil {
		t.Fatal(err)
	}
	want := "[core]\nlevel = \"light\"\nmode = \"a\"\n\n[other]\nx = 1\n"
	if string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSetKeyNewTableAtEnd(t *testing.T) {
	src := "[core]\nlevel = \"light\"\n"
	got, err := SetKey([]byte(src), "extra.on", `true`)
	if err != nil {
		t.Fatal(err)
	}
	want := "[core]\nlevel = \"light\"\n\n[extra]\non = true\n"
	if string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSetKeyQuotesOddName(t *testing.T) {
	src := "[components]\na = 1\n"
	first, err := SetKey([]byte(src), "components.skill:review-spec", `"log"`)
	if err != nil {
		t.Fatal(err)
	}
	want := "[components]\na = 1\n\"skill:review-spec\" = \"log\"\n"
	if string(first) != want {
		t.Fatalf("got %q, want %q", first, want)
	}
	second, err := SetKey(first, "components.skill:review-spec", `"off"`)
	if err != nil {
		t.Fatal(err)
	}
	want = "[components]\na = 1\n\"skill:review-spec\" = \"off\"\n"
	if string(second) != want {
		t.Fatalf("got %q, want %q", second, want)
	}
}

func TestSetKeyReplacesMultilineArray(t *testing.T) {
	src := "[worktree_audit]\nprotected_refs = [\n  \"main\",\n  \"dev\",\n]\nafter = 1\n"
	got, err := SetKey([]byte(src), "worktree_audit.protected_refs", `["main"]`)
	if err != nil {
		t.Fatal(err)
	}
	want := "[worktree_audit]\nprotected_refs = [\"main\"]\nafter = 1\n"
	if string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	var v map[string]any
	if _, err := toml.Decode(string(got), &v); err != nil {
		t.Fatal(err)
	}
}

func TestUnsetKeyQuoted(t *testing.T) {
	src := "[components]\n\"skill:review-spec\" = \"log\"\nb = 2\n"
	got, err := UnsetKey([]byte(src), "components.skill:review-spec")
	if err != nil {
		t.Fatal(err)
	}
	if want := "[components]\nb = 2\n"; string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestUnsetKeyNoMatchIsError(t *testing.T) {
	src := "[core]\nlevel = 1\n"
	got, err := UnsetKey([]byte(src), "core.missing")
	if !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("err = %v, want ErrKeyNotFound", err)
	}
	if string(got) != src {
		t.Fatalf("source changed: %q", got)
	}
}
