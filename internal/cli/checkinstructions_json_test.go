package cli

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/checkinstr"
)

type checkInstructionsJSONCase struct {
	name, golden string
	res          checkinstr.Result
	code         int
	wantStderr   string
}

var checkInstructionsJSONCases = []checkInstructionsJSONCase{
	{"clean", "check_instructions_clean.json", checkinstr.Result{}, 0, ""},
	{"findings", "check_instructions.json", checkinstr.Result{
		Findings: []string{
			"duplicate name 'x' claimed by: a b",
			"mirror-content differs from file (- recorded, + now; < .claude, > .agents):\n      - old\n      + new",
		},
		Skipped: []string{"shadow: 'p' does not exist on this machine, so there is nothing to measure here"},
	}, 1, ""},
	{"could not check", "check_instructions_could_not_check.json",
		checkinstr.Result{Reason: "config: broken"}, exitCouldNotCheck, "check-instructions: COULD NOT CHECK — config: broken"},
}

// runCheckInstructionsJSONStub runs check-instructions with the collect seam stubbed to the case.
func runCheckInstructionsJSONStub(t *testing.T, tc checkInstructionsJSONCase, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv("LIGHTHOUSE_REPO_ROOT", t.TempDir())
	orig := instructionsCollect
	instructionsCollect = func(_, _ string, errOut io.Writer) (checkinstr.Result, int) {
		if tc.code == exitCouldNotCheck {
			_, _ = io.WriteString(errOut, tc.wantStderr+"\n")
		}
		return tc.res, tc.code
	}
	origRun := instructionsRun
	instructionsRun = func(_, _ string, _, errOut io.Writer) int {
		if tc.code == exitCouldNotCheck {
			_, _ = io.WriteString(errOut, tc.wantStderr+"\n")
		}
		return tc.code
	}
	t.Cleanup(func() { instructionsCollect, instructionsRun = orig, origRun })
	var out, errOut bytes.Buffer
	root := NewRoot(strings.NewReader(""), &out, &errOut)
	root.SetArgs(append([]string{"check-instructions"}, args...))
	code := execute(root, &errOut)
	return code, out.String(), errOut.String()
}

// Red when `check-instructions --json` changes its bytes, its exit code, or prints text on stdout.
func TestCheckInstructionsJSON_Golden(t *testing.T) {
	for _, tc := range checkInstructionsJSONCases {
		var out string
		ok := t.Run(tc.name, func(t *testing.T) {
			code, o, errOut := runCheckInstructionsJSONStub(t, tc, "--json")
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

// Red when `--json` changes the exit code of `check-instructions`.
func TestCheckInstructionsJSONExitCodesUnchanged(t *testing.T) {
	for _, tc := range checkInstructionsJSONCases {
		t.Run(tc.name, func(t *testing.T) {
			plain, _, _ := runCheckInstructionsJSONStub(t, tc)
			withJSON, _, _ := runCheckInstructionsJSONStub(t, tc, "--json")
			if plain != tc.code || withJSON != tc.code {
				t.Errorf("exit without --json %d, with %d, want %d", plain, withJSON, tc.code)
			}
		})
	}
}

// Red when a usage error under `--json` prints anything on stdout, or changes exit code or stderr:
// the existing exit is 2, so stdout stays empty.
func TestCheckInstructionsUsageErrorJSON_Golden(t *testing.T) {
	for _, args := range [][]string{{"--json", "extra"}, {"--json", "--bogus"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			tc := checkInstructionsJSONCases[0]
			code, out, errOut := runCheckInstructionsJSONStub(t, tc, args...)
			plainCode, plainOut, plainErr := runCheckInstructionsJSONStub(t, tc, args[1:]...)
			if code != 2 || out != "" || errOut == "" {
				t.Fatalf(outFmt, code, out, errOut)
			}
			if plainCode != code || plainOut != out || strings.ReplaceAll(plainErr, "--json ", "") != strings.ReplaceAll(errOut, "--json ", "") {
				t.Errorf("usage error differs without --json: %d %q %q", plainCode, plainOut, plainErr)
			}
		})
	}
}

// Red when `--json --print-mirror-exceptions` prints on stdout or exits other than 2: that command
// prints a file form, not findings.
func TestCheckInstructionsJSONRejectsPrintMirrorExceptions(t *testing.T) {
	code, out, errOut := runCheckInstructionsJSONStub(t, checkInstructionsJSONCases[0], "--json", "--print-mirror-exceptions")
	if code != 2 || out != "" || !strings.Contains(errOut, "--print-mirror-exceptions") {
		t.Fatalf(outFmt, code, out, errOut)
	}
}

// Red when the COULD NOT CHECK path before Collect (no repository root) prints no envelope under
// `--json`, or changes the exit code or the stderr line.
func TestCheckInstructionsJSONNoRepoRoot(t *testing.T) {
	run := func(args ...string) (int, string, string) {
		t.Setenv("LIGHTHOUSE_REPO_ROOT", "")
		dir := t.TempDir()
		t.Chdir(dir)
		t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
		var out, errOut bytes.Buffer
		root := NewRoot(strings.NewReader(""), &out, &errOut)
		root.SetArgs(append([]string{"check-instructions"}, args...))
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
