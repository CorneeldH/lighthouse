package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/CorneeldH/lighthouse/internal/automemory"
	"github.com/CorneeldH/lighthouse/internal/scratch"
)

// scratchMaxAge is how long a dead session directory is kept before the tick removes it.
const scratchMaxAge = 3 * 24 * time.Hour

// scratchTmpdirVar is the variable that moves the scratchpads of Claude Code.
const scratchTmpdirVar = "CLAUDE_CODE_TMPDIR"

// mountInfo is MountInfo, or /proc/self/mountinfo.
func (e tickEnv) mountInfo() string {
	if e.MountInfo != "" {
		return e.MountInfo
	}
	return "/proc/self/mountinfo"
}

// procRoot is ProcRoot, or /proc.
func (e tickEnv) procRoot() string {
	if e.ProcRoot != "" {
		return e.ProcRoot
	}
	return "/proc"
}

// scratchHousekeeping warns about tmpfs scratchpads and removes old ones. Neither can fail a tick.
func scratchHousekeeping(env tickEnv, errOut io.Writer) {
	warnScratchTmpfs(env, errOut)
	cleanScratch(env, errOut)
}

// claudeTmpdir is where Claude Code puts its scratchpads root: CLAUDE_CODE_TMPDIR from the env
// table of settings.json in the Claude Code configuration directory (read only; a missing or invalid file counts as unset), else
// from the process environment, else /tmp.
func claudeTmpdir(getenv func(string) string) string {
	if home := getenv("HOME"); home != "" {
		data, err := os.ReadFile(filepath.Join(automemory.ConfigDir(getenv, home), "settings.json"))
		var settings struct {
			Env map[string]string `json:"env"`
		}
		if err == nil && json.Unmarshal(data, &settings) == nil && settings.Env[scratchTmpdirVar] != "" {
			return settings.Env[scratchTmpdirVar]
		}
	}
	if v := getenv(scratchTmpdirVar); v != "" {
		return v
	}
	return "/tmp"
}

// warnScratchTmpfs says on errOut that the scratchpads of Claude Code are on tmpfs, with the
// variable to set and where they are now. It stays quiet on disk and when it cannot tell; the
// tick environment never has the variable itself, so the settings file is read first.
func warnScratchTmpfs(env tickEnv, errOut io.Writer) {
	recommended, err := scratch.Dir(env.Getenv)
	if err != nil {
		return
	}
	root := claudeTmpdir(env.Getenv)
	f, err := os.Open(env.mountInfo())
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	if on, err := scratch.OnTmpfs(root, f); err != nil || !on {
		return
	}
	_, _ = fmt.Fprintf(errOut, "lighthouse: scratchpads of Claude Code are on tmpfs (%s): set %s to %s; they are now in %s\n",
		root, scratchTmpdirVar, recommended, filepath.Join(root, fmt.Sprintf("claude-%d", os.Getuid())))
}

// cleanScratch removes the directories of ended sessions, interactive ones and controller runs
// alike, that did not change for scratchMaxAge. A run on another node is not cleaned by this
// tick. A failure is one line on errOut, and so is a kept session of which it cannot tell whether
// it runs: when that lasts, nothing is cleaned. Otherwise it is quiet.
func cleanScratch(env tickEnv, errOut io.Writer) {
	root, err := scratch.Dir(env.Getenv)
	if err != nil {
		return
	}
	configDir := automemory.ConfigDir(env.Getenv, env.Getenv("HOME"))
	live := scratch.ProcLiveness(env.procRoot(), filepath.Join(configDir, "sessions"))
	unknown := 0
	counted := func(s scratch.Session) scratch.Liveness {
		l := live(s)
		if l == scratch.Unknown {
			unknown++
		}
		return l
	}
	if _, err := scratch.Clean(root, scratchMaxAge, env.now(), scratch.TranscriptIDs(configDir), counted); err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: scratch: %s\n", oneLine(err))
	}
	if unknown > 0 {
		_, _ = fmt.Fprintf(errOut, "lighthouse: scratch: kept %d old session(s): cannot tell whether they still run\n", unknown)
	}
}
