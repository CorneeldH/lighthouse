package architecture

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const fixtureGoMod = "module example.com/fx\n\ngo 1.21\n"

// fixtureRepo is a git repo in a temp dir with the given files and the pack headings, all
// staged, with no git or go env leaking in. It returns the root.
func fixtureRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	for _, name := range []string{"GIT_DIR", "GIT_INDEX_FILE", "GIT_WORK_TREE"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	headings, err := os.ReadFile("../../pack/core/headings.toml")
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]string{".lighthouse/headings.toml": string(headings)}
	for p, c := range files {
		all[p] = c
	}
	for p, c := range all {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return root
}

const (
	fixtureMainFile = "cmd/lighthouse/main.go"
	fixtureMain     = "// Command lighthouse is the binary.\npackage main\n\nimport _ \"example.com/fx/a\"\n\nfunc main() {}\n"
	fixtureFactory  = "# Factory\n"
)

// withFactory adds the binary, a factory doc and area zbin, which claims cmd/lighthouse, to files,
// for the tests that build their own map. It changes files and returns it.
func withFactory(files map[string]string) map[string]string {
	files[fixtureMainFile] = fixtureMain
	files[fxFactoryDoc] = fixtureFactory
	files["docs/areas/zbin.md"] = "zbin\n"
	files["docs/architecture/zbin.md"] = "---\narea: zbin\nsummary: The binary.\npackages: [cmd/lighthouse]\n---\n# Zbin\n" + sixHeadings()
	return files
}

// pathWithOnlyGit sets PATH to a temp dir holding only a symlink to git, so go is not found.
func pathWithOnlyGit(t *testing.T) {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Symlink(git, filepath.Join(dir, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}
