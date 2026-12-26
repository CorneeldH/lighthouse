package cli

import (
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/importcheck"
)

type importsTuneFunc = func(*importcheck.Env, map[importcheck.Lang]importcheck.Checker)

type importsJSONCase struct {
	name, golden string
	files        map[string]string
	tune         importsTuneFunc
	// before runs a command first (for example the baseline) and must succeed.
	before     []string
	args       []string
	wantCode   int
	wantStderr string
}

func importsJSONFiles() map[string]string {
	return map[string]string{goModFile: modX, "p/pyproject.toml": "[project]\nname='p'\n"}
}

func tuneGoPython(g, py importcheck.Checker) importsTuneFunc {
	return func(_ *importcheck.Env, cs map[importcheck.Lang]importcheck.Checker) {
		cs[goKind] = g
		cs["python"] = py
	}
}

var importsCheckJSONCases = []importsJSONCase{
	{"findings", "imports_check.json", importsJSONFiles(), tuneGo(findingChecker{}), nil,
		[]string{checkCmd, langFlag, goKind}, 1, ""},
	{"clean", "imports_check_clean.json", importsJSONFiles(), tuneGo(namedFinding{}), nil,
		[]string{checkCmd, langFlag, goKind}, 0, ""},
	{"could not check", "imports_check_could_not_check.json", importsJSONFiles(), tuneGo(uncheckedChecker{}), nil,
		[]string{checkCmd, langFlag, goKind}, exitCouldNotCheck, couldNotCheck},
	{"baseline only", "imports_check_baseline.json", importsJSONFiles(), tuneGo(namedFinding{[]importcheck.Finding{oldFinding}}),
		[]string{baselineCmd, langFlag, goKind}, []string{checkCmd, langFlag, goKind}, 0, ""},
	{"partly unchecked with a new finding", "imports_check_unchecked.json", importsJSONFiles(),
		tuneGoPython(findingChecker{}, uncheckedChecker{}), nil, []string{checkCmd, langFlag, goKind, langFlag, "python"}, 1, couldNotCheck},
}

var importsBaselineJSONCases = []importsJSONCase{
	{"recorded", "imports_baseline.json", importsJSONFiles(), tuneGo(namedFinding{[]importcheck.Finding{oldFinding, newFinding}}), nil,
		[]string{baselineCmd, langFlag, goKind}, 0, ""},
	{"could not check", "imports_baseline_could_not_check.json", importsJSONFiles(), tuneGo(uncheckedChecker{}), nil,
		[]string{baselineCmd, langFlag, goKind}, exitCouldNotCheck, couldNotCheck},
}

func runImportsJSONCase(t *testing.T, tc importsJSONCase, args ...string) (code int, out, errOut string) {
	t.Helper()
	if tc.before != nil {
		if code, _, errOut := runImports(t, tc.tune, tc.before...); code != 0 {
			t.Fatalf("before: code=%d stderr=%q", code, errOut)
		}
	}
	return runImports(t, tc.tune, append(append([]string{}, tc.args...), args...)...)
}

func testImportsJSONGolden(t *testing.T, cases []importsJSONCase) {
	for _, tc := range cases {
		var out string
		ok := t.Run(tc.name, func(t *testing.T) {
			newImportsRepo(t, "", tc.files)
			code, o, errOut := runImportsJSONCase(t, tc, "--json")
			if code != tc.wantCode || !strings.Contains(errOut, tc.wantStderr) || strings.Count(o, "\n") != 1 {
				t.Fatalf(outFmt, code, o, errOut)
			}
			out = o
		})
		if ok {
			compareGolden(t, tc.golden, out)
		}
	}
}

func testImportsJSONExitCodes(t *testing.T, cases []importsJSONCase) {
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newImportsRepo(t, "", tc.files)
			plain, _, _ := runImportsJSONCase(t, tc)
			withJSON, _, _ := runImportsJSONCase(t, tc, "--json")
			if plain != tc.wantCode || withJSON != tc.wantCode {
				t.Errorf("exit without --json %d, with %d, want %d", plain, withJSON, tc.wantCode)
			}
		})
	}
}

// Red when `imports check --json` changes its bytes, its exit code, or prints text on stdout.
func TestImportsCheckJSON_Golden(t *testing.T) { testImportsJSONGolden(t, importsCheckJSONCases) }

// Red when `--json` changes the exit code of `imports check`.
func TestImportsCheckJSONExitCodesUnchanged(t *testing.T) {
	testImportsJSONExitCodes(t, importsCheckJSONCases)
}

// Red when `imports baseline --json` changes its bytes, its exit code, or prints text on stdout.
func TestImportsBaselineJSON_Golden(t *testing.T) {
	testImportsJSONGolden(t, importsBaselineJSONCases)
}

// Red when `--json` changes the exit code of `imports baseline`.
func TestImportsBaselineJSONExitCodesUnchanged(t *testing.T) {
	testImportsJSONExitCodes(t, importsBaselineJSONCases)
}

var importsUsageJSONCases = []struct {
	name, golden string
	args         []string
}{
	{"check extra argument", "imports_check_usage_arg.json", []string{checkCmd, "--json", "extra"}},
	{"check bad flag", "imports_check_usage_flag.json", []string{checkCmd, "--json", "--bogus"}},
	{"baseline extra argument", "imports_baseline_usage_arg.json", []string{baselineCmd, "--json", "extra"}},
	{"baseline bad flag", "imports_baseline_usage_flag.json", []string{baselineCmd, "--json", "--bogus"}},
}

// Red when a usage or flag error under `--json` prints no envelope, or changes exit code or stderr.
func TestImportsUsageErrorJSON_Golden(t *testing.T) {
	for _, tc := range importsUsageJSONCases {
		var out string
		ok := t.Run(tc.name, func(t *testing.T) {
			newImportsRepo(t, "", importsJSONFiles())
			code, o, errOut := runImports(t, nil, tc.args...)
			if code != exitCouldNotCheck || !strings.HasPrefix(errOut, "imports: COULD NOT CHECK — ") || strings.Count(o, "\n") != 1 {
				t.Fatalf(outFmt, code, o, errOut)
			}
			out = o
		})
		if ok {
			compareGolden(t, tc.golden, out)
		}
	}
}

// Red when `imports check` with --json and a baseline file hides a new finding or the baseline ones.
func TestImportsCheckJSONBaselineAndNew(t *testing.T) {
	tc := importsJSONCase{name: "baseline and new", golden: "imports_check_baseline_new.json", files: importsJSONFiles(),
		tune:   tuneGo(namedFinding{[]importcheck.Finding{oldFinding}}),
		before: []string{baselineCmd, langFlag, goKind}}
	newImportsRepo(t, "", tc.files)
	if code, _, errOut := runImports(t, tc.tune, tc.before...); code != 0 {
		t.Fatalf("baseline: %d %q", code, errOut)
	}
	tune := tuneGo(namedFinding{[]importcheck.Finding{oldFinding, newFinding}})
	code, out, errOut := runImports(t, tune, checkCmd, langFlag, goKind, "--json")
	if code != 1 || strings.Count(out, "\n") != 1 {
		t.Fatalf(outFmt, code, out, errOut)
	}
	compareGolden(t, tc.golden, out)
}
