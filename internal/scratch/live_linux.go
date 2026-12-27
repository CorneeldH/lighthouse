//go:build linux

package scratch

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ProcLiveness reads liveness from procRoot (normally /proc). A session is Alive when any
// readable process holds an open fd at or inside its session directory, or names the session id
// in its command line. It is Dead only when the id is a known controller run (a directory
// <stateDir>/runs/<id>) and no process matched; every other case, a whole unreadable procRoot
// and an interactive session included, is Unknown, so Clean keeps the directory. A single
// unreadable process (another user's) is skipped.
func ProcLiveness(procRoot, stateDir string) LiveFunc {
	return func(sessionDir string) Liveness {
		pids, err := procPIDs(procRoot)
		if err != nil {
			return Unknown
		}
		sid := filepath.Base(sessionDir)
		for _, pid := range pids {
			p := filepath.Join(procRoot, pid)
			if holdsFd(filepath.Join(p, "fd"), sessionDir) || namesSession(filepath.Join(p, "cmdline"), sid) {
				return Alive
			}
		}
		if isControllerRun(stateDir, sid) {
			return Dead
		}
		return Unknown
	}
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

// holdsFd reports whether an fd link in fdDir points at dir or inside it.
func holdsFd(fdDir, dir string) bool {
	entries, err := os.ReadDir(fdDir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		target, err := os.Readlink(filepath.Join(fdDir, e.Name()))
		if err == nil && (target == dir || strings.HasPrefix(target, dir+string(filepath.Separator))) {
			return true
		}
	}
	return false
}

// namesSession reports whether the NUL-separated command line carries sid as the value of
// --session-id or --resume, in the two-argument or the --flag=sid form.
func namesSession(cmdlinePath, sid string) bool {
	raw, err := os.ReadFile(cmdlinePath)
	if err != nil {
		return false
	}
	prev := ""
	for _, arg := range strings.Split(string(raw), "\x00") {
		if isSessionFlagValue(prev, arg, sid) {
			return true
		}
		prev = arg
	}
	return false
}

func isSessionFlagValue(prev, arg, sid string) bool {
	if prev == "--session-id" || prev == "--resume" {
		return arg == sid
	}
	return arg == "--session-id="+sid || arg == "--resume="+sid
}

// isControllerRun reports whether sid is a run the controller knows: <stateDir>/runs/<sid>.
func isControllerRun(stateDir, sid string) bool {
	if sid == "" || sid == "." || sid == ".." || strings.ContainsRune(sid, filepath.Separator) {
		return false
	}
	fi, err := os.Lstat(filepath.Join(stateDir, "runs", sid))
	return err == nil && fi.IsDir()
}
