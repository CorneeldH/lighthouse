package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// prioritiesEnv is what `lighthouse priorities` takes from its surroundings.
type prioritiesEnv struct {
	DBPath func() (string, error)
	Repos  func(errOut io.Writer) (sources []overview.RepoSource, slugs []string, err error)
}

// defaultPrioritiesEnv reads the same repos as `lighthouse serve`.
func defaultPrioritiesEnv() prioritiesEnv {
	return prioritiesEnv{
		DBPath: store.DefaultPath,
		Repos: func(errOut io.Writer) ([]overview.RepoSource, []string, error) {
			return forgeRepos(hostconfig.Path(), os.Getenv("LIGHTHOUSE_FORGE_REPO"), envOr("LIGHTHOUSE_FORGE_URL", ""), os.Getenv, errOut)
		},
	}
}

func newPrioritiesCommand(env prioritiesEnv) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "priorities [--json]",
		Short: "Read the prioritisation lists fresh from the forge",
		Long: `Read the prioritisation lists (the planning of every served repo and its dispatch runs)
fresh from the forge, without a running lighthouse serve.

Exit: 0 done | 1 a forge, database or unknown-id error | 2 wrong usage`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageErr(fmt.Errorf("%s: unrecognized arguments: %v", cmd.CommandPath(), args))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			res, err := loadPriorities(cmd.Context(), env, cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			return writePriorities(cmd.OutOrStdout(), res, asJSON)
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the lists as one JSON object with repos and runs")
	return cmd
}

// loadPriorities builds the lists fresh, with no serve, no HTTP and no cache. Every error is an
// exit 1 whose message names the next step.
func loadPriorities(ctx context.Context, env prioritiesEnv, errOut io.Writer) (priorities.Result, error) {
	path, err := env.DBPath()
	if err != nil {
		return priorities.Result{}, &exitError{code: 1, err: err}
	}
	st, err := store.OpenShared(ctx, path)
	if err != nil {
		return priorities.Result{}, &exitError{code: 1, err: fmt.Errorf("%w; check the database at %s", err, path)}
	}
	defer func() { _ = st.Close() }()
	sources, slugs, err := env.Repos(errOut)
	if err != nil {
		return priorities.Result{}, &exitError{code: 1, err: fmt.Errorf("%w; check host.toml", err)}
	}
	res, err := priorities.Load(ctx,
		func(ctx context.Context) ([]priorities.Repo, error) { return buildPriorities(ctx, sources) },
		func(ctx context.Context) ([]priorities.Run, error) {
			views, _, err := dispatch.LoadView(ctx, st.DB, slugs)
			if err != nil {
				return nil, err
			}
			return dispatch.PriorityRuns(views), nil
		})
	if err != nil {
		return priorities.Result{}, &exitError{code: 1, err: prioritiesFailure(err, path)}
	}
	return res, nil
}

// prioritiesFailure words err with the next step.
func prioritiesFailure(err error, dbPath string) error {
	var runsErr *priorities.RunsError
	switch {
	case errors.Is(err, forge.ErrNotConfigured):
		return errors.New("forge not configured: set [dispatch] repos in host.toml or LIGHTHOUSE_FORGE_REPO")
	case errors.As(err, &runsErr):
		return fmt.Errorf("%w; check the database at %s", err, dbPath)
	default:
		return fmt.Errorf("%w; check the forge token and the repo, then run lighthouse priorities again", err)
	}
}

// writePriorities prints res as JSON, or as one line per repo and one for the runs.
func writePriorities(out io.Writer, res priorities.Result, asJSON bool) error {
	if asJSON {
		return json.NewEncoder(out).Encode(res)
	}
	for _, r := range res.Repos {
		if _, err := fmt.Fprintf(out, "%s: %d issues, %d milestones\n", r.Slug, len(r.Issues), len(r.Milestones)); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(out, "%d runs\n", len(res.Runs))
	return err
}
