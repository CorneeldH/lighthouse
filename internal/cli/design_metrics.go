package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	lhconfig "github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/designmetrics"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// reportHistoryRounds is how many scheduled rounds `design-metrics report` reads back.
const reportHistoryRounds = 52

// designMetricsEnv is what `lighthouse design-metrics` takes from its surroundings, so a test can
// replace it.
type designMetricsEnv struct {
	Run  workplace.Runner
	Now  func() time.Time
	Axes func() []designmetrics.Axis // nil: designmetrics.DefaultAxes
}

func defaultDesignMetricsEnv() designMetricsEnv {
	return designMetricsEnv{Run: workplace.ExecRunner(), Now: time.Now}
}

func (e designMetricsEnv) axes() []designmetrics.Axis {
	if e.Axes != nil {
		return e.Axes()
	}
	return designmetrics.DefaultAxes()
}

// designMetricsFlags are the flags both subcommands share.
type designMetricsFlags struct {
	axis, repoDir, db string
	asJSON            bool
}

func (f *designMetricsFlags) bind(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.axis, "axis", "", "only this axis (duplication, imports, change_amp, hotspots); default all")
	cmd.Flags().StringVar(&f.repoDir, "repo-dir", ".", "the clone of the repo to measure")
	cmd.Flags().StringVar(&f.db, "db", "", "the database; default the lighthouse.db of the state directory")
	cmd.Flags().BoolVar(&f.asJSON, "json", false, "print the same values as one line of JSON on stdout")
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) != 0 {
			return usageErr(fmt.Errorf("%s: takes no arguments, got %d", cmd.CommandPath(), len(args)))
		}
		return nil
	}
}

// newDesignMetricsCommand is `lighthouse design-metrics measure|report`.
func newDesignMetricsCommand(env designMetricsEnv) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "design-metrics",
		Short: "Measure the design axes of a repo and report their trend",
	}
	cmd.AddCommand(newDesignMetricsMeasureCommand(env), newDesignMetricsReportCommand(env))
	return usageSelf(cmd)
}

func newDesignMetricsMeasureCommand(env designMetricsEnv) *cobra.Command {
	var f designMetricsFlags
	cmd := &cobra.Command{
		Use:   "measure [--axis <name>] [--repo-dir <path>] [--db <path>] [--json]",
		Short: "Measure one round on origin/<default branch> and store it as a manual round",
		Long: "Measure the design axes on origin/<default branch> of the repo in --repo-dir, store the\n" +
			"round under cli-<repo-slug>-<time> (a manual round: it never counts for a scheduled\n" +
			"comparison and writes no month records) and print per axis the headline and the detail\n" +
			"lines. It opens no decision issue. With --json it prints one line of JSON instead: per axis\n" +
			"axis, status, reason, head (null without a headline) and detail.\n\n" +
			"Exit: 0 measured, also when an axis could not measure (`niet gemeten: <reason>`) |\n" +
			"1 a git error | 2 a config, database or usage error.",
		Example: "  lighthouse design-metrics measure --axis hotspots --repo-dir ~/src/myrepo",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runDesignMetrics(cmd, env, f, measureDesignMetrics)
		},
	}
	f.bind(cmd)
	return cmd
}

func newDesignMetricsReportCommand(env designMetricsEnv) *cobra.Command {
	var f designMetricsFlags
	cmd := &cobra.Command{
		Use:   "report [--axis <name>] [--repo-dir <path>] [--db <path>] [--json]",
		Short: "Show per axis the headline, the previous scheduled round and the difference",
		Long: "Read the stored rounds of the repo in --repo-dir from the database. Change amplification\n" +
			"is a table per month, with `geen PR's` where a month had none. A manual round newer than\n" +
			"the last scheduled one has a line of its own. The detail lines are not stored: `measure`\n" +
			"prints them. With --json it prints one line of JSON instead: latest (the newest scheduled\n" +
			"round), axes (head, previous, diff with diff_unit percent or absolute, and the values of\n" +
			"the axis) and manual, with the same values as the text.\n\n" +
			"Exit: 0 | 2 a config, database or usage error.",
		Example: "  lighthouse design-metrics report --axis change_amp",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runDesignMetrics(cmd, env, f, reportDesignMetrics)
		},
	}
	f.bind(cmd)
	return cmd
}

// designMetricsRun is what a subcommand works on once the repo, config and database are loaded.
type designMetricsRun struct {
	ctx      context.Context
	env      designMetricsEnv
	repo     repoconfig.Repo
	cfg      designmetrics.Config
	dirs     []string
	axes     []designmetrics.Axis
	st       *store.Store
	axisName string
	asJSON   bool
	out      io.Writer
}

// runDesignMetrics loads the repo, config and database and runs do. A config or database error is
// exit 2; an error of do is exit 1.
func runDesignMetrics(cmd *cobra.Command, env designMetricsEnv, f designMetricsFlags, do func(designMetricsRun) error) error {
	r, closeDB, err := loadDesignMetrics(cmd, env, f)
	if err != nil {
		return &exitError{code: 2, err: err}
	}
	defer closeDB()
	err = do(r)
	var ee *exitError
	switch {
	case err == nil, errors.As(err, &ee):
		return err
	}
	return &exitError{code: 1, err: err}
}

func loadDesignMetrics(cmd *cobra.Command, env designMetricsEnv, f designMetricsFlags) (designMetricsRun, func(), error) {
	r := designMetricsRun{ctx: cmd.Context(), env: env, out: cmd.OutOrStdout(), axisName: f.axis, asJSON: f.asJSON}
	var err error
	if r.repo, err = repoconfig.Load(f.repoDir); err != nil {
		return r, nil, err
	}
	if r.cfg, err = designmetrics.LoadConfig(f.repoDir); err != nil {
		return r, nil, err
	}
	if r.axes, err = selectAxes(env.axes(), f.axis); err != nil {
		return r, nil, err
	}
	c, err := lhconfig.Load(filepath.Join(f.repoDir, "lighthouse.toml"))
	if err != nil {
		return r, nil, err
	}
	if r.dirs, err = designmetrics.SearchDirs(c); err != nil {
		return r, nil, err
	}
	dbPath := f.db
	if dbPath == "" {
		if dbPath, err = store.DefaultPath(); err != nil {
			return r, nil, err
		}
	}
	if r.st, err = store.OpenShared(r.ctx, dbPath); err != nil {
		return r, nil, err
	}
	return r, func() { _ = r.st.Close() }, nil
}

// selectAxes keeps the axis named name, or all axes when name is "".
func selectAxes(all []designmetrics.Axis, name string) ([]designmetrics.Axis, error) {
	if name == "" {
		return all, nil
	}
	for _, a := range all {
		if a.Name() == name {
			return []designmetrics.Axis{a}, nil
		}
	}
	return nil, fmt.Errorf("--axis: unknown axis %q", name)
}

func measureDesignMetrics(r designMetricsRun) error {
	g := designmetrics.NewGit(r.env.Run, r.repo.Dir)
	tree, err := designmetrics.ResolveTree(r.ctx, g, r.repo.DefaultBranch)
	if err != nil {
		return err
	}
	now := r.env.Now()
	rr := designmetrics.RunRound(r.ctx, designmetrics.Options{Cfg: r.cfg, SearchDirs: r.dirs, Now: now, Tree: tree, Git: g}, r.axes)
	sub := designmetrics.ManualSubject(r.repo.Slug, now)
	if err := designmetrics.WriteRound(r.ctx, r.st.DB, r.repo.Slug, sub, now, rr, false); err != nil {
		return &exitError{code: 2, err: err}
	}
	if r.asJSON {
		return writeJSON(r.out, rr.Doc())
	}
	_, err = io.WriteString(r.out, designmetrics.FormatRound(rr))
	return err
}

func reportDesignMetrics(r designMetricsRun) error {
	h, err := designmetrics.ReadHistory(r.ctx, r.st.DB, r.repo.Slug, reportHistoryRounds)
	if err != nil {
		return &exitError{code: 2, err: err}
	}
	if r.asJSON {
		return writeJSON(r.out, designmetrics.ReportDocAxis(h, r.axisName))
	}
	_, err = io.WriteString(r.out, designmetrics.FormatReportAxis(h, nil, r.cfg, r.axisName))
	return err
}
