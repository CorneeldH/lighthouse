package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/store"
)

// indexScenario is a scenario whose plan review wrote one record on the branch issue-12, with
// findings, under forge.repo CorneeldH/lighthouse. HOME and XDG_STATE_HOME are tempdirs, so
// store.DefaultPath never reaches the real lighthouse.db.
func indexScenario(t *testing.T) *scenario { return indexScenarioOn(t, "issue-12") }

func indexScenarioOn(t *testing.T, branch string) *scenario {
	t.Helper()
	s := newScenario(t, map[string]any{})
	mustWrite(t, filepath.Join(s.vars["tmp"], "lighthouse.toml"),
		"[project]\nlanguage = \"nl\"\n[forge]\nrepo = \"CorneeldH/lighthouse\"\n")
	s.git("checkout", "-q", "-b", branch)
	s.runStep(step{"op": "run", "args": []any{"start", "${PLAN}"}, "bind": "a"})
	s.roundStep(step{"attempt": "a", "n": float64(1), "severities": []any{"MAJOR"}})
	return s
}

func (s *scenario) writeRecord() (stdout, stderr string) {
	s.t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.AddCommand(newPlanReviewRecordCommand(s.deps))
	root.SetArgs([]string{"plan-review-record", "write", s.vars["a"], "--outcome", "aborted",
		"--review-mode", "codex", "--spec", s.vars["SPEC"]})
	if code := execute(root, &errOut); code != 0 {
		s.t.Fatalf("write: exit %d\nstderr: %s", code, errOut.String())
	}
	return out.String(), errOut.String()
}

func runReviewIndex(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.AddCommand(newReviewIndexCommand())
	root.SetArgs(append([]string{"review-index"}, args...))
	code = execute(root, &errOut)
	return code, out.String(), errOut.String()
}

func countFindings(t *testing.T) int {
	t.Helper()
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	var n int
	if err := st.DB.QueryRow(`SELECT COUNT(*) FROM findings`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func firstRecordPath(t *testing.T) string {
	t.Helper()
	path, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	var p string
	if err := st.DB.QueryRow(`SELECT record_path FROM findings LIMIT 1`).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReviewIndexIndexesDataRoot(t *testing.T) {
	s := indexScenario(t)
	// Write the record on a machine whose database cannot be opened, so only review-index indexes it.
	t.Setenv("XDG_STATE_HOME", filepath.Join(s.vars["tmp"], "blocked", "x"))
	mustWrite(t, filepath.Join(s.vars["tmp"], "blocked"), "a file, not a directory")
	if _, stderr := s.writeRecord(); !strings.Contains(stderr, "REVIEW-INDEX FAILED") {
		t.Fatalf("stderr = %q, want REVIEW-INDEX FAILED", stderr)
	}
	t.Setenv("XDG_STATE_HOME", filepath.Join(s.vars["tmp"], "state"))

	code, out, errOut := runReviewIndex(t)
	if code != 0 || out != "indexed: new=1 updated=0 unchanged=0 removed=0 runs=1\n" {
		t.Fatalf("first run: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	code, out, errOut = runReviewIndex(t)
	if code != 0 || out != "indexed: new=0 updated=0 unchanged=1 removed=0 runs=0\n" {
		t.Fatalf("second run: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

// review-index prints how many review_runs rows it wrote: the first run over a record the write
// route could not index writes one, the second none.
func TestReviewIndexPrintsRuns(t *testing.T) {
	s := indexScenario(t)
	t.Setenv("XDG_STATE_HOME", filepath.Join(s.vars["tmp"], "blocked", "x"))
	mustWrite(t, filepath.Join(s.vars["tmp"], "blocked"), "a file, not a directory")
	s.writeRecord()
	t.Setenv("XDG_STATE_HOME", filepath.Join(s.vars["tmp"], "state"))

	if code, out, errOut := runReviewIndex(t); code != 0 || !strings.HasPrefix(out, "indexed: ") || !strings.HasSuffix(out, " runs=1\n") {
		t.Fatalf("first run: exit %d, stdout %q, stderr %q; want runs=1", code, out, errOut)
	}
	if code, out, errOut := runReviewIndex(t); code != 0 || !strings.HasPrefix(out, "indexed: new=0 updated=0 unchanged=") ||
		!strings.HasSuffix(out, " removed=0 runs=0\n") {
		t.Fatalf("second run: exit %d, stdout %q, stderr %q; want new=0 updated=0 removed=0 runs=0", code, out, errOut)
	}
}

func TestReviewIndexEmptyDataRoot(t *testing.T) {
	s := newScenario(t, map[string]any{})
	if err := os.RemoveAll(s.vars["data"]); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runReviewIndex(t)
	if code != 0 || out != "indexed: new=0 updated=0 unchanged=0 removed=0 runs=0\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
}

func TestReviewIndexLedgerFlag(t *testing.T) {
	s := newScenario(t, map[string]any{})
	mustWrite(t, filepath.Join(s.vars["tmp"], "lighthouse.toml"),
		"[project]\nlanguage = \"nl\"\n[forge]\nrepo = \"CorneeldH/lighthouse\"\n")
	ledger := "../review/testdata/sdd-ledger-ruling.md"

	code, out, errOut := runReviewIndex(t, "--ledger", ledger, "--issue", "376")
	if code != 0 || !strings.HasPrefix(out, "indexed: new=2 ") {
		t.Fatalf("with --issue: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if n := countFindings(t); n != 2 {
		t.Errorf("findings = %d, want 2", n)
	}
	if p := firstRecordPath(t); !filepath.IsAbs(p) {
		t.Errorf("record_path = %q, want an absolute path", p)
	}

	// Without --issue the issue comes from the plan path on the first line of the fixture
	// (issue-376). A fresh database makes the count visible again.
	t.Setenv("XDG_STATE_HOME", filepath.Join(s.vars["tmp"], "state2"))
	code, out, errOut = runReviewIndex(t, "--ledger", ledger)
	if code != 0 || !strings.HasPrefix(out, "indexed: new=2 ") {
		t.Fatalf("without --issue: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	t.Setenv("XDG_STATE_HOME", filepath.Join(s.vars["tmp"], "state"))

	// A ledger whose plan path names no issue and without --issue is skipped with a reason.
	plain := filepath.Join(s.vars["tmp"], "ledger.md")
	mustWrite(t, plain, "# SDD ledger — plan: docs/plans/zonder-nummer.md\nTask 1: Ruling: iets — waarom\n")
	code, out, errOut = runReviewIndex(t, "--ledger", plain)
	if code != 0 || !strings.Contains(out, "skipped: "+plain+": ") {
		t.Fatalf("without issue: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if n := countFindings(t); n != 2 {
		t.Errorf("findings after skipped ledger = %d, want 2", n)
	}

	if code, _, _ := runReviewIndex(t, "stray"); code != 2 {
		t.Errorf("positional argument: exit %d, want 2", code)
	}
	if code, _, _ := runReviewIndex(t, "--ledger", filepath.Join(s.vars["tmp"], "missing.md"), "--issue", "1"); code != 1 {
		t.Errorf("missing ledger: exit %d, want 1", code)
	}
}

func TestRecordWriteIndexes(t *testing.T) {
	s := indexScenario(t)
	if _, stderr := s.writeRecord(); stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	if n := countFindings(t); n != 1 {
		t.Errorf("findings after write = %d, want 1", n)
	}
}

func TestRecordWriteIndexFailureIsWarning(t *testing.T) {
	s := indexScenario(t)
	mustWrite(t, filepath.Join(s.vars["tmp"], "blocked"), "a file, not a directory")
	t.Setenv("XDG_STATE_HOME", filepath.Join(s.vars["tmp"], "blocked", "x"))
	stdout, stderr := s.writeRecord()
	if !strings.Contains(stderr, "REVIEW-INDEX FAILED: ") {
		t.Errorf("stderr = %q, want REVIEW-INDEX FAILED", stderr)
	}
	if _, err := os.Stat(filepath.Join(strings.TrimSpace(stdout), "record.json")); err != nil {
		t.Errorf("record.json missing: %v", err)
	}
}

func TestRecordWriteReportsSkippedRecord(t *testing.T) {
	s := indexScenarioOn(t, "fix-zonder-nummer")
	_, stderr := s.writeRecord()
	if !strings.Contains(stderr, "REVIEW-INDEX SKIPPED: ") || !strings.Contains(stderr, "record.json: ") {
		t.Errorf("stderr = %q, want a REVIEW-INDEX SKIPPED line with the path and reason", stderr)
	}
	if n := countFindings(t); n != 0 {
		t.Errorf("findings = %d, want 0", n)
	}
}

func TestReviewIndexDryRun(t *testing.T) {
	s := indexScenario(t)
	t.Setenv("XDG_STATE_HOME", filepath.Join(s.vars["tmp"], "state"))
	s.writeRecord()
	dbPath, err := store.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(dbPath)

	code, out, errOut := runReviewIndex(t, "--dry-run")
	if code != 0 || !strings.Contains(out, "plan/") || !strings.Contains(out, "SDD-ledgers: 0 (niet bewaard)") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if strings.Contains(out, "indexed:") {
		t.Errorf("dry run must not index: %q", out)
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Errorf("dry run created the database (stat err %v)", err)
	}
}

func TestReviewIndexDryRunWithLedgerIsUsageError(t *testing.T) {
	code, _, errOut := runReviewIndex(t, "--dry-run", "--ledger", "x.md")
	if code != 2 || !strings.Contains(errOut, "--dry-run") {
		t.Fatalf("exit %d, stderr %q; want 2 naming --dry-run", code, errOut)
	}
}
