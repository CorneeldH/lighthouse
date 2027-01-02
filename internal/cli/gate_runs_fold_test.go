package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
)

const loggedGate = "memory-gate"

func loggedRun() levellog.RunEntry {
	return levellog.RunEntry{Gate: loggedGate, At: time.Now(), DurationMS: 3, Outcome: levellog.OutcomeBlocked}
}

// logRun appends one blocked run to the run logbook of the repository at root.
func logRun(t *testing.T, root string) {
	t.Helper()
	if err := levellog.AppendRun(root, loggedRun()); err != nil {
		t.Fatal(err)
	}
}

func addOrigin(t *testing.T, root string) {
	t.Helper()
	mrGit(t, root, nil, "remote", "add", "origin", "https://github.com/o/r.git")
}

// foldedRuns is how many runs of loggedGate the database at db holds for the repository at root,
// under the key the audit reads with.
func foldedRuns(t *testing.T, db, root string) int {
	t.Helper()
	s, err := store.OpenReadOnly(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	totals, err := s.GateRunTotals(context.Background(), coconut.RepoKey(context.Background(), root), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	return totals[loggedGate].Runs
}

// auditedRuns is how many runs of loggedGate the audit of the repository at root reports.
func auditedRuns(t *testing.T, root string) int {
	t.Helper()
	rep, err := coconut.Build(root, coconut.Options{TranscriptDir: t.TempDir()}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range rep.Parts {
		if p.Name == loggedGate && p.Ran.Value != nil {
			return *p.Ran.Value
		}
	}
	t.Fatalf("no measured part %s in %+v", loggedGate, rep.Parts)
	return 0
}

// putGateRuns writes one run line into the run directory of session sid.
func (r *levelLogRig) putGateRuns(t *testing.T, sid string) string {
	t.Helper()
	path := filepath.Join(collect.RunDir(r.stateDir, sid), levellog.RunsFileName)
	if err := levellog.AppendRunFile(path, loggedRun()); err != nil {
		t.Fatal(err)
	}
	return path
}

// Fails when the tick skips a run directory that holds only gate-runs.jsonl, folds before the
// handover, or leaves the logbook of the repo itself.
func TestTickFoldsRunsAndHandsOverRunDir(t *testing.T) {
	r := newLevelLogRig(t)
	addOrigin(t, r.repo.Dir)
	sid := runs.NewSessionID()
	closedRun(t, r.db, sid)
	path := r.putGateRuns(t, sid)
	logRun(t, r.repo.Dir)

	if failed, errOut := r.collect(); failed || strings.Contains(errOut, "gate-runs") {
		t.Fatalf("collectRuns failed = %v:\n%s", failed, errOut)
	}
	if n := foldedRuns(t, r.db, r.repo.Dir); n != 2 {
		t.Errorf("folded runs = %d, want the one of the run dir and the one of the repo", n)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("gate-runs.jsonl still there (%v)", err)
	}
}

// Fails when gate runs that cannot be folded or handed over are silent, or turn the tick red.
func TestTickGateRunFailureIsOneLineAndNoFailure(t *testing.T) {
	r := newLevelLogRig(t) // no origin: nothing to record under
	logRun(t, r.repo.Dir)
	path := r.putGateRuns(t, runs.NewSessionID())

	failed, errOut := r.collect()
	if failed {
		t.Errorf("collectRuns failed = true:\n%s", errOut)
	}
	for _, want := range []string{"no usable origin", "no run with this session"} {
		if strings.Count(errOut, want) != 1 {
			t.Errorf("errOut = %q, want one line with %q", errOut, want)
		}
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("gate-runs.jsonl gone (%v), want it kept", err)
	}
}

// Fails when collect folds under another key than the audit reads with, also from a worktree, or
// writes under --dry-run.
func TestFoldThenBuildMatchesRepoKey(t *testing.T) {
	r := newTCRig(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	db, err := store.DefaultPath() // the audit reads the default database
	if err != nil {
		t.Fatal(err)
	}
	r.db = db
	addOrigin(t, r.repo)
	in := &levels.Installed{
		Level: "light", Since: "2026-03-01T10:00:00Z",
		Components: map[string]levels.Stand{loggedGate: levels.StandOn},
	}
	r.write(filepath.Join(r.repo, levels.InstalledPath), string(in.Marshal()))
	mrGit(t, r.repo, nil, "add", ".")
	mrGit(t, r.repo, nil, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "x")
	linked := filepath.Join(filepath.Dir(r.repo), "linked")
	mrGit(t, r.repo, nil, "worktree", "add", "-q", linked)
	r.collectOK()
	logRun(t, linked)

	r.collectOK("--dry-run")
	if n := foldedRuns(t, r.db, r.repo); n != 0 {
		t.Errorf("folded runs after --dry-run = %d, want 0", n)
	}
	r.collectOK()
	for _, root := range []string{r.repo, linked} {
		if n := foldedRuns(t, r.db, root); n != 1 {
			t.Errorf("folded runs of %s = %d, want 1", root, n)
		}
		if n := auditedRuns(t, root); n != 1 {
			t.Errorf("audited runs of %s = %d, want 1", root, n)
		}
	}
}

func (r *tcRig) collectOK(extra ...string) {
	r.t.Helper()
	if code, out, errOut := r.run(r.base(extra...)...); code != 0 {
		r.t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
}

// Fails when a fold that fails changes the exit of collect, or says nothing.
func TestCollectFoldFailureKeepsExit(t *testing.T) {
	r := newTCRig(t) // no origin: nothing to record under
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	logRun(t, r.repo)
	code, out, errOut := r.run(r.base()...)
	if code != 0 || strings.Count(out, "gate-runs: ") != 1 {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and one gate-runs line", code, out, errOut)
	}
}
