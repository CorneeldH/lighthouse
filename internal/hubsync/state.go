package hubsync

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/CorneeldH/lighthouse/internal/flock"
)

const (
	dirMode        = 0o700
	fileMode       = 0o600
	quarantineFile = "quarantine.json"
	refusedFile    = "refused.json"
	lockFile       = "send.lock"
)

// State is what a work machine remembers between sends: cursors, quarantined items, the send
// lock and the hub's last refusal, all as small files under Dir.
type State struct {
	Dir string
	// DBKey keys the rows cursor to one database, so `hub send --db` never shares a cursor with
	// another DB. Empty means the default database. Like every file key it is a hex string
	// without path separators: it goes into a file name unchanged.
	DBKey string
}

// Quarantined is an item the hub rejected, kept whole so it can be sent again without exporting
// again, with the hub version that rejected it.
type Quarantined struct {
	Item       Item
	HubVersion string
	Reason     string
}

// Refusal is the hub's last refusal of the whole request (a status other than 2xx).
type Refusal struct {
	Status int
	Detail string
	At     time.Time
}

func (s State) rowsCursorFile() string {
	if s.DBKey == "" {
		return "rows.cursor"
	}
	return "rows-" + s.DBKey + ".cursor"
}

// RowsCursor is the last exported row sequence; missing or unreadable is 0.
func (s State) RowsCursor() (int64, error) { return s.readCursor(s.rowsCursorFile()) }

// SetRowsCursor stores the rows cursor atomically.
func (s State) SetRowsCursor(seq int64) error { return s.writeJSON(s.rowsCursorFile(), seq) }

// LogCursor is the offset (fileKey: hex, no path separators) up to which the log file with this key was sent; missing or corrupt is 0.
func (s State) LogCursor(fileKey string) (int64, error) {
	return s.readCursor("log-" + fileKey + ".cursor")
}

// SetLogCursor stores the offset of a log file atomically.
func (s State) SetLogCursor(fileKey string, off int64) error {
	return s.writeJSON("log-"+fileKey+".cursor", off)
}

func (s State) readCursor(name string) (int64, error) {
	var v int64
	if _, err := s.readJSON(name, &v); err != nil {
		return 0, err
	}
	return v, nil
}

// Quarantine lists the quarantined items.
func (s State) Quarantine() ([]Quarantined, error) {
	var list []Quarantined
	_, err := s.readJSON(quarantineFile, &list)
	return list, err
}

// AddQuarantine appends an item to the quarantine. It reads, changes and writes the file, so the
// caller holds the send lock (TryLock). A corrupt file is first moved to quarantine.json.corrupt.
func (s State) AddQuarantine(q Quarantined) error {
	list, err := s.quarantineForUpdate()
	if err != nil {
		return err
	}
	return s.writeJSON(quarantineFile, append(list, q))
}

// ReleaseOn returns the entries recorded under another hub version than hubVersion. They stay
// in the file until Remove takes them out after a 2xx.
func (s State) ReleaseOn(hubVersion string) ([]Quarantined, error) {
	list, err := s.Quarantine()
	if err != nil {
		return nil, err
	}
	var released []Quarantined
	for _, q := range list {
		if q.HubVersion != hubVersion {
			released = append(released, q)
		}
	}
	return released, nil
}

// Remove takes the given entries out of the quarantine. It matches entries by their JSON bytes, so
// pass them as ReleaseOn or Quarantine returned them. Like AddQuarantine it needs the send lock
// and sets a corrupt file aside first.
func (s State) Remove(items []Quarantined) error {
	list, err := s.quarantineForUpdate()
	if err != nil {
		return err
	}
	gone := make([][]byte, 0, len(items))
	for _, q := range items {
		gone = append(gone, mustMarshal(q))
	}
	kept := make([]Quarantined, 0, len(list))
	for _, q := range list {
		if !containsBytes(gone, mustMarshal(q)) {
			kept = append(kept, q)
		}
	}
	return s.writeJSON(quarantineFile, kept)
}

// quarantineForUpdate reads the quarantine before a rewrite. A file that exists but does not
// decode is renamed to quarantine.json.corrupt, so the rewrite does not drop its data silently.
func (s State) quarantineForUpdate() ([]Quarantined, error) {
	var list []Quarantined
	found, err := s.readJSON(quarantineFile, &list)
	if err != nil || found {
		return list, err
	}
	path := filepath.Join(s.Dir, quarantineFile)
	if _, statErr := os.Stat(path); statErr != nil {
		return nil, nil
	}
	if err := os.Rename(path, path+".corrupt"); err != nil {
		return nil, fmt.Errorf("set corrupt quarantine aside: %w", err)
	}
	return nil, nil
}

func mustMarshal(q Quarantined) []byte {
	b, _ := json.Marshal(q) // plain data: Marshal cannot fail
	return b
}

func containsBytes(list [][]byte, b []byte) bool {
	for _, x := range list {
		if bytes.Equal(x, b) {
			return true
		}
	}
	return false
}

// TryLock takes the send lock. A lock held elsewhere gives ok=false with no error.
func (s State) TryLock() (unlock func(), ok bool, err error) {
	if err := os.MkdirAll(s.Dir, dirMode); err != nil {
		return nil, false, fmt.Errorf("create state dir: %w", err)
	}
	f, err := flock.TryLock(filepath.Join(s.Dir, lockFile))
	if errors.Is(err, flock.ErrHeld) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return func() { _ = f.Close() }, true, nil
}

// SetRefusal records the hub's refusal.
func (s State) SetRefusal(r Refusal) error { return s.writeJSON(refusedFile, r) }

// ClearRefusal forgets the refusal; none recorded is fine.
func (s State) ClearRefusal() error {
	err := os.Remove(filepath.Join(s.Dir, refusedFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("clear refusal: %w", err)
	}
	return nil
}

// Refused reports the recorded refusal, if any.
func (s State) Refused() (Refusal, bool, error) {
	var r Refusal
	found, err := s.readJSON(refusedFile, &r)
	return r, found, err
}

// readJSON decodes a state file into v. A missing or corrupt file is not an error: found=false.
func (s State) readJSON(name string, v any) (found bool, err error) {
	data, err := os.ReadFile(filepath.Join(s.Dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", name, err)
	}
	if json.Unmarshal(data, v) != nil {
		return false, nil
	}
	return true, nil
}

// writeJSON stores v atomically: a temp file in Dir, then a rename.
func (s State) writeJSON(name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	if err := os.MkdirAll(s.Dir, dirMode); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	tmp, err := os.CreateTemp(s.Dir, name+".*.tmp")
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(tmp.Name(), fileMode)); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("write %s: %w", name, err)
	}
	if err := os.Rename(tmp.Name(), filepath.Join(s.Dir, name)); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("replace %s: %w", name, err)
	}
	return nil
}
