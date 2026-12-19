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
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

// entry is one line of the logbook.
type entry struct {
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
	key, err := FileKey(root)
	if err != nil {
		return "", err
	}
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, key+".jsonl"), nil
}

// FileKey is the file name of the logbook of root without `.jsonl`: the 16-character hash that
// logPath uses, so a worktree and the main checkout share a key.
func FileKey(root string) (string, error) {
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
	return hex.EncodeToString(sum[:])[:16], nil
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
	data, err := json.Marshal(entry{Component: component, At: at, Line: truncate(firstLine)})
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
		var e entry
		if json.Unmarshal(sc.Bytes(), &e) != nil || e.Component == "" || e.At.Before(since) {
			continue
		}
		counts[e.Component]++
	}
	return counts, sc.Err()
}

// Line is one parsed logbook line with the byte offset of its start in the file.
type Line struct {
	Offset    int64
	Component string
	At        time.Time
	Text      string
}

// ReadFrom reads the full lines of the logbook from offset on. next is the offset after the last
// full line; a trailing part without a newline is left for the next call. A file smaller than
// offset is read from 0. A line that does not parse moves next but is not returned. No logbook
// yet is nil, 0, nil.
func ReadFrom(root string, offset int64) (lines []Line, next int64, err error) {
	path, err := logPath(root)
	if err != nil {
		return nil, 0, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = f.Close() }()
	start, err := startOffset(f, offset)
	if err != nil {
		return nil, 0, err
	}
	return readLines(bufio.NewReader(f), start)
}

// headLen is the number of hex characters of Head.
const headLen = 8

// Head names the generation of the logbook of root: the first headLen hex characters of the
// sha256 of its first full line, newline included. A logbook that is deleted or truncated and
// written again starts with another line (each carries its time), so it gets another head. No
// logbook, or no full line yet, is "".
func Head(root string) (string, error) {
	path, err := logPath(root)
	if err != nil {
		return "", err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	first, err := bufio.NewReader(f).ReadBytes('\n')
	if errors.Is(err, io.EOF) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(first)
	return hex.EncodeToString(sum[:])[:headLen], nil
}

// startOffset positions f at offset, or at 0 when the file is smaller than offset.
func startOffset(f *os.File, offset int64) (int64, error) {
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if offset < 0 || offset > info.Size() {
		offset = 0
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return 0, err
	}
	return offset, nil
}

// readLines reads full lines from r, whose first byte lies at start in the file.
func readLines(r *bufio.Reader, start int64) ([]Line, int64, error) {
	var lines []Line
	next := start
	for {
		raw, err := r.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			return lines, next, nil
		}
		if err != nil {
			return lines, next, err
		}
		var e entry
		if json.Unmarshal(raw, &e) == nil && e.Component != "" {
			lines = append(lines, Line{Offset: next, Component: e.Component, At: e.At, Text: e.Line})
		}
		next += int64(len(raw))
	}
}
