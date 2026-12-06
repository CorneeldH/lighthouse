package collect

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Observation is one look at the installed versions, made by the SessionStart hook.
type Observation struct {
	At                time.Time `json:"at"`
	LighthouseVersion string    `json:"lighthouse_version"`
	PackVersion       string    `json:"pack_version"`
}

func checkSessionID(sessionID string) error {
	if sessionID == "" || strings.ContainsAny(sessionID, `/\`) || sessionID == "." || sessionID == ".." {
		return fmt.Errorf("sidecar: session id %q is not a file name", sessionID)
	}
	return nil
}

// RunDir is <stateDir>/runs/<sessionID>, the directory of a controller run. It is the one part
// of the state dir a run can write to: the devcontainer mounts the rest read-only.
func RunDir(stateDir, sessionID string) string {
	return filepath.Join(stateDir, "runs", sessionID)
}

// sidecarPaths are the session sidecar (<stateDir>/<session>.observations.json) and the run
// sidecar (<RunDir>/observations.json).
func sidecarPaths(stateDir, sessionID string) (session, run string, err error) {
	if err := checkSessionID(sessionID); err != nil {
		return "", "", err
	}
	return filepath.Join(stateDir, sessionID+".observations.json"),
		filepath.Join(RunDir(stateDir, sessionID), "observations.json"), nil
}

func readObservations(path string) ([]Observation, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var obs []Observation
	if err := json.Unmarshal(data, &obs); err != nil {
		return nil, fmt.Errorf("sidecar %s: %w", path, err)
	}
	return obs, nil
}

// ReadSidecar returns the observations of a session from its session sidecar and its run
// sidecar together, sorted by time; missing files are nil, nil.
func ReadSidecar(stateDir, sessionID string) ([]Observation, error) {
	session, run, err := sidecarPaths(stateDir, sessionID)
	if err != nil {
		return nil, err
	}
	var obs []Observation
	for _, p := range []string{session, run} {
		o, err := readObservations(p)
		if err != nil {
			return nil, err
		}
		obs = append(obs, o...)
	}
	sort.SliceStable(obs, func(i, j int) bool { return obs[i].At.Before(obs[j].At) })
	return obs, nil
}

// AppendSidecar adds o to the end of the session sidecar. The file is replaced atomically
// (temp file in the same directory, then rename). Concurrent writers for one session are not
// expected: the hook fires once per session start.
func AppendSidecar(stateDir, sessionID string, o Observation) error {
	session, _, err := sidecarPaths(stateDir, sessionID)
	if err != nil {
		return err
	}
	return appendObservation(session, o)
}

// AppendRunSidecar is AppendSidecar for a controller run: it writes the run sidecar in RunDir.
func AppendRunSidecar(stateDir, sessionID string, o Observation) error {
	_, run, err := sidecarPaths(stateDir, sessionID)
	if err != nil {
		return err
	}
	return appendObservation(run, o)
}

func appendObservation(path string, o Observation) error {
	obs, err := readObservations(path)
	if err != nil {
		return err
	}
	data, err := json.Marshal(append(obs, o))
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

// PickObservation returns the first observation at or after w.From and before w.To (an open
// window has no end), or nil.
func PickObservation(obs []Observation, w RunWindow) *Observation {
	for i := range obs {
		o := &obs[i]
		if o.At.Before(w.From) {
			continue
		}
		if !w.To.IsZero() && !o.At.Before(w.To) {
			continue
		}
		return o
	}
	return nil
}

// StateDir is LIGHTHOUSE_STATE_DIR when set, else DispatchStateDir.
func StateDir(getenv func(string) string) (string, error) {
	if d := getenv("LIGHTHOUSE_STATE_DIR"); d != "" {
		return d, nil
	}
	return DispatchStateDir(getenv)
}

// DispatchStateDir is lighthouse/dispatch under XDG_STATE_HOME, or under $HOME/.local/state
// when XDG_STATE_HOME is not an absolute path. tick uses it without the override variable.
func DispatchStateDir(getenv func(string) string) (string, error) {
	base := getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(base) {
		home := getenv("HOME")
		if !filepath.IsAbs(home) {
			return "", errors.New("neither XDG_STATE_HOME nor HOME is an absolute path: no place for the run instructions")
		}
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "lighthouse", "dispatch"), nil
}
