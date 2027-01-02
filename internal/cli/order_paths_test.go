package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const migrationsDir = "internal/store/migrations"

func writeIn(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// orderRepo is a clone of an origin whose branch feat adds featFile and whose main adds mainFile
// after feat branched off (either "" for none). The two files differ in name, so git sees no
// conflict between them. The clone has fetched main only; the PR is #57 on feat.
func orderRepo(t *testing.T, featFile, mainFile string) (string, forge.PR) {
	t.Helper()
	origin, clone := t.TempDir(), t.TempDir()
	decGit(t, origin, "init", "-q", "-b", "main")
	writeIn(t, origin, migrationsDir+"/0042_old.sql", "-- old\n")
	writeIn(t, origin, "other.txt", "x\n")
	decGit(t, origin, "add", "-A")
	decGit(t, origin, "commit", "-q", "-m", "base")
	decGit(t, origin, "checkout", "-q", "-b", "feat")
	if featFile != "" {
		writeIn(t, origin, featFile, "-- feat\n")
	} else {
		writeIn(t, origin, "feat.txt", "y\n")
	}
	decGit(t, origin, "add", "-A")
	decGit(t, origin, "commit", "-q", "-m", "head")
	head := decGitOut(t, origin, "rev-parse", "HEAD")
	decGit(t, origin, "checkout", "-q", "main")
	if mainFile != "" {
		writeIn(t, origin, mainFile, "-- main\n")
		decGit(t, origin, "add", "-A")
		decGit(t, origin, "commit", "-q", "-m", "after")
	}
	decGit(t, clone, "init", "-q", "-b", "main")
	decGit(t, clone, "remote", "add", "origin", origin)
	decGit(t, clone, "fetch", "-q", "origin", "main")
	return clone, forge.PR{Number: 57, State: "OPEN", HeadRef: "feat", HeadSHA: head}
}

func measureOrder(t *testing.T, featFile, mainFile string) orderMeasure {
	t.Helper()
	clone, pr := orderRepo(t, featFile, mainFile)
	return orderPaths(context.Background(), workplace.ExecRunner(), clone, "main", []string{migrationsDir + "/"}, pr)
}

// Two migrations with the same number and different names: no git conflict, but the PR is behind
// on the ordered path (#1242). Red when orderPaths stops comparing the branch with the default
// branch since the merge base.
func TestOrderPathsSameNumberIsBehind(t *testing.T) {
	m := measureOrder(t, migrationsDir+"/0043_runs_permission_decision.sql", migrationsDir+"/0043_question_scores.sql")
	if m.why != "" || !m.touch || !slices.Equal(m.behind, []string{migrationsDir + "/0043_question_scores.sql"}) {
		t.Fatalf("measure = %+v, want touch and behind on 0043_question_scores.sql", m)
	}
}

// A PR that touches the path while main gained nothing there is current; one that does not touch
// it is not measured further, whatever main gained.
func TestOrderPathsCurrentAndUntouched(t *testing.T) {
	if m := measureOrder(t, migrationsDir+"/0043_a.sql", ""); m.why != "" || !m.touch || len(m.behind) != 0 {
		t.Errorf("current PR: %+v, want touch without behind", m)
	}
	if m := measureOrder(t, "", migrationsDir+"/0043_b.sql"); m.why != "" || m.touch || len(m.behind) != 0 {
		t.Errorf("untouched PR: %+v, want neither touch nor behind", m)
	}
	if m := measureOrder(t, "", ""); m.why != "" || m.touch {
		t.Errorf("no ordered files anywhere: %+v", m)
	}
}

// Each git failure is a measurement that cannot tell, never a quiet "not behind".
func TestOrderPathsGitFailureIsUnknown(t *testing.T) {
	pr := forge.PR{Number: 57, State: "OPEN", HeadRef: "feat", HeadSHA: "abc1234"}
	for _, step := range []string{"fetch", "merge-base", "diff"} {
		run := func(_ context.Context, _ time.Duration, _ string, args ...string) (string, int, error) {
			switch {
			case slices.Contains(args, step), slices.Contains(args, "cat-file"):
				return "", 128, nil
			case slices.Contains(args, "merge-base"):
				return "def5678\n", 0, nil
			}
			return "", 0, nil
		}
		if m := orderPaths(context.Background(), run, "/r", "main", []string{migrationsDir}, pr); m.why == "" {
			t.Errorf("%s fails: %+v, want why", step, m)
		}
	}
}

// A file the branch already has in the same form is not missing: only what differs from the default
// branch counts, and a path with glob characters is read literally.
func TestOrderPathsOnlyDifferingFilesAndLiteralPaths(t *testing.T) {
	m := measureOrder(t, migrationsDir+"/0043_same.sql", migrationsDir+"/0043_same.sql")
	// The branch's file holds "-- feat" and main's "-- main": the same name, other content, so it differs.
	if len(m.behind) != 1 {
		t.Fatalf("same name, other content: %+v, want 1 behind", m)
	}
	clone, pr := orderRepo(t, "db/[legacy]/0001_a.sql", "db/[legacy]/0002_b.sql")
	if m := orderPaths(context.Background(), workplace.ExecRunner(), clone, "main", []string{"db/[legacy]"}, pr); m.why != "" ||
		!m.touch || !slices.Equal(m.behind, []string{"db/[legacy]/0002_b.sql"}) {
		t.Fatalf("literal path: %+v, want touch and behind on 0002_b.sql", m)
	}
}
