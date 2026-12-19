package cli

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// newLevelCommand is `lighthouse level`: what this repo installed, how often the components on
// `log` would have reported, and which components of the next level are not measured yet. It
// only reads, and it never judges whether the next level is within reach.
func newLevelCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "level",
		Short: "Show the setup level, the stand per component and what the log stands counted",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			if err := showLevel(out); err != nil {
				return err
			}
			if root, err := config.RepoRoot(); err == nil {
				for _, note := range pusherNotes(root, hostconfig.Path()) {
					_, _ = fmt.Fprintln(out, note)
				}
			}
			return nil
		},
	}
}

func showLevel(out io.Writer) error {
	root, err := config.RepoRoot()
	if err != nil {
		return err
	}
	rep, err := levelreport.Build(root, time.Time{})
	if err != nil {
		return err
	}
	if !rep.Installed {
		if rep.LevelSource == "toml" {
			_, _ = fmt.Fprintf(out, "level: %s (not installed yet; run lighthouse init --upgrade)\n", rep.Level)
		} else {
			_, _ = fmt.Fprintln(out, "level: strict (no level set)")
		}
		return nil
	}
	writeLevel(out, rep)
	return nil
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
func writeLevel(out io.Writer, rep levelreport.LevelReport) {
	day := dayOf(rep.Since)
	_, _ = fmt.Fprintf(out, "level: %s (since %s)\n", rep.Level, day)
	for _, c := range rep.Components {
		if c.Stand == levels.StandOff || c.Stand == levels.StandLog {
			_, _ = fmt.Fprintf(out, "%s  %s\n", c.Name, c.Stand)
		}
	}
	_, _ = fmt.Fprintf(out, "%d components on\n", rep.ComponentsOn)
	for _, c := range rep.Components {
		if c.Count != nil {
			_, _ = fmt.Fprintf(out, "%s  would have reported %d× since %s\n", c.Name, *c.Count, dayOf(rep.CountedSince))
		}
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
