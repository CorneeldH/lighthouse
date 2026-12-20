package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/redcause"
)

// newRedCauseCommand is `lighthouse red-cause <pr> [--check <name>]`: for each red check of a PR
// the three answers (red on the default branch, diff touches the failed packages, known
// environment pattern in the log) and a conclusion, as one JSON array. Exit 0 also for
// "omgeving" and "onbekend"; 1 for a forge or analysis error; 2 for a wrong command line or a
// broken configuration.
func newRedCauseCommand(env *forgeEnv) *cobra.Command {
	var check string
	cmd := &cobra.Command{
		Annotations: agentNotes(annOutput, "json"),
		Example:     "  lighthouse red-cause 123\n  lighthouse red-cause 123 --check test",
		Use:         "red-cause <pr> [--check <name>]",
		Short:       "Tell whether the red checks of a PR come from the environment or from the code",
		Long: "For each red check of a PR, the three answers (red on the default branch, the diff touches the\n" +
			"failed packages, a known environment pattern in the log) and a conclusion, as one JSON array.\n" +
			"Exit 0 also for the conclusions omgeving and onbekend.\n\n" +
			"Exit: 0 ok | 1 the forge or the analysis failed | 2 wrong usage, or missing configuration or token.",
		Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pr, err := forgeNumber(cmd, args[0])
			if err != nil {
				return err
			}
			repo, err := env.repo()
			if err != nil {
				return env.fail(cmd, &exitError{code: forgeExitUsage, err: err})
			}
			f, err := env.open(cmd.Context())
			if err != nil {
				return env.fail(cmd, err)
			}
			results, err := redcause.Analyse(cmd.Context(), f, pr, check, repo.DefaultBranch)
			if err != nil {
				return env.fail(cmd, err)
			}
			b, err := json.Marshal(results)
			if err != nil {
				return env.fail(cmd, err)
			}
			_, err = fmt.Fprintln(env.stdout(cmd), string(b))
			return err
		},
	}
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error { return forgeUsage(c, err.Error()) })
	cmd.Flags().StringVar(&check, "check", "", "only this check (an unknown name is an error)")
	return cmd
}
