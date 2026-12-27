package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// The lines of testdata/levellog/run.jsonl, in order.
var runLogLines = []string{"deleted-test: abc1234 a_test.go (1×)", "fix-without-test: def5678 fix: something"}

// levelLogRig is the collection step of the tick for #945 in a repo that is a git repository, so
// the logbook of the repo has a file; the logbook directory is a fresh XDG_STATE_HOME.
type levelLogRig struct {
	w        *rawWorkplace
	db       string
	repo     repoconfig.Repo
	stateDir string
	collect  func() (failed bool, errOut string)
}

func newLevelLogRig(t *testing.T) *levelLogRig {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := repo945(t)
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	env, db := tickFixture(t, dir)
	_, fw := sweepable(t, &env, "p1", &gitState{ahead: "0"})
	w := &rawWorkplace{fakeWorkplace: fw, raw: map[string][]workplace.FileDelta{}, errs: map[string]error{}}
	env.Workplace = func(repoconfig.Repo, string, string) workplace.Workplace { return w }
	repo, err := repoconfig.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	stateDir, err := collect.StateDir(env.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	r := &levelLogRig{w: w, db: db, repo: repo, stateDir: stateDir}
	r.collect = func() (bool, string) {
		var errOut bytes.Buffer
		failed := collectRuns(context.Background(), env, openStore(t, db), hostconfig.Dispatch{}, []repoconfig.Repo{repo}, &errOut)
		return failed, errOut.String()
	}
	return r
}

// putRunLog writes testdata/levellog/run.jsonl as name in the run directory of session sid.
func (r *levelLogRig) putRunLog(t *testing.T, sid, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "levellog", "run.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	dir := collect.RunDir(r.stateDir, sid)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// repoLines are the lines in the logbook of the repo.
func (r *levelLogRig) repoLines(t *testing.T) []string {
	t.Helper()
	entries, _, err := levellog.Entries(r.repo.Dir, levellog.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, e := range entries {
		lines = append(lines, e.Line)
	}
	return lines
}

// Fails when the handover hangs on a readable transcript: a run whose transcript is gone still
// hands its level-log.jsonl over to the logbook of its repo.
func TestTickHandsOverWhenTranscriptUnreachable(t *testing.T) {
	r := newLevelLogRig(t)
	sid := runs.NewSessionID()
	closedRun(t, r.db, sid)
	r.w.errs[sid] = workplace.ErrGone
	dir := r.putRunLog(t, sid, levellog.RunFileName)

	if failed, errOut := r.collect(); failed {
		t.Fatalf("collectRuns failed:\n%s", errOut)
	}
	if got := r.repoLines(t); !slices.Equal(got, runLogLines) {
		t.Errorf("repo logbook = %q, want %q", got, runLogLines)
	}
	if _, err := os.Stat(filepath.Join(dir, levellog.RunFileName)); !os.IsNotExist(err) {
		t.Errorf("level-log.jsonl still there (%v), want it handed over", err)
	}
}

// Fails when the handover only looks at the runs collectRefs offers: a run whose workspace the
// sweep marked removed is no longer due, and its half-moved claimed file must still be finished.
func TestTickFinishesHalfClaimedFileOfNoLongerDueRun(t *testing.T) {
	r := newLevelLogRig(t)
	sid := runs.NewSessionID()
	closedRun(t, r.db, sid)
	if err := runs.MarkWorkspaceRemoved(context.Background(), openStore(t, r.db), "o/r", "", ws945, t0); err != nil {
		t.Fatal(err)
	}
	dir := r.putRunLog(t, sid, "level-log.1.claimed")
	if err := os.WriteFile(filepath.Join(dir, "level-log.1.claimed.checkpoint"), []byte("1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if failed, errOut := r.collect(); failed {
		t.Fatalf("collectRuns failed:\n%s", errOut)
	}
	if got, want := r.repoLines(t), runLogLines[1:]; !slices.Equal(got, want) {
		t.Errorf("repo logbook = %q, want only the line after the checkpoint %q", got, want)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("run dir holds %d files, want none", len(left))
	}
}

// Fails when a run dir without a run in lighthouse.db is dropped or skipped silently.
func TestTickUnknownSessionKeepsFileAndReports(t *testing.T) {
	r := newLevelLogRig(t)
	sid := runs.NewSessionID()
	dir := r.putRunLog(t, sid, levellog.RunFileName)

	failed, errOut := r.collect()
	if !failed {
		t.Errorf("collectRuns failed = false, want true for the reported run dir")
	}
	if !strings.Contains(errOut, "lighthouse: level-log "+dir+": ") || !strings.Contains(errOut, "no run with this session") {
		t.Errorf("errOut = %q, want a line with the run dir and the reason", errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, levellog.RunFileName)); err != nil {
		t.Errorf("level-log.jsonl gone (%v), want it kept", err)
	}
	if got := r.repoLines(t); len(got) != 0 {
		t.Errorf("repo logbook = %q, want nothing", got)
	}
}
