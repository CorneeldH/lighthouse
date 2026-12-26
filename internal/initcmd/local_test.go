package initcmd

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/created"
	"github.com/CorneeldH/lighthouse/internal/projectconfig"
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

// committedRepo is newRepo with one commit holding files, and origin set to a GitHub repo, so
// that init proposes [forge] and warns about no missing remote.
func committedRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := newRepo(t)
	gitIn(t, root, "remote", "add", "origin", "https://github.com/o/r.git")
	if len(files) == 0 {
		files = map[string]string{"README.md": "x\n"}
	}
	for rel, content := range files {
		write(t, root, rel, content)
	}
	gitIn(t, root, "add", ".")
	gitIn(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "x")
	return root
}

func gitStatus(t *testing.T, root string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "status", "--porcelain", "--untracked-files=all").Output()
	if err != nil {
		t.Fatalf("git status: %v", err)
	}
	return string(out)
}

// Class: cli-output plus filesystem. At risk: a local install that shows any path in git status,
// or warns on stderr about ignored files that a local install ignores on purpose.
func TestLocalInitLeavesGitStatusClean(t *testing.T) {
	root := committedRepo(t, nil)
	r := run(t, root, "", all(realCore, strict, localOpt))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if got := gitStatus(t, root); got != "" {
		t.Errorf("git status --porcelain after init --local:\n%s", got)
	}
	// What stays on stderr is about the machine (host.toml, the pre-push block), not the files.
	for _, bad := range []string{"COULD NOT CHECK", "commit", "ignored by git", "warning: .claude", "AGENTS.md"} {
		if strings.Contains(r.err, bad) {
			t.Errorf("stderr names %q:\n%s", bad, r.err)
		}
	}
	if !exists(root, ".claude/hooks/lighthouse/run.sh") {
		t.Error("hook scripts not installed")
	}
}

// Class: filesystem. At risk: the instruction blocks landing in AGENTS.md or CLAUDE.md of the
// project, or the own lines of CLAUDE.local.md getting lost.
func TestLocalBlocksInCLAUDELocal(t *testing.T) {
	const agents = "# Project rules\n\n- theirs\n"
	root := committedRepo(t, map[string]string{"AGENTS.md": agents})
	write(t, root, "CLAUDE.local.md", "# Mine\n\n- keep me\n")
	if r := run(t, root, "", localOpt); r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	got := read(t, root, "CLAUDE.local.md")
	for _, want := range []string{"# Mine\n\n- keep me\n", "<!-- lighthouse:begin core -->", "- rule", "<!-- lighthouse:end core -->"} {
		if !strings.Contains(got, want) {
			t.Errorf("CLAUDE.local.md lacks %q:\n%s", want, got)
		}
	}
	if b := read(t, root, "AGENTS.md"); b != agents {
		t.Errorf("AGENTS.md changed:\n%s", b)
	}
	if exists(root, "CLAUDE.md") {
		t.Error("CLAUDE.md written by a local install")
	}
	if got := gitStatus(t, root); got != "" {
		t.Errorf("git status:\n%s", got)
	}
}

// Class: filesystem. At risk: keys of the own settings.local.json lost, or the project's
// settings.json touched.
func TestLocalSettingsLocalKeepsUserKeys(t *testing.T) {
	const shared = "{\n  \"env\": {\n    \"SHARED\": \"1\"\n  }\n}\n"
	root := committedRepo(t, map[string]string{".claude/settings.json": shared})
	write(t, root, ".claude/settings.local.json", `{"env": {"MINE": "1"}, "permissions": {"allow": ["Bash(make:*)"]}}`)
	if r := run(t, root, "", localOpt); r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	got := read(t, root, ".claude/settings.local.json")
	for _, want := range []string{`"MINE": "1"`, `"Bash(make:*)"`, ".claude/hooks/lighthouse/g.sh"} {
		if !strings.Contains(got, want) {
			t.Errorf("settings.local.json lacks %s:\n%s", want, got)
		}
	}
	if b := read(t, root, ".claude/settings.json"); b != shared {
		t.Errorf("settings.json changed:\n%s", b)
	}
}

// Class: filesystem plus cli-output. At risk: a local install that seeds project files or
// installs workflows, which would show in git status or run on the forge of someone else.
func TestLocalSkipsSeedsAndWorkflows(t *testing.T) {
	root := committedRepo(t, nil)
	r := run(t, root, "", all(realCore, strict, localOpt, func(o *Options) { o.Labels, o.Direction = true, true }))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	for _, p := range []string{".github", ".gitlab", ".gitleaks.toml", projectconfig.DefaultGlossaryPath, projectconfig.DefaultLabelsPath, ".gitignore", ".gitattributes", "AGENTS.md", "CLAUDE.md"} {
		if exists(root, p) {
			t.Errorf("%s written by a local install", p)
		}
	}
	if !strings.Contains(r.out, "local: skipped workflows, seeds (") {
		t.Errorf("stdout lacks the skip line:\n%s", r.out)
	}
	cfg := read(t, root, "lighthouse.toml")
	for _, key := range []string{"glossary =", "strategy =", "labels ="} {
		if strings.Contains(cfg, key) {
			t.Errorf("lighthouse.toml points at a seed that was not written (%s):\n%s", key, cfg)
		}
	}
}

// Class: filesystem. At risk: hook registrations written to settings.json, the file of the
// project, instead of settings.local.json.
func TestLocalHooksRegisteredInSettingsLocal(t *testing.T) {
	root := committedRepo(t, nil)
	if r := run(t, root, "", localOpt); r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if exists(root, ".claude/settings.json") {
		t.Error("settings.json written by a local install")
	}
	got := read(t, root, ".claude/settings.local.json")
	if !strings.Contains(got, `"PreToolUse"`) || !strings.Contains(got, ".claude/hooks/lighthouse/g.sh") {
		t.Errorf("settings.local.json lacks the hook registration:\n%s", got)
	}
}

// Class: cli-output. At risk: --upgrade without the flag reading AGENTS.md and settings.json, so
// it sees every block, hook and permission as missing (a conflict or a rewrite).
func TestLocalThenUpgradeNoChanges(t *testing.T) {
	root := committedRepo(t, nil)
	if r := run(t, root, "", all(realCore, strict, localOpt)); r.code != 0 {
		t.Fatalf("local init: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	r := run(t, root, "", all(realCore, upgrade, yes))
	if r.code != 0 || r.out != "No changes.\n" {
		t.Fatalf("upgrade: rc %d\nout %q\nerr %q", r.code, r.out, r.err)
	}
	if got := gitStatus(t, root); got != "" {
		t.Errorf("git status after upgrade:\n%s", got)
	}
}

// Class: external call. At risk: a local install reading or setting the security settings of a
// forge it does not own, or writing the dependency review workflow.
func TestLocalPublicGitHubRepoWritesNoWorkflow(t *testing.T) {
	root := committedRepo(t, nil)
	f := &fakeSecurityForge{state: securityState("public", off, off, off)}
	op := &opener{}
	r := run(t, root, "y\n", all(reviewPacks, withSecurityForge(f, op), func(o *Options) { o.Local = true }))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if exists(root, dependencyReviewPath) {
		t.Errorf("%s written by a local install", dependencyReviewPath)
	}
	if f.reads != 0 || len(f.enabled) != 0 || len(op.repos) != 0 {
		t.Errorf("forge touched: reads %d, enabled %v, opened %v", f.reads, f.enabled, op.repos)
	}
	if strings.Contains(r.out, blockHead) {
		t.Errorf("security block proposed:\n%s", r.out)
	}
}

// Class: filesystem. At risk: a tracked path that only the plan knows (a unit file) written over,
// so that git status shows it as modified.
func TestLocalRefusesTrackedUnitPath(t *testing.T) {
	root := committedRepo(t, map[string]string{".claude/hooks/lighthouse/g.sh": "#!/bin/bash\necho theirs\n"})
	r := run(t, root, "", localOpt)
	if r.code == 0 || !strings.Contains(r.err, ".claude/hooks/lighthouse/g.sh") {
		t.Fatalf("rc %d, stderr %q; want a refusal naming the tracked hook", r.code, r.err)
	}
	if got := gitStatus(t, root); got != "" {
		t.Errorf("git status after the refusal:\n%s", got)
	}
}

// Class: filesystem. At risk: the exclude block missing a path the local install wrote, or
// created.toml not recording the exclude lines and the local files for uninstall.
func TestLocalRecordsExcludeAndLocalFiles(t *testing.T) {
	root := committedRepo(t, nil)
	if r := run(t, root, "", localOpt); r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	c, found, err := created.Read(root)
	if err != nil || !found {
		t.Fatalf("created.toml: found %v, %v", found, err)
	}
	wantAll(t, "local_files", c.LocalFiles, "CLAUDE.local.md", ".claude/settings.local.json")
	wantAll(t, "exclude_lines", c.ExcludeLines, "/lighthouse.toml", "/.lighthouse/", "/.claude/worktrees/", "/.lighthouse/work/")
	if !slices.Equal(c.Files, []string{"lighthouse.toml"}) {
		t.Errorf("files = %v, want [lighthouse.toml]", c.Files)
	}
	ex := read(t, root, ".git/info/exclude")
	if !strings.Contains(ex, "# lighthouse:begin\n") || !strings.Contains(ex, "/CLAUDE.local.md\n") {
		t.Errorf("info/exclude lacks the block:\n%s", ex)
	}
}

// wantAll fails t for each of want that list lacks.
func wantAll(t *testing.T, name string, list []string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !slices.Contains(list, w) {
			t.Errorf("%s %v lacks %s", name, list, w)
		}
	}
}

// Class: filesystem. At risk: uninstall of a local install reading AGENTS.md and settings.json, so
// the blocks in CLAUDE.local.md and the hooks in settings.local.json stay behind.
func TestUninstallLocalReadsLocalFiles(t *testing.T) {
	const agents = "# Project rules\n"
	root := committedRepo(t, map[string]string{"AGENTS.md": agents})
	write(t, root, "CLAUDE.local.md", "# Mine\n")
	write(t, root, ".claude/settings.local.json", `{"env": {"MINE": "1"}}`)
	if r := run(t, root, "", localOpt); r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if r := runUninstall(t, root); r.code != 0 {
		t.Fatalf("uninstall: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if got := read(t, root, "CLAUDE.local.md"); strings.Contains(got, "lighthouse:begin") {
		t.Errorf("CLAUDE.local.md keeps a lighthouse block:\n%s", got)
	}
	if got := read(t, root, ".claude/settings.local.json"); strings.Contains(got, "hooks/lighthouse") {
		t.Errorf("settings.local.json keeps a lighthouse hook:\n%s", got)
	}
	if got := read(t, root, "AGENTS.md"); got != agents {
		t.Errorf("AGENTS.md changed:\n%s", got)
	}
}
