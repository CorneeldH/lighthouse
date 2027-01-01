//go:build linux

package scratch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Classification: io (a fake /proc and a fake ~/.claude/sessions) through ProcLiveness. These
// tests fail if a running session, interactive or not, is ever Dead, if a Claude Code process of
// unknown session does not make the answer Unknown, or if an ended session is never Dead.

const testSID = "0b1c2d3e-aaaa-4bbb-8ccc-1234567890ab"

type liveFixture struct {
	t              *testing.T
	proc, sessions string
	session        Session
}

func newLiveFixture(t *testing.T) *liveFixture {
	t.Helper()
	root := filepath.Join(t.TempDir(), "claude-1000")
	f := &liveFixture{t: t, proc: t.TempDir(), sessions: t.TempDir(), session: Session{ID: testSID,
		Dirs: []string{filepath.Join(root, "s", "123456789012"), filepath.Join(root, "-slug", testSID)}}}
	for _, d := range f.session.Dirs {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	f.mounts("/")
	return f
}

func (f *liveFixture) write(path, body string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// process adds a process in state with start time start<pid>, for example start10.
func (f *liveFixture) process(pid, comm, state string, args ...string) {
	f.t.Helper()
	f.write(filepath.Join(f.proc, pid, "stat"),
		fmt.Sprintf("%s (%s) %s 1%s start%s 0 0\n", pid, comm, state, strings.Repeat(" 0", 17), pid))
	f.write(filepath.Join(f.proc, pid, "cmdline"), strings.Join(args, "\x00")+"\x00")
}

func (f *liveFixture) register(pid, sid, start string) {
	f.t.Helper()
	f.write(filepath.Join(f.sessions, pid+".json"), fmt.Sprintf(`{"pid":%s,"sessionId":%q,"procStart":%q}`, pid, sid, start))
}

func (f *liveFixture) fd(pid, target string) {
	f.t.Helper()
	dir := filepath.Join(f.proc, pid, "fd")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "5")); err != nil {
		f.t.Fatal(err)
	}
}

func (f *liveFixture) mounts(points ...string) {
	f.t.Helper()
	var b strings.Builder
	for _, p := range points {
		// mountinfo writes a backslash and a space as octal escapes.
		p = strings.NewReplacer(`\`, `\134`, " ", `\040`).Replace(p)
		fmt.Fprintf(&b, "26 1 8:1 / %s rw - ext4 /dev/sda1 rw\n", p)
	}
	f.write(filepath.Join(f.proc, "self", "mountinfo"), b.String())
}

func (f *liveFixture) want(want Liveness) {
	f.t.Helper()
	if got := ProcLiveness(f.proc, f.sessions)(f.session); got != want {
		f.t.Fatalf("got %v, want %v", got, want)
	}
}

func TestProcLiveness_CommandLineNamesSession(t *testing.T) {
	for _, args := range [][]string{
		{"claude", "--session-id", testSID, "--print"},
		{"claude", "--session-id=" + testSID},
		{"claude", "--resume", testSID},
		{"claude", "--resume=" + testSID},
		{"claude", testSID},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			f := newLiveFixture(t)
			f.process("10", "claude", "S", args...)
			f.want(Alive)
		})
	}
}

func TestProcLiveness_RegisteredInteractiveSessionIsAlive(t *testing.T) {
	f := newLiveFixture(t)
	f.process("10", "claude", "S", "claude")
	f.register("10", testSID, "start10")
	f.want(Alive)
}

func TestProcLiveness_EndedInteractiveSessionIsDead(t *testing.T) {
	f := newLiveFixture(t)
	f.process("10", "claude", "S", "claude")
	f.register("10", sid2, "start10")
	f.process("11", "bash", "S", "bash")
	f.want(Dead)
}

func TestProcLiveness_NoClaudeProcessIsDead(t *testing.T) {
	f := newLiveFixture(t)
	f.process("11", "bash", "S", "bash")
	f.want(Dead)
}

func TestProcLiveness_StaleRegistrationDoesNotCount(t *testing.T) {
	// Pid 10 was the session, crashed, and is now an unrelated process.
	f := newLiveFixture(t)
	f.register("10", testSID, "start-before")
	f.process("10", "bash", "S", "bash")
	f.want(Dead)
	// When a claude has the pid, its own session is not known.
	g := newLiveFixture(t)
	g.register("10", sid2, "start-before")
	g.process("10", "claude", "S", "claude")
	g.want(Unknown)
}

func TestProcLiveness_ClaudeOfUnknownSessionIsUnknown(t *testing.T) {
	cases := []struct {
		name, comm string
		args       []string
	}{
		{"by comm", "claude.exe", []string{"/x/bin/tool"}},
		{"by binary", "worker", []string{"/x/bin/claude", "--continue"}},
		{"by package", "node", []string{"node", "/x/@anthropic-ai/claude-code/cli.js"}},
		{"resume without an id", "claude", []string{"claude", "--resume"}},
		{"fork of another session", "claude", []string{"claude", "--resume", sid2, "--fork-session"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newLiveFixture(t)
			f.process("10", tc.comm, "S", tc.args...)
			f.want(Unknown)
		})
	}
}

func TestProcLiveness_AliveWinsOverUnknown(t *testing.T) {
	f := newLiveFixture(t)
	f.process("10", "claude", "S", "claude")
	f.process("20", "claude", "S", "claude", "--session-id", testSID)
	f.want(Alive)
}

func TestProcLiveness_NoSessionProcessesStayOutOfIt(t *testing.T) {
	f := newLiveFixture(t)
	f.process("10", "claude", "S", "claude", "remote-control", "--name", "x")
	f.process("11", "claude", "Z", "")
	f.process("15", "claude", "S", "claude", "mcp", "serve")
	f.process("12", "claude", "S", "claude", "--session-id", sid2) // a run in a container: not registered here
	f.process("14", "claude", "S", "ugrep", "-G", "x")             // the search tool inside the claude binary
	f.process("13", "python3", "S", "/home/u/.claude/worktrees/x/bin/python3", "-m", "pytest")
	f.want(Dead)
}

func TestProcLiveness_LongerIDDoesNotMatch(t *testing.T) {
	f := newLiveFixture(t)
	f.process("10", "bash", "S", "bash", testSID+"2", "--x="+testSID+"2")
	f.want(Dead)
}

func TestProcLiveness_OpenFd(t *testing.T) {
	f := newLiveFixture(t)
	cases := map[string]struct {
		target string
		want   Liveness
	}{
		"in the scratchpad":     {filepath.Join(f.session.Dirs[0], "scratchpad", "f"), Alive},
		"in the project dir":    {filepath.Join(f.session.Dirs[1], "tasks"), Alive},
		"the directory itself":  {f.session.Dirs[1], Alive},
		"a deleted file":        {filepath.Join(f.session.Dirs[1], "tasks") + " (deleted)", Alive},
		"a sibling with prefix": {f.session.Dirs[1] + "-other/tasks", Dead},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			g := newLiveFixture(t)
			g.session = f.session
			g.process("10", "bash", "S", "bash")
			g.fd("10", tc.target)
			g.want(tc.want)
		})
	}
}

func TestProcLiveness_WorkingDirectoryInSession(t *testing.T) {
	f := newLiveFixture(t)
	f.process("10", "claude", "S", "claude", "--session-id", sid2)
	if err := os.Symlink(filepath.Join(f.session.Dirs[0], "scratchpad", "repo"), filepath.Join(f.proc, "10", "cwd")); err != nil {
		t.Fatal(err)
	}
	f.want(Alive)
}

func TestProcLiveness_MountInSession(t *testing.T) {
	f := newLiveFixture(t)
	f.mounts("/", filepath.Join(f.session.Dirs[0], "scratchpad", "mnt"))
	f.want(Alive)
}

func TestProcLiveness_MountinfoUnreadableIsUnknown(t *testing.T) {
	f := newLiveFixture(t)
	if err := os.RemoveAll(filepath.Join(f.proc, "self")); err != nil {
		t.Fatal(err)
	}
	f.want(Unknown)
}

// An unregistered claude started as sid2 may run testSID after a /clear when both have the same
// project; the session of another project is not affected, and a registration settles it.
func TestProcLiveness_UnregisteredClearInSameProject(t *testing.T) {
	f := newLiveFixture(t)
	f.process("10", "claude", "S", "claude", "--session-id", sid2)
	f.want(Dead)
	if err := os.Mkdir(filepath.Join(filepath.Dir(f.session.Dirs[1]), sid2), 0o700); err != nil {
		t.Fatal(err)
	}
	f.want(Unknown)
	f.register("10", sid2, "start10")
	f.want(Dead)
}

func TestProcLiveness_SymlinkedSessionDir(t *testing.T) {
	f := newLiveFixture(t)
	real, err := filepath.EvalSymlinks(f.session.Dirs[1])
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Dir(real), link); err != nil {
		t.Fatal(err)
	}
	f.session.Dirs = []string{filepath.Join(link, testSID)}
	f.process("10", "bash", "S", "bash")
	f.fd("10", filepath.Join(real, "tasks"))
	f.want(Alive)
}

func TestProcLiveness_ProcUnreadable(t *testing.T) {
	f := newLiveFixture(t)
	f.proc = filepath.Join(f.proc, "missing")
	f.want(Unknown)
}

func TestProcLiveness_MalformedStatIsUnknown(t *testing.T) {
	f := newLiveFixture(t)
	f.write(filepath.Join(f.proc, "10", "stat"), "10 (x) S\n")
	f.want(Unknown)
}

func TestProcLiveness_ProcessThatEndedDuringTheScan(t *testing.T) {
	f := newLiveFixture(t)
	if err := os.MkdirAll(filepath.Join(f.proc, "10"), 0o700); err != nil {
		t.Fatal(err)
	}
	f.want(Dead)
}

func TestProcLiveness_SeesASessionThatResumesLater(t *testing.T) {
	f := newLiveFixture(t)
	live := ProcLiveness(f.proc, f.sessions)
	if got := live(f.session); got != Dead {
		t.Fatalf("before the resume: %v, want Dead", got)
	}
	f.process("10", "claude", "S", "claude", "--resume", testSID)
	time.Sleep(snapshotAge + 50*time.Millisecond)
	if got := live(f.session); got != Alive {
		t.Fatalf("after the resume: %v, want Alive", got)
	}
}
