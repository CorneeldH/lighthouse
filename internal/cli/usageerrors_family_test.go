package cli

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// usageFamilies maps a command family to its command paths. Every path must end with exit
// code 2 and a message on stderr for a cobra usage error: an unknown flag, and, for a command
// with Args, one argument too many.
var usageFamilies = map[string][][]string{
	"dispatch and sessions": {
		{"ask"}, {"channel"}, {"gather"}, {"handle-return"}, {"pause"},
		{"push-workflows"}, {"run"}, {"serve"}, {"tick"}, {"self-update"},
	},
	"configuration and state": {
		{"config"}, {"headings"}, {"init"}, {"uninstall"}, {"labels"}, {"labels", "migrate"},
		{"level"}, {"level", "log"}, {"memory"}, {"memory", "scan"}, {"state"},
		{"state", "label"}, {"state", "return"}, {"state", "show"}, {"turn-roots"},
	},
	"reports and meta": {
		{"architecture"}, {"compare-reviewers"}, {"design-metrics"}, {"direction"}, {"gate"}, {"hub"},
		{"map"}, {"measure-fix-pr-kpi"}, {"measure-start-issue-kpi"}, {"pins"}, {"pins", "check"},
		{"pins", "lane"}, {"protocol"}, {"protocol", "parse-header"}, {"protocol", "robot"},
		{"releases"}, {"review-index"}, {"telemetry"}, {"usage"}, {"usage", "alarm"},
		{"usage", "codex"}, {"usage", "refresh"}, {"usage", "report"}, {"usage", "tick"},
		{"version"}, {"version", "compare"},
	},
}

func findCommand(root *cobra.Command, path []string) *cobra.Command {
	c, _, err := root.Find(path)
	if err != nil || c == root {
		return nil
	}
	return c
}

// usageInputs returns the argument lists that must give a usage error for the command at path:
// an unknown flag, and extra arguments for a runnable command with Args. A group never validates
// its arguments (cobra prints its help), and `gate <name>` takes any name and answers an unknown
// one with its own contract, COULD NOT CHECK (3).
func usageInputs(cmd *cobra.Command, path []string) [][]string {
	inputs := [][]string{append(append([]string{}, path...), "--no-such-flag")}
	if cmd.Args != nil && (cmd.Run != nil || cmd.RunE != nil) && !strings.HasPrefix(cmd.Use, "gate ") {
		inputs = append(inputs, append(append([]string{}, path...), "extra-1", "extra-2", "extra-3"))
	}
	return inputs
}

// checkUsageExit runs argv and checks exit code 2 and a message on stderr.
func checkUsageExit(t *testing.T, argv []string) {
	t.Helper()
	var out, errOut strings.Builder
	root := NewRoot(strings.NewReader(""), &out, &errOut)
	root.SetArgs(argv)
	if code := execute(root, &errOut); code != 2 {
		t.Errorf("%v: exit code = %d, want 2", argv, code)
	}
	if errOut.String() == "" {
		t.Errorf("%v: stderr is empty", argv)
	}
}

func TestUsageExitFamily(t *testing.T) {
	probe := NewRoot(strings.NewReader(""), &strings.Builder{}, &strings.Builder{})
	for family, paths := range usageFamilies {
		for _, path := range paths {
			t.Run(family+"/"+strings.Join(path, " "), func(t *testing.T) {
				cmd := findCommand(probe, path)
				if cmd == nil {
					t.Fatalf("no command %v", path)
				}
				for _, argv := range usageInputs(cmd, path) {
					checkUsageExit(t, argv)
				}
			})
		}
	}
}

// TestHookUsageErrorStaysExit1 pins that a cobra usage error of `hook` stays exit 1: in Claude Code
// exit 2 from a hook blocks the tool call, and a mistyped flag in the hook command must never block.
func TestHookUsageErrorStaysExit1(t *testing.T) {
	var out, errOut strings.Builder
	root := NewRoot(strings.NewReader(""), &out, &errOut)
	root.SetArgs([]string{"hook", "--no-such-flag"})
	if code := execute(root, &errOut); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
}

// usageKept lists the commands that answer an unknown flag with exit 1 on purpose, with the
// reason. Every other command must give something other than 1 (TestEveryFlagCommandIsExit2OrKept).
// The commands with an own contract that never gives 1 for an unknown flag need no entry: board-start
// (0), pr-body-gate (0), gate go and gate node (3), forge api (2), secret-scan and vuln-scan (10).
var usageKept = map[string]string{
	"hook":       "exit 2 blocks the tool call in the harness; a mistyped flag in a hook command must never block",
	"route-mark": "DisableFlagParsing, own parser: usage is 1 and 2 already means a config or token error",
	"steer":      "documented contract: exit 1 for any error, wrong usage included",
}

func flagExit(path string) int {
	var out, errOut strings.Builder
	root := NewRoot(strings.NewReader(""), &out, &errOut)
	root.SetArgs(append(strings.Fields(path), "--no-such-flag"))
	return execute(root, &errOut)
}

// TestEveryFlagCommandIsExit2OrKept catches a future command without a usage-error exit: an unknown
// flag must never end in cobra's default exit 1, unless the command is in usageKept with a reason,
// and a usageKept entry must still give 1, so the list cannot go stale.
func TestEveryFlagCommandIsExit2OrKept(t *testing.T) {
	probe := NewRoot(strings.NewReader(""), &strings.Builder{}, &strings.Builder{})
	seen := map[string]bool{}
	for _, c := range inventoryCommands(probe) {
		path := invPath(probe, c)
		seen[path] = true
		_, kept := usageKept[path]
		t.Run(path, func(t *testing.T) {
			code := flagExit(path)
			if kept && code != 1 {
				t.Errorf("%s is in usageKept but gives exit %d: remove the entry", path, code)
			}
			if !kept && code == 1 {
				t.Errorf("%s --no-such-flag: exit code 1, want a usage exit (2, or the command's own contract)", path)
			}
		})
	}
	for path := range usageKept {
		if !seen[path] {
			t.Errorf("usageKept has %q, which is no command", path)
		}
	}
}
