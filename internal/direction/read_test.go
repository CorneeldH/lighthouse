package direction

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

func readFixture(t *testing.T, over map[string]string) Direction {
	t.Helper()
	d, err := Read(fixture(t, over), protocol.Source{})
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return d
}

const (
	readTOMLFile = "lighthouse.toml"
	coreAreaFile = "docs/areas/core.md"
	headingsFile = ".lighthouse/headings.toml"
)

const richStrategyNL = `# Strategie

## Diagnose

Eerste alinea
op twee regels.

Tweede alinea met [link](a.md).

## Voor wie

1. Eerste doelgroep
2. Tweede doelgroep
   met voortzetting
3. Derde
4. Vierde

## Leidend beleid

- beleid een
- beleid twee

## Bewust niet

- **S1** Productmonitoring: niet doen
- **S2** twee

## Bewust open

- **O1** x

## Roadmap

x
`

const richStrategyEN = `# Strategy

## Diagnosis

Eerste alinea
op twee regels.

Tweede alinea met [link](a.md).

## For whom

1. Eerste doelgroep
2. Tweede doelgroep
   met voortzetting
3. Derde
4. Vierde

## Guiding policy

- beleid een
- beleid twee

## Deliberately not

- **S1** Productmonitoring: niet doen
- **S2** twee

## Deliberately open

- **O1** x

## Roadmap

x
`

const wantDiagnosis = "Eerste alinea\nop twee regels.\n\nTweede alinea met [link](a.md)."

// wantStrategy is what richStrategyNL and richStrategyEN read as; both share one layout.
var wantStrategy = &Strategy{
	Path:      strategyPath,
	Diagnosis: Section{Text: wantDiagnosis, Line: 3},
	Audience: []Item{
		{Text: "Eerste doelgroep", Line: 12},
		{Text: "Tweede doelgroep met voortzetting", Line: 13},
		{Text: "Derde", Line: 15},
		{Text: "Vierde", Line: 16},
	},
	Policy: []Item{{Text: "beleid een", Line: 20}, {Text: "beleid twee", Line: 21}},
	NotNow: []Item{{ID: "S1", Text: "Productmonitoring: niet doen", Line: 25}, {ID: "S2", Text: "twee", Line: 26}},
}

// Classification: unit; guards that Read takes every document from the file system through the
// headings table, in both languages. A change that reads only one language, or drops the list
// parsers, fails it.
func TestReadFullDocument(t *testing.T) {
	for _, c := range []struct {
		name     string
		strategy string
		area     string
	}{
		{"full_nl", richStrategyNL, validArea("- **N1** niet dit → init\n- **N2** of dat\n")},
		{"full_en", richStrategyEN, englishArea("- **N1** niet dit → init\n- **N2** of dat\n")},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := readFixture(t, map[string]string{strategyPath: c.strategy, coreAreaFile: c.area})
			if !d.Configured || d.Findings == nil || len(d.Findings) != 0 {
				t.Errorf("Configured = %v, Findings = %#v", d.Configured, d.Findings)
			}
			if !reflect.DeepEqual(d.Strategy, wantStrategy) {
				t.Errorf("Strategy = %+v, want %+v", d.Strategy, wantStrategy)
			}
			wantCore := Area{
				Name: "core", Path: coreAreaFile, Crux: Section{Text: "x", Line: 3},
				Policy: []Item{{Text: "x", Line: 9}},
				NotNow: []Item{{ID: "N1", Text: "niet dit → init", Line: 13, Target: "init"}, {ID: "N2", Text: "of dat", Line: 14}},
			}
			if len(d.Areas) != 2 || d.Areas[1].Name != "init" || !reflect.DeepEqual(d.Areas[0], wantCore) {
				t.Errorf("Areas = %+v, want core %+v then init", d.Areas, wantCore)
			}
		})
	}
}

// Classification: unit; guards that a repo without direction keys reads as "not configured"
// without loading the headings table. A change that loads it first fails it.
func TestReadOptOut(t *testing.T) {
	d := readFixture(t, map[string]string{
		readTOMLFile: "[project]\nlanguage = \"nl\"\n",
		headingsFile: del,
	})
	if d.Configured || d.Strategy != nil {
		t.Errorf("Configured/Strategy = %v/%v", d.Configured, d.Strategy)
	}
	if d.Areas == nil || len(d.Areas) != 0 || d.Findings == nil || len(d.Findings) != 0 {
		t.Errorf("Areas = %#v, Findings = %#v", d.Areas, d.Findings)
	}
}

// Classification: unit; guards that a missing strategy file is data (null plus a finding), not an error.
func TestReadMissingFile(t *testing.T) {
	d := readFixture(t, map[string]string{strategyPath: del})
	if d.Strategy != nil {
		t.Errorf("Strategy = %+v", d.Strategy)
	}
	if len(d.Findings) == 0 {
		t.Error("no finding for the missing strategy")
	}
	if len(d.Areas) != 2 {
		t.Errorf("areas lost: %+v", d.Areas)
	}
}

// Classification: unit; guards that a form error does not stop the read.
func TestReadExtraHeading(t *testing.T) {
	d := readFixture(t, map[string]string{strategyPath: strings.Replace(validStrategy, "## Roadmap", "## Foo\n\nx\n\n## Roadmap", 1)})
	if !strings.Contains(strings.Join(d.Findings, "\n"), "## Foo") {
		t.Errorf("Findings = %q", d.Findings)
	}
	if d.Strategy == nil || d.Strategy.Diagnosis.Text != "x" || len(d.Strategy.NotNow) != 2 {
		t.Errorf("rest not read: %+v", d.Strategy)
	}
}

// Classification: unit; guards Target of an area not-now item and that the ID leaves the text.
func TestReadAreaTarget(t *testing.T) {
	d := readFixture(t, nil)
	n := d.Areas[0].NotNow
	if len(n) != 2 || n[0].ID != "N1" || n[0].Target != "init" || n[0].Text != "niet dit → init" || n[1].Target != "" {
		t.Errorf("NotNow = %+v", n)
	}
}

// Classification: unit; guards that fenced code is not read as content.
func TestReadFencedCode(t *testing.T) {
	strategy := strings.Replace(validStrategy, "- **S2** twee\n", "- **S2** twee\n\n```\n- **S9** in code\n```\n", 1)
	d := readFixture(t, map[string]string{strategyPath: strategy})
	if n := d.Strategy.NotNow; len(n) != 2 {
		t.Errorf("NotNow = %+v", n)
	}
}

// Classification: unit; guards a repo with areas but no strategy path.
func TestReadStrategyNullWithAreas(t *testing.T) {
	toml := strings.Replace(validTOML, "strategy = \"docs/strategy.md\"\n", "strategy = \"\"\n", 1)
	d := readFixture(t, map[string]string{readTOMLFile: toml})
	if !d.Configured || d.Strategy != nil || len(d.Areas) != 2 {
		t.Errorf("Configured=%v Strategy=%v Areas=%d", d.Configured, d.Strategy, len(d.Areas))
	}
}

// Classification: unit; guards that no list marshals as null, so the TS types stay arrays.
func TestReadEmptyJSONArrays(t *testing.T) {
	root := fixture(t, map[string]string{
		readTOMLFile: "[paths]\nstrategy = \"docs/strategy.md\"\n",
		strategyPath: "## Diagnose\n\n## Voor wie\n\n## Leidend beleid\n\n## Bewust niet\n\n## Bewust open\n\n## Roadmap\n",
	})
	d, err := Read(root, protocol.Source{})
	if err != nil {
		t.Fatal(err)
	}
	d.Findings = []string{}
	b, _ := json.Marshal(d)
	for _, w := range []string{`"areas":[]`, `"findings":[]`, `"audience":[]`, `"policy":[]`, `"not_now":[]`} {
		if !strings.Contains(string(b), w) {
			t.Errorf("%s lacks %s", b, w)
		}
	}
	if strings.Contains(strings.ReplaceAll(string(b), `"strategy":`, ""), "null") {
		t.Errorf("null in %s", b)
	}
	opt, _ := Read(fixture(t, map[string]string{readTOMLFile: "", headingsFile: del}), protocol.Source{})
	b, _ = json.Marshal(opt)
	if !strings.Contains(string(b), `"strategy":null`) || !strings.Contains(string(b), `"areas":[]`) || !strings.Contains(string(b), `"findings":[]`) {
		t.Errorf("opt-out JSON = %s", b)
	}
}

// Classification: unit; guards that the comments of the init templates are no content.
// A change that stops stripping comments puts the comment text in the sections.
func TestReadTemplateComments(t *testing.T) {
	table, err := config.LoadHeadingsFile("../../pack/core/headings.toml")
	if err != nil {
		t.Fatal(err)
	}
	marker := regexp.MustCompile(`\{\{heading:(\w+)\}\}`)
	render := func(name string) string {
		b, err := os.ReadFile(filepath.Join("../../pack/core/templates", name))
		if err != nil {
			t.Fatal(err)
		}
		return marker.ReplaceAllStringFunc(string(b), func(m string) string {
			h, err := table.Heading(marker.FindStringSubmatch(m)[1], "nl")
			if err != nil {
				t.Fatal(err)
			}
			return h
		})
	}
	d := readFixture(t, map[string]string{strategyPath: render("strategy.md"), coreAreaFile: render("area.md")})
	s := d.Strategy
	if s.Diagnosis.Text != "" || len(s.Audience)+len(s.Policy)+len(s.NotNow) != 0 {
		t.Errorf("strategy not empty: %+v", s)
	}
	if c := d.Areas[0]; c.Crux.Text != "" || len(c.Policy)+len(c.NotNow) != 0 {
		t.Errorf("area not empty: %+v", c)
	}
	want := Check(fixture(t, map[string]string{strategyPath: render("strategy.md"), coreAreaFile: render("area.md")}))
	if strings.Join(d.Findings, "|") != strings.Join(want, "|") {
		t.Errorf("Findings = %q, want %q", d.Findings, want)
	}
}

// Classification: unit; guards that stripComments blanks inline and multi-line comments and keeps line count.
func TestStripComments(t *testing.T) {
	got := stripComments([]string{"a <!-- b --> c", "<!--", "x", "--> d", "e"})
	want := []string{"a  c", "", "", " d", "e"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Classification: unit; guards that a "<!--" in an inline code span opens no comment, also when
// the span wraps, and that a lone backtick hides no real comment.
func TestStripCommentsCodeSpan(t *testing.T) {
	got := stripComments([]string{"a `<!--` b <!-- c --> d", "``x ` <!--`` e", "`f", "<!--` g", "", "h ` i <!-- j --> k"})
	want := []string{"a `<!--` b  d", "``x ` <!--`` e", "`f", "<!--` g", "", "h ` i  k"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Classification: unit; guards that a crux naming "<!--" in code keeps its text and the sections
// after it. A reader that takes it for an open comment blanks the rest of the file.
func TestReadCommentOpenerInCode(t *testing.T) {
	area := "# core\n\n## Crux\n\nKeep `<!-- lighthouse` markers.\n\n```\n<!-- fenced\n```\n\n## Guiding policy\n\n- beleid\n"
	d := readFixture(t, map[string]string{coreAreaFile: area})
	core := d.Areas[0]
	if want := "Keep `<!-- lighthouse` markers."; core.Crux.Text != want {
		t.Errorf("Crux = %q, want %q", core.Crux.Text, want)
	}
	if want := []Item{{Text: "beleid", Line: 13}}; !reflect.DeepEqual(core.Policy, want) {
		t.Errorf("Policy = %+v, want %+v", core.Policy, want)
	}
}

// Classification: unit; guards that a strict-config error (invalid schedule) is no Read error.
func TestReadLenientConfig(t *testing.T) {
	d := readFixture(t, map[string]string{readTOMLFile: validTOML + "\n[[schedule]]\nname = 5\n"})
	if d.Strategy == nil {
		t.Error("no data")
	}
}

// Classification: unit; guards that an unparsable toml is the one Read error.
func TestReadUnparsableTOML(t *testing.T) {
	if _, err := Read(fixture(t, map[string]string{readTOMLFile: "[[["}), protocol.Source{}); err == nil {
		t.Error("lighthouse.toml: no error")
	}
	if _, err := Read(fixture(t, map[string]string{headingsFile: "[[["}), protocol.Source{}); err == nil {
		t.Error("headings.toml: no error")
	}
}

// Classification: unit; guards 1-based line numbers of headings and items.
func TestReadLineNumbers(t *testing.T) {
	d := readFixture(t, map[string]string{strategyPath: richStrategyNL})
	s := d.Strategy
	if s.Diagnosis.Line != 3 || s.Audience[0].Line != 12 || s.Audience[1].Line != 13 || s.NotNow[0].Line != 25 {
		t.Errorf("lines = %d %d %d %d", s.Diagnosis.Line, s.Audience[0].Line, s.Audience[1].Line, s.NotNow[0].Line)
	}
}
