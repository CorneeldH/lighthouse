package maps

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, name, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func names(t *testing.T, items []Item, field string) []string {
	t.Helper()
	var out []string
	for _, it := range items {
		v, ok := Field(it, field)
		if !ok {
			t.Fatalf("item %d has no %q", it.Index, field)
		}
		out = append(out, v.(string))
	}
	return out
}

func TestSelectJSON(t *testing.T) {
	dir := write(t, "loop.json", `{"chips":[{"id":"b"},{"id":"a"},{"id":"c"}]}`)
	d, err := Load(dir, "loop.json")
	if err != nil {
		t.Fatal(err)
	}
	items, err := Select(d, "chips[]")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(t, items, "id"), ","); got != "b,a,c" {
		t.Fatalf("got %s", got)
	}
	if items[2].Index != 2 {
		t.Fatalf("index %d", items[2].Index)
	}
}

func TestSelectRootList(t *testing.T) {
	dir := write(t, "packs.json", `[{"skills":["x","y"]},{"skills":["z"]}]`)
	d, err := Load(dir, "packs.json")
	if err != nil {
		t.Fatal(err)
	}
	items, err := Select(d, "[].skills[]")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items {
		got = append(got, it.Value.(string))
		if _, ok := Field(it, "x"); ok {
			t.Fatal("scalar has no fields")
		}
	}
	if strings.Join(got, ",") != "x,y,z" {
		t.Fatalf("got %v", got)
	}
}

func TestSelectYAML(t *testing.T) {
	dir := write(t, "intake.yaml", "stappen:\n  - id: een\n  - id: twee\n")
	d, err := Load(dir, "intake.yaml")
	if err != nil {
		t.Fatal(err)
	}
	items, err := Select(d, "stappen[]")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(t, items, "id"), ","); got != "een,twee" {
		t.Fatalf("got %s", got)
	}
}

func TestSelectMissingField(t *testing.T) {
	dir := write(t, "a.json", `{"chips":[]}`)
	d, err := Load(dir, "a.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Select(d, "foo[]"); err == nil || !strings.Contains(err.Error(), "foo") {
		t.Fatalf("err %v", err)
	}
}

func TestSelectNotAList(t *testing.T) {
	dir := write(t, "a.json", `{"chips":"x"}`)
	d, _ := Load(dir, "a.json")
	if _, err := Select(d, "chips[]"); err == nil || !strings.Contains(err.Error(), "chips") {
		t.Fatalf("err %v", err)
	}
}

func TestLoadDuplicateKey(t *testing.T) {
	dir := write(t, "a.json", `{"a":1,"a":2}`)
	if _, err := Load(dir, "a.json"); err == nil {
		t.Fatal("want error")
	}
}

func TestLoadUnknownExtension(t *testing.T) {
	dir := write(t, "a.txt", `x`)
	if _, err := Load(dir, "a.txt"); err == nil {
		t.Fatal("want error")
	}
}
