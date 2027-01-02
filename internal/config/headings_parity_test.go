package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const headingsFixtureDir = "../../tests/pack/fixtures/headings"

// TestHeadingsParity runs the fixtures that tests/pack/test_config_fixtures.py runs against
// headings.py. It fails when the Go port prints, exits or words an error differently.
func TestHeadingsParity(t *testing.T) {
	cases := runFixtureDirs(t, headingsFixtureDir, "LIGHTHOUSE_HEADINGS", "headings.toml", RunHeadings)
	if cases < 10 {
		t.Fatalf("only %d fixture cases under %s", cases, headingsFixtureDir)
	}
}

func TestVariants(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "headings.toml")
	body := "[a]\nnl = \"Een\"\nen = \"One\"\nfr = \"Un\"\n\n[same]\nnl = \"X\"\nen = \"X\"\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_HEADINGS", path)
	tests := []struct {
		key  string
		want []string
	}{
		{"a", []string{"Een", "One", "Un"}},
		{"same", []string{"X"}},
	}
	for _, tt := range tests {
		got, err := Variants(tt.key)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(got, "|") != strings.Join(tt.want, "|") {
			t.Errorf("Variants(%q) = %q, want %q", tt.key, got, tt.want)
		}
	}
	if _, err := Variants("nope"); err == nil {
		t.Error("Variants(unknown) returned no error")
	}
}

// Classification: unit; guards the table of the pack and the language fallback of Heading.
// A change that drops a direction key, or fails instead of falling back to en, fails it.
func TestParseHeadingsDirectionKeys(t *testing.T) {
	data, err := os.ReadFile("../../pack/core/headings.toml")
	if err != nil {
		t.Fatal(err)
	}
	table, err := ParseHeadings(data)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]string{
		"area_crux": {"Crux", "Crux"}, "policy": {"Leidend beleid", "Guiding policy"},
		"not_now": {"Bewust niet", "Deliberately not"}, "strategy_diagnosis": {"Diagnose", "Diagnosis"},
		"strategy_audience": {"Voor wie", "For whom"}, "strategy_roadmap": {"Roadmap", "Roadmap"},
		"tenet_over": {"boven", "over"}, "tenet_evidence": {"Bewijs", "Evidence"},
		"column": {"Kolom", "Column"}, "strategy_open": {"Bewust open", "Deliberately open"},
	}
	for key, w := range want {
		for i, code := range []string{"nl", "en"} {
			got, err := table.Heading(key, code)
			if err != nil || got != w[i] {
				t.Errorf("Heading(%s, %s) = %q, %v; want %q", key, code, got, err, w[i])
			}
		}
	}
	if got, err := table.Heading("policy", "fr"); err != nil || got != "Guiding policy" {
		t.Errorf("fallback = %q, %v", got, err)
	}
	if v, err := table.Variants("tenet_over"); err != nil || strings.Join(v, "|") != "boven|over" {
		t.Errorf("Variants = %q, %v", v, err)
	}
	if _, err := table.Heading("nope", "nl"); err == nil {
		t.Error("unknown key returned no error")
	}
}

// Classification: unit; guards the six heading keys of the architecture docs in the pack table.
// A change that drops a key or alters a variant fails it.
func TestParseHeadingsArchitectureKeys(t *testing.T) {
	data, err := os.ReadFile("../../pack/core/headings.toml")
	if err != nil {
		t.Fatal(err)
	}
	table, err := ParseHeadings(data)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]string{
		"arch_what_it_does":  {"Wat het doet", "What it does"},
		"arch_main_flows":    {"Hoofdstromen", "Main flows"},
		"arch_invariants":    {"Invarianten", "Invariants"},
		"arch_start_reading": {"Waar je begint met lezen", "Where to start reading"},
		"arch_rejected":      {"Afgewezen aanpakken", "Rejected approaches"},
		"arch_pitfalls":      {"Bekende valkuilen", "Known pitfalls"},
	}
	for key, w := range want {
		for i, code := range []string{"nl", "en"} {
			got, err := table.Heading(key, code)
			if err != nil || got != w[i] {
				t.Errorf("Heading(%s, %s) = %q, %v; want %q", key, code, got, err, w[i])
			}
		}
	}
}
