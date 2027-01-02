package levellog

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Outcome is how one gate run ended.
type Outcome string

// The outcomes of a gate run.
const (
	OutcomePassed  Outcome = "passed"
	OutcomeNotice  Outcome = "notice"
	OutcomeBlocked Outcome = "blocked"
	OutcomeCNC     Outcome = "cnc"
)

// RunEntry is one line of the run logbook: one run of a gate. It holds no command, path or
// session text.
type RunEntry struct {
	Gate       string    `json:"gate"`
	At         time.Time `json:"at"`
	DurationUS int64     `json:"duration_us"`
	Outcome    Outcome   `json:"outcome"`
	ID         string    `json:"id"`
}

// RunsFileName is the run logbook file inside the run directory of a controller run.
const RunsFileName = "gate-runs.jsonl"

// RunsPath is the run logbook file of the repository root belongs to: next to the logbook of
// logPath, with the same key. It asks git, so a caller with many lines resolves it once.
func RunsPath(root string) (string, error) {
	path, err := logPath(root)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(path, ".jsonl") + ".runs.jsonl", nil
}

// AppendRun writes one line to the run logbook of the repository at root. Any failure is
// returned; the caller decides what it means.
func AppendRun(root string, e RunEntry) error {
	path, err := RunsPath(root)
	if err != nil {
		return err
	}
	return AppendRunFile(path, e)
}

// maxRunLog bounds a run logbook that nothing folds, on a machine without a tick or collect.
const maxRunLog = 16 << 20

// AppendRunFile writes one run line to the file at path, creating its directory (0o700) and the
// file. An empty ID is filled with 16 random hex characters. Any failure is returned; a file of
// maxRunLog bytes or more is one, and gets no line.
func AppendRunFile(path string, e RunEntry) error {
	if info, err := os.Stat(path); err == nil && info.Size() >= maxRunLog {
		return fmt.Errorf("%s: full (%d bytes), no run recorded until it is folded", path, info.Size())
	}
	if e.ID == "" {
		var id [8]byte
		if _, err := rand.Read(id[:]); err != nil {
			return err
		}
		e.ID = hex.EncodeToString(id[:])
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return appendLine(path, data)
}

// The limits of a run line: a container writes the one of a controller run, and a line past them
// would make the store refuse or overflow. The id is 16 characters when this package fills it.
const (
	maxRunID       = 64
	maxRunDuration = 24 * time.Hour
)

// parseRunEntry reads one run line; ok is false for a line that does not parse or that the store
// could not take: no gate or time, an unknown outcome, or a value past its limit.
func parseRunEntry(line []byte) (RunEntry, bool) {
	var e RunEntry
	if json.Unmarshal(line, &e) != nil || e.At.IsZero() || len(e.ID) > maxRunID {
		return RunEntry{}, false
	}
	if e.Gate == "" || len(e.Gate) > maxComponent || !e.Outcome.known() {
		return RunEntry{}, false
	}
	if e.DurationUS < 0 || e.DurationUS > maxRunDuration.Microseconds() {
		return RunEntry{}, false
	}
	return e, true
}

// known reports whether o is one of the outcomes above.
func (o Outcome) known() bool {
	switch o {
	case OutcomePassed, OutcomeNotice, OutcomeBlocked, OutcomeCNC:
		return true
	}
	return false
}
