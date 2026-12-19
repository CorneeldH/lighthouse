package cli

import "github.com/spf13/cobra"

// Agent annotations: the judgement of a command against the agent checklist, which
// TestCLIInventory checks and renders into the file cli-inventory.md in the docs directory. A command that misses a
// testable point carries a reason (an English sentence) or a reference to the issue of
// milestone 25 that adds the point. The convention is in the product architecture document.
const (
	annJSON    = "agent.json"    // why there is no structured output, or → #N
	annOutput  = "agent.output"  // only "json": the command always prints JSON, without a flag
	annExample = "agent.example" // why there is no Example, or → #N
	annExit    = "agent.exit"    // why Long has no Exit: line, or → #N
	annStdin   = "agent.stdin"   // payload, prompt or passthrough; none without the annotation
)

// The findings of the inventory that became issues of milestone 25.
const (
	todoForgeWriteJSON = "→ #987" // --json for the forge write commands
	todoCheckJSON      = "→ #988" // --json for the findings of the check commands
	todoReportJSON     = "→ #989" // --json for the measurement and report commands
	todoDispatchJSON   = "→ #990" // --json for tick, run, triage and state show
	todoExample        = "→ #991" // an Example for every command without one
	todoExit           = "→ #992" // an Exit: line for every command without one
)

// Reasons that several commands share.
const (
	whyParentJSON    = "a parent command: without a subcommand it only reports a usage error"
	whyParentExample = "a parent command: the examples belong to its subcommands"
	whyParentExit    = "the exit codes are in the help of the parent command"
	whyPrePushJSON   = "a step of the git pre-push hook: git shows its output to the person who pushes"
	whyWritesJSON    = "it writes files or forge state and prints one confirmation line; the exit code is the result"
)

// agentNotes returns the annotations of a command from key and value pairs.
func agentNotes(kv ...string) map[string]string {
	m := make(map[string]string, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return m
}

// annotate adds key and value pairs to the annotations of cmd and returns cmd.
func annotate(cmd *cobra.Command, kv ...string) *cobra.Command {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	for k, v := range agentNotes(kv...) {
		cmd.Annotations[k] = v
	}
	return cmd
}
