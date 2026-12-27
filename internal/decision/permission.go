package decision

import (
	"net/url"
	"path/filepath"
	"slices"
	"strings"
)

// ObjectPermissionOf names the permission prompt of a session for one tool and path as the object
// of a decision: "<session>:<tool>:<path>". The three parts are percent-encoded, so a colon in
// any of them cannot be mistaken for a separator. The object never starts with "permission:",
// which is the trigger key of a permission resume.
func ObjectPermissionOf(sessionID, tool, path string) string {
	return url.QueryEscape(sessionID) + ":" + url.QueryEscape(tool) + ":" + url.QueryEscape(path)
}

// ParseObjectPermission is the inverse of ObjectPermissionOf; ok is false for any other shape and
// for an empty part.
func ParseObjectPermission(obj string) (sessionID, tool, path string, ok bool) {
	parts := strings.Split(obj, ":")
	if len(parts) != 3 {
		return "", "", "", false
	}
	var out [3]string
	for i, part := range parts {
		v, err := url.QueryUnescape(part)
		if err != nil || v == "" {
			return "", "", "", false
		}
		out[i] = v
	}
	return out[0], out[1], out[2], true
}

// PermissionPrompt is what the floor knows of a permission prompt. Path is the path the hook
// resolved (symlinks followed) when Resolved is true, else the path as the tool named it.
type PermissionPrompt struct {
	Tool, Path        string
	Missing, Resolved bool
}

// floorTools are the tools whose prompt an allow rule of one path can cover.
var floorTools = map[string]bool{"Edit": true, "Write": true, "Read": true}

// ruleChars are the characters a path may not hold: glob characters of an allow rule and the
// separators of a rule list.
const ruleChars = "*?[]{},()"

// protectedNames are the files, at the root of the worktree, with which a run changes its own
// hooks, rights or CI.
var protectedNames = []string{"lighthouse.toml", ".mcp.json", ".gitmodules", "AGENTS.md", "CLAUDE.md"}

// PermissionFloor is the part of the permission decision that never goes to a judge: ok is false,
// with the reason in why, when the prompt must go to the human. It is lexical and pure: symlinks
// are the hook's to resolve (Resolved), and it cannot tell a directory from a file, only a path
// that ends in a slash; the hook leaves an existing directory unresolved. When Resolved is true, worktree must be the resolved worktree too (the
// ResolvedWorktree of the note, else the same spelling): a path and a root spelled through
// different symlinks never match.
func PermissionFloor(p PermissionPrompt, worktree string) (ok bool, why string) {
	if why := refusePrompt(p); why != "" {
		return false, why
	}
	if why := refuseLocation(p.Path, worktree); why != "" {
		return false, why
	}
	return true, ""
}

// refusePrompt is the reason the tool or the shape of the path is refused, else "".
func refusePrompt(p PermissionPrompt) string {
	switch {
	case p.Missing:
		return "the path does not exist"
	case !floorTools[p.Tool]:
		return "tool " + p.Tool + " has no single path"
	case p.Path == "":
		return "the prompt has no path"
	case strings.ContainsAny(p.Path, ruleChars):
		return "the path has a glob or rule character"
	case strings.HasSuffix(p.Path, "/"):
		return "the path is a directory"
	case !p.Resolved:
		return "the path is not resolved"
	}
	return ""
}

// refuseLocation is the reason the path is not a plain file inside the worktree, else "".
func refuseLocation(path, worktree string) string {
	if worktree == "" || !filepath.IsAbs(worktree) || !filepath.IsAbs(path) {
		return "the worktree or the path is not absolute"
	}
	if slices.Contains(strings.Split(path, "/"), "..") {
		return "the path has .."
	}
	rel, err := filepath.Rel(filepath.Clean(worktree), filepath.Clean(path))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "the path is outside the worktree"
	}
	if protectedPath(rel) {
		return "the path changes hooks, rights or CI of the run"
	}
	return ""
}

// protectedPath reports whether rel, slash-separated and inside the worktree, is a path a run
// must not change on its own say.
func protectedPath(rel string) bool {
	rel = filepath.ToSlash(rel)
	segs := strings.Split(rel, "/")
	if slices.ContainsFunc(segs, isControlDir) {
		return true
	}
	if len(segs) >= 2 && strings.EqualFold(segs[0], ".github") && strings.EqualFold(segs[1], "workflows") {
		return true
	}
	return slices.ContainsFunc(protectedNames, func(n string) bool { return strings.EqualFold(rel, n) })
}

// controlDirs are the directories that hold git, Claude Code or lighthouse control files: the
// hooks in .claude run the binary under .lighthouse/bin, and the pack manages .lighthouse.
var controlDirs = []string{".git", ".claude", ".lighthouse"}

// isControlDir reports whether a path segment is a directory that holds control files.
func isControlDir(seg string) bool {
	return slices.ContainsFunc(controlDirs, func(d string) bool { return strings.EqualFold(seg, d) })
}
