package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Exit codes of `lighthouse forge`: 0 is success.
const (
	forgeExitForge = 1 // the forge refused or failed; its message is on stderr
	forgeExitUsage = 2 // a wrong command line, or a missing configuration
)

// forgeEnv is what `lighthouse forge` takes from its surroundings, so a test can replace it.
// A nil out or err is the stream of the command.
type forgeEnv struct {
	open func(ctx context.Context) (forge.Forge, error)
	// branch is the current git branch, the default --head of `pr create`.
	branch func() (string, error)
	// repo is the lighthouse.toml of this repo: the default --base and the valid statuses.
	repo     func() (repoconfig.Repo, error)
	out, err io.Writer
	// getenv and now serve the post-failed note; nil is os.Getenv and time.Now.
	getenv func(string) string
	now    func() time.Time
}

func (e *forgeEnv) env(key string) string {
	if e.getenv != nil {
		return e.getenv(key)
	}
	return os.Getenv(key)
}

func (e *forgeEnv) clock() time.Time {
	if e.now != nil {
		return e.now()
	}
	return time.Now()
}

// stdout and stderr are the streams a subcommand writes to.
func (e *forgeEnv) stdout(cmd *cobra.Command) io.Writer {
	if e.out != nil {
		return e.out
	}
	return cmd.OutOrStdout()
}

func (e *forgeEnv) stderr(cmd *cobra.Command) io.Writer {
	if e.err != nil {
		return e.err
	}
	return cmd.ErrOrStderr()
}

// newDefaultForgeOpener is the opener of the commands that talk to the forge of this
// repository: tokens from the environment, and without one the token of `gh auth token` for
// a GitHub repo, or of `glab auth git-credential get` and then `git credential fill` for a
// GitLab repo.
func newDefaultForgeOpener() *forgeOpener {
	o := newForgeOpener(os.Getenv, "")
	o.tokenFallback = forgeTokenFallback
	return o
}

// forgeOpenFrom opens the forge of the repo whose lighthouse.toml is at the git top of cwd.
// A missing or unreadable configuration, and a missing token, are exit 2.
func forgeOpenFrom(o *forgeOpener, cwd string) func(context.Context) (forge.Forge, error) {
	return forgeOpenWith(o, func() (repoconfig.Repo, error) { return repoconfig.Load(askRoot(cwd)) })
}

// forgeOpenWith opens the forge of the repo that load reads, with its token_env. A load error
// and a missing token are an *exitError of exit 2 that carries the message.
func forgeOpenWith(o *forgeOpener, load func() (repoconfig.Repo, error)) func(context.Context) (forge.Forge, error) {
	open := repoForgeOpenWith(o, load)
	return func(ctx context.Context) (forge.Forge, error) {
		rf, err := open(ctx)
		if err != nil {
			return nil, err
		}
		return rf.Forge, nil
	}
}

// repoForgeOpenWith is forgeOpenWith with the login of the token: the same errors, the whole
// repoForge.
func repoForgeOpenWith(o *forgeOpener, load func() (repoconfig.Repo, error)) func(context.Context) (repoForge, error) {
	return func(ctx context.Context) (repoForge, error) {
		repo, err := load()
		if err != nil {
			return repoForge{}, &exitError{code: forgeExitUsage, err: err}
		}
		rf, err := o.forRepo(ctx, repo)
		var te *forge.TokenError
		if errors.As(err, &te) {
			return repoForge{}, &exitError{code: forgeExitUsage, err: err}
		}
		return rf, err
	}
}

func defaultForgeEnv() *forgeEnv {
	cwd, _ := os.Getwd()
	return &forgeEnv{
		open: forgeOpenFrom(newDefaultForgeOpener(), cwd),
		branch: func() (string, error) {
			out, err := gitOut(context.Background(), cwd, "rev-parse", "--abbrev-ref", "HEAD")
			return strings.TrimSpace(out), err
		},
		repo: func() (repoconfig.Repo, error) { return repoconfig.Load(askRoot(cwd)) },
	}
}

// forgeUsage is a wrong command line: the message on stderr, exit 2.
func forgeUsage(cmd *cobra.Command, msg string) error {
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "%s: error: %s\n", cmd.CommandPath(), msg)
	return &exitError{code: forgeExitUsage, err: errSilent}
}

// fail prints err on stderr and picks the exit code: an *exitError keeps its code, any
// other error is a forge error, exit 1.
func (e *forgeEnv) fail(cmd *cobra.Command, err error) error {
	code := forgeExitForge
	var ee *exitError
	if errors.As(err, &ee) {
		code = ee.code
	}
	_, _ = fmt.Fprintf(e.stderr(cmd), "%s: %v\n", cmd.CommandPath(), err)
	return &exitError{code: code, err: errSilent}
}

// newForgeCommand is `lighthouse forge`, the wrapper around the API of the repo's forge.
func newForgeCommand() *cobra.Command { return newForgeCommandWith(defaultForgeEnv()) }

func newForgeCommandWith(env *forgeEnv) *cobra.Command {
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyParentJSON, annExample, whyParentExample),
		Use:         "forge",
		Short:       "Read and write issues, pull requests and milestones of this repo's forge",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return forgeUsage(cmd, "a subcommand is required")
			}
			return forgeUsage(cmd, fmt.Sprintf("unknown command %q", args[0]))
		},
		RunE: func(*cobra.Command, []string) error { return nil },
	}
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error { return forgeUsage(c, err.Error()) })
	cmd.AddCommand(newForgeIssueCommand(env), newForgePRCommand(env), newForgeMilestoneCommand(env), newForgeLabelCommand(env), newForgeAPICommand(env), newForgeAdvisoryCommand(env), newForgeVisibilityCommand(env))
	addForgeExitLines(cmd)
	return cmd
}

// forgeExitLine is the Exit: line of every `lighthouse forge` command: a forge error is 1
// (fail), a wrong command line, a missing configuration and a missing token are 2.
const forgeExitLine = "Exit: 0 ok | 1 the forge refused or failed | 2 wrong usage, or missing configuration or token."

// addForgeExitLines gives cmd and every command below it a Long with the Exit: line, after
// its Short.
func addForgeExitLines(cmd *cobra.Command) {
	if cmd.Long == "" {
		cmd.Long = cmd.Short + "\n\n" + forgeExitLine
	}
	for _, c := range cmd.Commands() {
		addForgeExitLines(c)
	}
}

// forgeGroup is a parent command that only holds subcommands; with no or an unknown one it is
// exit 2.
func forgeGroup(use, short string) *cobra.Command {
	return &cobra.Command{
		Annotations: agentNotes(annJSON, whyParentJSON, annExample, whyParentExample),
		Use:         use,
		Short:       short,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return forgeUsage(cmd, "a subcommand is required")
			}
			return forgeUsage(cmd, fmt.Sprintf("unknown command %q", args[0]))
		},
		RunE: func(*cobra.Command, []string) error { return nil },
	}
}

// forgeArgsRange is forgeArgs for a number of arguments between lo and hi.
func forgeArgsRange(lo, hi int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) < lo || len(args) > hi {
			return forgeUsage(cmd, fmt.Sprintf("accepts %d to %d argument(s), received %d", lo, hi, len(args)))
		}
		return nil
	}
}

// forgeArgs checks the positional arguments of a leaf command: exactly n.
func forgeArgs(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if len(args) != n {
			return forgeUsage(cmd, fmt.Sprintf("accepts %d argument(s), received %d", n, len(args)))
		}
		return nil
	}
}
