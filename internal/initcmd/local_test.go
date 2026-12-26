package initcmd

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/created"
	"github.com/CorneeldH/lighthouse/internal/localinstall"
	"github.com/CorneeldH/lighthouse/internal/packs"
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
	for _, bad := range []string{"COULD NOT CHECK", "commit", "ignored by git", "warning: .claude", agentsMDPath} {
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
	root := committedRepo(t, map[string]string{agentsMDPath: agents})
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
	if b := read(t, root, agentsMDPath); b != agents {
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
	r := run(t, root, "", all(realCore, strict, localOpt))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	for _, p := range []string{".github", ".gitlab", ".gitleaks.toml", projectconfig.DefaultGlossaryPath, projectconfig.DefaultLabelsPath, ".gitignore", ".gitattributes", agentsMDPath, "CLAUDE.md"} {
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
	root := committedRepo(t, map[string]string{agentsMDPath: agents})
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
	if got := read(t, root, agentsMDPath); got != agents {
		t.Errorf("AGENTS.md changed:\n%s", got)
	}
}

// Class: filesystem plus cli-output. At risk: a refusal that names only part of the tracked
// paths, so the user needs a second run to see the rest, or a write before the refusal.
func TestLocalRefusesTrackedPathsInOneList(t *testing.T) {
	root := committedRepo(t, map[string]string{
		"lighthouse.toml":               "level = \"light\"\n",
		".claude/hooks/lighthouse/g.sh": "#!/bin/bash\necho theirs\n",
	})
	r := run(t, root, "", localOpt)
	if r.code == 0 {
		t.Fatal("want a refusal, got exit 0")
	}
	for _, p := range []string{"lighthouse.toml", ".claude/hooks/lighthouse/g.sh"} {
		if !strings.Contains(r.err, p) {
			t.Errorf("stderr %q does not name %s", r.err, p)
		}
	}
	if got := gitStatus(t, root); got != "" {
		t.Errorf("git status after the refusal:\n%s", got)
	}
}

// Class: cli-output. At risk: an explicit seed flag dropped without a word, so the user thinks
// the labels or direction documents were set up.
func TestLocalRefusesSeedFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		mod  func(*Options)
		want string
	}{
		{"labels", func(o *Options) { o.Labels = true }, "--labels is not available with --local"},
		{"create-labels", func(o *Options) { o.Labels, o.CreateLabels = true, true }, "--labels is not available with --local"},
		{"direction", func(o *Options) { o.Direction = true }, "--direction is not available with --local"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := committedRepo(t, nil)
			r := run(t, root, "", all(localOpt, tc.mod))
			if r.code == 0 || !strings.Contains(r.err, tc.want) {
				t.Fatalf("rc %d, stderr %q; want %q", r.code, r.err, tc.want)
			}
			if got := gitStatus(t, root); got != "" || exists(root, "lighthouse.toml") {
				t.Errorf("a refused run wrote files:\n%s", got)
			}
		})
	}
	t.Run("upgrade of a local install", func(t *testing.T) {
		root := committedRepo(t, nil)
		if r := run(t, root, "", localOpt); r.code != 0 {
			t.Fatalf("local init: rc %d\n%s", r.code, r.err)
		}
		r := run(t, root, "", all(upgrade, yes, func(o *Options) { o.Direction = true }))
		if r.code == 0 || !strings.Contains(r.err, "--direction is not available with --local") {
			t.Fatalf("rc %d, stderr %q", r.code, r.err)
		}
	})
}

// Class: filesystem. At risk: CLAUDE.local.md hiding the AGENTS.md of the project (Claude Code
// reads AGENTS.md only without a CLAUDE.md or CLAUDE.local.md), an import where a CLAUDE.md
// already exists, or an import that changes on every --upgrade.
func TestLocalImportsAgentsMD(t *testing.T) {
	const agents = "# Project rules\n"
	for _, tc := range []struct {
		name       string
		files      map[string]string
		wantImport bool
	}{
		{"AGENTS.md only", map[string]string{agentsMDPath: agents}, true},
		{"with CLAUDE.md", map[string]string{agentsMDPath: agents, "CLAUDE.md": "# Ours\n"}, false},
		{"with .claude/CLAUDE.md", map[string]string{agentsMDPath: agents, ".claude/CLAUDE.md": "# Ours\n"}, false},
		{"no AGENTS.md", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := committedRepo(t, tc.files)
			if r := run(t, root, "", localOpt); r.code != 0 {
				t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
			}
			wantAgentsImport(t, read(t, root, "CLAUDE.local.md"), tc.wantImport)
			wantUpgradeNoChanges(t, root)
			if tc.files[agentsMDPath] != "" && read(t, root, agentsMDPath) != agents {
				t.Error("AGENTS.md changed")
			}
		})
	}
}

// wantAgentsImport fails t unless the core block of got holds the AGENTS.md import exactly when
// want, and got holds it at most once.
func wantAgentsImport(t *testing.T, got string, want bool) {
	t.Helper()
	begin, end := strings.Index(got, "<!-- lighthouse:begin core -->"), strings.Index(got, "<!-- lighthouse:end core -->")
	if begin < 0 || end < begin {
		t.Fatalf("no core block:\n%s", got)
	}
	if has := hasLine([]byte(got[begin:end]), "@AGENTS.md"); has != want {
		t.Errorf("@AGENTS.md in the block = %v, want %v:\n%s", has, want, got)
	}
	if strings.Count(got, "@AGENTS.md") > 1 {
		t.Errorf("more than one import:\n%s", got)
	}
}

// wantUpgradeNoChanges fails t unless --upgrade --yes without the flag prints only `No changes.`
// and leaves git status clean.
func wantUpgradeNoChanges(t *testing.T, root string) {
	t.Helper()
	if r := run(t, root, "", all(upgrade, yes)); r.code != 0 || r.out != "No changes.\n" {
		t.Errorf("upgrade: rc %d out %q err %q", r.code, r.out, r.err)
	}
	if got := gitStatus(t, root); got != "" {
		t.Errorf("git status after upgrade:\n%s", got)
	}
}

// Class: filesystem. At risk: a write that fails halfway leaving the files it did write
// visible in git status, because the exclude block comes only after the files.
func TestLocalExcludeBeforeFiles(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes into a read-only directory")
	}
	root := committedRepo(t, nil)
	locked := filepath.Join(root, ".lighthouse", "scripts")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	r := run(t, root, "", localOpt)
	if r.code == 0 {
		t.Fatalf("want a failed write, got exit 0\n%s", r.out)
	}
	if !exists(root, ".claude/hooks/lighthouse/g.sh") {
		t.Fatal("the run failed before any file was written; the test proves nothing")
	}
	if got := gitStatus(t, root); got != "" {
		t.Errorf("git status after a partial write:\n%s", got)
	}
}

// Class: filesystem. At risk: an --upgrade without changes that leaves a lost exclude block
// lost, so every local file shows in git status.
func TestLocalUpgradeRestoresExclude(t *testing.T) {
	root := committedRepo(t, nil)
	if r := run(t, root, "", localOpt); r.code != 0 {
		t.Fatalf("local init: rc %d\n%s", r.code, r.err)
	}
	write(t, root, ".git/info/exclude", "# mine\n")
	if gitStatus(t, root) == "" {
		t.Fatal("removing the block shows nothing; the test proves nothing")
	}
	wantUpgradeNoChanges(t, root)
	if got := read(t, root, ".git/info/exclude"); !strings.HasPrefix(got, "# mine\n") {
		t.Errorf("own line lost:\n%s", got)
	}
}

// excludeText is info/exclude of root, "" when it does not exist.
func excludeText(t *testing.T, root string) string {
	t.Helper()
	b, err := os.ReadFile(excludeFile(t, root))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

// Class: filesystem. At risk: uninstall that leaves the exclude block, a lighthouse block or
// key in the local files, deletes a file with user content, or keeps one that init created and
// is empty now.
func TestUninstallLocalRestoresExcludeAndLocalFiles(t *testing.T) {
	t.Run("user content stays", func(t *testing.T) {
		root := committedRepo(t, nil)
		writeExclude(t, root, "# mine\n*.swp\n")
		write(t, root, localinstall.Instructions, "# Mine\n\nOwn text.\n")
		write(t, root, localinstall.Settings, "{\n  \"env\": {\n    \"MINE\": \"1\"\n  }\n}\n")
		exBefore := excludeText(t, root)
		mdBefore := read(t, root, localinstall.Instructions)
		setBefore := read(t, root, localinstall.Settings)
		if r := run(t, root, "", localOpt); r.code != 0 {
			t.Fatalf("init: rc %d\n%s", r.code, r.err)
		}
		if r := runUninstall(t, root); r.code != 0 {
			t.Fatalf("uninstall: rc %d\n%s\n%s", r.code, r.out, r.err)
		}
		if got := excludeText(t, root); got != exBefore {
			t.Errorf("info/exclude = %q, want %q", got, exBefore)
		}
		if got := read(t, root, localinstall.Instructions); strings.TrimSpace(got) != strings.TrimSpace(mdBefore) {
			t.Errorf("CLAUDE.local.md = %q, want %q", got, mdBefore)
		}
		var gotSet, wantSet any
		if err := json.Unmarshal([]byte(read(t, root, localinstall.Settings)), &gotSet); err != nil {
			t.Fatal(err)
		}
		_ = json.Unmarshal([]byte(setBefore), &wantSet)
		if !reflect.DeepEqual(gotSet, wantSet) {
			t.Errorf("settings.local.json = %v, want %v", gotSet, wantSet)
		}
	})
	t.Run("files init created go", func(t *testing.T) {
		root := committedRepo(t, nil)
		if r := run(t, root, "", localOpt); r.code != 0 {
			t.Fatalf("init: rc %d\n%s", r.code, r.err)
		}
		if r := runUninstall(t, root); r.code != 0 {
			t.Fatalf("uninstall: rc %d\n%s\n%s", r.code, r.out, r.err)
		}
		for _, rel := range []string{localinstall.Instructions, localinstall.Settings, configPath} {
			if exists(root, rel) {
				t.Errorf("%s survived", rel)
			}
		}
		if got := excludeText(t, root); strings.Contains(got, "lighthouse") {
			t.Errorf("info/exclude keeps lighthouse lines:\n%s", got)
		}
		if got := gitStatus(t, root); got != "" {
			t.Errorf("git status after uninstall:\n%s", got)
		}
	})
}

// Class: filesystem. At risk: local uninstall that edits the tracked settings.json or
// CLAUDE.md/AGENTS.md: it reverts a "language" it finds there, which init wrote in the local file.
func TestUninstallLocalLeavesTrackedFiles(t *testing.T) {
	const shared = "{\n  \"language\": \"dutch\"\n}\n"
	root := committedRepo(t, map[string]string{
		settingsPath: shared,
		agentsMDPath: "# Rules\n",
		"CLAUDE.md":  "# Claude\n",
	})
	write(t, root, configPath, "[project]\nlanguage = \"nl\"\n")
	if r := run(t, root, "", localOpt); r.code != 0 {
		t.Fatalf("init: rc %d\n%s", r.code, r.err)
	}
	if !strings.Contains(read(t, root, localinstall.Settings), `"language"`) {
		t.Fatal("init wrote no language key into settings.local.json; the test proves nothing")
	}
	if r := runUninstall(t, root); r.code != 0 {
		t.Fatalf("uninstall: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if got := read(t, root, settingsPath); got != shared {
		t.Errorf("tracked settings.json changed:\n%s", got)
	}
	if got := read(t, root, agentsMDPath); got != "# Rules\n" {
		t.Errorf("AGENTS.md changed:\n%s", got)
	}
	if got := read(t, root, "CLAUDE.md"); got != "# Claude\n" {
		t.Errorf("CLAUDE.md changed:\n%s", got)
	}
	if exists(root, localinstall.Settings) {
		t.Errorf("settings.local.json survived:\n%s", read(t, root, localinstall.Settings))
	}
}

// Class: cli-output plus filesystem. At risk: a kept runtime directory that is silently visible
// in git status after uninstall, or an exclude block that stays.
func TestUninstallLocalRemovesBlockNotesKept(t *testing.T) {
	root := committedRepo(t, nil)
	if r := run(t, root, "", localOpt); r.code != 0 {
		t.Fatalf("init: rc %d\n%s", r.code, r.err)
	}
	write(t, root, ".lighthouse/work/x", "x\n")
	r := runUninstall(t, root)
	if r.code != 0 {
		t.Fatalf("uninstall: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if got := excludeText(t, root); strings.Contains(got, "lighthouse") {
		t.Errorf("info/exclude keeps the block:\n%s", got)
	}
	want := "kept: .lighthouse/work (runtime state, not installed by init); untracked now visible in git status"
	if !strings.Contains(r.err, want) {
		t.Errorf("stderr lacks %q:\n%s", want, r.err)
	}
	if got := gitStatus(t, root); got != "?? .lighthouse/work/x\n" {
		t.Errorf("git status = %q, want only .lighthouse/work/x", got)
	}
}

// Class: cli-output. At risk: the local warning leaking into a normal uninstall.
func TestUninstallNormalKeptLineHasNoLocalWarning(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", yes); r.code != 0 {
		t.Fatalf("init: %d %s", r.code, r.err)
	}
	write(t, root, ".lighthouse/work/x", "x\n")
	r := runUninstall(t, root)
	if strings.Contains(r.err, "visible in git status") || !strings.Contains(r.err, "kept: .lighthouse/work") {
		t.Errorf("stderr:\n%s", r.err)
	}
}

// Class: filesystem. At risk: a local install whose lighthouse.toml is gone is uninstalled as a
// normal one: the tracked settings.json changes and the exclude block and local hooks stay.
func TestUninstallLocalWithoutConfigStaysLocal(t *testing.T) {
	const shared = "{\n  \"language\": \"dutch\"\n}\n"
	root := committedRepo(t, map[string]string{settingsPath: shared})
	writeExclude(t, root, "# mine\n*.swp\n")
	exBefore := excludeText(t, root)
	write(t, root, configPath, "[project]\nlanguage = \"nl\"\n")
	if r := run(t, root, "", localOpt); r.code != 0 {
		t.Fatalf("init: rc %d\n%s", r.code, r.err)
	}
	if err := os.Remove(filepath.Join(root, configPath)); err != nil {
		t.Fatal(err)
	}
	if r := runUninstall(t, root); r.code != 0 {
		t.Fatalf("uninstall: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if got := read(t, root, settingsPath); got != shared {
		t.Errorf("tracked settings.json changed:\n%s", got)
	}
	if got := excludeText(t, root); got != exBefore {
		t.Errorf("info/exclude = %q, want %q", got, exBefore)
	}
	if exists(root, localinstall.Settings) || exists(root, localinstall.Instructions) {
		t.Error("local files survived")
	}
}

// Class: filesystem. At risk: `--upgrade --force` after the key is removed converts a local
// install into a normal one that writes the tracked files.
func TestUpgradeLocalWithoutConfigStaysLocal(t *testing.T) {
	root := committedRepo(t, nil)
	if r := run(t, root, "", localOpt); r.code != 0 {
		t.Fatalf("init: rc %d\n%s", r.code, r.err)
	}
	if err := os.Remove(filepath.Join(root, configPath)); err != nil {
		t.Fatal(err)
	}
	run(t, root, "", func(o *Options) { o.Upgrade, o.Yes, o.Force = true, true, true })
	for _, rel := range []string{settingsPath, "AGENTS.md", ".gitignore"} {
		if exists(root, rel) {
			t.Errorf("%s written by a run that must stay local", rel)
		}
	}
}

// Class: cli-output. At risk: the "local: skipped" line on stdout of a run that is refused
// afterwards, so the user reads a report of an install that never happened.
func TestLocalRefusalPrintsNoSkipLine(t *testing.T) {
	root := committedRepo(t, map[string]string{configPath: "level = \"light\"\n"})
	r := run(t, root, "", localOpt)
	if r.code == 0 {
		t.Fatal("want a refusal")
	}
	if strings.Contains(r.out, "local: skipped") {
		t.Errorf("stdout of a refused run:\n%s", r.out)
	}
}

// Class: filesystem. At risk: a unit path read as a git glob, so a pattern-like path matches
// (or misses) tracked files it does not name.
func TestRefuseTrackedIsLiteral(t *testing.T) {
	root := committedRepo(t, map[string]string{"ab": "x\n", "a*": "x\n"})
	err := refuseTracked(root, []string{"a*"})
	if err == nil || !strings.Contains(err.Error(), "a*") || strings.Contains(err.Error(), "ab") {
		t.Errorf("err = %v, want only a* named", err)
	}
}

// Class: filesystem. At risk: one exclude line per file under .lighthouse/ next to the directory rule.
func TestExcludeCollapsesLighthouseDir(t *testing.T) {
	units := []packs.Unit{{Kind: packs.KindFile, Path: ".lighthouse/components.toml"}, {Kind: packs.KindFile, Path: ".lighthouse/scripts/a.py"}}
	for _, p := range excludePaths(units, nil) {
		if strings.HasPrefix(p, "/.lighthouse/") && p != "/.lighthouse/" && p != "/.lighthouse/work/" {
			t.Errorf("exclude keeps %s next to /.lighthouse/", p)
		}
	}
}

// runCore runs init in dir with the real core pack, level strict and mods.
func runCore(t *testing.T, dir string, mods ...func(*Options)) result {
	t.Helper()
	return run(t, dir, "", all(append([]func(*Options){realCore, strict}, mods...)...))
}

// localWithWorktree gives a local install in a committed main checkout and a fresh linked
// worktree of it (the files a local install adds are ignored, so the worktree lacks them).
const noChangesOut = "No changes.\n"

const statusInWorktree = "git status in worktree:\n%s"

func localWithWorktree(t *testing.T) (main, wt string) {
	t.Helper()
	main = committedRepo(t, nil)
	if r := runCore(t, main, localOpt); r.code != 0 {
		t.Fatalf("local init: %d %s", r.code, r.err)
	}
	return main, addWorktree(t, main)
}

// addWorktree adds a linked worktree on a new branch to main and returns its resolved path.
func addWorktree(t *testing.T, main string) string {
	t.Helper()
	wt := filepath.Join(t.TempDir(), "wt")
	gitIn(t, main, "worktree", "add", "-q", "-b", "feature", wt)
	if r, err := filepath.EvalSymlinks(wt); err == nil {
		wt = r
	}
	return wt
}

// Class: filesystem plus git. At risk: a fresh worktree of a local install that has no hooks,
// skills or blocks (ignored files never reach a worktree), or that shows them in git status.
func TestLocalWorktreeInstallsMissingFiles(t *testing.T) {
	main, wt := localWithWorktree(t)
	for _, rel := range []string{configPath, localinstall.Settings, localinstall.Instructions} {
		if exists(wt, rel) {
			t.Fatalf("precondition: a fresh worktree has %s", rel)
		}
	}
	r := runCore(t, wt, yes)
	if r.code != 0 {
		t.Fatalf("init in worktree: rc %d out %q err %q", r.code, r.out, r.err)
	}
	for _, rel := range []string{configPath, localinstall.Settings, localinstall.Instructions, ".claude/hooks/lighthouse/run.sh"} {
		if !exists(wt, rel) {
			t.Errorf("worktree lacks %s", rel)
		}
	}
	if got := gitStatus(t, wt); got != "" {
		t.Errorf(statusInWorktree, got)
	}
	a, _ := os.ReadFile(filepath.Join(main, configPath))
	b, _ := os.ReadFile(filepath.Join(wt, configPath))
	if string(a) != string(b) {
		t.Errorf("lighthouse.toml differs from the main checkout:\n%s\n---\n%s", a, b)
	}
}

// Class: filesystem plus git. At risk: --upgrade in a fresh worktree failing with a conflict
// over every missing file, block, hook and permission; or forgiving a block edited by hand.
func TestLocalWorktreeUpgradeNoConflict(t *testing.T) {
	_, wt := localWithWorktree(t)
	up := func() result { return runCore(t, wt, upgrade, yes) }
	first, second := up(), up()
	if first.code != 0 || second.code != 0 || second.out != noChangesOut {
		t.Errorf("upgrades: %+v then %+v", first, second)
	}
	if got := gitStatus(t, wt); len(got) > 0 {
		t.Errorf(statusInWorktree, got)
	}

	// A block edited by hand in the worktree stays a conflict.
	p := filepath.Join(wt, localinstall.Instructions)
	b, _ := os.ReadFile(p)
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), "lighthouse", "lighthousX", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := up(); r.code == 0 {
		t.Errorf("a hand-edited block must stay a conflict, got rc 0: %q", r.out)
	}
}

// Class: filesystem plus git. At risk: the worktree step touching a worktree of a normal
// install, which has no ignored files and so needs nothing.
func TestLocalWorktreeOfNormalInstallUnchanged(t *testing.T) {
	main := committedRepo(t, nil)
	if r := run(t, main, "", yes); r.code != 0 {
		t.Fatalf("init: %d %s", r.code, r.err)
	}
	wt := addWorktree(t, main)
	r := run(t, wt, "", yes)
	if r.code != 0 {
		t.Fatalf("init in worktree: rc %d err %q", r.code, r.err)
	}
	if exists(wt, localinstall.Instructions) || exists(wt, localinstall.Settings) || strings.Contains(r.out, "local:") {
		t.Errorf("a worktree of a normal install got local files or a local report: %q", r.out)
	}
}

// Class: filesystem plus git. At risk: the main checkout, after an uninstall, taking the local
// install of a linked worktree as its own and copying its files in.
func TestLocalSeedSkipsMainCheckout(t *testing.T) {
	main, wt := localWithWorktree(t)
	if r := runCore(t, wt, yes); r.code != 0 {
		t.Fatalf("worktree init: rc %d err %q", r.code, r.err)
	}
	if r := runUninstall(t, main, realPacks); r.code != 0 {
		t.Fatalf("uninstall: rc %d err %q", r.code, r.err)
	}
	if o, err := seedWorktree(Options{Dir: main, Out: &strings.Builder{}}); err != nil || o.Upgrade || exists(main, configPath) {
		t.Errorf("seedWorktree in the main checkout: upgrade %v, err %v, lighthouse.toml %v", o.Upgrade, err, exists(main, configPath))
	}
}
