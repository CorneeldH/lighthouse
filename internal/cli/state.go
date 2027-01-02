package cli

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/boardstart"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// newStateCommand is `lighthouse state show|label|return|restore|answer|done`: the state of an issue, its
// blocking label with the rank rule, giving it back to To do, restoring a legacy saved needs_action,
// and answering or reporting done an open 🤖 Vraag.
func newStateCommand() *cobra.Command {
	return newStateCommandWith(newDefaultForgeOpener(), dbRunState(""))
}

// newStateCommandWith opens the forge with o (the repo, board and token_env of lighthouse.toml)
// and reads the run state of an issue with run.
func newStateCommandWith(o *forgeOpener, run func(context.Context, string, int) (string, error)) *cobra.Command {
	env := issuestate.Env{Config: boardstart.LoadConfig, Forge: forgeOpenWith(o, loadRepoAtConfigPath), Run: run}
	exit := func(code int) error {
		if code == 0 {
			return nil
		}
		return &exitError{code: code, err: errSilent}
	}
	var asJSON bool
	act := newInboxEnv(o, env)
	cmd := &cobra.Command{
		Use:   "state",
		Short: "Show the state of an issue, set its blocking label, give it back to To do, or answer its open Vraag",
		Long: "Keys: needs_session, blocked_issue, blocked_external, needs_action (blocked_issue outranks blocked_external; needs_action and needs_session stand next to a block label; the inbox shows a needs_action under a block as blocked; restore closes a legacy saved action).\n" +
			"answer and done act on the open 🤖 Vraag after a live check of the role in [dispatch] answer_permissions: a refusal prints its reason on stdout, exits 1 and writes nothing.\n" +
			"Exit 1 on a wrong issue number or key (no forge call) and on a forge error; exit 2 on wrong usage (an unknown flag, a wrong number of arguments), a config error or a missing token.",
	}
	show := &cobra.Command{
		Annotations: agentNotes(annExit, whyParentExit),
		Use:         "show <nr>",
		Example:     "  lighthouse state show 123",
		Short:       "Print the state of issue <nr>",
		Args:        cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			var emit func(issuestate.ShowDoc) error
			if asJSON {
				emit = func(d issuestate.ShowDoc) error { return writeJSON(c.OutOrStdout(), d) }
			}
			return exit(issuestate.Show(c.Context(), env, args[0], c.OutOrStdout(), emit))
		},
	}
	show.Flags().BoolVar(&asJSON, "json", false, "print the state as one JSON object: issue, state, blocked")
	cmd.AddCommand(
		show,
		newStateLabel(env, exit),
		&cobra.Command{
			Annotations: agentNotes(annJSON, whyWritesJSON, annExit, whyParentExit),
			Use:         "return <nr> <key>",
			Example:     "  lighthouse state return 123 blocked_external",
			Short:       "Give issue <nr> back: blocking label <key> and board status To do; Priority stays",
			Args:        cobra.ExactArgs(2),
			RunE: func(c *cobra.Command, args []string) error {
				return exit(issuestate.GiveBack(c.Context(), env, args[0], args[1], c.OutOrStdout()))
			},
		},
		&cobra.Command{
			Annotations: agentNotes(annJSON, whyWritesJSON, annExit, whyParentExit),
			Use:         "restore <nr>",
			Example:     "  lighthouse state restore 123",
			Short:       "Put back the needs_action a legacy block saved on issue <nr>, once no block label is left",
			Args:        cobra.ExactArgs(1),
			RunE: func(c *cobra.Command, args []string) error {
				return exit(issuestate.RestoreAction(c.Context(), env, args[0], c.OutOrStdout()))
			},
		},
	)
	cmd.AddCommand(newStateAnswerCommand(act), newStateDoneCommand(act), newStateControllerCommand(act, measuredWeekReset))
	return usageExit(cmd)
}

// dbRunState reads the state of the run of an issue from the database at path ("" is
// store.DefaultPath): "open", "parked", or "" without a run. It opens the database without the
// serve lock, so it works next to a running `lighthouse serve`. `state show` only reads: a
// missing database counts as no run and is neither created nor migrated (store.OpenShared does
// both), so the file is stat'ed first.
func dbRunState(path string) func(ctx context.Context, repo string, nr int) (string, error) {
	return func(ctx context.Context, repo string, nr int) (string, error) {
		p := path
		if p == "" {
			var err error
			if p, err = store.DefaultPath(); err != nil {
				return "", err
			}
		}
		if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
			return "", nil
		} else if err != nil {
			return "", err
		}
		st, err := store.OpenShared(ctx, p)
		if err != nil {
			return "", err
		}
		defer func() { _ = st.Close() }()
		return runStateIn(st.DB)(ctx, repo, nr)
	}
}

// runStateIn reads the state of the run of an issue from db, as dbRunState does; serve passes
// the database it holds open.
func runStateIn(db *sql.DB) func(ctx context.Context, repo string, nr int) (string, error) {
	return func(ctx context.Context, repo string, nr int) (string, error) {
		runs, _, _, err := dispatch.LoadView(ctx, db, []string{repo})
		if err != nil {
			return "", err
		}
		for _, r := range runs {
			if r.Issue == nr {
				return r.State, nil
			}
		}
		return "", nil
	}
}

// newStateLabel is `state label`, with the wait-date flags of blocked_external.
func newStateLabel(env issuestate.Env, exit func(int) error) *cobra.Command {
	var opt issuestate.LabelOptions
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON, annExit, whyParentExit),
		Use:         "label <nr> <key>",
		Example:     "  lighthouse state label 123 needs_session\n  lighthouse state label 123 blocked_external --until 2027-01-13",
		Short:       "Set label <key> on issue <nr>; blocked_issue also removes blocked_external, needs_action and a block label stay side by side; blocked_external takes --until or --check-on",
		Long: "Set label <key> on issue <nr>. blocked_external takes one date, as YYYY-MM-DD and not in the past: " +
			"--until <date> (the block lapses after that date) or --check-on <date> (the tick then asks to check how it stands); " +
			"the date goes in a marker comment, and setting blocked_external without a date lets an earlier date lapse. " +
			"Exit 2 on an invalid date, both flags, or a flag with another key, before any forge call.",
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			opt.UntilSet = c.Flags().Changed("until")
			opt.CheckOnSet = c.Flags().Changed("check-on")
			return exit(issuestate.Label(c.Context(), env, args[0], args[1], opt, c.OutOrStdout()))
		},
	}
	cmd.Flags().StringVar(&opt.Until, "until", "", "blocked_external: the block lapses after this date (YYYY-MM-DD)")
	cmd.Flags().StringVar(&opt.CheckOn, "check-on", "", "blocked_external: ask to check how it stands on this date (YYYY-MM-DD)")
	return cmd
}
