package collect

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/config"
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

// Classification: fails when findWrittenPlan still falls back to the old default of paths.plans
// while PlansDir is set to another dir.
func TestFindWrittenPlanIgnoresOldDefaultDir(t *testing.T) {
	v, ok := config.Default("paths.plans")
	if !ok {
		t.Fatal("paths.plans has no default")
	}
	rel := strings.Trim(fmt.Sprint(v), "/") + "/2026-11-24-issue-7-plan.md"
	repo := t.TempDir()
	abs := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte("## Task 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opt := Options{PlansDir: ".lighthouse/work/plans", RepoDir: repo}
	f, err := findWrittenPlan(context.Background(), opt, []transcript.WrittenFile{{Path: abs}}, trajectory{repo: "o/r", issue: 7})
	if err != nil || f != nil {
		t.Fatalf("plan %+v, err %v: want no plan from the old default dir", f, err)
	}
}

// Classification: fails when a repo with the default PlansDir (no paths.plans) no longer has its
// plan found under that dir.
func TestFindWrittenPlanDefaultDir(t *testing.T) {
	v, _ := config.Default("paths.plans")
	dir := strings.Trim(fmt.Sprint(v), "/")
	repo := t.TempDir()
	abs := filepath.Join(repo, filepath.FromSlash(dir), "2026-11-24-issue-7-plan.md")
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte("## Task 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opt := Options{PlansDir: dir, RepoDir: repo}
	f, err := findWrittenPlan(context.Background(), opt, []transcript.WrittenFile{{Path: abs}}, trajectory{repo: "o/r", issue: 7})
	if err != nil || f == nil || f.Rel != dir+"/2026-11-24-issue-7-plan.md" {
		t.Fatalf("plan %+v, err %v: want the plan under the default dir", f, err)
	}
}
