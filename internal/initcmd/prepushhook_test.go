package initcmd

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/secretscan"
	"github.com/CorneeldH/lighthouse/internal/sensitiverefs"
)

const (
	entireHook        = "#!/bin/sh\nentire hooks git pre-push \"$1\"\n"
	blockInstalled    = "secret-scan block installed\n"
	blockRemoved      = "secret-scan block removed\n"
	blockPrefix       = "secret-scan block"
	hooksPathNotice   = "COULD NOT CHECK — core.hooksPath is set; the secret scan is not installed"
	legacyHookContent = "#!/bin/sh\n" +
		"# >>> lighthouse secret scan (tools/hooks/install.sh) >>>\n" +
		"\"$_lh_scan\" \"$@\" || exit 1\n" +
		"# <<< lighthouse secret scan <<<\n" +
		"entire hooks git pre-push \"$1\"\n"
)

func level(name string) func(*Options) { return func(o *Options) { o.Level = name } }

// prePushPath is the pre-push hook in the git dir of the main checkout root.
func prePushPath(root string) string { return filepath.Join(root, ".git", "hooks", "pre-push") }

func readHook(t *testing.T, root string) string {
	t.Helper()
	b, err := os.ReadFile(prePushPath(root))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeHook(t *testing.T, root, content string) {
	t.Helper()
	p := prePushPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

// Red when init writes no block at standard, writes it without the exec bit, or reports on stdout.
func TestInitInstallsSecretScanBlock(t *testing.T) {
	root := newRepo(t)
	r := mustRun(t, root, all(yes, realPacks, level("standard")))
	hook := readHook(t, root)
	if !secretscan.Has(hook) || !strings.HasPrefix(hook, "#!/bin/sh\n"+secretscan.BlockBegin) {
		t.Fatalf("pre-push = %q", hook)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(prePushPath(root))
		if err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("mode %v err %v", info, err)
		}
	}
	if !strings.Contains(r.err, blockInstalled) {
		t.Errorf("stderr = %q", r.err)
	}
	if strings.Contains(r.out, "secret-scan block") {
		t.Errorf("stdout names the block: %q", r.out)
	}
}

// Red when the stand off of light still writes a block or seeds .gitleaks.toml.
func TestInitLightWritesNoBlock(t *testing.T) {
	root := newRepo(t)
	r := mustRun(t, root, all(yes, realPacks, level("light")))
	if exists(root, ".git/hooks/pre-push") {
		t.Errorf("pre-push written at light: %q", readHook(t, root))
	}
	if exists(root, ".gitleaks.toml") {
		t.Error(".gitleaks.toml seeded at light")
	}
	if strings.Contains(r.err, blockPrefix) {
		t.Errorf("stderr = %q", r.err)
	}
}

// Red when switching to a level where secret-scan is off leaves the block, or touches the rest.
func TestInitRemovesBlockWhenStandOff(t *testing.T) {
	root := newRepo(t)
	writeHook(t, root, entireHook)
	mustRun(t, root, all(yes, realPacks, level("standard")))
	if !secretscan.Has(readHook(t, root)) {
		t.Fatal("no block after standard")
	}
	r := mustRun(t, root, all(yes, realPacks, upgrade, level("light")))
	if got := readHook(t, root); got != entireHook {
		t.Errorf("pre-push = %q, want %q", got, entireHook)
	}
	if !strings.Contains(r.err, blockRemoved) {
		t.Errorf("stderr = %q", r.err)
	}
}

// Red when stand off leaves the legacy block of the former install script, which points to a removed script.
func TestInitRemovesLegacyBlockWhenStandOff(t *testing.T) {
	root := newRepo(t)
	writeHook(t, root, legacyHookContent)
	r := mustRun(t, root, all(yes, realPacks, level("light")))
	if got := readHook(t, root); got != entireHook {
		t.Errorf("pre-push = %q, want %q", got, entireHook)
	}
	if !strings.Contains(r.err, blockRemoved) {
		t.Errorf("stderr = %q", r.err)
	}
}

// Red when a no-op upgrade says anything about the secret-scan block on stderr.
func TestReconcilePrePushUnchangedIsSilent(t *testing.T) {
	root := newRepo(t)
	mustRun(t, root, all(yes, realPacks, level("standard")))
	r := mustRun(t, root, all(realPacks, upgrade))
	if strings.Contains(r.err, blockPrefix) {
		t.Errorf("unchanged upgrade wrote %q", r.err)
	}
}

// Red when a no-op upgrade rewrites the hook, or prints anything but `No changes.` on stdout.
func TestInitBlockIsIdempotentAndSilentOnStdout(t *testing.T) {
	root := newRepo(t)
	writeHook(t, root, legacyHookContent)
	mustRun(t, root, all(yes, realPacks, level("standard")))
	mustRun(t, root, all(yes, realPacks, upgrade))
	before := readHook(t, root)
	if secretscan.HasLegacy(before) || strings.Count(before, secretscan.BlockBegin) != 1 {
		t.Fatalf("pre-push = %q", before)
	}
	r := mustRun(t, root, all(realPacks, upgrade))
	if r.out != "No changes.\n" {
		t.Errorf("stdout = %q", r.out)
	}
	if got := readHook(t, root); got != before {
		t.Errorf("pre-push changed:\n%q\nwant\n%q", got, before)
	}
	if strings.Contains(r.err, blockPrefix) {
		t.Errorf("stderr = %q", r.err)
	}
}

// Red when a declined or unconfirmed run still writes the block.
func TestInitDeclinedWritesNoBlock(t *testing.T) {
	for _, in := range []string{"n\n", ""} {
		root := newRepo(t)
		r := run(t, root, in, all(realPacks, level("standard")))
		if r.code != 1 {
			t.Fatalf("input %q: rc %d\n%s", in, r.code, r.err)
		}
		if exists(root, ".git/hooks/pre-push") || strings.Contains(r.err, blockPrefix) {
			t.Errorf("input %q: pre-push exists %v, stderr %q", in, exists(root, ".git/hooks/pre-push"), r.err)
		}
	}
}

// Red when init writes a block git does not read, writes into the hooksPath directory, or stays silent.
func TestInitHooksPathSetWritesNoBlock(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "config", "core.hooksPath", ".husky")
	r := mustRun(t, root, all(yes, realPacks, level("standard")))
	if exists(root, ".git/hooks/pre-push") || exists(root, ".husky/pre-push") {
		t.Error("block written although core.hooksPath is set")
	}
	if !strings.Contains(r.err, hooksPathNotice) {
		t.Errorf("stderr = %q", r.err)
	}
}

// Red when init in a linked worktree writes to the worktree's own git dir instead of the common one.
func TestInitInWorktreeWritesToCommonGitDir(t *testing.T) {
	main := newRepo(t)
	gitIn(t, main, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "init")
	wt := filepath.Join(t.TempDir(), "wt with space")
	gitIn(t, main, "worktree", "add", "-q", "-b", "side", wt)
	mustRun(t, wt, all(yes, realPacks, level("standard")))
	if !secretscan.Has(readHook(t, main)) {
		t.Error("no block in the common git dir")
	}
	if exists(main, ".git/worktrees/wt with space/hooks/pre-push") {
		t.Error("block written into the worktree's git dir")
	}
}

// Red when .gitleaks.toml is not seeded at stand on, is overwritten when present, or enters the manifest.
func TestInitSeedsGitleaksTomlOnlyWhenMissing(t *testing.T) {
	root := newRepo(t)
	mustRun(t, root, all(yes, realPacks, level("standard")))
	got := read(t, root, ".gitleaks.toml")
	if !strings.HasSuffix(got, secretscan.DefaultConfig) || !strings.HasPrefix(got, "# ") || !strings.Contains(got, "secret-scan.md in the lighthouse documentation") {
		t.Errorf(".gitleaks.toml = %q", got)
	}
	if strings.Contains(read(t, root, manifest.Path), "gitleaks") {
		t.Error(".gitleaks.toml is in the manifest")
	}
	const own = "[extend]\nuseDefault = true\n\n[allowlist]\npaths = ['''x''']\n"
	write(t, root, ".gitleaks.toml", own)
	mustRun(t, root, all(yes, realPacks, upgrade, force))
	if got := read(t, root, ".gitleaks.toml"); got != own {
		t.Errorf("existing .gitleaks.toml changed: %q", got)
	}
}

// Red when uninstall leaves the block, or takes the rest of pre-push with it.
func TestUninstallRemovesOnlyTheBlock(t *testing.T) {
	root := newRepo(t)
	writeHook(t, root, entireHook)
	mustRun(t, root, all(yes, realPacks, level("standard")))
	r := runUninstall(t, root)
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if got := readHook(t, root); got != entireHook {
		t.Errorf("pre-push = %q, want %q", got, entireHook)
	}
	if !strings.Contains(r.err, blockRemoved) {
		t.Errorf("stderr = %q", r.err)
	}
}

// Red when removing the block leaves a pre-push of only the shebang init itself added.
func TestInitRemovesPrePushItCreatedWhenStandOff(t *testing.T) {
	root := newRepo(t)
	mustRun(t, root, all(yes, realPacks, level("standard")))
	mustRun(t, root, all(yes, realPacks, upgrade, level("light")))
	if exists(root, ".git/hooks/pre-push") {
		t.Errorf("pre-push left behind: %q", readHook(t, root))
	}
}

// Red when packs without the block template (an older pack/ of another branch) touch the shared pre-push hook or
// seed .gitleaks.toml or .sensitive-refs.toml: the scan is not applicable there, not off.
func TestInitWithoutTemplateLeavesPrePushAlone(t *testing.T) {
	block, err := secretscan.Template()
	if err != nil {
		t.Fatal(err)
	}
	for name, hook := range map[string]string{
		"block":  secretscan.Upsert(entireHook, block),
		"legacy": legacyHookContent,
	} {
		root := newRepo(t)
		writeHook(t, root, hook)
		r := mustRun(t, root, yes) // testPacks: no core/scripts/secret-scan-block.sh
		if got := readHook(t, root); got != hook {
			t.Errorf("%s: pre-push changed:\n%q\nwant\n%q", name, got, hook)
		}
		if exists(root, ".gitleaks.toml") {
			t.Errorf("%s: .gitleaks.toml seeded without the template", name)
		}
		if exists(root, ".sensitive-refs.toml") {
			t.Errorf("%s: .sensitive-refs.toml seeded without the template", name)
		}
		if strings.Contains(r.err, blockPrefix) {
			t.Errorf("%s: stderr = %q", name, r.err)
		}
	}
}

// Red when the block is installed only for secret-scan: with vuln-scan on and secret-scan off it must stay, and
// no .gitleaks.toml is seeded for the scan that is off.
func TestPrePushBlockInstalledWhenOnlyVulnScanOn(t *testing.T) {
	root := newRepo(t)
	write(t, root, "lighthouse.toml", "[components]\nsecret-scan = \"off\"\nvuln-scan = \"on\"\n")
	r := mustRun(t, root, all(yes, realPacks, level("light")))
	if !secretscan.Has(readHook(t, root)) {
		t.Errorf("no block with vuln-scan on: %q", r.err)
	}
	if !strings.Contains(r.err, blockInstalled) {
		t.Errorf("stderr = %q", r.err)
	}
	if exists(root, ".gitleaks.toml") {
		t.Error(".gitleaks.toml seeded although secret-scan is off")
	}
}

// Red when the block stays, or init stays silent about removing it, with both scans off.
func TestPrePushBlockRemovedWhenBothOff(t *testing.T) {
	root := newRepo(t)
	mustRun(t, root, all(yes, realPacks, level("standard")))
	if !secretscan.Has(readHook(t, root)) {
		t.Fatal("no block at standard")
	}
	write(t, root, "lighthouse.toml", "[components]\nsecret-scan = \"off\"\nvuln-scan = \"off\"\n")
	r := mustRun(t, root, all(yes, realPacks, upgrade))
	if exists(root, ".git/hooks/pre-push") && secretscan.Has(readHook(t, root)) {
		t.Error("block still there with both scans off")
	}
	if !strings.Contains(r.err, blockRemoved) {
		t.Errorf("stderr = %q", r.err)
	}
}

// The components of the shared pre-push block.
const (
	ssComp = "secret-scan"
	vsComp = "vuln-scan"
	srComp = "sensitive-refs"
)

// sensitiveRefsCall is the line of the block that runs the sensitive-refs check.
const sensitiveRefsCall = `"$_lh_bin" sensitive-refs check --pre-push`

// Red when .sensitive-refs.toml is not seeded with sensitive-refs on, is overwritten when present (also with
// --force), or enters the manifest.
func TestSensitiveRefsPlan_SeedsOnce(t *testing.T) {
	root := newRepo(t)
	write(t, root, "lighthouse.toml", "[components]\nsensitive-refs = \"on\"\n")
	mustRun(t, root, all(yes, realPacks, level("standard")))
	got := read(t, root, ".sensitive-refs.toml")
	if !strings.HasSuffix(got, sensitiverefs.SeedConfig) || !strings.Contains(got, "sensitive-refs.md in the lighthouse documentation") {
		t.Errorf(".sensitive-refs.toml = %q", got)
	}
	if strings.Contains(read(t, root, manifest.Path), "sensitive-refs.toml") {
		t.Error(".sensitive-refs.toml is in the manifest")
	}
	const own = "[[rules]]\nid = \"own\"\nregex = '''x'''\n"
	write(t, root, ".sensitive-refs.toml", own)
	mustRun(t, root, all(yes, realPacks, upgrade, force))
	if got := read(t, root, ".sensitive-refs.toml"); got != own {
		t.Errorf("existing .sensitive-refs.toml changed: %q", got)
	}
}

// Red when sensitive-refs alone does not turn the block on, the block does not call it, or a scan that is off gets
// its config seeded.
func TestBlock_RunsSensitiveRefsWhenOnlyItIsOn(t *testing.T) {
	root := newRepo(t)
	write(t, root, "lighthouse.toml", "[components]\nsecret-scan = \"off\"\nvuln-scan = \"off\"\nsensitive-refs = \"on\"\n")
	r := mustRun(t, root, all(yes, realPacks, level("light")))
	hook := readHook(t, root)
	if !secretscan.Has(hook) || !strings.Contains(hook, sensitiveRefsCall) {
		t.Errorf("pre-push = %q\nstderr %q", hook, r.err)
	}
	if exists(root, ".gitleaks.toml") {
		t.Error(".gitleaks.toml seeded although secret-scan is off")
	}
	if !exists(root, ".sensitive-refs.toml") {
		t.Error(".sensitive-refs.toml not seeded with sensitive-refs on")
	}
}

// Red when the block of a repo with sensitive-refs off calls it, or differs from the block without the section:
// with the component off, push behaves as before.
func TestBlock_NoSensitiveRefsCallWhenOff(t *testing.T) {
	root := newRepo(t)
	mustRun(t, root, all(yes, realPacks, level("standard")))
	tpl, err := secretscan.Template()
	if err != nil {
		t.Fatal(err)
	}
	off, _ := secretscan.Render(tpl, false)
	if got, want := readHook(t, root), secretscan.Upsert("", off); got != want {
		t.Errorf("pre-push =\n%s\nwant\n%s", got, want)
	}
	if exists(root, ".sensitive-refs.toml") {
		t.Error(".sensitive-refs.toml seeded with sensitive-refs off")
	}
}

// Red when a component no level names counts as on for the block: only a stand on that the packs name adds the
// call, so packs that do not know sensitive-refs, or a template without the section, change nothing.
func TestSecretScanSetupSensitiveRefsOnlyWhenNamedOn(t *testing.T) {
	tpl, err := secretscan.Template()
	if err != nil {
		t.Fatal(err)
	}
	off, _ := secretscan.Render(tpl, false)
	for name, tc := range map[string]struct {
		template string
		stands   map[string]levels.Stand
		wantCall bool
	}{
		"named on":   {tpl, map[string]levels.Stand{ssComp: levels.StandOff, vsComp: levels.StandOff, srComp: levels.StandOn}, true},
		"named off":  {tpl, map[string]levels.Stand{srComp: levels.StandOff}, false},
		"not named":  {tpl, map[string]levels.Stand{ssComp: levels.StandOff, vsComp: levels.StandOff}, false},
		"no section": {off, map[string]levels.Stand{srComp: levels.StandOn}, false},
	} {
		s := secretScanSetup(fstest.MapFS{secretScanTemplate: {Data: []byte(tc.template)}}, levels.Resolved{Components: tc.stands})
		if got := strings.Contains(s.template, sensitiveRefsCall); got != tc.wantCall {
			t.Errorf("%s: call in block = %v, want %v", name, got, tc.wantCall)
		}
		if on := s.sensitiveRefs == levels.StandOn; on != tc.wantCall {
			t.Errorf("%s: sensitiveRefs = %q", name, s.sensitiveRefs)
		}
		if wantBlock := tc.wantCall || tc.stands[ssComp] != levels.StandOff; (s.block == levels.StandOn) != wantBlock {
			t.Errorf("%s: block = %q, want on %v", name, s.block, wantBlock)
		}
	}
}
