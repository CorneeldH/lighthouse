package scheduled_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// Classification: io (real git). The regression surface is how SkillInstalled tells an absent
// skill (upgrade the repo) from a git failure (nothing known about the skill): both errors, never
// a skip. Each test names the production change that makes it fail.

const skillCommand = "/lighthouse-demo --flag"

// skillRepo is a repository with one commit that holds the skill of skillCommand when withSkill.
func skillRepo(t *testing.T, withSkill bool) scheduled.Env {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	rel := "README.md"
	if withSkill {
		rel = filepath.Join(".claude", "skills", "lighthouse-demo", "SKILL.md")
	}
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, rel), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"},
		{"-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "-m", "init"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return scheduled.Env{Repo: repoconfig.Repo{Dir: dir}, Run: workplace.ExecRunner()}
}

func TestSkillInstalledFindsTheSkill(t *testing.T) {
	// Fails if a skill that is at the ref is reported missing.
	if err := scheduled.SkillInstalled(context.Background(), skillRepo(t, true), "main", skillCommand); err != nil {
		t.Errorf("SkillInstalled = %v, want nil", err)
	}
}

func TestSkillInstalledAbsentSkillNamesTheUpgrade(t *testing.T) {
	// Fails if a skill that is absent at a readable ref is not the not-installed error.
	err := scheduled.SkillInstalled(context.Background(), skillRepo(t, false), "main", skillCommand)
	if err == nil || err.Error() != "COULD NOT CHECK: "+skillCommand+" is not installed — run /lighthouse-upgrade" {
		t.Errorf("SkillInstalled = %v, want the not-installed error", err)
	}
}

func TestSkillInstalledGitFailureIsNotAMissingSkill(t *testing.T) {
	// Fails if a ref git cannot read (no origin/<branch>) is reported as a missing skill, which
	// would send the user to an upgrade that changes nothing.
	err := scheduled.SkillInstalled(context.Background(), skillRepo(t, true), "origin/main", skillCommand)
	if err == nil || !strings.HasPrefix(err.Error(), "COULD NOT CHECK: git ls-tree origin/main") || strings.Contains(err.Error(), "not installed") {
		t.Errorf("SkillInstalled = %v, want a COULD NOT CHECK error that names git", err)
	}
}

func TestSkillInstalledRunnerErrorIsNamed(t *testing.T) {
	// Fails if an error of the runner itself (git missing, a timeout) is reported as a missing
	// skill or loses its cause.
	env := skillRepo(t, true)
	cause := errors.New("exec: git not found")
	env.Run = func(context.Context, time.Duration, string, ...string) (string, int, error) { return "", -1, cause }
	err := scheduled.SkillInstalled(context.Background(), env, "main", skillCommand)
	if !errors.Is(err, cause) || !strings.HasPrefix(err.Error(), "COULD NOT CHECK: git ls-tree") {
		t.Errorf("SkillInstalled = %v, want a COULD NOT CHECK error wrapping the runner error", err)
	}
}
