package hook

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
)

// Classification: this is a hook/gate change; the likely regression surface is the outcome a
// run is recorded with, and a recorder that changes what the gate says.

// saying is the output of a hook that reports message.
func saying(message string) map[string]any {
	return map[string]any{"systemMessage": message}
}

// red if a result lands in another outcome than decision D4 gives it.
func TestOutcomeOf(t *testing.T) {
	deny := map[string]any{"hookSpecificOutput": map[string]any{
		"permissionDecision": "deny", "permissionDecisionReason": "no",
	}}
	cncDeny := map[string]any{"hookSpecificOutput": map[string]any{
		"permissionDecision": "deny", "permissionDecisionReason": "COULD NOT CHECK: x",
	}}
	isolateReasons(t)
	red := Declare("rr-outcome", "tests-red")[0]
	tests := []struct {
		name string
		res  Result
		ok   bool
		want levellog.Outcome
	}{
		{"silent success", Result{}, true, levellog.OutcomePassed},
		{"system message", Result{Output: saying("hi")}, true, levellog.OutcomeNotice},
		{"text", Result{Text: "hi"}, true, levellog.OutcomeNotice},
		{"stderr with code 0", Result{Stderr: "hi"}, true, levellog.OutcomeNotice},
		{"exit 2", Result{Code: 2, Stderr: "no"}, true, levellog.OutcomeBlocked},
		{"deny with exit 0", Result{Output: deny}, true, levellog.OutcomeBlocked},
		{"decision block with exit 0", Result{Output: map[string]any{"decision": "block"}}, true, levellog.OutcomeBlocked},
		{"panic", Result{}, false, levellog.OutcomeCNC},
		{"exit 3", Result{Code: ExitUnknown}, true, levellog.OutcomeCNC},
		{"CouldNotCheck", CouldNotCheck("COULD NOT CHECK: x"), true, levellog.OutcomeCNC},
		{"systemMessage COULD NOT CHECK", Result{Output: saying("a\nCOULD NOT CHECK: x")}, true, levellog.OutcomeCNC},
		{"block quoting the token", Block(red, "red:\n  want COULD NOT CHECK: x"), true, levellog.OutcomeBlocked},
		{"tag per finding line, quoting the token", BlockTagged("2 findings\na.md:1 "+red.Tag()+" COULD NOT CHECK", red), true, levellog.OutcomeBlocked},
		{"CouldNotCheck quoting a tag", CouldNotCheck("COULD NOT CHECK: aborted\n" + red.Tag() + " red"), true, levellog.OutcomeCNC},
		{"CouldNotCheck quoting an unknown tag first", CouldNotCheck("[rr-outcome/other] COULD NOT CHECK: x"), true, levellog.OutcomeCNC},
		{"text COULD NOT CHECK", Result{Text: "COULD NOT CHECK: x"}, true, levellog.OutcomeCNC},
		{"deny reason COULD NOT CHECK", Result{Output: cncDeny}, true, levellog.OutcomeCNC},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := outcomeOf(tt.res, tt.ok); got != tt.want {
				t.Errorf("outcomeOf = %q, want %q", got, tt.want)
			}
		})
	}
}

// runLines are the run logbook lines in the file at path; none when there is no file.
func runLines(t testing.TB, path string) []levellog.RunEntry {
	t.Helper()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []levellog.RunEntry
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var e levellog.RunEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("run line %q: %v", line, err)
		}
		out = append(out, e)
	}
	return out
}

// sharedRuns are the lines of the run logbook of env's repository.
func sharedRuns(t testing.TB, env Env) []levellog.RunEntry {
	t.Helper()
	dir, err := levellog.Dir()
	if err != nil {
		t.Fatal(err)
	}
	key, err := levellog.FileKey(env.Root)
	if err != nil {
		t.Fatal(err)
	}
	return runLines(t, filepath.Join(dir, key+".runs.jsonl"))
}

func returning(res Result) Func {
	return func(context.Context, string, string, Payload) Result { return res }
}

func wantOneRun(t *testing.T, got []levellog.RunEntry, gate string, want levellog.Outcome) {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("run lines = %+v, want one", got)
	}
	e := got[0]
	if e.Gate != gate || e.Outcome != want || e.DurationUS < 0 || e.At.IsZero() {
		t.Errorf("run line = %+v, want gate %q outcome %q", e, gate, want)
	}
}

// red if a run on stand on leaves no line, or one with another gate or outcome.
func TestRunRecordsOutcomePerStandOn(t *testing.T) {
	tests := []struct {
		name string
		f    Func
		want levellog.Outcome
	}{
		{"rr-pass", returning(Result{}), levellog.OutcomePassed},
		{"rr-notice", returning(Result{Output: saying("hi")}), levellog.OutcomeNotice},
		{"rr-block", returning(Result{Code: 2, Stderr: "no\n"}), levellog.OutcomeBlocked},
		{"rr-panic", func(context.Context, string, string, Payload) Result { panic("kaput") }, levellog.OutcomeCNC},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := logEnv(t)
			register(t, tt.name, tt.f)
			call(t, tt.name, "s", env)
			wantOneRun(t, sharedRuns(t, env), tt.name, tt.want)
		})
	}
}

// red if a notice of the runtime itself turns a passed gate into a reporting one.
func TestRunRecordsPassedWhenTheRuntimeAddsANotice(t *testing.T) {
	env := logEnv(t)
	env.ManifestVersion, env.BinaryVersion = "v0.12.1", "v0.13.0"
	register(t, "rr-quiet", okHook(""))
	_, out, _ := call(t, "rr-quiet", "s", env)
	if message(t, out) != versionNotice {
		t.Fatalf("stdout = %q, want the version notice", out)
	}
	wantOneRun(t, sharedRuns(t, env), "rr-quiet", levellog.OutcomePassed)
}

// red if the duration is cut to milliseconds, is not in microseconds, or leaves the hook out.
func TestRunRecordsDurationInMicroseconds(t *testing.T) {
	const slept = 3 * time.Millisecond
	env := logEnv(t)
	register(t, "rr-slow", func(context.Context, string, string, Payload) Result {
		time.Sleep(slept)
		return Result{}
	})
	before := time.Now()
	call(t, "rr-slow", "s", env)
	took := time.Since(before)
	got := sharedRuns(t, env)
	wantOneRun(t, got, "rr-slow", levellog.OutcomePassed)
	if us := got[0].DurationUS; us < 3000 || us > took.Microseconds() {
		t.Errorf("duration = %d us, want at least 3000 and at most the %d of the call", us, took.Microseconds())
	}
}

// red if an early exit of Run leaves no line.
func TestRunRecordsUnreadableLevelAsCNC(t *testing.T) {
	env := logEnv(t)
	env.LevelErr = errors.New("broken")
	register(t, "rr-level", okHook(""))
	call(t, "rr-level", "s", env)
	wantOneRun(t, sharedRuns(t, env), "rr-level", levellog.OutcomeCNC)
}

// red if a switched-off hook or an unknown name counts as a run.
func TestRunOffRecordsNothing(t *testing.T) {
	env := logEnv(t)
	env.Level = installedWith("blk", levels.StandOff)
	var ran bool
	register(t, "blk", blocker(&ran))
	call(t, "blk", "s", env)
	call(t, "rr-unknown", "s", env)
	if got := sharedRuns(t, env); len(got) != 0 {
		t.Errorf("run lines = %+v, want none", got)
	}
}

// red if stand log records no run, or the exit code 0 in place of what the hook would have done.
func TestRunLogStandRecordsRunToo(t *testing.T) {
	env := logEnv(t)
	env.Level = installedWith("blk", levels.StandLog)
	var ran bool
	register(t, "blk", blocker(&ran))
	call(t, "blk", "s", env)
	wantOneRun(t, sharedRuns(t, env), "blk", levellog.OutcomeBlocked)
}

// red if a controller run records in the shared run logbook instead of its run directory.
func TestRunInControllerRunRecordsInRunDir(t *testing.T) {
	env := logEnv(t)
	t.Setenv("LIGHTHOUSE_CONTROLLER_RUN", "sess1")
	register(t, "rr-ctl", okHook(""))
	call(t, "rr-ctl", "s", env)
	state, err := collect.StateDir(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(collect.RunDir(state, "sess1"), levellog.RunsFileName)
	wantOneRun(t, runLines(t, path), "rr-ctl", levellog.OutcomePassed)
	if got := sharedRuns(t, env); len(got) != 0 {
		t.Errorf("shared run lines = %+v, want none", got)
	}
}

// red if a failing recorder changes the exit code, stdout or stderr of a gate.
func TestFailingRecorderChangesNothing(t *testing.T) {
	env := logEnv(t)
	register(t, "rr-loud", returning(Result{
		Code: 2, Stderr: "no\n", Output: saying("hi"),
	}))
	code, out, errOut := call(t, "rr-loud", "s", env)
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", blocked) // a file: no directory can be made under it
	gotCode, gotOut, gotErr := call(t, "rr-loud", "s", env)
	if gotCode != code || gotOut != out || gotErr != errOut {
		t.Errorf("with a failing recorder: %d %q %q, want %d %q %q", gotCode, gotOut, gotErr, code, out, errOut)
	}
}
