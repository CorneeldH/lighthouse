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
}

func findCommand(root *cobra.Command, path []string) *cobra.Command {
	c, _, err := root.Find(path)
	if err != nil || c == root {
		return nil
	}
	return c
}

// usageInputs returns the argument lists that must give a usage error for the command at path.
func usageInputs(cmd *cobra.Command, path []string) [][]string {
	inputs := [][]string{append(append([]string{}, path...), "--no-such-flag")}
	if cmd.Args != nil {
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
