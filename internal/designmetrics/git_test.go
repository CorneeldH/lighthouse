package designmetrics

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/designmetrics/designmetricstest"
	"github.com/CorneeldH/lighthouse/internal/workplace"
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
	rig.Commit(day, "one", map[string]string{"a.txt": "a"})
	rig.CommitOnOrigin(day.Add(time.Hour), "two", map[string]string{"b.txt": "b"})
	g := NewGit(workplace.ExecRunner(), rig.Dir)

	tree, err := ResolveTree(context.Background(), g, "main")
	if err != nil {
		t.Fatal(err)
	}
	originSHA := sha(t, NewGit(workplace.ExecRunner(), rig.Origin), "main")
	if !tree.Fresh || tree.SHA != originSHA || tree.Ref != "origin/main" {
		t.Fatalf("tree = %+v, want fresh origin/main at %s", tree, originSHA)
	}
	if tree.SHA == sha(t, g, "HEAD") {
		t.Fatal("tree is the HEAD of the clone, not of origin")
	}
}

func TestResolveTreeBrokenOriginIsStale(t *testing.T) {
	rig := designmetricstest.NewRig(t)
	rig.Commit(day, "one", map[string]string{"a.txt": "a"})
	g := NewGit(workplace.ExecRunner(), rig.Dir)
	known := sha(t, g, "origin/main")
	rig.BreakOrigin()

	tree, err := ResolveTree(context.Background(), g, "main")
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
	if _, err := ResolveTree(context.Background(), g, "main"); err == nil {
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
