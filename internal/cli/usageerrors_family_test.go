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
}

func findCommand(root *cobra.Command, path []string) *cobra.Command {
	c, _, err := root.Find(path)
	if err != nil || c == root {
		return nil
	}
	return c
}

func TestUsageExitFamily(t *testing.T) {
	for family, paths := range usageFamilies {
		for _, path := range paths {
			name := family + "/" + strings.Join(path, " ")
			t.Run(name, func(t *testing.T) {
				probe := NewRoot(strings.NewReader(""), &strings.Builder{}, &strings.Builder{})
				cmd := findCommand(probe, path)
				if cmd == nil {
					t.Fatalf("no command %v", path)
				}
				inputs := [][]string{append(append([]string{}, path...), "--no-such-flag")}
				if cmd.Args != nil {
					inputs = append(inputs, append(append([]string{}, path...), "extra-1", "extra-2", "extra-3"))
				}
				for _, argv := range inputs {
					var out, errOut strings.Builder
					root := NewRoot(strings.NewReader(""), &out, &errOut)
					root.SetArgs(argv)
					code := execute(root, &errOut)
					if code != 2 {
						t.Errorf("%v: exit code = %d, want 2", argv, code)
					}
					if errOut.String() == "" {
						t.Errorf("%v: stderr is empty", argv)
					}
				}
			})
		}
	}
}
