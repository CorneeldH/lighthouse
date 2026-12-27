//go:build linux

package scratch

import (
	"os"
	"path/filepath"
	"testing"
)

const testSID = "0b1c2d3e-aaaa-bbbb-cccc-1234567890ab"

type liveFixture struct {
	proc, state, sessionDir string
}

func newLiveFixture(t *testing.T, knownRun bool) liveFixture {
	t.Helper()
	f := liveFixture{proc: t.TempDir(), state: t.TempDir()}
	f.sessionDir = filepath.Join(t.TempDir(), "claude-1000", "slug", testSID)
	if err := os.MkdirAll(f.sessionDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if knownRun {
		if err := os.MkdirAll(filepath.Join(f.state, "runs", testSID), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f liveFixture) cmdline(t *testing.T, pid string, args ...string) {
	t.Helper()
	dir := filepath.Join(f.proc, pid)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var b []byte
	for _, a := range args {
		b = append(b, a...)
		b = append(b, 0)
	}
	if err := os.WriteFile(filepath.Join(dir, "cmdline"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f liveFixture) fd(t *testing.T, pid, target string) {
	t.Helper()
	dir := filepath.Join(f.proc, pid, "fd")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "5")); err != nil {
		t.Fatal(err)
	}
}

func (f liveFixture) live() Liveness {
	return ProcLiveness(f.proc, f.state)(f.sessionDir)
}

func TestProcLiveness_ProcessMentionsSessionID(t *testing.T) {
	f := newLiveFixture(t, true)
	f.cmdline(t, "10", "claude", "--session-id", testSID, "--print")
	if got := f.live(); got != Alive {
		t.Fatalf("got %v, want Alive", got)
	}
}

func TestProcLiveness_SessionIDEqualsForm(t *testing.T) {
	f := newLiveFixture(t, true)
	f.cmdline(t, "10", "claude", "--session-id="+testSID)
	if got := f.live(); got != Alive {
		t.Fatalf("got %v, want Alive", got)
	}
}

func TestProcLiveness_ResumeMentionsSessionID(t *testing.T) {
	f := newLiveFixture(t, true)
	f.cmdline(t, "10", "claude", "--resume", testSID)
	if got := f.live(); got != Alive {
		t.Fatalf("got %v, want Alive", got)
	}
}

func TestProcLiveness_OpenFdInsideSessionDir(t *testing.T) {
	f := newLiveFixture(t, true)
	f.cmdline(t, "10", "claude")
	f.fd(t, "10", filepath.Join(f.sessionDir, "tasks"))
	if got := f.live(); got != Alive {
		t.Fatalf("got %v, want Alive", got)
	}
}

func TestProcLiveness_FdOnSiblingPrefixDoesNotCount(t *testing.T) {
	f := newLiveFixture(t, true)
	f.fd(t, "10", f.sessionDir+"-other/tasks")
	if got := f.live(); got != Dead {
		t.Fatalf("got %v, want Dead", got)
	}
}

func TestProcLiveness_NoProcessMentions(t *testing.T) {
	f := newLiveFixture(t, true)
	f.cmdline(t, "10", "claude", "--session-id", "other-id")
	if got := f.live(); got != Dead {
		t.Fatalf("got %v, want Dead", got)
	}
}

func TestProcLiveness_InteractiveStyleDirStays(t *testing.T) {
	f := newLiveFixture(t, false)
	f.cmdline(t, "10", "claude", "--session-id", "other-id")
	if got := f.live(); got != Unknown {
		t.Fatalf("got %v, want Unknown", got)
	}
}

func TestProcLiveness_ProcUnreadable(t *testing.T) {
	f := newLiveFixture(t, true)
	f.proc = filepath.Join(f.proc, "missing")
	if got := f.live(); got != Unknown {
		t.Fatalf("got %v, want Unknown", got)
	}
}

func TestProcLiveness_ForeignUnreadableProcessStillDead(t *testing.T) {
	f := newLiveFixture(t, true)
	// A foreign process: the directory exists but cmdline and fd are unreadable.
	if err := os.MkdirAll(filepath.Join(f.proc, "20", "fd"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(f.proc, "21"), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := f.live(); got != Dead {
		t.Fatalf("got %v, want Dead", got)
	}
}
