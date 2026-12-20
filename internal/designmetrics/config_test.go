package designmetrics

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeToml(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lighthouse.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestLoadConfigDefaults(t *testing.T) {
	want := Config{
		Threshold: 0.20, StableRounds: 4,
		MinDelta:  MinDelta{Duplication: 0.005, Imports: 2, ChangeAmp: 2, Hotspots: 500},
		DupWindow: 6, DupMinChars: 40, HotspotWindowDays: 90, HotspotMinShared: 5,
	}
	if got := DefaultConfig(); got != want {
		t.Fatalf("DefaultConfig = %+v, want %+v", got, want)
	}
	for name, dir := range map[string]string{
		"no file":  t.TempDir(),
		"no table": writeToml(t, "[project]\nlanguage = \"nl\"\n\n[other]\nx = 1\n"),
	} {
		got, err := LoadConfig(dir)
		if err != nil || got != want {
			t.Errorf("%s: got %+v, %v; want defaults", name, got, err)
		}
	}
}

func TestLoadConfigPartialOverride(t *testing.T) {
	dir := writeToml(t, "[design_metrics]\nthreshold = 0.5\n\n[design_metrics.min_delta]\nimports = 9\n\n[design_metrics.hotspots]\nmin_shared = 7\n")
	got, err := LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := DefaultConfig()
	want.Threshold = 0.5
	want.MinDelta.Imports = 9
	want.HotspotMinShared = 7
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestLoadConfigErrors(t *testing.T) {
	cases := map[string]struct{ body, key string }{
		"unknown key":      {"[design_metrics]\nthresold = 0.1\n", "thresold"},
		"contracts":        {"[[design_metrics.contracts]]\nname = \"x\"\n", "contracts"},
		"negative":         {"[design_metrics]\nthreshold = -0.1\n", "threshold"},
		"stable rounds":    {"[design_metrics]\nstable_rounds = 1\n", "stable_rounds"},
		"window days":      {"[design_metrics.hotspots]\nwindow_days = 0\n", "window_days"},
		"unknown subtable": {"[design_metrics.min_delta]\nfoo = 1\n", "foo"},
	}
	for name, c := range cases {
		_, err := LoadConfig(writeToml(t, c.body))
		if err == nil || !strings.Contains(err.Error(), c.key) {
			t.Errorf("%s: err = %v, want mention of %q", name, err, c.key)
		}
	}
}

func TestLoadConfigIgnoresOtherTables(t *testing.T) {
	if _, err := LoadConfig(writeToml(t, "[whatever]\nfoo = 1\n[design_metrics]\nthreshold = 0.3\n")); err != nil {
		t.Fatalf("other table must be ignored: %v", err)
	}
}

func TestLoadConfigJoinsAllErrors(t *testing.T) {
	_, err := LoadConfig(writeToml(t, "[design_metrics]\nthresold = 1\nstable_rounds = 1\nthreshold = -1\n\n[design_metrics.hotspots]\nwindow_days = 0\n"))
	if err == nil {
		t.Fatal("want error")
	}
	for _, k := range []string{"thresold", "stable_rounds", "threshold", "window_days"} {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("error %q lacks %q", err, k)
		}
	}
}
