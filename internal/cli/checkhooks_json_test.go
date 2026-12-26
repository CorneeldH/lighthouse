package cli

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/hookcheck"
)

type checkHooksJSONCase struct {
	name, golden string
	res          hookcheck.Result
	code         int
	wantStderr   string
}

var checkHooksJSONCases = []checkHooksJSONCase{
	{"clean", "check_hooks_clean.json", hookcheck.Result{}, 0, ""},
	{"findings", "check_hooks.json", hookcheck.Result{
		Findings: []string{"hook not registered in .claude/settings.json: PreToolUse|Bash|x — run `lighthouse init --upgrade`"},
		Skipped:  []string{"smoke test: no sh on this machine"},
	}, 1, ""},
	{"could not check", "check_hooks_could_not_check.json",
		hookcheck.Result{Reason: "settings.json does not exist"}, exitCouldNotCheck, "check-hooks: COULD NOT CHECK — settings.json does not exist"},
}

// runCheckHooksJSONStub runs check-hooks with both seams stubbed to the same outcome.
func runCheckHooksJSONStub(t *testing.T, tc checkHooksJSONCase, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv("LIGHTHOUSE_REPO_ROOT", t.TempDir())
	stubHooksCheck(t, func(_ string, _ bool, _, errOut io.Writer) int {
		if tc.code == exitCouldNotCheck {
			_, _ = io.WriteString(errOut, tc.wantStderr+"\n")
		}
		return tc.code
	})
	orig := hooksCollect
	hooksCollect = func(_ hookcheck.Env, errOut io.Writer) (hookcheck.Result, int) {
		if tc.code == exitCouldNotCheck {
			_, _ = io.WriteString(errOut, tc.wantStderr+"\n")
		}
		return tc.res, tc.code
	}
	t.Cleanup(func() { hooksCollect = orig })
	var out, errOut bytes.Buffer
	root := NewRoot(strings.NewReader(""), &out, &errOut)
	root.SetArgs(append([]string{"check-hooks"}, args...))
	code := execute(root, &errOut)
	return code, out.String(), errOut.String()
}

// Red when `check-hooks --json` changes its bytes, its exit code, or prints text on stdout.
func TestCheckHooksJSON_Golden(t *testing.T) {
	for _, tc := range checkHooksJSONCases {
		var out string
		ok := t.Run(tc.name, func(t *testing.T) {
			code, o, errOut := runCheckHooksJSONStub(t, tc, "--json")
			if code != tc.code || !strings.Contains(errOut, tc.wantStderr) || strings.Count(o, "\n") != 1 {
				t.Fatalf(outFmt, code, o, errOut)
			}
			out = o
		})
		if ok {
			compareGolden(t, tc.golden, out)
		}
	}
}

// Red when `--json` changes the exit code of `check-hooks`.
func TestCheckHooksJSONExitCodesUnchanged(t *testing.T) {
	for _, tc := range checkHooksJSONCases {
		t.Run(tc.name, func(t *testing.T) {
			plain, _, _ := runCheckHooksJSONStub(t, tc)
			withJSON, _, _ := runCheckHooksJSONStub(t, tc, "--json")
			if plain != tc.code || withJSON != tc.code {
				t.Errorf("exit without --json %d, with %d, want %d", plain, withJSON, tc.code)
			}
		})
	}
}

// Red when a usage error under `--json` prints anything on stdout, or changes exit code or stderr:
// the existing exit is 2, so stdout stays empty.
func TestCheckHooksUsageErrorJSON_Golden(t *testing.T) {
	for _, args := range [][]string{{"--json", "extra"}, {"--json", "--bogus"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			tc := checkHooksJSONCases[0]
			code, out, errOut := runCheckHooksJSONStub(t, tc, args...)
			plainCode, plainOut, plainErr := runCheckHooksJSONStub(t, tc, args[1:]...)
			if code != 2 || out != "" || errOut == "" {
				t.Fatalf(outFmt, code, out, errOut)
			}
			if plainCode != code || plainOut != out || strings.ReplaceAll(plainErr, "--json ", "") != strings.ReplaceAll(errOut, "--json ", "") {
				t.Errorf("usage error differs without --json: %d %q %q", plainCode, plainOut, plainErr)
			}
		})
	}
}

// Red when `check-hooks --json` without a repo root prints no envelope, moves the text line off
// stderr, or changes the exit code of the text form.
func TestCheckHooksJSONNoRepoRoot(t *testing.T) {
	run := func(args ...string) (int, string, string) {
		t.Setenv("LIGHTHOUSE_REPO_ROOT", "")
		dir := t.TempDir()
		t.Chdir(dir)
		t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
		var out, errOut bytes.Buffer
		root := NewRoot(strings.NewReader(""), &out, &errOut)
		root.SetArgs(append([]string{"check-hooks"}, args...))
		code := execute(root, &errOut)
		return code, out.String(), errOut.String()
	}
	plainCode, plainOut, plainErr := run()
	code, out, errOut := run("--json")
	if code != exitCouldNotCheck || plainCode != code || plainOut != "" || errOut != plainErr ||
		!strings.Contains(errOut, "COULD NOT CHECK — no repository root") {
		t.Fatalf(outFmt, code, out, errOut)
	}
	if strings.Count(out, "\n") != 1 || !strings.Contains(out, `"status":"could_not_check"`) {
		t.Errorf("no envelope on stdout: %q", out)
	}
}
