package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/deps"
	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/initcmd"
	"github.com/CorneeldH/lighthouse/internal/settingspr"
)

// Classification: these tests fail when `config --all --json` prints another document than
// settingspr.Settings, when `config set|pr|discard` parse a value by another rule, write another
// layer, map a refusal to another exit code or message, or no longer reach settingspr. They
// observe the exit code, stdout and stderr of the command, the files it writes, the branches
// of the repository and what the fake forge receives.

// cliNow is the clock of the settings commands under test.
var cliNow = time.Date(2026, 12, 21, 10, 11, 12, 0, time.UTC)

const (
	cliRound    = "settings/serve-20261221T101112-abcd"
	cliSlug     = "o/r"
	wtSettings  = ".claude/worktrees/settings-serve"
	busyMessage = "settings are being changed elsewhere; try again"
)

// settingsRepo is a repository initialized with the real packs, pushed to a bare origin, with a
// host.toml beside it and a fake forge.
type settingsRepo struct {
	t            *testing.T
	origin, root string
	host         string
	forge        *settingsForge
	opened       int // how often the command opened the forge
	rootErr      error
	forgeErr     error
}

func newSettingsRepo(t *testing.T) *settingsRepo {
	t.Helper()
	isolateGit(t)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &settingsRepo{t: t, origin: filepath.Join(base, "origin.git"), root: filepath.Join(base, "repo"),
		host: filepath.Join(base, hostFile), forge: &settingsForge{}}
	mustGit(t, base, "init", "-q", "--bare", "-b", "main", r.origin)
	mustGit(t, base, "clone", "-q", r.origin, r.root)
	var out, errOut bytes.Buffer
	code := initcmd.Run(initcmd.Options{
		Dir: r.root, Yes: true, Level: "standard", Version: "dev",
		Deps:        deps.Checker{LookPath: func(n string) (string, error) { return "/usr/bin/" + n, nil }, Run: func(string, ...string) error { return nil }},
		HostTOML:    filepath.Join(base, "init-host.toml"),
		TailscaleIP: func() (string, error) { return "", errors.New("no tailscale in tests") },
		Hostname:    func() (string, error) { return "box", nil },
		Out:         &out, Err: &errOut,
	})
	if code != 0 {
		t.Fatalf("init: rc %d\n%s\n%s", code, out.String(), errOut.String())
	}
	// init installs the pre-push hook, which needs a lighthouse binary on PATH: CI has none, and
	// these tests push a fixture, not a change under check.
	mustGit(t, r.root, "config", "core.hooksPath", os.DevNull)
	toml := filepath.Join(r.root, "lighthouse.toml")
	data, err := os.ReadFile(toml)
	if err != nil {
		t.Fatal(err)
	}
	// A local origin names no forge: give the repo its slug, as init does for a GitHub remote.
	data = append(data, []byte("\n[forge]\nrepo = \""+cliSlug+"\"\n")...)
	if err := os.WriteFile(toml, data, 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, r.root, "add", "-A")
	mustGit(t, r.root, "commit", "-q", "-m", "init")
	mustGit(t, r.root, "push", "-q", "origin", "main")
	return r
}

// env is the settingsEnv of the commands: this checkout, the fake forge, the fixed clock and
// round name, and the host.toml beside the checkout.
func (r *settingsRepo) env() *settingsEnv {
	return &settingsEnv{
		root: func() (string, error) { return r.root, r.rootErr },
		open: func(context.Context, string) (forge.Forge, error) {
			r.opened++
			if r.forgeErr != nil {
				return nil, r.forgeErr
			}
			return r.forge, nil
		},
		base: settingspr.Deps{
			Now: func() time.Time { return cliNow }, Rand: func() string { return "abcd" }, HostTOML: r.host,
		},
	}
}

// run runs `lighthouse config args...` with env.
func (r *settingsRepo) run(args ...string) (code int, stdout, stderr string) {
	r.t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.AddCommand(newConfigCommandWith(r.env()))
	root.SetArgs(append([]string{"config"}, args...))
	code = execute(root, &errOut)
	return code, out.String(), errOut.String()
}

// mustRun runs the command and fails unless it exits 0.
func (r *settingsRepo) mustRun(args ...string) string {
	r.t.Helper()
	code, out, errOut := r.run(args...)
	if code != 0 {
		r.t.Fatalf("config %v: rc %d\nstdout %s\nstderr %s", args, code, out, errOut)
	}
	return out
}

// wtTOML is lighthouse.toml of the settings worktree.
func (r *settingsRepo) wtTOML() string {
	r.t.Helper()
	data, err := os.ReadFile(filepath.Join(r.root, wtSettings, "lighthouse.toml"))
	if err != nil {
		r.t.Fatal(err)
	}
	return string(data)
}

func (r *settingsRepo) hostTOML() string {
	data, err := os.ReadFile(r.host)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		r.t.Fatal(err)
	}
	return string(data)
}

// hasBranch reports whether the checkout has the local branch.
func (r *settingsRepo) hasBranch(branch string) bool {
	_, err := gitIn(r.root, "rev-parse", "--verify", "-q", "refs/heads/"+branch)
	return err == nil
}

// settingsForge answers PullHeads with heads and BranchPRs with prs, and records CreatePR as
// #42; every other method panics.
type settingsForge struct {
	forge.Forge
	mu      sync.Mutex
	heads   []forge.PullHead
	prs     []forge.PR
	created []forge.NewPR
}

func (f *settingsForge) PullHeads(context.Context) ([]forge.PullHead, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]forge.PullHead(nil), f.heads...), nil
}

func (f *settingsForge) BranchPRs(_ context.Context, branch string) ([]forge.PR, error) {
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

func (f *settingsForge) CreatePR(_ context.Context, pr forge.NewPR) (forge.PR, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.created = append(f.created, pr)
	return forge.PR{Number: 42, State: "OPEN", HeadRef: pr.Head, URL: "https://forge.example/pr/42"}, nil
}

func findRow(s settingspr.Settings, layer settingspr.Layer, key string) (settingspr.Row, bool) {
	for _, row := range s.Rows {
		if row.Layer == layer && row.Key == key {
			return row, true
		}
	}
	return settingspr.Row{}, false
}

// Red when `config --all --json` prints anything but one settingspr.Settings document, or reads
// without live: a live read sets checked_at to now and shows the PR of the round.
func TestConfigAllJSONEqualsGetSettingsShape(t *testing.T) {
	r := newSettingsRepo(t)
	r.mustRun("set", "project.language", "nl")
	r.forge.prs = []forge.PR{{Number: 7, State: "OPEN", HeadRef: cliRound, URL: "https://forge.example/pr/7"}}

	s := decodeSettingsDoc(t, r.mustRun("--all", "--json"))
	if !s.Available || s.Repo != cliSlug || !s.CheckedAt.Equal(cliNow) {
		t.Errorf("available %v repo %q checked %s, want true, %q, %s", s.Available, s.Repo, s.CheckedAt, cliSlug, cliNow)
	}
	if s.Branch.Name != cliRound || s.Branch.PR == nil || s.Branch.PR.Number != 7 {
		t.Errorf("branch = %+v, want %s with PR 7", s.Branch, cliRound)
	}
	if row, ok := findRow(s, settingspr.LayerProject, "project.language"); !ok || row.Proposed != "nl" {
		t.Errorf("project.language row = %+v, %v; want proposed nl", row, ok)
	}
	if _, ok := findRow(s, settingspr.LayerHost, "dispatch.slots"); !ok {
		t.Error("no host row dispatch.slots")
	}
}

// decodeSettingsDoc decodes out as exactly one settingspr.Settings document, without a field it
// does not know, and fails unless encoding it again gives out back.
func decodeSettingsDoc(t *testing.T, out string) settingspr.Settings {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(out))
	dec.DisallowUnknownFields()
	var s settingspr.Settings
	if err := dec.Decode(&s); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if dec.More() {
		t.Errorf("more than one document:\n%s", out)
	}
	var again bytes.Buffer
	enc := json.NewEncoder(&again)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		t.Fatal(err)
	}
	if out != again.String() {
		t.Errorf("output is not the Settings document:\n got %s\nwant %s", out, again.String())
	}
	return s
}

// Red when --all prints without --json or with a key: the only read side is the whole document.
func TestConfigAllNeedsJSONAlone(t *testing.T) {
	r := newSettingsRepo(t)
	for _, args := range [][]string{{"--all"}, {"--all", "--json", "forge.repo"}} {
		code, out, errOut := r.run(args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "--all") {
			t.Errorf("config %v = (%d, %q, %q), want rc 2 naming --all", args, code, out, errOut)
		}
	}
}

// Red when a str/choice value is parsed as TOML, or a list value is not.
func TestConfigSetStrPlainAndListLiteral(t *testing.T) {
	r := newSettingsRepo(t)

	out := r.mustRun("set", "project.language", "nl")
	if want := "lighthouse.toml: project.language = nl on " + cliRound; !strings.Contains(out, want) {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	r.mustRun("set", "worktree_audit.protected_refs", `["main", "dev"]`)
	r.mustRun("set", "level", "strict")

	got := r.wtTOML()
	for _, want := range []string{`language = "nl"`, `protected_refs = ["main", "dev"]`, `level = "strict"`} {
		if !strings.Contains(got, want) {
			t.Errorf("worktree lighthouse.toml lacks %q:\n%s", want, got)
		}
	}
	log := mustGit(t, r.root, "log", "--format=%(trailers:key=Lighthouse-Setting,valueonly)", cliRound)
	if !strings.Contains(log, "stand level=") || !strings.Contains(log, "lighthouse.toml project.language=") {
		t.Errorf("trailers do not name the stand and lighthouse.toml layers:\n%s", log)
	}

	code, _, errOut := r.run("set", "worktree_audit.protected_refs", "main")
	if code != 1 || !strings.Contains(errOut, "worktree_audit.protected_refs") || !strings.Contains(errOut, "TOML") {
		t.Errorf("bare text for a list = (%d, %q), want rc 1 naming the key and TOML", code, errOut)
	}
}

// Red when --host writes lighthouse.toml, needs a checkout or a forge, or writes a key that is
// never editable.
func TestConfigSetHost(t *testing.T) {
	r := newSettingsRepo(t)
	r.rootErr = errors.New("not a git repository")

	if out := r.mustRun("set", "--host", "dispatch.slots", "3"); out != "host.toml: dispatch.slots = 3\n" {
		t.Errorf("stdout = %q", out)
	}
	// Outside the allowlist of the UI, but its CLI hint names this command.
	r.mustRun("set", "--host", "dispatch.repos", `["/srv/a"]`)
	host := r.hostTOML()
	for _, want := range []string{"slots = 3", `repos = ["/srv/a"]`} {
		if !strings.Contains(host, want) {
			t.Errorf("host.toml lacks %q:\n%s", want, host)
		}
	}
	if r.opened != 0 {
		t.Errorf("the forge was opened %d times, want 0", r.opened)
	}

	code, out, errOut := r.run("set", "--host", "dispatch.answer_permissions", "true")
	if code != 1 || out != "" || !strings.Contains(errOut, "config set: ") || !strings.Contains(errOut, "decides who may answer a run") {
		t.Errorf("forbidden key = (%d, %q, %q), want rc 1 with the reason", code, out, errOut)
	}
	if after := r.hostTOML(); after != host {
		t.Errorf("host.toml changed by a refused set:\n%s", after)
	}
}

// Red when --unset keeps the key, or takes a value.
func TestConfigSetUnset(t *testing.T) {
	r := newSettingsRepo(t)
	r.mustRun("set", "--host", "dispatch.slots", "3")
	if out := r.mustRun("set", "--host", "--unset", "dispatch.slots"); out != "host.toml: dispatch.slots unset\n" {
		t.Errorf("stdout = %q", out)
	}
	if strings.Contains(r.hostTOML(), "slots") {
		t.Errorf("host.toml keeps slots:\n%s", r.hostTOML())
	}

	r.mustRun("set", "project.language", "nl")
	r.mustRun("set", "--unset", "project.language")
	if strings.Contains(r.wtTOML(), `language = "nl"`) {
		t.Errorf("worktree keeps language:\n%s", r.wtTOML())
	}

	if code, _, _ := r.run("set", "--unset", "project.language", "nl"); code != 2 {
		t.Errorf("--unset with a value: rc %d, want 2", code)
	}
	if code, _, _ := r.run("set", "project.language"); code != 2 {
		t.Errorf("set without a value: rc %d, want 2", code)
	}
}

// Red when a held lock is not a clear refusal of its own: exit 1 and the busy message.
func TestConfigSetBusyLockClearError(t *testing.T) {
	r := newSettingsRepo(t)
	lockPath := filepath.Join(r.root, ".claude", "worktrees", "settings-serve.lock")
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		t.Fatal(err)
	}
	lock, err := flock.TryLock(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = flock.Release(lock) }()

	for _, args := range [][]string{{"set", "project.language", "nl"}, {"pr"}, {"discard"}} {
		code, out, errOut := r.run(args...)
		want := "config " + args[0] + ": " + busyMessage + "\n"
		if code != 1 || out != "" || errOut != want {
			t.Errorf("config %v = (%d, %q, %q), want (1, \"\", %q)", args, code, out, errOut, want)
		}
	}

	hostLock, err := flock.TryLock(r.host + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = flock.Release(hostLock) }()
	code, _, errOut := r.run("set", "--host", "dispatch.slots", "3")
	if code != 1 || !strings.Contains(errOut, busyMessage) {
		t.Errorf("host lock held = (%d, %q), want rc 1 with %q", code, errOut, busyMessage)
	}
}

// Red when `config pr` does not open the PR through CreatePR, or `config discard` throws away a
// round with an open PR, or keeps a round without one.
func TestConfigPrAndDiscard(t *testing.T) {
	r := newSettingsRepo(t)
	r.mustRun("set", "project.language", "nl")

	out := r.mustRun("pr")
	if want := "pull request #42: https://forge.example/pr/42\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	if len(r.forge.created) != 1 || r.forge.created[0].Head != cliRound {
		t.Errorf("created = %+v, want one PR from %s", r.forge.created, cliRound)
	}
	if got, _ := gitIn(r.root, "ls-remote", "origin", "refs/heads/"+cliRound); got == "" {
		t.Errorf("%s is not on origin", cliRound)
	}

	checkDiscard(t, r)
}

// checkDiscard runs `config discard` on the round with its PR open, refused, and closed, done.
func checkDiscard(t *testing.T, r *settingsRepo) {
	t.Helper()
	r.forge.heads = []forge.PullHead{{Number: 42, State: "OPEN", HeadRef: cliRound}}
	code, _, errOut := r.run("discard")
	if code != 1 || !strings.Contains(errOut, "close it on the forge") || !r.hasBranch(cliRound) {
		t.Errorf("discard with open PR = (%d, %q), branch kept %v; want rc 1, refused, kept", code, errOut, r.hasBranch(cliRound))
	}

	r.forge.heads = []forge.PullHead{{Number: 42, State: "CLOSED", HeadRef: cliRound}}
	if out := r.mustRun("discard"); out != "discarded the local settings round of "+cliSlug+"\n" {
		t.Errorf("stdout = %q", out)
	}
	if r.hasBranch(cliRound) {
		t.Errorf("%s still exists after discard", cliRound)
	}
	if _, err := os.Stat(filepath.Join(r.root, wtSettings)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the settings worktree still exists: %v", err)
	}
}

// Red when a command that needs the forge runs without one instead of exiting 2 with why.
func TestConfigSettingsWithoutForgeExitsTwo(t *testing.T) {
	r := newSettingsRepo(t)
	r.forgeErr = errors.New("no token for o/r")
	for _, args := range [][]string{{"set", "project.language", "nl"}, {"pr"}, {"discard"}, {"--all", "--json"}} {
		code, out, errOut := r.run(args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "no token for o/r") {
			t.Errorf("config %v = (%d, %q, %q), want rc 2 naming the forge error", args, code, out, errOut)
		}
	}
}

// Red when the subcommands swallow `config <key>` or `config host-check`, or when the parent's
// arbitrary args swallow the subcommands.
func TestConfigKeyAndHostCheckStillWork(t *testing.T) {
	code, out, errOut := runConfig(t, configTOML, "forge.repo")
	if code != 0 || out != "acme/widgets\n" || errOut != "" {
		t.Errorf("config forge.repo = (%d, %q, %q)", code, out, errOut)
	}
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join(t.TempDir(), hostFile))
	if _, _, errOut := runConfig(t, configTOML, "host-check"); !strings.Contains(errOut, "host unknown: no host.toml") {
		t.Errorf("config host-check: stderr %q, want the host-check answer", errOut)
	}
	root := NewRoot(strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{})
	for _, path := range []string{"config set", "config pr", "config discard"} {
		if !commandExists(root, path) {
			t.Errorf("%q is not a command", path)
		}
	}
}
