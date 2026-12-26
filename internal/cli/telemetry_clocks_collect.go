package cli

// The clocks of a trajectory (#852): computed from lighthouse.db and the forge, and stored in
// trajectory_clocks. `lighthouse trajectory` measures one issue; `lighthouse telemetry clocks
// collect` measures every trajectory of the repo. Both go through measureClocks, which is
// idempotent: measuring again overwrites the rows.

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
	telreport "github.com/CorneeldH/lighthouse/internal/telemetry/report"
)

// forgeClockSource reads the forge times of an issue, with the needs-mind and in-progress
// label names of the repo.
func forgeClockSource(f trajectoryForge, repo repoconfig.Repo) func(context.Context, int) (telemetry.ClockTimes, error) {
	return telemetry.ForgeClockTimes(f, repo.Labels.NeedsSession, repo.Labels.StatusInProgress)
}

// measureClocks computes the clocks of one trajectory at now and stores them; it returns the
// timeline they were computed from as well. Without a pick-up label event, lead_from_todo
// starts at the first run.
func measureClocks(ctx context.Context, db *sql.DB, trajectoryID int64, times telemetry.ClockTimes, now time.Time) (telemetry.TrajectoryTimeline, []telemetry.Clock, error) {
	in, err := telemetry.LoadClockSource(ctx, db, trajectoryID, times.ClosedAt, now)
	if err != nil {
		return telemetry.TrajectoryTimeline{}, nil, err
	}
	if in.Cost, err = telreport.TrajectoryCost(ctx, db, trajectoryID); err != nil {
		return telemetry.TrajectoryTimeline{}, nil, err
	}
	in.CreatedAt, in.NeedsMindAt, in.TodoPickupAt = times.CreatedAt, times.NeedsMindAt, times.TodoPickupAt
	in.LabelEventsKnown = times.LabelEventsKnown
	if in.TodoPickupAt.IsZero() {
		in.TodoPickupAt = in.FirstRunAt
	}
	clocks := telemetry.Clocks(in, now)
	if err := telemetry.RecordClocks(ctx, db, trajectoryID, clocks, now); err != nil {
		return telemetry.TrajectoryTimeline{}, nil, err
	}
	return in.Timeline, clocks, nil
}

// newTelemetryClocksCommand is the `lighthouse telemetry clocks` group.
func newTelemetryClocksCommand(env trajectoryEnv) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "clocks",
		Short: "Measure the clocks of the trajectories of a repo",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newTelemetryClocksCollectCommand(env))
	return usageSelf(cmd)
}

// newTelemetryClocksCollectCommand is `lighthouse telemetry clocks collect [--repo-dir <path>] [--db <path>]`.
func newTelemetryClocksCollectCommand(env trajectoryEnv) *cobra.Command {
	var repoDir, dbPath string
	cmd := &cobra.Command{
		Example:     "  lighthouse telemetry clocks collect\n  lighthouse telemetry clocks collect --repo-dir . --db ./lighthouse.db",
		Annotations: agentNotes(annJSON, "it writes to lighthouse.db and prints one summary line; a skipped issue is a line on stderr"),
		Use:         "collect [--repo-dir <path>] [--db <path>]",
		Short:       "Measure and store the clocks of every trajectory of the repo",
		Long: "Measure the clocks of every trajectory of the repo, as lighthouse trajectory does for one\n" +
			"issue, and store them in lighthouse.db (trajectory_clocks, one row per clock; measuring\n" +
			"again overwrites). An issue without a run or session has no trajectory and is not\n" +
			"measured. An issue whose forge read fails is skipped with one line on stderr:\n" +
			"clocks: skip issue <n>: <reason>; the rest is measured. The pass ends with one line:\n" +
			"clocks: <n> measured, <m> skipped. The clocks are separate measurements and are never\n" +
			"added together.\n\n" +
			"Exit: 0 measured, also when issues were skipped | 1 a config, forge or database error |\n" +
			"2 wrong usage.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageErr(fmt.Errorf("%s: takes no arguments, got %d", cmd.CommandPath(), len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := runClocksCollect(cmd.Context(), env, repoDir, dbPath, cmd.OutOrStdout(), cmd.ErrOrStderr()); err != nil {
				return &exitError{code: 1, err: err}
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&repoDir, "repo-dir", ".", "the clone of the repo")
	cmd.Flags().StringVar(&dbPath, "db", "", "the database; default the lighthouse.db of the state directory")
	return cmd
}

func runClocksCollect(ctx context.Context, env trajectoryEnv, dir, dbPath string, out, errOut io.Writer) error {
	repo, st, err := openTrajectoryStore(ctx, dir, dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	refs, err := telemetry.RepoTrajectories(ctx, st.DB, repo.Slug)
	if err != nil {
		return err
	}
	measured := 0
	if len(refs) > 0 {
		f, err := env.open(ctx, repo)
		if err != nil {
			return err
		}
		if measured, err = measureAll(ctx, st.DB, forgeClockSource(f, repo), refs, env.Now(), errOut); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(out, "clocks: %d measured, %d skipped\n", measured, len(refs)-measured)
	return err
}

// measureAll measures every trajectory of refs and returns how many it measured; a forge error
// skips that issue with a line on errOut, a database error ends the pass.
func measureAll(ctx context.Context, db *sql.DB, source func(context.Context, int) (telemetry.ClockTimes, error),
	refs []telemetry.TrajectoryRef, now time.Time, errOut io.Writer) (int, error) {
	measured := 0
	for _, r := range refs {
		times, err := source(ctx, r.Issue)
		if err != nil {
			_, _ = fmt.Fprintf(errOut, "clocks: skip issue %d: %v\n", r.Issue, err)
			continue
		}
		if _, _, err := measureClocks(ctx, db, r.ID, times, now); err != nil {
			return measured, err
		}
		measured++
	}
	return measured, nil
}
