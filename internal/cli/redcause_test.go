package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

const redCauseModule = "example.com/lh"

// redCauseRepo makes a temporary git repo with a go.mod the cwd of the test: Analyse reads the
// module path from the git root of cwd.
func redCauseRepo(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init: %v %s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+redCauseModule+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
}

func runRedCause(t *testing.T, f forge.Forge, repo func() (repoconfig.Repo, error), args ...string) (code int, stdout, stderr string) {
	t.Helper()
	env := &forgeEnv{
		open: func(context.Context) (forge.Forge, error) { return f, nil },
		repo: repo,
	}
	var out, errOut strings.Builder
	cmd := newRedCauseCommand(env)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(args)
	code = execute(cmd, &errOut)
	return code, out.String(), errOut.String()
}

func mainRepo() (repoconfig.Repo, error) { return repoconfig.Repo{DefaultBranch: "main"}, nil }

// Classification: fails when a PR without red checks prints null instead of [] or exits non-zero.
func TestRedCauseNoRedChecksPrintsEmptyArray(t *testing.T) {
	redCauseRepo(t)
	f := &readForge{checks: []forge.Check{{Name: "test", Bucket: "pass", Job: 1}}}
	code, out, errOut := runRedCause(t, f, mainRepo, "7")
	if code != 0 || strings.TrimSpace(out) != "[]" {
		t.Fatalf("code %d stdout %q stderr %q", code, out, errOut)
	}
}

// Classification: fails when the three answers are not combined into the conclusion "omgeving"
// or the exit code of an environment cause is not 0.
func TestRedCauseEnvironmentConclusion(t *testing.T) {
	redCauseRepo(t)
	f := &readForge{
		checks:   []forge.Check{{Name: "test", Bucket: "fail", Job: 1}},
		refCheck: &forge.Check{Name: "test", Bucket: "fail", Job: 1}, // main fails the same way: same log
		files:    []string{"notes/alpha.md"},
		logs: map[int64]string{1: "FAIL\t" + redCauseModule + "/internal/beta\t0.010s\n" +
			"dial tcp: lookup proxy.golang.org: no such host"},
	}
	code, out, errOut := runRedCause(t, f, mainRepo, "7")
	if code != 0 || !strings.Contains(out, `"conclusion":"omgeving"`) {
		t.Fatalf("code %d stdout %q stderr %q", code, out, errOut)
	}
}

// Classification: fails when --check is not passed on, so an unknown name is not an error.
func TestRedCauseUnknownCheckIsExit1(t *testing.T) {
	redCauseRepo(t)
	f := &readForge{checks: []forge.Check{{Name: "test", Bucket: "fail", Job: 1}}}
	code, out, errOut := runRedCause(t, f, mainRepo, "7", "--check", "nope")
	if code != 1 || out != "" || !strings.Contains(errOut, `no check named "nope"`) {
		t.Fatalf("code %d stdout %q stderr %q", code, out, errOut)
	}
}

// Classification: fails when the default branch of the repo configuration is not the ref asked.
func TestRedCauseUsesConfiguredDefaultBranch(t *testing.T) {
	redCauseRepo(t)
	f := &branchForge{readForge: readForge{checks: []forge.Check{{Name: "test", Bucket: "fail"}}}}
	repo := func() (repoconfig.Repo, error) { return repoconfig.Repo{DefaultBranch: "trunk"}, nil }
	if code, _, errOut := runRedCause(t, f, repo, "7"); code != 0 || f.ref != "trunk" {
		t.Fatalf("code %d ref %q stderr %q", code, f.ref, errOut)
	}
}

type branchForge struct {
	readForge
	ref string
}

func (b *branchForge) RefChecks(_ context.Context, ref, _ string) (*forge.Check, error) {
	b.ref = ref
	return nil, nil
}

// Classification: fails when a broken configuration is not exit 2, or a bad number not exit 2.
func TestRedCauseUsageAndConfigErrors(t *testing.T) {
	redCauseRepo(t)
	f := &readForge{checks: []forge.Check{{Name: "test", Bucket: "fail"}}}
	for _, n := range []string{"0", "-1", "abc"} {
		if code, _, _ := runRedCause(t, f, mainRepo, n); code != 2 {
			t.Errorf("number %q: code %d, want 2", n, code)
		}
	}
	if code, _, _ := runRedCause(t, f, mainRepo); code != 2 {
		t.Errorf("no number: code %d, want 2", code)
	}
	bad := func() (repoconfig.Repo, error) { return repoconfig.Repo{}, os.ErrInvalid }
	if code, _, _ := runRedCause(t, f, bad, "7"); code != 2 {
		t.Errorf("broken config: code %d, want 2", code)
	}
}

// Classification: fails when red-cause is not registered on the root command.
func TestRedCauseRegistered(t *testing.T) {
	var out, errOut strings.Builder
	root := NewRoot(strings.NewReader(""), &out, &errOut)
	root.SetArgs([]string{"red-cause", "--help"})
	if code := execute(root, &errOut); code != 0 || !strings.Contains(out.String(), "--check") {
		t.Fatalf("code %d stdout %q stderr %q", code, out.String(), errOut.String())
	}
}
