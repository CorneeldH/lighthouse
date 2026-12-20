package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/selfupdate"
	"github.com/CorneeldH/lighthouse/internal/version"
	"github.com/CorneeldH/lighthouse/internal/web"
)

// newVersionCommand prints the binary version; its child compare orders two tags.
// inspect reports the embedded UI; a stamp that is present adds a ui: line.
func newVersionCommand(inspect func() web.Info) *cobra.Command {
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, "it prints the version line and the line of the embedded UI"),
		Example:     "  lighthouse version",
		Use:         "version",
		Short:       "Print the version of this binary",
		Long: "Print the version of this binary and, when the embedded UI has a stamp, its commit.\n\n" +
			"Exit: 0 printed | 2 wrong usage.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			if _, err := fmt.Fprintf(out, "lighthouse %s\n", version.String()); err != nil {
				return err
			}
			if ui := inspect(); ui.Commit != "" {
				_, err := fmt.Fprintf(out, "ui: %s (%s)\n", shortCommit(ui.Commit), ui.Status)
				return err
			}
			return nil
		},
	}
	cmd.AddCommand(&cobra.Command{
		Annotations: agentNotes(annJSON, "it prints -1, 0 or 1, a value a script reads as is"),
		Example:     "  lighthouse version compare v1.2.0 v1.10.0",
		Use:         "compare <a> <b>",
		Short:       "Print -1, 0 or 1 when version a is older than, equal to or newer than b",
		Long: "Print -1, 0 or 1 when version a is older than, equal to or newer than b.\n\n" +
			"Exit: 0 printed | 1 a tag that is not a version | 2 wrong usage.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := selfupdate.CompareTags(withV(args[0]), withV(args[1]))
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), n)
			return err
		},
	})
	return usageExit(cmd)
}

// withV adds the v prefix CompareTags requires when the caller left it out.
func withV(s string) string {
	if strings.HasPrefix(s, "v") {
		return s
	}
	return "v" + s
}
