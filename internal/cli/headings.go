package cli

import (
	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
)

// newHeadingsCommand is `lighthouse headings <key>`: the heading in the project language.
// Messages are written by config.RunHeadings and the exit code is returned silently.
func newHeadingsCommand() *cobra.Command {
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, "it prints one heading line for a skill to write as is"),
		Example:     "  lighthouse headings acceptance_criteria",
		Use:         "headings <key>",
		Short:       "Print one heading of headings.toml in the project language",
		Long:        "Exit: 0 the heading printed | 2 wrong usage (also a cobra flag error), an unknown key, or a headings file that cannot be read.",
		Args:        cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if code := config.RunHeadings(args, cmd.OutOrStdout(), cmd.ErrOrStderr()); code != 0 {
				return &exitError{code: code, err: errSilent}
			}
			return nil
		},
	}
	return usageExit(cmd)
}
