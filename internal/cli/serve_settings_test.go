package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/settingspr"
)

func TestSettingsAdapterHostWithoutCheckout(t *testing.T) {
	host := filepath.Join(t.TempDir(), hostFile)
	// A --repo without [dispatch] repos: listed, no checkout.
	a := newSettingsAdapter(newLevelReader(hostconfig.Dispatch{}, settingsSlug), nil)
	a.base.HostTOML = host
	ctx := context.Background()

	s, err := a.Settings(ctx, settingsSlug)
	if err != nil {
		t.Fatalf("Settings: %v", err)
	}
	if s.Available || s.Reason != noCheckoutReason {
		t.Errorf("available %v reason %q, want false and %q", s.Available, s.Reason, noCheckoutReason)
	}
	if !hasHostRow(s.Rows, "dispatch.slots") {
		t.Errorf("rows lack the host row dispatch.slots: %d rows", len(s.Rows))
	}

	if _, err := a.SetSetting(ctx, settingsSlug, string(settingspr.LayerHost), "dispatch.slots", 3.0, false); err != nil {
		t.Fatalf("SetSetting host.toml: %v", err)
	}
	if data, _ := os.ReadFile(host); !bytes.Contains(data, []byte("slots = 3")) {
		t.Errorf("host.toml = %q, want slots = 3", data)
	}

	_, err = a.SetSetting(ctx, settingsSlug, "lighthouse.toml", "ci.runs_on", "x", false)
	wantCode(t, err, 409, noCheckoutReason)
	wantCode(t, a.Discard(ctx, settingsSlug), 409, noCheckoutReason)
	_, err = a.MakePR(ctx, settingsSlug)
	wantCode(t, err, 409, noCheckoutReason)
	_, err = a.Settings(ctx, "x/y")
	wantCode(t, err, 404, "x/y")
}

func TestRefresherSkipsTickWhileLockHeld(t *testing.T) {
	r := newRefreshRepo(t)
	lock, err := flock.TryLock(filepath.Join(r.root, ".claude", "worktrees", "settings-serve.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = flock.Release(lock) }()
	before, wtHead := r.originMain(), mustGit(t, r.wt, "rev-parse", headRef)

	var log bytes.Buffer
	r.adapter.refreshAll(context.Background(), &log)

	if got := r.originMain(); got != before {
		t.Errorf("origin/main moved to %s: the tick fetched", got)
	}
	if n := r.forge.calls.Load(); n != 0 {
		t.Errorf("BranchPRs called %d times, want 0", n)
	}
	// Every pack proof notes its outcome in the status cache, so no entry means init never ran.
	if c, ok := r.adapter.status.Get(settingsSlug); ok {
		t.Errorf("the status cache has an entry for o/r: %+v", c)
	}
	if head := mustGit(t, r.wt, "rev-parse", headRef); head != wtHead {
		t.Errorf("worktree HEAD %s, want %s", head, wtHead)
	}
	if st := mustGit(t, r.wt, "status", "--porcelain"); st != "" {
		t.Errorf("worktree changed:\n%s", st)
	}
	if log.Len() != 0 {
		t.Errorf("log = %q, want nothing", log.String())
	}
}

func TestRefresherTickFetchesAndChecks(t *testing.T) {
	r := newRefreshRepo(t)
	before := r.originMain()

	var log bytes.Buffer
	r.adapter.refreshAll(context.Background(), &log)

	if r.originMain() == before {
		t.Error("origin/main did not move: the tick did not fetch")
	}
	if n := r.forge.calls.Load(); n != 1 || r.forge.branch != r.branch {
		t.Errorf("BranchPRs called %d times for %q, want once for %q", n, r.forge.branch, r.branch)
	}
	// The fixture has no installed pack, so the proof runs and fails with init's own reason.
	c, ok := r.adapter.status.Get(settingsSlug)
	if !ok || !c.CheckedAt.Equal(refreshNow) || c.PR == nil || c.PR.Number != 9 {
		t.Errorf("status = %+v, %v; want checked at %s with PR 9", c, ok, refreshNow)
	}
	if want := "the pack proof failed: init --upgrade: this repository is not initialized; run `lighthouse init` first"; c.PackOK || c.PackReason != want {
		t.Errorf("pack ok %v reason %q, want false and %q", c.PackOK, c.PackReason, want)
	}
}

const (
	settingsSlug = "o/r"
	hostFile     = "host.toml"
	headRef      = "HEAD"
)

var refreshNow = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

// refreshRepo is a checkout with a settings worktree on its own branch, and an origin one commit
// ahead of what the checkout last fetched.
type refreshRepo struct {
	root, wt, branch string
	adapter          *settingsAdapter
	forge            *prForge
}

func newRefreshRepo(t *testing.T) *refreshRepo {
	t.Helper()
	isolateGit(t)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	origin, root, other := filepath.Join(base, "origin.git"), filepath.Join(base, "repo"), filepath.Join(base, "other")
	quiet := func(dir string, args ...string) {
		mustGit(t, dir, append(args[:1:1], append([]string{"-q"}, args[1:]...)...)...)
	}
	quiet(base, "init", "--bare", "-b", "main", origin)
	quiet(base, "clone", origin, root)
	if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte("[forge]\nrepo = \"o/r\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, root, "add", "-A")
	quiet(root, "commit", "-m", "init")
	quiet(root, "push", "origin", "HEAD")
	r := &refreshRepo{root: root, wt: filepath.Join(root, ".claude", "worktrees", "settings-serve"),
		branch: "settings/serve-20261221T100000-abcd"}
	mustGit(t, root, "worktree", "add", "-q", "-b", r.branch, r.wt)
	quiet(base, "clone", origin, other)
	quiet(other, "commit", "--allow-empty", "-m", "later")
	quiet(other, "push", "origin", "HEAD")

	r.forge = &prForge{}
	r.adapter = &settingsAdapter{
		repos:  []checkout{{slug: settingsSlug, root: root}},
		forges: map[string]forge.Forge{settingsSlug: r.forge},
		status: &settingspr.StatusCache{},
		base: settingspr.Deps{Now: func() time.Time { return refreshNow },
			HostTOML: filepath.Join(base, hostFile)},
	}
	return r
}

func (r *refreshRepo) originMain() string {
	out, err := gitIn(r.root, "rev-parse", "origin/main")
	if err != nil {
		return ""
	}
	return out
}

// prForge answers BranchPRs with PR 9 and counts the calls; every other method panics.
type prForge struct {
	forge.Forge
	calls  atomic.Int32
	branch string
}

func (f *prForge) BranchPRs(_ context.Context, branch string) ([]forge.PR, error) {
	f.calls.Add(1)
	f.branch = branch
	return []forge.PR{{Number: 9, State: "OPEN", URL: "https://example.test/pr/9"}}, nil
}

func hasHostRow(rows []settingspr.Row, key string) bool {
	for _, r := range rows {
		if r.Layer == settingspr.LayerHost && r.Key == key {
			return true
		}
	}
	return false
}

// wantCode fails unless err is a *settingspr.Error with code whose message contains msg.
func wantCode(t *testing.T, err error, code int, msg string) {
	t.Helper()
	var se *settingspr.Error
	if !errors.As(err, &se) || se.Code != code || !bytes.Contains([]byte(se.Msg), []byte(msg)) {
		t.Errorf("err = %v, want a %d with %q", err, code, msg)
	}
}

// Red when the settings API of serve writes a key the UI shows read-only, or when `config set`
// (the CLI, which runs as the human) can no longer set it (spec of #873).
func TestServeRefusesReadOnlyRowsCLISetsThem(t *testing.T) {
	r := newSettingsRepo(t)
	env := r.env()
	a := newSettingsAdapter(&levelReader{repos: []checkout{{slug: cliSlug, root: r.root}}}, map[string]forge.Forge{cliSlug: r.forge})
	a.base = env.base
	ctx := context.Background()

	_, err := a.SetSetting(ctx, cliSlug, string(settingspr.LayerProject), "test_gate.command", "make test", false)
	wantCode(t, err, 422, "test_gate.command: Not editable in the UI: runs a command")
	_, err = a.SetSetting(ctx, cliSlug, string(settingspr.LayerProject), "forge.repo", "a/b", false)
	wantCode(t, err, 422, "forge.repo: Not editable in the UI: identity of the repo")
	if r.hasBranch(cliRound) {
		t.Errorf("serve made the round %s for a refused key", cliRound)
	}

	r.mustRun("set", "test_gate.command", "make test")
	if got := r.wtTOML(); !strings.Contains(got, `command = "make test"`) {
		t.Errorf("worktree lighthouse.toml lacks the command:\n%s", got)
	}
}

func TestRefresherLogsUnwritableCheckoutOncePerStart(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory modes")
	}
	r := newRefreshRepo(t)
	git := filepath.Join(r.root, ".git")
	if err := os.Chmod(git, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(git, 0o755) })

	var log bytes.Buffer
	for range 3 {
		r.adapter.refreshAll(context.Background(), &log)
	}
	if n := strings.Count(log.String(), "settings refresh o/r"); n != 1 {
		t.Errorf("%d log lines for 3 ticks, want 1:\n%s", n, log.String())
	}
	if !strings.Contains(log.String(), "ReadWritePaths=") {
		t.Errorf("log lacks the fix: %q", log.String())
	}
}
