package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/store"
	telreport "github.com/CorneeldH/lighthouse/internal/telemetry/report"
)

// telemetryReadEnv is what the telemetry read commands take from their surroundings, so a test can
// replace it.
type telemetryReadEnv struct {
	DBPath func() (string, error) // the default path of lighthouse.db, replaced by --db
	Now    func() time.Time
}

func defaultTelemetryReadEnv() telemetryReadEnv {
	return telemetryReadEnv{DBPath: store.DefaultPath, Now: time.Now}
}

// telemetryRead is what one read command computes from a report source; its result is the JSON
// of the matching endpoint.
type telemetryRead func(ctx context.Context, src telreport.Source) (any, error)

// newTelemetryReadCommands are `lighthouse telemetry components|coverage|timeline|trajectories|compare`:
// the reports of the telemetry endpoints, as the same JSON.
func newTelemetryReadCommands(env telemetryReadEnv) []*cobra.Command {
	return []*cobra.Command{
		newTelemetryReadCommand(env, "components", "Print the components report as JSON", false, false,
			func(ctx context.Context, src telreport.Source, f telreport.Filter, _ []string) (any, error) {
				return telreport.ComponentsView(ctx, src, f)
			}),
		newTelemetryReadCommand(env, "coverage", "Print the coverage report of a repo as JSON", true, false,
			func(ctx context.Context, src telreport.Source, f telreport.Filter, _ []string) (any, error) {
				return telreport.CoverageView(ctx, src, f.Repo)
			}),
		newTelemetryReadCommand(env, "timeline", "Print the timeline of a repo as JSON", true, false,
			func(ctx context.Context, src telreport.Source, f telreport.Filter, _ []string) (any, error) {
				return telreport.TimelineView(ctx, src, f.Repo)
			}),
		newTelemetryReadCommand(env, "trajectories [id]", "Print the trajectory list, or one trajectory by id, as JSON", false, true,
			readTrajectories),
		newTelemetryCompareCommand(env),
	}
}

func readTrajectories(ctx context.Context, src telreport.Source, f telreport.Filter, args []string) (any, error) {
	if len(args) == 0 {
		return telreport.TrajectoriesView(ctx, src, f)
	}
	id, _ := strconv.ParseInt(args[0], 10, 64) // checked by trajectoryArgs
	d, err := telreport.TrajectoryView(ctx, src, id)
	if errors.Is(err, telreport.ErrTrajectoryNotFound) {
		return nil, &exitError{code: 1, err: fmt.Errorf("no trajectory with id %d: list the ids with `lighthouse telemetry trajectories`", id)}
	}
	return d, err
}

// trajectoryArgs allows no argument or one numeric id.
func trajectoryArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 1 {
		return usageErr(fmt.Errorf("%s: takes at most one id, got %d arguments", cmd.CommandPath(), len(args)))
	}
	if len(args) == 1 {
		if _, err := strconv.ParseInt(args[0], 10, 64); err != nil {
			return usageErr(fmt.Errorf("%s: the id must be a number, got %q", cmd.CommandPath(), args[0]))
		}
		return noFiltersWithID(cmd)
	}
	return nil
}

// noFiltersWithID refuses a filter flag next to an id: the filters apply to the list only.
func noFiltersWithID(cmd *cobra.Command) error {
	var set []string
	for _, name := range []string{"repo", "route", "size", "pr-size", "area", "model", "harness", "component"} {
		if cmd.Flags().Changed(name) {
			set = append(set, "--"+name)
		}
	}
	if len(set) > 0 {
		return usageErr(fmt.Errorf("%s: %s apply to the list only, not to one trajectory by id", cmd.CommandPath(), strings.Join(set, ", ")))
	}
	return nil
}

// telemetryReadExample is the Example of one read command, derived from its Use.
func telemetryReadExample(use string) string {
	name, _, _ := strings.Cut(use, " ")
	switch name {
	case "components":
		return "  lighthouse telemetry components --repo owner/name --harness claude"
	case "coverage", "timeline":
		return "  lighthouse telemetry " + name + " --repo owner/name"
	case "trajectories":
		return "  lighthouse telemetry trajectories --repo owner/name --route plan\n  lighthouse telemetry trajectories 12"
	}
	return "  lighthouse telemetry " + name
}

func newTelemetryReadCommand(env telemetryReadEnv, use, short string, repoOnly, withID bool,
	read func(context.Context, telreport.Source, telreport.Filter, []string) (any, error)) *cobra.Command {
	var db string
	var f telreport.Filter
	cmd := &cobra.Command{
		Example:     telemetryReadExample(use),
		Annotations: agentNotes(annOutput, "json"),
		Use:         use,
		Short:       short,
		Long: short + ".\n\nThe JSON is the one of the matching /api/telemetry endpoint. The database is read live and\n" +
			"never written.\n\n" +
			"Exit: 0 printed | 1 a database error, also a missing database, or an unknown id | 2 wrong usage.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTelemetryRead(cmd, env, db, func(ctx context.Context, src telreport.Source) (any, error) {
				return read(ctx, src, f, args)
			})
		},
	}
	if withID {
		cmd.Args = trajectoryArgs
	} else {
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageErr(fmt.Errorf("%s: takes no arguments, got %d", cmd.CommandPath(), len(args)))
			}
			return nil
		}
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&db, "db", "", "the database; default the lighthouse.db of the state directory")
	cmd.Flags().StringVar(&f.Repo, "repo", "", "only this repo (owner/name)")
	if !repoOnly {
		addFilterFlags(cmd, &f, withID)
	}
	return cmd
}

// addFilterFlags adds the endpoint filters besides --repo; --component only where withComponent.
func addFilterFlags(cmd *cobra.Command, f *telreport.Filter, withComponent bool) {
	fl := cmd.Flags()
	fl.StringVar(&f.Route, "route", "", "only this route")
	fl.StringVar(&f.Size, "size", "", "only this size class")
	fl.StringVar(&f.PRSize, "pr-size", "", "only this PR size class")
	fl.StringVar(&f.Area, "area", "", "only this area")
	fl.StringVar(&f.Model, "model", "", "only this model")
	fl.StringVar(&f.Harness, "harness", "", "only this harness")
	if withComponent {
		fl.StringVar(&f.Component, "component", "", "only trajectories where this component ran")
	}
}

// runTelemetryRead opens the database for this one call, computes the report and prints it.
func runTelemetryRead(cmd *cobra.Command, env telemetryReadEnv, db string, read telemetryRead) error {
	return withTelemetrySource(cmd, env, db, func(ctx context.Context, src telreport.Source) error {
		v, err := read(ctx, src)
		if err != nil {
			return err
		}
		return printJSON(cmd.OutOrStdout(), v)
	})
}

func printJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false) // the bytes of the endpoint, which does not escape either
	return enc.Encode(v)
}

// withTelemetrySource opens the database for this one call and runs use on its report source; an
// error of use that is not an exitError becomes exit code 1.
func withTelemetrySource(cmd *cobra.Command, env telemetryReadEnv, db string, use func(context.Context, telreport.Source) error) error {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	if db == "" {
		p, err := env.DBPath()
		if err != nil {
			return &exitError{code: 1, err: fmt.Errorf("%w: run `lighthouse telemetry collect` first", err)}
		}
		db = p
	}
	st, err := store.OpenReadOnlyLive(ctx, db)
	if err != nil {
		return &exitError{code: 1, err: fmt.Errorf("%w: run `lighthouse telemetry collect` first", err)}
	}
	defer func() { _ = st.Close() }()
	if err := use(ctx, telreport.NewReader(st.DB, env.Now)); err != nil {
		var ee *exitError
		if errors.As(err, &ee) {
			return err
		}
		return &exitError{code: 1, err: err}
	}
	return nil
}
