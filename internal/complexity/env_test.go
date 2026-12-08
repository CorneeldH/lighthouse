package complexity

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// TestDefaultExecTimesOut: a command that outlives execTimeout ends in an error that says it
// timed out, long before the command itself would end.
func TestDefaultExecTimesOut(t *testing.T) {
	if _, err := exec.LookPath("sleep"); err != nil {
		t.Skip("sleep is not on the PATH")
	}
	saved := execTimeout
	execTimeout = 100 * time.Millisecond
	t.Cleanup(func() { execTimeout = saved })

	start := time.Now()
	_, _, _, err := Env{}.exec(t.TempDir(), []string{"sleep", "5"}, nil)
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Fatalf("exec took %v; the deadline did not stop sleep 5", elapsed)
	}
	if err == nil || !strings.Contains(err.Error(), "sleep timed out after 100ms") {
		t.Errorf("err = %v, want one that says sleep timed out after 100ms", err)
	}
}

// TestDefaultExecExitCode: a command that ends in time keeps its exit code and output.
func TestDefaultExecExitCode(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh is not on the PATH")
	}
	out, _, code, err := Env{}.exec(t.TempDir(), []string{"sh", "-c", "echo hi; exit 4"}, nil)
	if err != nil || code != 4 || string(out) != "hi\n" {
		t.Errorf("stdout %q, code %d, err %v; want \"hi\\n\", 4, nil", out, code, err)
	}
}

// TestExecStopsAtDeadline: without an injected Exec, a command stops at the deadline of the run,
// even when execTimeout alone would let it run on.
func TestExecStopsAtDeadline(t *testing.T) {
	if _, err := exec.LookPath("sleep"); err != nil {
		t.Skip("sleep is not on the PATH")
	}
	env := Env{deadline: time.Now().Add(100 * time.Millisecond)}
	start := time.Now()
	_, _, _, err := env.exec(t.TempDir(), []string{"sleep", "5"}, nil)
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Fatalf("exec took %v; the deadline did not stop sleep 5", elapsed)
	}
	if err == nil || !strings.Contains(err.Error(), "sleep timed out") {
		t.Errorf("err = %v, want one that says sleep timed out", err)
	}
}
