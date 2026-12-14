package projectconfig

import (
	"testing"

	"github.com/CorneeldH/lighthouse/internal/config"
)

var historyKey = []config.RemovedKey{{Table: "paths", Key: "history", Version: "v1"}}

func TestRemoveKeysDropsKeyLine(t *testing.T) {
	out, removed, err := RemoveKeys([]byte("[paths]\nhistory = \"old/history.md\"\n"), historyKey)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "[paths]\n" || len(removed) != 1 || removed[0].Key != "history" {
		t.Fatalf("out %q removed %v", out, removed)
	}
}

func TestRemoveKeysKeepsRest(t *testing.T) {
	src := "# top\n[project]\nlanguage = \"nl\" # own\n\n[paths]\n# note\nspecs = \"a\"\nhistory = \"h\" # gone\nplans = \"b\"\n\n[history]\nhistory = \"other table\"\n"
	want := "# top\n[project]\nlanguage = \"nl\" # own\n\n[paths]\n# note\nspecs = \"a\"\nplans = \"b\"\n\n[history]\nhistory = \"other table\"\n"
	out, _, err := RemoveKeys([]byte(src), historyKey)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != want {
		t.Fatalf("got %q", out)
	}
}

func TestRemoveKeysMultilineArray(t *testing.T) {
	src := "[paths]\nhistory = [\n  \"a]\",\n  [\"b\"],\n]\nspecs = \"s\"\n"
	out, removed, err := RemoveKeys([]byte(src), historyKey)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "[paths]\nspecs = \"s\"\n" || len(removed) != 1 {
		t.Fatalf("got %q", out)
	}
}

func TestRemoveKeysNoMatchIsNoop(t *testing.T) {
	src := "[paths]\nspecs = \"s\"\n"
	out, removed, err := RemoveKeys([]byte(src), historyKey)
	if err != nil || string(out) != src || len(removed) != 0 {
		t.Fatalf("out %q removed %v err %v", out, removed, err)
	}
}

func TestRemoveKeysSkipsHintKeys(t *testing.T) {
	keys := []config.RemovedKey{{Table: "labels", Key: "needs_mind", Hint: "run it"}}
	src := "[labels]\nneeds_mind = \"x\"\n"
	out, removed, _ := RemoveKeys([]byte(src), keys)
	if string(out) != src || len(removed) != 0 {
		t.Fatalf("out %q removed %v", out, removed)
	}
}

func TestRemoveKeysKeepsLineInsideMultilineValue(t *testing.T) {
	src := "[paths]\nspecs = \"\"\"\nhistory = \"x\"\n\"\"\"\n"
	out, removed, err := RemoveKeys([]byte(src), historyKey)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != src || len(removed) != 0 {
		t.Fatalf("out %q removed %v", out, removed)
	}
}

func TestRemoveKeysNestedArrayLineIsNoTableHeader(t *testing.T) {
	src := "[paths]\nspecs = [\n  [\"a\"],\n]\nhistory = \"x\"\n"
	out, removed, err := RemoveKeys([]byte(src), historyKey)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "[paths]\nspecs = [\n  [\"a\"],\n]\n" || len(removed) != 1 {
		t.Fatalf("out %q removed %v", out, removed)
	}
}
