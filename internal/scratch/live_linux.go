//go:build linux

package scratch

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ProcLiveness reads liveness from procRoot (normally /proc). Only a known controller run (a directory
// <stateDir>/runs/<id>) is judged, and without a /proc scan for any other id: Unknown. A session is Alive when any
// readable process holds an open fd at or inside its session directory, or names the session id
// as an argument of its command line. It is Dead only when the id is a known controller run (a directory
// <stateDir>/runs/<id>) and no process matched; every other case, a whole unreadable procRoot
// and an interactive session included, is Unknown, so Clean keeps the directory. A single
// unreadable process (another user's) is skipped.
func ProcLiveness(procRoot, stateDir string) LiveFunc {
	return func(sessionDir string) Liveness {
		sid := filepath.Base(sessionDir)
		// Only a known controller run can be Dead, so anything else is Unknown without a /proc scan.
		if !isControllerRun(stateDir, sid) {
			return Unknown
		}
		pids, err := procPIDs(procRoot)
		if err != nil {
			return Unknown
		}
		dirs := dirForms(sessionDir)
		for _, pid := range pids {
			p := filepath.Join(procRoot, pid)
			if holdsFd(filepath.Join(p, "fd"), dirs) || namesSession(filepath.Join(p, "cmdline"), sid) {
				return Alive
			}
		}
		return Dead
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

// holdsFd reports whether an fd link in fdDir points at dir or inside it. The kernel resolves
// symlinks in fd targets, so the resolved form of dir counts too.
func holdsFd(fdDir string, dirs []string) bool {
	entries, err := os.ReadDir(fdDir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		target, err := os.Readlink(filepath.Join(fdDir, e.Name()))
		if err == nil && insideAny(target, dirs) {
			return true
		}
	}
	return false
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

// dirForms returns dir as given and, when it differs, with symlinks resolved.
func dirForms(dir string) []string {
	forms := []string{dir}
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		forms = append(forms, real)
	}
	return forms
}

// namesSession reports whether a NUL-separated argument of the command line is sid, or has
// the form --flag=sid. Equality is exact, so a longer id never matches.
func namesSession(cmdlinePath, sid string) bool {
	raw, err := os.ReadFile(cmdlinePath)
	if err != nil {
		return false
	}
	for _, arg := range strings.Split(string(raw), "\x00") {
		if arg == sid || (strings.HasPrefix(arg, "--") && strings.HasSuffix(arg, "="+sid)) {
			return true
		}
	}
	return false
}

// isControllerRun reports whether sid is a run the controller knows: <stateDir>/runs/<sid>.
func isControllerRun(stateDir, sid string) bool {
	if sid == "" || sid == "." || sid == ".." || strings.ContainsRune(sid, filepath.Separator) {
		return false
	}
	fi, err := os.Lstat(filepath.Join(stateDir, "runs", sid))
	return err == nil && fi.IsDir()
}
