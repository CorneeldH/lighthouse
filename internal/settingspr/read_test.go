package settingspr

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/initcmd"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// row is the row of layer and key in s; it fails the test when there is none.
func row(t *testing.T, s Settings, layer Layer, key string) Row {
	t.Helper()
	i := slices.IndexFunc(s.Rows, func(r Row) bool { return r.Layer == layer && r.Key == key })
	if i < 0 {
		t.Fatalf("no row %s %s among %d rows", layer, key, len(s.Rows))
	}
	return s.Rows[i]
}

func mustRead(t *testing.T, f *fixture, live bool) Settings {
	t.Helper()
	s, err := Read(context.Background(), f.deps, f.repo, live)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return s
}

// Red when Read puts the proposed value in place of the active one, or derives the state of a
// row from anything but the branch and the PR state.
func TestReadStatesPerRow(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := mustRead(t, f, false)
	if !s.Available {
		t.Fatalf("not available: %s", s.Reason)
	}
	before := row(t, s, LayerProject, "project.language")
	if before.State != "active" || before.Proposed != nil || before.Active == "nl" {
		t.Fatalf("before any Set: %+v", before)
	}
	if lvl := row(t, s, LayerStand, "level"); lvl.Active != "standard" || !lvl.Editable {
		t.Errorf("level row = %+v, want active standard and editable", lvl)
	}
	firstRound(t, f)
	for _, tc := range []struct {
		pr    *PRInfo
		state string
	}{
		{nil, "local"},
		{&PRInfo{Number: 5, State: "OPEN"}, "pr-open"},
		{&PRInfo{Number: 5, State: "MERGED"}, "merged"},
		{&PRInfo{Number: 5, State: "CLOSED"}, "closed"},
	} {
		f.deps.Status.Put("owner/repo", Cached{PR: tc.pr})
		mustRoundA(t, mustRead(t, f, false), tc.state, before.Active)
	}
}

// mustRoundA checks a Read of round A (project.language = "nl", one commit): the language row
// has state and keeps active beside the proposal, an unchanged row stays active.
func mustRoundA(t *testing.T, s Settings, state string, active any) {
	t.Helper()
	r := row(t, s, LayerProject, "project.language")
	if r.State != state || r.Proposed != "nl" || r.Active != active {
		t.Errorf("row = %+v, want state %s, proposed nl, active %v", r, state, active)
	}
	if other := row(t, s, LayerProject, "controller.spec_review"); other.State != "active" || other.Proposed != nil {
		t.Errorf("an unchanged row = %+v, want active without a proposal", other)
	}
	if !s.Branch.Exists || s.Branch.Name != roundA || s.Branch.Ahead != 1 {
		t.Errorf("Branch = %+v", s.Branch)
	}
}

// countingRun wraps the real runner and counts the git calls whose arguments hold word.
func countingRun(word string, n *atomic.Int32) workplace.Runner {
	run := workplace.ExecRunner()
	return func(ctx context.Context, timeout time.Duration, name string, args ...string) (string, int, error) {
		if slices.Contains(args, word) {
			n.Add(1)
		}
		return run(ctx, timeout, name, args...)
	}
}

// Red when Read fetches, live or not.
func TestReadDoesNotFetch(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	var fetches atomic.Int32
	f.deps.Run = countingRun("fetch", &fetches)
	mustRead(t, f, false)
	mustRead(t, f, true)
	if n := fetches.Load(); n != 0 {
		t.Errorf("Read fetched %d times, want 0", n)
	}
}

// Red when a repository without a checkout loses its host rows or gets no reason.
func TestReadUnavailableRepoGivesReason(t *testing.T) {
	t.Parallel()
	d := Deps{Forge: &fakeForge{}, HostTOML: writeHost(t, 0o600)}
	s, err := Read(context.Background(), d, Repo{Slug: "owner/repo"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if s.Available || s.Reason == "" {
		t.Errorf("Available %v, Reason %q; want unavailable with a reason", s.Available, s.Reason)
	}
	if r := row(t, s, LayerHost, "dispatch.slots"); r.Active == nil {
		t.Errorf("host row = %+v, want its value", r)
	}
	for _, r := range s.Rows {
		if r.Layer != LayerHost {
			t.Errorf("row %s %s on a repository without a checkout", r.Layer, r.Key)
		}
	}
}

// Red when Set on host.toml needs a checkout, or returns no rows.
func TestSetHostWorksWithoutCheckout(t *testing.T) {
	t.Parallel()
	path := writeHost(t, 0o600)
	s, err := Set(context.Background(), Deps{HostTOML: path}, Repo{Slug: "owner/repo"}, LayerHost, "dispatch.slots", 3, false)
	if err != nil {
		t.Fatal(err)
	}
	if r := row(t, s, LayerHost, "dispatch.slots"); r.Active != int64(3) {
		t.Errorf("row = %+v, want active 3", r)
	}
}

// Red when Read runs the pack proof itself, or reports a proof it never saw as passed.
func TestReadReportsPackProof(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	var inits atomic.Int32
	f.deps.initRun = func(o initcmd.Options) int { inits.Add(1); return initcmd.Run(o) }
	f.deps.Status = &StatusCache{}
	if s := mustRead(t, f, false); s.Branch.PackOK || s.Branch.PackReason != "" {
		t.Errorf("without a cache entry: Branch = %+v, want PackOK unknown", s.Branch)
	}
	f.deps.Status.Put("owner/repo", Cached{PackReason: "differs"})
	if s := mustRead(t, f, false); s.Branch.PackOK || s.Branch.PackReason != "differs" {
		t.Errorf("Branch = %+v, want the cached reason", s.Branch)
	}
	f.deps.Status.Put("owner/repo", Cached{PackOK: true})
	if s := mustRead(t, f, false); !s.Branch.PackOK {
		t.Errorf("Branch = %+v, want PackOK", s.Branch)
	}
	if n := inits.Load(); n != 0 {
		t.Errorf("Read ran init %d times, want 0", n)
	}
}

// snapshot is every file below dir with its content, plus the index of the worktree.
func snapshot(t *testing.T, f *fixture) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(f.wt(), func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		out[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(f.root, ".git", "worktrees", "settings-serve", "index")
	b, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	out[index] = string(b)
	return out
}

// Red when Read without live calls the forge, runs init or writes the worktree.
func TestReadNotLiveRunsNoInitNoForgeWritesNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	before := snapshot(t, f)
	var inits atomic.Int32
	f.deps.initRun = func(o initcmd.Options) int { inits.Add(1); return initcmd.Run(o) }
	f.forge.calls.Store(0)
	mustRead(t, f, false)
	if n := inits.Load(); n != 0 {
		t.Errorf("init ran %d times, want 0", n)
	}
	if n := f.forge.calls.Load(); n != 0 {
		t.Errorf("forge called %d times, want 0", n)
	}
	after := snapshot(t, f)
	for p, b := range before {
		if after[p] != b {
			t.Errorf("%s changed", p)
		}
	}
	if len(after) != len(before) {
		t.Errorf("%d files before, %d after", len(before), len(after))
	}
}

// Red when Read live does not ask the forge, skips the proof or keeps the old time.
func TestReadLiveAsksForgeAndProves(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	f.deps.Status = &StatusCache{}
	f.forge.setBranchPRs(forge.PR{Number: 9, State: "OPEN", HeadRef: roundA, URL: "https://x/9"})
	s := mustRead(t, f, true)
	if s.Branch.PR == nil || s.Branch.PR.Number != 9 || s.Branch.PR.URL != "https://x/9" {
		t.Errorf("PR = %+v, want #9", s.Branch.PR)
	}
	if !s.Branch.PackOK || !s.CheckedAt.Equal(fixedNow) {
		t.Errorf("Branch = %+v, CheckedAt %v; want PackOK at %v", s.Branch, s.CheckedAt, fixedNow)
	}
	if r := row(t, s, LayerProject, "project.language"); r.State != "pr-open" {
		t.Errorf("row = %+v, want pr-open", r)
	}
	f.mustBeClean(f.wt())
}

// Red when Read live waits for or ignores the lock: a held lock skips the proof and keeps the
// cached outcome.
func TestReadLiveLockHeldSkipsProof(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	f.deps.Status.Put("owner/repo", Cached{PackReason: "old"})
	lock, err := flock.TryLock(f.wt() + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	var inits atomic.Int32
	f.deps.initRun = func(o initcmd.Options) int { inits.Add(1); return initcmd.Run(o) }
	s := mustRead(t, f, true)
	if n := inits.Load(); n != 0 || s.Branch.PackReason != "old" {
		t.Errorf("inits %d, Branch %+v; want no proof and the old reason", n, s.Branch)
	}
}

// Red when a differing pack in a live Read leaves the worktree changed.
func TestReadLiveDifferingPackRestores(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	firstRound(t, f)
	f.deps.Packs = differingPacks(t)
	s := mustRead(t, f, true)
	if s.Branch.PackOK || !strings.Contains(s.Branch.PackReason, "/lighthouse-upgrade") {
		t.Errorf("Branch = %+v, want a failed proof", s.Branch)
	}
	f.mustBeClean(f.wt())
}
