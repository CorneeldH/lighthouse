package direction

import (
	"os/exec"
	"strings"
)

// gitInfo is what Read knows of the git state of root; every field is zero when root has no readable HEAD.
type gitInfo struct {
	Commit, Branch  string
	Dirty, OnOrigin bool
}

// gitOut runs git in root and returns its trimmed stdout; ok is false on any failure. The
// --no-optional-locks flag keeps a read from taking the index lock of a running git.
func gitOut(root string, args ...string) (string, bool) {
	full := append([]string{"--no-optional-locks", "-C", root}, args...)
	out, err := exec.Command("git", full...).Output()
	return strings.TrimSpace(string(out)), err == nil
}

// defaultBranchName is the default branch of [forge] default_branch; unset means main.
func defaultBranchName(configured string) string {
	if configured == "" {
		return "main"
	}
	return configured
}

// gitState reads HEAD, the branch, whether a document in docPaths is uncommitted (also when
// untracked) and whether HEAD is reachable from origin/<defaultBranch>. A status that cannot be
// read counts as dirty: an unreadable state is never reported as clean.
func gitState(root string, docPaths []string, defaultBranch string) gitInfo {
	commit, ok := gitOut(root, "rev-parse", "HEAD")
	if !ok {
		return gitInfo{}
	}
	info := gitInfo{Commit: commit}
	info.Branch, _ = gitOut(root, "symbolic-ref", "--short", "-q", "HEAD")
	if len(docPaths) > 0 {
		st, ok := gitOut(root, append([]string{"status", "--porcelain", "--"}, docPaths...)...)
		info.Dirty = !ok || st != ""
	}
	_, info.OnOrigin = gitOut(root, "merge-base", "--is-ancestor", "HEAD", "origin/"+defaultBranch)
	return info
}

// linkable is whether a blob link to the committed version of rel is right: rel is tracked and
// has no uncommitted change. A gitignored file is not tracked and would 404.
func linkable(root, rel string) bool {
	if _, ok := gitOut(root, "ls-files", "--error-unmatch", "--", rel); !ok {
		return false
	}
	st, ok := gitOut(root, "status", "--porcelain", "--", rel)
	return ok && st == ""
}
