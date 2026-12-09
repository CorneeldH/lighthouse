package complexity

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "node", "eslint.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParseESLintRootDotAndSubdir(t *testing.T) {
	data := []byte(`[{"filePath":"/repo/src/a.ts","messages":[{"ruleId":"complexity","message":"Function 'f' has a complexity of 12. Maximum allowed is 10.","line":3}]}]`)
	got, err := ParseESLint("/repo", data)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].File != "src/a.ts" || got[0].Line != 3 || got[0].Lang != LangNode {
		t.Errorf("got %+v", got)
	}
}

func TestParseESLintReadsBothRules(t *testing.T) {
	got, err := ParseESLint("/repo", fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	file := "web/src/lib/priorities/derive.ts"
	want := []Score{
		{Lang: LangNode, File: file, Line: 133, Func: "buildGraph", Axis: Cyclomatic, Score: 38},
		{Lang: LangNode, File: file, Line: 133, Func: "buildGraph", Axis: Cognitive, Score: 60},
	}
	var derive []Score
	for _, s := range got {
		if s.File == file {
			derive = append(derive, s)
		}
	}
	if !reflect.DeepEqual(derive, want) {
		t.Errorf("got %+v, want %+v", derive, want)
	}
	if len(got) != 3 {
		t.Errorf("message of another rule not ignored: %+v", got)
	}
	anon := Score{Lang: LangNode, File: "web/src/components/priorities/DepsView.tsx", Line: 108, Func: "<anonymous>@108", Axis: Cyclomatic, Score: 11}
	found := false
	for _, s := range got {
		found = found || s == anon
	}
	if !found {
		t.Errorf("anonymous score %+v missing in %+v", anon, got)
	}
}

func TestESLintMessageMeasure(t *testing.T) {
	type result struct {
		axis  Axis
		score int
		name  string
		ok    bool
	}
	for _, tc := range []struct {
		name string
		m    eslintMessage
		want result
	}{
		{"named cyclomatic", eslintMessage{RuleID: "complexity", Message: "Function 'f' has a complexity of 12. Maximum allowed is 10."}, result{Cyclomatic, 12, "f", true}},
		{"method", eslintMessage{RuleID: "complexity", Message: "Method 'render' has a complexity of 13. Maximum allowed is 10."}, result{Cyclomatic, 13, "render", true}},
		{"async function", eslintMessage{RuleID: "complexity", Message: "Async function 'load' has a complexity of 14. Maximum allowed is 10."}, result{Cyclomatic, 14, "load", true}},
		{"generator function", eslintMessage{RuleID: "complexity", Message: "Generator function 'walk' has a complexity of 15. Maximum allowed is 10."}, result{Cyclomatic, 15, "walk", true}},
		{"async method", eslintMessage{RuleID: "complexity", Message: "Async method 'fetch' has a complexity of 16. Maximum allowed is 10."}, result{Cyclomatic, 16, "fetch", true}},
		{"static method", eslintMessage{RuleID: "complexity", Message: "Static method 'parse' has a complexity of 17. Maximum allowed is 10."}, result{Cyclomatic, 17, "parse", true}},
		{"private method", eslintMessage{RuleID: "complexity", Message: "Private method #step has a complexity of 18. Maximum allowed is 10."}, result{Cyclomatic, 18, "#step", true}},
		{"private getter", eslintMessage{RuleID: "complexity", Message: "Private getter #x has a complexity of 12. Maximum allowed is 10."}, result{Cyclomatic, 12, "#x", true}},
		{"getter", eslintMessage{RuleID: "complexity", Message: "Getter 'total' has a complexity of 19. Maximum allowed is 10."}, result{Cyclomatic, 19, "total", true}},
		{"anonymous cyclomatic", eslintMessage{RuleID: "complexity", Message: "Arrow function has a complexity of 11. Maximum allowed is 10."}, result{Cyclomatic, 11, "", true}},
		{"cognitive carries no name", eslintMessage{RuleID: "sonarjs/cognitive-complexity", Message: "Refactor this function to reduce its Cognitive Complexity from 31 to the 15 allowed."}, result{Cognitive, 31, "", true}},
		{"other rule", eslintMessage{RuleID: "no-unused-vars", Message: "Function 'f' has a complexity of 12."}, result{"", 0, "", false}},
		{"cyclomatic without a score", eslintMessage{RuleID: "complexity", Message: "Function 'f' is odd."}, result{Cyclomatic, 0, "f", false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			axis, score, name, ok := tc.m.measure()
			if got := (result{axis, score, name, ok}); got != tc.want {
				t.Errorf("measure() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func nodeRoot(t *testing.T, pkg string, withModules bool) string {
	t.Helper()
	root := t.TempDir()
	if pkg != "" {
		if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(pkg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if withModules {
		if err := os.MkdirAll(filepath.Join(root, "node_modules", "eslint"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

type execCall struct {
	dir  string
	argv []string
}

func fakeEnv(root string, calls *[]execCall, out []byte, code int) Env {
	return Env{Root: root, LookPath: npxFound, Exec: func(dir string, argv []string, _ []string) ([]byte, []byte, int, error) {
		*calls = append(*calls, execCall{dir, argv})
		return out, nil, code, nil
	}}
}

// npxFound is a LookPath that finds every tool, so a test does not depend on a real npx on the host.
func npxFound(name string) (string, error) { return "/usr/bin/" + name, nil }

// TestMeasureNodeNpxMissing fails without the LookPath check for npx in MeasureNode: eslint is
// then run anyway instead of ending as one unchecked Node root that names npx and PATH.
func TestMeasureNodeNpxMissing(t *testing.T) {
	root := nodeRoot(t, `{"devDependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`, true)
	var calls []execCall
	env := fakeEnv(root, &calls, nil, 0)
	env.LookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	scores, unchecked, err := MeasureNode(".", env)
	if err != nil {
		t.Fatal(err)
	}
	if len(scores) != 0 || len(calls) != 0 {
		t.Errorf("scores %v, calls %v; want neither", scores, calls)
	}
	if len(unchecked) != 1 || unchecked[0].Lang != LangNode ||
		!strings.Contains(unchecked[0].Reason, "npx") || !strings.Contains(unchecked[0].Reason, "PATH") ||
		!strings.Contains(unchecked[0].Reason, "root .;") {
		t.Errorf("unchecked = %+v; want one Node entry naming npx, PATH and the root", unchecked)
	}
}

func TestMeasureNodeWithoutNodeModules(t *testing.T) {
	root := nodeRoot(t, `{"devDependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`, false)
	var calls []execCall
	scores, unchecked, err := MeasureNode(".", fakeEnv(root, &calls, nil, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(scores) != 0 || len(calls) != 0 {
		t.Errorf("scores %v, calls %v", scores, calls)
	}
	if len(unchecked) != 1 || unchecked[0].Axis != "" || !strings.Contains(unchecked[0].Reason, "npm ci") {
		t.Errorf("unchecked = %+v", unchecked)
	}
}

func TestMeasureNodeWithoutPinnedPlugin(t *testing.T) {
	for name, pkg := range map[string]string{
		"absent": `{"devDependencies":{"eslint":"10.0.0"}}`,
		"range":  `{"devDependencies":{"eslint-plugin-sonarjs":"^4.2.3"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			root := nodeRoot(t, pkg, true)
			var calls []execCall
			out := []byte(`[{"filePath":` + jsonString(t, filepath.Join(root, "a.ts")) + `,"messages":[{"ruleId":"complexity","message":"Function 'f' has a complexity of 12. Maximum allowed is 10.","line":2}]}]`)
			scores, unchecked, err := MeasureNode(".", fakeEnv(root, &calls, out, 1))
			if err != nil {
				t.Fatal(err)
			}
			if len(unchecked) != 1 || unchecked[0].Axis != Cognitive {
				t.Fatalf("unchecked = %+v", unchecked)
			}
			if len(calls) != 1 {
				t.Fatalf("calls = %v", calls)
			}
			joined := strings.Join(calls[0].argv, " ")
			if strings.Contains(joined, "--plugin") || strings.Contains(joined, "sonarjs") {
				t.Errorf("argv has sonarjs: %v", calls[0].argv)
			}
			want := []Score{{Lang: LangNode, File: "a.ts", Line: 2, Func: "f", Axis: Cyclomatic, Score: 12}}
			if !reflect.DeepEqual(scores, want) {
				t.Errorf("scores = %+v, want only the cyclomatic %+v", scores, want)
			}
		})
	}
}

func TestMeasureNodeArgv(t *testing.T) {
	root := nodeRoot(t, `{"dependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`, true)
	var calls []execCall
	scores, unchecked, err := MeasureNode(".", fakeEnv(root, &calls, fixture(t), 1))
	if err != nil || len(unchecked) != 0 {
		t.Fatalf("err %v, unchecked %+v", err, unchecked)
	}
	want := []string{"npx", "--no-install", "eslint", "--no-inline-config", "--plugin", "sonarjs",
		"--rule", "complexity: [error, 10]", "--rule", "sonarjs/cognitive-complexity: [error, 15]",
		"--format", "json", "."}
	if len(calls) != 1 || !reflect.DeepEqual(calls[0].argv, want) || calls[0].dir != filepath.Join(root, ".") {
		t.Errorf("calls = %+v", calls)
	}
	if len(scores) == 0 {
		t.Error("no scores")
	}
}

func TestMeasureNodeEslintFailure(t *testing.T) {
	root := nodeRoot(t, `{"devDependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`, true)
	env := Env{Root: root, LookPath: npxFound, Exec: func(string, []string, []string) ([]byte, []byte, int, error) {
		return nil, []byte("Oops config\nmore"), 2, nil
	}}
	_, unchecked, err := MeasureNode(".", env)
	if err != nil {
		t.Fatal(err)
	}
	if len(unchecked) != 1 || unchecked[0].Axis != "" || !strings.Contains(unchecked[0].Reason, "Oops config") || strings.Contains(unchecked[0].Reason, "more") {
		t.Errorf("unchecked = %+v", unchecked)
	}
}

func TestMeasureNodeFatalMessageIsUnchecked(t *testing.T) {
	root := nodeRoot(t, `{"devDependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`, true)
	out := []byte(`[{"filePath":` + jsonString(t, filepath.Join(root, "src", "bad.tsx")) + `,"messages":[{"ruleId":null,"fatal":true,"severity":2,"message":"Parsing error: Unexpected token","line":7}]}]`)
	var calls []execCall
	scores, unchecked, err := MeasureNode(".", fakeEnv(root, &calls, out, 1))
	if err != nil {
		t.Fatal(err)
	}
	if len(scores) != 0 {
		t.Errorf("scores = %+v", scores)
	}
	if len(unchecked) != 1 || unchecked[0].Axis != "" ||
		!strings.Contains(unchecked[0].Reason, "src/bad.tsx:7") ||
		!strings.Contains(unchecked[0].Reason, "Parsing error: Unexpected token") {
		t.Errorf("unchecked = %+v", unchecked)
	}
}

func TestMeasureNodeNonFatalNullRuleIsNotUnchecked(t *testing.T) {
	root := nodeRoot(t, `{"devDependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`, true)
	out := []byte(`[{"filePath":` + jsonString(t, filepath.Join(root, "a.ts")) + `,"messages":[` +
		`{"ruleId":null,"severity":1,"message":"'/*eslint-disable*/' has no effect because you have 'noInlineConfig' setting in your config.","line":1},` +
		`{"ruleId":"complexity","severity":2,"message":"Function 'f' has a complexity of 12. Maximum allowed is 10.","line":3}]}]`)
	var calls []execCall
	scores, unchecked, err := MeasureNode(".", fakeEnv(root, &calls, out, 1))
	if err != nil {
		t.Fatal(err)
	}
	if len(unchecked) != 0 {
		t.Errorf("unchecked = %+v", unchecked)
	}
	if len(scores) != 1 || scores[0].Func != "f" || scores[0].Score != 12 {
		t.Errorf("scores = %+v", scores)
	}
}

func TestMeasureNodeBadJSONKeepsOtherUnchecked(t *testing.T) {
	root := nodeRoot(t, `{}`, true)
	var calls []execCall
	_, unchecked, err := MeasureNode(".", fakeEnv(root, &calls, []byte("not json"), 1))
	if err != nil {
		t.Fatal(err)
	}
	if len(unchecked) != 2 || unchecked[0].Axis != Cognitive || unchecked[1].Axis != "" {
		t.Errorf("unchecked = %+v", unchecked)
	}
}

// jsonString is s as a JSON string, quotes included: a Windows path has backslashes, which are
// no valid JSON escape when concatenated as they are.
func jsonString(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestMeasureNodeRepoStopsWhenBudgetIsSpent: a root that starts after the deadline of the run is
// not measured but unchecked, so the Stop hook ends with COULD NOT CHECK before its own timeout.
func TestMeasureNodeRepoStopsWhenBudgetIsSpent(t *testing.T) {
	root := nodeRoot(t, `{"name":"x"}`, true)
	gitIn(t, root, []string{"init", "-q"}, []string{"add", "package.json"})
	var calls []execCall
	env := fakeEnv(root, &calls, []byte("[]"), 0)
	env.deadline = time.Now().Add(-time.Second)
	_, unchecked, err := measureNodeRepo(root, env)
	if err != nil || len(calls) != 0 || len(unchecked) != 1 || !strings.Contains(unchecked[0].Reason, "time budget") {
		t.Errorf("err %v, %d eslint calls, unchecked %+v; want no call and one unchecked root about the time budget", err, len(calls), unchecked)
	}
}

// TestParseESLintCognitiveOnlyIsAnonymous pins that a cognitive message without a cyclomatic
// neighbour on its line stays <anonymous>@<line>. It fails when scores() invents another name
// for it, or drops the fallback.
func TestParseESLintCognitiveOnlyIsAnonymous(t *testing.T) {
	data := []byte(`[{"filePath":"/r/a.ts","messages":[{"ruleId":"sonarjs/cognitive-complexity","message":"Refactor this function to reduce its Cognitive Complexity from 31 to the 15 allowed.","line":7}]}]`)
	got, err := ParseESLint("/r", data)
	if err != nil {
		t.Fatal(err)
	}
	want := []Score{{Lang: LangNode, File: "a.ts", Line: 7, Func: "<anonymous>@7", Axis: Cognitive, Score: 31}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// nodeGitRepo is a git repository with the given files, all added, so Discover finds the roots.
func nodeGitRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, root, []string{"init", "-q"}, []string{"add", "-A"})
	return root
}

// TestMeasureNodeRepoDiscoverError fails when measureNodeRepo swallows the error of Discover
// (here: not a git repository) and returns an empty, green result.
func TestMeasureNodeRepoDiscoverError(t *testing.T) {
	scores, unchecked, err := measureNodeRepo(t.TempDir(), Env{LookPath: npxFound})
	if err == nil || len(scores) != 0 || len(unchecked) != 0 {
		t.Errorf("scores %v, unchecked %v, err %v; want only an error", scores, unchecked, err)
	}
}

// TestMeasureNodeRepoOneRootFailsOneSucceeds fails when a root without node_modules stops the
// loop or hides its UncheckedError, or when the scores of the measured root are dropped.
func TestMeasureNodeRepoOneRootFailsOneSucceeds(t *testing.T) {
	pkg := `{"devDependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`
	root := nodeGitRepo(t, map[string]string{"a/package.json": pkg, "b/package.json": pkg})
	if err := os.MkdirAll(filepath.Join(root, "b", "node_modules", "eslint"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := []byte(`[{"filePath":` + jsonString(t, filepath.Join(root, "b", "x.js")) + `,"messages":[` +
		`{"ruleId":"complexity","message":"Function 'f' has a complexity of 12. Maximum allowed is 10.","line":3}]}]`)
	var calls []execCall
	scores, unchecked, err := measureNodeRepo(root, fakeEnv(root, &calls, out, 1))
	if err != nil {
		t.Fatal(err)
	}
	if want := (Score{LangNode, "b/x.js", 3, "f", Cyclomatic, 12}); len(scores) != 1 || scores[0] != want {
		t.Errorf("scores = %+v; want [%+v]", scores, want)
	}
	if len(unchecked) != 1 || unchecked[0].Lang != LangNode || !strings.Contains(unchecked[0].Reason, "npm ci") {
		t.Errorf("unchecked = %+v; want one Node entry for root a", unchecked)
	}
	if len(calls) != 1 {
		t.Errorf("eslint ran %d times, want 1 (only root b)", len(calls))
	}
}

// TestMeasureNodeRepoZeroRoots fails when a repository without a package.json yields an
// UncheckedError or a score: no Node root is nothing to measure, not something unmeasurable.
func TestMeasureNodeRepoZeroRoots(t *testing.T) {
	root := nodeGitRepo(t, map[string]string{"README.md": "x"})
	var calls []execCall
	scores, unchecked, err := measureNodeRepo(root, fakeEnv(root, &calls, nil, 0))
	if err != nil || len(scores) != 0 || len(unchecked) != 0 || len(calls) != 0 {
		t.Errorf("scores %v, unchecked %v, err %v, calls %v; want nothing at all", scores, unchecked, err, calls)
	}
}
