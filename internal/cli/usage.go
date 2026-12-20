package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/usage"
)

func newUsageCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "usage",
		Short: "Measure the Claude and Codex usage windows",
		Long: "Measure the Claude usage windows (session and week) and keep the cache and the\n" +
			"alarm file the shell guard reads, or print the Codex windows. refresh and tick\n" +
			"always exit 0; a failure is one line on stderr and the old cache stays. codex\n" +
			"exits 1 when Codex is not measurable. report prints what GET /api/usage returns,\n" +
			"writes nothing and exits 0.",
	}
	var force bool
	refresh := &cobra.Command{
		Example:     "  lighthouse usage refresh --force",
		Annotations: agentNotes(annJSON, "it prints one outcome line; the cache and the alarm file are the result", annExit, whyParentExit),
		Use:         "refresh",
		Short:       "Measure now, unless the cache is younger than the TTL",
		Long: "Run `claude -p /usage`, write the alarm file and the cache. Without --force a\n" +
			"cache younger than cache_ttl_seconds is kept and claude is not started.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			runMeter(cmd, func(m usage.Meter) (usage.Outcome, error) { return m.Refresh(force) })
			return nil
		},
	}
	refresh.Flags().BoolVar(&force, "force", false, "measure even when the cache is fresh")
	tick := &cobra.Command{
		Example:     "  lighthouse usage tick",
		Annotations: agentNotes(annJSON, "it prints one outcome line; the cache and the alarm file are the result", annExit, whyParentExit),
		Use:         "tick",
		Short:       "Prune an expired alarm; refresh only while claude runs",
		Args:        cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			runMeter(cmd, func(m usage.Meter) (usage.Outcome, error) { return m.Tick() })
			return nil
		},
	}
	codex := &cobra.Command{
		Example:     "  lighthouse usage codex",
		Annotations: agentNotes(annOutput, "json", annExit, whyParentExit),
		Use:         "codex",
		Short:       "Print the Codex usage windows as JSON",
		Args:        cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return printCodex(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), usage.ReadCodex)
		},
	}
	alarm := &cobra.Command{
		Annotations: agentNotes(annJSON, "it prints the alarm line the shell guard reads, or nothing"),
		Example:     "  # the shell guard of a gate hook: exit 0 and one line while an alarm is up\n  lighthouse usage alarm 2>/dev/null",
		Use:         "alarm",
		Short:       "Print the alarm line when a usage window is over its threshold",
		Long: "Print `<kind> <pct> <reset_local> <reset_at>` when the alarm file holds a valid,\n" +
			"unexpired alarm.\n\n" +
			"Exit: 0 alarm printed | 1 no valid alarm (no output) | 2 wrong usage.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return printAlarm(cmd.OutOrStdout(), cmd.ErrOrStderr(), time.Now())
		},
	}
	reportCmd := &cobra.Command{
		Example:     "  lighthouse usage report",
		Annotations: agentNotes(annOutput, "json", annExit, whyParentExit),
		Use:         "report",
		Short:       "Print the Claude and Codex usage report as JSON",
		Args:        cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return printReport(cmd.Context(), cmd.OutOrStdout(), usage.DefaultReporter().Report)
		},
	}
	cmd.AddCommand(refresh, tick, codex, alarm, reportCmd)
	return usageExit(cmd)
}

// runMeter builds the meter from the environment and host.toml and reports op's outcome.
// A broken host.toml is reported but not fatal: the meter runs on the defaults.
func runMeter(cmd *cobra.Command, op func(usage.Meter) (usage.Outcome, error)) {
	out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
	paths, err := usage.DefaultPaths()
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "usage: %s: %v\n", usage.Failed, err)
		return
	}
	cfg, err := usage.LoadConfig(hostconfig.Path())
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "usage: config: %v\n", err)
	}
	m := usage.NewMeter(paths, cfg)
	report(out, errOut, func() (usage.Outcome, error) { return op(m) })
}

// report runs measure and prints one line: the outcome on out, a failure on errOut.
// A panic counts as a failure, so the command still exits 0.
func report(out, errOut io.Writer, measure func() (usage.Outcome, error)) {
	outcome, err := func() (outcome usage.Outcome, err error) {
		defer func() {
			if r := recover(); r != nil {
				outcome, err = usage.Failed, fmt.Errorf("%v", r)
			}
		}()
		return measure()
	}()
	if err != nil || outcome == usage.Failed {
		_, _ = fmt.Fprintf(errOut, "usage: %s: %v\n", outcome, err)
		return
	}
	_, _ = fmt.Fprintf(out, "usage: %s\n", outcome)
}

// printCodex prints the state read by read as indented JSON on out. When Codex is
// not measurable it prints one line on errOut and returns errSilent (exit 1).
func printCodex(ctx context.Context, out, errOut io.Writer, read func(context.Context) (usage.CodexState, error)) error {
	state, err := read(ctx)
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "not measurable: %v\n", err)
		return errSilent
	}
	data, err := marshalNoEscape(state, "  ")
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "not measurable: %v\n", err)
		return errSilent
	}
	_, err = out.Write(data)
	return err
}

// printReport prints the report as indented JSON on out, the body of GET /api/usage.
// A source that is not measurable is a state in the report, not an error: it returns
// only a marshal or write error, never errSilent.
func printReport(ctx context.Context, out io.Writer, report func(context.Context) usage.Report) error {
	data, err := marshalNoEscape(report(ctx), "  ")
	if err != nil {
		return err
	}
	_, err = out.Write(data)
	return err
}

// printAlarm prints the valid alarm on out, with reset_local joined by "_": that
// of the default alarm file, and in a controller run else that of its copy.
// Without a valid alarm it prints nothing and returns errSilent (exit 1); when no
// path can be made it prints one line on errOut first.
func printAlarm(out, errOut io.Writer, now time.Time) error {
	paths, err := usage.DefaultPaths()
	if err != nil {
		_, _ = fmt.Fprintf(errOut, "usage: %v\n", err)
		return errSilent
	}
	a, ok := paths.CurrentAlarm(now, park.ControllerRun(os.Getenv))
	if !ok {
		return errSilent
	}
	_, err = fmt.Fprintf(out, "%s %d %s %s\n", a.Kind, a.Pct, strings.ReplaceAll(a.ResetLocal, " ", "_"), a.ResetAt)
	return err
}
