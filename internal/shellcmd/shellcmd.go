// Package shellcmd starts `<shell> -c <script>` the way Claude Code starts a shell-form hook.
//
// On native Windows the shell is Git Bash, an msys program that parses its own command line.
// Go's syscall.EscapeArg puts an argument in quotes only when it holds a space or a tab, so a
// registered hook such as `"$CLAUDE_PROJECT_DIR"/.claude/hooks/lighthouse/gofmt-check.sh` reaches
// bash as `\"$CLAUDE_PROJECT_DIR\"/…`: msys reads a backslash and an open quote, and bash fails
// with `unexpected EOF while looking for matching '"'` (exit 2, the block exit code of a hook).
// Node, which Claude Code runs on, also quotes an argument that holds a `"` (libuv's
// quote_cmd_arg); CommandLine follows that rule. Measured in #578.
package shellcmd

import (
	"context"
	"os/exec"
	"strings"
)

// Command is exec.CommandContext(ctx, shell, "-c", script), with the Windows command line from
// CommandLine.
func Command(ctx context.Context, shell, script string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, shell, "-c", script)
	setCmdLine(cmd, CommandLine(shell, script))
	return cmd
}

// CommandLine is the Windows command line of `shell -c script`, each argument quoted as libuv
// quotes it.
func CommandLine(shell, script string) string {
	return quote(shell) + " -c " + quote(script)
}

// quote is one argument of a Windows command line: unchanged without a space, tab or quote, else
// in quotes with the backslashes before a quote and at the end doubled.
func quote(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t\"") {
		return arg
	}
	var b strings.Builder
	b.WriteByte('"')
	slashes := 0
	for i := 0; i < len(arg); i++ {
		switch c := arg[i]; c {
		case '\\':
			slashes++
		case '"':
			b.WriteString(strings.Repeat(`\`, 2*slashes+1))
			b.WriteByte(c)
			slashes = 0
		default:
			b.WriteString(strings.Repeat(`\`, slashes))
			b.WriteByte(c)
			slashes = 0
		}
	}
	b.WriteString(strings.Repeat(`\`, 2*slashes))
	b.WriteByte('"')
	return b.String()
}
