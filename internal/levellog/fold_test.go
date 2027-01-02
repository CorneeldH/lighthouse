package levellog_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	foldRepo = "github.com/o/r"
	foldGate = "memory-gate"
)

// foldRig is a git repository with its run logbook below a fresh state directory, and a database.
type foldRig struct {
	t    *testing.T
	root string
	log  string // <key>.runs.jsonl
	db   *store.Store
}

func newFoldRig(t *testing.T) *foldRig {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	key, err := levellog.FileKey(root)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := levellog.Dir()
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &foldRig{t: t, root: root, log: filepath.Join(dir, key+".runs.jsonl"), db: db}
}

func passedRun() levellog.RunEntry {
	return levellog.RunEntry{Gate: foldGate, At: time.Now(), DurationUS: 2, Outcome: levellog.OutcomePassed}
}

// runs appends n passed runs to the run logbook of the repository.
func (r *foldRig) runs(n int) {
	r.t.Helper()
	for range n {
		if err := levellog.AppendRun(r.root, passedRun()); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *foldRig) fold() {
	r.t.Helper()
	if _, err := levellog.FoldRuns(context.Background(), r.root, foldRepo, r.db); err != nil {
		r.t.Fatal(err)
	}
}

func (r *foldRig) wantRuns(want int) {
	r.t.Helper()
	got, err := r.db.GateRunTotals(context.Background(), foldRepo, time.Time{})
	if err != nil {
		r.t.Fatal(err)
	}
	if got[foldGate].Runs != want {
		r.t.Errorf("runs = %d, want %d", got[foldGate].Runs, want)
	}
}

func (r *foldRig) read(path string) []byte {
	r.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		r.t.Fatal(err)
	}
	return data
}

func (r *foldRig) write(path string, data []byte) {
	r.t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *foldRig) wantGone(paths ...string) {
	r.t.Helper()
	for _, path := range paths {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			r.t.Errorf("%s still there (%v)", path, err)
		}
	}
}

// hookedStore runs before ahead of every RecordGateRuns; an error of it is the answer.
type hookedStore struct {
	*store.Store
	before func() error
}

func (h hookedStore) RecordGateRuns(ctx context.Context, repo string, es []levellog.RunEntry) error {
	if err := h.before(); err != nil {
		return err
	}
	return h.Store.RecordGateRuns(ctx, repo, es)
}

// Fails when a line is lost or stays in the file, or when a run past the retention stays single.
func TestFoldRunsMovesLinesIntoStore(t *testing.T) {
	r := newFoldRig(t)
	r.runs(2)
	old := passedRun()
	old.At = old.At.AddDate(0, 0, -levellog.RunRetentionDays-1)
	if err := levellog.AppendRun(r.root, old); err != nil {
		t.Fatal(err)
	}
	n, err := levellog.FoldRuns(context.Background(), r.root, foldRepo, r.db)
	if err != nil || n != 3 {
		t.Fatalf("FoldRuns = %d, %v; want 3, nil", n, err)
	}
	r.wantRuns(3)
	r.wantGone(r.log, r.log+".folding")
	var single int
	if err := r.db.DB.QueryRow(`SELECT count(*) FROM gate_runs`).Scan(&single); err != nil || single != 2 {
		t.Errorf("gate_runs holds %d rows (%v), want the 2 within the retention", single, err)
	}
}

// Fails when a failed write loses lines, or the next fold counts them twice or skips the new ones.
func TestFoldRunsNoDoubleCountOnRetryAfterFailure(t *testing.T) {
	r := newFoldRig(t)
	r.runs(3)
	full := errors.New("disk full")
	_, err := levellog.FoldRuns(context.Background(), r.root, foldRepo, hookedStore{r.db, func() error { return full }})
	if !errors.Is(err, full) {
		t.Fatalf("FoldRuns err = %v, want the error of the store", err)
	}
	r.wantRuns(0)
	r.runs(2)
	r.fold()
	r.wantRuns(5)
	r.wantGone(r.log, r.log+".folding")
}

// Fails when a line the store would refuse, or that is no run at all, holds the others back.
func TestFoldRunsSkipsCorruptLine(t *testing.T) {
	for name, bad := range map[string]string{
		"cut off":           `{"gate":"memory-gate","at":"2027-`,
		"unknown outcome":   `{"gate":"memory-gate","at":"2027-01-01T00:00:00Z","outcome":"odd","id":"x"}`,
		"no gate":           `{"at":"2027-01-01T00:00:00Z","outcome":"passed","id":"x"}`,
		"no time":           `{"gate":"memory-gate","outcome":"passed","id":"x"}`,
		"negative duration": `{"gate":"memory-gate","at":"2027-01-01T00:00:00Z","duration_us":-1,"outcome":"passed","id":"x"}`,
		"over a day":        `{"gate":"memory-gate","at":"2027-01-01T00:00:00Z","duration_us":86400000001,"outcome":"passed","id":"x"}`,
		"endless duration":  `{"gate":"memory-gate","at":"2027-01-01T00:00:00Z","duration_us":9223372036854775807,"outcome":"passed","id":"x"}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := newFoldRig(t)
			r.runs(1)
			r.write(r.log, append(r.read(r.log), []byte(bad+"\n")...))
			r.runs(1)
			r.fold()
			r.wantRuns(2)
			r.wantGone(r.log, r.log+".folding")
		})
	}
}

// Fails when a line written while the store works is removed with the folded file: through a
// handle from before the rename, or into the new logbook.
func TestFoldRunsKeepsLinesWrittenDuringFold(t *testing.T) {
	r := newFoldRig(t)
	r.runs(2)
	var once sync.Once
	db := hookedStore{r.db, func() error {
		once.Do(func() {
			r.runs(1)
			if err := levellog.AppendRunFile(r.log+".folding", passedRun()); err != nil {
				t.Error(err)
			}
		})
		return nil
	}}
	if _, err := levellog.FoldRuns(context.Background(), r.root, foldRepo, db); err != nil {
		t.Fatal(err)
	}
	r.wantRuns(3)
	r.fold()
	r.wantRuns(4)
}

// summaryCounter counts the calls of SummarizeGateRuns.
type summaryCounter struct {
	*store.Store
	calls *int
}

func (s summaryCounter) SummarizeGateRuns(ctx context.Context, repo string, before time.Time) error {
	*s.calls++
	return s.Store.SummarizeGateRuns(ctx, repo, before)
}

// Fails when two folds work on the same logbook at once: one would read a file the other removes.
// Fails too when the one that found the lock held summarizes: the holder may not have removed its
// file yet, and a summarized run that is handed over again counts twice.
func TestFoldRunsConcurrentCallsCountOnce(t *testing.T) {
	r := newFoldRig(t)
	r.runs(5)
	second := make(chan error, 1)
	summaries := 0
	db := hookedStore{r.db, func() error {
		go func() {
			n, err := levellog.FoldRuns(context.Background(), r.root, foldRepo, summaryCounter{r.db, &summaries})
			if n != 0 {
				t.Errorf("the second fold moved %d lines while the first held the lock", n)
			}
			second <- err
		}()
		return <-second
	}}
	if n, err := levellog.FoldRuns(context.Background(), r.root, foldRepo, db); err != nil || n != 5 {
		t.Fatalf("FoldRuns = %d, %v; want 5, nil", n, err)
	}
	if summaries != 0 {
		t.Errorf("the second fold summarized %d times while the first held the lock", summaries)
	}
	r.wantRuns(5)
}

// Fails when the lines of a fold that stopped between the commit and the removal count again.
func TestFoldRunsCrashAfterCommitDoesNotDoubleCount(t *testing.T) {
	r := newFoldRig(t)
	r.runs(3)
	lines := r.read(r.log)
	r.fold()
	r.write(r.log+".folding", lines)
	r.runs(1)
	r.fold()
	r.wantRuns(4)
	r.wantGone(r.log, r.log+".folding")
}

// Fails when lines without a repository key are dropped or stored, or the skip is silent; and when
// a repository without lines gets a message at all.
func TestFoldRunsEmptyRepoKeySkips(t *testing.T) {
	r := newFoldRig(t)
	if _, err := levellog.FoldRuns(context.Background(), r.root, "", r.db); err != nil {
		t.Errorf("nothing to fold: %v, want nil", err)
	}
	r.runs(1)
	lines := r.read(r.log)
	n, err := levellog.FoldRuns(context.Background(), r.root, "", r.db)
	if n != 0 || err == nil || !strings.Contains(err.Error(), "left in place") {
		t.Errorf("FoldRuns = %d, %v; want 0 and the reason", n, err)
	}
	if got := r.read(r.log); string(got) != string(lines) {
		t.Errorf("logbook = %q, want it untouched", got)
	}
}

// Fails when run lines of a controller run get no id, so that two of them fold into one row.
func TestAppendRunFileFillsIDOnControllerRunPath(t *testing.T) {
	r := newFoldRig(t)
	runDir := t.TempDir()
	same := passedRun()
	for range 2 {
		if err := levellog.AppendRunFile(filepath.Join(runDir, levellog.RunsFileName), same); err != nil {
			t.Fatal(err)
		}
	}
	r.handover(runDir, 2)
	r.fold()
	r.wantRuns(2)
}

func (r *foldRig) handover(runDir string, want int) {
	r.t.Helper()
	moved, err := levellog.HandoverRuns(runDir, func(e levellog.RunEntry) error { return levellog.AppendRun(r.root, e) })
	if err != nil || moved != want {
		r.t.Fatalf("HandoverRuns = %d, %v; want %d, nil", moved, err, want)
	}
}

// Fails when a run directory without a level-log.jsonl is not seen, when the handover of one
// logbook takes the other, or when a handed-over line loses its time or id.
func TestHandoverRunsMovesGateRunsOnlyRunDir(t *testing.T) {
	r := newFoldRig(t)
	runDir := t.TempDir()
	e := passedRun()
	e.ID = "0123456789abcdef"
	if err := levellog.AppendRunFile(filepath.Join(runDir, levellog.RunsFileName), e); err != nil {
		t.Fatal(err)
	}
	lines := r.read(filepath.Join(runDir, levellog.RunsFileName))
	if levellog.Pending(runDir) || !levellog.PendingRuns(runDir) {
		t.Errorf("Pending, PendingRuns = %v, %v; want false, true", levellog.Pending(runDir), levellog.PendingRuns(runDir))
	}
	r.handover(runDir, 1)
	if got := r.read(r.log); string(got) != string(lines) {
		t.Errorf("run logbook = %q, want %q", got, lines)
	}
	if left, _ := os.ReadDir(runDir); len(left) != 0 || levellog.PendingRuns(runDir) {
		t.Errorf("run dir holds %v, want nothing", left)
	}
}
