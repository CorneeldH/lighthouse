package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/CorneeldH/lighthouse/internal/usage"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// syncCodexLimits copies the [codex_usage] review limits of host.toml to the state file of the
// state directory, where a run in a devcontainer (no readable host.toml) finds them through
// LIGHTHOUSE_STATE_DIR. A host.toml without the table removes the file. A host.toml that cannot
// be read leaves a marker the reader refuses, so the run falls back, and returns failed with one
// line on errOut. Only this tick writes the file: a run on another node does not see it.
func syncCodexLimits(env tickEnv, errOut io.Writer) (failed bool) {
	dir, err := env.stateDir()
	if err == nil {
		err = writeCodexLimits(env.HostToml, filepath.Join(dir, usage.CodexLimitsFile))
	}
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "lighthouse: codex limits: %s\n", oneLine(err))
	}
	return err != nil
}

func writeCodexLimits(hostToml, path string) error {
	limits, present, err := usage.LoadCodexLimits(hostToml)
	if err != nil {
		// The reader refuses an unknown key, so this is a marker, not a limit.
		first := errFirstLine(err.Error())
		return errors.Join(err, workplace.WriteFileAtomic(path, []byte("unreadable = "+strconv.Quote(first)+"\n")))
	}
	if !present {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return workplace.WriteFileAtomic(path, usage.RenderCodexLimits(limits))
}

// errFirstLine is s up to its first line break.
func errFirstLine(s string) string {
	for i, r := range s {
		if r == '\n' || r == '\r' {
			return s[:i]
		}
	}
	return s
}
