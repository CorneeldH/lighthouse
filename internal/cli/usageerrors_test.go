package cli

import (
	"bytes"
	"errors"
	"testing"

	"github.com/spf13/cobra"
)

// runUsageTree runs a root > parent > child tree, with parent wrapped by usageExit, and returns
// the exit code and both streams.
func runUsageTree(t *testing.T, args cobra.PositionalArgs, runErr error, argv ...string) (int, string, string) {
	t.Helper()
	child := &cobra.Command{
		Use:  "child",
		Args: args,
		RunE: func(*cobra.Command, []string) error { return runErr },
	}
	child.Flags().Bool("known", false, "a known flag")
	parent := &cobra.Command{Use: "parent"}
	parent.AddCommand(child)
	usageExit(parent)
	root := &cobra.Command{Use: "root", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(parent)
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(append([]string{"parent"}, argv...))
	code := execute(root, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestUsageExit(t *testing.T) {
	for _, argv := range [][]string{{"child", "--no-such-flag"}, {"child", "extra"}} {
		code, stdout, stderr := runUsageTree(t, cobra.NoArgs, nil, argv...)
		if code != 2 {
			t.Errorf("%v: exit code = %d, want 2", argv, code)
		}
		if stderr == "" {
			t.Errorf("%v: stderr is empty", argv)
		}
		if stdout != "" {
			t.Errorf("%v: stdout = %q, want empty", argv, stdout)
		}
	}
}

func TestUsageExitKeepsOwnExit(t *testing.T) {
	args := func(*cobra.Command, []string) error { return &exitError{code: 3, err: errors.New("own")} }
	code, _, _ := runUsageTree(t, args, nil, "child")
	if code != 3 {
		t.Errorf("exit code = %d, want 3", code)
	}
}

func TestUsageExitLeavesRuntimeErrors(t *testing.T) {
	code, _, _ := runUsageTree(t, cobra.NoArgs, errors.New("boom"), "child")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
}

func TestUsageExitKeepsNilArgs(t *testing.T) {
	child := &cobra.Command{Use: "child"}
	parent := &cobra.Command{Use: "parent"}
	parent.AddCommand(child)
	usageExit(parent)
	if child.Args != nil {
		t.Error("a nil Args must stay nil")
	}
}
