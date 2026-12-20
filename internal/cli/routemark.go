package cli

import (
	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/routemark"
)

// newRouteMarkCommand is `lighthouse route-mark <nr> <gate>`: it records the route start-issue
// chose as a triage marker comment. The arguments are raw (no flag parsing); a wrong one is a
// usage line on stdout and exit 1.
func newRouteMarkCommand() *cobra.Command { return newRouteMarkCommandWith(newDefaultForgeOpener()) }

// newRouteMarkCommandWith opens the forge with o, as board-start does.
func newRouteMarkCommandWith(o *forgeOpener) *cobra.Command {
	return &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON),
		Use:         "route-mark <nr> <1|2|4a|4b|4c>",
		Example:     "  lighthouse route-mark 123 4a",
		Short:       "Record the chosen route of an issue as a triage marker comment",
		Long: "Writes a comment with a triage marker for the gate; skips when the newest marker of the forge login\n" +
			"already has that gate.\n\n" +
			"Exit: 0 written or skipped | 1 wrong usage or forge error | 2 config or token error.",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			env := routemark.Env{
				Forge: forgeOpenWith(o, loadRepoAtConfigPath),
				Language: func() (string, error) {
					r, err := loadRepoAtConfigPath()
					return r.Language, err
				},
			}
			code := routemark.Run(cmd.Context(), env, args, cmd.OutOrStdout())
			if code == 0 {
				return nil
			}
			return &exitError{code: code, err: errSilent}
		},
	}
}
