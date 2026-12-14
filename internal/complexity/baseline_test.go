package complexity

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/config"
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
		{"unknown section", "[golang]\ncyclomatic_over_10 = 1\ncognitive_over_15 = 1\n", "unknown key golang"},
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
			if !strings.Contains(err.Error(), "complexity-baseline.toml: ") {
				t.Errorf("error %q lacks file prefix", err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not contain %q", err, tt.want)
			}
		})
	}
}

// TestLoadBaselineQuotedHeaderHasLine fails when sectionLine stops accepting quotes around the
// section name: the keys of ["node"] then get no line and the finding would point at line 0.
func TestLoadBaselineQuotedHeaderHasLine(t *testing.T) {
	b, ok, err := loadFrom(t, "[\"node\"]\ncyclomatic_over_10 = 1\ncognitive_over_15 = 2\n")
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if b.Lines["node."+keyCyclomatic] != 2 || b.Lines["node."+keyCognitive] != 3 {
		t.Errorf("Lines = %v, want lines 2 and 3", b.Lines)
	}
}

// TestLoadBaselineRejectsInlineTableAndDottedKey fails when LoadBaseline stops checking that
// every key has a line (requireLines): such a baseline would be silently green with line 0. That
// guards the first two subcases; "dotted key in section" is already rejected earlier, by
// intKey/parseSection ("is not an integer"), before requireLines runs.
func TestLoadBaselineRejectsInlineTableAndDottedKey(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"inline table", "node = { cyclomatic_over_10 = 1, cognitive_over_15 = 1 }\n", "node.cyclomatic_over_10"},
		{"dotted top-level keys", "node.cyclomatic_over_10 = 1\nnode.cognitive_over_15 = 1\n", "node.cyclomatic_over_10"},
		{"dotted key in section", "[node]\ncyclomatic_over_10 = 1\ncognitive_over_15.x = 1\n", "node.cognitive_over_15"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok, err := loadFrom(t, tt.content)
			if err == nil || ok {
				t.Fatalf("ok=%v err=%v, want error", ok, err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not name %q", err, tt.want)
			}
		})
	}
}

// TestLoadBaselineUnknownSectionsSorted fails when firstUnknownSection stops sorting: map order
// would then make the reported section vary between runs.
func TestLoadBaselineUnknownSectionsSorted(t *testing.T) {
	for i := 0; i < 20; i++ {
		_, _, err := loadFrom(t, "[zeta]\na = 1\n[alpha]\nb = 1\n")
		if err == nil || !strings.Contains(err.Error(), "unknown key alpha") {
			t.Fatalf("run %d: err = %v, want unknown key alpha", i, err)
		}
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

// TestWriteBaselineNegative fails when WriteBaseline stops validating before it writes: a
// negative count would land in the file and make the next load fail.
func TestWriteBaselineNegative(t *testing.T) {
	root := t.TempDir()
	err := WriteBaseline(root, Baseline{Sections: map[Lang]Counts{LangGo: {CyclomaticOver10: -1}}})
	if err == nil || !strings.Contains(err.Error(), "go.cyclomatic_over_10 is negative") {
		t.Fatalf("err = %v, want is negative", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, BaselineFile)); statErr == nil {
		t.Error("baseline must not be written")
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

func TestLoadBaselineRepeatedStringsOptional(t *testing.T) {
	const head = "[go]\ncyclomatic_over_10 = 1\ncognitive_over_15 = 2\n"
	b, ok, err := loadFrom(t, head)
	if err != nil || !ok || b.Sections[LangGo].HasRepeatedStrings {
		t.Fatalf("two keys: ok=%v err=%v counts=%+v; want loaded without repeated_strings", ok, err, b.Sections[LangGo])
	}
	b, _, err = loadFrom(t, head+"repeated_strings = 7\n")
	c := b.Sections[LangGo]
	if err != nil || c.RepeatedStrings != 7 || !c.HasRepeatedStrings || b.Lines["go.repeated_strings"] != 4 {
		t.Errorf("with key: err=%v counts=%+v line=%d; want 7, true, line 4", err, c, b.Lines["go.repeated_strings"])
	}
}

func TestLoadBaselineRepeatedStringsInvalid(t *testing.T) {
	const head = "[go]\ncyclomatic_over_10 = 1\ncognitive_over_15 = 2\n"
	for content, want := range map[string]string{
		head + "repeated_strings = -1\n":                                                "go.repeated_strings is negative",
		head + "repeated_strings = \"x\"\n":                                             "go.repeated_strings is not an integer",
		"[go]\ncyclomatic_over_10 = 1\ncognitive_over_15 = 2\nrepeated = 1\n":           "unknown key go.repeated",
		"[go]\ncyclomatic_over_10 = 1\ncognitive_over_15 = 2\nrepeated_strings = 1.5\n": "go.repeated_strings is not an integer",
	} {
		if _, ok, err := loadFrom(t, content); ok || err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: ok=%v err=%v; want error containing %q", content, ok, err, want)
		}
	}
	// An inline table has no line of its own for repeated_strings: refused like the other keys.
	_, ok, err := loadFrom(t, "go = { cyclomatic_over_10 = 1, cognitive_over_15 = 2, repeated_strings = 3 }\n")
	if ok || err == nil {
		t.Errorf("inline table with repeated_strings: ok=%v err=%v; want an error", ok, err)
	}
}

func TestWriteBaselineRepeatedStrings(t *testing.T) {
	root := t.TempDir()
	in := Baseline{Sections: map[Lang]Counts{
		LangGo:   {CyclomaticOver10: 1, CognitiveOver15: 2, RepeatedStrings: 9, HasRepeatedStrings: true},
		LangNode: {CyclomaticOver10: 3, CognitiveOver15: 4},
	}}
	if err := WriteBaseline(root, in); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(filepath.Join(root, BaselineFile))
	want := baselineHeader + "\n[go]\ncyclomatic_over_10 = 1\ncognitive_over_15 = 2\nrepeated_strings = 9\n\n[node]\ncyclomatic_over_10 = 3\ncognitive_over_15 = 4\n"
	if string(first) != want {
		t.Errorf("wrote %q, want %q", first, want)
	}
	out, _, err := LoadBaseline(root)
	if err != nil || out.Sections[LangGo] != in.Sections[LangGo] || out.Sections[LangNode] != in.Sections[LangNode] {
		t.Fatalf("round trip: %+v, %v", out.Sections, err)
	}
	if err := WriteBaseline(root, out); err != nil {
		t.Fatal(err)
	}
	if second, _ := os.ReadFile(filepath.Join(root, BaselineFile)); string(second) != want {
		t.Errorf("not byte-stable: %q", second)
	}
	if err := WriteBaseline(t.TempDir(), Baseline{Sections: map[Lang]Counts{LangGo: {RepeatedStrings: -1, HasRepeatedStrings: true}}}); err == nil || !strings.Contains(err.Error(), "go.repeated_strings is negative") {
		t.Errorf("negative repeated_strings: err = %v", err)
	}
}

func TestCountOverSumsRepeatedStrings(t *testing.T) {
	scores := []Score{
		{Lang: LangGo, Axis: RepeatedStrings, Score: 3},
		{Lang: LangGo, Axis: RepeatedStrings, Score: 5},
		{Lang: LangNode, Axis: RepeatedStrings, Score: 100},
	}
	got := CountOver(scores, LangGo)
	if got.RepeatedStrings != 8 || !got.HasRepeatedStrings {
		t.Errorf("CountOver = %+v, want 8 and Has", got)
	}
	if empty := CountOver(nil, LangGo); empty.RepeatedStrings != 0 || !empty.HasRepeatedStrings {
		t.Errorf("CountOver(nil) = %+v, want 0 with Has set", empty)
	}
}

func loadWithSkew(t *testing.T, content, repo string) (root string, err error) {
	t.Helper()
	old := config.BinaryVersion
	config.BinaryVersion = func() string { return "v0.41.2" }
	t.Cleanup(func() { config.BinaryVersion = old })
	root = t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".lighthouse"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := "version = \"" + repo + "\"\n"
	if err := os.WriteFile(filepath.Join(root, ".lighthouse", "manifest.toml"), []byte(m), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, BaselineFile), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err = LoadBaseline(root)
	if err == nil {
		t.Fatal("want an error")
	}
	return root, err
}

func TestLoadBaselineUnknownByVersion(t *testing.T) {
	contents := map[string][2]string{
		"section": {"[golang]\ncyclomatic_over_10 = 1\ncognitive_over_15 = 1\n", "golang"},
		"key":     {"[go]\ncyclomatic_over_10 = 1\ncognitive_over15 = 1\n", "go.cognitive_over15"},
	}
	for name, c := range contents {
		content, key := c[0], c[1]
		t.Run(name+" newer", func(t *testing.T) {
			_, err := loadWithSkew(t, content, "v0.43.0")
			got := err.Error()
			if want := "lighthouse.toml: repo draait v0.43.0, deze binary is v0.41.2: lighthouse self-update"; got != want {
				t.Errorf("error %q, want exactly %q", got, want)
			}
		})
		t.Run(name+" equal", func(t *testing.T) {
			root, err := loadWithSkew(t, content, "v0.41.2")
			if want := filepath.Join(root, BaselineFile) + ": unknown key " + key; err.Error() != want {
				t.Errorf("error %q, want exactly %q", err, want)
			}
		})
	}
}
