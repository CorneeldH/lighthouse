package levellog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/flock"
)

// RunRetentionDays is how long the store keeps a gate run as a row of its own; after that only the
// totals per gate and day stay.
const RunRetentionDays = 90

// foldingSuffix marks a run logbook that a fold claimed by renaming it.
const foldingSuffix = ".folding"

// recorder is the store FoldRuns writes to. RecordGateRuns must ignore a run whose ID it already
// has: a fold that stopped half-way hands the same lines over again.
type recorder interface {
	RecordGateRuns(ctx context.Context, repo string, es []RunEntry) error
	SummarizeGateRuns(ctx context.Context, repo string, before time.Time) error
}

// FoldRuns moves the run logbook of the repository at root into db under the key repo and then has
// db summarize the runs older than RunRetentionDays. The logbook is renamed first, so a hook that
// writes later starts a new one, and removed only after db committed; a renamed file an earlier
// fold left is finished first. A line that is no run is skipped. A lock per logbook keeps folds
// apart; a fold that finds it held leaves the work and the summary to the holder and returns 0, nil. With an empty
// repo the lines have no place to go: the logbook stays and the error says so. n counts the lines
// handed to db.
func FoldRuns(ctx context.Context, root, repo string, db recorder) (n int, err error) {
	path, err := RunsPath(root)
	if err != nil {
		return 0, err
	}
	waiting := nonEmpty(path) || nonEmpty(path+foldingSuffix)
	if repo == "" {
		if waiting {
			return 0, fmt.Errorf("%s: no usable origin to record gate runs under, left in place", path)
		}
		return 0, nil
	}
	if waiting {
		n, err = foldLocked(ctx, path, repo, db)
		if errors.Is(err, flock.ErrHeld) {
			return 0, nil
		}
		if err != nil {
			return n, err
		}
	}
	// Only after the folded file is gone: a line that is handed over again must still meet its row.
	return n, db.SummarizeGateRuns(ctx, repo, time.Now().AddDate(0, 0, -RunRetentionDays))
}

// nonEmpty reports whether there is something with a size at path.
func nonEmpty(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Size() > 0
}

// foldLocked folds what an earlier fold left and then the logbook at path, under its lock. A lock
// that is held is flock.ErrHeld.
func foldLocked(ctx context.Context, path, repo string, db recorder) (n int, err error) {
	lock, err := flock.TryLock(strings.TrimSuffix(path, ".jsonl") + ".lock")
	if err != nil {
		return 0, err
	}
	defer func() { _ = flock.Release(lock) }()
	folding := path + foldingSuffix
	if n, err = foldFile(ctx, folding, repo, db); err != nil {
		return n, err
	}
	if err := os.Rename(path, folding); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return n, nil
		}
		return n, err
	}
	fresh, err := foldFile(ctx, folding, repo, db)
	return n + fresh, err
}

// foldFile hands the lines of the renamed logbook at path to db and removes the file; no file is
// nothing to do. Like finishClaimed it reads again until no line is new, for a hook that opened the
// file before the rename; a write between the last read and the removal is lost (microseconds).
func foldFile(ctx context.Context, path, repo string, db recorder) (n int, err error) {
	for done := 0; ; {
		lines, err := readFileLines(path)
		if errors.Is(err, os.ErrNotExist) {
			return n, nil
		}
		if err != nil {
			return n, err
		}
		if done >= len(lines) {
			return n, os.Remove(path)
		}
		entries := runEntries(lines[done:])
		if err := db.RecordGateRuns(ctx, repo, entries); err != nil {
			return n, err
		}
		n += len(entries)
		done = len(lines)
	}
}

// runEntries are the runs in lines; a line that is none is skipped.
func runEntries(lines [][]byte) []RunEntry {
	var entries []RunEntry
	for _, line := range lines {
		if e, ok := parseRunEntry(line); ok {
			entries = append(entries, e)
		}
	}
	return entries
}
