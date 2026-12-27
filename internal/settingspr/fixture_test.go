package settingspr

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/deps"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/initcmd"
	"github.com/CorneeldH/lighthouse/internal/workplace"
	"github.com/CorneeldH/lighthouse/pack"
)

// fixedNow is the clock of every fixture: branch names are settings/serve-20261221T101112-<hex>.
var fixedNow = time.Date(2026, 12, 21, 10, 11, 12, 0, time.UTC)

// fixture is a repository initialized with the real packs at level standard, committed and
// pushed to a bare origin, with a fake forge and the Deps Set and friends take.
type fixture struct {
	t      *testing.T
	origin string // bare repository
	root   string // the main checkout, a clone of origin
	forge  *fakeForge
	deps   Deps
	repo   Repo

	mu    sync.Mutex
	rands []string // what Deps.Rand hands out, in order; "ffff" when empty
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, origin: filepath.Join(base, "origin.git"), root: filepath.Join(base, "repo"), forge: &fakeForge{}}
	gitT(t, base, "init", "-q", "--bare", "-b", "main", f.origin)
	gitT(t, base, "clone", "-q", f.origin, f.root)
	configIdentity(t, f.root)
	initRepo(t, f.root, filepath.Join(base, "host.toml"))
	skipHooks(t, f.root)
	gitT(t, f.root, "add", "-A")
	gitT(t, f.root, "commit", "-q", "-m", "init")
	gitT(t, f.root, "push", "-q", "origin", "main")
	f.deps = Deps{
		Forge:  f.forge,
		Run:    workplace.ExecRunner(),
		Now:    func() time.Time { return fixedNow },
		Rand:   f.nextRand,
		Status: &StatusCache{},
	}
	f.repo = Repo{Slug: "owner/repo", Root: f.root}
	return f
}

// initRepo runs a first `lighthouse init` at level standard with the real packs.
func initRepo(t *testing.T, root, host string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := initcmd.Run(initcmd.Options{
		Dir: root, Yes: true, Level: "standard", Version: "dev",
		Deps:        deps.Checker{LookPath: func(n string) (string, error) { return "/usr/bin/" + n, nil }, Run: func(string, ...string) error { return nil }},
		HostTOML:    host,
		TailscaleIP: func() (string, error) { return "", errors.New("no tailscale in tests") },
		Hostname:    func() (string, error) { return "box", nil },
		Out:         &out, Err: &errOut,
	})
	if code != 0 {
		t.Fatalf("init: rc %d\n%s\n%s", code, out.String(), errOut.String())
	}
}

func configIdentity(t *testing.T, dir string) {
	t.Helper()
	gitT(t, dir, "config", "user.name", "t")
	gitT(t, dir, "config", "user.email", "t@t")
	gitT(t, dir, "config", "commit.gpgsign", "false")
}

// skipHooks keeps the hook files init wrote but stops git from running them: the pre-push hook
// needs a lighthouse binary, which CI has not on PATH.
func skipHooks(t *testing.T, dir string) {
	t.Helper()
	gitT(t, dir, "config", "core.hooksPath", os.DevNull)
}

func (f *fixture) nextRand() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.rands) == 0 {
		return "ffff"
	}
	r := f.rands[0]
	f.rands = f.rands[1:]
	return r
}

// wt is the settings worktree of the main checkout.
func (f *fixture) wt() string { return filepath.Join(f.root, ".claude", "worktrees", "settings-serve") }

// git runs git in dir and returns its trimmed stdout.
func (f *fixture) git(dir string, args ...string) string {
	f.t.Helper()
	return gitT(f.t, dir, args...)
}

// sha is the commit of ref in the main checkout, "" when ref does not exist.
func (f *fixture) sha(ref string) string {
	f.t.Helper()
	out, err := exec.Command("git", "-C", f.root, "rev-parse", "--verify", "-q", ref).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// originHas reports whether origin has branch.
func (f *fixture) originHas(branch string) bool {
	f.t.Helper()
	return f.git(f.root, "ls-remote", "origin", "refs/heads/"+branch) != ""
}

// clone is another checkout of origin, as another machine has it.
func (f *fixture) clone() string {
	f.t.Helper()
	dir := filepath.Join(f.t.TempDir(), "other")
	gitT(f.t, filepath.Dir(dir), "clone", "-q", f.origin, dir)
	configIdentity(f.t, dir)
	skipHooks(f.t, dir)
	return dir
}

// wtBranch is the branch the settings worktree has checked out.
func (f *fixture) wtBranch() string {
	f.t.Helper()
	return f.git(f.wt(), "symbolic-ref", "--short", "HEAD")
}

// mustBeClean fails when dir has any change or untracked file.
func (f *fixture) mustBeClean(dir string) {
	f.t.Helper()
	if st := f.git(dir, "status", "--porcelain"); st != "" {
		f.t.Fatalf("%s is not clean:\n%s", dir, st)
	}
}

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// readRel is the text of rel in dir.
func readRel(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// differingPacks is the real pack with one installed file changed, as another binary embeds it.
func differingPacks(t *testing.T) fs.FS {
	t.Helper()
	m := fstest.MapFS{}
	err := fs.WalkDir(pack.Files, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		data, err := fs.ReadFile(pack.Files, p)
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		m[p] = &fstest.MapFile{Data: data, Mode: info.Mode()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	run := m["core/hooks/run.sh"]
	run.Data = append(append([]byte{}, run.Data...), []byte("# a newer pack\n")...)
	return m
}

// fakeForge is the forge of the fixture: PullHeads answers heads, BranchPRs answers prs and
// CreatePR records what it gets; every other method panics. calls counts every call.
type fakeForge struct {
	forge.Forge
	mu       sync.Mutex
	heads    []forge.PullHead
	headsErr error
	prs      []forge.PR
	created  []forge.NewPR
	calls    atomic.Int32
}

func (f *fakeForge) PullHeads(context.Context) ([]forge.PullHead, error) {
	f.calls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]forge.PullHead(nil), f.heads...), f.headsErr
}

func (f *fakeForge) BranchPRs(_ context.Context, branch string) ([]forge.PR, error) {
	f.calls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []forge.PR
	for _, pr := range f.prs {
		if pr.HeadRef == branch {
			out = append(out, pr)
		}
	}
	return out, nil
}

// CreatePR records pr and answers it as #42, open.
func (f *fakeForge) CreatePR(_ context.Context, pr forge.NewPR) (forge.PR, error) {
	f.calls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.created = append(f.created, pr)
	return forge.PR{Number: 42, State: "OPEN", HeadRef: pr.Head, URL: "https://forge.example/pr/42"}, nil
}

// setHeads replaces what PullHeads answers.
func (f *fakeForge) setHeads(heads ...forge.PullHead) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heads = heads
}

// setBranchPRs replaces what BranchPRs answers.
func (f *fakeForge) setBranchPRs(prs ...forge.PR) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.prs = prs
}

// createdPRs is every NewPR CreatePR got.
func (f *fakeForge) createdPRs() []forge.NewPR {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]forge.NewPR(nil), f.created...)
}
