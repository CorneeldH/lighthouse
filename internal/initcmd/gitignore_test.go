package initcmd

import (
	"github.com/BurntSushi/toml"
	"os/exec"
	"strings"
	"testing"
)

func TestInitIgnoresWorktreeRoot(t *testing.T) {
	root := newRepo(t)
	r := run(t, root, "", all(yes))
	if r.code != 0 {
		t.Fatalf("init: %s", r.err)
	}
	if got := read(t, root, ".gitignore"); !strings.Contains(got, "/.claude/worktrees/\n") {
		t.Errorf(".gitignore lacks the worktree root:\n%s", got)
	}
	if err := exec.Command("git", "-C", root, "check-ignore", "-q", ".claude/worktrees/x").Run(); err != nil {
		t.Errorf("git does not ignore the worktree root: %v", err)
	}
	r = run(t, root, "", all(yes, upgrade))
	if r.code != 0 || !strings.Contains(r.out, "No changes.") {
		t.Errorf("upgrade rc %d, want No changes.:\n%s%s", r.code, r.out, r.err)
	}
}

func TestInitKeepsIgnoredWorktreeRoot(t *testing.T) {
	root := newRepo(t)
	write(t, root, ".gitignore", ".claude/\n.lighthouse/work/\n")
	r := run(t, root, "", all(yes))
	if r.code != 0 {
		t.Fatalf("init: %s", r.err)
	}
	if got := read(t, root, ".gitignore"); got != ".claude/\n.lighthouse/work/\n" {
		t.Errorf(".gitignore changed although git already ignores the root:\n%s", got)
	}
}

func TestWorktreeIgnoreRule(t *testing.T) {
	for _, tc := range []struct{ name, root, want string }{
		{"default", "", "/.claude/worktrees/"},
		{"relative", "wt/trees", "/wt/trees/"},
		{"dot slash", "./wt", "/wt/"},
		{"absolute outside", "/tmp/elsewhere", ""},
		{"parent", "../wt", ""},
		{"repo itself", ".", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := worktreeIgnoreRule(tc.root); got != tc.want {
				t.Errorf("worktreeIgnoreRule(%q) = %q, want %q", tc.root, got, tc.want)
			}
		})
	}
}

const (
	keySpecs  = "paths.specs"
	keyPlans  = "paths.plans"
	dirSpecs  = "old/specs"
	tomlName  = "lighthouse.toml"
	workSpecs = ".lighthouse/work/specs"
	nameSpecs = "specs"
)

// loadPaths reads [paths] of lighthouse.toml in root.
func loadPaths(t *testing.T, root string) map[string]string {
	t.Helper()
	var v struct {
		Paths map[string]string `toml:"paths"`
	}
	if _, err := toml.Decode(read(t, root, tomlName), &v); err != nil {
		t.Fatalf("lighthouse.toml: %v", err)
	}
	return v.Paths
}

func TestInitSetsWorkPathsAndIgnoreRule(t *testing.T) {
	root := newRepo(t)
	write(t, root, tomlName, "# my comment\n[project]\nlanguage = \"nl\"\n\n[paths]\nlabels = \"x.md\"\n")
	initYes(t, root)
	r := run(t, root, "", all(yes, upgrade))
	if r.code != 0 {
		t.Fatalf("upgrade: %s", r.err)
	}
	p := loadPaths(t, root)
	if p["specs"] != ".lighthouse/work/specs" || p["plans"] != ".lighthouse/work/plans" {
		t.Errorf("paths = %v", p)
	}
	if p["labels"] != "x.md" {
		t.Errorf("paths.labels changed: %v", p)
	}
	if got := read(t, root, tomlName); !strings.HasPrefix(got, "# my comment\n[project]\nlanguage = \"nl\"\n") {
		t.Errorf("rest of lighthouse.toml touched:\n%s", got)
	}
	if got := read(t, root, ".gitignore"); !strings.Contains(got, "\n/.lighthouse/work/\n") {
		t.Errorf(".gitignore lacks the work rule:\n%s", got)
	}
	if err := exec.Command("git", "-C", root, "check-ignore", "-q", ".lighthouse/work/specs/x.md").Run(); err != nil {
		t.Errorf("git does not ignore the work directory: %v", err)
	}
}

// upgradeRun runs init --upgrade --yes without input on root.
func upgradeRun(t *testing.T, root string) result {
	t.Helper()
	return run(t, root, "", all(yes, upgrade))
}

func TestInitKeepsExistingPathsValues(t *testing.T) {
	root := newRepo(t)
	write(t, root, tomlName, "[paths]\nspecs = \"notes/my-specs\"\n")
	initYes(t, root)
	r := upgradeRun(t, root)
	if strings.Count(r.err, "paths.specs") > 1 {
		t.Errorf("more than one note for paths.specs:\n%s", r.err)
	}
	p := loadPaths(t, root)
	if p["specs"] != "notes/my-specs" || p["plans"] != ".lighthouse/work/plans" {
		t.Errorf("paths = %v", p)
	}
}

func TestInitIsIdempotent(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	run(t, root, "", all(yes, upgrade))
	before := snapshot(t, root)
	r := run(t, root, "", all(yes, upgrade))
	if r.code != 0 || !strings.Contains(r.out, "No changes.") {
		t.Errorf("second upgrade rc %d:\n%s%s", r.code, r.out, r.err)
	}
	if !sameSnapshot(before, snapshot(t, root)) {
		t.Error("files changed on the second run")
	}
	if n := strings.Count(read(t, root, ".gitignore"), "/.lighthouse/work/"); n != 1 {
		t.Errorf("work rule appears %d times", n)
	}
}

func TestInitLeavesRestOfLighthouseDirTracked(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	run(t, root, "", all(yes, upgrade))
	if err := exec.Command("git", "-C", root, "check-ignore", "-q", ".lighthouse/headings.toml").Run(); err == nil {
		t.Error("git ignores .lighthouse/headings.toml")
	}
}

// noteLines returns the lines of stderr that mention key.
func noteLines(stderr, key string) []string {
	var out []string
	for _, l := range strings.Split(stderr, "\n") {
		if strings.Contains(l, key) {
			out = append(out, l)
		}
	}
	return out
}

func TestInitWarnsWhenSpecsPathIsTracked(t *testing.T) {
	root := newRepo(t)
	write(t, root, tomlName, "[paths]\nspecs = \""+dirSpecs+"\"\n")
	initYes(t, root)
	r := upgradeRun(t, root)
	if r.code != 0 {
		t.Fatalf("upgrade: %s", r.err)
	}
	lines := noteLines(r.err, keySpecs)
	if len(lines) != 1 || !strings.Contains(lines[0], dirSpecs) || !strings.Contains(lines[0], workSpecs) {
		t.Errorf("want one note for paths.specs, got %q", lines)
	}
	if got := loadPaths(t, root)[nameSpecs]; got != dirSpecs {
		t.Errorf("paths.specs changed to %q", got)
	}
}

func TestInitSilentForWorkSpecsPath(t *testing.T) {
	root := newRepo(t)
	initYes(t, root)
	r := upgradeRun(t, root)
	if got := append(noteLines(r.err, keySpecs), noteLines(r.err, keyPlans)...); len(got) != 0 {
		t.Errorf("unexpected notes: %q", got)
	}
}

func TestInitWarnsForPlansAndSpecsSeparately(t *testing.T) {
	root := newRepo(t)
	write(t, root, tomlName, "[paths]\nspecs = \""+dirSpecs+"\"\nplans = \"old/plans\"\n")
	initYes(t, root)
	r := upgradeRun(t, root)
	if n := len(noteLines(r.err, keySpecs)); n != 1 {
		t.Errorf("paths.specs notes = %d:\n%s", n, r.err)
	}
	if n := len(noteLines(r.err, keyPlans)); n != 1 {
		t.Errorf("paths.plans notes = %d:\n%s", n, r.err)
	}
}

func TestInitNormalisesWorkPathBeforeNote(t *testing.T) {
	for _, tc := range []struct{ name, value, want string }{
		{"trailing slash", dirSpecs + "/", `"` + dirSpecs + `"`},
		{"leading dash", "-odd", `"-odd"`},
		{"missing directory", "nope/specs", `"nope/specs"`},
		{"work value with slash", workSpecs + "/", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newRepo(t)
			write(t, root, tomlName, "[paths]\nspecs = \""+tc.value+"\"\n")
			initYes(t, root)
			lines := noteLines(upgradeRun(t, root).err, keySpecs)
			if tc.want == "" {
				if len(lines) != 0 {
					t.Fatalf("want silence, got %q", lines)
				}
				return
			}
			if len(lines) != 1 || !strings.Contains(lines[0], keySpecs+" = "+tc.want) {
				t.Errorf("want one note with %s, got %q", tc.want, lines)
			}
		})
	}
}

func TestWarnTrackedWorkPathsSilentWithoutKeyOrGit(t *testing.T) {
	var buf strings.Builder
	none := func(string) (string, bool, error) { return "", false, nil }
	warnTrackedWorkPaths(&buf, t.TempDir(), none)
	some := func(string) (string, bool, error) { return dirSpecs, true, nil }
	warnTrackedWorkPaths(&buf, t.TempDir(), some) // not a git repo: check-ignore exits 128
	if buf.Len() != 0 {
		t.Errorf("want silence, got %q", buf.String())
	}
}
