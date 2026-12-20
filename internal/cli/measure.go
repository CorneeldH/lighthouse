package cli

import (
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/kpi"
)

// newMeasureStartIssueKPICommand is `lighthouse measure-start-issue-kpi [metric]`. The package
// kpi writes the table and the messages; the exit code is returned silently.
func newMeasureStartIssueKPICommand() *cobra.Command {
	return newMeasureCommand("measure-start-issue-kpi", "lighthouse-start-issue", kpi.StartIssueMetrics, kpi.RunStartIssue, kpi.BuildStartIssue)
}

// newMeasureFixPRKPICommand is `lighthouse measure-fix-pr-kpi [metric]`.
func newMeasureFixPRKPICommand() *cobra.Command {
	return newMeasureCommand("measure-fix-pr-kpi", "lighthouse-fix-pr", kpi.FixPRMetrics, kpi.RunFixPR, kpi.BuildFixPR)
}

func newMeasureCommand(name, skill string, metrics []string, run func(kpi.Options, io.Writer, io.Writer) int, build func(kpi.Options, io.Writer) (kpi.Table, int)) *cobra.Command {
	var dir, since string
	var asJSON bool
	cmd := &cobra.Command{
		Example: "  lighthouse " + name + "\n  lighthouse " + name + " " + metrics[0] + " --since 2026-12-01",
		Use:     name + " [" + strings.Join(metrics, "|") + "]",
		Short:   "Measure the " + skill + " skill from the Claude Code transcripts",
		Long: "Measure the " + skill + " skill from the Claude Code transcripts, as a JSON table or one row.\n\n" +
			"Exit: 0 measured | 2 wrong flag | 2 unknown metric, too many arguments, a missing transcript directory or a measuring error.",
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			errOut := cmd.ErrOrStderr()
			opts := kpi.Options{Dir: dir}
			if len(args) > 1 {
				return &exitError{code: kpi.RejectMetric(args[1], metrics, errOut), err: errSilent}
			}
			if len(args) == 1 {
				if args[0] == "" {
					return &exitError{code: kpi.RejectMetric("", metrics, errOut), err: errSilent}
				}
				opts.Metric = args[0]
			}
			if cmd.Flags().Changed("since") {
				opts.Since = &since
			}
			return runMeasure(asJSON, opts, cmd.OutOrStdout(), errOut, run, build)
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "transcript directory (default: this repo's Claude Code projects directory)")
	cmd.Flags().StringVar(&since, "since", "", "YYYY-MM-DD; only records from this day on")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the table as one line of JSON")
	return usageExit(cmd)
}

// runMeasure prints the table as text, or as one JSON line with asJSON. A non-zero exit code
// comes back as a silent exitError: the message is already on errOut.
func runMeasure(asJSON bool, opts kpi.Options, out, errOut io.Writer, run func(kpi.Options, io.Writer, io.Writer) int, build func(kpi.Options, io.Writer) (kpi.Table, int)) error {
	if !asJSON {
		if code := run(opts, out, errOut); code != 0 {
			return &exitError{code: code, err: errSilent}
		}
		return nil
	}
	table, code := build(opts, errOut)
	if code != 0 {
		return &exitError{code: code, err: errSilent}
	}
	return writeJSON(out, table)
}
