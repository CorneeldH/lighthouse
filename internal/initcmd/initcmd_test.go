package initcmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CorneeldH/lighthouse/internal/deps"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/packs"
	"github.com/CorneeldH/lighthouse/internal/version"
)

const hooksJSON = `{"hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "${CLAUDE_PLUGIN_ROOT}/hooks/g.sh", "timeout": 15}]}]}}`

func file(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

func testPacks() fstest.MapFS {
	return fstest.MapFS{
		"core/hooks/g.sh":             file("#!/bin/bash\necho g\n"),
		"core/hooks/hooks.json":       file(hooksJSON),
		"core/scripts/a.py":           file("x = 1\n"),
		"core/instructions/AGENTS.md": file("## core\n\n- rule\n"),
		"core/templates/labels.md":    file("# Labels\n\n| `blocked-issue` | x |\n"),
		"core/requires.toml":          file("jq = [\"main-commit-gate\"]\n"),
	}
}

func allPresent() deps.Checker {
	return deps.Checker{
		LookPath: func(name string) (string, error) { return "/usr/bin/" + name, nil },
		Run:      func(string, ...string) error { return nil },
	}
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

type result struct {
	code     int
	out, err string
}

func run(t *testing.T, dir string, in string, mod func(*Options)) result {
	t.Helper()
	var out, errOut bytes.Buffer
	o := Options{
		Dir:         dir,
		Version:     "dev",
		Packs:       testPacks(),
		Deps:        allPresent(),
		In:          strings.NewReader(in),
		Out:         &out,
		Err:         &errOut,
		HostTOML:    hostTOMLFor(t),
		TailscaleIP: func() (string, error) { return "", errors.New("no tailscale in tests") },
		// No test touches the network or a local agentsview.
		ProbeAgentsView: func(context.Context, string) (bool, error) { return false, nil },
		// Nor the user settings or the state directory of the real home.
		ReadUserEnv:        func() (string, string, []string, error) { return "", "", nil, nil },
		ReadUserAttributes: func() (string, error) { return "", nil },
		StateDir:           func() (string, error) { return filepath.Join(t.TempDir(), "dispatch"), nil },
		// No test writes a unit into the real ~/.config/systemd or runs systemctl.
		HasSystemd: func() bool { return false },
	}
	if mod != nil {
		mod(&o)
	}
	code := Run(o)
	return result{code, out.String(), errOut.String()}
}

// hostTOMLFor gives each test one host.toml path outside the repo, so no test ever
// touches ~/.config.
var hostTOMLs = map[string]string{}

func hostTOMLFor(t *testing.T) string {
	if p, ok := hostTOMLs[t.Name()]; ok {
		return p
	}
	p := filepath.Join(t.TempDir(), "host.toml")
	hostTOMLs[t.Name()] = p
	return p
}

func yes(o *Options)     { o.Yes = true }
func upgrade(o *Options) { o.Upgrade = true }

// strict installs everything: a first init picks light, which drops the hooks of the
// language packages.
func strict(o *Options) { o.Level = "strict" }

func read(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, rel))
	return err == nil
}

// snapshot maps every file outside .git to its content and mode.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		snap[rel] = info.Mode().String() + "\n" + string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func sameSnapshot(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func initYes(t *testing.T, root string) {
	t.Helper()
	if r := run(t, root, "", yes); r.code != 0 {
		t.Fatalf("init: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
}

func TestInitFresh(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)

	guard := read(t, root, ".claude/hooks/lighthouse/g.sh")
	if guard != "#!/bin/bash\n# lighthouse: core@dev\necho g\n" {
		t.Fatalf("guard = %q", guard)
	}
	info, _ := os.Stat(filepath.Join(root, ".claude/hooks/lighthouse/g.sh"))
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("mode %o", info.Mode().Perm())
	}
	if !strings.Contains(read(t, root, ".claude/settings.json"), `"command": "\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/lighthouse/g.sh"`) {
		t.Fatalf("settings:\n%s", read(t, root, ".claude/settings.json"))
	}
	if read(t, root, "AGENTS.md") != "<!-- lighthouse:begin core -->\n## core\n\n- rule\n<!-- lighthouse:end core -->\n" {
		t.Fatalf("AGENTS.md = %q", read(t, root, "AGENTS.md"))
	}
	if read(t, root, "CLAUDE.md") != "@AGENTS.md\n" {
		t.Fatalf("CLAUDE.md = %q", read(t, root, "CLAUDE.md"))
	}
	if !strings.Contains(read(t, root, "lighthouse.toml"), "[project]\nlanguage = \"en\"\n") {
		t.Fatalf("lighthouse.toml = %q", read(t, root, "lighthouse.toml"))
	}
	m, err := manifest.Read(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Units) != 4 || m.Version != "dev" || strings.Join(m.Packages, ",") != "core" {
		t.Fatalf("manifest %+v", m)
	}
	for _, e := range m.Units {
		if e.Path == ".claude/hooks/lighthouse/g.sh" && e.SHA256 != manifest.Sum([]byte(guard)) {
			t.Fatal("hash of g.sh does not match the file")
		}
	}
}

func TestInitAsksFirst(t *testing.T) {
	for _, in := range []string{"n\n", "", "nope\n"} {
		root := newRepo(t)
		before := snapshot(t, root)
		r := run(t, root, in, nil)
		if r.code != 1 || !sameSnapshot(before, snapshot(t, root)) {
			t.Fatalf("in %q: rc %d, files changed", in, r.code)
		}
	}
	root := newRepo(t)
	r := run(t, root, "Y\n", nil)
	if r.code != 0 || !exists(root, ".claude/hooks/lighthouse/g.sh") {
		t.Fatalf("rc %d\n%s%s", r.code, r.out, r.err)
	}
	q := strings.Index(r.out, "Apply these changes? [y/N] ")
	if q < 0 || !strings.Contains(r.out[:q], "--- /dev/null") || !strings.Contains(r.out[:q], "+++ b/.claude/hooks/lighthouse/g.sh") {
		t.Fatalf("diff not before the question:\n%s", r.out)
	}
}

func TestInitTwiceRefuses(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	if r := run(t, root, "", yes); r.code != 1 || !strings.Contains(r.err, "--upgrade") {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
}

func TestUpgradeWithoutManifest(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", upgrade); r.code != 1 || !strings.Contains(r.err, "lighthouse init") {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
}

type countingReader struct{ n int }

func (c *countingReader) Read(p []byte) (int, error) { c.n++; return 0, errors.New("must not read") }

func TestUpgradeRightAfterInitIsEmpty(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	before := snapshot(t, root)
	in := &countingReader{}
	r := run(t, root, "", func(o *Options) { o.Upgrade = true; o.In = in })
	if r.code != 0 || r.out != "No changes.\n" || in.n != 0 {
		t.Fatalf("rc %d reads %d out %q err %q", r.code, in.n, r.out, r.err)
	}
	if !sameSnapshot(before, snapshot(t, root)) {
		t.Fatal("files changed")
	}
}

// A fresh init stamps the version of the binary that runs it, and says so: when the stamp
// and a later `lighthouse version` differ (#679), the output names which binary stamped.
func TestInitStampsBinaryVersionAndReportsIt(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", func(o *Options) { o.Yes = true; o.Version = "" })
	if r.code != 0 {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
	want := version.String()
	if got := read(t, root, ".lighthouse/manifest.toml"); !strings.Contains(got, fmt.Sprintf("version = %q", want)) {
		t.Fatalf("manifest does not carry %q:\n%s", want, got)
	}
	if line := "Stamped " + want + " "; !strings.Contains(r.out, line) {
		t.Fatalf("output lacks %q:\n%s", line, r.out)
	}
}

func TestUpgradeRefusesLocalEdit(t *testing.T) {
	edits := map[string]func(t *testing.T, root string){
		"script line": func(t *testing.T, root string) {
			write(t, root, ".claude/hooks/lighthouse/g.sh", read(t, root, ".claude/hooks/lighthouse/g.sh")+"echo LOCAL\n")
		},
		"block line": func(t *testing.T, root string) {
			write(t, root, "AGENTS.md", strings.Replace(read(t, root, "AGENTS.md"), "- rule", "- rule LOCAL", 1))
		},
		"hook timeout": func(t *testing.T, root string) {
			write(t, root, ".claude/settings.json", strings.Replace(read(t, root, ".claude/settings.json"), `"timeout": 15`, `"timeout": 99`, 1))
		},
		"deleted script": func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, ".claude/hooks/lighthouse/g.sh")); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			root := newRepo(t)
			initYes(t, root)
			fresh := snapshot(t, root)
			edit(t, root)
			edited := snapshot(t, root)
			r := run(t, root, "", func(o *Options) { o.Upgrade = true; o.Yes = true })
			if r.code != 1 || !strings.Contains(r.out+r.err, "--force") {
				t.Fatalf("rc %d\n%s%s", r.code, r.out, r.err)
			}
			if name != "deleted script" && !strings.Contains(r.out, "LOCAL") && !strings.Contains(r.out, "99") {
				t.Fatalf("diff does not show the edit:\n%s", r.out)
			}
			if !sameSnapshot(edited, snapshot(t, root)) {
				t.Fatal("refused run changed files")
			}
			r = run(t, root, "", func(o *Options) { o.Upgrade = true; o.Yes = true; o.Force = true })
			if r.code != 0 || !sameSnapshot(fresh, snapshot(t, root)) {
				t.Fatalf("--force did not restore: rc %d\n%s%s", r.code, r.out, r.err)
			}
		})
	}
}

func TestUpgradeFromDevToTag(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	r := run(t, root, "", func(o *Options) { o.Upgrade = true; o.Yes = true; o.Version = "v0.1.0" })
	if r.code != 0 {
		t.Fatalf("rc %d\n%s%s", r.code, r.out, r.err)
	}
	if !strings.Contains(read(t, root, ".claude/hooks/lighthouse/g.sh"), "# lighthouse: core@v0.1.0") {
		t.Fatal("marker not updated")
	}
	if m, _ := manifest.Read(root); m.Version != "v0.1.0" {
		t.Fatalf("manifest version %q", m.Version)
	}
}

func TestUpgradeRemovesDroppedUnit(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	r := run(t, root, "", func(o *Options) {
		o.Upgrade = true
		o.Yes = true
		p := testPacks()
		delete(p, "core/scripts/a.py")
		o.Packs = p
	})
	if r.code != 0 || exists(root, ".lighthouse/scripts/a.py") {
		t.Fatalf("rc %d, a.py still there\n%s%s", r.code, r.out, r.err)
	}
	m, _ := manifest.Read(root)
	for _, e := range m.Units {
		if strings.HasSuffix(e.Path, "a.py") {
			t.Fatal("a.py still in the manifest")
		}
	}
}

type emptiedDirsCase struct {
	before     func(t *testing.T, root string)
	check      func(t *testing.T, root string)
	dropScript bool
}

// withOldUnits adds a unit the next pack no longer has: a skill and a hook helper in a subdir.
func withOldUnits(o *Options) {
	m := testPacks()
	m["core/skills/old/SKILL.md"] = file("---\nname: lighthouse-old\n---\nbody\n")
	m["core/hooks/old/helper.py"] = file("x = 1\n")
	o.Packs = m
}

// wantExists fails with msg when rel is missing under root.
func wantExists(t *testing.T, root, rel, msg string) {
	t.Helper()
	if !exists(root, rel) {
		t.Error(msg)
	}
}

// wantGone fails with msg when rel is still under root.
func wantGone(t *testing.T, root, rel, msg string) {
	t.Helper()
	if exists(root, rel) {
		t.Error(msg)
	}
}

func emptiedDirsCases() map[string]emptiedDirsCase {
	return map[string]emptiedDirsCase{
		"skill_dir": {
			check: func(t *testing.T, root string) {
				for _, rel := range []string{".claude/skills/lighthouse-old", ".agents/skills/lighthouse-old"} {
					if exists(root, rel) {
						t.Errorf("%s still there", rel)
					}
				}
				wantExists(t, root, ".claude/skills", ".claude/skills was removed")
			},
		},
		"hook_subdir": {
			check: func(t *testing.T, root string) {
				wantGone(t, root, ".claude/hooks/lighthouse/old", "hooks/lighthouse/old still there")
				wantExists(t, root, ".claude/hooks/lighthouse/g.sh", "g.sh gone")
			},
		},
		"hook_subdir_with_pycache": {
			before: func(t *testing.T, root string) {
				write(t, root, ".claude/hooks/lighthouse/old/__pycache__/helper.cpython-312.pyc", "x")
			},
			check: func(t *testing.T, root string) {
				wantGone(t, root, ".claude/hooks/lighthouse/old", "hooks/lighthouse/old survives on its __pycache__")
				wantExists(t, root, ".claude/hooks/lighthouse/g.sh", "g.sh gone")
			},
		},
		"keeps_pycache_with_sibling": {
			before: func(t *testing.T, root string) {
				write(t, root, ".claude/hooks/lighthouse/old/__pycache__/helper.cpython-312.pyc", "x")
				write(t, root, ".claude/hooks/lighthouse/old/notes.txt", "mine\n")
			},
			check: func(t *testing.T, root string) {
				wantExists(t, root, ".claude/hooks/lighthouse/old/notes.txt", "sibling file removed")
				wantExists(t, root, ".claude/hooks/lighthouse/old/__pycache__", "__pycache__ removed next to a sibling")
			},
		},
		"keeps_sibling": {
			before: func(t *testing.T, root string) {
				write(t, root, ".claude/skills/lighthouse-old/notes.txt", "mine\n")
			},
			check: func(t *testing.T, root string) {
				wantExists(t, root, ".claude/skills/lighthouse-old/notes.txt", "sibling file removed")
				wantGone(t, root, ".claude/skills/lighthouse-old/SKILL.md", "SKILL.md still there")
			},
		},
		"keeps_preexisting_empty": {
			before: func(t *testing.T, root string) {
				if err := os.MkdirAll(filepath.Join(root, ".claude/skills/empty-own"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
			check: func(t *testing.T, root string) {
				wantExists(t, root, ".claude/skills/empty-own", "preexisting empty dir removed")
			},
		},
		"outside_roots": {
			dropScript: true,
			check: func(t *testing.T, root string) {
				wantExists(t, root, ".lighthouse/scripts", ".lighthouse/scripts removed")
			},
		},
	}
}

// runEmptiedDirsCase installs the old units, applies tc.before, upgrades to packs without them
// and hands the result to tc.check.
func runEmptiedDirsCase(t *testing.T, tc emptiedDirsCase) {
	t.Helper()
	root := newRepo(t)
	if r := run(t, root, "", func(o *Options) { yes(o); withOldUnits(o) }); r.code != 0 {
		t.Fatalf("init: rc %d\n%s%s", r.code, r.out, r.err)
	}
	if tc.before != nil {
		tc.before(t, root)
	}
	r := run(t, root, "", func(o *Options) {
		upgrade(o)
		yes(o)
		p := testPacks()
		if tc.dropScript {
			delete(p, "core/scripts/a.py")
		}
		o.Packs = p
	})
	if r.code != 0 {
		t.Fatalf("upgrade: rc %d\n%s%s", r.code, r.out, r.err)
	}
	tc.check(t, root)
}

func TestUpgradeRemovesEmptiedDirs(t *testing.T) {
	for name, tc := range emptiedDirsCases() {
		t.Run(name, func(t *testing.T) { runEmptiedDirsCase(t, tc) })
	}
}

// seedCoreLib puts back what an older core installed under .lighthouse/lib/: each file on
// disk with seed as its content, and in the manifest with the hash of that content.
func seedCoreLib(t *testing.T, root string, seed map[string]string) {
	t.Helper()
	m, err := manifest.Read(root)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range seed {
		rel := ".lighthouse/lib/lighthouse_lib/" + name
		write(t, root, rel, content)
		units := m.Units[:0]
		for _, e := range m.Units {
			if e.Path != rel {
				units = append(units, e)
			}
		}
		m.Units = append(units, manifest.Entry{
			Kind: packs.KindFile, Path: rel, Package: "core", Version: m.Version,
			SHA256: manifest.Sum([]byte(content)),
		})
	}
	write(t, root, manifest.Path, string(manifest.Encode(m)))
}

func realPacks(o *Options) { o.Packs = nil }

var oldCoreLib = map[string]string{
	"config.py":   "# lighthouse: core@v0.1.0\nKEYS = {}\n",
	"headings.py": "# lighthouse: core@v0.1.0\nHEADINGS = {}\n",
}

func TestUpgradeRemovesCoreLib(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", all(yes, strict, realPacks)); r.code != 0 {
		t.Fatalf("init: rc %d\n%s", r.code, r.err)
	}
	seedCoreLib(t, root, oldCoreLib)
	write(t, root, ".lighthouse/lib/lighthouse_lib/__pycache__/config.cpython-312.pyc", "x")
	r := run(t, root, "", all(upgrade, yes, realPacks))
	if r.code != 0 {
		t.Fatalf("upgrade: rc %d\n%s%s", r.code, r.out, r.err)
	}
	if exists(root, ".lighthouse/lib") {
		t.Fatal(".lighthouse/lib survives the upgrade")
	}
	if !exists(root, ".lighthouse/manifest.toml") {
		t.Fatal(".lighthouse itself was removed")
	}
	if strings.Contains(read(t, root, manifest.Path), "lighthouse_lib") {
		t.Fatal("the manifest still names lighthouse_lib")
	}
}

// With --force a locally changed file under the retired lib still stays, and is still reported.
func TestUpgradeForceKeepsModifiedCoreLib(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", all(yes, strict, realPacks)); r.code != 0 {
		t.Fatalf("init: rc %d\n%s", r.code, r.err)
	}
	seedCoreLib(t, root, oldCoreLib)
	config := ".lighthouse/lib/lighthouse_lib/config.py"
	write(t, root, config, oldCoreLib["config.py"]+"MINE = 1\n")
	r := run(t, root, "", func(o *Options) { upgrade(o); yes(o); realPacks(o); o.Force = true })
	if r.code != 0 {
		t.Fatalf("upgrade --force: rc %d\n%s%s", r.code, r.out, r.err)
	}
	if got := read(t, root, config); got != oldCoreLib["config.py"]+"MINE = 1\n" {
		t.Fatalf("config.py = %q", got)
	}
	if !strings.Contains(r.err, "warning: "+config+" is changed locally;") {
		t.Fatalf("stderr does not report config.py:\n%s", r.err)
	}
}

func TestUpgradeKeepsModifiedCoreLib(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", all(yes, strict, realPacks)); r.code != 0 {
		t.Fatalf("init: rc %d\n%s", r.code, r.err)
	}
	seedCoreLib(t, root, oldCoreLib)
	config := ".lighthouse/lib/lighthouse_lib/config.py"
	write(t, root, config, oldCoreLib["config.py"]+"MINE = 1\n")
	r := run(t, root, "", all(upgrade, yes, realPacks))
	if r.code != 0 {
		t.Fatalf("upgrade: rc %d\n%s%s", r.code, r.out, r.err)
	}
	if got := read(t, root, config); got != oldCoreLib["config.py"]+"MINE = 1\n" {
		t.Fatalf("config.py = %q", got)
	}
	if !strings.Contains(r.err, "warning: "+config+" is changed locally; lighthouse no longer installs it, so it stays as it is and is no longer managed\n") {
		t.Fatalf("stderr does not report config.py:\n%s", r.err)
	}
	if exists(root, ".lighthouse/lib/lighthouse_lib/headings.py") {
		t.Fatal("headings.py survives the upgrade")
	}
	if strings.Contains(read(t, root, manifest.Path), "lighthouse_lib") {
		t.Fatal("the manifest still names lighthouse_lib")
	}
	if r := run(t, root, "", all(upgrade, yes, realPacks)); r.code != 0 || r.out != "No changes.\n" || !exists(root, config) {
		t.Fatalf("second upgrade: rc %d out %q err %q", r.code, r.out, r.err)
	}
}

// The cleanup of the retired lib removes what lighthouse installed and the directories that
// leaves empty, nothing else: a file of the project in the same tree keeps its directories,
// and the scripts next to the lib are untouched.
func TestUpgradeCleanupKeepsProjectFiles(t *testing.T) {
	root := newRepo(t)
	write(t, root, "x.sh", "#!/bin/sh\necho x\n") // a shell script makes the pack install shellcheck-repo.sh
	if r := run(t, root, "", all(yes, strict, realPacks)); r.code != 0 {
		t.Fatalf("init: rc %d\n%s", r.code, r.err)
	}
	seedCoreLib(t, root, oldCoreLib)
	mine := ".lighthouse/lib/lighthouse_lib/notes.txt"
	write(t, root, mine, "mine\n")
	r := run(t, root, "", all(upgrade, yes, realPacks))
	if r.code != 0 {
		t.Fatalf("upgrade: rc %d\n%s%s", r.code, r.out, r.err)
	}
	if got := read(t, root, mine); got != "mine\n" {
		t.Fatalf("the project file under the retired lib = %q", got)
	}
	if exists(root, ".lighthouse/lib/lighthouse_lib/config.py") {
		t.Fatal("config.py survives the upgrade")
	}
	if !exists(root, ".lighthouse/scripts/shellcheck-repo.sh") {
		t.Fatal("shellcheck-repo.sh removed with the core lib")
	}
}

// A file already gone is no removal: the empty directory it leaves is not ours to clean up.
func TestApplyDeleteOfMissingFileKeepsDir(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".claude/skills/lighthouse-old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := apply(root, ".claude/skills/lighthouse-old/SKILL.md", &planned{delete: true}); err != nil {
		t.Fatal(err)
	}
	if !exists(root, ".claude/skills/lighthouse-old") {
		t.Error("dir of an already missing file was removed")
	}
}

// assertNoOldLeftovers fails for every path under .claude and .agents that still names "old".
func assertNoOldLeftovers(t *testing.T, root string) {
	t.Helper()
	for _, top := range []string{".claude", ".agents"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(p string, _ fs.DirEntry, err error) error {
			if rel, _ := filepath.Rel(root, p); err == nil && strings.Contains(rel, "old") {
				t.Errorf("leftover %s", rel)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// assertSettingsRenamed checks settings.json names the new hook and no longer the old one.
func assertSettingsRenamed(t *testing.T, root string) {
	t.Helper()
	if s := read(t, root, ".claude/settings.json"); strings.Contains(s, "old-guard.sh") || !strings.Contains(s, "new-gate.sh") {
		t.Errorf("settings:\n%s", s)
	}
}

func TestUpgradeRenamesUnits(t *testing.T) {
	packsWith := func(skill, hook string) func(*Options) {
		return func(o *Options) {
			m := testPacks()
			delete(m, "core/hooks/g.sh")
			m["core/hooks/hooks.json"] = file(strings.ReplaceAll(hooksJSON, "g.sh", hook))
			m["core/hooks/"+hook] = file("#!/bin/bash\necho " + hook + "\n")
			m["core/skills/"+skill+"/SKILL.md"] = file("---\nname: lighthouse-" + skill + "\n---\nbody\n")
			o.Packs = m
		}
	}
	oldPacks, newPacks := packsWith("old", "old-guard.sh"), packsWith("new", "new-gate.sh")
	setup := func(t *testing.T) string {
		root := newRepo(t)
		if r := run(t, root, "", func(o *Options) { yes(o); oldPacks(o) }); r.code != 0 {
			t.Fatalf("init: rc %d\n%s%s", r.code, r.out, r.err)
		}
		return root
	}
	upgradeNew := func(t *testing.T, root string, force bool) result {
		return run(t, root, "", func(o *Options) { upgrade(o); yes(o); o.Force = force; newPacks(o) })
	}

	t.Run("untouched", func(t *testing.T) {
		root := setup(t)
		if r := upgradeNew(t, root, false); r.code != 0 {
			t.Fatalf("rc %d\n%s%s", r.code, r.out, r.err)
		}
		assertNoOldLeftovers(t, root)
		if strings.Contains(read(t, root, ".lighthouse/manifest.toml"), "old") {
			t.Error("manifest still names old")
		}
		assertSettingsRenamed(t, root)
	})

	t.Run("edited_refused", func(t *testing.T) {
		root := setup(t)
		hook := ".claude/hooks/lighthouse/old-guard.sh"
		write(t, root, hook, read(t, root, hook)+"echo mine\n")
		before := snapshot(t, root)
		r := upgradeNew(t, root, false)
		if r.code != 1 || !strings.Contains(r.out+r.err, "--force") {
			t.Fatalf("rc %d\n%s%s", r.code, r.out, r.err)
		}
		if !sameSnapshot(before, snapshot(t, root)) {
			t.Error("refused run changed files")
		}
		if exists(root, ".claude/hooks/lighthouse/new-gate.sh") {
			t.Error("new-gate.sh written")
		}
	})

	t.Run("edited_forced", func(t *testing.T) {
		root := setup(t)
		hook := ".claude/hooks/lighthouse/old-guard.sh"
		write(t, root, hook, read(t, root, hook)+"echo mine\n")
		if r := upgradeNew(t, root, true); r.code != 0 {
			t.Fatalf("rc %d\n%s%s", r.code, r.out, r.err)
		}
		if exists(root, hook) || !exists(root, ".claude/hooks/lighthouse/new-gate.sh") {
			t.Error("old hook not replaced by new")
		}
		assertSettingsRenamed(t, root)
	})
}

const projectSettings = `{
  "permissions": {
    "allow": ["Bash(ls)"]
  },
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          {
            "type": "command",
            "command": "\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/own.sh"
          }
        ]
      }
    ]
  }
}
`

func TestKeepsProjectContent(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".claude/settings.json", projectSettings)
	write(t, root, ".claude/hooks/own.sh", "#!/bin/sh\n")
	write(t, root, "AGENTS.md", "# Rules\n\nOwn text.\n")
	write(t, root, "CLAUDE.md", "# Claude\n")
	toml := "# own comment\n[controller]\nstate_dir = \"x\"\n"
	write(t, root, "lighthouse.toml", toml)
	r := run(t, root, "", yes)
	if r.code != 0 {
		t.Fatalf("rc %d\n%s%s", r.code, r.out, r.err)
	}
	settings := read(t, root, ".claude/settings.json")
	own := strings.Index(settings, "own.sh")
	lh := strings.Index(settings, "lighthouse/g.sh")
	if own < 0 || lh < own || strings.Count(settings, `"matcher": "Bash"`) != 1 || !strings.HasPrefix(settings, "{\n  \"permissions\"") {
		t.Fatalf("settings:\n%s", settings)
	}
	if !strings.HasPrefix(read(t, root, "AGENTS.md"), "# Rules\n\nOwn text.\n\n<!-- lighthouse:begin core -->") {
		t.Fatalf("AGENTS.md = %q", read(t, root, "AGENTS.md"))
	}
	if read(t, root, "CLAUDE.md") != "# Claude\n" || !strings.Contains(r.err, "@AGENTS.md") {
		t.Fatalf("CLAUDE.md changed or no warning; err %q", r.err)
	}
	if !strings.HasPrefix(read(t, root, "lighthouse.toml"), toml) {
		t.Fatalf("lighthouse.toml = %q", read(t, root, "lighthouse.toml"))
	}
}

func TestFromSubdirectory(t *testing.T) {
	root := newRepo(t)
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := run(t, sub, "", yes); r.code != 0 || !exists(root, ".lighthouse/manifest.toml") || exists(sub, ".lighthouse") {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
}

func TestNotARepo(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	if r := run(t, dir, "", yes); r.code != 1 || !strings.Contains(r.err, "not a git repository") {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
}

func TestCorruptManifest(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".lighthouse/manifest.toml", "version = \n")
	before := snapshot(t, root)
	for _, mod := range []func(*Options){yes, func(o *Options) { o.Upgrade = true; o.Yes = true }} {
		if r := run(t, root, "", mod); r.code != 1 || !sameSnapshot(before, snapshot(t, root)) {
			t.Fatalf("rc %d", r.code)
		}
	}
}

func TestUnparseableSettings(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".claude/settings.json", "{\n  // comment\n}\n")
	before := snapshot(t, root)
	if r := run(t, root, "", yes); r.code != 1 || !sameSnapshot(before, snapshot(t, root)) || !strings.Contains(r.err, "settings.json") {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
}

func TestWarnsMissingScript(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".claude/settings.json", strings.Replace(projectSettings, "own.sh", "gone.sh", 1))
	r := run(t, root, "", yes)
	if r.code != 0 || !strings.Contains(r.err, ".claude/hooks/gone.sh") {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
	if strings.Contains(r.err, "lighthouse/g.sh") {
		t.Fatalf("warned about an installed script: %q", r.err)
	}
}

func TestReportsMissingDeps(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", func(o *Options) {
		o.Yes = true
		o.Deps = deps.Checker{
			LookPath: func(name string) (string, error) {
				if name == "jq" {
					return "", errors.New("no")
				}
				return "/usr/bin/" + name, nil
			},
			Run: func(string, ...string) error { return nil },
		}
	})
	if r.code != 0 || !strings.Contains(r.err, "missing dependency: jq (needed by: main-commit-gate)") || !exists(root, ".lighthouse/manifest.toml") {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
}

func TestInitReportsGhOnlyOnGitHub(t *testing.T) {
	cases := []struct {
		name, config string
		wantGh       bool
	}{
		{"github", "[forge]\nkind = \"github\"\nrepo = \"o/r\"\n", true},
		{"gitlab", "[forge]\nkind = \"gitlab\"\nrepo = \"o/r\"\n", false},
		{"unknown", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := newRepo(t)
			if c.config != "" {
				if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte(c.config), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			packsFS := testPacks()
			packsFS["core/requires.toml"] = file("git = [\"a\"]\n[forge.github]\ngh = [\"fix-pr\"]\n")
			r := run(t, root, "", func(o *Options) {
				o.Yes = true
				o.Packs = packsFS
				o.Deps = deps.Checker{
					LookPath: func(string) (string, error) { return "", errors.New("no") },
					Run:      func(string, ...string) error { return nil },
				}
			})
			if got := strings.Contains(r.err, "missing dependency: gh"); got != c.wantGh {
				t.Fatalf("gh reported = %v, want %v; err %q", got, c.wantGh, r.err)
			}
			if !strings.Contains(r.err, "missing dependency: git") {
				t.Fatalf("git not reported: %q", r.err)
			}
		})
	}
}

func TestNoForgeWithoutGitHubRemote(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", yes)
	if strings.Contains(read(t, root, "lighthouse.toml"), "[forge]") || !strings.Contains(r.err, "[forge]") {
		t.Fatalf("toml %q err %q", read(t, root, "lighthouse.toml"), r.err)
	}
}

func TestForgeFromGitHubRemote(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "remote", "add", "origin", "git@github.com:acme/widgets.git")
	if r := run(t, root, "", yes); r.code != 0 {
		t.Fatal(r.err)
	}
	if !strings.Contains(read(t, root, "lighthouse.toml"), "[forge]\nkind = \"github\"\nrepo = \"acme/widgets\"\n") {
		t.Fatalf("toml %q", read(t, root, "lighthouse.toml"))
	}
}

func TestForgeFromGitLabRemote(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "remote", "add", "origin", "git@gitlab.com:groep/sub/repo.git")
	if r := run(t, root, "", yes); r.code != 0 {
		t.Fatal(r.err)
	}
	got := read(t, root, "lighthouse.toml")
	if !strings.Contains(got, "[forge]\nkind = \"gitlab\"\nrepo = \"groep/sub/repo\"\n") || strings.Contains(got, "host =") {
		t.Fatalf("toml %q", got)
	}
}

func TestForgeFromSelfHostedGitLabFlag(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "remote", "add", "origin", "https://git.example.org/g/s/r")
	r := run(t, root, "", func(o *Options) { o.Yes = true; o.ForgeHosts = []string{"git.example.org"} })
	got := read(t, root, "lighthouse.toml")
	for _, want := range []string{`kind = "gitlab"`, `repo = "g/s/r"`, `host = "git.example.org"`} {
		if r.code != 0 || !strings.Contains(got, want) {
			t.Fatalf("rc %d want %q in %q (%s)", r.code, want, got, r.err)
		}
	}
}

func TestForgeHostFromExistingToml(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "remote", "add", "origin", "git@git.example.org:g/s/r.git")
	write(t, root, "lighthouse.toml", "[forge]\nkind = \"gitlab\"\nhost = \"git.example.org\"\n")
	initYes(t, root)
	r := run(t, root, "", func(o *Options) { o.Upgrade = true; o.Yes = true })
	if got := read(t, root, "lighthouse.toml"); r.code != 0 || !strings.Contains(got, `repo = "g/s/r"`) {
		t.Fatalf("rc %d toml %q err %q", r.code, got, r.err)
	}
}

func TestNoHostIntoGitHubForge(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "remote", "add", "origin", "https://git.example.org/g/r")
	write(t, root, "lighthouse.toml", "[forge]\nkind = \"github\"\nrepo = \"a/b\"\n")
	initYes(t, root)
	r := run(t, root, "", func(o *Options) { o.Upgrade = true; o.Yes = true; o.ForgeHosts = []string{"git.example.org"} })
	if got := read(t, root, "lighthouse.toml"); r.code != 0 || strings.Contains(got, "host =") {
		t.Fatalf("rc %d toml %q err %q", r.code, got, r.err)
	}
}

func TestNoMismatchedForgeProposed(t *testing.T) {
	cases := []struct{ name, existing, remote string }{
		{"github kind, gitlab remote", "[forge]\nkind = \"github\"\n", "git@gitlab.com:g/s/r.git"},
		{"gitlab kind, github remote", "[forge]\nkind = \"gitlab\"\n", "git@github.com:acme/widgets.git"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := newRepo(t)
			gitIn(t, root, "remote", "add", "origin", c.remote)
			write(t, root, "lighthouse.toml", c.existing)
			initYes(t, root)
			r := run(t, root, "", func(o *Options) { o.Upgrade = true; o.Yes = true })
			if got := read(t, root, "lighthouse.toml"); r.code != 0 || strings.Contains(got, "repo =") || strings.Contains(got, "host =") {
				t.Fatalf("rc %d toml %q err %q", r.code, got, r.err)
			}
		})
	}
}

func TestNoForgeForUnknownHost(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "remote", "add", "origin", "git@git.example.org:g/s/r.git")
	r := run(t, root, "", yes)
	if got := read(t, root, "lighthouse.toml"); strings.Contains(got, "[forge]") || !strings.Contains(r.err, "[forge]") {
		t.Fatalf("toml %q err %q", got, r.err)
	}
}

func TestRestoresExecBit(t *testing.T) {
	if !execBits {
		t.Skip("NTFS keeps no exec bits (host-assumptions.md)")
	}
	root := newRepo(t)
	initYes(t, root)
	if err := os.Chmod(filepath.Join(root, ".claude/hooks/lighthouse/g.sh"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := run(t, root, "", func(o *Options) { o.Upgrade = true; o.Yes = true })
	info, _ := os.Stat(filepath.Join(root, ".claude/hooks/lighthouse/g.sh"))
	if r.code != 0 || info.Mode().Perm() != 0o755 {
		t.Fatalf("rc %d mode %o\n%s", r.code, info.Mode().Perm(), r.out)
	}
}

// Without exec bits (NTFS) a hook never looks non-executable: Git Bash runs it anyway, and
// a mode proposal would keep `init --upgrade` from ever being "No changes." (#559).
func TestNoExecBitProposalWithoutExecBits(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	if err := os.Chmod(filepath.Join(root, ".claude/hooks/lighthouse/g.sh"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := execBits
	execBits = false
	t.Cleanup(func() { execBits = old })
	r := run(t, root, "", func(o *Options) { o.Upgrade = true; o.Yes = true })
	if r.code != 0 || strings.Contains(r.out, "mode ") || !strings.Contains(r.out, "No changes.") {
		t.Fatalf("rc %d\nout:\n%s\nerr:\n%s", r.code, r.out, r.err)
	}
}

func TestInitInstallsRealCore(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", func(o *Options) { o.Yes = true; o.Packs = nil })
	if r.code != 0 || !exists(root, ".lighthouse/headings.toml") {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
}

func TestInitProposesRealExpo(t *testing.T) {
	root := newRepo(t)
	write(t, root, "apps/a/package.json", "{\"dependencies\": {\"expo\": \"~1.0.0\"}}\n")
	r := run(t, root, "", func(o *Options) { o.Yes = true; o.Packs = nil })
	if r.code != 0 || !strings.HasPrefix(r.out, "Packages: core, expo (found apps/a/package.json), node (found apps/a/package.json)\n") {
		t.Fatalf("rc %d\nout:\n%s\nerr:\n%s", r.code, r.out, r.err)
	}
	if !exists(root, ".claude/skills/lighthouse-refresh-expo-lockfiles/SKILL.md") || !exists(root, ".agents/skills/lighthouse-refresh-expo-lockfiles/SKILL.md") {
		t.Fatal("skill not installed")
	}
}

func TestInitProposesRealPython(t *testing.T) {
	root := newRepo(t)
	write(t, root, "pyproject.toml", "[project]\nname = \"x\"\n")
	r := run(t, root, "", func(o *Options) { o.Yes = true; o.Packs = nil; o.Level = "strict" })
	if r.code != 0 || !strings.HasPrefix(r.out, "Packages: core, python (found pyproject.toml)\n") {
		t.Fatalf("rc %d\nout:\n%s\nerr:\n%s", r.code, r.out, r.err)
	}
	want := "[test_gate]\ncommand = \"python3 .lighthouse/scripts/gate_python.py -- uv run pytest -q\"\nunchecked_exit_codes = [3, 4, 5]\n"
	if got := read(t, root, "lighthouse.toml"); !strings.Contains(got, want) {
		t.Fatalf("lighthouse.toml = %q", got)
	}
	for _, rel := range []string{
		".claude/hooks/lighthouse/ruff-format-check.sh",
		".claude/skills/lighthouse-python-standard/SKILL.md",
		".lighthouse/scripts/quality/ratchet.py",
		".lighthouse/scripts/ruff.toml",
	} {
		if !exists(root, rel) {
			t.Fatalf("%s not installed", rel)
		}
	}
	if !strings.Contains(read(t, root, "AGENTS.md"), "## Lighthouse: python") {
		t.Fatal("instruction block of python missing in AGENTS.md")
	}
}

// TestEmptyCommandStaysOff: `command = ""` is the opt-out of the test gate, and
// --upgrade does not put the default back (design choice 4).
func TestEmptyCommandStaysOff(t *testing.T) {
	root := newRepo(t)
	write(t, root, "pyproject.toml", "[project]\nname = \"x\"\n")
	real := func(o *Options) { o.Packs = nil }
	if r := run(t, root, "", all(yes, real)); r.code != 0 {
		t.Fatalf("init: rc %d\n%s", r.code, r.err)
	}
	toml := strings.Replace(read(t, root, "lighthouse.toml"), "command = \""+pythonGateSelector+"\"", "command = \"\"", 1)
	write(t, root, "lighthouse.toml", toml)
	if r := run(t, root, "", all(upgrade, real)); r.code != 0 || r.out != "No changes.\n" {
		t.Fatalf("upgrade: rc %d out %q err %q", r.code, r.out, r.err)
	}
	if got := read(t, root, "lighthouse.toml"); !strings.Contains(got, "[test_gate]\ncommand = \"\"\n") {
		t.Fatalf("lighthouse.toml = %q", got)
	}
}

func TestInitProposesRealGo(t *testing.T) {
	root := newRepo(t)
	write(t, root, "go.mod", "module example.com/m\n\ngo 1.26\n")
	r := run(t, root, "", func(o *Options) { o.Yes = true; o.Packs = nil; o.Level = "strict" })
	if r.code != 0 || !strings.HasPrefix(r.out, "Packages: core, go (found go.mod)\n") {
		t.Fatalf("rc %d\nout:\n%s\nerr:\n%s", r.code, r.out, r.err)
	}
	if !exists(root, ".claude/hooks/lighthouse/go-lint-gate.sh") {
		t.Fatal("go-lint-gate.sh not installed")
	}
}

func TestInitProposesRealShellBash(t *testing.T) {
	root := newRepo(t)
	write(t, root, "x.bash", "#!/bin/bash\necho x\n")
	r := run(t, root, "", func(o *Options) { o.Yes = true; o.Packs = nil })
	if r.code != 0 || !strings.HasPrefix(r.out, "Packages: core, shell (found x.bash)\n") {
		t.Fatalf("rc %d\nout:\n%s\nerr:\n%s", r.code, r.out, r.err)
	}
}

func TestInitProposesRealShell(t *testing.T) {
	root := newRepo(t)
	write(t, root, "x.sh", "#!/bin/sh\necho x\n")
	r := run(t, root, "", func(o *Options) { o.Yes = true; o.Packs = nil; o.Level = "strict" })
	if r.code != 0 || !strings.HasPrefix(r.out, "Packages: core, shell (found x.sh)\n") {
		t.Fatalf("rc %d\nout:\n%s\nerr:\n%s", r.code, r.out, r.err)
	}
	for _, f := range []string{
		".claude/hooks/lighthouse/shell-lint-check.sh",
		".lighthouse/scripts/shellcheck-repo.sh",
		".lighthouse/scripts/lib/shellcheck-bin.sh",
		".claude/skills/lighthouse-shell-standard/SKILL.md",
		".agents/skills/lighthouse-shell-standard/SKILL.md",
	} {
		if !exists(root, f) {
			t.Fatalf("%s not installed", f)
		}
	}
}

// Classification: fails when the node pack stops installing the frontend-stack skill on the
// default level (a first init picks light), so a new frontend never sees it.
func TestInitProposesRealNode(t *testing.T) {
	root := newRepo(t)
	write(t, root, "package.json", "{\"name\": \"x\"}\n")
	r := run(t, root, "", func(o *Options) { o.Yes = true; o.Packs = nil })
	if r.code != 0 || !strings.HasPrefix(r.out, "Packages: core, node (found package.json)\n") {
		t.Fatalf("rc %d\nout:\n%s\nerr:\n%s", r.code, r.out, r.err)
	}
	for _, f := range []string{
		".claude/skills/lighthouse-frontend-stack/SKILL.md",
		".agents/skills/lighthouse-frontend-stack/SKILL.md",
	} {
		if !exists(root, f) {
			t.Fatalf("%s not installed on the default level", f)
		}
	}
}

func TestNewFileDiffHasNoPhantomLine(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", yes)
	if strings.Contains(r.out, "@@ -1 +1,") || strings.Contains(r.out, "\n-\n") {
		t.Fatalf("phantom removed line in a new-file diff:\n%s", r.out)
	}
	if !strings.Contains(r.out, "@@ -0,0 +1,") {
		t.Fatalf("new-file hunk header missing:\n%s", r.out)
	}
}

func TestUpgradeNeverDeletesOutsideTheRepo(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	outside := filepath.Join(t.TempDir(), "outside.txt")
	write(t, filepath.Dir(outside), "outside.txt", "secret\n")
	rel, err := filepath.Rel(root, outside)
	if err != nil {
		t.Fatal(err)
	}
	m := read(t, root, ".lighthouse/manifest.toml")
	m += "\n[[unit]]\nkind = \"file\"\npath = \"" + filepath.ToSlash(rel) + "\"\npackage = \"core\"\nversion = \"dev\"\nsha256 = \"" + manifest.Sum([]byte("secret\n")) + "\"\n"
	write(t, root, ".lighthouse/manifest.toml", m)
	r := run(t, root, "", func(o *Options) { o.Upgrade = true; o.Yes = true })
	if r.code != 1 || !exists(filepath.Dir(outside), "outside.txt") {
		t.Fatalf("rc %d, outside file exists: %v\n%s%s", r.code, exists(filepath.Dir(outside), "outside.txt"), r.out, r.err)
	}
}

func TestInitOnCRLFAgentsMD(t *testing.T) {
	root := newRepo(t)
	write(t, root, "AGENTS.md", "# Rules\r\n\r\nBe nice.\r\n")
	initYes(t, root)
	doc := read(t, root, "AGENTS.md")
	if strings.Count(doc, "\n") != strings.Count(doc, "\r\n") {
		t.Fatalf("mixed line endings: %q", doc)
	}
	if r := run(t, root, "", upgrade); r.code != 0 || r.out != "No changes.\n" {
		t.Fatalf("upgrade: rc %d out %q err %q", r.code, r.out, r.err)
	}
}

func TestUpgradeAfterCRLFNormalization(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	write(t, root, "AGENTS.md", strings.ReplaceAll(read(t, root, "AGENTS.md"), "\n", "\r\n"))
	if r := run(t, root, "", upgrade); r.code != 0 || r.out != "No changes.\n" {
		t.Fatalf("upgrade: rc %d out %q err %q", r.code, r.out, r.err)
	}
}

func TestInitInstallsSkill(t *testing.T) {
	root := newRepo(t)
	withSkill := func(o *Options) {
		m := testPacks()
		m["core/skills/x/SKILL.md"] = file("---\nname: lighthouse-x\n---\nbody\n")
		o.Packs = m
	}
	if r := run(t, root, "", func(o *Options) { yes(o); withSkill(o) }); r.code != 0 {
		t.Fatalf("init: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	for _, rel := range []string{".claude/skills/lighthouse-x/SKILL.md", ".agents/skills/lighthouse-x/SKILL.md"} {
		if c := read(t, root, rel); !strings.Contains(c, `lighthouse: "core@dev"`) {
			t.Errorf("%s = %q", rel, c)
		}
	}
	r := run(t, root, "", func(o *Options) { upgrade(o); withSkill(o) })
	if r.code != 0 || r.out != "No changes.\n" {
		t.Fatalf("upgrade: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
}

func withWorkflow(body string) func(*Options) {
	return func(o *Options) {
		m := testPacks()
		m["core/workflows/x.yml"] = file(body)
		o.Packs = m
	}
}

func stubLookup(values map[string]string) func(*Options) {
	return func(o *Options) {
		o.Lookup = func(key string) (string, bool, error) {
			v, ok := values[key]
			return v, ok, nil
		}
	}
}

func all(mods ...func(*Options)) func(*Options) {
	return func(o *Options) {
		for _, m := range mods {
			m(o)
		}
	}
}

func TestInitFillsWorkflow(t *testing.T) {
	root := newRepo(t)
	mods := all(withWorkflow("runs-on: @@ci.runs_on@@\n"), stubLookup(map[string]string{"ci.runs_on": "ubuntu-latest"}))
	if r := run(t, root, "", all(yes, mods)); r.code != 0 {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
	got := read(t, root, ".github/workflows/lighthouse-x.yml")
	if got != "# lighthouse: core@dev\nruns-on: ubuntu-latest\n" {
		t.Fatalf("workflow = %q", got)
	}
	m, err := manifest.Read(root)
	if err != nil {
		t.Fatal(err)
	}
	e, ok := m.Lookup(packs.Key{Kind: packs.KindFile, Path: ".github/workflows/lighthouse-x.yml"})
	if !ok || e.SHA256 != manifest.Sum([]byte(got)) {
		t.Fatalf("manifest entry %+v ok %v", e, ok)
	}
	if r := run(t, root, "", all(upgrade, mods)); r.out != "No changes.\n" {
		t.Fatalf("upgrade: %s\n%s", r.out, r.err)
	}
}

func TestInitSkipsWorkflowWithMissingKey(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", all(yes, withWorkflow("who: @@ci.bot_login@@\n"), stubLookup(nil)))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
	if exists(root, ".github/workflows/lighthouse-x.yml") {
		t.Fatal("workflow installed without its key")
	}
	if !strings.Contains(r.err, "workflow lighthouse-x.yml not installed: ci.bot_login is not set") {
		t.Fatalf("err = %q", r.err)
	}
}

func TestInitReportsLookupError(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", all(yes, withWorkflow("a: @@ci.runs_on@@\n"), func(o *Options) {
		o.Lookup = func(string) (string, bool, error) { return "", false, errors.New("lighthouse.toml: broken") }
	}))
	if r.code != 0 || exists(root, ".github/workflows/lighthouse-x.yml") {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
	if !strings.Contains(r.err, "workflow lighthouse-x.yml not installed: lighthouse.toml: broken") {
		t.Fatalf("err = %q", r.err)
	}
	if strings.Contains(r.err, "docs/install.md") {
		t.Fatalf("lookup error carries the hint: %q", r.err)
	}
	if !exists(root, ".claude/hooks/lighthouse/g.sh") {
		t.Fatal("the rest of the package was not installed")
	}
}

func TestInitNotInstalledNamesUnblockSection(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", all(yes, withWorkflow("who: @@ci.bot_login@@\n"), stubLookup(nil)))
	want := `ci.bot_login is not set; see docs/install.md, section "Opt-in: the unblock lane"`
	if !strings.Contains(r.err, want) {
		t.Fatalf("err = %q", r.err)
	}
}

func TestInitNotInstalledOtherKeyHasNoHint(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", all(yes, withWorkflow("a: @@ci.runs_on@@\n"), stubLookup(nil)))
	if !strings.Contains(r.err, "not installed:") || strings.Contains(r.err, "docs/install.md") {
		t.Fatalf("err = %q", r.err)
	}
}

func TestDefaultLookupReadsProposedConfig(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "remote", "add", "origin", "git@github.com:acme/widgets.git")
	m := testPacks()
	m["core/workflows/x.yml"] = file("repo: @@forge.repo@@\n")
	r := run(t, root, "", all(yes, func(o *Options) { o.Packs = m }))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
	if got := read(t, root, ".github/workflows/lighthouse-x.yml"); got != "# lighthouse: core@dev\nrepo: acme/widgets\n" {
		t.Fatalf("workflow = %q", got)
	}
}

// AC 5: a PATH without python3 still fills the workflow from the Go reader.
func TestFillWorkflowsWithoutPython(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(gitPath, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if _, err := exec.LookPath("python3"); err == nil {
		t.Fatal("python3 is still on PATH")
	}
	root := newRepo(t)
	r := run(t, root, "", all(yes, withWorkflow("a: @@ci.runs_on@@\n")))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
	if got := read(t, root, ".github/workflows/lighthouse-x.yml"); got != "# lighthouse: core@dev\na: ubuntu-latest\n" {
		t.Fatalf("workflow = %q\n%s", got, r.err)
	}
}

func withPermissions(rules string) func(*Options) {
	return func(o *Options) {
		m := testPacks()
		m["core/permissions.json"] = file(`{"allow": [` + rules + `]}`)
		o.Packs = m
	}
}

func TestInitMergesPermissions(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".claude/settings.json", "{\n  \"permissions\": {\n    \"allow\": [\n      \"Bash(gh *)\"\n    ]\n  }\n}\n")
	mods := withPermissions(`"Bash(.claude/skills/lighthouse-x/run.sh:*)"`)
	if r := run(t, root, "", all(yes, mods)); r.code != 0 {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
	s := read(t, root, ".claude/settings.json")
	if !strings.Contains(s, "\"allow\": [\n      \"Bash(gh *)\",\n      \"Bash(.claude/skills/lighthouse-x/run.sh:*)\"\n    ]") {
		t.Fatalf("settings:\n%s", s)
	}
	if r := run(t, root, "", all(upgrade, mods)); r.code != 0 || r.out != "No changes.\n" {
		t.Fatalf("upgrade: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
}

func TestUpgradeDropsPermission(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".claude/settings.json", "{\n  \"permissions\": {\n    \"allow\": [\n      \"Bash(gh *)\"\n    ]\n  }\n}\n")
	if r := run(t, root, "", all(yes, withPermissions(`"Bash(.claude/skills/lighthouse-x/run.sh:*)", "Bash(.claude/skills/lighthouse-y/run.sh:*)"`))); r.code != 0 {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
	if r := run(t, root, "", all(upgrade, yes, withPermissions(`"Bash(.claude/skills/lighthouse-y/run.sh:*)"`))); r.code != 0 {
		t.Fatalf("upgrade: rc %d\n%s", r.code, r.err)
	}
	s := read(t, root, ".claude/settings.json")
	if strings.Contains(s, "Bash(.claude/skills/lighthouse-x/run.sh:*)") || !strings.Contains(s, "Bash(gh *)") || !strings.Contains(s, "Bash(.claude/skills/lighthouse-y/run.sh:*)") {
		t.Fatalf("settings:\n%s", s)
	}
}

func TestUpgradeRefusesRemovedPermission(t *testing.T) {
	root := newRepo(t)
	mods := withPermissions(`"Bash(.claude/skills/lighthouse-x/run.sh:*)"`)
	if r := run(t, root, "", all(yes, mods)); r.code != 0 {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
	s := read(t, root, ".claude/settings.json")
	write(t, root, ".claude/settings.json", strings.Replace(s, `"Bash(.claude/skills/lighthouse-x/run.sh:*)"`, `"Bash(other)"`, 1))
	if r := run(t, root, "", all(upgrade, mods)); r.code != 1 || !strings.Contains(r.err, "refused") {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
}

func withTailscale(ip string) func(*Options) {
	return func(o *Options) {
		o.Hostname = func() (string, error) { return "box", nil }
		o.TailscaleIP = func() (string, error) { return ip, nil }
	}
}

func TestInitProposesHostTOML(t *testing.T) {
	root := newRepo(t)
	host := hostTOMLFor(t)
	r := run(t, root, "y\ny\n", withTailscale("100.64.0.1"))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
	if !strings.Contains(r.out, "+++ "+host) || !strings.Contains(r.out, "+[host]\n+name = \"box\"\n+tailscale_ip = \"100.64.0.1\"\n") {
		t.Fatalf("out:\n%s", r.out)
	}
	b, err := os.ReadFile(host)
	if err != nil || string(b) != "[host]\nname = \"box\"\ntailscale_ip = \"100.64.0.1\"\n" {
		t.Fatalf("host.toml = %q, %v", b, err)
	}
	if strings.Contains(read(t, root, ".lighthouse/manifest.toml"), "host.toml") {
		t.Fatal("host.toml in the manifest")
	}
	if r := run(t, root, "", all(upgrade, withTailscale("100.64.0.1"))); r.out != "No changes.\n" {
		t.Fatalf("upgrade: %s", r.out)
	}
}

func TestInitDeclinedWritesNoHostTOML(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "n\n", withTailscale("100.64.0.1")); r.code != 1 {
		t.Fatalf("rc %d", r.code)
	}
	if _, err := os.Stat(hostTOMLFor(t)); err == nil {
		t.Fatal("host.toml written after the repository changes were declined")
	}
}

func TestInitSkipsHostTOMLWithoutTailscale(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", yes)
	if !strings.Contains(r.err, "host.toml not proposed: tailscale ip unavailable; lighthouse works without host.toml. For the gate_* keys (memory brake, slots) write it by hand: see \"A host.toml without Tailscale\" in the lighthouse getting-started guide") {
		t.Fatalf("err = %q", r.err)
	}
	if _, err := os.Stat(hostTOMLFor(t)); err == nil {
		t.Fatal("host.toml written")
	}
}

func TestInitRejectsBadTailscaleIP(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", all(yes, withTailscale("not-an-ip")))
	if !strings.Contains(r.err, "host.toml not proposed") {
		t.Fatalf("err = %q", r.err)
	}
}

func TestInitLeavesExistingHostTOML(t *testing.T) {
	root := newRepo(t)
	host := hostTOMLFor(t)
	if err := os.WriteFile(host, []byte("[host]\nname = \"mine\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := run(t, root, "", all(yes, withTailscale("100.64.0.1"))); r.code != 0 {
		t.Fatal(r.err)
	}
	// --yes also enables the collector (a table is added after what the user wrote).
	if b, _ := os.ReadFile(host); !strings.HasPrefix(string(b), "[host]\nname = \"mine\"\n") || strings.Contains(string(b), "tailscale_ip") {
		t.Fatalf("host.toml = %q", b)
	}
	b, _ := os.ReadFile(host)
	for _, want := range []string{"[otel_collector]", "otel_dir = "} {
		if !strings.Contains(string(b), want) {
			t.Errorf("Run with --yes did not offer the collector: host.toml lacks %q:\n%s", want, b)
		}
	}
}

// Finding 1: an installed workflow survives an upgrade that cannot fill it.
func TestUpgradeKeepsWorkflowItCannotFill(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", all(yes, withWorkflow("runs-on: @@ci.runs_on@@\n"), stubLookup(map[string]string{"ci.runs_on": "u"}))); r.code != 0 {
		t.Fatalf("init: rc %d\n%s", r.code, r.err)
	}
	before := read(t, root, ".github/workflows/lighthouse-x.yml")
	for name, mod := range map[string]func(*Options){
		"not set": stubLookup(nil),
		"lookup error": func(o *Options) {
			o.Lookup = func(string) (string, bool, error) { return "", false, errors.New("boom") }
		},
	} {
		r := run(t, root, "", all(upgrade, yes, withWorkflow("runs-on: @@ci.runs_on@@\n"), mod))
		if r.code != 0 || r.out != "No changes.\n" {
			t.Fatalf("%s: rc %d\n%s\n%s", name, r.code, r.out, r.err)
		}
		if got := read(t, root, ".github/workflows/lighthouse-x.yml"); got != before {
			t.Fatalf("%s: workflow changed to %q", name, got)
		}
		if !strings.Contains(r.err, "workflow lighthouse-x.yml not updated") {
			t.Fatalf("%s: err = %q", name, r.err)
		}
	}
}

// Finding 2: a config that cannot be read is an error naming the key, not "not set".
func TestDefaultLookupConfigErrorIsNotNotSet(t *testing.T) {
	root := newRepo(t)
	write(t, root, "lighthouse.toml", "[ci]\nruns_on = 5\n")
	m := testPacks()
	m["core/workflows/x.yml"] = file("a: @@ci.runs_on@@\n")
	r := run(t, root, "", all(yes, func(o *Options) { o.Packs = m }))
	if exists(root, ".github/workflows/lighthouse-x.yml") ||
		strings.Contains(r.err, "is not set") || !strings.Contains(r.err, "ci.runs_on") {
		t.Fatalf("err = %q", r.err)
	}
}

// Decision 22: a rule that points into a lighthouse directory is lighthouse's, also
// when the project already had it. It replaces the fix for finding 4 of PR 1.
func TestPatternRuleIsLighthouseOwned(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".claude/settings.json", "{\n  \"permissions\": {\n    \"allow\": [\n      \"Bash(.claude/skills/lighthouse-x/run.sh:*)\"\n    ]\n  }\n}\n")
	if r := run(t, root, "", all(yes, withPermissions(`"Bash(.claude/skills/lighthouse-x/run.sh:*)", "Bash(.claude/skills/lighthouse-y/run.sh:*)"`))); r.code != 0 {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
	if !strings.Contains(read(t, root, ".lighthouse/manifest.toml"), "Bash(.claude/skills/lighthouse-x/run.sh:*)") {
		t.Fatal("pattern rule not recorded as lighthouse-owned")
	}
	if r := run(t, root, "", all(upgrade, yes, withPermissions(`"Bash(.claude/skills/lighthouse-y/run.sh:*)"`))); r.code != 0 {
		t.Fatalf("upgrade: rc %d\n%s", r.code, r.err)
	}
	if strings.Contains(read(t, root, ".claude/settings.json"), "lighthouse-x") {
		t.Fatal("lighthouse rule the package no longer ships was kept")
	}
}

// Decision 22: a manifest is committed and may be edited in a PR. A rule outside the
// pattern stays the project's, whatever the manifest says.
func TestTamperedManifestKeepsProjectRule(t *testing.T) {
	root := newRepo(t)
	mods := withPermissions(`"Bash(.claude/skills/lighthouse-y/run.sh:*)"`)
	if r := run(t, root, "", all(yes, mods)); r.code != 0 {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
	s := read(t, root, ".claude/settings.json")
	write(t, root, ".claude/settings.json", strings.Replace(s, `"Bash(.claude/skills/lighthouse-y/run.sh:*)"`, `"Bash(make test)", "Bash(.claude/skills/lighthouse-y/run.sh:*)"`, 1))
	m, err := manifest.Read(root)
	if err != nil {
		t.Fatal(err)
	}
	m.Units = append(m.Units, manifest.Entry{
		Kind: packs.KindPermission, Path: ".claude/settings.json", ID: "Bash(make test)",
		Package: "core", Version: m.Version, SHA256: manifest.Sum([]byte("Bash(make test)")),
	})
	write(t, root, manifest.Path, string(manifest.Encode(m)))
	if r := run(t, root, "", all(upgrade, yes, mods)); r.code != 0 {
		t.Fatalf("upgrade: rc %d\n%s", r.code, r.err)
	}
	if !strings.Contains(read(t, root, ".claude/settings.json"), "Bash(make test)") {
		t.Fatal("project rule removed through the manifest")
	}
	if strings.Contains(read(t, root, ".lighthouse/manifest.toml"), "Bash(make test)") {
		t.Fatal("project rule still recorded as lighthouse-owned")
	}
}

// Finding 5: host.toml has its own question, and --upgrade never proposes it.
func TestHostTOMLHasItsOwnQuestion(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "y\nn\n", withTailscale("100.64.0.1"))
	if r.code != 0 || !exists(root, ".lighthouse/manifest.toml") {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if !strings.Contains(r.out, "Write "+hostTOMLFor(t)+"? [y/N] ") {
		t.Fatalf("out:\n%s", r.out)
	}
	if _, err := os.Stat(hostTOMLFor(t)); err == nil {
		t.Fatal("host.toml written after no")
	}
}

func TestOneApprovalLineSkipsHostTOML(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "y\n", withTailscale("100.64.0.1"))
	if r.code != 0 || !exists(root, ".lighthouse/manifest.toml") {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if !strings.Contains(r.out, "Write "+hostTOMLFor(t)+"? [y/N] ") {
		t.Fatalf("out:\n%s", r.out)
	}
	if _, err := os.Stat(hostTOMLFor(t)); err == nil {
		t.Fatal("host.toml written on EOF")
	}
}

func TestUpgradeDoesNotProposeHostTOML(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	r := run(t, root, "", all(upgrade, withTailscale("100.64.0.1")))
	if r.out != "No changes.\n" || !strings.Contains(r.err, "host.toml is missing") {
		t.Fatalf("out %q err %q", r.out, r.err)
	}
}

func TestWarnsIgnoredByGitignore(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".gitignore", "build/\nscripts/\n")
	r := run(t, root, "", yes)
	if r.code != 0 || !strings.Contains(r.err, "warning: .lighthouse/scripts/a.py is ignored by git (.gitignore:2:scripts/)") {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
	if n := strings.Count(r.err, "ignored by git"); n != 1 {
		t.Fatalf("want one line per rule, got %d: %q", n, r.err)
	}
}

// adviceLines extracts the backticked gitignore lines of the directory advice in a warning.
func adviceLines(t *testing.T, stderr string) []string {
	t.Helper()
	_, advice, ok := strings.Cut(stderr, "add these lines after it, in this order: ")
	if !ok {
		t.Fatalf("no advice in %q", stderr)
	}
	advice, _, _ = strings.Cut(advice, "; then")
	var lines []string
	for _, f := range strings.Split(advice, "`") {
		if f = strings.TrimSpace(f); f != "" {
			lines = append(lines, f)
		}
	}
	return lines
}

// appendGitignore adds lines to the .gitignore of root.
func appendGitignore(t *testing.T, root string, lines []string) {
	t.Helper()
	gi, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ".gitignore", string(gi)+strings.Join(lines, "\n")+"\n")
}

// filesUnder lists the files below dir of root, slash-separated and relative to root.
func filesUnder(t *testing.T, root, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(filepath.Join(root, dir), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			files = append(files, filepath.ToSlash(rel))
		}
		return err
	})
	if err != nil || len(files) == 0 {
		t.Fatalf("walk: %v, files %v", err, files)
	}
	return files
}

// assertNotIgnored fails unless `git check-ignore -q` exits 1 (not ignored) for path. `-v` would still
// print the `!` line that re-includes a file by name, with exit 0.
func assertNotIgnored(t *testing.T, root, path string) {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "check-ignore", "-q", "--no-index", path).CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 1 {
		t.Errorf("%s still ignored: %q (%v)", path, out, err)
	}
}

// The advice for an ignored directory must work in real git: after the lines it names, `git
// check-ignore` stays silent for every file init installed below it (#1291). A bare `!` line
// for a file below an ignored directory does not work, so the advice re-includes level by level.
func TestWarnIgnoredAdviceSilencesCheckIgnore(t *testing.T) {
	for _, rule := range []string{".claude/", "/.claude/", ".claude", "/.claude"} {
		t.Run(rule, func(t *testing.T) {
			root := newRepo(t)
			write(t, root, ".gitignore", rule+"\n")
			r := run(t, root, "", yes)
			if r.code != 0 {
				t.Fatalf("rc %d: %q", r.code, r.err)
			}
			lines := adviceLines(t, r.err)
			if len(lines) < 3 {
				t.Fatalf("advice too short: %v", lines)
			}
			appendGitignore(t, root, lines)
			for _, f := range filesUnder(t, root, ".claude") {
				assertNotIgnored(t, root, f)
			}
		})
	}
}

// A pattern the directory advice does not cover (`!` rules are not re-included below it) keeps the
// generic text and names replacing the pattern itself.
func TestWarnIgnoredGlobPatternAdvisesReplacingIt(t *testing.T) {
	for _, pattern := range []string{".claude/**", ".claud?/", ".claud[e]/"} {
		t.Run(pattern, func(t *testing.T) {
			root := newRepo(t)
			write(t, root, ".gitignore", pattern+"\n")
			r := run(t, root, "", yes)
			if r.code != 0 || strings.Contains(r.err, "in this order") || !strings.Contains(r.err, "replace the pattern itself") {
				t.Fatalf("rc %d err %q", r.code, r.err)
			}
		})
	}
}

func TestWarnsIgnoredByInfoExclude(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".git/info/exclude", ".claude/settings.json\n")
	r := run(t, root, "", yes)
	if r.code != 0 || !strings.Contains(r.err, "warning: .claude/settings.json is ignored by git (.git/info/exclude:1:.claude/settings.json)") {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
}

func TestWarnsIgnoredOnUpgradeWithoutChanges(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", yes); r.code != 0 {
		t.Fatalf("init: %q", r.err)
	}
	write(t, root, ".gitignore", "scripts/\n/.claude/worktrees/\n/.lighthouse/work/\n")
	r := run(t, root, "", func(o *Options) { o.Yes = true; o.Upgrade = true })
	if r.code != 0 || !strings.Contains(r.out, "No changes.") || !strings.Contains(r.err, ".lighthouse/scripts/a.py is ignored by git (.gitignore:1:scripts/)") {
		t.Fatalf("rc %d out %q err %q", r.code, r.out, r.err)
	}
}

// A unit that git ignores is missing in a fresh worktree: that is no local change, so the upgrade
// writes it again instead of refusing (#1056).
func TestUpgradeRewritesMissingIgnoredUnit(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".gitignore", "scripts/\n/.claude/worktrees/\n/.lighthouse/work/\n")
	if r := run(t, root, "", yes); r.code != 0 {
		t.Fatalf("init: %q", r.err)
	}
	if err := os.Remove(filepath.Join(root, ".lighthouse/scripts/a.py")); err != nil {
		t.Fatal(err)
	}
	up := func(o *Options) { o.Yes = true; o.Upgrade = true }
	r := run(t, root, "", up)
	if r.code != 0 || strings.Contains(r.out, "deleted locally") || !exists(root, ".lighthouse/scripts/a.py") {
		t.Fatalf("rc %d out %q err %q", r.code, r.out, r.err)
	}
	r = run(t, root, "", up)
	if r.code != 0 || !strings.Contains(r.out, "No changes.") {
		t.Fatalf("second upgrade: rc %d out %q err %q", r.code, r.out, r.err)
	}
}

// A missing unit that git does not ignore stays a conflict: it was deleted on purpose.
func TestUpgradeRefusesMissingTrackedUnit(t *testing.T) {
	root := newRepo(t)
	if r := run(t, root, "", yes); r.code != 0 {
		t.Fatalf("init: %q", r.err)
	}
	if err := os.Remove(filepath.Join(root, ".lighthouse/scripts/a.py")); err != nil {
		t.Fatal(err)
	}
	r := run(t, root, "", func(o *Options) { o.Yes = true; o.Upgrade = true })
	if r.code == 0 || !strings.Contains(r.out, "deleted locally") {
		t.Fatalf("rc %d out %q err %q", r.code, r.out, r.err)
	}
}

func TestNoIgnoreWarningInCleanRepo(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".gitignore", "build/\n")
	r := run(t, root, "", yes)
	if r.code != 0 || strings.Contains(r.err, "ignored by git") {
		t.Fatalf("rc %d err %q", r.code, r.err)
	}
}

// auditRecorder is an Options.Audit that records the root it was called with and what the
// repository held at that moment.
type auditRecorder struct {
	roots    []string
	settings []bool // was .claude/settings.json already written at the call
}

func (a *auditRecorder) hook(o *Options) {
	o.Audit = func(root string, out, _ io.Writer) {
		a.roots = append(a.roots, root)
		a.settings = append(a.settings, exists(root, settingsPath))
		_, _ = fmt.Fprintln(out, "AUDIT")
	}
}

func TestFirstInitRunsAudit(t *testing.T) {
	root := newRepo(t)
	var a auditRecorder
	r := run(t, root, "", func(o *Options) { yes(o); a.hook(o) })
	if r.code != 0 || len(a.roots) != 1 || a.roots[0] != root {
		t.Fatalf("rc %d, audit roots %v; want one call with %s", r.code, a.roots, root)
	}
	if !a.settings[0] {
		t.Error("audit ran before init wrote its files")
	}
	if !strings.Contains(r.out, "AUDIT") {
		t.Errorf("stdout lacks the audit output:\n%s", r.out)
	}
}

func TestDeclinedInitSkipsAudit(t *testing.T) {
	root := newRepo(t)
	var a auditRecorder
	r := run(t, root, "n\n", a.hook)
	if r.code == 0 || len(a.roots) != 0 {
		t.Errorf("rc %d, %d audit calls; want a declined init and none", r.code, len(a.roots))
	}
}

func TestUpgradeWithoutAuditFlag(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	var a auditRecorder
	run(t, root, "", func(o *Options) { yes(o); upgrade(o); a.hook(o) })
	if len(a.roots) != 0 {
		t.Errorf("%d audit calls without --audit; want none", len(a.roots))
	}
}

func TestUpgradeWithAuditFlag(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	var a auditRecorder
	r := run(t, root, "", func(o *Options) { yes(o); upgrade(o); o.AuditOnUpgrade = true; a.hook(o) })
	if !strings.Contains(r.out, "No changes.") || len(a.roots) != 1 {
		t.Errorf("out %q, %d audit calls; want No changes. and one call", r.out, len(a.roots))
	}
}

func TestAuditNeedsUpgrade(t *testing.T) {
	root := newRepo(t)
	var a auditRecorder
	r := run(t, root, "", func(o *Options) { yes(o); o.AuditOnUpgrade = true; a.hook(o) })
	if r.code == 0 || !strings.Contains(r.err, "--audit needs --upgrade") || len(a.roots) != 0 || exists(root, settingsPath) {
		t.Errorf("rc %d, stderr %q, %d audit calls; want a refusal before anything is written", r.code, r.err, len(a.roots))
	}
}

func TestRemoveEmptyParents(t *testing.T) {
	root := t.TempDir()
	mk := func(rel string, file bool) {
		t.Helper()
		if file {
			write(t, root, rel, "x")
		} else if err := os.MkdirAll(filepath.Join(root, rel), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The parent of the removed file is empty, its parent holds a project file.
	mk(".lighthouse/lib/a/b", false)
	mk(".lighthouse/lib/a/mine.txt", true)
	if err := removeEmptyParents(root, ".lighthouse/lib/a/b/c.py"); err != nil {
		t.Fatal(err)
	}
	if exists(root, ".lighthouse/lib/a/b") {
		t.Error("the empty parent survives")
	}
	if !exists(root, ".lighthouse/lib/a/mine.txt") {
		t.Fatal("a directory with a project file was removed")
	}
	// Everything empty up to and including the retired root goes; its parent stays.
	if err := os.Remove(filepath.Join(root, ".lighthouse/lib/a/mine.txt")); err != nil {
		t.Fatal(err)
	}
	mk(".lighthouse/manifest.toml", true)
	if err := removeEmptyParents(root, ".lighthouse/lib/a/c.py"); err != nil {
		t.Fatal(err)
	}
	if exists(root, ".lighthouse/lib") {
		t.Error("the empty retired root survives")
	}
	if !exists(root, ".lighthouse/manifest.toml") {
		t.Error(".lighthouse was removed")
	}
}

// A GitLab repo does not run the GitHub workflows, so init writes none there.
func TestInitWritesWorkflowsOnlyOnGitHub(t *testing.T) {
	cases := []struct {
		name, config string
		want         bool
	}{
		{"github", "[forge]\nkind = \"github\"\nrepo = \"o/r\"\n", true},
		{"gitlab", "[forge]\nkind = \"gitlab\"\nrepo = \"o/r\"\n", false},
		{"unknown", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := newRepo(t)
			if c.config != "" {
				write(t, root, "lighthouse.toml", c.config)
			}
			mods := all(withWorkflow("runs-on: @@ci.runs_on@@\n"), stubLookup(map[string]string{"ci.runs_on": "ubuntu-latest"}))
			if r := run(t, root, "", all(yes, mods)); r.code != 0 {
				t.Fatalf("rc %d\n%s", r.code, r.err)
			}
			if got := exists(root, ".github/workflows/lighthouse-x.yml"); got != c.want {
				t.Fatalf("workflow written = %v, want %v", got, c.want)
			}
		})
	}
}

// GitLab reads its merge request template from .gitlab/merge_request_templates/Default.md,
// not from .github/: init places the one template of the pack where the forge looks.
func TestInitPlacesPRTemplatePerForge(t *testing.T) {
	cases := []struct {
		name, config, want, other string
	}{
		{"github", "[forge]\nkind = \"github\"\nrepo = \"o/r\"\n", ".github/pull_request_template.md", ".gitlab/merge_request_templates/Default.md"},
		{"gitlab", "[forge]\nkind = \"gitlab\"\nrepo = \"o/r\"\n", ".gitlab/merge_request_templates/Default.md", ".github/pull_request_template.md"},
		{"unknown", "", ".github/pull_request_template.md", ".gitlab/merge_request_templates/Default.md"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := newRepo(t)
			if c.config != "" {
				write(t, root, "lighthouse.toml", c.config)
			}
			mods := func(o *Options) {
				m := testPacks()
				m["core/templates/pull_request_template.md"] = file("## Related issues\n")
				o.Packs = m
			}
			if r := run(t, root, "", all(yes, mods)); r.code != 0 {
				t.Fatalf("rc %d\n%s", r.code, r.err)
			}
			if !exists(root, c.want) {
				t.Errorf("%s is not written", c.want)
			}
			if exists(root, c.other) {
				t.Errorf("%s is written, but the forge does not read it", c.other)
			}
		})
	}
}

func TestInitSetsResponseLanguage(t *testing.T) {
	cases := []struct {
		name, toml, settings string
		wantSetting          string // the "language" line in settings.json, or "" for none
		wantWarn             bool
	}{
		{"nl sets dutch", "[project]\nlanguage = \"nl\"\n", "", `"language": "dutch"`, false},
		{"en sets nothing", "[project]\nlanguage = \"en\"\n", "", "", false},
		{"no language key sets nothing", "[forge]\nkind = \"github\"\n", "", "", false},
		{"no lighthouse.toml sets nothing", "", "", "", false},
		{"own value is kept", "[project]\nlanguage = \"nl\"\n", "{\n  \"language\": \"english\"\n}\n", `"language": "english"`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := newRepo(t)
			if c.toml != "" {
				write(t, root, "lighthouse.toml", c.toml)
			}
			if c.settings != "" {
				write(t, root, ".claude/settings.json", c.settings)
			}
			r := run(t, root, "", yes)
			if r.code != 0 {
				t.Fatalf("rc %d\n%s%s", r.code, r.out, r.err)
			}
			s := read(t, root, ".claude/settings.json")
			switch {
			case c.wantSetting == "" && strings.Contains(s, `"language"`):
				t.Fatalf("settings has a language:\n%s", s)
			case c.wantSetting != "" && strings.Count(s, `"language"`) != 1:
				t.Fatalf("settings: want one language line %s:\n%s", c.wantSetting, s)
			case c.wantSetting != "" && !strings.Contains(s, c.wantSetting):
				t.Fatalf("settings: want %s:\n%s", c.wantSetting, s)
			}
			warned := strings.Contains(r.err, `.claude/settings.json has language "english"`)
			if warned != c.wantWarn {
				t.Fatalf("warning = %v, want %v; err %q", warned, c.wantWarn, r.err)
			}
			if u := run(t, root, "", upgrade); u.code != 0 || u.out != "No changes.\n" {
				t.Fatalf("upgrade: rc %d\n%s\n%s", u.code, u.out, u.err)
			}
		})
	}
}

func TestUpgradeRepairsCRLFHookWithoutForce(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	rels := []string{".claude/hooks/lighthouse/g.sh", ".lighthouse/scripts/a.py"}
	for _, rel := range rels {
		write(t, root, rel, strings.ReplaceAll(read(t, root, rel), "\n", "\r\n"))
	}
	r := run(t, root, "", func(o *Options) { o.Upgrade = true; o.Yes = true })
	if r.code != 0 {
		t.Fatalf("rc %d\n%s%s", r.code, r.out, r.err)
	}
	for _, rel := range rels {
		if strings.Contains(read(t, root, rel), "\r") {
			t.Errorf("%s still has CR", rel)
		}
		if !strings.Contains(r.out, rel) {
			t.Errorf("diff does not name %s:\n%s", rel, r.out)
		}
	}
}

func TestInitAdoptsCRLFFileWithoutManifest(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".claude/hooks/lighthouse/g.sh", "#!/bin/bash\r\n# lighthouse: core@dev\r\necho g\r\n")
	initYes(t, root)
	if got := read(t, root, ".claude/hooks/lighthouse/g.sh"); got != "#!/bin/bash\n# lighthouse: core@dev\necho g\n" {
		t.Fatalf("g.sh = %q", got)
	}
}

// Classification: cli-output. Fails when init skips the hook check after writing, or when the
// check's own stderr output ends up on stdout or in the exit code.
func TestCheckHooksRunsAfterWrite(t *testing.T) {
	root := newRepo(t)
	var calls int
	var gotRoot string
	r := run(t, root, "", func(o *Options) {
		yes(o)
		o.CheckHooks = func(r string, errOut io.Writer) { calls++; gotRoot = r; _, _ = io.WriteString(errOut, "HOOKS\n") }
	})
	if r.code != 0 || calls != 1 || gotRoot == "" || !strings.Contains(r.err, "HOOKS") || strings.Contains(r.out, "HOOKS") {
		t.Errorf("rc %d, %d calls, root %q, out %q, err %q", r.code, calls, gotRoot, r.out, r.err)
	}
}

// Classification: cli-output. Fails when the check no longer runs on `No changes.` or its
// stderr output leaks into stdout, which must stay byte-equal.
func TestCheckHooksRunsOnNoChanges(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	var calls int
	r := run(t, root, "", func(o *Options) {
		yes(o)
		upgrade(o)
		o.CheckHooks = func(_ string, errOut io.Writer) { calls++; _, _ = io.WriteString(errOut, "HOOKS\n") }
	})
	if r.code != 0 || calls != 1 || r.out != "No changes.\n" {
		t.Errorf("rc %d, %d calls, out %q, err %q", r.code, calls, r.out, r.err)
	}
}

// Classification: cli-output. Fails when the check runs although the user declined the diff.
func TestCheckHooksSkippedWhenDeclined(t *testing.T) {
	root := newRepo(t)
	var calls int
	r := run(t, root, "n\n", func(o *Options) {
		o.CheckHooks = func(string, io.Writer) { calls++ }
	})
	if r.code == 0 || calls != 0 {
		t.Errorf("rc %d, %d calls; want a declined init and no check", r.code, calls)
	}
}

// Classification: cli-output. Fails when init skips the lint check after writing, or when it runs
// on a declined diff, or when its output ends up on stdout.
func TestLintCheckRunsAfterWriteAndOnNoChanges(t *testing.T) {
	root := newRepo(t)
	var calls int
	hook := func(o *Options) {
		o.LintCheck = func(r string, out, errOut io.Writer) { calls++; _, _ = io.WriteString(errOut, "LINT\n") }
	}
	r := run(t, root, "", func(o *Options) { yes(o); hook(o) })
	if r.code != 0 || calls != 1 || !strings.Contains(r.err, "LINT") || strings.Contains(r.out, "LINT") {
		t.Errorf("rc %d, %d calls, out %q, err %q", r.code, calls, r.out, r.err)
	}
	r = run(t, root, "", func(o *Options) { yes(o); upgrade(o); hook(o) })
	if r.code != 0 || calls != 2 || r.out != "No changes.\n" {
		t.Errorf("no-changes: rc %d, %d calls, out %q", r.code, calls, r.out)
	}
	calls = 0
	root2 := newRepo(t)
	r = run(t, root2, "n\n", hook)
	if r.code == 0 || calls != 0 {
		t.Errorf("declined: rc %d, %d calls", r.code, calls)
	}
}

// Red when init stops calling InSyncFolder on the repo: the repo sits in a OneDrive folder, and
// the warning must name the provider and [worktree] root, without failing the run.
func TestWarnsRepoInSyncFolder(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "OneDrive - Bedrijf", "repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir, "init", "-q", "-b", "main")
	dir, _ = filepath.EvalSymlinks(dir)
	r := run(t, dir, "", yes)
	if r.code != 0 {
		t.Fatalf("code %d, stderr: %s", r.code, r.err)
	}
	if !strings.Contains(r.err, "warning:") || !strings.Contains(r.err, "OneDrive") || !strings.Contains(r.err, "[worktree] root") {
		t.Errorf("no sync warning naming OneDrive and [worktree] root:\n%s", r.err)
	}
}

// Red when init stops resolving [worktree] root: the repo is outside any sync folder, the
// configured absolute root is inside a Dropbox folder.
func TestWarnsWorktreeRootInSyncFolder(t *testing.T) {
	root := newRepo(t)
	wt := filepath.Join(t.TempDir(), "Dropbox", "wt")
	if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte("[worktree]\nroot = '"+wt+"'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := run(t, root, "", yes)
	if r.code != 0 {
		t.Fatalf("code %d, stderr: %s", r.code, r.err)
	}
	if !strings.Contains(r.err, "Dropbox") || !strings.Contains(r.err, "[worktree] root") {
		t.Errorf("no warning for the worktree root:\n%s", r.err)
	}
}

// Red when the warning appears without a sync folder.
func TestNoSyncWarningOutsideSyncFolder(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", yes)
	if r.code != 0 || strings.Contains(r.err, "sync folder") {
		t.Errorf("code %d, unexpected sync warning:\n%s", r.code, r.err)
	}
}

// Red when init derives the repo from --show-toplevel instead of worktreeroot.MainCheckout: the
// linked worktree lies outside the sync folder, its main checkout inside OneDrive - Bedrijf.
func TestWarnsMainCheckoutInSyncFolderFromLinkedWorktree(t *testing.T) {
	base := t.TempDir()
	main := filepath.Join(base, "OneDrive - Bedrijf", "repo")
	if err := os.MkdirAll(main, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, main, "init", "-q", "-b", "main")
	gitIn(t, main, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "init")
	linked := filepath.Join(base, "linked")
	gitIn(t, main, "worktree", "add", "-q", "-b", "extra", linked)
	linked, _ = filepath.EvalSymlinks(linked)
	r := run(t, linked, "", yes)
	if r.code != 0 {
		t.Fatalf("code %d, stderr: %s", r.code, r.err)
	}
	if !strings.Contains(r.err, "OneDrive") {
		t.Errorf("no warning for the main checkout in OneDrive:\n%s", r.err)
	}
}

// TestInitReportsMissingPowershellTools runs the real pack/powershell: a host without pwsh, and one
// with pwsh but without the PSScriptAnalyzer module, each name what is missing and which unit needs it.
func TestInitReportsMissingPowershellTools(t *testing.T) {
	cases := []struct {
		name   string
		noPwsh bool
		want   []string
		none   string
	}{
		// The module is reported too: it cannot be there without pwsh.
		{"no pwsh", true, []string{
			"missing dependency: pwsh (needed by: powershell-lint-check)\n",
			"missing dependency: PSScriptAnalyzer (needed by: powershell-lint-check)\n",
		}, ""},
		{"no module", false, []string{"missing dependency: PSScriptAnalyzer (needed by: powershell-lint-check)\n"}, "missing dependency: pwsh"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := newRepo(t)
			r := run(t, root, "", func(o *Options) {
				o.Yes = true
				o.Packs = os.DirFS("../../pack")
				o.AddPacks = []string{"powershell"}
				o.Level = "strict" // light has powershell-lint-check off, and needs nothing
				o.Deps = deps.Checker{
					LookPath: func(name string) (string, error) {
						if name == "pwsh" && c.noPwsh {
							return "", errors.New("no")
						}
						return "/usr/bin/" + name, nil
					},
					Run: func(name string, _ ...string) error {
						if name == "pwsh" {
							return errors.New("exit 1")
						}
						return nil
					},
				}
			})
			if r.code != 0 || (c.none != "" && strings.Contains(r.err, c.none)) {
				t.Fatalf("rc %d err %q", r.code, r.err)
			}
			for _, w := range c.want {
				if !strings.Contains(r.err, w) {
					t.Fatalf("err lacks %q: %q", w, r.err)
				}
			}
		})
	}
}

const noChangesText = "No changes."

// Classification: cli-output. Fails when an upgrade without changes prints `No changes.` before
// the hook check, the label sync or the host.toml note instead of as the very last line.
func TestNoChangesIsLastLineOfCombinedOutput(t *testing.T) {
	root := newRepo(t)
	var calls []syncCall
	if r := run(t, root, "", all(labels, yes, recordSync(&calls, nil))); r.code != 0 {
		t.Fatalf("init: rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	var buf bytes.Buffer
	o := Options{
		Dir:             root,
		Version:         "dev",
		Packs:           testPacks(),
		Deps:            allPresent(),
		In:              strings.NewReader(""),
		Out:             &buf,
		Err:             &buf,
		Yes:             true,
		Upgrade:         true,
		Labels:          true,
		HostTOML:        hostTOMLFor(t),
		TailscaleIP:     func() (string, error) { return "", errors.New("no tailscale in tests") },
		ProbeAgentsView: func(context.Context, string) (bool, error) { return false, nil },
		CheckHooks:      func(_ string, w io.Writer) { _, _ = io.WriteString(w, "HOOKS\n") },
		SyncLabels: func(_ string, _ bool, out, _ io.Writer) error {
			_, _ = io.WriteString(out, "LABELS\n")
			return nil
		},
	}
	if code := Run(o); code != 0 {
		t.Fatalf("rc %d\n%s", code, buf.String())
	}
	got := buf.String()
	if !strings.HasSuffix(got, "\n"+noChangesText+"\n") && got != noChangesText+"\n" {
		t.Fatalf("No changes. is not the last line:\n%s", got)
	}
	for _, want := range []string{"HOOKS", "LABELS", "host.toml"} {
		i := strings.Index(got, want)
		if i < 0 || i > strings.LastIndex(got, noChangesText) {
			t.Errorf("%q missing or after the last line:\n%s", want, got)
		}
	}
}

// Classification: cli-output. Fails when `No changes.` is printed although files were written.
func TestNoChangesAbsentWhenFilesChange(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", yes)
	if r.code != 0 || strings.Contains(r.out, noChangesText) || strings.Contains(r.err, noChangesText) {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
}

// A second prompt on the same input finds EOF, not a second buffered reader: the host
// question is declined, the files of the first answer stay.
func TestInitSecondPromptOnEOF(t *testing.T) {
	root := newRepo(t)
	host := hostTOMLFor(t)
	r := run(t, root, "y\n", withTailscale("100.64.0.1"))
	if r.code != 0 || !exists(root, ".claude/hooks/lighthouse/g.sh") {
		t.Fatalf("rc %d\n%s%s", r.code, r.out, r.err)
	}
	if !strings.Contains(r.out, "Write "+host+"? [y/N] ") {
		t.Fatalf("host question missing:\n%s", r.out)
	}
	if _, err := os.Stat(host); err == nil {
		t.Fatal("host.toml was written without an answer")
	}
}

func TestInitDeclinesOnDevNull(t *testing.T) {
	root := newRepo(t)
	before := snapshot(t, root)
	r := run(t, root, "", nil)
	if r.code != 1 || !sameSnapshot(before, snapshot(t, root)) {
		t.Fatalf("rc %d, files changed\n%s%s", r.code, r.out, r.err)
	}
}

// TestFreshInitPythonGateUsesSelector pins the default test gate of the real pack/python to the
// selector. It turns red when the fragment goes back to a bare `uv run pytest -q`.
func TestFreshInitPythonGateUsesSelector(t *testing.T) {
	root := newRepo(t)
	write(t, root, "pyproject.toml", "")
	r := run(t, root, "", func(o *Options) {
		o.Packs = os.DirFS("../../pack")
		o.Yes = true
	})
	if r.code != 0 {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
	if got := read(t, root, "lighthouse.toml"); !strings.Contains(got, `command = "`+pythonGateSelector+`"`) {
		t.Fatalf("lighthouse.toml = %q", got)
	}
}
