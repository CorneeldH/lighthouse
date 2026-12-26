package initcmd

import (
	"os/exec"
	"strings"
	"testing"
)

func localOpt(o *Options) { o.Local = true; o.Yes = true }

// Fails when --local installs over a normal install: the manifest of a normal install has no
// [init] local, so the refusal must come before the "already initialized" check.
func TestLocalRefusesNormalInstall(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", yes); r.code != 0 {
		t.Fatalf("normal init: %d %s", r.code, r.err)
	}
	r := run(t, root, "", func(o *Options) { localOpt(o); o.Upgrade = true })
	if r.code == 0 || !strings.Contains(r.err, "lighthouse uninstall") {
		t.Errorf("exit %d, stderr %q; want a refusal naming `lighthouse uninstall`", r.code, r.err)
	}
	r = run(t, root, "", localOpt)
	if r.code == 0 || !strings.Contains(r.err, "lighthouse uninstall") {
		t.Errorf("exit %d, stderr %q; want the local refusal before 'already initialized'", r.code, r.err)
	}
}

// Fails when --local goes on with a path of its own target set tracked in git, or names
// only some of them, or writes anything before refusing.
func TestLocalRefusesTrackedPaths(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".claude/settings.local.json", "{}\n")
	write(t, root, "lighthouse.toml", "level = \"light\"\n")
	gitIn(t, root, "add", ".")
	gitIn(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "x")
	r := run(t, root, "", localOpt)
	if r.code == 0 {
		t.Fatalf("want a refusal, got exit 0")
	}
	for _, p := range []string{".claude/settings.local.json", "lighthouse.toml"} {
		if !strings.Contains(r.err, p) {
			t.Errorf("stderr %q does not name %s", r.err, p)
		}
	}
	out, err := exec.Command("git", "-C", root, "status", "--porcelain").Output()
	if err != nil || len(out) != 0 {
		t.Errorf("git status --porcelain = %q, %v; want empty", out, err)
	}
	if exists(root, ".lighthouse/manifest.toml") {
		t.Error("a refused run wrote the manifest")
	}
}

// Fails when `[init] local = true` is not written by --local, or when --upgrade without the
// flag does not follow it.
func TestUpgradeFollowsConfigLocal(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", localOpt); r.code != 0 {
		t.Fatalf("local init: %d %s", r.code, r.err)
	}
	if got := read(t, root, "lighthouse.toml"); !strings.Contains(got, "[init]") || !strings.Contains(got, "local = true") {
		t.Errorf("lighthouse.toml lacks [init] local = true:\n%s", got)
	}
	o := Options{Dir: root}
	if on, err := localMode(o, root); err != nil || !on {
		t.Errorf("localMode without flag = %v, %v; want true", on, err)
	}
	if r := run(t, root, "", func(o *Options) { o.Upgrade, o.Yes = true, true }); r.code != 0 {
		t.Fatalf("upgrade: %d %s", r.code, r.err)
	}
	if on, _ := localMode(o, root); !on {
		t.Error("localMode false after --upgrade without the flag")
	}
}

// Fails when localMode reads a normal install as local.
func TestLocalModeOffByDefault(t *testing.T) {
	root := newRepo(t)
	if on, err := localMode(Options{}, root); err != nil || on {
		t.Errorf("localMode on an empty repo = %v, %v; want false", on, err)
	}
}
