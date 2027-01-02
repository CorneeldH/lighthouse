package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/backlogjudge"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
	tri "github.com/CorneeldH/lighthouse/internal/triage"
)

// Classification: cli-output and io (SQLite, fake forge and judge). These tests fail if the
// backlog commands print another shape, pick the wrong repo or accept none where --repo is
// needed, exit 0 while a judgment runs, or if the judge runs with a forge token, a tool or the
// wrong time bound.

const backlogSlug = "o/r"

var backlogNow = time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)

type backlogForge struct{ forge.Forge }

func (backlogForge) Planning(context.Context) (forge.Planning, error) {
	return forge.Planning{
		Issues:     []forge.PlanIssue{{Number: 1, Title: "a"}, {Number: 2, Title: "b"}},
		Milestones: []forge.MilestoneCount{{Milestone: forge.Milestone{Number: 7, Title: "m"}}},
	}, nil
}

func backlogTestEnv(t *testing.T, repos ...repoconfig.Repo) backlogEnv {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lighthouse.db")
	loaded := make([]repoconfig.Loaded, len(repos))
	for i, r := range repos {
		loaded[i] = repoconfig.Loaded{Path: r.Dir, Repo: r}
	}
	return backlogEnv{
		DBPath: func() (string, error) { return path, nil },
		Repos:  func() ([]repoconfig.Loaded, error) { return loaded, nil },
		Forge:  func(context.Context, repoconfig.Repo) (forge.Forge, error) { return backlogForge{}, nil },
		Judge:  func() backlogjudge.Exec { return nil },
		Now:    func() time.Time { return backlogNow },
	}
}

func runBacklog(env backlogEnv, args ...string) (string, string, int) {
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newBacklogCommand(env))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"backlog"}, args...))
	code := execute(root, &errOut)
	return out.String(), errOut.String(), code
}

func storeBacklog(t *testing.T, env backlogEnv, res backlogjudge.Result) {
	t.Helper()
	path, _ := env.DBPath()
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	payload, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	c, ok, err := backlogjudge.TakeSlot(context.Background(), st.DB, backlogSlug, backlogNow)
	if err != nil || !ok {
		t.Fatalf("TakeSlot = %v, %v", ok, err)
	}
	save := &backlogjudge.Stored{Repo: backlogSlug, GeneratedAt: "2027-01-02T09:00:00.000000000Z", Model: "m", Payload: payload}
	if err := backlogjudge.Release(context.Background(), st.DB, c, backlogNow, "", save); err != nil {
		t.Fatal(err)
	}
}

func TestBacklogSuggestionsCommand(t *testing.T) {
	env := backlogTestEnv(t, repoconfig.Repo{Slug: backlogSlug})
	storeBacklog(t, env, backlogjudge.Result{
		Groups: []backlogjudge.Group{{Title: "Cache", Issues: []int{1, 2}, Reason: "both touch the cache"}},
		Fits:   []backlogjudge.Fit{{Issue: 1, Milestone: 7, Reason: "fits m"}},
	})
	out, _, code := runBacklog(env, "suggestions")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"Cache", "both touch the cache", "2027-01-02T09:00:00", "fit #1 -> milestone 7"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	out, _, code = runBacklog(env, "suggestions", "--json")
	var rep backlogjudge.Report
	if code != 0 || json.Unmarshal([]byte(out), &rep) != nil {
		t.Fatalf("exit %d, json %q", code, out)
	}
	if rep.Repo != backlogSlug || len(rep.Suggestions.Groups) != 1 || rep.Suggestions.Obsolete == nil {
		t.Errorf("report = %+v", rep)
	}
}

func TestBacklogRepoSelection(t *testing.T) {
	a := repoconfig.Repo{Slug: "o/a", Dir: "/srv/a", Language: "nl"}
	b := repoconfig.Repo{Slug: "o/b", Dir: "/srv/b", Language: "en"}
	loaded := []repoconfig.Loaded{{Repo: a}, {Repo: b}}
	if _, err := pickBacklogRepo(loaded, ""); err == nil || !strings.Contains(err.Error(), "--repo is required") {
		t.Errorf("no --repo with two repos: err = %v, want --repo is required", err)
	}
	got, err := pickBacklogRepo(loaded, "o/b")
	if err != nil || got.Dir != "/srv/b" || got.Language != "en" {
		t.Errorf("--repo o/b = %+v, %v; want the repo of o/b", got, err)
	}
}

func TestBacklogRepoSelectionEdges(t *testing.T) {
	a := repoconfig.Repo{Slug: "o/a", Dir: "/srv/a", Language: "nl"}
	b := repoconfig.Repo{Slug: "o/b", Dir: "/srv/b", Language: "en"}
	loaded := []repoconfig.Loaded{{Repo: a}, {Repo: b}}
	if _, err := pickBacklogRepo(loaded, "o/x"); err == nil {
		t.Error("unknown repo: want an error")
	}
	if got, err := pickBacklogRepo(loaded[:1], ""); err != nil || got.Slug != "o/a" {
		t.Errorf("one repo without --repo = %+v, %v", got, err)
	}
	if _, err := pickBacklogRepo(nil, ""); err == nil {
		t.Error("no repo: want an error")
	}
	_, _, code := runBacklog(backlogTestEnv(t, a, b), "suggestions")
	if code != 2 {
		t.Errorf("exit = %d, want 2 for a missing --repo", code)
	}
}

func TestBacklogTickEnvHasJudge(t *testing.T) {
	s := newScheduledTick(t, "")
	repo := repoconfig.Repo{Slug: "o/r", Schedules: []repoconfig.Schedule{{Name: "codebase-map", Job: "map-refresh"}}}
	_, jenv, err := scheduledJob(s.env, openStore(t, s.db), hostconfig.Dispatch{},
		map[string]forge.Forge{"o/r": &stubForge{}}, map[string]repoconfig.Repo{"o/r": repo})("o/r", "codebase-map")
	if err != nil {
		t.Fatal(err)
	}
	if jenv.Judge == nil {
		t.Error("env Judge is nil, want the backlog judge")
	}
}

func TestBacklogJudgeCommand(t *testing.T) {
	env := backlogTestEnv(t, repoconfig.Repo{Slug: backlogSlug, Dir: t.TempDir()})
	env.Judge = func() backlogjudge.Exec {
		return func(context.Context, string) ([]byte, error) {
			return nil, errors.New("judge must not run without direction")
		}
	}
	// No direction documents: the judgment stores nothing, and is done.
	out, _, code := runBacklog(env, "judge")
	if code != 0 || !strings.Contains(out, "judged") {
		t.Fatalf("judge: exit %d, out %q", code, out)
	}
	// A held slot: a second call reports it and exits non-zero.
	path, _ := env.DBPath()
	st, err := store.OpenShared(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if _, ok, err := backlogjudge.TakeSlot(context.Background(), st.DB, backlogSlug, backlogNow); err != nil || !ok {
		t.Fatalf("TakeSlot = %v, %v", ok, err)
	}
	_, errOut, code := runBacklog(env, "judge")
	if code != 1 || !strings.Contains(errOut, "already runs") {
		t.Errorf("busy judge: exit %d, stderr %q; want 1 and 'already runs'", code, errOut)
	}
}

func TestBacklogExecTimeout(t *testing.T) {
	t.Setenv("GH_TOKEN", "secret")
	t.Setenv("GITHUB_TOKEN", "secret")
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	var mu sync.Mutex
	var seen judgeSpec
	var seenDir string
	exec := newBacklogExec(func(_ context.Context, dir, _ string, _ judgeConfig, spec judgeSpec) ([]byte, error) {
		mu.Lock()
		defer mu.Unlock()
		seen, seenDir = spec, dir
		return []byte("{}"), nil
	})
	if _, err := exec(context.Background(), "p"); err != nil {
		t.Fatal(err)
	}
	if seen.Timeout != tri.JudgmentTimeout || seen.Tools != "" || seen.Schema != backlogjudge.Schema || seenDir == "" {
		t.Errorf("spec = %+v dir %q; want the judgment timeout, no tools and the backlog schema", seen, seenDir)
	}
	for _, kv := range seen.Env() {
		if strings.HasPrefix(kv, "GH_TOKEN=") || strings.HasPrefix(kv, "GITHUB_TOKEN=") {
			t.Errorf("judge env holds a forge token: %s", strings.Split(kv, "=")[0])
		}
	}
}
