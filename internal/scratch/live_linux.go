//go:build linux

package scratch

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// snapshotAge is how long ProcLiveness answers from one reading of /proc. A clean can ask for
// thousands of sessions, and a reading takes tens of milliseconds.
const snapshotAge = time.Second

// ProcLiveness reads liveness from procRoot (normally /proc) and from sessionsDir, where Claude
// Code keeps <pid>.json with the session id of every running session of the user, interactive or
// not (normally ~/.claude/sessions).
//
// A session is Alive when a process is registered with its id or names it on the command line, or
// when one of its directories is in use: a process has an open fd or its working directory there,
// or something is mounted there (a removal would go through the mount). It is Dead when none
// holds and every running Claude Code process is known to run another session. One Claude Code
// process whose session cannot be told makes every session that is not Alive Unknown, as does an
// unreadable procRoot, so Clean keeps the directories. The answer is at most snapshotAge old, so
// a session that resumed during a long clean is seen.
func ProcLiveness(procRoot, sessionsDir string) LiveFunc {
	var snap snapshot
	var taken time.Time
	return func(s Session) Liveness {
		if taken.IsZero() || time.Since(taken) > snapshotAge {
			taken = time.Now()
			snap = takeSnapshot(procRoot, sessionsDir)
		}
		return snap.liveness(s)
	}
}

// snapshot is what one reading of /proc says about the running sessions.
type snapshot struct {
	ids       map[string]bool // every session id that a process runs
	unsure    []string        // the ids that only a command line gives: a /clear may have changed them
	processes []process
	inUse     []string // open fds and working directories of all processes, and the mount points
	undecided bool     // a Claude Code process runs a session that cannot be told, or /proc is unreadable
}

func takeSnapshot(procRoot, sessionsDir string) snapshot {
	s := snapshot{ids: map[string]bool{}}
	pids, err := procPIDs(procRoot)
	mounts, mountErr := mountPoints(filepath.Join(procRoot, "self", "mountinfo"))
	if err != nil || mountErr != nil {
		s.undecided = true
		return s
	}
	s.inUse = mounts
	for _, pid := range pids {
		p, ok := readProcess(procRoot, pid)
		if !ok {
			continue
		}
		s.processes = append(s.processes, p)
		s.inUse = append(s.inUse, openPaths(filepath.Join(procRoot, pid))...)
		id, registered := p.sessionID(sessionsDir)
		switch {
		case id != "":
			s.ids[id] = true
			if !registered {
				s.unsure = append(s.unsure, id)
			}
		case p.runsSession():
			s.undecided = true
		}
	}
	return s
}

func (s snapshot) liveness(session Session) Liveness {
	if s.ids[session.ID] || slices.ContainsFunc(s.processes, func(p process) bool { return p.names(session.ID) }) {
		return Alive
	}
	var dirs []string
	for _, d := range session.Dirs {
		dirs = append(dirs, dirForms(d)...)
	}
	if slices.ContainsFunc(s.inUse, func(target string) bool { return insideAny(target, dirs) }) {
		return Alive
	}
	if s.undecided || s.maybeCleared(session) {
		return Unknown
	}
	return Dead
}

// maybeCleared reports whether session may be what an unregistered process (one in a container)
// runs after a /clear: the new session keeps the project, so it lies next to the one that the
// command line names.
func (s snapshot) maybeCleared(session Session) bool {
	for _, dir := range session.Dirs {
		for _, id := range s.unsure {
			if _, err := os.Lstat(filepath.Join(filepath.Dir(dir), id)); err == nil {
				return true
			}
		}
	}
	return false
}

// procPIDs lists the numeric entries of procRoot.
func procPIDs(procRoot string) ([]string, error) {
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return nil, err
	}
	var pids []string
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err == nil {
			pids = append(pids, e.Name())
		}
	}
	return pids, nil
}

// process is what one /proc/<pid> tells to every user.
type process struct {
	pid, comm, start string
	args             []string
	unreadable       bool // it runs, but its files cannot be read or parsed
}

// readProcess reads one process; false when it is gone or a zombie.
func readProcess(procRoot, pid string) (process, bool) {
	p := process{pid: pid}
	stat, err := os.ReadFile(filepath.Join(procRoot, pid, "stat"))
	if gone(err) {
		return p, false
	}
	// pid (comm) state ppid ... starttime: comm may hold spaces and parentheses.
	open, end := strings.IndexByte(string(stat), '('), strings.LastIndexByte(string(stat), ')')
	if err != nil || open < 0 || end < open {
		p.unreadable = true
		return p, true
	}
	p.comm = string(stat[open+1 : end])
	fields := strings.Fields(string(stat[end+1:]))
	if len(fields) < 20 {
		p.unreadable = true
		return p, true
	}
	if fields[0] == "Z" || fields[0] == "X" {
		return p, false
	}
	p.start = fields[19]
	raw, err := os.ReadFile(filepath.Join(procRoot, pid, "cmdline"))
	if gone(err) {
		return p, false
	}
	p.args = strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
	return p, true
}

// gone reports whether err says that the process ended.
func gone(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH)
}

// sessionID is the session p runs, "" when it cannot be told, and whether p is registered. The
// registration of Claude Code goes first: it follows a /clear, which the command line does not.
func (p process) sessionID(sessionsDir string) (id string, registered bool) {
	raw, err := os.ReadFile(filepath.Join(sessionsDir, p.pid+".json"))
	var reg struct {
		SessionID string `json:"sessionId"`
		ProcStart string `json:"procStart"`
	}
	// The start time tells a registration left by a crash from one of the process that has its pid now.
	if err == nil && json.Unmarshal(raw, &reg) == nil && reg.ProcStart == p.start && p.start != "" {
		return reg.SessionID, true
	}
	// A fork gets a new id that is not on the command line.
	if slices.Contains(p.args, "--fork-session") {
		return "", false
	}
	return sessionArg(p.args), false
}

// sessionArg is the session id that args gives with --session-id or --resume, or "".
func sessionArg(args []string) string {
	for i, arg := range args {
		flag, value, inline := strings.Cut(arg, "=")
		if flag != "--session-id" && flag != "--resume" && flag != "-r" {
			continue
		}
		if !inline && i+1 < len(args) {
			value = args[i+1]
		}
		if sessionIDPattern.MatchString(value) {
			return value
		}
	}
	return ""
}

// names reports whether an argument of p is id or has the form --flag=id. Equality is exact, so
// a longer id never matches.
func (p process) names(id string) bool {
	return slices.ContainsFunc(p.args, func(arg string) bool {
		return arg == id || (strings.HasPrefix(arg, "--") && strings.HasSuffix(arg, "="+id))
	})
}

// bundledTools are the search tools inside the claude binary. It runs itself under their name.
var bundledTools = []string{"ugrep", "bfs", "rg"}

// runsSession reports whether p may be a Claude Code session: a claude binary, or node with the
// package of Claude Code. A search tool of the binary is none, and neither is an MCP or
// remote-control server: each session the latter starts is a process of its own. A process that
// cannot be read may be one.
func (p process) runsSession() bool {
	if p.unreadable {
		return true
	}
	name := filepath.Base(p.args[0])
	if slices.Contains(bundledTools, name) || (len(p.args) > 1 && (p.args[1] == "remote-control" || p.args[1] == "mcp")) {
		return false
	}
	return strings.HasPrefix(p.comm, "claude") || strings.HasPrefix(name, "claude") ||
		(len(p.args) > 1 && strings.Contains(p.args[1], "/claude-code/"))
}

// openPaths returns the working directory of the process at procDir and the absolute paths that
// its fds point at; none when another user's process hides them.
func openPaths(procDir string) []string {
	links := []string{filepath.Join(procDir, "cwd")}
	fdDir := filepath.Join(procDir, "fd")
	if entries, err := os.ReadDir(fdDir); err == nil {
		for _, e := range entries {
			links = append(links, filepath.Join(fdDir, e.Name()))
		}
	}
	var out []string
	for _, link := range links {
		if target, err := os.Readlink(link); err == nil && filepath.IsAbs(target) {
			out = append(out, target)
		}
	}
	return out
}

// mountPoints returns every mount point in a mountinfo file.
func mountPoints(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for line := range strings.Lines(string(raw)) {
		mp, _, err := parseMountLine(line)
		if err != nil {
			return nil, err
		}
		out = append(out, mp)
	}
	return out, nil
}

// insideAny reports whether target equals or lies inside one of dirs.
func insideAny(target string, dirs []string) bool {
	for _, d := range dirs {
		if target == d || strings.HasPrefix(target, d+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// dirForms returns dir as given and, when it differs, with symlinks resolved: the kernel resolves
// them in fd targets.
func dirForms(dir string) []string {
	forms := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		forms = append(forms, real)
	}
	return forms
}
