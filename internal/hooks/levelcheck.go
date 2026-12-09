package hooks

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/hook"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/secretscan"
)

func init() { hook.Register("level-check", LevelCheck) }

// LevelCheck is the SessionStart hook that names every core gate whose stand is not on, so a
// session knows from its first moment that this repo works outside the chain. It never blocks
// (code 0), so it has no guards.toml entry. It is a base hook: it has no stand of its own and
// reads components.toml itself, because hook.Run ignores a corrupt file for it. Stand log
// counts as not on: a gate on log does not stop anything. An unreadable file is reported as
// COULD NOT CHECK in the systemMessage, still with code 0.
func LevelCheck(ctx context.Context, root string, _ string, _ hook.Payload) hook.Result {
	installed, _, err := levels.ReadInstalled(root)
	if err != nil {
		return hook.Result{Output: map[string]any{
			"systemMessage": "level-check: COULD NOT CHECK — " + strings.ReplaceAll(err.Error(), "\n", " "),
		}}
	}
	var lines []string
	for _, gate := range levels.CoreGates {
		if st := installed.Stand(gate); st != levels.StandOn {
			lines = append(lines, levels.CoreGateWarning(gate, st))
		}
	}
	lines = append(lines, blockLines(ctx, root, installed)...)
	if len(lines) == 0 {
		return hook.Result{}
	}
	text := strings.Join(lines, "\n")
	return hook.Result{Output: map[string]any{
		"systemMessage": text,
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "SessionStart",
			"additionalContext": text,
		},
	}}
}

// blockLines gives one line per gate that is on without its pre-push block: secret-scan and vuln-scan both run
// from the one block.
func blockLines(ctx context.Context, root string, installed levels.Installed) []string {
	var lines []string
	for _, gate := range []string{"secret-scan", "vuln-scan"} {
		if installed.Stand(gate) != levels.StandOn {
			continue
		}
		if line := secretScanLine(ctx, root, gate); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// secretScanLine is the warning for a repo whose pre-push hook lacks the secret-scan block, or
// "" when the block is there or the repo has no git dir to look in (no git repo: silent). The
// hook is read in the common git dir, because in a linked worktree .git is a file. With
// core.hooksPath set git never runs .git/hooks, so the scan cannot be there; an unreadable hook
// is COULD NOT CHECK, never "missing".
func secretScanLine(ctx context.Context, root, gate string) string {
	common, _, err := runGit(ctx, root, false, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || common == "" {
		return ""
	}
	if path, _, err := runGit(ctx, root, false, "config", "--get", "core.hooksPath"); err != nil {
		if !isExit(err, 1) { // exit 1: the key is not set
			return "COULD NOT CHECK — git config core.hooksPath: " + err.Error()
		}
	} else if path != "" {
		return "COULD NOT CHECK — core.hooksPath is set; the secret scan is not installed"
	}
	hookPath := filepath.Join(gitpath.Native(common), "hooks", "pre-push")
	data, err := os.ReadFile(hookPath)
	switch {
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return "COULD NOT CHECK — " + strings.ReplaceAll(err.Error(), "\n", " ")
	case err == nil && secretscan.Has(string(data)):
		if !hookExecutable(hookPath) {
			return "lighthouse: " + gate + " is on but .git/hooks/pre-push is not executable, so git skips it — run lighthouse init --upgrade"
		}
		return ""
	}
	return "lighthouse: " + gate + " is on but .git/hooks/pre-push has no secret-scan block — run lighthouse init --upgrade"
}

// hookExecutable reports whether git would run the hook at path: on Windows always, elsewhere only
// with an execute bit. A stat error after a successful read counts as executable: the read
// already decided.
func hookExecutable(path string) bool {
	if runtime.GOOS == "windows" {
		return true
	}
	info, err := os.Stat(path)
	return err != nil || info.Mode().Perm()&0o111 != 0
}

// isExit reports whether err is a process exit with the given code.
func isExit(err error, code int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == code
}
