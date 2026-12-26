//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

const (
	lintUnchecked  = "go-lint-gate: COULD NOT CHECK — "
	lintNotChecked = "go-lint-gate: not checked — no go.mod in the repository root"
	lintFinding    = "a.go:5:22: Error return value of `os.Remove` is not checked (errcheck)"
	goStub         = `#!/bin/bash
echo "go $*" >> "$STUB_LOG"
exit 0
`
	// With STUB_FAIL_IN set, `run` finds STUB_RUN_OUT only in that directory.
	// The stub names its directory the way Go does: msys bash on Windows says /c/… for $PWD,
	// `pwd -W` gives C:/… there, turned into C:\… (#578); elsewhere `pwd -W` fails and $PWD stays.
	lintStub = `#!/bin/bash
HERE=$(pwd -W 2>/dev/null) && HERE=${HERE//\//\\} || HERE=$PWD
echo "$* @ $HERE" >> "$STUB_LOG"
case "$1" in
  version) echo "${STUB_VERSION:-2.15.0}" ;;
  linters)
    if [ -n "$STUB_LINTERS_RC" ]; then exit "$STUB_LINTERS_RC"; fi
    DEFAULT='{"Enabled":[{"name":"errcheck"},{"name":"govet"},{"name":"ineffassign"},{"name":"staticcheck"},{"name":"unused"}]}'
    echo "${STUB_LINTERS_OUT:-$DEFAULT}" ;;
  config) exit ${STUB_VERIFY_RC:-0} ;;
  run)
    if [ -n "$STUB_FAIL_IN" ]; then
      [ "$HERE" = "$STUB_FAIL_IN" ] || exit 0
      echo "$STUB_RUN_OUT"; exit 1
    fi
    echo "$STUB_RUN_OUT"; exit ${STUB_RUN_RC:-0} ;;
esac
`
)

// lintTools are the tools the hook needs; lighthouse is the binary built from this checkout.
var lintTools = []string{"bash", "jq", "git", "cat", "tr", "head", "sed", "lighthouse", "mktemp", "rm"}

// lintGateNewRepo is a repository with the go pack installed, and a go.mod unless goMod is false;
// pin, when set, is the content of .golangci-version.
func lintGateNewRepo(t *testing.T, bin string, goMod bool, pin string) (repo, command string) {
	t.Helper()
	repo = packRepo(t, bin, map[string]string{"go.mod": "module example.com/m\n\ngo 1.26\n"}, "Packages: core, go (found go.mod)\n")
	command, _ = registeredHook(t, repo, "Stop", "", "go-lint-gate.sh")
	if !goMod {
		if err := os.Remove(filepath.Join(repo, "go.mod")); err != nil {
			t.Fatal(err)
		}
	}
	if pin != "" {
		writeFile(t, repo, ".golangci-version", pin)
	}
	return repo, command
}

// lintGateStubEnv is an environment whose go and golangci-lint are stubs that log to STUB_LOG, the
// alarm directory XDG_CACHE_HOME in a temporary directory (never the real alarm of the
// machine) and extra (KEY=value) on top.
func lintGateStubEnv(t *testing.T, bin string, extra ...string) (env []string, log, xdg string) {
	t.Helper()
	dir := toolDir(t, bin, lintTools, "", map[string]string{"go": goStub, "golangci-lint": lintStub})
	log = filepath.Join(t.TempDir(), "stub.log")
	xdg = t.TempDir()
	env = append([]string{
		"PATH=" + dir + string(os.PathListSeparator) + filepath.Dir(bin) + string(os.PathListSeparator) + os.Getenv("PATH"),
		"STUB_LOG=" + log,
		"XDG_CACHE_HOME=" + xdg,
	}, extra...)
	return env, log, xdg
}

// lintGateBareEnv is an environment whose PATH is dir alone.
func lintGateBareEnv(t *testing.T, dir string) []string {
	t.Helper()
	return []string{"PATH=" + dir, "STUB_LOG=" + filepath.Join(t.TempDir(), "l"), "XDG_CACHE_HOME=" + t.TempDir()}
}

// lintGateEditTurn is the payload of a turn that edited a file in edited, from a session whose cwd
// is root; edited is a path.
func lintGateEditTurn(t *testing.T, root, edited string) map[string]any {
	t.Helper()
	transcript := writeTranscript(t, filepath.Join(t.TempDir(), "transcript.jsonl"),
		promptEntry(root, promptTS),
		toolEntry("Edit", map[string]any{"file_path": edited}, root, toolTS),
		resultEntry(root, resultTS))
	return stopPayload(root, transcript, false)
}

// lintGateCleanTurn is the payload of a turn that started now and edited only edited in root.
func lintGateCleanTurn(t *testing.T, root, edited string) map[string]any {
	t.Helper()
	pastThisSecond()
	transcript := writeTranscript(t, filepath.Join(t.TempDir(), "transcript.jsonl"),
		promptEntry(root, stamp(time.Now())),
		toolEntry("Edit", map[string]any{"file_path": filepath.Join(root, edited)}, root, toolTS),
		resultEntry(root, resultTS))
	return stopPayload(root, transcript, false)
}

// lintGateWorktree commits the repo and adds a worktree of it.
func lintGateWorktree(t *testing.T, root string) string {
	t.Helper()
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "init")
	wt := filepath.Join(root, ".claude", "worktrees", "wt")
	git(t, root, "worktree", "add", "-q", wt, "-b", "wt")
	return wt
}

// lintGateTurn is the payload of a turn that edited a Go file in root.
func lintGateTurn(t *testing.T, root string) map[string]any {
	return lintGateEditTurn(t, root, filepath.Join(root, "a.go"))
}

// lintGateMessage is the systemMessage of a hook that exited 0.
func lintGateMessage(t *testing.T, code int, stdout, stderr string) string {
	t.Helper()
	if code != 0 {
		t.Fatalf("rc %d\n%s%s", code, stdout, stderr)
	}
	var out struct {
		SystemMessage string `json:"systemMessage"`
	}
	if err := json.Unmarshal([]byte(stdout), &out); err != nil {
		t.Fatalf("stdout %q is no JSON: %v", stdout, err)
	}
	return out.SystemMessage
}

func lintGateSilent(t *testing.T, code int, stdout, stderr string) {
	t.Helper()
	if code != 0 || stdout != "" {
		t.Fatalf("want silent rc 0, got rc %d\n%s%s", code, stdout, stderr)
	}
}

func lintGateReadLog(t *testing.T, log string) string {
	t.Helper()
	data, err := os.ReadFile(log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

func lintGateRuns(t *testing.T, log string) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(lintGateReadLog(t, log), "\n") {
		if strings.HasPrefix(line, "run ") {
			out = append(out, line)
		}
	}
	return out
}

func lintGateEqualLines(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("lint runs:\n%q\nwant:\n%q", got, want)
	}
}

// lintGateAlarm writes line as the usage alarm that the gate reads through XDG_CACHE_HOME=xdg.
func lintGateAlarm(t *testing.T, xdg, local string, delta time.Duration) {
	t.Helper()
	at := time.Now().UTC().Add(delta).Format("2006-01-02T15:04:05Z")
	writeFile(t, xdg, "lighthouse/usage-window.alarm", "venster 92 "+local+" "+at+"\n")
}

func lintGateSkipMessage(root string) string {
	return "go-lint-gate: not checked — the turn touched no Go path in " + root + "."
}

func TestGoLintGate(t *testing.T) {
	bin := buildLighthouse(t)

	// Every subtest builds its own repository and tool directory and shares nothing but the
	// binary, so they run in parallel: on Windows one subtest costs 6 to 10 s of process start,
	// and 30 of them in a row used up most of the 10 minute limit of the package (#1126).
	// The group t.Run returns only when all parallel subtests are done.
	t.Run("subtests", func(t *testing.T) {
		runGroup := func(cases []lintGateCase) {
			for _, c := range cases {
				lintGateSub(t, c.name, func(t *testing.T) { c.run(t, bin) })
			}
		}
		runGroup(lintGateCasesBeforeUnreadable)
		lintGateUnreadableLinterList(t, bin)
		runGroup(lintGateCasesBeforeMissingTool)
		lintGateMissingTool(t, bin)
		runGroup(lintGateCasesBeforeGoPath)
		lintGateGoPathLints(t, bin)
		runGroup(lintGateCasesLast)
	})
}

// lintGateSub runs fn as a parallel subtest of t and logs how long it took, so a -v run shows
// where the Windows time of a subtest goes.
func lintGateSub(t *testing.T, name string, fn func(t *testing.T)) {
	t.Run(name, func(t *testing.T) {
		t.Parallel()
		start := time.Now()
		defer func() { t.Logf("subtest took %s", time.Since(start).Round(time.Millisecond)) }()
		fn(t)
	})
}

// lintGateCase is one subtest of TestGoLintGate.
type lintGateCase struct {
	name string
	run  func(t *testing.T, bin string)
}

var lintGateCasesBeforeUnreadable = []lintGateCase{
	{"clean_passes", lintGateClean},
	{"lint_failure_could_not_check", lintGateLintFailure},
	{"invalid_config_could_not_check", lintGateInvalidConfig},
}

var lintGateCasesBeforeMissingTool = []lintGateCase{
	{"linter_off_blocks_on_the_floor", lintGateLinterOff},
	{"no_config_file_lints_with_defaults", lintGateNoConfigFile},
	{"pin_matches_with_v_and_newline", lintGatePinMatches},
	{"pin_mismatch_could_not_check", lintGatePinMismatch},
	{"no_pin_runs_unpinned", lintGateNoPin},
	{"no_go_mod_reports_not_checked", lintGateNoGoMod},
	{"no_go_mod_without_golangci_lint_reports_not_checked", lintGateNoGoModWithoutLint},
	{"stop_hook_active_passes", lintGateStopHookActive},
}

var lintGateCasesBeforeGoPath = []lintGateCase{
	{"a_finding_in_the_edited_worktree_blocks_with_the_cwd_on_main", lintGateFindingInEditedWorktree},
	{"a_finding_in_an_untouched_worktree_does_not_block", lintGateFindingInUntouchedWorktree},
	{"every_checkout_of_the_turn_is_linted", lintGateEveryCheckout},
	{"without_a_transcript_could_not_check", lintGateWithoutTranscript},
	{"valid_usage_alarm_skips_the_lint", lintGateValidAlarm},
	{"without_lighthouse_a_valid_alarm_could_not_check", lintGateAlarmWithoutLighthouse},
	{"alarm_is_read_with_lighthouse_usage_alarm", lintGateAlarmViaUsageAlarm},
	{"help_text_from_an_old_lighthouse_is_no_alarm", lintGateOldLighthouseHelp},
	{"stop_hook_active_with_alarm_is_silent", lintGateStopHookActiveAlarm},
	{"a_turn_without_go_paths_skips_and_says_so", lintGateNoGoPaths},
}

var lintGateCasesLast = []lintGateCase{
	{"a_skipped_root_needs_no_go_tooling", lintGateSkippedRoot},
	{"an_untouched_root_is_named_next_to_a_finding", lintGateUntouchedRootNamed},
}

// lintGateUnreadableLinterList runs the subtests for a linter list the gate cannot read.
func lintGateUnreadableLinterList(t *testing.T, bin string) {
	for name, extra := range map[string]string{
		"fails":     "STUB_LINTERS_RC=3",
		"empty-set": "STUB_LINTERS_OUT={}",
		"not-json":  "STUB_LINTERS_OUT=not json",
	} {
		lintGateSub(t, "unreadable_linter_list_says_the_floor_is_unchecked/"+name, func(t *testing.T) {
			repo, command := lintGateNewRepo(t, bin, true, "")
			env, log, _ := lintGateStubEnv(t, bin, extra)
			code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
			if got := lintGateMessage(t, code, stdout, stderr); !strings.Contains(got, "COULD NOT CHECK the floor") {
				t.Fatalf("message %q", got)
			}
			if got := lintGateReadLog(t, log); !strings.Contains(got, "run ./...") {
				t.Fatalf("the lint run was skipped:\n%s", got)
			}
		})
	}
}

// lintGateMissingTool runs the subtests for each tool that is missing from the PATH.
func lintGateMissingTool(t *testing.T, bin string) {
	for _, tool := range []string{"go", "golangci-lint", "jq", "git", "lighthouse"} {
		lintGateSub(t, "missing_tool_could_not_check/"+tool, func(t *testing.T) {
			repo, command := lintGateNewRepo(t, bin, true, "")
			stubs := map[string]string{"go": goStub, "golangci-lint": lintStub}
			delete(stubs, tool)
			dir := toolDir(t, bin, lintTools, tool, stubs)
			code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), lintGateBareEnv(t, dir))
			got := lintGateMessage(t, code, stdout, stderr)
			if !strings.HasPrefix(got, lintUnchecked) || !strings.Contains(got, tool) {
				t.Fatalf("message %q", got)
			}
		})
	}
}

// lintGateGoPathLints runs the subtests for each path that makes the gate lint.
func lintGateGoPathLints(t *testing.T, bin string) {
	for _, rel := range []string{"internal/x/a.go", "go.mod", "go.sum", ".golangci.yml", ".golangci-version"} {
		lintGateSub(t, "a_go_path_lints/"+rel, func(t *testing.T) {
			repo, command := lintGateNewRepo(t, bin, true, "")
			lintGateWorktree(t, repo)
			env, log, _ := lintGateStubEnv(t, bin)
			code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateCleanTurn(t, repo, rel), env)
			if code != 0 {
				t.Fatalf("rc %d\n%s%s", code, stdout, stderr)
			}
			lintGateEqualLines(t, lintGateRuns(t, log), "run ./... @ "+repo)
		})
	}
}

func lintGateClean(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	env, log, _ := lintGateStubEnv(t, bin)
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	lintGateSilent(t, code, stdout, stderr)
	if got := lintGateReadLog(t, log); !strings.Contains(got, "run ./...") || strings.Contains(got, "vet") {
		t.Fatalf("log:\n%s", got)
	}
}

func lintGateLintFailure(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	env, _, _ := lintGateStubEnv(t, bin, "STUB_RUN_RC=3")
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	if got := lintGateMessage(t, code, stdout, stderr); !strings.HasPrefix(got, lintUnchecked) {
		t.Fatalf("message %q", got)
	}
}

func lintGateInvalidConfig(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	env, log, _ := lintGateStubEnv(t, bin, "STUB_VERIFY_RC=3")
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	if got := lintGateMessage(t, code, stdout, stderr); !strings.HasPrefix(got, lintUnchecked) {
		t.Fatalf("message %q", got)
	}
	if got := lintGateReadLog(t, log); strings.Contains(got, "run ./...") {
		t.Fatalf("linted with an invalid config:\n%s", got)
	}
}

func lintGateLinterOff(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	out := `{"Enabled":[{"name":"govet"},{"name":"ineffassign"},{"name":"staticcheck"},{"name":"unused"}]}`
	env, log, _ := lintGateStubEnv(t, bin, "STUB_LINTERS_OUT="+out)
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	if code != 2 {
		t.Fatalf("rc %d, want 2\n%s%s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "[go-lint-gate/errcheck]") {
		t.Errorf("stderr lacks the floor reason:\n%s", stderr)
	}
	if got := lintGateReadLog(t, log); strings.Contains(got, "run ./...") {
		t.Errorf("linted past a floor block:\n%s", got)
	}
}

func lintGateNoConfigFile(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	env, log, _ := lintGateStubEnv(t, bin, "STUB_VERIFY_RC=6")
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	lintGateSilent(t, code, stdout, stderr)
	if got := lintGateReadLog(t, log); !strings.Contains(got, "run ./...") {
		t.Fatalf("log:\n%s", got)
	}
}

func lintGatePinMatches(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "v2.15.0\n")
	env, log, _ := lintGateStubEnv(t, bin, "STUB_VERSION=2.15.0")
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	lintGateSilent(t, code, stdout, stderr)
	if got := lintGateReadLog(t, log); !strings.Contains(got, "run ./...") {
		t.Fatalf("log:\n%s", got)
	}
}

func lintGatePinMismatch(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "v2.15.0")
	env, log, _ := lintGateStubEnv(t, bin, "STUB_VERSION=2.11.4")
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	got := lintGateMessage(t, code, stdout, stderr)
	if !strings.HasPrefix(got, lintUnchecked) || !strings.Contains(got, "2.11.4") || !strings.Contains(got, "2.15.0") {
		t.Fatalf("message %q", got)
	}
	if l := lintGateReadLog(t, log); strings.Contains(l, "run ./...") {
		t.Fatalf("linted with the wrong version:\n%s", l)
	}
}

func lintGateNoPin(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	env, log, _ := lintGateStubEnv(t, bin, "STUB_VERSION=2.99.9")
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	lintGateSilent(t, code, stdout, stderr)
	if got := lintGateReadLog(t, log); !strings.Contains(got, "run ./...") {
		t.Fatalf("log:\n%s", got)
	}
}

func lintGateNoGoMod(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, false, "")
	env, log, _ := lintGateStubEnv(t, bin)
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	if got := lintGateMessage(t, code, stdout, stderr); !strings.HasPrefix(got, lintNotChecked) {
		t.Fatalf("message %q", got)
	}
	if got := lintGateReadLog(t, log); got != "" {
		t.Fatalf("a tool ran without a go.mod:\n%s", got)
	}
}

func lintGateNoGoModWithoutLint(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, false, "")
	dir := toolDir(t, bin, lintTools, "", map[string]string{"go": goStub})
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), lintGateBareEnv(t, dir))
	if got := lintGateMessage(t, code, stdout, stderr); !strings.HasPrefix(got, lintNotChecked) {
		t.Fatalf("message %q", got)
	}
}

func lintGateStopHookActive(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	env, log, _ := lintGateStubEnv(t, bin, "STUB_RUN_RC=1")
	code, stdout, stderr := runPackHook(t, bin, repo, command, map[string]any{"stop_hook_active": true, "cwd": repo}, env)
	lintGateSilent(t, code, stdout, stderr)
	if got := lintGateReadLog(t, log); got != "" {
		t.Fatalf("a tool ran on the second Stop:\n%s", got)
	}
}

func lintGateFindingInEditedWorktree(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	wt := lintGateWorktree(t, repo)
	env, log, _ := lintGateStubEnv(t, bin, "STUB_FAIL_IN="+wt, "STUB_RUN_OUT="+lintFinding)
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateEditTurn(t, repo, filepath.Join(wt, "a.go")), env)
	if code != 2 {
		t.Fatalf("rc %d, want 2\n%s%s", code, stdout, stderr)
	}
	if want := "go-lint-gate: golangci-lint finds problems in " + wt + "."; strings.Split(stderr, "\n")[0] != want {
		t.Errorf("first line of stderr, want %q:\n%s", want, stderr)
	}
	if !strings.Contains(stderr, lintFinding) {
		t.Errorf("stderr lacks the finding:\n%s", stderr)
	}
	lintGateEqualLines(t, lintGateRuns(t, log), "run ./... @ "+wt)
}

func lintGateFindingInUntouchedWorktree(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	wt := lintGateWorktree(t, repo)
	env, log, _ := lintGateStubEnv(t, bin, "STUB_FAIL_IN="+wt, "STUB_RUN_OUT="+lintFinding)
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateEditTurn(t, repo, filepath.Join(repo, "a.go")), env)
	lintGateSilent(t, code, stdout, stderr)
	lintGateEqualLines(t, lintGateRuns(t, log), "run ./... @ "+repo)
}

func lintGateEveryCheckout(t *testing.T, bin string) {
	// A Bash call from main into the worktree names both; the finding in the second blocks.
	repo, command := lintGateNewRepo(t, bin, true, "")
	wt := lintGateWorktree(t, repo)
	env, log, _ := lintGateStubEnv(t, bin, "STUB_FAIL_IN="+wt, "STUB_RUN_OUT="+lintFinding)
	writeFile(t, repo, "b.go", "package m\n")
	writeFile(t, wt, "a.go", "package m\n")
	transcript := writeTranscript(t, filepath.Join(t.TempDir(), "transcript.jsonl"),
		promptEntry(repo, promptTS),
		toolEntry("Bash", map[string]any{"command": "git -C " + stubbin.Quote(wt) + " commit -qm x"}, repo, toolTS))
	code, stdout, stderr := runPackHook(t, bin, repo, command, stopPayload(repo, transcript, false), env)
	if code != 2 {
		t.Fatalf("rc %d, want 2\n%s%s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, lintFinding) {
		t.Errorf("stderr lacks the finding:\n%s", stderr)
	}
	lintGateEqualLines(t, lintGateRuns(t, log), "run ./... @ "+repo, "run ./... @ "+wt)
}

func lintGateWithoutTranscript(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	env, log, _ := lintGateStubEnv(t, bin, "STUB_RUN_RC=1", "STUB_RUN_OUT="+lintFinding)
	code, stdout, stderr := runPackHook(t, bin, repo, command, map[string]any{"stop_hook_active": false, "cwd": repo}, env)
	got := lintGateMessage(t, code, stdout, stderr)
	if !strings.HasPrefix(got, lintUnchecked) || !strings.Contains(got, "transcript_path") {
		t.Fatalf("message %q", got)
	}
	lintGateEqualLines(t, lintGateRuns(t, log))
}

func lintGateValidAlarm(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	env, log, xdg := lintGateStubEnv(t, bin, "STUB_RUN_OUT="+lintFinding, "STUB_RUN_RC=1")
	lintGateAlarm(t, xdg, "14_30", time.Hour)
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	want := "go-lint-gate: not checked — the usage alarm is up until 14 30; the usage gate wraps up this session."
	if got := lintGateMessage(t, code, stdout, stderr); got != want {
		t.Fatalf("message %q, want %q", got, want)
	}
	lintGateEqualLines(t, lintGateRuns(t, log))
}

func lintGateAlarmWithoutLighthouse(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	env, log, xdg := lintGateStubEnv(t, bin, "STUB_RUN_OUT="+lintFinding, "STUB_RUN_RC=1")
	lintGateAlarm(t, xdg, "14:30", time.Hour)
	dir := toolDir(t, bin, lintTools, "lighthouse", map[string]string{"go": goStub, "golangci-lint": lintStub})
	env = append(env, "PATH="+dir+string(os.PathListSeparator)+pathWithoutLighthouse(t))
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	want := lintUnchecked + "lighthouse is missing. Nothing was linted; that is not a green light."
	if got := lintGateMessage(t, code, stdout, stderr); got != want {
		t.Fatalf("message %q, want %q", got, want)
	}
	lintGateEqualLines(t, lintGateRuns(t, log))
}

func lintGateAlarmViaUsageAlarm(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	env, _, _ := lintGateStubEnv(t, bin, "STUB_RUN_OUT="+lintFinding, "STUB_RUN_RC=1")
	fake := toolDir(t, bin, nil, "", map[string]string{"lighthouse": lighthouseStub(bin,
		`[ "$*" = "usage alarm" ] || exit 1`+"\n"+"echo 'venster 92 9_15 2099-01-01T00:00:00Z'\n")})
	env = append(env, "PATH="+fake+string(os.PathListSeparator)+strings.TrimPrefix(env[0], "PATH="))
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	want := "go-lint-gate: not checked — the usage alarm is up until 9 15; the usage gate wraps up this session."
	if got := lintGateMessage(t, code, stdout, stderr); got != want {
		t.Fatalf("message %q, want %q", got, want)
	}
}

func lintGateOldLighthouseHelp(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	env, _, _ := lintGateStubEnv(t, bin, "STUB_RUN_OUT="+lintFinding, "STUB_RUN_RC=1")
	old := toolDir(t, bin, nil, "", map[string]string{"lighthouse": lighthouseStub(bin,
		"echo 'Usage:'\necho '  lighthouse usage [command]'\n")})
	env = append(env, "PATH="+old+string(os.PathListSeparator)+strings.TrimPrefix(env[0], "PATH="))
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateTurn(t, repo), env)
	if code != 2 || !strings.Contains(stderr, lintFinding) {
		t.Fatalf("rc %d, want 2 with the finding\n%s%s", code, stdout, stderr)
	}
}

func lintGateStopHookActiveAlarm(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	env, _, xdg := lintGateStubEnv(t, bin, "STUB_RUN_OUT="+lintFinding, "STUB_RUN_RC=1")
	lintGateAlarm(t, xdg, "14:30", time.Hour)
	transcript := writeTranscript(t, filepath.Join(t.TempDir(), "transcript.jsonl"), promptEntry(repo, promptTS))
	code, stdout, stderr := runPackHook(t, bin, repo, command, stopPayload(repo, transcript, true), env)
	lintGateSilent(t, code, stdout, stderr)
}

func lintGateNoGoPaths(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	lintGateWorktree(t, repo)
	env, log, _ := lintGateStubEnv(t, bin)
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateCleanTurn(t, repo, "README.md"), env)
	if got := lintGateMessage(t, code, stdout, stderr); got != lintGateSkipMessage(repo) {
		t.Fatalf("message %q, want %q", got, lintGateSkipMessage(repo))
	}
	lintGateEqualLines(t, lintGateRuns(t, log))
}

func lintGateSkippedRoot(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	lintGateWorktree(t, repo)
	dir := toolDir(t, bin, lintTools, "", nil)
	code, stdout, stderr := runPackHook(t, bin, repo, command, lintGateCleanTurn(t, repo, "README.md"), lintGateBareEnv(t, dir))
	got := lintGateMessage(t, code, stdout, stderr)
	if !strings.Contains(got, "not checked — the turn touched no Go path") || strings.Contains(got, "COULD NOT CHECK") {
		t.Fatalf("message %q", got)
	}
}

func lintGateUntouchedRootNamed(t *testing.T, bin string) {
	repo, command := lintGateNewRepo(t, bin, true, "")
	wt := lintGateWorktree(t, repo)
	env, log, _ := lintGateStubEnv(t, bin, "STUB_FAIL_IN="+wt, "STUB_RUN_OUT="+lintFinding)
	pastThisSecond()
	transcript := writeTranscript(t, filepath.Join(t.TempDir(), "transcript.jsonl"),
		promptEntry(repo, stamp(time.Now())),
		toolEntry("Edit", map[string]any{"file_path": filepath.Join(wt, "a.go")}, repo, toolTS),
		toolEntry("Bash", map[string]any{"command": "ls"}, repo, toolTS),
		resultEntry(repo, resultTS))
	code, stdout, stderr := runPackHook(t, bin, repo, command, stopPayload(repo, transcript, false), env)
	if code != 2 {
		t.Fatalf("rc %d, want 2\n%s%s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, lintFinding) || !strings.Contains(stderr, lintGateSkipMessage(repo)) {
		t.Errorf("stderr lacks the finding or the skip message:\n%s", stderr)
	}
	lintGateEqualLines(t, lintGateRuns(t, log), "run ./... @ "+wt)
}

// pastThisSecond waits until the next whole second: the Stop gate compares the prompt of the
// turn with commits at second precision, so a commit of the setup in the same second would
// count as part of the turn.
func pastThisSecond() {
	now := time.Now()
	time.Sleep(time.Until(now.Truncate(time.Second).Add(1020 * time.Millisecond)))
}
