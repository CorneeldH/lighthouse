package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/server"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// prioritiesEnv is what `lighthouse priorities` takes from its surroundings.
type prioritiesEnv struct {
	DBPath func() (string, error)
	Repos  func(errOut io.Writer) (serveForge, error)
}

// defaultPrioritiesEnv reads the same repos as `lighthouse serve`.
func defaultPrioritiesEnv() prioritiesEnv {
	return prioritiesEnv{
		DBPath: store.DefaultPath,
		Repos: func(errOut io.Writer) (serveForge, error) {
			return forgeReposFallback(hostconfig.Path(), os.Getenv("LIGHTHOUSE_FORGE_REPO"), envOr("LIGHTHOUSE_FORGE_URL", ""), os.Getenv, forgeTokenFallback, errOut)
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
		Example: "  lighthouse priorities --json",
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
	cmd.AddCommand(newPrioritiesSetRankCommand(env))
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
	served, err := env.Repos(errOut)
	if err != nil {
		return priorities.Result{}, &exitError{code: 1, err: fmt.Errorf("%w; check host.toml", err)}
	}
	at := time.Now().UTC()
	res, err := priorities.Load(ctx,
		func(ctx context.Context) ([]priorities.Repo, error) { return buildPriorities(ctx, served.sources) },
		func(ctx context.Context) ([]priorities.Run, []priorities.Waiting, error) {
			views, _, waiting, err := dispatch.LoadView(ctx, st.DB, served.slugs)
			if err != nil {
				return nil, nil, err
			}
			return dispatch.PriorityRuns(views), dispatch.PriorityWaiting(waiting), nil
		})
	if err != nil {
		return priorities.Result{}, &exitError{code: 1, err: prioritiesFailure(err, path)}
	}
	res.Sources = readSources(at, served)
	return res, nil
}

// readSources is the sources of a fresh read started at at, in the shape of serve: every repo
// of served in configuration order, ready with built_at at when it opened (a repo that failed
// fails the command), or failed with the reason it does not open.
func readSources(at time.Time, served serveForge) []priorities.SourceStatus {
	order, reasons := server.SourceOrder(served.sources, served.unopenable)
	out := make([]priorities.SourceStatus, 0, len(order))
	for _, slug := range order {
		s := priorities.SourceStatus{Slug: slug, State: priorities.StateReady, BuiltAt: &at}
		if reason, ok := reasons[slug]; ok {
			s = priorities.SourceStatus{Slug: slug, State: priorities.StateFailed, Error: reason}
		}
		out = append(out, s)
	}
	return out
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
		return writeJSON(out, res)
	}
	for _, r := range res.Repos {
		if _, err := fmt.Fprintf(out, "%s: %d issues, %d milestones\n", r.Slug, len(r.Issues), len(r.Milestones)); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(out, "%d runs\n", len(res.Runs))
	return err
}

const (
	maxRankChanges = 200
	maxRankTo      = 1000000
	rankNone       = "none"
	rankNextStep   = "run lighthouse priorities"
)

func newPrioritiesSetRankCommand(env prioritiesEnv) *cobra.Command {
	var repo string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "set-rank --repo <owner/name> <number>:<from>:<to>... [--json]",
		Short: "Write the rank of milestones on the forge",
		Long: `Write the rank (the "Priority: N" line) of milestones in one repo. Every argument is
<number>:<from>:<to>: <from> is the rank the milestone has now (a number, or none when it has
none) and <to> the rank it gets. Nothing is written when a rank on the forge differs from <from>.

Exit: 0 done | 1 a forge, unknown-id or stale error | 2 wrong usage`,
		Example: "  lighthouse priorities set-rank --repo CorneeldH/lighthouse 25:none:1 12:1:2 --json",
		Args: func(cmd *cobra.Command, args []string) error {
			_, err := parseRankChanges(args)
			if err != nil {
				return usageErr(fmt.Errorf("%s: %w", cmd.CommandPath(), err))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if repo == "" {
				return usageErr(fmt.Errorf("%s: --repo is required", cmd.CommandPath()))
			}
			changes, _ := parseRankChanges(args) // checked by Args
			res, err := setRanks(cmd.Context(), env, cmd.ErrOrStderr(), priorities.RanksRequest{Repo: repo, Changes: changes})
			if err != nil {
				return err
			}
			return writeRanks(cmd.OutOrStdout(), res, asJSON)
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&repo, "repo", "", "the repo of the milestones, as owner/name (required)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the result as one JSON object")
	return cmd
}

// parseRankChanges parses every argument and rejects none, a duplicate number or too many.
func parseRankChanges(args []string) ([]priorities.RankChange, error) {
	if len(args) == 0 {
		return nil, errors.New("give at least one <number>:<from>:<to>")
	}
	if len(args) > maxRankChanges {
		return nil, fmt.Errorf("at most %d changes, got %d", maxRankChanges, len(args))
	}
	seen := make(map[int]bool, len(args))
	changes := make([]priorities.RankChange, 0, len(args))
	for _, a := range args {
		c, err := parseRankChange(a)
		if err != nil {
			return nil, err
		}
		if seen[c.Number] {
			return nil, fmt.Errorf("milestone %d given twice", c.Number)
		}
		seen[c.Number] = true
		changes = append(changes, c)
	}
	return changes, nil
}

// parseRankChange parses <number>:<from>:<to>; from is a number >= 1 or none.
func parseRankChange(arg string) (priorities.RankChange, error) {
	bad := func(why string) (priorities.RankChange, error) {
		return priorities.RankChange{}, fmt.Errorf("invalid change %q: %s (want <number>:<from>:<to>)", arg, why)
	}
	parts := strings.Split(arg, ":")
	if len(parts) != 3 {
		return bad("expected three parts")
	}
	number, err := strconv.Atoi(parts[0])
	if err != nil || number < 1 {
		return bad("number must be 1 or more")
	}
	c := priorities.RankChange{Number: number}
	if parts[1] != rankNone {
		from, err := strconv.Atoi(parts[1])
		if err != nil || from < 1 {
			return bad("from must be 1 or more, or " + rankNone)
		}
		c.From = &from
	}
	to, err := strconv.Atoi(parts[2])
	if err != nil || to < 1 || to > maxRankTo {
		return bad("to must be in 1.." + strconv.Itoa(maxRankTo))
	}
	c.To = to
	return c, nil
}

// setRanks writes req on the forges of the served repos; it opens no database. Every error is an
// exit 1 whose message names the next step.
func setRanks(ctx context.Context, env prioritiesEnv, errOut io.Writer, req priorities.RanksRequest) (priorities.RanksResult, error) {
	served, err := env.Repos(errOut)
	if err != nil {
		return priorities.RanksResult{}, &exitError{code: 1, err: fmt.Errorf("%w; check host.toml", err)}
	}
	if len(served.sources) == 0 {
		return priorities.RanksResult{}, &exitError{code: 1, err: rankFailure(forge.ErrNotConfigured, req.Repo)}
	}
	_, forges := prioritySources(served.sources)
	res, err := priorities.Rank(ctx, forges, req, nil)
	if err != nil {
		return priorities.RanksResult{}, &exitError{code: 1, err: rankFailure(err, req.Repo)}
	}
	return res, nil
}

// rankFailure words err with the next step.
func rankFailure(err error, repo string) error {
	var stale *priorities.StaleError
	var write *priorities.WriteError
	switch {
	case errors.Is(err, priorities.ErrUnknownRepo):
		return fmt.Errorf("unknown repo %q: the repos are those of serve; check host.toml or %s", repo, rankNextStep)
	case errors.As(err, &stale):
		return fmt.Errorf("%w: nothing written; %s for the current ranks and try again", err, rankNextStep)
	case errors.As(err, &write):
		return fmt.Errorf("%w; %s for the current ranks before trying again", err, rankNextStep)
	case errors.Is(err, forge.ErrNotConfigured):
		return prioritiesFailure(err, "")
	default:
		return fmt.Errorf("%w; nothing written; check the milestone number with lighthouse priorities", err)
	}
}

// writeRanks prints res as JSON, or as one line naming the milestones written.
func writeRanks(out io.Writer, res priorities.RanksResult, asJSON bool) error {
	if asJSON {
		return writeJSON(out, res)
	}
	nums := make([]string, len(res.Written))
	for i, n := range res.Written {
		nums[i] = strconv.Itoa(n)
	}
	_, err := fmt.Fprintf(out, "written: %s\n", strings.Join(nums, " "))
	return err
}
