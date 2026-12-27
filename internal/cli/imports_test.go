package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/importcheck"
)

// Classification: these tests fail when `imports check` maps a flag error, an unknown language,
// the config switch or a path outside the root to the wrong exit code, when --lang or --files do
// not reach the run, or when the python checker loses the main-checkout .venv fallback. They
// observe the exit code, stdout and stderr of the whole command and the projects a fake checker
// is asked to check.

type importsRepo struct {
	root string
}

// newImportsRepo makes a git repo with the files, a lighthouse.toml with toml, and points the
// config reader at it.
func newImportsRepo(t *testing.T, toml string, files map[string]string) importsRepo {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	files["lighthouse.toml"] = toml
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	t.Setenv("LIGHTHOUSE_TOML", filepath.Join(root, "lighthouse.toml"))
	t.Setenv("LIGHTHOUSE_REPO_ROOT", root)
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	return importsRepo{root: root}
}

func runImports(t *testing.T, tune func(*importcheck.Env, map[importcheck.Lang]importcheck.Checker), args ...string) (code int, stdout, stderr string) {
	t.Helper()
	importsTune = tune
	t.Cleanup(func() { importsTune = nil })
	var out, errOut bytes.Buffer
	root := NewRoot(bytes.NewReader(nil), &out, &errOut)
	root.SetArgs(append([]string{"imports"}, args...))
	code = execute(root, &errOut)
	return code, out.String(), errOut.String()
}

func TestImportsCheckFlagErrorsAreExit3(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	for _, args := range [][]string{
		{"check", "--bogus"},
		{"check", "--lang", "ruby"},
		{"check", "--lang"},
		{"check", "extra"},
	} {
		code, out, errOut := runImports(t, nil, args...)
		if code != 3 || out != "" || !strings.HasPrefix(errOut, "imports: COULD NOT CHECK — ") {
			t.Errorf("%q: code=%d stdout=%q stderr=%q", args, code, out, errOut)
		}
	}
}

func TestImportsCheckUnknownLangNamesIt(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	_, _, errOut := runImports(t, nil, "check", "--lang", "ruby")
	if !strings.Contains(errOut, `unknown --lang "ruby"`) {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestImportsWithoutCheckIsNotAGate(t *testing.T) {
	newImportsRepo(t, "", map[string]string{})
	for _, args := range [][]string{{}, {"bogus"}} {
		code, _, errOut := runImports(t, nil, args...)
		if code != 3 || !strings.Contains(errOut, "COULD NOT CHECK — unknown subcommand") {
			t.Errorf("imports %q: code=%d stderr=%q", args, code, errOut)
		}
	}
}

func TestImportsCheckDisabledByConfig(t *testing.T) {
	newImportsRepo(t, "[imports]\ncheck = false\n", map[string]string{goModFile: modX})
	called := false
	tune := func(_ *importcheck.Env, cs map[importcheck.Lang]importcheck.Checker) {
		cs[goKind] = recordingChecker{func(importcheck.Project) { called = true }}
	}
	code, out, errOut := runImports(t, tune, checkCmd, langFlag, goKind)
	if code != 0 || out != "" || errOut != "" || called {
		t.Errorf("code=%d stdout=%q stderr=%q called=%v", code, out, errOut, called)
	}
}

type recordingChecker struct{ on func(importcheck.Project) }

func (r recordingChecker) Check(p importcheck.Project, _ importcheck.Env) ([]importcheck.Finding, error) {
	r.on(p)
	return nil, nil
}

func TestImportsCheckPassesFlagsThrough(t *testing.T) {
	repo := newImportsRepo(t, "", map[string]string{
		"a/go.mod": "module a\n", "a/x.go": "package a\n",
		"b/go.mod": "module b\n", "b/y.go": "package b\n",
		"p/pyproject.toml": "[project]\nname='p'\n",
	})
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"lang only", []string{langFlag, goKind}, []string{"a", "b"}},
		{"files relative", []string{langFlag, goKind, "--files", "a/x.go"}, []string{"a"}},
		{"files absolute", []string{langFlag, goKind, "--files", filepath.Join(repo.root, "b", "y.go")}, []string{"b"}},
	}
	// A backslash separates only on Windows; on Linux it is a letter of a file name, so the path
	// `b\y.go` is a file in the repository root and lies in no project here.
	if filepath.Separator == '\\' {
		tests = append(tests, struct {
			name string
			args []string
			want []string
		}{"files backslash", []string{langFlag, goKind, "--files", `b\y.go`}, []string{"b"}})
	} else {
		tests = append(tests, struct {
			name string
			args []string
			want []string
		}{"files backslash is a file name", []string{langFlag, goKind, "--files", `b\y.go`}, nil})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var mu sync.Mutex
			var got []string
			tune := func(_ *importcheck.Env, cs map[importcheck.Lang]importcheck.Checker) {
				cs[goKind] = recordingChecker{func(p importcheck.Project) { mu.Lock(); got = append(got, p.Dir); mu.Unlock() }}
				cs["python"] = recordingChecker{func(p importcheck.Project) { t.Errorf("python checked %s despite --lang go", p.Dir) }}
			}
			code, _, errOut := runImports(t, tune, append([]string{"check"}, tt.args...)...)
			if code != 0 || strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("code=%d projects=%v want %v stderr=%q", code, got, tt.want, errOut)
			}
		})
	}
}

func TestImportsCheckFileOutsideRootIsUnchecked(t *testing.T) {
	newImportsRepo(t, "", map[string]string{goModFile: modX})
	outside := filepath.Join(t.TempDir(), "z.go")
	for _, f := range []string{outside, "../z.go"} {
		code, out, errOut := runImports(t, nil, checkCmd, langFlag, goKind, "--files", f)
		if code != 3 || out != "" || !strings.Contains(errOut, "COULD NOT CHECK — --files "+f+" is outside the repository root") {
			t.Errorf("%s: code=%d stdout=%q stderr=%q", f, code, out, errOut)
		}
	}
}

func TestImportsCheckFindingIsExit1(t *testing.T) {
	newImportsRepo(t, "", map[string]string{goModFile: modX})
	tune := func(_ *importcheck.Env, cs map[importcheck.Lang]importcheck.Checker) {
		cs[goKind] = findingChecker{}
	}
	code, out, _ := runImports(t, tune, checkCmd, langFlag, goKind)
	if code != 1 || out != "x.go:3: GO1 foo — undeclared\n" {
		t.Errorf("code=%d stdout=%q", code, out)
	}
}

type findingChecker struct{}

func (findingChecker) Check(importcheck.Project, importcheck.Env) ([]importcheck.Finding, error) {
	return []importcheck.Finding{{File: "x.go", Line: 3, ID: "GO1", Import: "foo", Reason: "undeclared"}}, nil
}

func TestImportsCheckPythonFallsBackToMainCheckoutVenv(t *testing.T) {
	newImportsRepo(t, "[python]\nsource_dirs = [\"src\"]\n", map[string]string{
		"pyproject.toml": "[project]\nname='p'\n", "src/m.py": "import os\n",
	})
	main := t.TempDir()
	if err := os.MkdirAll(filepath.Join(main, ".venv"), 0o755); err != nil {
		t.Fatal(err)
	}
	calls := 0
	tune := func(env *importcheck.Env, _ map[importcheck.Lang]importcheck.Checker) {
		env.LookPath = func(string) (string, error) { return "/bin/uv", nil }
		env.Exec = func(_ string, argv []string, _ []string) ([]byte, []byte, int, error) {
			calls++
			for i, a := range argv {
				if a == "--json-output" {
					_ = os.WriteFile(argv[i+1], []byte("[]"), 0o644)
				}
			}
			return nil, nil, 0, nil
		}
	}

	t.Setenv("CLAUDE_PROJECT_DIR", main)
	code, out, errOut := runImports(t, tune, "check", "--lang", "python")
	if code != 0 || calls != 1 || out != "" || errOut != "" {
		t.Errorf("with fallback: code=%d calls=%d stdout=%q stderr=%q", code, calls, out, errOut)
	}

	t.Setenv("CLAUDE_PROJECT_DIR", "")
	code, _, errOut = runImports(t, tune, "check", "--lang", "python")
	if code != 3 || !strings.Contains(errOut, "no .venv") || calls != 1 {
		t.Errorf("without fallback: code=%d calls=%d stderr=%q", code, calls, errOut)
	}
}

// Classification: these tests fail when a repository with an imports baseline still blocks on a
// finding of the baseline, stops blocking on a new one, drops the [new] or [baseline] label,
// writes a baseline after an unchecked run, or keys the baseline on the line number.

type namedFinding struct{ f []importcheck.Finding }

func (n namedFinding) Check(importcheck.Project, importcheck.Env) ([]importcheck.Finding, error) {
	return n.f, nil
}

type uncheckedChecker struct{}

func (uncheckedChecker) Check(importcheck.Project, importcheck.Env) ([]importcheck.Finding, error) {
	return nil, importcheck.UncheckedError("no venv")
}

func tuneGo(c importcheck.Checker) func(*importcheck.Env, map[importcheck.Lang]importcheck.Checker) {
	return func(_ *importcheck.Env, cs map[importcheck.Lang]importcheck.Checker) { cs[goKind] = c }
}

const (
	modX          = "module x\n"
	goModFile     = "go.mod"
	langFlag      = "--lang"
	baselineCmd   = "baseline"
	checkCmd      = "check"
	couldNotCheck = "COULD NOT CHECK"
	goKind        = "go"
)

var (
	oldFinding = importcheck.Finding{File: "old.go", Line: 3, ID: "GO1", Import: "foo", Reason: "undeclared"}
	newFinding = importcheck.Finding{File: "new.go", Line: 1, ID: "GO1", Import: "bar", Reason: "undeclared"}
)

func TestImportsBaselineMakesOldDebtNonBlocking(t *testing.T) {
	repo := newImportsRepo(t, "", map[string]string{goModFile: modX})
	if code, out, errOut := runImports(t, tuneGo(namedFinding{[]importcheck.Finding{oldFinding}}), baselineCmd, langFlag, goKind); code != 0 || !strings.Contains(out, "1 finding(s) recorded") {
		t.Fatalf("baseline: code=%d stdout=%q stderr=%q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(repo.root, importcheck.BaselinePath)); err != nil {
		t.Fatal(err)
	}
	// The same finding on another line is still the baseline one.
	moved := oldFinding
	moved.Line = 40
	code, out, _ := runImports(t, tuneGo(namedFinding{[]importcheck.Finding{moved}}), checkCmd, langFlag, goKind)
	if code != 0 || out != "old.go:40: GO1 foo — undeclared [baseline]\n" {
		t.Errorf("baseline only: code=%d stdout=%q", code, out)
	}
	// A finding the baseline does not hold blocks, and says it is new.
	code, out, _ = runImports(t, tuneGo(namedFinding{[]importcheck.Finding{oldFinding, newFinding}}), checkCmd, langFlag, goKind)
	want := "new.go:1: GO1 bar — undeclared [new]\nold.go:3: GO1 foo — undeclared [baseline]\n"
	if code != 1 || out != want {
		t.Errorf("new finding: code=%d stdout=%q want %q", code, out, want)
	}
}

func TestImportsCheckWithoutBaselineLabelsNothing(t *testing.T) {
	newImportsRepo(t, "", map[string]string{goModFile: modX})
	code, out, _ := runImports(t, tuneGo(namedFinding{[]importcheck.Finding{oldFinding}}), checkCmd, langFlag, goKind)
	if code != 1 || out != "old.go:3: GO1 foo — undeclared\n" {
		t.Errorf("code=%d stdout=%q", code, out)
	}
}

func TestImportsBaselineWritesNothingWhenUnchecked(t *testing.T) {
	repo := newImportsRepo(t, "", map[string]string{goModFile: modX})
	code, _, errOut := runImports(t, tuneGo(uncheckedChecker{}), baselineCmd, langFlag, goKind)
	if code != 3 || !strings.Contains(errOut, "COULD NOT CHECK — no venv") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(repo.root, importcheck.BaselinePath)); err == nil {
		t.Error("a partial baseline was written")
	}
}

func TestImportsCheckBrokenBaselineIsUnchecked(t *testing.T) {
	newImportsRepo(t, "", map[string]string{goModFile: modX, importcheck.BaselinePath: "not = [toml"})
	code, _, errOut := runImports(t, tuneGo(namedFinding{[]importcheck.Finding{oldFinding}}), checkCmd, langFlag, goKind)
	if code != 3 || !strings.Contains(errOut, couldNotCheck) {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestImportsBaselineOfOneLanguageKeepsTheOthers(t *testing.T) {
	repo := newImportsRepo(t, "", map[string]string{goModFile: modX, "p/pyproject.toml": "[project]\nname='p'\n"})
	tune := func(_ *importcheck.Env, cs map[importcheck.Lang]importcheck.Checker) {
		cs[goKind] = namedFinding{[]importcheck.Finding{oldFinding}}
		cs["python"] = namedFinding{[]importcheck.Finding{{File: "p/a.py", Line: 1, ID: "DEP003", Import: "pydantic", Reason: "transitive"}}}
	}
	if code, _, errOut := runImports(t, tune, baselineCmd, langFlag, goKind, langFlag, "python"); code != 0 {
		t.Fatalf("both: code=%d stderr=%q", code, errOut)
	}
	// Recording only go must not drop the python entry.
	if code, _, errOut := runImports(t, tune, baselineCmd, langFlag, goKind); code != 0 {
		t.Fatalf("go only: code=%d stderr=%q", code, errOut)
	}
	data, err := os.ReadFile(filepath.Join(repo.root, importcheck.BaselinePath))
	if err != nil || !strings.Contains(string(data), "pydantic") || !strings.Contains(string(data), `"foo"`) {
		t.Errorf("baseline lost an entry: %v\n%s", err, data)
	}
}

func TestImportsBaselineReplacesABrokenBaseline(t *testing.T) {
	repo := newImportsRepo(t, "", map[string]string{goModFile: modX, importcheck.BaselinePath: "not = [toml"})
	// The file is unreadable, so merging is impossible: the write must say so rather than guess.
	code, _, errOut := runImports(t, tuneGo(namedFinding{[]importcheck.Finding{oldFinding}}), baselineCmd, langFlag, goKind)
	if code != 3 || !strings.Contains(errOut, couldNotCheck) {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
	if data, _ := os.ReadFile(filepath.Join(repo.root, importcheck.BaselinePath)); string(data) != "not = [toml" {
		t.Errorf("broken baseline was overwritten silently: %q", data)
	}
}
