package policy

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/gitenvscrub"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// sourceRepo builds a local repository with orgs/x/policy.toml and returns it with its head sha.
func sourceRepo(t *testing.T) (repo, sha string) {
	t.Helper()
	repo = t.TempDir()
	git(t, repo, "init", "--quiet")
	dir := filepath.Join(repo, "orgs", "x")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "policy.toml"), []byte("format = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "--quiet", "-m", "policy")
	return repo, git(t, repo, "rev-parse", "HEAD")
}

func TestCacheRoot(t *testing.T) {
	abs := t.TempDir()
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"xdg", map[string]string{"XDG_STATE_HOME": abs}, filepath.Join(abs, "lighthouse", "policy")},
		{"home", map[string]string{"HOME": abs}, filepath.Join(abs, ".local", "state", "lighthouse", "policy")},
		{"relative", map[string]string{"XDG_STATE_HOME": "rel", "HOME": "h"}, ""},
		{"none", map[string]string{}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CacheRoot(func(k string) string { return tt.env[k] }); got != tt.want {
				t.Errorf("CacheRoot = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEnsureFetchesPinnedShaIntoCache(t *testing.T) {
	repo, sha := sourceRepo(t)
	root := filepath.Join(t.TempDir(), "cache")
	src := Source{URL: repo, Path: "orgs/x"}
	dir, err := Ensure(root, src, sha)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(dir, root+string(filepath.Separator)) {
		t.Errorf("dir %q not under root %q", dir, root)
	}
	if _, err := os.Stat(filepath.Join(dir, "policy.toml")); err != nil {
		t.Errorf("policy.toml missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		t.Error("cache dir carries a .git")
	}
}

func TestEnsureOfflineFromCache(t *testing.T) {
	repo, sha := sourceRepo(t)
	root := filepath.Join(t.TempDir(), "cache")
	src := Source{URL: repo, Path: "orgs/x"}
	first, err := Ensure(root, src, sha)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	again, err := Ensure(root, src, sha)
	if err != nil {
		t.Fatalf("offline Ensure: %v", err)
	}
	if again != first {
		t.Errorf("dir = %q, want %q", again, first)
	}
	if _, err := os.Stat(filepath.Join(again, "policy.toml")); err != nil {
		t.Errorf("policy.toml missing: %v", err)
	}
	if _, err := Read(again); err != nil {
		t.Errorf("Read of the cached dir: %v", err)
	}
}

func TestEnsureUnknownShaFailsClearly(t *testing.T) {
	repo, _ := sourceRepo(t)
	root := filepath.Join(t.TempDir(), "cache")
	src := Source{URL: repo, Path: "orgs/x"}
	sha := strings.Repeat("a", 40)
	_, err := Ensure(root, src, sha)
	if err == nil {
		t.Fatal("want error")
	}
	for _, want := range []string{repo, sha, "not in cache", "fatal"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 0 {
		t.Errorf("root holds %v after a failed fetch", entries)
	}
}

func TestEnsureIgnoresPartialCache(t *testing.T) {
	repo, sha := sourceRepo(t)
	root := filepath.Join(t.TempDir(), "cache")
	if err := os.MkdirAll(filepath.Join(root, ".tmp-stale"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := Ensure(root, Source{URL: repo, Path: "orgs/x"}, sha); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureRejectsBadRefAndMissingPath(t *testing.T) {
	repo, sha := sourceRepo(t)
	root := filepath.Join(t.TempDir(), "cache")
	if _, err := Ensure(root, Source{URL: repo}, "main"); err == nil {
		t.Error("want error for a non-sha ref")
	}
	if _, err := Ensure(root, Source{URL: repo, Path: "nope"}, sha); err == nil {
		t.Error("want error for a path not in the repository")
	}
}

func TestLatestReturnsHeadSha(t *testing.T) {
	repo, sha := sourceRepo(t)
	got, err := Latest(Source{URL: repo})
	if err != nil {
		t.Fatal(err)
	}
	if got != sha {
		t.Errorf("Latest = %q, want %q", got, sha)
	}
}

func TestEnsureRejectsSymlinkPath(t *testing.T) {
	repo, _ := sourceRepo(t)
	if err := os.Symlink("orgs/x", filepath.Join(repo, "link")); err != nil {
		t.Skip(err)
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "--quiet", "-m", "link")
	sha := git(t, repo, "rev-parse", "HEAD")
	root := filepath.Join(t.TempDir(), "cache")
	if _, err := Ensure(root, Source{URL: repo, Path: "link"}, sha); err == nil {
		t.Error("want error for a symlinked path")
	}
}

// Fails when the variables gitEnv drops drift from the list gitenvscrub keeps.
func TestRepoVarsMatchGitenvscrub(t *testing.T) {
	if !slices.Equal(repoVars, gitenvscrub.Vars) {
		t.Errorf("repoVars = %v, want gitenvscrub.Vars %v", repoVars, gitenvscrub.Vars)
	}
}

func TestGitEnvScrubsRepoVars(t *testing.T) {
	in := []string{"A=1", "GIT_ALLOW_PROTOCOL=ext"}
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR",
		"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_PREFIX"} {
		in = append(in, name+"=x")
	}
	got := gitEnv(in)
	want := []string{"A=1", "GIT_ALLOW_PROTOCOL=" + allowedProtocols, "GIT_TERMINAL_PROMPT=0"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("gitEnv = %v, want %v", got, want)
	}
}

// Fails when a URL that reads as a git option runs the command it carries.
func TestGitCallsTreatURLAsRepositoryNotOption(t *testing.T) {
	_, sha := sourceRepo(t)
	pwn := filepath.Join(t.TempDir(), "PWN")
	src := Source{URL: "--upload-pack=touch " + pwn + ";"}
	if _, err := Latest(src); err == nil {
		t.Error("Latest: want error")
	}
	if _, err := Ensure(filepath.Join(t.TempDir(), "cache"), src, sha); err == nil {
		t.Error("Ensure: want error")
	}
	if _, err := os.Stat(pwn); err == nil {
		t.Errorf("%s exists: the URL ran as --upload-pack", pwn)
	}
}

// Fails when a transport helper (ext::) runs, even with a git config that allows it.
func TestGitCallsRefuseTransportHelpers(t *testing.T) {
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "protocol.allow")
	t.Setenv("GIT_CONFIG_VALUE_0", "always")
	pwn := filepath.Join(t.TempDir(), "PWN")
	src := Source{URL: "ext::sh -c touch% " + pwn}
	if _, err := Latest(src); err == nil {
		t.Error("Latest: want error")
	}
	if _, err := os.Stat(pwn); err == nil {
		t.Errorf("%s exists: the ext:: helper ran", pwn)
	}
}

// Fails when a symlink in the middle of the path lets Ensure move a directory from outside
// the checkout into the cache.
func TestEnsureRefusesIntermediateSymlink(t *testing.T) {
	victim := t.TempDir()
	secret := filepath.Join(victim, "secret")
	if err := os.MkdirAll(secret, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secret, "policy.toml"), []byte("format = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo, _ := sourceRepo(t)
	if err := os.Symlink(victim, filepath.Join(repo, "a")); err != nil {
		t.Skip(err)
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "--quiet", "-m", "link")
	sha := git(t, repo, "rev-parse", "HEAD")
	root := filepath.Join(t.TempDir(), "cache")
	if _, err := Ensure(root, Source{URL: repo, Path: "a/secret"}, sha); err == nil {
		t.Error("want error for a path through a symlink")
	}
	if _, err := os.Stat(filepath.Join(secret, "policy.toml")); err != nil {
		t.Errorf("victim directory changed: %v", err)
	}
}
