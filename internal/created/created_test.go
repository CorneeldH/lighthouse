package created

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMergeOnlyGrows(t *testing.T) {
	c := Created{Files: []string{"a", "b"}, SettingsKeys: []string{"x"}, SettingsLanguage: "dutch"}
	got := c.Merge(Created{Files: []string{"b", "c"}, Gitattributes: []string{"g"}})
	want := Created{Files: []string{"a", "b", "c"}, Gitattributes: []string{"g"}, SettingsKeys: []string{"x"}, SettingsLanguage: "dutch"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("merge = %+v, want %+v", got, want)
	}
	if got := c.Merge(Created{}); !reflect.DeepEqual(got, c) {
		t.Errorf("empty add changed the value: %+v", got)
	}
	if got := c.Merge(Created{SettingsLanguage: "english"}); got.SettingsLanguage != "english" {
		t.Errorf("language = %q, want add's value", got.SettingsLanguage)
	}
	if len(c.Files) != 2 {
		t.Errorf("receiver mutated: %v", c.Files)
	}
}

func TestEncodeReadRoundTrip(t *testing.T) {
	c := Created{
		Files:            []string{"lighthouse.toml", "AGENTS.md"},
		Gitattributes:    []string{"*.sh eol=lf"},
		SettingsLanguage: "dutch",
	}
	data := Encode(c)
	s := string(data)
	if !strings.HasPrefix(s, "# Managed by lighthouse init. Do not edit by hand.\n") {
		t.Errorf("missing header:\n%s", s)
	}
	if strings.Contains(s, "settings_keys") {
		t.Errorf("empty key written:\n%s", s)
	}
	root := t.TempDir()
	p := filepath.Join(root, ".lighthouse", "created.toml")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, found, err := Read(root)
	if err != nil || !found {
		t.Fatalf("Read: found=%v err=%v", found, err)
	}
	if !reflect.DeepEqual(got, c) {
		t.Errorf("round trip = %+v, want %+v", got, c)
	}
	if Encode(Created{}) == nil || strings.Contains(string(Encode(Created{})), "=") {
		t.Errorf("empty encode should be header only: %q", Encode(Created{}))
	}
}

func TestReadMissing(t *testing.T) {
	c, found, err := Read(t.TempDir())
	if found || err != nil || !c.Empty() {
		t.Errorf("got %+v found=%v err=%v", c, found, err)
	}
}

func TestReadCorrupt(t *testing.T) {
	for name, body := range map[string]string{"not toml": "this is = = not toml", "unknown key": "bogus = [\"a\"]\n"} {
		root := t.TempDir()
		p := filepath.Join(root, ".lighthouse", "created.toml")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		_, _, err := Read(root)
		if err == nil || !strings.Contains(err.Error(), ".lighthouse/created.toml") {
			t.Errorf("%s: err = %v, want one naming the path", name, err)
		}
	}
}

func TestEmpty(t *testing.T) {
	if !(Created{}).Empty() {
		t.Error("zero value should be empty")
	}
	for _, c := range []Created{{Files: []string{"a"}}, {Gitattributes: []string{"a"}}, {SettingsKeys: []string{"a"}}, {SettingsLanguage: "a"}} {
		if c.Empty() {
			t.Errorf("%+v should not be empty", c)
		}
	}
}

const seededPath = "notes/glossary.md"

func TestSeedsRoundTrip(t *testing.T) {
	c := Created{Seeds: map[string]string{seededPath: "abc", "notes/other.md": "def"}}
	root := t.TempDir()
	p := filepath.Join(root, ".lighthouse", "created.toml")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, Encode(c), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _, err := Read(root)
	if err != nil || !reflect.DeepEqual(got, c) {
		t.Errorf("round trip = %+v, %v", got, err)
	}
	if c.Empty() || !(Created{}).Empty() {
		t.Error("Empty ignores Seeds")
	}
}

func TestMergeSeedsReplacesHash(t *testing.T) {
	c := Created{Seeds: map[string]string{seededPath: "old", "keep.md": "k"}}
	got := c.Merge(Created{Seeds: map[string]string{seededPath: "new"}})
	want := map[string]string{seededPath: "new", "keep.md": "k"}
	if !reflect.DeepEqual(got.Seeds, want) {
		t.Errorf("seeds = %v, want %v", got.Seeds, want)
	}
	if c.Seeds[seededPath] != "old" {
		t.Error("receiver mutated")
	}
}

func TestCreatedLocalFieldsRoundTrip(t *testing.T) {
	c := Created{ExcludeLines: []string{"/lighthouse.toml", "/.lighthouse/"}, LocalFiles: []string{"CLAUDE.local.md"}}
	if c.Empty() {
		t.Fatal("Empty() true with local fields set")
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".lighthouse"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(Path)), Encode(c), 0o644); err != nil {
		t.Fatal(err)
	}
	got, found, err := Read(root)
	if err != nil || !found {
		t.Fatalf("read: found=%v err=%v", found, err)
	}
	if !reflect.DeepEqual(got, c) {
		t.Errorf("round trip = %+v, want %+v", got, c)
	}
	merged := c.Merge(Created{ExcludeLines: []string{"/.lighthouse/", "/x"}, LocalFiles: []string{"a"}})
	if !reflect.DeepEqual(merged.ExcludeLines, []string{"/lighthouse.toml", "/.lighthouse/", "/x"}) ||
		!reflect.DeepEqual(merged.LocalFiles, []string{"CLAUDE.local.md", "a"}) {
		t.Errorf("merge = %+v", merged)
	}
}

func TestEncodeOtelBlocks_sortedAndRoundTrips(t *testing.T) {
	// Listed in sorted order; the map is filled in reverse so an unsorted encoding shows.
	sortedKeys := []string{
		".claude/settings.json#CLAUDE_CODE_ENABLE_TELEMETRY",
		".claude/settings.json#OTEL_EXPORTER_OTLP_ENDPOINT",
		".claude/settings.json#OTEL_EXPORTER_OTLP_PROTOCOL",
		".claude/settings.json#OTEL_RESOURCE_ATTRIBUTES",
		".claude/settings.local.json#OTEL_RESOURCE_ATTRIBUTES",
		".codex/config.toml#[otel]",
	}
	c := Created{OtelBlocks: map[string]string{}}
	for i := len(sortedKeys) - 1; i >= 0; i-- {
		c.OtelBlocks[sortedKeys[i]] = fmt.Sprintf("hash%d", i)
	}
	enc := string(Encode(c))
	prev := strings.Index(enc, "[otel_blocks]")
	if prev < 0 {
		t.Fatalf("no [otel_blocks] table:\n%s", enc)
	}
	for _, k := range sortedKeys {
		at := strings.Index(enc, k)
		if at <= prev {
			t.Fatalf("key %q not in sorted position:\n%s", k, enc)
		}
		prev = at
	}
	root := t.TempDir()
	p := filepath.Join(root, ".lighthouse", "created.toml")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(enc), 0o644); err != nil {
		t.Fatal(err)
	}
	got, _, err := Read(root)
	if err != nil || !reflect.DeepEqual(got.OtelBlocks, c.OtelBlocks) {
		t.Errorf("round trip = %+v, %v", got, err)
	}
}

func TestReplaceOtelBlocks_dropsStaleKey(t *testing.T) {
	const live = "a#X"
	c := Created{Files: []string{"f"}, OtelBlocks: map[string]string{live: "1", "a#Stale": "2"}}
	repl := c.ReplaceOtelBlocks(map[string]string{live: "3"})
	if want := map[string]string{live: "3"}; !reflect.DeepEqual(repl.OtelBlocks, want) {
		t.Errorf("Replace = %v, want %v", repl.OtelBlocks, want)
	}
	if !reflect.DeepEqual(repl.Files, c.Files) {
		t.Error("Replace touched other fields")
	}
	if len(c.OtelBlocks) != 2 {
		t.Error("receiver mutated")
	}
	merged := c.Merge(Created{OtelBlocks: map[string]string{live: "3"}})
	if want := map[string]string{live: "3", "a#Stale": "2"}; !reflect.DeepEqual(merged.OtelBlocks, want) {
		t.Errorf("Merge = %v, want %v", merged.OtelBlocks, want)
	}
	if got := c.ReplaceOtelBlocks(nil); len(got.OtelBlocks) != 0 {
		t.Errorf("Replace(nil) = %v, want empty", got.OtelBlocks)
	}
}

func TestEmpty_countsOtelBlocks(t *testing.T) {
	if (Created{OtelBlocks: map[string]string{"a#X": "1"}}).Empty() {
		t.Error("Empty() true with OtelBlocks set")
	}
}
