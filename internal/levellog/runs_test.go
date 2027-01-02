package levellog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

const testGate = "g"

// runID is the id of a decoded run line, or "" when it has none.
func runID(line map[string]any) string {
	id, _ := line["id"].(string)
	return id
}

// readRunLines returns the lines of the file at path, decoded without a struct so that extra keys
// stay visible.
func readRunLines(t *testing.T, path string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var lines []map[string]any
	for _, raw := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		var line map[string]any
		if err := json.Unmarshal([]byte(raw), &line); err != nil {
			t.Fatalf("line %q: %v", raw, err)
		}
		lines = append(lines, line)
	}
	return lines
}

// Fails when a field is renamed, dropped or added to the line, or when the run directory of a
// controller run is not created.
func TestAppendRunFileWritesOneLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run", RunsFileName)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	err := AppendRunFile(path, RunEntry{Gate: "main-commit-gate", At: at, DurationUS: 12, Outcome: OutcomeBlocked, ID: "0123456789abcdef"})
	if err != nil {
		t.Fatal(err)
	}
	lines := readRunLines(t, path)
	if len(lines) != 1 || len(lines[0]) != 5 {
		t.Fatalf("lines = %v, want one line with five keys", lines)
	}
	want := map[string]any{"gate": "main-commit-gate", "at": "2026-01-02T03:04:05Z",
		"duration_us": float64(12), "outcome": "blocked", "id": "0123456789abcdef"}
	for key, value := range want {
		if lines[0][key] != value {
			t.Errorf("%s = %v, want %v", key, lines[0][key], value)
		}
	}
}

// Fails when an entry without ID is written without one, or when the ID is constant.
func TestAppendRunFileFillsDistinctRunIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), RunsFileName)
	for range 2 {
		if err := AppendRunFile(path, RunEntry{Gate: testGate, Outcome: OutcomePassed}); err != nil {
			t.Fatal(err)
		}
	}
	lines := readRunLines(t, path)
	if len(lines) != 2 {
		t.Fatalf("lines = %v, want 2", lines)
	}
	hex16 := regexp.MustCompile(`^[0-9a-f]{16}$`)
	first, second := runID(lines[0]), runID(lines[1])
	if !hex16.MatchString(first) || !hex16.MatchString(second) || first == second {
		t.Errorf("ids = %q, %q, want two distinct 16-character hex ids", first, second)
	}
}

// Fails when a line is written in more than one Write, or without O_APPEND.
func TestAppendRunFileConcurrentLinesStayWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), RunsFileName)
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := AppendRunFile(path, RunEntry{Gate: testGate, Outcome: OutcomePassed}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if lines := readRunLines(t, path); len(lines) != 32 {
		t.Errorf("got %d lines, want 32", len(lines))
	}
}

// Fails when run lines land in the catch logbook, which Count would then report, or when a
// worktree gets a run logbook of its own.
func TestAppendRunUsesSeparateFileFromCatchLog(t *testing.T) {
	main, linked := repoWithWorktree(t)
	for _, root := range []string{main, linked} {
		if err := AppendRun(root, RunEntry{Gate: testGate, Outcome: OutcomeNotice}); err != nil {
			t.Fatal(err)
		}
	}
	counts, err := Count(main, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(counts) != 0 {
		t.Errorf("Count = %v, want empty", counts)
	}
	key, err := FileKey(main)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	lines := readRunLines(t, filepath.Join(dir, key+".runs.jsonl"))
	if len(lines) != 2 || runID(lines[0]) == "" {
		t.Errorf("lines = %v, want 2 lines with an id", lines)
	}
}

// Fails when the run logbook grows without a bound where nothing folds it, or when it is closed
// before the bound.
func TestAppendRunFileStopsAtSixteenMegabytes(t *testing.T) {
	const bound = 16 * 1024 * 1024
	for _, tc := range []struct {
		name string
		size int64
		full bool
	}{{"one byte below", bound - 1, false}, {"at the bound", bound, true}, {"above", bound + 1, true}} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), RunsFileName)
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Truncate(path, tc.size); err != nil {
				t.Fatal(err)
			}
			err := AppendRunFile(path, RunEntry{Gate: testGate, Outcome: OutcomePassed})
			info, serr := os.Stat(path)
			if serr != nil {
				t.Fatal(serr)
			}
			if wrote := info.Size() != tc.size; (err != nil) != tc.full || wrote == tc.full {
				t.Errorf("err = %v, size %d to %d; want full = %v", err, tc.size, info.Size(), tc.full)
			}
		})
	}
}

// Fails when a write or repository error is swallowed.
func TestAppendRunErrorIsReturnedNotPanicked(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AppendRunFile(filepath.Join(file, RunsFileName), RunEntry{Gate: testGate}); err == nil {
		t.Error("AppendRunFile below a file: no error")
	}
	if err := AppendRun(t.TempDir(), RunEntry{Gate: testGate}); err == nil {
		t.Error("AppendRun outside a repository: no error")
	}
}
