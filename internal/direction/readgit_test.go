package direction

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

var readGitSrc = protocol.Source{Kind: "github", Repo: "O/r"}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.name=T", "-c", "user.email=t@example.org"}, args...)
	out, err := exec.Command("git", full...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// gitFixture is the direction fixture committed on main; with push, a bare origin has main too.
func gitFixture(t *testing.T, push bool) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root := fixture(t, nil)
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "add", ".")
	git(t, root, "commit", "-q", "-m", "init")
	if push {
		origin := filepath.Join(t.TempDir(), "origin.git")
		git(t, root, "clone", "-q", "--bare", root, origin)
		git(t, root, "remote", "add", "origin", origin)
		git(t, root, "fetch", "-q", "origin")
	}
	return root
}

func readGit(t *testing.T, root string) Direction {
	t.Helper()
	d, err := Read(root, readGitSrc)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	return d
}

// Classification: integration; guards the git fields of a clean pushed repo.
func TestReadGitClean(t *testing.T) {
	root := gitFixture(t, true)
	d := readGit(t, root)
	if !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(d.Commit) || d.Commit != git(t, root, "rev-parse", "HEAD") {
		t.Errorf("Commit = %q", d.Commit)
	}
	if d.DefaultBranch != "main" {
		t.Errorf("DefaultBranch = %q, want main without [forge] default_branch", d.DefaultBranch)
	}
	if d.Branch != "main" || d.Dirty || !d.OnOrigin {
		t.Errorf("Branch=%q Dirty=%v OnOrigin=%v", d.Branch, d.Dirty, d.OnOrigin)
	}
}

// Classification: integration; guards the blob link of every document of a clean pushed repo.
func TestReadGitCleanLinks(t *testing.T) {
	d := readGit(t, gitFixture(t, true))
	if d.Strategy == nil || d.Strategy.URL != readGitSrc.BlobURL(d.Commit, "docs/strategy.md") {
		t.Errorf("strategy URL = %+v", d.Strategy)
	}
	if len(d.Areas) != 2 {
		t.Fatalf("areas = %+v", d.Areas)
	}
	for _, a := range d.Areas {
		if a.URL != readGitSrc.BlobURL(d.Commit, a.Path) {
			t.Errorf("area %s URL = %q", a.Name, a.URL)
		}
	}
}

func areaByName(t *testing.T, d Direction, name string) Area {
	t.Helper()
	for _, a := range d.Areas {
		if a.Name == name {
			return a
		}
	}
	t.Fatalf("no area %s", name)
	return Area{}
}

// Classification: integration; guards the per-document link rule: only the dirty document loses it.
func TestReadGitDirtyDocument(t *testing.T) {
	root := gitFixture(t, true)
	p := filepath.Join(root, "docs/areas/core.md")
	if err := os.WriteFile(p, []byte(validArea("- **N1** anders → init\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	d := readGit(t, root)
	if !d.Dirty {
		t.Error("Dirty = false")
	}
	if u := areaByName(t, d, "core").URL; u != "" {
		t.Errorf("dirty area URL = %q", u)
	}
	if u := areaByName(t, d, "init").URL; u == "" {
		t.Error("clean area lost its URL")
	}
	if d.Strategy.URL == "" {
		t.Error("clean strategy lost its URL")
	}
}

// Classification: integration; guards that an untracked document has no link and counts as dirty.
func TestReadGitUntracked(t *testing.T) {
	root := gitFixture(t, true)
	if err := os.WriteFile(filepath.Join(root, "docs/areas/new.md"), []byte(validArea("- **N1** x → core\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	d := readGit(t, root)
	if !d.Dirty || areaByName(t, d, "new").URL != "" {
		t.Errorf("Dirty=%v URL=%q", d.Dirty, areaByName(t, d, "new").URL)
	}
	if areaByName(t, d, "core").URL == "" {
		t.Error("tracked area lost its URL")
	}
}

// Classification: integration; guards that a gitignored document gets no link (it would 404).
func TestReadGitIgnoredDocument(t *testing.T) {
	root := gitFixture(t, true)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("docs/areas/new.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", ".gitignore")
	git(t, root, "commit", "-q", "-m", "ignore")
	git(t, root, "push", "-q", "origin", "main")
	if err := os.WriteFile(filepath.Join(root, "docs/areas/new.md"), []byte(validArea("- **N1** x → core\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if u := areaByName(t, readGit(t, root), "new").URL; u != "" {
		t.Errorf("ignored area URL = %q", u)
	}
}

// Classification: integration; guards that a commit that origin lacks gives no link at all.
func TestReadGitNotOnOrigin(t *testing.T) {
	root := gitFixture(t, true)
	if err := os.WriteFile(filepath.Join(root, "docs/a.md"), []byte("y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, root, "commit", "-q", "-am", "local")
	d := readGit(t, root)
	if d.OnOrigin || d.Commit == "" {
		t.Fatalf("OnOrigin=%v Commit=%q", d.OnOrigin, d.Commit)
	}
	if d.Strategy.URL != "" || areaByName(t, d, "core").URL != "" || areaByName(t, d, "init").URL != "" {
		t.Errorf("links without origin: %+v", d)
	}
}

// Classification: integration; guards Branch being empty on a detached HEAD.
func TestReadGitDetachedBranch(t *testing.T) {
	root := gitFixture(t, true)
	git(t, root, "checkout", "-q", "--detach")
	if b := readGit(t, root).Branch; b != "" {
		t.Errorf("Branch = %q", b)
	}
}

// Classification: integration; guards that [forge] default_branch names the branch OnOrigin is
// measured against.
func TestReadGitDefaultBranchFromConfig(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	root := fixture(t, map[string]string{"lighthouse.toml": strings.Replace(validTOML, `repo = "O/r"`, "repo = \"O/r\"\ndefault_branch = \"master\"", 1)})
	git(t, root, "init", "-q", "-b", "master")
	git(t, root, "add", ".")
	git(t, root, "commit", "-q", "-m", "init")
	origin := filepath.Join(t.TempDir(), "origin.git")
	git(t, root, "clone", "-q", "--bare", root, origin)
	git(t, root, "remote", "add", "origin", origin)
	git(t, root, "fetch", "-q", "origin")
	d := readGit(t, root)
	if d.DefaultBranch != "master" {
		t.Errorf("DefaultBranch = %q, want master", d.DefaultBranch)
	}
	if !d.OnOrigin {
		t.Error("OnOrigin = false with origin/master")
	}
}

// Classification: integration; guards a root without git: empty git fields, no links, no error.
func TestReadNoGit(t *testing.T) {
	root := fixture(t, nil)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
	d := readGit(t, root)
	if d.Commit != "" || d.Branch != "" || d.Dirty || d.OnOrigin {
		t.Errorf("git fields = %+v", d)
	}
	if d.Strategy == nil || d.Strategy.URL != "" || len(d.Areas) != 2 || d.Areas[0].URL != "" {
		t.Errorf("data = %+v", d)
	}
}

// Classification: integration; guards that every git call of Read starts with --no-optional-locks,
// so a read-only panel never takes the index lock of a running git.
func TestReadGitCallsUseNoOptionalLocks(t *testing.T) {
	root := gitFixture(t, true)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "argv.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + log + "'\nexec '" + realGit + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	readGit(t, root)
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) < 4 {
		t.Fatalf("only %d git calls logged: %q", len(lines), lines)
	}
	for _, l := range lines {
		if !strings.HasPrefix(l, "--no-optional-locks ") {
			t.Errorf("git call without --no-optional-locks: %q", l)
		}
	}
}

// Classification: integration; guards that a git status that fails is not reported as clean.
func TestReadGitStatusFails(t *testing.T) {
	root := gitFixture(t, true)
	if err := os.WriteFile(filepath.Join(root, ".git", "index"), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := readGit(t, root)
	if d.Commit == "" {
		t.Fatal("Commit is empty: the fixture no longer reaches git status")
	}
	if !d.Dirty {
		t.Error("Dirty = false after a failed git status")
	}
	if d.Strategy.URL != "" {
		t.Errorf("strategy URL = %q", d.Strategy.URL)
	}
}
