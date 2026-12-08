package complexity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validBaseline = `[go]
cyclomatic_over_10 = 3
cognitive_over_15 = 2

[node]
cyclomatic_over_10 = 1
cognitive_over_15 = 0
`

func loadFrom(t *testing.T, content string) (Baseline, bool, error) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, BaselineFile), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return LoadBaseline(root)
}

func TestLoadBaselineStrict(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"unknown section", "[golang]\ncyclomatic_over_10 = 1\ncognitive_over_15 = 1\n", "unknown section [golang]"},
		{"unknown key", "[go]\ncyclomatic_over_10 = 1\ncognitive_over15 = 1\n", "unknown key go.cognitive_over15"},
		{"missing key", "[node]\ncyclomatic_over_10 = 1\n", "missing key node.cognitive_over_15"},
		{"negative", "[go]\ncyclomatic_over_10 = 1\ncognitive_over_15 = -1\n", "go.cognitive_over_15 is negative"},
		{"not an integer", "[go]\ncyclomatic_over_10 = \"1\"\ncognitive_over_15 = 1\n", "go.cyclomatic_over_10 is not an integer"},
		{"float", "[go]\ncyclomatic_over_10 = 1.5\ncognitive_over_15 = 1\n", "go.cyclomatic_over_10 is not an integer"},
		{"broken toml", "[go\ncyclomatic_over_10 = 1\n", "complexity-baseline.toml: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok, err := loadFrom(t, tt.content)
			if err == nil {
				t.Fatalf("want error containing %q, got nil", tt.want)
			}
			if ok {
				t.Error("ok must be false on error")
			}
			if !strings.HasPrefix(err.Error(), "complexity-baseline.toml: ") {
				t.Errorf("error %q lacks file prefix", err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not contain %q", err, tt.want)
			}
		})
	}
}

func TestLoadBaselineEmptyIsValid(t *testing.T) {
	b, ok, err := loadFrom(t, "")
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if len(b.Sections) != 0 {
		t.Errorf("Sections = %v, want empty", b.Sections)
	}
}

func TestLoadBaselineMissingIsNotAnError(t *testing.T) {
	_, ok, err := LoadBaseline(t.TempDir())
	if ok || err != nil {
		t.Fatalf("ok=%v err=%v, want false and nil", ok, err)
	}
}

func TestLoadBaselineRecordsLines(t *testing.T) {
	b, ok, err := loadFrom(t, validBaseline)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	want := map[string]int{
		"go.cyclomatic_over_10":   2,
		"go.cognitive_over_15":    3,
		"node.cyclomatic_over_10": 6,
		"node.cognitive_over_15":  7,
	}
	for k, line := range want {
		if b.Lines[k] != line {
			t.Errorf("Lines[%q] = %d, want %d", k, b.Lines[k], line)
		}
	}
	if b.Sections[LangGo] != (Counts{CyclomaticOver10: 3, CognitiveOver15: 2}) {
		t.Errorf("go counts = %+v", b.Sections[LangGo])
	}
}

func TestWriteBaselineRoundTrip(t *testing.T) {
	root := t.TempDir()
	in := Baseline{Sections: map[Lang]Counts{
		LangNode: {CyclomaticOver10: 4, CognitiveOver15: 5},
		LangGo:   {CyclomaticOver10: 1, CognitiveOver15: 0},
	}}
	if err := WriteBaseline(root, in); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(filepath.Join(root, BaselineFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(first), "lighthouse complexity tighten") {
		t.Errorf("header does not mention tighten:\n%s", first)
	}
	if strings.Index(string(first), "[go]") > strings.Index(string(first), "[node]") {
		t.Errorf("go section must come before node:\n%s", first)
	}
	out, ok, err := LoadBaseline(root)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if len(out.Sections) != 2 || out.Sections[LangGo] != in.Sections[LangGo] || out.Sections[LangNode] != in.Sections[LangNode] {
		t.Errorf("round trip: got %v, want %v", out.Sections, in.Sections)
	}
	if err := WriteBaseline(root, out); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(filepath.Join(root, BaselineFile))
	if string(first) != string(second) {
		t.Errorf("not byte-stable:\n%s\n---\n%s", first, second)
	}
}

func TestWriteBaselineOnlyPresentSections(t *testing.T) {
	root := t.TempDir()
	if err := WriteBaseline(root, Baseline{Sections: map[Lang]Counts{LangGo: {}}}); err != nil {
		t.Fatal(err)
	}
	out, _, err := LoadBaseline(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, has := out.Sections[LangNode]; has || len(out.Sections) != 1 {
		t.Errorf("Sections = %v, want only go", out.Sections)
	}
}

func TestCountOverIsStrict(t *testing.T) {
	var scores []Score
	for _, n := range []int{10, 11, 15, 16} {
		scores = append(scores,
			Score{Lang: LangGo, Axis: Cyclomatic, Score: n},
			Score{Lang: LangGo, Axis: Cognitive, Score: n},
			Score{Lang: LangNode, Axis: Cyclomatic, Score: 99},
		)
	}
	got := CountOver(scores, LangGo)
	if got.CyclomaticOver10 != 3 || got.CognitiveOver15 != 1 {
		t.Errorf("CountOver go = %+v, want {3 1}", got)
	}
}
