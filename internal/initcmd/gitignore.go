package initcmd

import (
	"bytes"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

const gitignorePath = ".gitignore"

// workIgnoreRule is the .gitignore rule for the work files (specs and plans) that
// the configured spec and plan folders point at after init: the rest of .lighthouse/ stays tracked.
const workIgnoreRule = "/.lighthouse/work/"

// worktreeIgnoreRule is the .gitignore rule for the configured worktree root, anchored at the
// repository root, or "" when the root lies outside the repository (absolute, or up through `..`)
// or is the repository itself: then there is nothing for the main checkout to ignore.
func worktreeIgnoreRule(value string) string {
	if value == "" {
		value = ".claude/worktrees"
	}
	if filepath.IsAbs(value) || strings.HasPrefix(value, "/") || strings.HasPrefix(value, `\`) {
		return ""
	}
	clean := path.Clean(filepath.ToSlash(value))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return ""
	}
	return "/" + clean + "/"
}

// gitIgnores reports whether git, with every ignore source, already ignores a path below rule.
func gitIgnores(root, rule string) bool {
	probe := strings.TrimPrefix(rule, "/") + "x"
	return exec.Command("git", "-C", root, "check-ignore", "-q", "--", probe).Run() == nil
}

// gitIgnoresFile reports whether git, with every ignore source, ignores the file rel.
func gitIgnoresFile(root, rel string) bool {
	return exec.Command("git", "-C", root, "check-ignore", "-q", "--", rel).Run() == nil
}

// ensureGitignore returns old with rule at the end, in the line ending of the document; old itself
// when a line already has exactly that rule.
func ensureGitignore(old []byte, rule string) []byte {
	for l := range strings.Lines(string(old)) {
		if strings.TrimSpace(l) == rule {
			return old
		}
	}
	eol := "\n"
	if bytes.Contains(old, []byte("\r\n")) {
		eol = "\r\n"
	}
	out := append([]byte(nil), old...)
	if len(out) > 0 && out[len(out)-1] != '\n' {
		out = append(out, eol...)
	}
	return append(out, rule+eol...)
}
