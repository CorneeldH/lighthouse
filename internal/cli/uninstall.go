package cli

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/initcmd"
)

func newUninstallCommand() *cobra.Command {
	var o initcmd.Options
	cmd := &cobra.Command{
		Use:         "uninstall",
		Annotations: agentNotes(annStdin, "prompt", annJSON, "it removes files from the repository after a confirmation"),
		Short:       "Remove what lighthouse init installed from this repository",
		Long: "Remove what lighthouse init installed from this repository. Shows a diff per file and\n" +
			"removes only after approval (Remove lighthouse? [y/N]), or directly with --yes.\n" +
			"A unit you changed locally makes the whole run refuse, and nothing is removed, unless\n" +
			"--force is given.\n\n" +
			"What init created is undone: files it created and sections it added. Project files\n" +
			"that were seeded (labels file, direction documents) stay, as does a glossary the project\n" +
			"filled in; a glossary still as init wrote it goes. .lighthouse/run, labels on the\n" +
			"forge, host.toml and the binary stay; the closing report names them on stderr.\n" +
			"An install from before this version has no record of what init created: lighthouse.toml\n" +
			"and the rest stay for you to remove.\n\n" +
			"Exit: 0 removed | 1 refused at the question (also on EOF), a locally changed unit without\n" +
			"--force, or any other error | 2 wrong usage (cobra).",
		Example: "  lighthouse uninstall </dev/null    # preview: shows the diff, removes nothing\n" +
			"  lighthouse uninstall --yes",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			dir, err := os.Getwd()
			if err != nil {
				return err
			}
			o.Dir = dir
			o.In = cmd.InOrStdin()
			o.Out = cmd.OutOrStdout()
			o.Err = cmd.ErrOrStderr()
			if initcmd.Uninstall(o) != 0 {
				return errSilent
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&o.Yes, "yes", false, "approve the removal without asking")
	cmd.Flags().BoolVar(&o.Force, "force", false, "remove locally changed units too")
	return usageExit(cmd)
}
