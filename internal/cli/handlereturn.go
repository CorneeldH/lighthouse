package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// handleReturnEnv is what `lighthouse handle-return` takes from its surroundings; it is the
// environment of ask, so a test replaces it the same way.
type handleReturnEnv askEnv

func defaultHandleReturnEnv() handleReturnEnv { return handleReturnEnv(defaultAskEnv()) }

// newHandleReturnCommand is `lighthouse handle-return <nr> [--note <tekst>]`: it settles a
// returned issue without a label by posting a `🤖 Handled` under the last `🤖 Returned`.
func newHandleReturnCommand(env handleReturnEnv) *cobra.Command {
	var note string
	cmd := &cobra.Command{
		Use:   "handle-return <nr> [--note <tekst>]",
		Short: "Handel een Teruggegeven af met een 🤖 Afgehandeld, zonder label of status",
		Long: "Handel de laatste 🤖 Teruggegeven van een issue af: post een 🤖 Afgehandeld met de URL van die\n" +
			"Teruggegeven en, met --note, een korte reden. Alleen als de laatste kop van het issue een\n" +
			"Teruggegeven is en de token-login vertrouwd is ([dispatch] answer_permissions). Raakt label,\n" +
			"status en de Teruggegeven zelf niet. Schrijft de comment-URL.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			err := handleReturn(cmd.Context(), env, args[0], note, cmd.OutOrStdout())
			if err == nil {
				return nil
			}
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "lighthouse handle-return: %v\n", err)
			return errSilent
		},
	}
	cmd.Flags().StringVar(&note, "note", "", "een korte reden (één regel); optioneel")
	return cmd
}

// handleReturn posts the Handled for issue nrArg. Every refusal comes before the post.
func handleReturn(ctx context.Context, env handleReturnEnv, nrArg, note string, out io.Writer) error {
	nr, err := strconv.Atoi(nrArg)
	if err != nil || nr < 1 {
		return fmt.Errorf("%q is geen issuenummer", nrArg)
	}
	repo, err := repoconfig.Load(askRoot(env.Cwd))
	if err != nil {
		return err
	}
	rf, err := askOpener(askEnv(env)).forRepo(ctx, repo)
	if err != nil {
		return err
	}
	comments, err := rf.Comments(ctx, nr)
	if err != nil {
		return err
	}
	status := protocol.Classify(comments)
	if status.State != protocol.StateReturned {
		return fmt.Errorf("issue #%d: geen Teruggegeven om af te handelen", nr)
	}
	if err := requireTrusted(ctx, rf); err != nil {
		return err
	}
	body := protocol.RenderHandled(status.Comment.URL, note, "", repo.Language)
	comment, err := rf.CreateComment(ctx, nr, body)
	if err != nil {
		return fmt.Errorf("plaatsen mislukt: %w", err)
	}
	_, err = fmt.Fprintln(out, comment.URL)
	return err
}

// requireTrusted fails unless the login of the token has a role in [dispatch] answer_permissions
// of the host configuration, like fetchTrust does for an author.
func requireTrusted(ctx context.Context, rf repoForge) error {
	login, err := rf.who()
	if err != nil {
		return err
	}
	cfg, err := hostconfig.LoadDispatch(hostconfig.Path())
	if err != nil {
		return err
	}
	ok, err := dispatch.NewTrust(rf.Forge, cfg.AnswerPermissions).Trusted(ctx, login)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("de token-login " + login + " is niet vertrouwd ([dispatch] answer_permissions)")
	}
	return nil
}
