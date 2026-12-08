package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/architecture"
	"github.com/CorneeldH/lighthouse/internal/config"
)

// newArchitectureCommand is `lighthouse architecture`, the commands on the architecture docs.
func newArchitectureCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "architecture",
		Short: "Generate and check the architecture docs of this repo",
	}
	cmd.AddCommand(newArchitectureGenerateCommand(), newArchitectureCheckCommand())
	return cmd
}

// architectureConfig resolves the repo root and config of one subcommand. done is true when the
// command is finished: opted out (nil error) or COULD NOT CHECK (exit 2).
func architectureConfig(cmd *cobra.Command, sub string) (root string, cfg architecture.Config, done bool, err error) {
	errOut := cmd.ErrOrStderr()
	couldNot := func(reason string) error {
		_, _ = fmt.Fprintf(errOut, "architecture %s: COULD NOT CHECK — %s\n", sub, reason)
		return &exitError{code: 2}
	}
	root, rerr := config.RepoRoot()
	if rerr != nil {
		return "", cfg, true, couldNot("no repository root: LIGHTHOUSE_REPO_ROOT is not set and git rev-parse --show-toplevel failed")
	}
	cfg, cerr := architecture.ReadConfig(root)
	if cerr != nil {
		return "", cfg, true, couldNot(fmt.Sprintf("lighthouse.toml: %v", cerr))
	}
	if cfg.Dir == "" {
		_, _ = fmt.Fprintf(errOut, "architecture %s: off: [paths] architecture is not set in lighthouse.toml\n", sub)
		return "", cfg, true, nil
	}
	return root, cfg, false, nil
}

func newArchitectureGenerateCommand() *cobra.Command {
	return scriptCommand(&cobra.Command{
		Use:   "generate",
		Short: "Write the generated blocks of the architecture docs",
		Long: "Rewrites the block between the architecture markers of each doc under [paths] architecture\n" +
			"and prints each changed path. Nothing outside the markers is touched.\n" +
			"Exit: 0 done or off ([paths] architecture not set) | 2 COULD NOT CHECK (no repo root,\n" +
			"unparsable lighthouse.toml, go list or git ls-files failed, unparsable front matter).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, cfg, done, err := architectureConfig(cmd, "generate")
			if done {
				return err
			}
			changed, gerr := architecture.Generate(root, cfg)
			if gerr != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "architecture generate: COULD NOT CHECK — %v\n", gerr)
				return &exitError{code: 2}
			}
			for _, p := range changed {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), p)
			}
			return nil
		},
	})
}

func newArchitectureCheckCommand() *cobra.Command {
	return scriptCommand(&cobra.Command{
		Use:   "check",
		Short: "Check the architecture docs against the repo",
		Long: "Prints each finding as path:line: message; notes (the (no test yet) counts) go to stderr.\n" +
			"Exit: 0 no finding or off ([paths] architecture not set) | 1 at least one finding |\n" +
			"2 COULD NOT CHECK (no repo root, unparsable lighthouse.toml or front matter, go list or\n" +
			"git ls-files failed).",
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, cfg, done, err := architectureConfig(cmd, "check")
			if done {
				return err
			}
			res, cerr := architecture.Check(root, cfg)
			if cerr != nil {
				_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "architecture check: COULD NOT CHECK — %v\n", cerr)
				return &exitError{code: 2}
			}
			for _, f := range res.Findings {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), f)
			}
			for _, n := range res.Notes {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), n)
			}
			if len(res.Findings) > 0 {
				return &exitError{code: 1}
			}
			return nil
		},
	})
}
