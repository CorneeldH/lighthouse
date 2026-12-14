package hooks

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/hook"
	"github.com/CorneeldH/lighthouse/internal/levels"
)

// The fixed messages of worktree-check, word for word those of the bash hook it replaces.
const (
	worktreeMissingGit = "Worktree check: COULD NOT CHECK — missing tooling: git. " +
		"Nothing was checked, so this is no sign that the write is in a worktree."
	worktreeUncheckableHead = "\n" +
		"\n" +
		"Nothing was checked, so this is no sign that the write is in a worktree.\n" +
		"Convention: work that produces a commit starts in a worktree on its own branch\n" +
		"("
)

// loopCheckAfter is the number of symbolic links canonMissing follows before it checks for a
// loop, as gnulib's canonicalize does.
const loopCheckAfter = 20

// WorktreeCheck blocks a write into the main checkout while it is on the default branch:
// `forge.default_branch`, `main` when it is not set. At light it only warns, as a systemMessage
// with exit 0, and so it does at a main checkout of another repository than the session's: the
// block covers the session repo only (same git-common-dir as root). It checks the target file of
// the write, not the cwd. Escape hatch:
// `.claude/allow-main` in the repo root. Not fail-open: a check it cannot make blocks with
// COULD NOT CHECK (at light it warns). Only "not a git repository" and a payload without a file
// stay silent. root is the repo root of the session: its components.toml tells the level, and
// without that file the level is strict.
func WorktreeCheck(ctx context.Context, root, _ string, p hook.Payload) hook.Result {
	installed, _, err := levels.ReadInstalled(root)
	if err != nil {
		// The level is unknown, so whether this may only warn is too: fail closed.
		return hook.CouldNotCheck("Worktree check: COULD NOT CHECK — components.toml cannot be read: " + err.Error() + ".\n" +
			"Nothing was checked, so this is no sign that the write is in a worktree.\n")
	}
	warns := levels.WarnsOnly(installed.Level, "worktree-check")
	if _, err := exec.LookPath("git"); err != nil {
		return worktreeUncheckable(warns, worktreeMissingGit)
	}
	abs, res, stop := worktreeTarget(p.Raw, warns)
	if stop {
		return res
	}

	// The nearest directory that exists: the target of a Write does not have to.
	dir := filepath.Dir(abs)
	for !isDir(dir) && dir != "/" {
		dir = filepath.Dir(dir)
	}
	co, res, stop := mainCheckout(ctx, dir, warns)
	if stop {
		return res
	}
	protected, errText, ok := defaultBranch()
	if !ok {
		return worktreeCouldNot(warns, "the protected branch could not be read: "+orNoMessage(strings.TrimRight(errText, "\n"))+".")
	}
	if co.branch != protected {
		return hook.Result{}
	}
	// A write outside the session repo stays free of a block: it only warns.
	return worktreeVerdict(ctx, co, dir, abs, protected, warns || !inSessionRepo(ctx, root, co.common))
}

// inSessionRepo reports whether the repository with common git directory common is the one of
// the session at root. It compares the git-common-dir, not the toplevel, so a session in a linked
// worktree still owns its main checkout. A root git cannot read is no session repo.
func inSessionRepo(ctx context.Context, root, common string) bool {
	if root == "" {
		return false
	}
	raw, err := gitCombined(ctx, root, true, "rev-parse", "--git-common-dir")
	if err != nil {
		return false
	}
	sessionCommon, ok := physicalDir(root, gitpath.Native(raw))
	return ok && sessionCommon == common
}

// worktreeTarget reads the payload and resolves the file of the write to an absolute path. stop
// is true when res is the answer: a payload without a file is silent, one that cannot be read
// or resolved is uncheckable.
func worktreeTarget(raw []byte, warns bool) (abs string, res hook.Result, stop bool) {
	filePath, cwd, ok := readWritePayload(raw)
	if !ok {
		return "", worktreeCouldNot(warns, "the payload is not valid JSON."), true
	}
	if filePath == "" {
		return "", hook.Result{}, true
	}
	abs = filePath
	if !isAbsPath(filePath) {
		if cwd == "" {
			// When Getwd fails cwd stays "", as an unset $PWD in bash.
			cwd, _ = os.Getwd()
		}
		abs = cwd + "/" + filePath
	}
	canon, err := canonMissing(abs)
	if err != nil {
		return "", worktreeCouldNot(warns, "cannot resolve '"+abs+"': "+err.Error()+"."), true
	}
	return canon, hook.Result{}, false
}

// checkout is the main checkout a write lands in: its branch, and its git-common-dir.
type checkout struct{ branch, common string }

// mainCheckout looks at the repository of dir. stop is true when res is the answer: silence for
// no repository or a linked worktree (a linked worktree has its own --git-dir but shares
// --git-common-dir), uncheckable when git breaks.
func mainCheckout(ctx context.Context, dir string, warns bool) (co checkout, res hook.Result, stop bool) {
	rawGitDir, err := gitCombined(ctx, dir, true, "rev-parse", "--git-dir")
	if err != nil {
		if strings.Contains(rawGitDir, "not a git repository") {
			return co, hook.Result{}, true
		}
		return co, gitReadFailure(warns, dir, rawGitDir), true
	}
	rawGitCommon, err := gitCombined(ctx, dir, true, "rev-parse", "--git-common-dir")
	if err != nil {
		return co, gitReadFailure(warns, dir, rawGitCommon), true
	}
	gitDir, okDir := physicalDir(dir, gitpath.Native(rawGitDir))
	gitCommon, okCommon := physicalDir(dir, gitpath.Native(rawGitCommon))
	if !okDir || !okCommon {
		return co, worktreeCouldNot(warns, "cannot resolve the git directories of '"+dir+"'."), true
	}
	if gitDir != gitCommon {
		return co, hook.Result{}, true
	}
	branch, err := gitCombined(ctx, dir, false, "branch", "--show-current")
	if err != nil {
		return co, worktreeCouldNot(warns, "git could not determine the branch of '"+dir+"': "+orNoMessage(branch)+"."), true
	}
	return checkout{branch: branch, common: gitCommon}, hook.Result{}, false
}

// gitReadFailure is the uncheckable answer to a git that could not read dir.
func gitReadFailure(warns bool, dir, msg string) hook.Result {
	return worktreeCouldNot(warns, "git could not read '"+dir+"': "+orNoMessage(msg)+".")
}

// worktreeVerdict is the answer to a write into the main checkout on the protected branch: a
// warning at light, otherwise a block unless the escape hatch is set.
func worktreeVerdict(ctx context.Context, co checkout, dir, abs, protected string, warns bool) hook.Result {
	if warns {
		return systemMessage("Worktree check: this writes into the main checkout while it is on '" + protected + "'.\n" +
			"\n" +
			"  " + abs + "\n" +
			"\n" +
			"Convention: work that produces a commit starts in a worktree on its own\n" +
			"branch (" + worktreeAddHint() + ").\n" +
			"Exception: read-only work, or an explicit 'on main' from the user.\n" +
			"\n" +
			"Note: committing on '" + protected + "' is blocked (main-commit-gate). Move\n" +
			"this work now, not later.")
	}
	top := repoRoot(ctx, dir)
	if top == "" {
		top = filepath.Dir(co.common)
	}
	if allowMain(top) {
		return hook.Result{}
	}
	ignoredNote := ""
	if worktreeIgnored(ctx, dir, abs) {
		ignoredNote = "\n" +
			"This path is ignored by git: it is never committed, and nothing on main cleans it up.\n" +
			"It stays in the main checkout until someone deletes it.\n"
	}
	return hook.Block(reasonWriteToMain, "Worktree check: blocked — this writes into the main checkout while it is on '"+protected+"'.\n"+
		"\n"+
		"  "+abs+"\n"+
		ignoredNote+
		"\n"+
		"What you can do:\n"+
		"  1. Work in a worktree on its own branch:\n"+
		"     "+worktreeAddHint()+"\n"+
		"  2. Exception: read-only work, or an explicit 'on main' from the user. Then,\n"+
		"     deliberately and once:\n"+
		"     touch '"+top+"/.claude/allow-main'   # and remove it afterwards\n"+
		"\n"+
		"Next: move this write into a worktree on its own branch, then run the call again.\n")
}

// worktreeIgnored reports whether git ignores abs. Exit 1 is "not ignored"; any other failure
// gives no verdict, which is treated as "not ignored": the block stands, only its extra note goes.
func worktreeIgnored(ctx context.Context, dir, abs string) bool {
	_, err := gitCombined(ctx, dir, false, "check-ignore", "-q", "--", abs)
	return err == nil
}

// readWritePayload reads `.tool_input.file_path` and `.cwd` the way `jq -r '.x // empty'` does.
// ok is false when jq could not index the payload.
func readWritePayload(raw []byte) (filePath, cwd string, ok bool) {
	top, ok := hook.JQFields(raw)
	if !ok {
		return "", "", false
	}
	toolInput, ok := hook.JQFields(top["tool_input"])
	if !ok {
		return "", "", false
	}
	return hook.JQText(toolInput["file_path"]), hook.JQText(top["cwd"]), true
}

// canonMissing is GNU `realpath -m path`: the components are walked from left to right; a
// symbolic link is replaced by its target, `..` takes the parent of what is resolved so far, and
// a component that does not exist is appended as it stands. A loop is no error either: as in
// gnulib, after loopCheckAfter links a link met twice with the same remaining path stays as it
// stands. The only error is a relative path without a working directory.
func canonMissing(path string) (string, error) {
	path = filepath.ToSlash(path)
	if !isAbsPath(path) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		path = filepath.ToSlash(wd) + "/" + path
	}
	// The volume is the start, not a component to walk: `C:/Users` is never `C:/C:/Users`.
	vol := filepath.VolumeName(path)
	resolved := vol + "/"
	rest := strings.Split(path[len(vol):], "/")
	links := 0
	seen := map[string][]os.FileInfo{}
	for len(rest) > 0 {
		part := rest[0]
		remaining := strings.Join(rest, "/")
		rest = rest[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			resolved = filepath.Dir(resolved)
			continue
		}
		next := filepath.Join(resolved, part)
		resolved = next
		info, err := os.Lstat(next)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		target, err := os.Readlink(next)
		if err != nil {
			continue
		}
		if links < loopCheckAfter {
			links++
		} else if seenBefore(seen, remaining, info) {
			continue
		}
		resolved = filepath.Dir(next)
		// On Windows a target is `C:\…`: split on `/` only after ToSlash, and its volume is
		// the start, as for path above, never a component (`C:\C:\Users`, #559).
		target = filepath.ToSlash(target)
		if strings.HasPrefix(target, "/") || filepath.IsAbs(target) {
			tvol := filepath.VolumeName(target)
			if tvol == "" {
				tvol = vol
			}
			resolved = tvol + "/"
			target = target[len(filepath.VolumeName(target)):]
		}
		rest = append(strings.Split(target, "/"), rest...)
	}
	return resolved, nil
}

// seenBefore reports whether the link info was met before with the same remaining path, and
// records it when not: gnulib's loop check in canonicalize.c.
func seenBefore(seen map[string][]os.FileInfo, remaining string, info os.FileInfo) bool {
	for _, other := range seen[remaining] {
		if os.SameFile(other, info) {
			return true
		}
	}
	seen[remaining] = append(seen[remaining], info)
	return false
}

// gitCombined runs git in dir, with LC_ALL=C when cLocale is set, and returns stdout and stderr
// together without trailing newlines, as `$(cd dir && git … 2>&1)` does. A git that does not
// start (dir unreachable) has no message, as the failing `cd 2>/dev/null` in bash had none.
func gitCombined(ctx context.Context, dir string, cLocale bool, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	if cLocale {
		cmd.Env = append(os.Environ(), "LC_ALL=C")
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return "", err
	}
	return strings.TrimRight(out.String(), "\n"), err
}

// physicalDir is `cd dir && cd raw && pwd -P`: raw as git printed it, relative to dir unless it
// is absolute, with every symbolic link resolved. ok is false when it is no directory.
func physicalDir(dir, raw string) (string, bool) {
	if !filepath.IsAbs(raw) {
		raw = filepath.Join(dir, raw)
	}
	phys, err := filepath.EvalSymlinks(raw)
	if err != nil || !isDir(phys) {
		return "", false
	}
	return phys, true
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// worktreeCouldNot is the uncheckable answer with the standard text around reason.
func worktreeCouldNot(warns bool, reason string) hook.Result {
	return worktreeUncheckable(warns, "Worktree check: COULD NOT CHECK — "+reason+worktreeUncheckableHead+worktreeAddHint()+").")
}

// worktreeUncheckable is the answer to a check that could not be made: a systemMessage when the
// hook only warns, a block otherwise.
func worktreeUncheckable(warns bool, msg string) hook.Result {
	if warns {
		return systemMessage(msg)
	}
	return hook.CouldNotCheck(msg)
}

func systemMessage(msg string) hook.Result {
	return hook.Result{Output: map[string]any{"systemMessage": msg}}
}

// isAbsPath is filepath.IsAbs, and also a Windows path (`X:\` or `X:/`) on any OS: the payload of
// a hook on Windows names its file that way, and on Linux filepath.IsAbs does not know it.
func isAbsPath(p string) bool {
	if strings.HasPrefix(p, "/") {
		return true
	}
	if len(p) >= 3 && (p[1] == ':') && (p[2] == '\\' || p[2] == '/') {
		c := p[0] | 0x20
		return c >= 'a' && c <= 'z'
	}
	return filepath.IsAbs(p)
}

// Reason of worktree-check: a write into the main checkout while it is on the default branch.
var (
	worktreeCheckReasons = hook.Declare("worktree-check", "write-to-main")
	reasonWriteToMain    = worktreeCheckReasons[0]
)
