package designmetrics

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/designmetrics/designmetricstest"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const (
	mainBranch = "main"
	fileA      = "a.txt"
	fileB      = "b.txt"
	msgOne     = "one"
	msgTwo     = "two"
)

var day = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

func sha(t *testing.T, g Git, ref string) string {
	t.Helper()
	out, err := g.Do(context.Background(), "rev-parse", ref)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out)
}

func TestResolveTreeFreshUsesOrigin(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	rig.Commit(day, msgOne, map[string]string{fileA: "a"})
	rig.CommitOnOrigin(day.Add(time.Hour), msgTwo, map[string]string{fileB: "b"})
	g := NewGit(workplace.ExecRunner(), rig.Dir)

	tree, err := ResolveTree(context.Background(), g, mainBranch)
	if err != nil {
		t.Fatal(err)
	}
	originSHA := sha(t, NewGit(workplace.ExecRunner(), rig.Origin), mainBranch)
	if !tree.Fresh || tree.SHA != originSHA || tree.Ref != "origin/main" {
		t.Fatalf("tree = %+v, want fresh origin/main at %s", tree, originSHA)
	}
	if tree.SHA == sha(t, g, "HEAD") {
		t.Fatal("tree is the HEAD of the clone, not of origin")
	}
}

func TestResolveTreeIgnoresLocalBranchNamedOrigin(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	rig.Commit(day, msgOne, map[string]string{fileA: "a"})
	g := NewGit(workplace.ExecRunner(), rig.Dir)
	if _, err := g.Do(context.Background(), "branch", "origin/main"); err != nil {
		t.Fatal(err)
	}
	rig.CommitOnOrigin(day.Add(time.Hour), msgTwo, map[string]string{fileB: "b"})

	tree, err := ResolveTree(context.Background(), g, mainBranch)
	if err != nil {
		t.Fatal(err)
	}
	originSHA := sha(t, NewGit(workplace.ExecRunner(), rig.Origin), mainBranch)
	if tree.SHA != originSHA {
		t.Fatalf("tree = %+v, want the remote ref at %s, not the local branch origin/main", tree, originSHA)
	}
}

func TestResolveTreeRunsNoCommandFromRepoConfig(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	rig.Commit(day, msgOne, map[string]string{fileA: "a"})
	g := NewGit(workplace.ExecRunner(), rig.Dir)
	pwned := filepath.Join(t.TempDir(), "pwned")
	for _, kv := range [][2]string{
		{"remote.origin.url", "ext::sh -c touch% " + pwned},
		{"protocol.ext.allow", "always"},
	} {
		if _, err := g.Do(context.Background(), "config", kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}

	tree, err := ResolveTree(context.Background(), g, mainBranch)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Fresh {
		t.Errorf("tree = %+v, want stale: the ext:: transport must be refused", tree)
	}
	if _, err := os.Stat(pwned); err == nil {
		t.Fatal("the fetch ran the command of remote.origin.url")
	}
}

func TestResolveTreeBrokenOriginIsStale(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	rig.Commit(day, msgOne, map[string]string{fileA: "a"})
	g := NewGit(workplace.ExecRunner(), rig.Dir)
	known := sha(t, g, "origin/main")
	rig.BreakOrigin()

	tree, err := ResolveTree(context.Background(), g, mainBranch)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Fresh || tree.SHA != known {
		t.Fatalf("tree = %+v, want stale at %s", tree, known)
	}
}

func TestResolveTreeWithoutRemoteRefFails(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	g := NewGit(workplace.ExecRunner(), rig.Dir)
	if _, err := ResolveTree(context.Background(), g, mainBranch); err == nil {
		t.Fatal("want an error without origin/main")
	}
}

func TestGitDoErrorNamesSubcommandAndCode(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	g := NewGit(workplace.ExecRunner(), rig.Dir)
	_, err := g.Do(context.Background(), "rev-parse", "--verify", "--quiet", "nope^{commit}")
	if err == nil {
		t.Fatal("want an error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "rev-parse") || !strings.Contains(msg, "exit code") || strings.Contains(msg, rig.Dir) {
		t.Fatalf("error %q must name subcommand and exit code and hide the path", msg)
	}
}

func TestGitDoRunnerErrorHidesPath(t *testing.T) {
	run := func(context.Context, time.Duration, string, ...string) (string, int, error) {
		return "", -1, errString("failed at /work/repo/x")
	}
	_, err := NewGit(run, "/work/repo").Do(context.Background(), "log")
	if err == nil || strings.Contains(err.Error(), "/work/repo") {
		t.Fatalf("err = %v, want the dir replaced", err)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestResolveTreeNarrowedRefspecIsStillFresh(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	rig.Commit(day, msgOne, map[string]string{fileA: "a"})
	g := NewGit(workplace.ExecRunner(), rig.Dir)
	if _, err := g.Do(context.Background(), "config", "remote.origin.fetch", "+refs/heads/other:refs/remotes/origin/other"); err != nil {
		t.Fatal(err)
	}
	rig.CommitOnOrigin(day.Add(time.Hour), msgTwo, map[string]string{fileB: "b"})

	tree, err := ResolveTree(context.Background(), g, mainBranch)
	if err != nil {
		t.Fatal(err)
	}
	originSHA := sha(t, NewGit(workplace.ExecRunner(), rig.Origin), mainBranch)
	if !tree.Fresh || tree.SHA != originSHA {
		t.Fatalf("tree = %+v, want fresh at %s", tree, originSHA)
	}
}

func TestResolveTreeRejectsBadBranchBeforeFetch(t *testing.T) {
	for _, branch := range []string{"", "-x", "--upload-pack=x", "a..b"} {
		var calls []string
		run := func(_ context.Context, _ time.Duration, _ string, args ...string) (string, int, error) {
			calls = append(calls, strings.Join(args, " "))
			if strings.Contains(strings.Join(args, " "), "check-ref-format") {
				return "", 128, nil
			}
			return "", 0, nil
		}
		if _, err := ResolveTree(context.Background(), NewGit(run, "/r"), branch); err == nil {
			t.Fatalf("branch %q: want an error", branch)
		}
		for _, c := range calls {
			if strings.Contains(c, " fetch ") {
				t.Fatalf("branch %q ran a fetch: %s", branch, c)
			}
		}
	}
}

func TestGitDoWithoutArgsIsAnError(t *testing.T) {
	if _, err := NewGit(workplace.ExecRunner(), t.TempDir()).Do(context.Background()); err == nil {
		t.Fatal("want an error")
	}
}
