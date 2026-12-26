package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Classification: cli-output. These tests fail when `evidence check --json` or `evidence run
// --json` changes its bytes or its exit code, prints the text form on stdout, or loses the
// `COULD NOT CHECK` line on stderr. The verdicts themselves are tested in internal/evidence.

type evidenceJSONCase struct {
	name, golden string
	args         func(t *testing.T) []string
	code         int
}

func evidenceCheckJSONCases() []evidenceJSONCase {
	return []evidenceJSONCase{
		{"allowed", "evidence_check_allowed.json", func(t *testing.T) []string {
			return []string{"evidence", "check", "`grep -F x f`"}
		}, 0},
		{"not allowed", "evidence_check_not_allowed.json", func(t *testing.T) []string {
			return []string{"evidence", "check", "`rm -rf x`"}
		}, 1},
		{"config unreadable", "evidence_check_could_not_check.json", func(t *testing.T) []string {
			t.Setenv("LIGHTHOUSE_TOML", filepath.Join(os.Getenv("LIGHTHOUSE_REPO_ROOT"), "missing.toml"))
			return []string{"evidence", "check", "`uv run pytest tests/x.py`"}
		}, 3},
	}
}

// evidenceRunBody writes a Refs body for #10 with the given rows next to the file f, and returns
// the arguments of `evidence run` on it.
func evidenceRunBody(t *testing.T, rows ...string) []string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte("hallo wereld\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	body := filepath.Join(dir, "body.md")
	text := "Refs #10 — close-issue runs the rows after the merge\n\n### Evidence #10\n\n" +
		"| AC | Command | Result |\n|---|---|---|\n" + strings.Join(rows, "\n") + "\n"
	if err := os.WriteFile(body, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return []string{"evidence", "run", "--issue", "10", "--body-file", body, "--cwd", dir}
}

const (
	evidenceRowHolds   = "| 1. one | `grep -F hallo f` | wereld |"
	evidenceRowFails   = "| 2. two | `cat f` | nope |"
	evidenceRowInvalid = "| 3. three | `rm -rf x` | gone |"
	evidenceRowAfterPR = "| 4. four | `cat f` | `na PR: nope` |"
)

func evidenceRunJSONCases() []evidenceJSONCase {
	return []evidenceJSONCase{
		{"every row holds", "evidence_run_holds.json", func(t *testing.T) []string {
			return append(evidenceRunBody(t, evidenceRowHolds, evidenceRowAfterPR), "--before-pr")
		}, 0},
		{"a row fails", "evidence_run_fails.json", func(t *testing.T) []string {
			return evidenceRunBody(t, evidenceRowHolds, evidenceRowFails)
		}, 1},
		{"a row is invalid", "evidence_run_invalid.json", func(t *testing.T) []string {
			return evidenceRunBody(t, evidenceRowHolds, evidenceRowInvalid)
		}, 1},
		{"a row is not measurable", "evidence_run_unmeasurable.json", func(t *testing.T) []string {
			args := evidenceRunBody(t, evidenceRowHolds)
			t.Setenv("PATH", t.TempDir())
			return args
		}, 4},
		{"no Evidence block", "evidence_run_no_block.json", func(t *testing.T) []string {
			args := evidenceRunBody(t, evidenceRowHolds)
			args[3] = "8"
			return args
		}, 2},
		{"could not check", "evidence_run_could_not_check.json", func(t *testing.T) []string {
			args := evidenceRunBody(t, evidenceRowHolds)
			args[5] = "missing-body.md"
			return args
		}, 3},
	}
}

// runEvidenceJSONGolden runs every case with --json: one line on stdout, the exit code of the
// case, and that line, with the temporary project as <root>, equal to its golden file.
func runEvidenceJSONGolden(t *testing.T, cases []evidenceJSONCase) {
	t.Helper()
	for _, tc := range cases {
		var out string
		ok := t.Run(tc.name, func(t *testing.T) {
			root := gateProject(t)
			code, o, errOut := runCommand("", append(tc.args(t), "--json")...)
			if code != tc.code || strings.Count(o, "\n") != 1 {
				t.Fatalf(outFmt, code, o, errOut)
			}
			// A root with a backslash (a TMPDIR such as "lh link\x") is escaped in the JSON.
			escaped := strings.Trim(strconv.Quote(root), `"`)
			out = strings.ReplaceAll(strings.ReplaceAll(o, escaped, "<root>"), root, "<root>")
		})
		if ok {
			compareGolden(t, tc.golden, out)
		}
	}
}

// Red when `evidence check --json` changes its bytes, its exit code, or prints more than one line.
func TestEvidenceCheckJSON_Golden(t *testing.T) {
	runEvidenceJSONGolden(t, evidenceCheckJSONCases())
}

// Red when `evidence run --json` changes its bytes, its exit code, or prints more than one line.
func TestEvidenceRunJSON_Golden(t *testing.T) {
	runEvidenceJSONGolden(t, evidenceRunJSONCases())
}

// Red when `--json` changes the exit code of `evidence check` or `evidence run`, or when the
// stderr of a run without COULD NOT CHECK is no longer empty.
func TestEvidenceJSONExitCodesUnchanged(t *testing.T) {
	for _, tc := range append(evidenceCheckJSONCases(), evidenceRunJSONCases()...) {
		t.Run(tc.name, func(t *testing.T) {
			gateProject(t)
			args := tc.args(t)
			plain, _, _ := runCommand("", args...)
			withJSON, _, errOut := runCommand("", append(args, "--json")...)
			if plain != tc.code || withJSON != tc.code {
				t.Errorf("exit without --json %d, with %d, want %d", plain, withJSON, tc.code)
			}
			if tc.code != 3 && errOut != "" {
				t.Errorf("stderr under --json = %q, want empty", errOut)
			}
		})
	}
}

// Red when a COULD NOT CHECK under --json no longer moves its text line to stderr: the text form
// prints it on stdout, --json prints the envelope there and the same line on stderr.
func TestEvidenceJSONCouldNotCheckLineOnStderr(t *testing.T) {
	for _, tc := range append(evidenceCheckJSONCases(), evidenceRunJSONCases()...) {
		if tc.code != 3 {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			gateProject(t)
			args := tc.args(t)
			_, plainOut, plainErr := runCommand("", args...)
			_, out, errOut := runCommand("", append(args, "--json")...)
			if !strings.HasPrefix(plainOut, "COULD NOT CHECK: ") || plainErr != "" {
				t.Fatalf("text form: out %q err %q", plainOut, plainErr)
			}
			if errOut != plainOut || !strings.Contains(out, `"status":"could_not_check"`) {
				t.Errorf("--json: out %q err %q, want the envelope and err %q", out, errOut, plainOut)
			}
		})
	}
}

// Red when a usage error under `--json` prints anything on stdout, or changes exit code or stderr:
// the existing exit is 2, so stdout stays empty.
func TestEvidenceUsageErrorJSON_Golden(t *testing.T) {
	for _, args := range [][]string{
		{"run", "--body-file", "b", "--cwd", "c"},
		{"run", "--issue", "5", "--body-file", "b", "--cwd", "c", "extra"},
		{"run", "--issue", "x", "--body-file", "b", "--cwd", "c"},
		{"check"},
		{"check", "a", "b"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			gateProject(t)
			plainCode, plainOut, plainErr := runCommand("", append([]string{"evidence"}, args...)...)
			code, out, errOut := runCommand("", append(append([]string{"evidence"}, args...), "--json")...)
			if code != 2 || out != "" || errOut == "" {
				t.Fatalf(outFmt, code, out, errOut)
			}
			if plainCode != code || plainOut != out || plainErr != errOut {
				t.Errorf("usage error differs without --json: %d %q %q", plainCode, plainOut, plainErr)
			}
		})
	}
}

// Red when `evidence publish` gains a --json flag: it writes, it reports no findings.
func TestEvidencePublishHasNoJSONFlag(t *testing.T) {
	cmd := newEvidencePublishCommand()
	if cmd.Flags().Lookup("json") != nil {
		t.Error("evidence publish has a --json flag")
	}
}
