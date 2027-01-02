package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/overview"
)

// overviewEnv is what `lighthouse questions`, `lighthouse returned` and `lighthouse inbox` take
// from their surroundings, so a test can replace it.
type overviewEnv struct {
	HostToml string              // the host.toml with [dispatch] repos
	Getenv   func(string) string // the tokens and the defaults of --repo and --forge-url
	// Sources replaces the read of host.toml and the flags when set; a test serves a fake forge.
	Sources func(repo, forgeURL string, errOut io.Writer) (serveForge, error)
	// TokenFallback is the last-resort token of a repo whose variable is empty (`gh auth token`
	// for GitHub); nil is none.
	TokenFallback func(ctx context.Context, kind, host string) string
}

func defaultOverviewEnv() overviewEnv {
	return overviewEnv{HostToml: hostconfig.Path(), Getenv: os.Getenv, TokenFallback: forgeTokenFallback}
}

// notConfiguredText is the message of forge.ErrNotConfigured on the command line.
const notConfiguredText = "forge not configured: set [dispatch] repos in host.toml or pass --repo owner/name, and check GH_TOKEN/GITHUB_TOKEN or run gh auth login"

// overviewSources are the repos serve would show, read from the host.toml and the flags; a
// repo that is skipped gets one line on stderr and is in unopenable.
func overviewSources(cmd *cobra.Command, env overviewEnv, repo, forgeURL string) (serveForge, error) {
	if env.Sources != nil {
		return env.Sources(repo, forgeURL, cmd.ErrOrStderr())
	}
	return forgeReposFallback(env.HostToml, repo, forgeURL, env.Getenv, env.TokenFallback, cmd.ErrOrStderr())
}

// overviewError maps an error of the forge to the exit error of the command: always exit 1.
func overviewError(err error) error {
	if errors.Is(err, forge.ErrNotConfigured) {
		return &exitError{code: 1, err: errors.New(notConfiguredText)}
	}
	return &exitError{code: 1, err: err}
}

func newQuestionsCommand(env overviewEnv) *cobra.Command {
	cmd := newOverviewCommand(env, "questions", "List the open questions of the served repos",
		"The same list as GET /api/questions, read from the forge without a running serve.",
		func(ctx context.Context, served serveForge, out io.Writer, asJSON bool) error {
			body, err := overview.ReadQuestions(ctx, served.sources)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(out, body)
			}
			if len(body.Questions) == 0 {
				_, err = fmt.Fprintln(out, "no questions")
				return err
			}
			for _, q := range body.Questions {
				if _, err := fmt.Fprintf(out, "%s#%d %s\n", q.Repo, q.Number, q.Title); err != nil {
					return err
				}
			}
			return nil
		})
	qenv := defaultQuestionsEnv()
	cmd.AddCommand(newQuestionsMeasureCommand(qenv), newQuestionsRightsCommand(qenv))
	return cmd
}

func newReturnedCommand(env overviewEnv) *cobra.Command {
	return newOverviewCommand(env, "returned", "List the issues that were handed back",
		"The same list as GET /api/returned, read from the forge without a running serve.",
		func(ctx context.Context, served serveForge, out io.Writer, asJSON bool) error {
			body, err := overview.ReadReturned(ctx, served.sources)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(out, body)
			}
			if len(body.Returned) == 0 {
				_, err = fmt.Fprintln(out, "no returned issues")
				return err
			}
			for _, r := range body.Returned {
				if _, err := fmt.Fprintf(out, "%s#%d %s\n", r.Repo, r.Number, r.Title); err != nil {
					return err
				}
			}
			return nil
		})
}

func newOverviewCommand(env overviewEnv, name, short, long string,
	run func(context.Context, serveForge, io.Writer, bool) error) *cobra.Command {
	var repo, forgeURL string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   name + " [--repo owner/name] [--forge-url URL] [--json]",
		Short: short,
		Long: long + "\n\nExit: 0 done, also when the list is empty | 1 forge not configured or a forge error |\n" +
			"2 wrong usage.",
		Example: "  lighthouse " + name + " --repo CorneeldH/lighthouse --json",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageErr(fmt.Errorf("%s: unrecognized arguments: %v", cmd.CommandPath(), args))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			repos, err := overviewSources(cmd, env, repo, forgeURL)
			if err != nil {
				return overviewError(err)
			}
			if err := run(cmd.Context(), repos, cmd.OutOrStdout(), asJSON); err != nil {
				return overviewError(err)
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&repo, "repo", env.Getenv("LIGHTHOUSE_FORGE_REPO"), "the repo to read when host.toml has no [dispatch] repos (owner/name)")
	cmd.Flags().StringVar(&forgeURL, "forge-url", env.Getenv("LIGHTHOUSE_FORGE_URL"), "the base URL of the GitHub API")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the body of the endpoint as JSON")
	return cmd
}
