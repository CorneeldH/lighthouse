package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/checkjson"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/maps"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// newMapCommand is `lighthouse map`, the commands on the catalog and its views.
func newMapCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "map",
		Short: "Check and generate the catalog and its views",
	}
	cmd.AddCommand(newMapGenerateCommand(), newMapCheckCommand())
	return usageSelf(cmd)
}

// mapCouldNot prints the COULD NOT CHECK line of one subcommand and gives exit 3.
func mapCouldNot(cmd *cobra.Command, sub, reason string) error {
	return mapCouldNotJSON(cmd, sub, false, reason)
}

// mapCouldNotJSON is mapCouldNot that under asJSON also writes the envelope to stdout.
func mapCouldNotJSON(cmd *cobra.Command, sub string, asJSON bool, reason string) error {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "map %s: COULD NOT CHECK — %s\n", sub, reason)
	if asJSON {
		if err := writeCheckJSON(cmd, checkjson.CouldNotCheck(reason, nil)); err != nil {
			return err
		}
	}
	return &exitError{code: exitCouldNotCheck}
}

// mapConfig resolves the repo root and config of one subcommand. done is true when the command
// is finished: opted out (nil error) or COULD NOT CHECK (exit 3).
func mapConfig(cmd *cobra.Command, sub string) (root string, repo repoconfig.Repo, done bool, err error) {
	return mapConfigJSON(cmd, sub, false)
}

// mapConfigJSON is mapConfig for a command with --json: under asJSON the COULD NOT CHECK envelope
// and the off envelope (status ok, no findings) go to stdout.
func mapConfigJSON(cmd *cobra.Command, sub string, asJSON bool) (root string, repo repoconfig.Repo, done bool, err error) {
	couldNot := func(reason string) error { return mapCouldNotJSON(cmd, sub, asJSON, reason) }
	root, rerr := config.RepoRoot()
	if rerr != nil {
		return "", repo, true, couldNot("no repository root: LIGHTHOUSE_REPO_ROOT is not set and git rev-parse --show-toplevel failed")
	}
	repo, lerr := repoconfig.Load(root)
	if lerr != nil {
		return "", repo, true, couldNot(fmt.Sprintf("lighthouse.toml: %v", lerr))
	}
	if len(repo.Maps) == 0 {
		_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "map %s: off: no [[map]] in lighthouse.toml\n", sub)
		if asJSON {
			return "", repo, true, writeCheckJSON(cmd, checkjson.New(nil, nil))
		}
		return "", repo, true, nil
	}
	return root, repo, false, nil
}

func newMapGenerateCommand() *cobra.Command {
	return scriptCommand(&cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON),
		Use:         "generate",
		Short:       "Fill the catalog with the parts it lacks and the fields derived from the code",
		Example:     "  lighthouse map generate",
		Long: "Adds an item per part of the code that has none, overwrites the derived fields and repairs\n" +
			"the source of view items; never removes an item or replaces text a human wrote.\n" +
			"Prints each changed path.\n" +
			"Exit: 0 done or off (no [[map]] in lighthouse.toml) | 3 COULD NOT CHECK (no repo root,\n" +
			"unparsable lighthouse.toml, a catalog that is not valid JSON).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, repo, done, err := mapConfig(cmd, "generate")
			if done {
				return err
			}
			changed, gerr := maps.Generate(root, repo)
			if gerr != nil {
				return mapCouldNot(cmd, "generate", gerr.Error())
			}
			for _, p := range changed {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), p)
			}
			return nil
		},
	})
}

func newMapCheckCommand() *cobra.Command {
	var asJSON bool
	cmd := scriptCommand(&cobra.Command{
		Use:     "check",
		Short:   "Check the catalog and its views against the code",
		Example: "  lighthouse map check",
		Long: "Prints each problem as <file>: <item id>: <problem>. Uses no network and no model.\n" +
			"Exit: 0 no problem or off (no [[map]] in lighthouse.toml) | 1 at least one problem |\n" +
			"3 COULD NOT CHECK (no repo root, unparsable lighthouse.toml, a catalog or view that is\n" +
			"not valid JSON or has a duplicate key).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, repo, done, err := mapConfigJSON(cmd, "check", asJSON)
			if done {
				return err
			}
			res, cerr := maps.Check(root, repo)
			if cerr != nil {
				return mapCouldNotJSON(cmd, "check", asJSON, cerr.Error())
			}
			if asJSON {
				if err := writeCheckJSON(cmd, checkjson.New(lineFindings("map.check", res.Problems), nil)); err != nil {
					return err
				}
			} else {
				for _, p := range res.Problems {
					_, _ = fmt.Fprintln(cmd.OutOrStdout(), p)
				}
			}
			if len(res.Problems) > 0 {
				return &exitError{code: 1}
			}
			return nil
		},
	})
	addCheckJSONFlag(cmd, &asJSON)
	return cmd
}
