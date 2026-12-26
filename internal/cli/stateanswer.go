package cli

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/inboxact"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
)

// inboxEnv is the environment of `state answer` and `state done`: the state env over one opened
// forge, the login of its token and the trust of [dispatch] answer_permissions.
type inboxEnv struct {
	act inboxact.Env
	cfg func() error
}

// newInboxEnv opens the forge of env once, on first use, and hangs the login of its token
// (rf.who) and the trust check on it.
func newInboxEnv(o *forgeOpener, env issuestate.Env) *inboxEnv {
	open := repoForgeOpenWith(o, loadRepoAtConfigPath)
	var rf *repoForge
	get := func(ctx context.Context) (repoForge, error) {
		if rf != nil {
			return *rf, nil
		}
		f, err := open(ctx)
		if err != nil {
			return repoForge{}, err
		}
		rf = &f
		return f, nil
	}
	var trusted func(context.Context, string) (bool, error)
	state := env
	state.Forge = func(ctx context.Context) (forge.Forge, error) {
		f, err := get(ctx)
		return f.Forge, err
	}
	return &inboxEnv{
		cfg: func() error { _, err := env.Config(); return err },
		act: inboxact.Env{
			State: state,
			Login: func(ctx context.Context) (string, error) {
				f, err := get(ctx)
				if err != nil {
					return "", err
				}
				return f.who()
			},
			Trusted: func(ctx context.Context, login string) (bool, error) {
				if trusted == nil {
					f, err := get(ctx)
					if err != nil {
						return false, err
					}
					trust, err := newHandleReturnTrust(f)
					if err != nil {
						return false, err
					}
					trusted = trust.Trusted
				}
				return trusted(ctx, login)
			},
		},
	}
}

// stateActionUsage is the line for a wrong issue number or question id; exit 1.
const stateActionUsage = "state: usage: lighthouse state answer <nr> --question <id> [--choice 0,1] [--text \"...\"] [--confirm] | done <nr> [--question <id>]"

// finish turns the outcome of an inboxact action into an exit: a refusal prints its reason on
// stdout and exits 1; a config error (exit 2 before any forge call) and a token error keep
// their code; another error is a forge error, exit 1. A posted action prints its URL, if any.
func finish(c *cobra.Command, res inboxact.Result, err error) error {
	var ee *exitError
	switch {
	case err == nil:
		if res.URL != "" {
			_, _ = fmt.Fprintln(c.OutOrStdout(), res.URL)
		}
		return nil
	case errors.Is(err, inboxact.ErrRefused):
		_, _ = fmt.Fprintln(c.OutOrStdout(), res.Reason)
		return &exitError{code: 1, err: errSilent}
	case errors.As(err, &ee):
		return err
	}
	return &exitError{code: 1, err: err}
}

// parseNr is the issue number of args[0]; a wrong one prints the usage line and exits 1.
func parseNr(c *cobra.Command, arg string) (int, error) {
	nr, err := strconv.Atoi(arg)
	if err != nil || nr < 1 {
		_, _ = fmt.Fprintln(c.OutOrStdout(), stateActionUsage)
		return 0, &exitError{code: 1, err: errSilent}
	}
	return nr, nil
}

// start parses the issue number and checks the config, so a config error is exit 2.
func (e *inboxEnv) start(c *cobra.Command, arg string) (int, error) {
	nr, err := parseNr(c, arg)
	if err != nil {
		return 0, err
	}
	if err := e.cfg(); err != nil {
		return 0, &exitError{code: forgeExitUsage, err: err}
	}
	return nr, nil
}

// newStateAnswerCommand is `lighthouse state answer`.
func newStateAnswerCommand(e *inboxEnv) *cobra.Command {
	var (
		question int64
		choice   []int
		text     string
		confirm  bool
	)
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON, annExit, whyParentExit),
		Use:         "answer <nr> --question <id> [--choice 0,1] [--text \"...\"] [--confirm]",
		Example:     "  lighthouse state answer 123 --question 456 --choice 0,1",
		Long:        "--choice counts options from 0 per sub-question (0 is option a), while the posted answer numbers the sub-questions from 1; a question with one sub-question gets the bare option text.",
		Short:       "Answer the open 🤖 Vraag with comment id <id> on issue <nr>; a refusal prints its reason and writes nothing",
		Args:        cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			nr, err := e.start(c, args[0])
			if err != nil {
				return err
			}
			res, err := inboxact.Answer(c.Context(), e.act, inboxact.AnswerRequest{
				Issue: nr, QuestionID: question, Choice: choice, Free: text, Confirm: confirm,
			})
			return finish(c, res, err)
		},
	}
	cmd.Flags().Int64Var(&question, "question", 0, "comment id of the open Vraag")
	cmd.Flags().IntSliceVar(&choice, "choice", nil, "with options: the option index per sub-question, counted from 0 (0 is option a), e.g. 0,1; the posted answer numbers the sub-questions from 1")
	cmd.Flags().StringVar(&text, "text", "", "without options: the answer in text")
	cmd.Flags().BoolVar(&confirm, "confirm", false, "confirm an answer that grants rights")
	_ = cmd.MarkFlagRequired("question")
	return cmd
}

// newStateDoneCommand is `lighthouse state done`.
func newStateDoneCommand(e *inboxEnv) *cobra.Command {
	var question int64
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON, annExit, whyParentExit),
		Use:         "done <nr> [--question <id>]",
		Example:     "  lighthouse state done 123",
		Short:       "Report done: with --question answer that need: do Vraag `gedaan`, without it take needs_action off issue <nr>",
		Args:        cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			nr, err := e.start(c, args[0])
			if err != nil {
				return err
			}
			res, err := inboxact.Done(c.Context(), e.act, nr, question)
			return finish(c, res, err)
		},
	}
	cmd.Flags().Int64Var(&question, "question", 0, "comment id of the open need: do Vraag to report done")
	return cmd
}
