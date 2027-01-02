package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/CorneeldH/lighthouse/internal/versionskew"
)

// writeRepo writes a lighthouse.toml and, when manifestVersion is not "-", a manifest with that
// version; it returns the path of the lighthouse.toml.
func writeRepo(t *testing.T, body, manifestVersion string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "lighthouse.toml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if manifestVersion != "-" {
		if err := os.MkdirAll(filepath.Join(dir, ".lighthouse"), 0o755); err != nil {
			t.Fatal(err)
		}
		m := "version = \"" + manifestVersion + "\"\n"
		if err := os.WriteFile(filepath.Join(dir, ".lighthouse", "manifest.toml"), []byte(m), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func setBinary(t *testing.T, v string) {
	t.Helper()
	old := BinaryVersion
	BinaryVersion = func() string { return v }
	t.Cleanup(func() { BinaryVersion = old })
}

func TestUnknownKeyByVersion(t *testing.T) {
	typo := "[test_gate]\ncomand = \"make test\"\n"
	two := "[tset_gate]\nx = 1\n\n" + typo
	tests := []struct {
		name, toml, repo, binary string
		wantNewer                bool
	}{
		{"equal", typo, "v0.41.2", "v0.41.2", false},
		{"older repo", typo, "v0.40.0", "v0.41.2", false},
		{"newer repo", typo, "v0.43.0", "v0.41.2", true},
		{"newer repo two keys", two, "v0.43.0", "v0.41.2", true},
		{"dev binary", typo, "v0.43.0", "dev", false},
		{"dev manifest", typo, "dev", "v0.41.2", false},
		{"missing manifest", typo, "-", "v0.41.2", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setBinary(t, tt.binary)
			path := writeRepo(t, tt.toml, tt.repo)
			for name, load := range map[string]func() error{
				"Load":  func() error { _, err := Load(path); return err },
				"Parse": func() error { _, err := Parse([]byte(tt.toml), path); return err },
			} {
				checkSkewError(t, name, load(), tt.wantNewer, versionskew.Message(tt.repo, tt.binary))
			}
		})
	}
}

func checkSkewError(t *testing.T, name string, err error, wantNewer bool, newerMsg string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: no error", name)
	}
	msg := err.Error()
	if wantNewer {
		if msg != newerMsg || strings.Contains(msg, "comand") || !strings.Contains(msg, "lighthouse self-update") {
			t.Errorf("%s: error = %q, want %q", name, msg, newerMsg)
		}
		return
	}
	if !strings.Contains(msg, "unknown key test_gate.comand") || !strings.Contains(msg, "lighthouse.toml") {
		t.Errorf("%s: error = %q", name, msg)
	}
}

func TestTypoTestGateCommandIsRed(t *testing.T) {
	setBinary(t, "v0.41.2")
	path := writeRepo(t, "[test_gate]\ncomand = \"make test\"\n", "v0.41.2")
	if _, err := Load(path); err == nil {
		t.Fatal("Load accepted [test_gate] comand")
	}
}

func TestKnownKeysNotFlagged(t *testing.T) {
	setBinary(t, "v0.41.2")
	body := "level = \"core\"\n\n[components]\n\"skill:x\" = \"off\"\n\n" +
		"[forge]\nkind = \"github\"\nrepo = \"o/r\"\n\n[forge.board]\nproject_number = 1\nproject_id = \"p\"\nstatus_field_id = \"s\"\n\n" +
		"[forge.board.status_options]\n\"In progress\" = \"x\"\n\n" +
		"[controller]\nprofile = \"a\"\n\n[controller.triage]\nmax_forwarded = 1\n\n[controller.locations]\nx = \"y\"\n\n" +
		"[pins.x]\nkind = \"git\"\n\n[[vuln_scan.accept]]\nid = \"a\"\n\n[[schedule]]\nname = \"n\"\n\n[schedule.params]\nk = 1\n\n[[experiment]]\nname = \"e\"\n\n[[map]]\nname = \"c\"\n\n[design_metrics]\nwhatever = 1\n"
	if _, err := Parse([]byte(body), "lighthouse.toml"); err != nil && strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("flagged: %v", err)
	}
	raw := map[string]any{}
	if _, err := toml.Decode(body, &raw); err != nil {
		t.Fatal(err)
	}
	if got := unknownKeys(raw); len(got) != 0 {
		t.Fatalf("unknownKeys = %v, want none", got)
	}
	for _, table := range ownedTables {
		got := unknownKeys(map[string]any{table: map[string]any{"anything": int64(1)}})
		if len(got) != 0 {
			t.Errorf("owned table %s flagged: %v", table, got)
		}
	}
	if got := unknownKeys(map[string]any{"components": map[string]any{"skill:x": "off"}}); len(got) != 0 {
		t.Errorf("components flagged: %v", got)
	}
}

func TestUnknownKeysFlattening(t *testing.T) {
	raw := map[string]any{
		"tset_gate": map[string]any{"x": int64(1)},
		"test_gate": map[string]any{"comand": "x", "command": "ok"},
		"forge":     map[string]any{"board": map[string]any{"nope": int64(1)}},
	}
	want := []string{"forge.board.nope", "test_gate.comand", "tset_gate"}
	got := unknownKeys(raw)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("unknownKeys = %v, want %v", got, want)
	}
}

func TestRepoOwnLighthouseTomlLoads(t *testing.T) {
	setBinary(t, "v0.41.2")
	if _, err := Load("../../lighthouse.toml"); err != nil {
		t.Fatal(err)
	}
}

func TestRunRejectsUnknownKey(t *testing.T) {
	path := writeRepo(t, "[test_gate]\ncomand = \"make test\"\n", "v0.41.2")
	t.Setenv("LIGHTHOUSE_TOML", path)
	var out, errOut strings.Builder
	if rc := Run([]string{"test_gate.x"}, &out, &errOut); rc != 2 || !strings.Contains(errOut.String(), "unknown key test_gate.comand") {
		t.Fatalf("rc = %d, stderr %q", rc, errOut.String())
	}
}

func TestTolerantSkipsUnknownKeys(t *testing.T) {
	path := writeRepo(t, "[test_gate]\ncomand = \"make test\"\n", "v0.41.2")
	if _, err := LoadTolerant(path); err != nil {
		t.Errorf("LoadTolerant: %v", err)
	}
	if _, err := ParseTolerant([]byte("[labels]\nneeds_mind = \"x\"\n"), path); err != nil {
		t.Errorf("ParseTolerant: %v", err)
	}
}

func TestUnknownKeysEmptyNestedTable(t *testing.T) {
	for _, body := range []string{"[test_gate.typo]\n", "[forge.bogus]\n"} {
		raw := map[string]any{}
		if _, err := toml.Decode(body, &raw); err != nil {
			t.Fatal(err)
		}
		if got := unknownKeys(raw); len(got) != 1 {
			t.Errorf("%q: unknownKeys = %v, want the empty table", body, got)
		}
	}
	raw := map[string]any{}
	if _, err := toml.Decode("[forge.board]\n[forge.board.status_options]\n", &raw); err != nil {
		t.Fatal(err)
	}
	if got := unknownKeys(raw); len(got) != 0 {
		t.Errorf("known empty tables flagged: %v", got)
	}
}

func TestUnknownKeysDerivedForgeKeys(t *testing.T) {
	raw := map[string]any{}
	if _, err := toml.Decode("[forge]\nowner = \"o\"\nname = \"n\"\n", &raw); err != nil {
		t.Fatal(err)
	}
	if got := unknownKeys(raw); len(got) != 2 {
		t.Errorf("unknownKeys = %v, want forge.name and forge.owner", got)
	}
	if !IsKnownKey("forge.owner") {
		t.Error("IsKnownKey must keep accepting the derived CLI key")
	}
}

func TestStatusKeysAreKnown(t *testing.T) {
	for _, key := range []string{"forge.status", "labels.status_todo", "labels.status_in_progress", "labels.status_controller"} {
		if !IsKnownKey(key) {
			t.Errorf("IsKnownKey(%s) = false, want true", key)
		}
	}
}

func TestDesignMetricsContractsNotFlagged(t *testing.T) {
	setBinary(t, "v0.41.2")
	body := "[[design_metrics.contracts]]\nname = \"a\"\nkind = \"forbidden\"\nfrom = [\"internal/store\"]\nto = [\"internal/forge\"]\n"
	path := writeRepo(t, body, "v0.41.2")
	if _, err := Load(path); err != nil {
		t.Fatalf("Load rejected a valid [[design_metrics.contracts]]: %v", err)
	}
}

// [decisions] belongs to internal/decision: config check must not call it unknown. Red when
// "decisions" leaves ownedTables.
func TestUnknownKeyDecisionsTableAllowed(t *testing.T) {
	path := writeRepo(t, "[decisions.workflow-push]\ndecider = \"rule\"\n", "v0.41.2")
	if _, err := Load(path); err != nil {
		t.Errorf("Load: %v, want [decisions.workflow-push] accepted", err)
	}
}

// [question_rights] belongs to internal/questionright: config check must not call it unknown.
// Red when "question_rights" leaves ownedTables.
func TestUnknownKeyQuestionRightsTableAllowed(t *testing.T) {
	path := writeRepo(t, "[question_rights]\ntechnical = \"self\"\n", "v0.41.2")
	if _, err := Load(path); err != nil {
		t.Errorf("Load: %v, want [question_rights] accepted", err)
	}
}

// Classification: unit; guards that the schema knows the two extra strategy keys of [paths].
// A change that drops one from the schema makes Parse report an unknown key and fails it.
func TestPathsExtraStrategiesKnown(t *testing.T) {
	setBinary(t, "v0.41.2")
	body := "[paths]\ntaste_strategy = \"docs/t.md\"\ncontext_strategy = \"docs/c.md\"\n"
	if _, err := Parse([]byte(body), "lighthouse.toml"); err != nil && strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("flagged: %v", err)
	}
}
