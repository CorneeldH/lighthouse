package cli

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/postartefact"
	"github.com/CorneeldH/lighthouse/internal/prbody"
	"github.com/CorneeldH/lighthouse/internal/procrun"
	"github.com/CorneeldH/lighthouse/internal/pytext"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// pyInt is int(text) for the issue number: surrounding whitespace, a sign and single
// underscores between digits are fine, as in Python.
func pyInt(text string) (int, bool) {
	s := pytext.Strip(text)
	digits := strings.TrimLeft(s, "+-")
	if len(s)-len(digits) > 1 || digits == "" || strings.HasPrefix(digits, "_") || strings.HasSuffix(digits, "_") ||
		strings.Contains(digits, "__") {
		return 0, false
	}
	n, err := strconv.Atoi(s[:len(s)-len(digits)] + strings.ReplaceAll(digits, "_", ""))
	return n, err == nil && !strings.ContainsAny(digits, "+-")
}

func defaultPostArtefactEnv() postartefact.Env {
	o := newForgeOpener(os.Getenv, prbody.LoopbackAPIURL(os.Getenv(prbody.GitHubAPIURLEnv)))
	o.tokenFallback = forgeTokenFallback
	return postArtefactEnvWith(o)
}

// postArtefactEnvWith is the environment of post-artefact with o as the opener of the forge.
// The repo is the one of the lighthouse.toml that config.Path names (LIGHTHOUSE_TOML is honoured),
// not of the working directory; git runs for real.
func postArtefactEnvWith(o *forgeOpener) postartefact.Env {
	return postartefact.Env{
		Run: procrun.Exec(postartefact.RunTimeout),
		Forge: func(string) (forge.Forge, error) {
			path, err := config.Path()
			if err != nil {
				return nil, err
			}
			repo, err := repoconfig.LoadFile(path)
			if err != nil {
				return nil, err
			}
			rf, err := o.forRepo(context.Background(), repo)
			if err != nil {
				return nil, err
			}
			return rf.Forge, nil
		},
		Config: func() (*config.Config, error) {
			path, err := config.Path()
			if err != nil {
				return nil, err
			}
			return config.Load(path)
		},
	}
}

// newPostArtefactCommand is `lighthouse post-artefact <nr> <file>`, the port of post_artefact.py.
// env starts `git`, opens the forge and reads the configuration; a test hands in a replay.
func newPostArtefactCommand(env postartefact.Env) *cobra.Command {
	cmd := scriptCommand(&cobra.Command{
		Annotations: agentNotes(annJSON, "it posts comments on the issue; the comments are the result"),
		Use:         "post-artefact <nr> <file>",
		Example:     "  lighthouse post-artefact 123 .lighthouse/work/plans/<plan>.md",
		Short:       "Post a spec or plan file as a version chain of issue comments",
		Long: "Post a spec or plan file as a version chain of issue comments.\n\n" +
			"  nr    issue number\n  file  spec or plan file\n\n" +
			"The file lies in the spec or plan directory of the config. A file git ignores (a work file)\n" +
			"is posted as it stands: no commit, no push. A tracked file must be committed and clean; a\n" +
			"commit that is not on the forge is pushed, except from the default branch, a detached HEAD or\n" +
			"a branch with an open PR. Unchanged content posts nothing.\n\n" +
			"Exit: 0 posted or unchanged | 1 every `artefact:` error (on stderr) | 2 wrong usage.",
		RunE: func(cmd *cobra.Command, args []string) error {
			nr, ok := pyInt(args[0])
			if !ok {
				return usageErr(fmt.Errorf("%s: argument nr: invalid int value: %q", cmd.CommandPath(), args[0]))
			}
			line, err := postartefact.Run(cmd.Context(), env, nr, args[1])
			if err != nil {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), err)
				return &exitError{code: 1, err: errSilent}
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), line)
			return err
		},
	})
	cmd.AddCommand(newPostArtefactFetchCommand(env))
	return withArgs(cmd, func(cmd *cobra.Command, args []string) error {
		if len(args) != 2 {
			return usageErr(fmt.Errorf("%s: the following arguments are required: nr, file", cmd.CommandPath()))
		}
		return nil
	})
}

// fetchTrust is the trust function of fetch: dispatch.Trust on [dispatch] answer_permissions of
// the host configuration, over the forge of env. It opens both at the first author.
func fetchTrust(env postartefact.Env) func(string) (bool, error) {
	var trust *dispatch.Trust
	return func(login string) (bool, error) {
		if trust == nil {
			cfg, err := hostconfig.LoadDispatch(hostconfig.Path())
			if err != nil {
				return false, err
			}
			f, err := env.Forge("")
			if err != nil {
				return false, err
			}
			trust = dispatch.NewTrust(f, cfg.AnswerPermissions)
		}
		return trust.Trusted(context.Background(), login)
	}
}

// newPostArtefactFetchCommand is `lighthouse post-artefact fetch <nr> --kind spec|plan`: the
// newest complete chain of trusted authors back as a work file.
func newPostArtefactFetchCommand(env postartefact.Env) *cobra.Command {
	var kind, file string
	cmd := scriptCommand(&cobra.Command{
		Annotations: agentNotes(annJSON, "it writes the work file; the file is the result"),
		Use:         "fetch <nr> --kind spec|plan [--file <name>]",
		Example:     "  lighthouse post-artefact fetch 123 --kind plan\n  lighthouse post-artefact fetch 123 --kind spec --file <name>.md",
		Short:       "Write the newest chain of a spec or plan from an issue as a work file",
		Long: "Write the newest complete version of a spec or plan chain from the comments of an issue to\n" +
			"paths.specs or paths.plans. Only comments of authors in [dispatch] answer_permissions count;\n" +
			"the others are named. With more than one chain of the kind, --file picks one. A file that\n" +
			"exists with other content is never overwritten.\n\n" +
			"Exit: 0 written or unchanged | 1 every `artefact:` error (on stderr) | 2 wrong usage.",
		RunE: func(cmd *cobra.Command, args []string) error {
			nr, ok := pyInt(args[0])
			if !ok {
				return usageErr(fmt.Errorf("%s: argument nr: invalid int value: %q", cmd.CommandPath(), args[0]))
			}
			if kind != "spec" && kind != "plan" {
				return usageErr(fmt.Errorf("%s: --kind must be spec or plan", cmd.CommandPath()))
			}
			e := env
			if e.Trust == nil {
				e.Trust = fetchTrust(env)
			}
			line, err := postartefact.Fetch(cmd.Context(), e, nr, kind, file)
			if err != nil {
				_, _ = fmt.Fprintln(cmd.ErrOrStderr(), err)
				return &exitError{code: 1, err: errSilent}
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), line)
			return err
		},
	})
	cmd.Flags().StringVar(&kind, "kind", "", "spec or plan")
	cmd.Flags().StringVar(&file, "file", "", "name of the chain when the issue holds more than one")
	return withArgs(cmd, func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return usageErr(fmt.Errorf("%s: the following arguments are required: nr", cmd.CommandPath()))
		}
		return nil
	})
}
