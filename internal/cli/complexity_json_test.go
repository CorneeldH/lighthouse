package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/checkjson"
	"github.com/CorneeldH/lighthouse/internal/complexity"
)

// Classification: these tests fail when `complexity check|show --json` changes its bytes or its
// exit code, drops a finding past the text cut-off, loses the reason of a COULD NOT CHECK, or
// prints nothing on stdout for a usage error that is exit 3. They observe stdout, stderr and the
// exit code of the whole command, with a fake measurement.

func complexityHard(n int) []complexity.Score {
	out := make([]complexity.Score, 0, n)
	for i := range n {
		out = append(out, complexity.Score{Lang: complexity.LangGo, File: "a.go", Line: i + 1,
			Func: fmt.Sprintf("F%d", i), Axis: complexity.Cyclomatic, Score: 21})
	}
	return out
}

type complexityJSONCase struct {
	name, golden string
	baseline     string
	scores       []complexity.Score
	unchecked    []complexity.UncheckedError
	args         []string
	code         int
}

func complexityJSONCases() []complexityJSONCase {
	cognitive := []complexity.Score{
		{Lang: complexity.LangGo, File: "a.go", Line: 3, Func: "A", Axis: complexity.Cognitive, Score: 16},
		{Lang: complexity.LangGo, File: "b.go", Line: 7, Func: "B", Axis: complexity.Cognitive, Score: 26},
	}
	repeated := []complexity.Score{
		{Lang: complexity.LangGo, File: "c.go", Line: 4, Func: `"x"`, Axis: complexity.RepeatedStrings, Score: 3},
	}
	tight := "[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 0\nrepeated_strings = 0\n"
	loose := "[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 1\nrepeated_strings = 0\n"
	noTool := []complexity.UncheckedError{{Lang: complexity.LangGo, Reason: "no tool"}}
	return []complexityJSONCase{
		{"clean", "complexity_check_clean.json", tight, nil, nil, []string{"check"}, 0},
		{"hard limit", "complexity_check_hard.json", "[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 2\nrepeated_strings = 0\n", cognitive, nil, []string{"check"}, 1},
		{"counter rise", "complexity_check_rise.json", tight, append(cognitive[:1:1], repeated...), nil, []string{"check"}, 1},
		{"dropped", "complexity_check_dropped.json", loose, nil, nil, []string{"check"}, 0},
		{"dropped require tight", "complexity_check_require_tight.json", loose, nil, nil, []string{"check", "--require-tight"}, 1},
		{"no baseline", "complexity_check_no_baseline.json", "", nil, nil, []string{"check"}, 0},
		{"could not check", "complexity_check_could_not_check.json", tight, nil, noTool, []string{"check"}, 3},
		{"hard and not measurable", "complexity_check_hard_unchecked.json", tight, complexityHard(1), noTool, []string{"check"}, 1},
		{"show", "complexity_show.json", loose, cognitive, nil, []string{"show"}, 0},
		{"show broken baseline", "complexity_show_could_not_check.json", "[go\n", cognitive, nil, []string{"show"}, 3},
		{"show not measurable", "complexity_show_not_measurable.json", tight, nil, noTool, []string{"show"}, 3},
	}
}

func (tc complexityJSONCase) run(t *testing.T, asJSON bool) (int, string, string) {
	t.Helper()
	files := map[string]string{}
	if tc.baseline != "" {
		files[complexity.BaselineFile] = tc.baseline
	}
	newImportsRepo(t, "", files)
	args := append([]string{}, tc.args...)
	args = append(args, "--lang", "go")
	if asJSON {
		args = append(args, "--json")
	}
	return execComplexity(t, fakeGoMeasure(tc.scores, tc.unchecked), args...)
}

// Red when `complexity check|show --json` changes its bytes, its exit code, or prints more than one line.
func TestComplexityJSON_Golden(t *testing.T) {
	for _, tc := range complexityJSONCases() {
		var out string
		ok := t.Run(tc.name, func(t *testing.T) {
			code, o, errOut := tc.run(t, true)
			if code != tc.code || strings.Count(o, "\n") != 1 {
				t.Fatalf(outFmt, code, o, errOut)
			}
			out = o
		})
		if ok {
			compareGolden(t, tc.golden, out)
		}
	}
}

// Red when `--json` changes the exit code of `complexity check|show`, or drops the stderr line
// of a COULD NOT CHECK.
func TestComplexityJSONExitCodesUnchanged(t *testing.T) {
	for _, tc := range complexityJSONCases() {
		t.Run(tc.name, func(t *testing.T) {
			plain, _, plainErr := tc.run(t, false)
			withJSON, _, jsonErr := tc.run(t, true)
			if plain != tc.code || withJSON != tc.code || plainErr != jsonErr {
				t.Errorf("exit without --json %d, with %d, want %d; stderr %q vs %q", plain, withJSON, tc.code, plainErr, jsonErr)
			}
		})
	}
}

func decodeComplexityJSON(t *testing.T, out string) checkjson.Envelope {
	t.Helper()
	var env checkjson.Envelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout is no JSON: %v\n%s", err, out)
	}
	return env
}

// Red when the JSON stops at the maxHard cut-off of the text form.
func TestComplexityCheckJSONListsAllHard(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	code, text, textErr := execComplexity(t, fakeGoMeasure(complexityHard(25), nil), "check", "--lang", "go")
	if code != 1 || !strings.Contains(text, "… and 5 more") {
		t.Fatalf("text form: code=%d stdout=%q stderr=%q", code, text, textErr)
	}
	code, out, errOut := execComplexity(t, fakeGoMeasure(complexityHard(25), nil), "check", "--lang", "go", "--json")
	env := decodeComplexityJSON(t, out)
	if code != 1 || len(env.Findings) != 25 || env.Findings[24].Line != 25 || env.Findings[24].Key != "complexity.hard-cyclomatic" {
		t.Errorf("code=%d findings=%d stderr=%q", code, len(env.Findings), errOut)
	}
}

// Red when a usage error under --json leaves stdout empty, changes the exit code 3, or loses the
// stderr line: the envelope carries the reason complexityUnchecked writes.
func TestComplexityJSONUsageErrors(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	for _, tc := range []struct {
		args   []string
		reason string
	}{
		{[]string{"check", "--json", "--lang", "ruby"}, `unknown --lang "ruby": use go or node`},
		{[]string{"show", "--json", "--lang", "ruby"}, `unknown --lang "ruby": use go or node`},
		{[]string{"check", "--json", "extra"}, `unexpected argument "extra"`},
		{[]string{"show", "--json", "extra"}, `unexpected argument "extra"`},
	} {
		code, out, errOut := execComplexity(t, nil, tc.args...)
		want := `{"status":"could_not_check","findings":[],"reason":` + jsonString(tc.reason) + "}\n"
		if code != 3 || out != want || errOut != "complexity: COULD NOT CHECK — "+tc.reason+"\n" {
			t.Errorf("%q: code=%d stdout=%q stderr=%q", tc.args, code, out, errOut)
		}
	}
}

// Red when a COULD NOT CHECK before the measurement (no repository root) bypasses the envelope.
func TestComplexityJSONNoRepoRoot(t *testing.T) {
	t.Setenv("LIGHTHOUSE_REPO_ROOT", "")
	t.Chdir(t.TempDir())
	code, out, errOut := execComplexity(t, nil, "check", "--json", "--lang", "go")
	env := decodeComplexityJSON(t, out)
	if code != 3 || env.Status != checkjson.StatusCouldNotCheck || !strings.HasPrefix(env.Reason, "repository root not found") ||
		!strings.HasPrefix(errOut, "complexity: COULD NOT CHECK — repository root not found") {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

// Red when tighten gains a --json flag: it writes a file, its result is the file.
func TestComplexityTightenHasNoJSON(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	code, out, errOut := execComplexity(t, fakeGoMeasure(nil, nil), "tighten", "--json")
	if code != 3 || out != "" || !strings.Contains(errOut, "unknown flag: --json") {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}
