package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

func decGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// decisionsRepo is a real clone whose origin/main holds originToml (none when empty) and whose
// worktree lighthouse.toml says worktreeToml.
func decisionsRepo(t *testing.T, originToml, worktreeToml string) (clone, origin string) {
	t.Helper()
	origin, clone = t.TempDir(), t.TempDir()
	decGit(t, origin, "init", "-q", "-b", "main")
	if originToml != "" {
		if err := os.WriteFile(filepath.Join(origin, "lighthouse.toml"), []byte(originToml), 0o644); err != nil {
			t.Fatal(err)
		}
	} else if err := os.WriteFile(filepath.Join(origin, "README"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	decGit(t, origin, "add", "-A")
	decGit(t, origin, "commit", "-q", "-m", "init")
	decGit(t, clone, "init", "-q", "-b", "main")
	decGit(t, clone, "remote", "add", "origin", origin)
	decGit(t, clone, "fetch", "-q", "origin", "main")
	if worktreeToml != "" {
		if err := os.WriteFile(filepath.Join(clone, "lighthouse.toml"), []byte(worktreeToml), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return clone, origin
}

const (
	tomlRule  = "[decisions.workflow-push]\ndecider = \"rule\"\n"
	tomlHuman = "[decisions.workflow-push]\ndecider = \"human\"\n"
)

// Red when readDecisionSettings reads lighthouse.toml from the worktree instead of the ref.
func TestReadDecisionsFromOriginNotWorktree(t *testing.T) {
	clone, _ := decisionsRepo(t, tomlHuman, tomlRule)
	at := readDecisionSettings(context.Background(), workplace.ExecRunner(), clone, "origin/main")
	if at.err != nil || at.settings.Deciders[decision.PointWorkflowPush] != decision.KindHuman {
		t.Errorf("got %+v, want human from origin/main, not rule from the worktree", at)
	}
}

// Red when originDecisions stops going on after a failed fetch (it returns the error, or reads
// nothing), or stops reporting the failure.
func TestFetchFailsReadsLastFetchedRef(t *testing.T) {
	clone, origin := decisionsRepo(t, tomlHuman, "")
	if err := os.RemoveAll(origin); err != nil {
		t.Fatal(err)
	}
	var report strings.Builder
	s, err := originDecisions(context.Background(), workplace.ExecRunner(), clone, "main", &report)
	if err != nil || s.Deciders[decision.PointWorkflowPush] != decision.KindHuman {
		t.Errorf("got %+v, %v, want human from the last fetched origin/main", s, err)
	}
	if !strings.Contains(report.String(), "fetch of origin/main failed") {
		t.Errorf("report = %q, want a fetch line", report.String())
	}
}

// Red when readDecisionSettings treats a missing file as an error, or a missing ref as no error.
func TestReadDecisionsRefWithoutFile(t *testing.T) {
	clone, _ := decisionsRepo(t, "", "")
	run := workplace.ExecRunner()
	if at := readDecisionSettings(context.Background(), run, clone, "origin/main"); at.err != nil || len(at.settings.Deciders) != 0 {
		t.Errorf("no file: %+v, want empty settings and no error", at)
	}
	if at := readDecisionSettings(context.Background(), run, clone, "origin/nope"); at.err == nil {
		t.Error("missing ref: no error, want one")
	}
}

// Red when withDecisions stops setting DecisionsErr for an unreadable origin/<default> (the repo
// would then decide with empty deciders), or sets Deciders next to it.
func TestShowFailsNoDecisionForRepo(t *testing.T) {
	clone, _ := decisionsRepo(t, "", "")
	var in dispatch.RepoInput
	var report strings.Builder
	repo := repoconfig.Repo{Slug: "o/r", Dir: clone, DefaultBranch: "nope"}
	tickEnv{}.withDecisions(context.Background(), hostconfig.Dispatch{}, repo, &in, &report)
	if in.DecisionsErr == "" || in.Deciders != nil {
		t.Errorf("in = %+v, want DecisionsErr set and no deciders", in)
	}
	if !strings.Contains(report.String(), "o/r") {
		t.Errorf("report = %q, want a line naming the repo", report.String())
	}
}

// Red when effectiveDeciders reports the conflict per point instead of once, or not at all.
func TestEffectiveDecidersReportsConflictOnce(t *testing.T) {
	s, err := decision.ParseSettings([]byte(tomlRule))
	if err != nil {
		t.Fatal(err)
	}
	host := &hostconfig.WorkflowPush{Review: hostconfig.ReviewEnforce, Reviewers: []hostconfig.Reviewer{{}}}
	var report strings.Builder
	got := effectiveDeciders(s, host, &report, "o/r")
	if lines := strings.Count(report.String(), "\n"); lines != 1 || !strings.Contains(report.String(), "review") {
		t.Errorf("report = %q, want exactly one conflict line", report.String())
	}
	if got[decision.PointWorkflowPush] != decision.KindRule {
		t.Errorf("deciders = %v, want workflow-push rule", got)
	}
}

// A git that cannot run (exec error) is no proof that lighthouse.toml is absent: only a clean
// non-zero exit of cat-file means no file. Red when readDecisionSettings maps an error of the
// cat-file call to empty settings (the repo would then decide with the default deciders).
func TestReadDecisionsCatFileExecErrorIsAnError(t *testing.T) {
	run := func(_ context.Context, _ time.Duration, _ string, args ...string) (string, int, error) {
		if slices.Contains(args, "cat-file") {
			return "", -1, errors.New("timeout")
		}
		return "abc\n", 0, nil
	}
	if at := readDecisionSettings(context.Background(), run, "/r", "origin/main"); at.err == nil {
		t.Errorf("got %+v, want an error for a cat-file that did not run", at)
	}
}
