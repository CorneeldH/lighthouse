package cli

import (
	"context"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	telreport "github.com/CorneeldH/lighthouse/internal/telemetry/report"
)

// newTelemetryCompareCommand is `lighthouse telemetry compare`: whether the transcript parser can
// replace agentsview as the source of Claude Code sessions (#1086).
func newTelemetryCompareCommand(env telemetryReadEnv) *cobra.Command {
	var db, repo string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "compare",
		Short: "Compare the transcript parser with agentsview for a repo",
		Example: "  lighthouse telemetry compare --repo owner/name\n" +
			"  lighthouse telemetry compare --repo owner/name --json",
		Long: "Compare what the transcript parser and agentsview read from the Claude Code sessions of a repo.\n\n" +
			"Prints a table of the open differences and of the resolved ones that still block (field, parser,\n" +
			"agentsview, explanation, the day it was resolved) and whether the parser\n" +
			"is ready to replace agentsview: no unexplained difference, open or resolved within 14 days, and\n" +
			"the comparison covers at least 14 days. With --json the whole report, as one JSON object.\n" +
			"The database is read live and never written.\n\n" +
			"Exit: 0 printed | 1 a database error, also a missing database | 2 wrong usage, also a missing --repo.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageErr(fmt.Errorf("%s: takes no arguments, got %d", cmd.CommandPath(), len(args)))
			}
			if repo == "" {
				return usageErr(fmt.Errorf("%s: --repo is required (owner/name)", cmd.CommandPath()))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withTelemetrySource(cmd, env, db, func(ctx context.Context, src telreport.Source) error {
				rep, err := telreport.CompareView(ctx, src, repo, env.Now())
				if err != nil {
					return err
				}
				if asJSON {
					return printJSON(cmd.OutOrStdout(), rep)
				}
				return printCompareTable(cmd.OutOrStdout(), rep, env.Now())
			})
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&db, "db", "", "the database; default the lighthouse.db of the state directory")
	cmd.Flags().StringVar(&repo, "repo", "", "the repo to compare (owner/name)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the whole report as JSON")
	return cmd
}

// printCompareTable lists every difference that keeps the parser from replacing agentsview or is
// still open; RESOLVED is the day a blocking difference went away, empty while it is open.
func printCompareTable(w io.Writer, rep telreport.CompareReport, now time.Time) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "SESSION\tFIELD\tPARSER\tAGENTSVIEW\tEXPLANATION\tRESOLVED")
	for _, d := range rep.Diffs {
		if d.ResolvedAt != nil && !telreport.Blocks(d, now) {
			continue
		}
		resolved := ""
		if d.ResolvedAt != nil {
			resolved = d.ResolvedAt.Format(time.DateOnly)
		}
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", d.SessionKey, d.Field, d.Parser, d.Agentsview, d.Explanation, resolved)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	verdict := "not ready"
	if rep.ReadyToSwitch {
		verdict = "ready"
	}
	_, err := fmt.Fprintf(w, "\n%d sessions compared over %d days, %d open, %d unexplained: %s to replace agentsview\n",
		rep.Sessions, rep.DaysCovered, rep.Open, rep.Unexplained, verdict)
	return err
}
