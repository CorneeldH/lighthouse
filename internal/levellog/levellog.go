// Package levellog is the logbook of the stand `log`: one JSON line per report a component would
// have made, in a file per shared repository, outside the tracked files. Hooks write it without
// reading lighthouse.toml.
package levellog

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

// Entry is one line of the logbook.
type Entry struct {
	Component string    `json:"component"`
	At        time.Time `json:"at"`
	Line      string    `json:"line"`
}

// Dir is $XDG_STATE_HOME/lighthouse/level-log, else %LOCALAPPDATA% on Windows, else
// $HOME/.local/state/lighthouse/level-log. A base that is not absolute is skipped; when none is
// absolute it is an error. It does not create the directory.
func Dir() (string, error) {
	var bases []string
	bases = append(bases, os.Getenv("XDG_STATE_HOME"))
	if runtime.GOOS == "windows" {
		bases = append(bases, os.Getenv("LOCALAPPDATA"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		bases = append(bases, filepath.Join(home, ".local", "state"))
	}
	for _, base := range bases {
		if filepath.IsAbs(base) {
			return filepath.Join(base, "lighthouse", "level-log"), nil
		}
	}
	return "", errors.New("no absolute state directory: set XDG_STATE_HOME")
}

// logPath is the logbook file of the repository root belongs to. The key is the first 16 hex
// characters of the sha256 of the absolute `git rev-parse --git-common-dir`, so a worktree and
// the main checkout share a file. A relative answer (`.git`) is made absolute against root.
// The read stays raw on purpose, not gitpath.Native: the filepath.Clean below already makes the
// path native, and the existing hash key must not be touched, or the logs that exist are orphaned.
func logPath(root string) (string, error) {
	out, err := exec.Command("git", "--no-optional-locks", "-C", root, "rev-parse", "--git-common-dir").Output()
	if err != nil {
		return "", fmt.Errorf("git common dir of %s: %w", root, err)
	}
	common := strings.TrimSpace(string(out))
	if common == "" {
		return "", fmt.Errorf("git common dir of %s: empty answer", root)
	}
	if !filepath.IsAbs(common) {
		abs, err := filepath.Abs(root)
		if err != nil {
			return "", err
		}
		common = filepath.Join(abs, common)
	}
	common = filepath.Clean(common)
	if resolved, err := filepath.EvalSymlinks(common); err == nil {
		common = resolved
	}
	sum := sha256.Sum256([]byte(common))
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, hex.EncodeToString(sum[:])[:16]+".jsonl"), nil
}

// maxLine caps the logged first line, so one long line never passes the scanner's limit in Count.
const maxLine = 500

// truncate cuts s to at most maxLine bytes, at a rune boundary.
func truncate(s string) string {
	if len(s) <= maxLine {
		return s
	}
	cut := maxLine
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// Append writes one line to the logbook of the repository at root: the component, the time and
// the first line of its message. Any failure is returned; the caller decides what it means.
func Append(root, component, firstLine string, at time.Time) error {
	path, err := logPath(root)
	if err != nil {
		return err
	}
	data, err := json.Marshal(Entry{Component: component, At: at, Line: truncate(firstLine)})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	// One write of one short line: O_APPEND keeps concurrent hooks from interleaving.
	if _, err := f.Write(append(data, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Count is how often each component logged at or after since. No logbook yet is an empty map.
// A line that does not parse is skipped: the logbook is only a measurement.
func Count(root string, since time.Time) (map[string]int, error) {
	counts := map[string]int{}
	path, err := logPath(root)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return counts, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.Component == "" || e.At.Before(since) {
			continue
		}
		counts[e.Component]++
	}
	return counts, sc.Err()
}

// Filter selects logbook lines. A zero field is open; Until is exclusive; Limit > 0 keeps only
// the newest Limit lines.
type Filter struct {
	Component    string
	Since, Until time.Time
	Limit        int
}

// Entries are the logbook lines that match f, in file (chronological) order, and total, how many
// matched before Limit cut them. No logbook yet is an empty, non-nil slice. A line that does not
// parse, or has no component, is skipped, as in Count.
func Entries(root string, f Filter) (entries []Entry, total int, err error) {
	entries = []Entry{}
	path, err := logPath(root)
	if err != nil {
		return nil, 0, err
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return entries, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = file.Close() }()
	sc := bufio.NewScanner(file)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.Component == "" {
			continue
		}
		if f.Component != "" && e.Component != f.Component ||
			e.At.Before(f.Since) || !f.Until.IsZero() && !e.At.Before(f.Until) {
			continue
		}
		entries = append(entries, e)
		total++
	}
	if err := sc.Err(); err != nil {
		return nil, 0, err
	}
	if f.Limit > 0 && len(entries) > f.Limit {
		entries = entries[len(entries)-f.Limit:]
	}
	return entries, total, nil
}

// ParseMoment reads an RFC3339 time, or a YYYY-MM-DD date as 00:00 UTC. With endOfDay a date
// becomes 00:00 UTC of the next day, so an exclusive Until covers the whole day. An empty string
// is the zero time.
func ParseMoment(s string, endOfDay bool) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("moment %q: want RFC3339 or YYYY-MM-DD", s)
	}
	if endOfDay {
		t = t.AddDate(0, 0, 1)
	}
	return t, nil
}
