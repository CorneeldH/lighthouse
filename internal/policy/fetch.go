package policy

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// CacheRoot is <state>/lighthouse/policy, with <state> the XDG_STATE_HOME when that is
// absolute, else $HOME/.local/state when HOME is absolute. It is "" when neither is.
func CacheRoot(getenv func(string) string) string {
	state := getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home := getenv("HOME")
		if !filepath.IsAbs(home) {
			return ""
		}
		state = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(state, "lighthouse", "policy")
}

// Latest returns the commit id of the head of the source repository (git ls-remote).
func Latest(src Source) (string, error) {
	out, err := runGit("", "ls-remote", "--", src.URL, "HEAD")
	if err != nil {
		return "", fmt.Errorf("policy source %s: latest commit: %w", src.URL, err)
	}
	fields := strings.Fields(out)
	if len(fields) == 0 || !ValidRef(fields[0]) {
		return "", fmt.Errorf("policy source %s: no HEAD commit in %q", src.URL, out)
	}
	return fields[0], nil
}

// Ensure returns the cache directory of src at ref (a full commit id) under cacheRoot,
// fetching it first when it is not there yet. An existing directory is a cache hit and
// runs no git command.
func Ensure(cacheRoot string, src Source, ref string) (string, error) {
	if !ValidRef(ref) {
		return "", fmt.Errorf("policy ref %q is not a full commit id", ref)
	}
	target := filepath.Join(cacheRoot, src.Key(ref))
	if isDir(target) {
		return target, nil
	}
	if err := os.MkdirAll(cacheRoot, 0o700); err != nil {
		return "", fmt.Errorf("policy cache: %w", err)
	}
	if err := fetchInto(cacheRoot, target, src, ref); err != nil {
		return "", fmt.Errorf("policy source %s at %s: not in cache and fetch failed: %w", src.URL, ref, err)
	}
	return target, nil
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// fetchInto checks ref out in a temporary directory under root and moves the policy
// directory to target. A target that appears meanwhile (a concurrent Ensure) is a cache hit.
func fetchInto(root, target string, src Source, ref string) error {
	tmp, err := os.MkdirTemp(root, ".tmp-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err := checkout(tmp, src.URL, ref); err != nil {
		return err
	}
	content, err := policyDir(tmp, src.Path)
	if err != nil {
		return err
	}
	if err := os.Rename(content, target); err != nil && !isDir(target) {
		return err
	}
	return nil
}

func checkout(dir, url, ref string) error {
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"fetch", "--quiet", "--depth", "1", "--", url, ref},
		// A symlink in the policy becomes a plain file, so no path can lead out of the checkout.
		{"-c", "core.symlinks=false", "checkout", "--quiet", "FETCH_HEAD"},
	} {
		if _, err := runGit(dir, args...); err != nil {
			return err
		}
	}
	return nil
}

// policyDir returns the directory to cache out of a checkout, without the git metadata.
func policyDir(checkout, sub string) (string, error) {
	if err := os.RemoveAll(filepath.Join(checkout, ".git")); err != nil {
		return "", err
	}
	if sub == "" {
		return checkout, nil
	}
	dir := filepath.Join(checkout, filepath.FromSlash(sub))
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() {
		return "", fmt.Errorf("path %q is not a directory in the repository (a symlink does not count)", sub)
	}
	return dir, nil
}

func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv(os.Environ())
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// repoVars are the variables that point git at another repository, index, work tree or object
// store: the list of gitenvscrub.Vars, which a test keeps equal. gitenvscrub itself is for tests
// only, as importing it unsets them in the whole process.
var repoVars = []string{
	"GIT_DIR",
	"GIT_INDEX_FILE",
	"GIT_WORK_TREE",
	"GIT_COMMON_DIR",
	"GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES",
	"GIT_NAMESPACE",
	"GIT_PREFIX",
}

// allowedProtocols are the transports a policy source may use; it shuts out ext:: and the
// other remote helpers, whatever the git config allows.
const allowedProtocols = "file:git:http:https:ssh"

// gitEnv drops the repository variables a git hook sets, so a fetch never acts on the
// calling repository, limits the transports and turns off credential prompts.
func gitEnv(env []string) []string {
	out := make([]string, 0, len(env)+2)
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if name == "GIT_ALLOW_PROTOCOL" || slices.Contains(repoVars, name) {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "GIT_ALLOW_PROTOCOL="+allowedProtocols, "GIT_TERMINAL_PROMPT=0")
}
