package complexity

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type measureFunc = func(root string, env Env) ([]Score, []UncheckedError, error)

// fixed is a fake measurement that returns the same result on every call.
func fixed(scores []Score, unchecked ...UncheckedError) measureFunc {
	return func(string, Env) ([]Score, []UncheckedError, error) { return scores, unchecked, nil }
}

func goOnly(scores []Score, unchecked ...UncheckedError) Options {
	return Options{Langs: []Lang{LangGo}, Measure: map[Lang]measureFunc{LangGo: fixed(scores, unchecked...)}}
}

func goScore(file string, line int, fn string, axis Axis, score int) Score {
	return Score{LangGo, file, line, fn, axis, score}
}

func cognitiveScores(n int) []Score {
	var out []Score
	for i := 0; i < n; i++ {
		out = append(out, goScore("c.go", i+1, fmt.Sprintf("C%d", i), Cognitive, 16))
	}
	return out
}

// judge runs one of Run, Show or Tighten in a fresh root with an optional baseline.
func judge(t *testing.T, root string, o Options, f func(Options, Env) int) (int, string, string) {
	t.Helper()
	o.Root = root
	var out, errb bytes.Buffer
	code := f(o, Env{Stdout: &out, Stderr: &errb})
	return code, out.String(), errb.String()
}

func rootWith(t *testing.T, baseline string) string {
	t.Helper()
	root := t.TempDir()
	if baseline != "" {
		if err := os.WriteFile(filepath.Join(root, BaselineFile), []byte(baseline), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func hasLine(out, line string) bool {
	for _, l := range strings.Split(out, "\n") {
		if l == line {
			return true
		}
	}
	return false
}

func readBaseline(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, BaselineFile))
	if errors.Is(err, os.ErrNotExist) {
		return "<absent>"
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func tighten(init bool) func(Options, Env) int {
	return func(o Options, env Env) int { return Tighten(o, env, init) }
}

func TestRunHardLimitEqualIsGreen(t *testing.T) {
	o := goOnly([]Score{goScore("a.go", 3, "F", Cyclomatic, 20), goScore("a.go", 3, "F", Cognitive, 25)})
	code, out, errb := judge(t, rootWith(t, ""), o, Run)
	if code != 0 || strings.Contains(out, "hard-") {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 without hard findings", code, out, errb)
	}
}

func TestRunHardLimitAbove(t *testing.T) {
	tests := []struct {
		name  string
		score Score
		want  string
	}{
		{"cyclomatic", goScore("a.go", 3, "F", Cyclomatic, 21), "a.go:3: hard-cyclomatic F — cyclomatic 21 > 20"},
		{"cognitive", goScore("a.go", 3, "F", Cognitive, 26), "a.go:3: hard-cognitive F — cognitive 26 > 25"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, _ := judge(t, rootWith(t, ""), goOnly([]Score{tt.score}), Run)
			if code != 1 || !hasLine(out, tt.want) {
				t.Errorf("exit %d, stdout %q; want 1 with %q", code, out, tt.want)
			}
		})
	}
}

func TestRunHardLimitTruncates(t *testing.T) {
	var scores []Score
	for i := 25; i >= 1; i-- { // reverse order: the output must be sorted
		scores = append(scores, goScore(fmt.Sprintf("f%02d.go", i), 1, "F", Cyclomatic, 21))
	}
	code, out, _ := judge(t, rootWith(t, ""), goOnly(scores), Run)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if n := strings.Count(out, "hard-cyclomatic"); n != 20 {
		t.Errorf("%d finding lines, want 20:\n%s", n, out)
	}
	if !hasLine(out, "… and 5 more") {
		t.Errorf("no truncation line in:\n%s", out)
	}
	if !strings.Contains(out, "f01.go:1:") || !strings.Contains(out, "f20.go:1:") || strings.Contains(out, "f21.go") {
		t.Errorf("want f01..f20 shown and f21 cut, got:\n%s", out)
	}
}

const goBaseline = "[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 3\nrepeated_strings = 0\n"

// goBaselineNoRepeated is a baseline from before the repeated_strings key.
const goBaselineNoRepeated = "[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 3\n"

func TestRunCounterRise(t *testing.T) {
	code, out, _ := judge(t, rootWith(t, goBaseline), goOnly(cognitiveScores(4)), Run)
	want := "complexity-baseline.toml:3: counter-rise go.cognitive_over_15 — cognitive 4 > 3"
	if code != 1 || !hasLine(out, want) {
		t.Errorf("exit %d, stdout %q; want 1 with %q", code, out, want)
	}
}

func TestRunCounterDropHints(t *testing.T) {
	code, out, _ := judge(t, rootWith(t, goBaseline), goOnly(cognitiveScores(2)), Run)
	want := "go.cognitive_over_15 dropped from 3 to 2: run lighthouse complexity tighten"
	if code != 0 || !hasLine(out, want) {
		t.Errorf("exit %d, stdout %q; want 0 with %q", code, out, want)
	}
}

func TestRunNoBaselineStillJudgesHardLimit(t *testing.T) {
	code, out, _ := judge(t, rootWith(t, ""), goOnly([]Score{goScore("a.go", 3, "F", Cognitive, 26)}), Run)
	if code != 1 || !hasLine(out, "a.go:3: hard-cognitive F — cognitive 26 > 25") {
		t.Errorf("over the limit: exit %d, stdout %q; want 1 with the finding", code, out)
	}
	code, out, _ = judge(t, rootWith(t, ""), goOnly(cognitiveScores(9)), Run)
	want := "no baseline for go: run lighthouse complexity tighten --init"
	if code != 0 || !hasLine(out, want) {
		t.Errorf("under the limit: exit %d, stdout %q; want 0 with %q", code, out, want)
	}
}

func TestRunNoSectionForActiveLang(t *testing.T) {
	opts := func(node []Score) Options {
		return Options{
			Langs:   []Lang{LangNode, LangGo},
			Measure: map[Lang]measureFunc{LangGo: fixed(nil), LangNode: fixed(node)},
		}
	}
	code, out, _ := judge(t, rootWith(t, goBaseline), opts(nil), Run)
	want := "no baseline for node: run lighthouse complexity tighten --init"
	if code != 0 || !hasLine(out, want) || strings.Contains(out, "no baseline for go") {
		t.Errorf("exit %d, stdout %q; want 0 with %q and nothing for go", code, out, want)
	}
	node := []Score{{LangNode, "src/a.js", 7, "f", Cognitive, 26}}
	code, out, _ = judge(t, rootWith(t, goBaseline), opts(node), Run)
	if code != 1 || !hasLine(out, "src/a.js:7: hard-cognitive f — cognitive 26 > 25") {
		t.Errorf("exit %d, stdout %q; want 1 with the node finding", code, out)
	}
}

func TestRunBadBaselineIsUnchecked(t *testing.T) {
	root := rootWith(t, "[go]\ncyclomatic_over_10 = 0\ncognitive_over15 = 3\n")
	code, _, errb := judge(t, root, goOnly(nil), Run)
	if code != 3 || !strings.HasPrefix(errb, "complexity: COULD NOT CHECK — ") || !strings.Contains(errb, "cognitive_over15") {
		t.Errorf("exit %d, stderr %q; want 3 with COULD NOT CHECK naming the key", code, errb)
	}
}

func TestRunRedWinsOverUnchecked(t *testing.T) {
	root := rootWith(t, "[go]\ncyclomatic_over_10 = 1\ncognitive_over_15 = 5\n")
	o := goOnly([]Score{goScore("a.go", 3, "F", Cyclomatic, 21)}, UncheckedError{Lang: LangGo, Axis: Cognitive, Reason: "no plugin"})
	code, out, errb := judge(t, root, o, Run)
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if !hasLine(errb, "complexity: COULD NOT CHECK — go cognitive axis: no plugin") {
		t.Errorf("stderr %q does not name the unmeasured axis", errb)
	}
	// A partial measurement is never compared: 0 against 5 is no drop.
	if strings.Contains(out, "go.cognitive_over_15") {
		t.Errorf("stdout %q compares the unmeasured axis", out)
	}
}

func TestRunUncheckedOnly(t *testing.T) {
	o := goOnly(nil, UncheckedError{Lang: LangGo, Reason: "boom"})
	code, out, errb := judge(t, rootWith(t, goBaseline), o, Run)
	if code != 3 || !hasLine(errb, "complexity: COULD NOT CHECK — go all axes: boom") {
		t.Errorf("exit %d, stderr %q; want 3 with all axes", code, errb)
	}
	if strings.Contains(out, "go.") {
		t.Errorf("stdout %q compares a language that was not measured", out)
	}
	failing := Options{Langs: []Lang{LangGo}, Measure: map[Lang]measureFunc{
		LangGo: func(string, Env) ([]Score, []UncheckedError, error) { return nil, nil, errors.New("git broke") },
	}}
	code, _, errb = judge(t, rootWith(t, ""), failing, Run)
	if code != 3 || !hasLine(errb, "complexity: COULD NOT CHECK — go all axes: git broke") {
		t.Errorf("hard error: exit %d, stderr %q; want 3", code, errb)
	}
}

func TestRunLangsFromManifest(t *testing.T) {
	calls := map[Lang]int{}
	counting := func(l Lang) measureFunc { // lighthouse: allow-language
		return func(string, Env) ([]Score, []UncheckedError, error) { calls[l]++; return nil, nil, nil }
	}
	o := Options{Measure: map[Lang]measureFunc{LangGo: counting(LangGo), LangNode: counting(LangNode)}}

	root := rootWith(t, "")
	if err := os.MkdirAll(filepath.Join(root, ".lighthouse"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifestToml := "version = \"dev\"\npackages = [\"core\", \"go\", \"node\", \"expo\"]\n"
	if err := os.WriteFile(filepath.Join(root, ".lighthouse", "manifest.toml"), []byte(manifestToml), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errb := judge(t, root, o, Run)
	if code != 0 || calls[LangGo] != 1 || calls[LangNode] != 1 || len(calls) != 2 {
		t.Errorf("exit %d, calls %v, stderr %q; want 0 and go and node once each", code, calls, errb)
	}

	calls = map[Lang]int{}
	code, _, errb = judge(t, rootWith(t, ""), o, Run)
	if code != 0 || len(calls) != 0 || !strings.Contains(errb, "no .lighthouse/manifest.toml") {
		t.Errorf("no manifest: exit %d, calls %v, stderr %q; want 0, nothing measured, a line", code, calls, errb)
	}
}

// wideGoFile is a Go file whose one function F has cyclomatic 22, above the hard limit of 20.
func wideGoFile() string {
	src := "package a\n\nfunc F(a, b, c, d, e, f, g, h, i, j, k, l, m, n, o, p, q, r, s, t, u bool) {\n"
	for _, v := range strings.Fields("a b c d e f g h i j k l m n o p q r s t u") {
		src += "\tif " + v + " {\n\t}\n"
	}
	return src + "}\n"
}

// writeFiles writes each name (relative to root) with its content.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// gitIn runs each git command in dir and fails the test on the first error.
func gitIn(t *testing.T, dir string, commands ...[]string) {
	t.Helper()
	for _, args := range commands {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
}

func TestRunDefaultGoMeasure(t *testing.T) {
	root := t.TempDir()
	src := wideGoFile()
	writeFiles(t, root, map[string]string{"a.go": src, "untracked.go": src, "ignored.go": src, ".gitignore": "ignored.go\n"})
	gitIn(t, root, []string{"init", "-q"}, []string{"add", "a.go"})
	code, out, errb := judge(t, root, Options{Langs: []Lang{LangGo}}, Run)
	if code != 1 || !hasLine(out, "a.go:3: hard-cyclomatic F — cyclomatic 22 > 20") ||
		!hasLine(out, "untracked.go:3: hard-cyclomatic F — cyclomatic 22 > 20") || strings.Contains(out, "ignored.go") {
		t.Errorf("exit %d, stdout %q, stderr %q; want 1 with the tracked a.go and the new untracked.go, not the ignored ignored.go", code, out, errb)
	}
}

func TestRunSkipsDeletedTrackedGoFile(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"a.go": wideGoFile(), "gone.go": wideGoFile()})
	gitIn(t, root, []string{"init", "-q"}, []string{"add", "a.go", "gone.go"},
		[]string{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "x"})
	if err := os.Remove(filepath.Join(root, "gone.go")); err != nil {
		t.Fatal(err)
	}
	code, out, errb := judge(t, root, Options{Langs: []Lang{LangGo}}, Run)
	if strings.Contains(errb, "COULD NOT CHECK") || code != 1 || !hasLine(out, "a.go:3: hard-cyclomatic F — cyclomatic 22 > 20") {
		t.Errorf("exit %d, stdout %q, stderr %q; want 1 with a.go measured and no COULD NOT CHECK", code, out, errb)
	}
}

func TestRunDefaultGoMeasureOutsideGitIsUnchecked(t *testing.T) {
	code, _, errb := judge(t, t.TempDir(), Options{Langs: []Lang{LangGo}}, Run)
	if code != 3 || !strings.HasPrefix(errb, "complexity: COULD NOT CHECK — go all axes: ") {
		t.Errorf("exit %d, stderr %q; want 3", code, errb)
	}
}

func TestShowListsHardWithoutJudging(t *testing.T) {
	o := goOnly([]Score{goScore("a.go", 3, "F", Cognitive, 26)})
	code, out, _ := judge(t, rootWith(t, goBaseline), o, Show)
	if code != 0 {
		t.Errorf("exit %d, want 0", code)
	}
	for _, want := range []string{
		"go cyclomatic_over_10 = 0 (baseline 0)",
		"go cognitive_over_15 = 1 (baseline 3)",
		"a.go:3: hard-cognitive F — cognitive 26 > 25",
	} {
		if !hasLine(out, want) {
			t.Errorf("stdout %q lacks %q", out, want)
		}
	}
}

func TestShowUncheckedIsThree(t *testing.T) {
	o := goOnly([]Score{goScore("a.go", 3, "F", Cyclomatic, 21)}, UncheckedError{Lang: LangGo, Axis: Cognitive, Reason: "no plugin"})
	code, out, errb := judge(t, rootWith(t, ""), o, Show)
	if code != 3 || !strings.Contains(errb, "COULD NOT CHECK") {
		t.Errorf("exit %d, stderr %q; want 3", code, errb)
	}
	if !hasLine(out, "go cyclomatic_over_10 = 1") || !hasLine(out, "go cognitive_over_15 not measurable") {
		t.Errorf("stdout %q; want the measured axis and the unmeasured one marked", out)
	}
}

func TestTightenNeverRaises(t *testing.T) {
	root := rootWith(t, goBaseline)
	code, out, _ := judge(t, root, goOnly(cognitiveScores(4)), tighten(false))
	if code != 1 || !hasLine(out, "complexity-baseline.toml:3: counter-rise go.cognitive_over_15 — cognitive 4 > 3") {
		t.Errorf("rise: exit %d, stdout %q; want 1 with counter-rise", code, out)
	}
	if got := readBaseline(t, root); got != goBaseline {
		t.Errorf("rise rewrote the baseline:\n%s", got)
	}

	code, out, _ = judge(t, root, goOnly(cognitiveScores(2)), tighten(false))
	if code != 0 || !hasLine(out, "go.cognitive_over_15 lowered from 3 to 2") {
		t.Errorf("drop: exit %d, stdout %q; want 0 with the lowered line", code, out)
	}
	b, _, err := LoadBaseline(root)
	if err != nil || b.Sections[LangGo] != (Counts{CyclomaticOver10: 0, CognitiveOver15: 2, HasRepeatedStrings: true}) {
		t.Errorf("drop wrote %+v, %v; want go 0/2", b.Sections, err)
	}
}

func TestTightenNothingLoweredKeepsFile(t *testing.T) {
	const handWritten = "# my comment\n[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 3\nrepeated_strings = 0\n"
	root := rootWith(t, handWritten)
	code, _, _ := judge(t, root, goOnly(cognitiveScores(3)), tighten(false))
	if got := readBaseline(t, root); code != 0 || got != handWritten {
		t.Errorf("exit %d, file %q; want 0 and the file untouched", code, got)
	}
}

func TestTightenInitAlwaysWrites(t *testing.T) {
	scores := []Score{goScore("a.go", 1, "A", Cyclomatic, 21), goScore("a.go", 1, "A", Cognitive, 16), goScore("b.go", 1, "B", Cognitive, 30)}
	root := rootWith(t, "")
	code, _, errb := judge(t, root, goOnly(scores), tighten(true))
	if code != 0 {
		t.Fatalf("exit %d, stderr %q; want 0", code, errb)
	}
	want := baselineHeader + "\n[go]\ncyclomatic_over_10 = 1\ncognitive_over_15 = 2\nrepeated_strings = 0\n"
	if got := readBaseline(t, root); got != want {
		t.Errorf("wrote %q, want %q", got, want)
	}

	// Raising is allowed with --init; the section of an inactive language stays.
	root = rootWith(t, "[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 0\n\n[node]\ncyclomatic_over_10 = 7\ncognitive_over_15 = 8\n")
	if code, _, _ := judge(t, root, goOnly(scores), tighten(true)); code != 0 {
		t.Fatalf("exit %d, want 0", code)
	}
	b, _, err := LoadBaseline(root)
	if err != nil || b.Sections[LangGo] != (Counts{CyclomaticOver10: 1, CognitiveOver15: 2, HasRepeatedStrings: true}) || b.Sections[LangNode] != (Counts{CyclomaticOver10: 7, CognitiveOver15: 8}) {
		t.Errorf("wrote %+v, %v; want go 1/2 and node 7/8", b.Sections, err)
	}
}

func TestTightenInitReplacesBrokenBaseline(t *testing.T) {
	root := rootWith(t, "[golang]\ncyclomatic_over_10 = 0\n")
	code, out, _ := judge(t, root, goOnly(cognitiveScores(1)), tighten(true))
	b, _, err := LoadBaseline(root)
	if code != 0 || err != nil || b.Sections[LangGo] != (Counts{CognitiveOver15: 1, HasRepeatedStrings: true}) || !strings.Contains(out, "replaced") {
		t.Errorf("exit %d, stdout %q, baseline %+v, %v; want 0, a replaced line and go 0/1", code, out, b.Sections, err)
	}
}

func TestTightenWithoutInitNeedsBaseline(t *testing.T) {
	root := rootWith(t, "")
	code, _, errb := judge(t, root, goOnly(nil), tighten(false))
	if code != 3 || !strings.Contains(errb, "COULD NOT CHECK") || !strings.Contains(errb, "--init") {
		t.Errorf("exit %d, stderr %q; want 3 with the --init hint", code, errb)
	}
	if got := readBaseline(t, root); got != "<absent>" {
		t.Errorf("wrote %q", got)
	}

	root = rootWith(t, goBaseline)
	o := Options{Langs: []Lang{LangGo, LangNode}, Measure: map[Lang]measureFunc{LangGo: fixed(nil), LangNode: fixed(nil)}}
	code, _, errb = judge(t, root, o, tighten(false))
	if code != 3 || !strings.Contains(errb, "no baseline for node") || !strings.Contains(errb, "--init") {
		t.Errorf("missing section: exit %d, stderr %q; want 3 with the --init hint", code, errb)
	}
	if got := readBaseline(t, root); got != goBaseline {
		t.Errorf("missing section rewrote the baseline: %q", got)
	}
}

func TestTightenRefusesWhenUnchecked(t *testing.T) {
	for _, init := range []bool{false, true} {
		for _, axis := range []Axis{"", Cognitive} {
			for _, existing := range []string{"", goBaseline} {
				name := fmt.Sprintf("init=%v/axis=%q/file=%v", init, axis, existing != "")
				t.Run(name, func(t *testing.T) {
					root := rootWith(t, existing)
					o := goOnly(nil, UncheckedError{Lang: LangGo, Axis: axis, Reason: "x"})
					code, _, errb := judge(t, root, o, tighten(init))
					want := existing
					if want == "" {
						want = "<absent>"
					}
					if got := readBaseline(t, root); code != 3 || got != want {
						t.Errorf("exit %d, file %q, stderr %q; want 3 and %q", code, got, errb, want)
					}
				})
			}
		}
	}
}

func TestRunUnknownLangIsUnchecked(t *testing.T) {
	code, _, errb := judge(t, rootWith(t, ""), Options{Langs: []Lang{"python"}}, Run)
	if code != 3 || !hasLine(errb, `complexity: COULD NOT CHECK — unknown language "python"`) {
		t.Errorf("exit %d, stderr %q; want 3", code, errb)
	}
}

func TestRunRequireTightDropIsRed(t *testing.T) {
	o := goOnly(cognitiveScores(2))
	o.RequireTight = true
	code, out, _ := judge(t, rootWith(t, goBaseline), o, Run)
	want := "go.cognitive_over_15 dropped from 3 to 2: run lighthouse complexity tighten"
	if code != 1 || !hasLine(out, want) {
		t.Errorf("exit %d, stdout %q; want 1 with %q", code, out, want)
	}
}

func TestRunRequireTightEqualIsGreen(t *testing.T) {
	o := goOnly(cognitiveScores(3))
	o.RequireTight = true
	if code, out, _ := judge(t, rootWith(t, goBaseline), o, Run); code != 0 || strings.Contains(out, "dropped") {
		t.Errorf("exit %d, stdout %q; want 0 without a drop line", code, out)
	}
}

func TestRunRequireTightUnmeasuredAxisIsNoDrop(t *testing.T) {
	o := goOnly(nil, UncheckedError{Lang: LangGo, Axis: Cognitive, Reason: "no plugin"})
	o.RequireTight = true
	root := rootWith(t, "[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 5\n")
	code, out, _ := judge(t, root, o, Run)
	if code != 3 || strings.Contains(out, "go.cognitive_over_15") {
		t.Errorf("exit %d, stdout %q; want 3 without a line for the unmeasured axis", code, out)
	}
}

func TestRunRequireTightUncheckedOnlyStaysThree(t *testing.T) {
	o := goOnly(nil, UncheckedError{Lang: LangGo, Reason: "boom"})
	o.RequireTight = true
	code, out, _ := judge(t, rootWith(t, goBaseline), o, Run)
	if code != 3 || strings.Contains(out, "dropped") {
		t.Errorf("exit %d, stdout %q; want 3 without a drop line", code, out)
	}
}

func TestRunRequireTightDropWinsOverUncheckedLang(t *testing.T) {
	o := Options{
		Langs: []Lang{LangGo, LangNode},
		Measure: map[Lang]measureFunc{
			LangGo:   fixed(cognitiveScores(2)),
			LangNode: fixed(nil, UncheckedError{Lang: LangNode, Reason: "no node_modules"}),
		},
		RequireTight: true,
	}
	root := rootWith(t, goBaseline+"[node]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 0\n")
	code, out, errb := judge(t, root, o, Run)
	want := "go.cognitive_over_15 dropped from 3 to 2: run lighthouse complexity tighten"
	if code != 1 || !hasLine(out, want) || !strings.Contains(errb, "complexity: COULD NOT CHECK — node") {
		t.Errorf("exit %d, stdout %q, stderr %q; want 1 with the drop and COULD NOT CHECK node", code, out, errb)
	}
}

func TestRunRequireTightNoSectionIsGreen(t *testing.T) {
	o := goOnly(nil)
	o.RequireTight = true
	root := rootWith(t, "[node]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 0\n")
	code, out, _ := judge(t, root, o, Run)
	want := "no baseline for go: run lighthouse complexity tighten --init"
	if code != 0 || !hasLine(out, want) {
		t.Errorf("exit %d, stdout %q; want 0 with %q", code, out, want)
	}
}

// TestHardScoresTieBreaksOnFunc fails when the Func comparison is dropped from the sort in
// hardScores: two scores equal in language, file, line and axis then keep their input order.
func TestHardScoresTieBreaksOnFunc(t *testing.T) {
	in := []Score{
		goScore("a.go", 1, "b", Cognitive, 99),
		goScore("a.go", 1, "a", Cognitive, 99),
	}
	got := hardScores(in)
	if len(got) != 2 || got[0].Func != "a" || got[1].Func != "b" {
		t.Errorf("hardScores = %+v, want a before b", got)
	}
}

// TestRunBrokenManifestIsThree fails when Run reads an unparseable .lighthouse/manifest.toml as
// "no manifest" (exit 0, a green gate) instead of ending as COULD NOT CHECK with exit 3.
func TestRunBrokenManifestIsThree(t *testing.T) {
	root := rootWith(t, "")
	if err := os.MkdirAll(filepath.Join(root, ".lighthouse"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".lighthouse", "manifest.toml"), []byte("packages = [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errb := judge(t, root, Options{}, Run)
	if code != 3 || !strings.HasPrefix(errb, "complexity: COULD NOT CHECK — ") {
		t.Errorf("exit %d, stderr %q; want 3 with COULD NOT CHECK", code, errb)
	}
}

// TestShowBrokenBaselineIsThree fails when Show drops the load error of the baseline (exit 0, or
// nothing on stderr) instead of exit 3 with the error naming the baseline file.
func TestShowBrokenBaselineIsThree(t *testing.T) {
	root := rootWith(t, "[go]\ncognitive_over15 = 3\n")
	code, _, errb := judge(t, root, goOnly(nil), Show)
	if code != 3 || !strings.HasPrefix(errb, "complexity: COULD NOT CHECK — ") || !strings.Contains(errb, BaselineFile) {
		t.Errorf("exit %d, stderr %q; want 3 with the baseline error", code, errb)
	}
}

// TestRunPrintsGoBeforeNode fails when Run orders the active languages as given (node first) or
// sorts the hard findings without the language as first key: the node line then precedes the go line.
func TestRunPrintsGoBeforeNode(t *testing.T) {
	o := Options{
		Langs: []Lang{LangNode, LangGo},
		Measure: map[Lang]measureFunc{
			LangGo:   fixed([]Score{goScore("z.go", 1, "G", Cyclomatic, 21)}),
			LangNode: fixed([]Score{{LangNode, "a.js", 1, "n", Cyclomatic, 21}}),
		},
	}
	code, out, _ := judge(t, rootWith(t, ""), o, Run)
	goAt := strings.Index(out, "z.go:1: hard-cyclomatic G")
	nodeAt := strings.Index(out, "a.js:1: hard-cyclomatic n")
	if code != 1 || goAt < 0 || nodeAt < 0 || goAt > nodeAt {
		t.Errorf("exit %d, stdout %q; want 1 with the go line before the node line", code, out)
	}
}

// TestTightenOneUpOneDownWritesNothing fails when lowerBaseline writes the lowered node counter
// before the rise of the go counter is judged: the file must stay byte-equal and the exit red.
func TestTightenOneUpOneDownWritesNothing(t *testing.T) {
	const before = goBaseline + "\n[node]\ncyclomatic_over_10 = 2\ncognitive_over_15 = 0\n"
	root := rootWith(t, before)
	o := Options{
		Langs:   []Lang{LangGo, LangNode},
		Measure: map[Lang]measureFunc{LangGo: fixed(cognitiveScores(4)), LangNode: fixed(nil)},
	}
	code, out, _ := judge(t, root, o, tighten(false))
	if got := readBaseline(t, root); code != 1 || got != before || !strings.Contains(out, "counter-rise go.cognitive_over_15") {
		t.Errorf("exit %d, stdout %q, file %q; want 1, a counter-rise and the file untouched", code, out, got)
	}
}

// TestExistingFilesStatErrorNotENOENT fails when existingFiles treats every stat error as a
// missing file: a path below a regular file (ENOTDIR) must be an error, not a silent omission.
func TestExistingFilesStatErrorNotENOENT(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"plain": "x", "a.go": "package a\n"})
	got, err := existingFiles(root, []string{"a.go", "gone.go"})
	if err != nil || len(got) != 1 || got[0] != "a.go" {
		t.Fatalf("existingFiles = %v, %v; want [a.go] and no error", got, err)
	}
	if got, err := existingFiles(root, []string{"plain/b.go"}); err == nil {
		t.Errorf("existingFiles = %v, nil; want an error for ENOTDIR", got)
	}
}

const repeatedHint = "no baseline for go.repeated_strings: run lighthouse init --upgrade, then lighthouse complexity tighten"

const zeroBaselineNoRepeated = "[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 0\n"

const repeatedBaseline = "[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 0\nrepeated_strings = 7\n"

func repScore(file string, line int, quoted string, n int) Score {
	return goScore(file, line, quoted, RepeatedStrings, n)
}

func TestRunRepeatedStringsRise(t *testing.T) {
	scores := []Score{repScore("b.go", 9, `"beta"`, 3), repScore("a.go", 20, `"zz"`, 3), repScore("a.go", 4, `"alpha"`, 2)}
	code, out, _ := judge(t, rootWith(t, repeatedBaseline), goOnly(scores), Run)
	want := []string{
		"complexity-baseline.toml:4: counter-rise go.repeated_strings — repeated-strings 8 > 7",
		`a.go:4: repeated-strings "alpha" — 2 occurrences`,
		`a.go:20: repeated-strings "zz" — 3 occurrences`,
		`b.go:9: repeated-strings "beta" — 3 occurrences`,
	}
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if got := strings.Split(strings.TrimSpace(out), "\n"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("stdout:\n%s\nwant:\n%s", out, strings.Join(want, "\n"))
	}
}

func TestRunRepeatedStringsRiseTruncates(t *testing.T) {
	var scores []Score
	for i := 25; i >= 1; i-- {
		scores = append(scores, repScore(fmt.Sprintf("f%02d.go", i), 1, `"v"`, 3))
	}
	code, out, _ := judge(t, rootWith(t, "[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 0\nrepeated_strings = 0\n"), goOnly(scores), Run)
	if n := strings.Count(out, "repeated-strings \"v\""); code != 1 || n != 20 || !hasLine(out, "… and 5 more") {
		t.Errorf("exit %d, %d lines, stdout:\n%s; want 1, 20 and a 5 more line", code, n, out)
	}
	if !strings.Contains(out, "f01.go:1:") || strings.Contains(out, "f21.go") {
		t.Errorf("want sorted f01..f20, got:\n%s", out)
	}
}

func TestRunRepeatedStringsEqualAndDropAreNotRises(t *testing.T) {
	code, out, _ := judge(t, rootWith(t, repeatedBaseline), goOnly([]Score{repScore("a.go", 1, `"x"`, 7)}), Run)
	if code != 0 || strings.Contains(out, "counter-rise") {
		t.Errorf("equal: exit %d, stdout %q; want 0", code, out)
	}
	code, out, _ = judge(t, rootWith(t, repeatedBaseline), goOnly([]Score{repScore("a.go", 1, `"x"`, 6)}), Run)
	if code != 0 || !hasLine(out, "go.repeated_strings dropped from 7 to 6: run lighthouse complexity tighten") {
		t.Errorf("drop: exit %d, stdout %q; want 0 with the drop hint", code, out)
	}
}

func TestRunRepeatedStringsMissingKeyHints(t *testing.T) {
	scores := []Score{repScore("a.go", 1, `"x"`, 50)}
	for _, tight := range []bool{false, true} {
		o := goOnly(scores)
		o.RequireTight = tight
		code, out, _ := judge(t, rootWith(t, zeroBaselineNoRepeated), o, Run)
		if code != 0 || !hasLine(out, repeatedHint) || strings.Contains(out, "counter-rise") {
			t.Errorf("tight=%v: exit %d, stdout %q; want 0 with the hint and no rise", tight, code, out)
		}
	}
	if _, out, _ := judge(t, rootWith(t, repeatedBaseline), goOnly(nil), Run); strings.Contains(out, "no baseline for go.repeated_strings") {
		t.Errorf("hint printed although the key exists: %q", out)
	}
}

func TestRunRepeatedStringsNeverHard(t *testing.T) {
	code, out, _ := judge(t, rootWith(t, ""), goOnly([]Score{repScore("a.go", 1, `"x"`, 1000)}), Run)
	if code != 0 || strings.Contains(out, "hard-") {
		t.Errorf("exit %d, stdout %q; want 0 without a hard- line", code, out)
	}
}

func TestShowRepeatedStrings(t *testing.T) {
	scores := []Score{repScore("a.go", 1, `"x"`, 5), repScore("b.go", 1, `"y"`, 3)}
	_, out, _ := judge(t, rootWith(t, repeatedBaseline), goOnly(scores), Show)
	if !hasLine(out, "go repeated_strings = 8 (baseline 7)") {
		t.Errorf("stdout %q lacks the measured line with baseline", out)
	}
	code, out, _ := judge(t, rootWith(t, zeroBaselineNoRepeated), goOnly(scores), Show)
	if code != 0 || !hasLine(out, "go repeated_strings = 8 (no baseline)") || !hasLine(out, repeatedHint) {
		t.Errorf("exit %d, stdout %q; want the no-baseline line and the hint", code, out)
	}
}

func TestTightenWritesMissingRepeatedKey(t *testing.T) {
	root := rootWith(t, goBaselineNoRepeated)
	scores := append(cognitiveScores(3), repScore("a.go", 1, `"x"`, 5), repScore("b.go", 1, `"y"`, 3))
	code, out, _ := judge(t, root, goOnly(scores), tighten(false))
	want := goBaselineNoRepeated + "repeated_strings = 8\n"
	if got := readBaseline(t, root); code != 0 || !hasLine(out, "go.repeated_strings set to 8") || !strings.HasSuffix(got, "cognitive_over_15 = 3\nrepeated_strings = 8\n") {
		t.Errorf("exit %d, stdout %q, file %q; want 0, the set line and %q at the end", code, out, got, want)
	}

}

func TestTightenRepeatedOnlyLowers(t *testing.T) {
	root := rootWith(t, repeatedBaseline)
	code, out, _ := judge(t, root, goOnly([]Score{repScore("a.go", 1, `"x"`, 8)}), tighten(false))
	if got := readBaseline(t, root); code != 1 || got != repeatedBaseline || !strings.Contains(out, "counter-rise go.repeated_strings") {
		t.Errorf("rise: exit %d, stdout %q, file %q; want 1 and the file untouched", code, out, got)
	}
	code, out, _ = judge(t, root, goOnly([]Score{repScore("a.go", 1, `"x"`, 4)}), tighten(false))
	b, _, err := LoadBaseline(root)
	if code != 0 || err != nil || b.Sections[LangGo].RepeatedStrings != 4 || !hasLine(out, "go.repeated_strings lowered from 7 to 4") {
		t.Errorf("drop: exit %d, stdout %q, %+v, %v; want 4", code, out, b.Sections[LangGo], err)
	}
}

func TestTightenRepeatedUncheckedLeavesFile(t *testing.T) {
	root := rootWith(t, repeatedBaseline)
	code, _, errb := judge(t, root, goOnly(nil, UncheckedError{Lang: LangGo, Axis: RepeatedStrings, Reason: "boom"}), tighten(false))
	if got := readBaseline(t, root); code != 3 || got != repeatedBaseline || !strings.Contains(errb, "repeated-strings axis") {
		t.Errorf("exit %d, file %q, stderr %q; want 3, the file untouched and the axis named", code, got, errb)
	}
}

func TestTightenInitWritesRepeatedStrings(t *testing.T) {
	tests := []struct {
		name   string
		scores []Score
		want   string
	}{
		{"findings", []Score{repScore("a.go", 1, `"x"`, 5), repScore("b.go", 1, `"y"`, 3)}, "repeated_strings = 8"},
		{"none", nil, "repeated_strings = 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := rootWith(t, "")
			if code, _, errb := judge(t, root, goOnly(tt.scores), tighten(true)); code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errb)
			}
			want := baselineHeader + "\n[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 0\n" + tt.want + "\n"
			if got := readBaseline(t, root); got != want {
				t.Errorf("wrote %q, want %q", got, want)
			}
		})
	}
}

func TestReportUncheckedWholeLangSaysAllAxes(t *testing.T) {
	_, _, errb := judge(t, rootWith(t, ""), goOnly(nil, UncheckedError{Lang: LangGo, Reason: "x"}), Run)
	if !strings.Contains(errb, "go all axes: x") {
		t.Errorf("stderr %q; want \"all axes\"", errb)
	}
}

func TestRunRequireTightRepeatedStrings(t *testing.T) {
	o := goOnly([]Score{repScore("a.go", 1, `"x"`, 6)})
	o.RequireTight = true
	if code, _, _ := judge(t, rootWith(t, repeatedBaseline), o, Run); code != 1 {
		t.Errorf("drop with --require-tight: exit %d, want 1", code)
	}
}

// TestRepeatedHintSuppressedWhenAxisUnchecked fails when the hint is printed for a language whose
// repeated-strings axis could not be measured: then COULD NOT CHECK speaks and exit stays 3.
func TestRepeatedHintSuppressedWhenAxisUnchecked(t *testing.T) {
	u := UncheckedError{Lang: LangGo, Axis: RepeatedStrings, Reason: "boom"}
	for name, f := range map[string]func(Options, Env) int{"run": Run, "show": Show} {
		code, out, errb := judge(t, rootWith(t, zeroBaselineNoRepeated), goOnly(nil, u), f)
		if code != 3 || strings.Contains(out, "repeated_strings: run lighthouse") || !strings.Contains(errb, "COULD NOT CHECK") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want 3 without the hint", name, code, out, errb)
		}
	}
}
