package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/complexity"
)

// Classification: these tests fail when `complexity` maps a missing or unknown subcommand, an
// unknown --lang, an extra argument or a flag error to the wrong exit code, when the exit code of
// the run is not passed on, or when --init does not reach Tighten. They observe the exit code and
// the output of the whole command and the file a fake measurement makes tighten write.

func execComplexity(t *testing.T, tune func(*complexity.Options, *complexity.Env), args ...string) (code int, stdout, stderr string) {
	t.Helper()
	complexityTune = tune
	t.Cleanup(func() { complexityTune = nil })
	var out, errOut bytes.Buffer
	root := NewRoot(bytes.NewReader(nil), &out, &errOut)
	root.SetArgs(append([]string{"complexity"}, args...))
	code = execute(root, &errOut)
	return code, out.String(), errOut.String()
}

func fakeGoMeasure(scores []complexity.Score, unchecked []complexity.UncheckedError) func(*complexity.Options, *complexity.Env) {
	return func(o *complexity.Options, _ *complexity.Env) {
		o.Measure = map[complexity.Lang]func(string, complexity.Env) ([]complexity.Score, []complexity.UncheckedError, error){ // lighthouse: allow-language
			complexity.LangGo: func(string, complexity.Env) ([]complexity.Score, []complexity.UncheckedError, error) {
				return scores, unchecked, nil
			},
		}
	}
}

func TestComplexityUnknownSubcommandIsUnchecked(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	for _, args := range [][]string{{}, {"bogus"}} {
		code, out, errOut := execComplexity(t, nil, args...)
		if code != 3 || out != "" || !strings.HasPrefix(errOut, "complexity: COULD NOT CHECK — ") {
			t.Errorf("%q: code=%d stdout=%q stderr=%q", args, code, out, errOut)
		}
	}
	_, _, errOut := execComplexity(t, nil, "bogus")
	if !strings.Contains(errOut, "unknown subcommand bogus") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestComplexityUnknownLangIsUnchecked(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	for _, sub := range []string{"check", "show", "tighten"} {
		code, out, errOut := execComplexity(t, nil, sub, "--lang", "ruby")
		if code != 3 || out != "" || !strings.Contains(errOut, `complexity: COULD NOT CHECK — unknown --lang "ruby": use go or node`) {
			t.Errorf("%s: code=%d stdout=%q stderr=%q", sub, code, out, errOut)
		}
	}
}

func TestComplexityFlagErrorsAreExit3(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	for _, args := range [][]string{
		{"check", "--bogus"},
		{"check", "--lang"},
		{"check", "extra"},
		{"show", "--init"},
		{"tighten", "extra"},
	} {
		code, out, errOut := execComplexity(t, nil, args...)
		if code != 3 || out != "" || !strings.HasPrefix(errOut, "complexity: COULD NOT CHECK — ") {
			t.Errorf("%q: code=%d stdout=%q stderr=%q", args, code, out, errOut)
		}
	}
}

func TestComplexityCheckPassesExitCode(t *testing.T) {
	hard := []complexity.Score{{Lang: complexity.LangGo, File: "a.go", Line: 1, Func: "F", Axis: complexity.Cyclomatic, Score: 21}}
	unchecked := []complexity.UncheckedError{{Lang: complexity.LangGo, Reason: "no tool"}}
	for _, tc := range []struct {
		name      string
		scores    []complexity.Score
		unchecked []complexity.UncheckedError
		want      int
	}{
		{"green", nil, nil, 0},
		{"red", hard, nil, 1},
		{"unchecked", nil, unchecked, 3},
	} {
		newImportsRepo(t, "", map[string]string{})
		code, _, errOut := execComplexity(t, fakeGoMeasure(tc.scores, tc.unchecked), "check", "--lang", "go")
		if code != tc.want {
			t.Errorf("%s: code=%d want %d stderr=%q", tc.name, code, tc.want, errOut)
		}
	}
}

// TestComplexityShowPrintsCounters fails when `show` prints a counter without its measured count
// or without the baseline of the same language and axis: the whole line must read
// `go cognitive_over_15 = 2 (baseline 3)`.
func TestComplexityShowPrintsCounters(t *testing.T) {
	newImportsRepo(t, "", map[string]string{complexity.BaselineFile: "[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 3\n"})
	scores := []complexity.Score{
		{Lang: complexity.LangGo, File: "a.go", Line: 1, Func: "A", Axis: complexity.Cognitive, Score: 16},
		{Lang: complexity.LangGo, File: "a.go", Line: 9, Func: "B", Axis: complexity.Cognitive, Score: 17},
	}
	code, out, errOut := execComplexity(t, fakeGoMeasure(scores, nil), "show", "--lang", "go")
	if code != 0 || !strings.Contains(out, "go cognitive_over_15 = 2 (baseline 3)\n") || !strings.Contains(out, "go cyclomatic_over_10 = 0 (baseline 0)\n") {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

// TestComplexityParentLangFlag fails when `--lang go` before the subcommand is dropped: with no
// language and no manifest the run is then green (exit 0, no finding) instead of measuring go
// and ending red on the hard finding, as `check --lang go` does.
func TestComplexityParentLangFlag(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	hard := []complexity.Score{{Lang: complexity.LangGo, File: "a.go", Line: 1, Func: "F", Axis: complexity.Cyclomatic, Score: 21}}
	code, out, errOut := execComplexity(t, fakeGoMeasure(hard, nil), "--lang", "go", "check")
	if code != 1 || !strings.Contains(out, "a.go:1: hard-cyclomatic F — cyclomatic 21 > 20") {
		t.Errorf("code=%d stdout=%q stderr=%q; want 1 with the go finding", code, out, errOut)
	}
}

func TestComplexityTightenInitFlag(t *testing.T) {
	repo := newImportsRepo(t, "", map[string]string{})
	tune := fakeGoMeasure(nil, nil)
	code, _, errOut := execComplexity(t, tune, "tighten", "--lang", "go")
	if code != 3 || !strings.Contains(errOut, "tighten --init") {
		t.Fatalf("without --init: code=%d stderr=%q", code, errOut)
	}
	code, _, errOut = execComplexity(t, tune, "tighten", "--lang", "go", "--init")
	if code != 0 {
		t.Fatalf("with --init: code=%d stderr=%q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(repo.root, complexity.BaselineFile)); err != nil {
		t.Errorf("baseline not written: %v", err)
	}
}

// Classification: these tests fail when `complexity roots` prints the wrong projects (a
// node_modules or testdata one, a workspace member), does not print them sorted one per line,
// or accepts a missing or non-node --lang. They observe the exit code, stdout and stderr.

func TestComplexityRootsPrintsNodeRoots(t *testing.T) {
	newImportsRepo(t, "", map[string]string{
		"web/package.json":            "{}",
		"tools/x/package.json":        "{}",
		"node_modules/y/package.json": "{}",
		"testdata/z/package.json":     "{}",
	})
	code, out, errOut := execComplexity(t, nil, "roots", "--lang", "node")
	if code != 0 || out != "tools/x\nweb\n" || errOut != "" {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

func TestComplexityRootsDropsWorkspaces(t *testing.T) {
	newImportsRepo(t, "", map[string]string{
		"package.json":            `{"workspaces": ["packages/*"]}`,
		"packages/a/package.json": "{}",
	})
	code, out, errOut := execComplexity(t, nil, "roots", "--lang", "node")
	if code != 0 || out != ".\n" || errOut != "" {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

func TestComplexityRootsRejectsGo(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	code, out, errOut := execComplexity(t, nil, "roots", "--lang", "go")
	if code != 3 || out != "" || !strings.Contains(errOut, "COULD NOT CHECK") || !strings.Contains(errOut, "roots needs --lang node") {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

func TestComplexityRootsWithoutLangIsUnchecked(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	code, out, errOut := execComplexity(t, nil, "roots")
	if code != 3 || out != "" || !strings.Contains(errOut, "COULD NOT CHECK") || !strings.Contains(errOut, "roots needs --lang node") {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

func TestComplexityCheckRequireTight(t *testing.T) {
	newImportsRepo(t, "", map[string]string{
		"complexity-baseline.toml": "[go]\ncyclomatic_over_10 = 0\ncognitive_over_15 = 1\n",
	})
	if code, out, errOut := execComplexity(t, fakeGoMeasure(nil, nil), "check", "--lang", "go"); code != 0 {
		t.Errorf("without the flag: code=%d stdout=%q stderr=%q; want 0", code, out, errOut)
	}
	code, out, errOut := execComplexity(t, fakeGoMeasure(nil, nil), "check", "--lang", "go", "--require-tight")
	if code != 1 || !strings.Contains(out, "go.cognitive_over_15 dropped from 1 to 0") {
		t.Errorf("with the flag: code=%d stdout=%q stderr=%q; want 1 with the drop line", code, out, errOut)
	}
}

func TestComplexityRequireTightOnlyOnCheck(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	for _, sub := range []string{"show", "tighten"} {
		code, _, errOut := execComplexity(t, fakeGoMeasure(nil, nil), sub, "--require-tight")
		if code != 3 || !strings.Contains(errOut, "unknown flag: --require-tight") {
			t.Errorf("%s: code=%d stderr=%q; want 3 with an unknown flag", sub, code, errOut)
		}
	}
}

func TestComplexityUseListsRequireTightOnlyOnCheck(t *testing.T) {
	var out, errOut bytes.Buffer
	parent, _, err := NewRoot(bytes.NewReader(nil), &out, &errOut).Find([]string{"complexity"})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"check": true, "show": false, "tighten": false} {
		sub, _, err := parent.Find([]string{name})
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(sub.Use, "--require-tight"); got != want {
			t.Errorf("%s: Use %q contains --require-tight = %v, want %v", name, sub.Use, got, want)
		}
	}
}
