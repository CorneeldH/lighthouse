package cli

import (
	"strings"
	"testing"
)

type lintJSONCase struct {
	name, golden string
	files        map[string]string
	wantCode     int
	wantStderr   string
}

// lintJSONFiles is a wired shell repo with the given files removed and the components replaced.
func lintJSONFiles(components string, remove ...string) map[string]string {
	files := lintShellFiles(`"core", "shell"`)
	if components != "" {
		files[lintComponents] = components
	}
	for _, name := range remove {
		delete(files, name)
	}
	return files
}

var lintCheckJSONCases = []lintJSONCase{
	{"findings", "lint_check.json", lintJSONFiles("", ".github/workflows/ci.yml"), 1, ""},
	{"clean", "lint_check_clean.json", lintJSONFiles(""), 0, ""},
	{"could not check", "lint_check_could_not_check.json", lintJSONFiles("", lintShHook), exitCouldNotCheck, couldNotCheck},
	{"finding and unchecked", "lint_check_unchecked.json",
		lintJSONFiles("level = \"light\"\n", lintShHook), 1, couldNotCheck},
}

// Red when `lint check --json` changes its bytes, its exit code, or prints text on stdout.
func TestLintCheckJSON_Golden(t *testing.T) {
	for _, tc := range lintCheckJSONCases {
		var out string
		ok := t.Run(tc.name, func(t *testing.T) {
			newImportsRepo(t, "", tc.files)
			code, o, errOut := runLint(t, "check", "--json")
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

// Red when `--json` changes the exit code of `lint check`.
func TestLintCheckJSONExitCodesUnchanged(t *testing.T) {
	for _, tc := range lintCheckJSONCases {
		t.Run(tc.name, func(t *testing.T) {
			newImportsRepo(t, "", tc.files)
			plain, _, _ := runLint(t, "check")
			withJSON, _, _ := runLint(t, "check", "--json")
			if plain != tc.wantCode || withJSON != tc.wantCode {
				t.Errorf("exit without --json %d, with %d, want %d", plain, withJSON, tc.wantCode)
			}
		})
	}
}

var lintUsageJSONCases = []struct {
	name, golden string
	args         []string
}{
	{"extra argument", "lint_check_usage_arg.json", []string{"check", "--json", "extra"}},
	{"bad flag", "lint_check_usage_flag.json", []string{"check", "--json", "--bogus"}},
}

// Red when a usage or flag error under `--json` prints no envelope, or changes exit code or stderr.
func TestLintUsageErrorJSON_Golden(t *testing.T) {
	for _, tc := range lintUsageJSONCases {
		var out string
		ok := t.Run(tc.name, func(t *testing.T) {
			newImportsRepo(t, "", lintJSONFiles(""))
			code, o, errOut := runLint(t, tc.args...)
			if code != exitCouldNotCheck || !strings.HasPrefix(errOut, "lint check: COULD NOT CHECK — ") || strings.Count(o, "\n") != 1 {
				t.Fatalf(outFmt, code, o, errOut)
			}
			out = o
		})
		if ok {
			compareGolden(t, tc.golden, out)
		}
	}
}
