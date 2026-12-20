package cli

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// newLevelCommand is `lighthouse level`: what this repo installed, how often the components on
// `log` would have reported, and which components of the next level are not measured yet. It
// only reads, and it never judges whether the next level is within reach.
func newLevelCommand() *cobra.Command {
	var asJSON bool
	var since string
	cmd := &cobra.Command{
		Use:   "level",
		Short: "Show the setup level, the stand per component and what the log stands counted",
		Long: "Show the setup level, the stand per component and what the log stands counted.\n\n" +
			"Exit: 0 printed | 1 any error: a bad --since, no git repository, or an unreadable config or log |\n" +
			"2 wrong usage (cobra).",
		Example: "  lighthouse level --since 2026-12-01 --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			from, err := levellog.ParseMoment(since, false)
			if err != nil {
				return err
			}
			root, err := config.RepoRoot()
			if err != nil {
				return err
			}
			rep, err := levelreport.Build(root, from)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return writeJSON(out, rep)
			}
			lc, err := hubLevelCounts(cmd.Context(), root, rep)
			if err != nil {
				return err
			}
			writeLevelText(out, rep, lc)
			for _, note := range pusherNotes(root, hostconfig.Path()) {
				_, _ = fmt.Fprintln(out, note)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the report as one JSON document")
	cmd.Flags().StringVar(&since, "since", "", "count the log stands from this moment (RFC3339 or YYYY-MM-DD)")
	cmd.AddCommand(newLevelLogCommand())
	return usageExit(cmd)
}

// newLevelLogCommand is `lighthouse level log`: the logbook lines of the log stands, filtered.
func newLevelLogCommand() *cobra.Command {
	var f levellog.Filter
	var since, until string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "log",
		Short: "Show what the components on stand log reported",
		Long: "Show what the components on stand log reported, newest last.\n\n" +
			"Exit: 0 printed | 1 any error: a negative --limit, a bad --since or --until, no git\n" +
			"repository, or an unreadable log | 2 wrong usage (cobra).",
		Example: "  lighthouse level log --component main-commit-gate --since 2026-12-01 --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if f.Limit < 0 {
				return fmt.Errorf("--limit %d is negative: use 0 for all lines", f.Limit)
			}
			if err := parsePeriod(&f, since, until); err != nil {
				return err
			}
			root, err := config.RepoRoot()
			if err != nil {
				return err
			}
			entries, total, err := levellog.Entries(root, f)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if asJSON {
				return writeJSON(out, struct {
					Entries []levellog.Entry `json:"entries"`
					Total   int              `json:"total"`
				}{entries, total})
			}
			writeEntries(out, entries)
			return nil
		},
	}
	cmd.Flags().StringVar(&f.Component, "component", "", "only this component")
	cmd.Flags().StringVar(&since, "since", "", "from this moment (RFC3339 or YYYY-MM-DD)")
	cmd.Flags().StringVar(&until, "until", "", "until this moment (RFC3339, or YYYY-MM-DD including that day)")
	cmd.Flags().IntVar(&f.Limit, "limit", 0, "only the newest N lines (0 is all)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the lines as one JSON document")
	return cmd
}

// parsePeriod fills the period of f from the --since and --until values and rejects a period that
// ends before it starts.
func parsePeriod(f *levellog.Filter, since, until string) error {
	var err error
	if f.Since, err = levellog.ParseMoment(since, false); err != nil {
		return err
	}
	if f.Until, err = levellog.ParseMoment(until, true); err != nil {
		return err
	}
	if !f.Until.IsZero() && f.Since.After(f.Until) {
		return fmt.Errorf("--since %s is after --until %s", since, until)
	}
	return nil
}

func writeEntries(out io.Writer, entries []levellog.Entry) {
	if len(entries) == 0 {
		_, _ = fmt.Fprintln(out, "no entries")
		return
	}
	for _, e := range entries {
		_, _ = fmt.Fprintf(out, "%s  %s  %s\n", e.At.Format(time.RFC3339), e.Component, e.Line)
	}
}

// writeLevelText renders the report as text.
func writeLevelText(out io.Writer, rep levelreport.LevelReport, lc levelCounts) {
	if rep.Installed {
		writeLevel(out, rep, lc)
	} else if rep.LevelSource == "toml" {
		_, _ = fmt.Fprintf(out, "level: %s (not installed yet; run lighthouse init --upgrade)\n", rep.Level)
	} else {
		_, _ = fmt.Fprintln(out, "level: strict (no level set)")
	}
}

// pusherNotes is zero or one line about [dispatch.workflow_push] of the host.toml at hostToml:
// it has no reviewers or no intent table, so the pusher pushes fewer pre-merge workflow changes
// itself than it could; the line says what the missing part means. It speaks
// only when this repo is in [dispatch] repos, matched by [forge] repo (the slug) and not by path,
// so a worktree counts as its repo. No host.toml, an unlisted repo or a complete config gives
// nothing; a host.toml that does not parse gives one line saying so. A note, never an error.
func pusherNotes(root, hostToml string) []string {
	if hostToml == "" {
		return nil
	}
	if _, err := os.Stat(hostToml); err != nil {
		return nil
	}
	cfg, err := hostconfig.LoadDispatch(hostToml)
	if err != nil {
		return []string{fmt.Sprintf("workflow pusher: cannot check host.toml: %v", err)}
	}
	wp := cfg.WorkflowPush
	if wp == nil || (len(wp.Reviewers) > 0 && wp.Intent != nil) {
		return nil
	}
	here, err := repoconfig.Load(root)
	if err != nil {
		return nil
	}
	listed := false
	for _, l := range repoconfig.LoadAll(cfg.Repos) {
		if l.Err == nil && l.Repo.Slug == here.Slug {
			listed = true
		}
	}
	if !listed {
		return nil
	}
	var clause string
	switch {
	case len(wp.Reviewers) == 0 && wp.Intent == nil:
		clause = "sets no reviewers ([[dispatch.workflow_push.reviewers]]) and no intent ([dispatch.workflow_push.intent]), " +
			"so the pusher never pushes a pre-merge workflow change itself: each one becomes a question"
	case len(wp.Reviewers) == 0:
		clause = "sets no reviewers ([[dispatch.workflow_push.reviewers]]), so the pusher pushes a pre-merge " +
			"workflow change itself only when the intent check approves it"
	default:
		clause = "sets no intent ([dispatch.workflow_push.intent]), so every pre-merge workflow change goes to " +
			"the security review, which pushes only on an approve with review = \"enforce\""
	}
	return []string{"workflow pusher: " + hostToml + " " + clause + " (see docs/tick.md)"}
}

// writeLevel renders an installed report: the off and log rows, the count of the components that
// are on, what the log components would have reported, what is not measured and the core gate
// warnings.
func writeLevel(out io.Writer, rep levelreport.LevelReport, lc levelCounts) {
	day := dayOf(rep.Since)
	_, _ = fmt.Fprintf(out, "level: %s (since %s)\n", rep.Level, day)
	for _, c := range rep.Components {
		if c.Stand == levels.StandOff || c.Stand == levels.StandLog {
			_, _ = fmt.Fprintf(out, "%s  %s\n", c.Name, c.Stand)
		}
	}
	_, _ = fmt.Fprintf(out, "%d components on\n", rep.ComponentsOn)
	writeCounts(out, rep, lc)
	for _, note := range lc.notes {
		_, _ = fmt.Fprintln(out, note)
	}
	if len(rep.Unmeasured) > 0 {
		_, _ = fmt.Fprintln(out, "not measured at this level")
		for _, name := range rep.Unmeasured {
			_, _ = fmt.Fprintf(out, "  %s\n", name)
		}
	}
	for _, w := range rep.CoreGateWarnings {
		_, _ = fmt.Fprintln(out, w)
	}
}

// dayOf is the UTC day of an RFC3339 moment the report produced.
func dayOf(rfc3339 string) string {
	t, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return rfc3339
	}
	return t.UTC().Format("2006-01-02")
}

// writeCounts writes what each log component would have reported, with the line per machine on a hub.
func writeCounts(out io.Writer, rep levelreport.LevelReport, lc levelCounts) {
	for _, c := range rep.Components {
		if c.Count == nil {
			continue
		}
		_, _ = fmt.Fprintf(out, "%s  would have reported %d× since %s\n", c.Name, lc.total(c.Name, *c.Count), dayOf(rep.CountedSince))
		if line := lc.machines(c.Name); line != "" {
			_, _ = fmt.Fprintln(out, line)
		}
	}
}
