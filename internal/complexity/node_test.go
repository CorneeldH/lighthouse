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

func fakeEnv(t *testing.T, root string, calls *[]execCall, out []byte, code int) Env {
	return Env{Root: root, CacheDir: t.TempDir(), LookPath: npxFound, Exec: func(dir string, argv []string, _ []string) ([]byte, []byte, int, error) {
		*calls = append(*calls, execCall{dir, argv})
		return out, nil, code, nil
	}}
}

// npxFound is a LookPath that finds every tool, so a test does not depend on a real npx on the host.
func npxFound(name string) (string, error) { return "/usr/bin/" + name, nil }

// TestMeasureNodeNodeMissing fails without the LookPath check for node in MeasureNode: the runner
// is then run anyway instead of ending as one unchecked Node root that names node and PATH.
func TestMeasureNodeNodeMissing(t *testing.T) {
	root := nodeRoot(t, `{"devDependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`, true)
	var calls []execCall
	env := fakeEnv(t, root, &calls, nil, 0)
	env.LookPath = func(name string) (string, error) {
		if name == "node" {
			return "", exec.ErrNotFound
		}
		return "/usr/bin/" + name, nil
	}
	scores, unchecked, err := MeasureNode(".", env)
	if err != nil {
		t.Fatal(err)
	}
	if len(scores) != 0 || len(calls) != 0 {
		t.Errorf("scores %v, calls %v; want neither", scores, calls)
	}
	want := UncheckedError{Lang: LangNode, Reason: "node is not on PATH, needed for the Node root .; install Node.js"}
	if !reflect.DeepEqual(unchecked, []UncheckedError{want}) {
		t.Errorf("unchecked = %+v; want exactly %+v", unchecked, want)
	}
}

// TestMeasureNodeNpxMissingOnFallback: the fallback run needs npx; without it the root is
// unchecked for every axis, not only for repeated strings.
func TestMeasureNodeNpxMissingOnFallback(t *testing.T) {
	root := nodeRoot(t, `{"devDependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`, true)
	env := Env{Root: root, Exec: func(string, []string, []string) ([]byte, []byte, int, error) {
		return nil, []byte("too old"), 3, nil
	}, LookPath: func(name string) (string, error) {
		if name == "npx" {
			return "", exec.ErrNotFound
		}
		return "/usr/bin/" + name, nil
	}}
	_, unchecked, err := MeasureNode(".", env)
	if err != nil || len(unchecked) != 1 || unchecked[0].Axis != "" || !strings.Contains(unchecked[0].Reason, "npx is not on PATH") {
		t.Errorf("err %v, unchecked %+v; want one unchecked root naming npx", err, unchecked)
	}
}

func TestMeasureNodeWithoutNodeModules(t *testing.T) {
	root := nodeRoot(t, `{"devDependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`, false)
	var calls []execCall
	scores, unchecked, err := MeasureNode(".", fakeEnv(t, root, &calls, nil, 0))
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
			scores, unchecked, err := MeasureNode(".", fakeEnv(t, root, &calls, out, 1))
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

// TestMeasureNodeArgv pins the argv of the fallback run, the eslint CLI through npx.
func TestMeasureNodeArgv(t *testing.T) {
	var calls []execCall
	env := fakeEnv(t, t.TempDir(), &calls, fixture(t), 1)
	if _, err := runESLintCLI("/p", true, env); err != nil {
		t.Fatal(err)
	}
	want := []string{"npx", "--no-install", "eslint", "--no-inline-config", "--plugin", "sonarjs",
		"--rule", "complexity: [error, 10]", "--rule", "sonarjs/cognitive-complexity: [error, 15]",
		"--format", "json", "."}
	if len(calls) != 1 || !reflect.DeepEqual(calls[0].argv, want) || calls[0].dir != "/p" {
		t.Errorf("calls = %+v", calls)
	}
}

// runnerProbe is an Exec that records what the runner run looked like while it ran.
type runnerProbe struct {
	t      *testing.T
	root   string
	script string
	files  bool
}

func (p *runnerProbe) exec(dir string, argv []string, _ []string) ([]byte, []byte, int, error) {
	if dir != p.root {
		p.t.Errorf("dir = %q, want the Node root %q", dir, p.root)
	}
	p.script = argv[1]
	p.files = true
	for _, f := range []string{"runner.mjs", "repeated-strings.mjs"} {
		_, err := os.Stat(filepath.Join(filepath.Dir(p.script), f))
		p.files = p.files && err == nil
	}
	if argv[0] != "node" || !strings.HasSuffix(p.script, "runner.mjs") {
		p.t.Errorf("argv = %v", argv)
	}
	if len(argv) == 3 && argv[2] != "--cognitive" {
		p.t.Errorf("argv = %v", argv)
	}
	return []byte("[]"), nil, 0, nil
}

// TestMeasureNodeRunnerArgv fails when the runner is not run by node, when --cognitive is given
// for a sonarjs that is not pinned (or left out when it is), or when the script is gone while it
// runs or left behind after it.
func TestMeasureNodeRunnerArgv(t *testing.T) {
	for name, tc := range map[string]struct {
		pkg  string
		args int
	}{
		"pinned":   {`{"devDependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`, 3},
		"unpinned": {`{"devDependencies":{"eslint-plugin-sonarjs":"^4.2.3"}}`, 2},
	} {
		t.Run(name, func(t *testing.T) {
			root := nodeRoot(t, tc.pkg, true)
			probe := &runnerProbe{t: t, root: root}
			env := Env{Root: root, LookPath: npxFound, Exec: func(dir string, argv []string, e []string) ([]byte, []byte, int, error) {
				if len(argv) != tc.args {
					t.Errorf("argv = %v, want %d elements", argv, tc.args)
				}
				return probe.exec(dir, argv, e)
			}}
			if _, _, err := MeasureNode(".", env); err != nil {
				t.Fatal(err)
			}
			if !probe.files {
				t.Error("the runner and the rule did not exist during the run")
			}
			if _, err := os.Stat(probe.script); err == nil {
				t.Error("the runner script was not cleaned up")
			}
		})
	}
}

// TestParseESLintRepeatedStrings fails when the message of the rule is not read into one Score
// per value, or when a message that does not follow the pattern reads as a zero.
func TestParseESLintRepeatedStrings(t *testing.T) {
	data := []byte(`[{"filePath":"/r/a.ts","messages":[` +
		`{"ruleId":"lighthouse/repeated-strings","message":"\"open\" occurs 5 times","line":4},` +
		`{"ruleId":"lighthouse/repeated-strings","message":"something else","line":9}]}]`)
	scores, unchecked, err := parseESLint("/r", data)
	if err != nil {
		t.Fatal(err)
	}
	want := []Score{{Lang: LangNode, File: "a.ts", Line: 4, Func: `"open"`, Axis: RepeatedStrings, Score: 5}}
	if !reflect.DeepEqual(scores, want) {
		t.Errorf("scores = %+v, want %+v", scores, want)
	}
	if len(unchecked) != 1 || unchecked[0].Axis != RepeatedStrings || unchecked[0].Lang != LangNode ||
		!strings.Contains(unchecked[0].Reason, "a.ts:9") {
		t.Errorf("unchecked = %+v; want one for repeated strings naming a.ts:9", unchecked)
	}
}

// TestMeasureNodeRunnerTooOldFallsBack fails when exit 3 is not followed by the CLI run, or when
// the stderr line is lost as the reason of the unmeasurable axis.
func TestMeasureNodeRunnerTooOldFallsBack(t *testing.T) {
	root := nodeRoot(t, `{"dependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`, true)
	var calls []execCall
	env := Env{Root: root, LookPath: npxFound, Exec: func(dir string, argv []string, _ []string) ([]byte, []byte, int, error) {
		calls = append(calls, execCall{dir, argv})
		if len(calls) == 1 {
			return nil, []byte("eslint 8.2.0 is too old; needs 8.57\nmore"), 3, nil
		}
		return fixture(t), nil, 1, nil
	}}
	scores, unchecked, err := MeasureNode(".", env)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[1].argv[0] != "npx" || !strings.HasSuffix(calls[1].argv[len(calls[1].argv)-1], ".") {
		t.Fatalf("calls = %+v; want the runner, then the CLI", calls)
	}
	if len(scores) == 0 {
		t.Error("the fallback run gave no scores")
	}
	want := UncheckedError{Lang: LangNode, Axis: RepeatedStrings, Reason: "eslint 8.2.0 is too old; needs 8.57"}
	if !reflect.DeepEqual(unchecked, []UncheckedError{want}) {
		t.Errorf("unchecked = %+v, want %+v", unchecked, want)
	}
}

// TestTooOldReasonDefault fails when a runner that exits 3 without a stderr line leaves an
// empty reason on the unmeasurable axis.
func TestTooOldReasonDefault(t *testing.T) {
	if got := tooOldReason([]byte("\n")); got != "eslint is too old for the lighthouse runner" {
		t.Errorf("reason = %q", got)
	}
	if got := tooOldReason([]byte("eslint 8.2.0 too old\nmore")); got != "eslint 8.2.0 too old" {
		t.Errorf("reason = %q", got)
	}
}

// TestMeasureNodeRunnerFailureIsUnchecked fails when a runner that exits 2, or prints JSON that
// does not read, leaves scores or a partial result instead of one unchecked root.
func TestMeasureNodeRunnerFailureIsUnchecked(t *testing.T) {
	for name, tc := range map[string]struct {
		out  string
		code int
	}{"exit 2": {"", 2}, "bad json": {"not json", 0}} {
		t.Run(name, func(t *testing.T) {
			root := nodeRoot(t, `{"devDependencies":{"eslint-plugin-sonarjs":"4.2.3"}}`, true)
			env := Env{Root: root, LookPath: npxFound, Exec: func(string, []string, []string) ([]byte, []byte, int, error) {
				return []byte(tc.out), []byte("boom\nmore"), tc.code, nil
			}}
			scores, unchecked, err := MeasureNode(".", env)
			if err != nil || len(scores) != 0 {
				t.Fatalf("err %v, scores %+v", err, scores)
			}
			if len(unchecked) != 1 || unchecked[0].Axis != "" || !strings.Contains(unchecked[0].Reason, "boom") {
				t.Errorf("unchecked = %+v; want one unchecked root with the stderr line", unchecked)
			}
		})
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
	scores, unchecked, err := MeasureNode(".", fakeEnv(t, root, &calls, out, 1))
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
	scores, unchecked, err := MeasureNode(".", fakeEnv(t, root, &calls, out, 1))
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
	_, unchecked, err := MeasureNode(".", fakeEnv(t, root, &calls, []byte("not json"), 1))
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
	env := fakeEnv(t, root, &calls, []byte("[]"), 0)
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
	scores, unchecked, err := measureNodeRepo(root, fakeEnv(t, root, &calls, out, 1))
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
	scores, unchecked, err := measureNodeRepo(root, fakeEnv(t, root, &calls, nil, 0))
	if err != nil || len(scores) != 0 || len(unchecked) != 0 || len(calls) != 0 {
		t.Errorf("scores %v, unchecked %v, err %v, calls %v; want nothing at all", scores, unchecked, err, calls)
	}
}
