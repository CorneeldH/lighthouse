package collect

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry/transcript"
)

// Classification: fails when findWrittenPlan reads the file as written (or the working tree)
// before the record copy next to record.json, or needs the written file to still exist.
func TestFindWrittenPlanPrefersRecordCopy(t *testing.T) {
	repo, rec := t.TempDir(), t.TempDir()
	plansDir := ".lighthouse/work/plans"
	abs := filepath.Join(repo, plansDir, "2026-11-24-issue-7-plan.md")
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte("## Task 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rec, "plan.md"), []byte("## Task 1\n## Task 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opt := Options{PlansDir: plansDir, RepoDir: repo, Reviews: []Review{
		{Kind: "plan", Repo: "o/r", Issue: 7, At: time.Now(), Dir: rec},
		{Kind: "plan", Repo: "o/r", Issue: 8, At: time.Now(), Dir: t.TempDir()},
	}}
	written := []transcript.WrittenFile{{Path: abs}}
	tr := trajectory{repo: "O/R", issue: 7}
	f, err := findWrittenPlan(context.Background(), opt, written, tr)
	if err != nil || f == nil || f.Text != "## Task 1\n## Task 2\n" || f.Rel != plansDir+"/2026-11-24-issue-7-plan.md" {
		t.Fatalf("plan %+v, err %v: want the record copy", f, err)
	}
	// Without a copy for the trajectory the file as written is read.
	f, err = findWrittenPlan(context.Background(), opt, written, trajectory{repo: "o/r", issue: 9})
	if err != nil || f == nil || f.Text != "## Task 1\n" {
		t.Fatalf("plan %+v, err %v: want the written file", f, err)
	}
}
