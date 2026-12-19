package cli

import (
	"fmt"
	"strings"
	"testing"
)

// exitPin pins one command's Exit: line to a measured behavior: running args must end with exit
// code `code`, and the Exit: line of the command must name `code` with the meaning `word`
// (for example "2 usage").
type exitPin struct {
	args []string
	code int
	word string
}

// exitPins is keyed by invPath ("forge issue view"). Failing input per command class, chosen so
// the run fails deterministically before any side effect:
//   - Flag-parsing command: args = [<path...>, "--no-such-flag"] gives code 1 (cobra usage error,
//     #994), except where a SetFlagErrorFunc converts the error: forgeUsage (all forge rows,
//     code 2), complexityUnchecked, imports.go, lint.go, checkpoint_scan.go, evidence.go, ask.go,
//     redcause.go and triage.go. The pin records the measured code, not the class rule.
//   - gate go / gate node: ["gate","go"] and ["gate","node"] without "--" give 3
//     (internal/gate/gate.go); never with "--" and a child command, that starts a real process.
//   - DisableFlagParsing command: read the RunE and take the first validation that fails before
//     a side effect (for example a missing argument); record the measured code.
//   - Parent without subcommand: args = [<path...>]; measure.
var exitPins = map[string]exitPin{}

// runPin runs the pinned args through execute on a fresh root and returns the exit code.
func runPin(t *testing.T, p exitPin) int {
	t.Helper()
	var out, errOut strings.Builder
	root := NewRoot(strings.NewReader(""), &out, &errOut)
	root.SetArgs(p.args)
	return execute(root, &errOut)
}

func TestExitLinesPinned(t *testing.T) {
	root := NewRoot(strings.NewReader(""), &strings.Builder{}, &strings.Builder{})
	byPath := map[string]int{}
	cmds := inventoryCommands(root)
	for i, c := range cmds {
		byPath[invPath(root, c)] = i
	}
	for path, p := range exitPins {
		t.Run(path, func(t *testing.T) {
			i, ok := byPath[path]
			if !ok {
				t.Fatalf("no command %q", path)
			}
			c := cmds[i]
			if !hasExitLine(c) {
				t.Fatalf("%s has no Exit: line", path)
			}
			got := runPin(t, p)
			if got == 0 || got != p.code {
				t.Fatalf("%s %v exited %d, pinned %d", path, p.args, got, p.code)
			}
			want := fmt.Sprintf("%d %s", p.code, p.word)
			for _, line := range strings.Split(c.Long, "\n") {
				if strings.HasPrefix(line, "Exit:") && strings.Contains(line, want) {
					return
				}
			}
			t.Fatalf("%s: no Exit: line contains %q", path, want)
		})
	}
}
