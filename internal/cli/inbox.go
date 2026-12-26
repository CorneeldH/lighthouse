package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/inbox"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

func newInboxCommand(env overviewEnv) *cobra.Command {
	return newOverviewCommand(env, "inbox", "List what waits on you: needs action, needs session and milestones without open issues",
		"The same three groups as GET /api/inbox, read from the forge without a running serve. A failed\n"+
			"read of the overview or of the planning fails the command: it never prints an empty stack\n"+
			"for half of the data.",
		func(ctx context.Context, repos []overview.RepoSource, out io.Writer, asJSON bool) error {
			body, err := loadInbox(ctx, repos)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(out, body)
			}
			return writeInbox(out, body)
		})
}

// inboxLabels maps every repo slug to its blocking label names; a repo missing here would put
// its returned issues in no stack.
func inboxLabels(repos []overview.RepoSource) map[string]repoconfig.Labels {
	labels := make(map[string]repoconfig.Labels, len(repos))
	for _, r := range repos {
		labels[r.Slug] = r.Labels
	}
	return labels
}

// loadInbox builds the stacks fresh from the forge: it reads the overview once and builds the
// planning on that same overview.
func loadInbox(ctx context.Context, repos []overview.RepoSource) (inbox.InboxBody, error) {
	srcs, _ := prioritySources(repos)
	return inbox.Load(ctx, inboxLabels(repos),
		func(ctx context.Context) (overview.Overview, error) { return overview.BuildAll(ctx, repos) },
		func(ctx context.Context, ov overview.Overview) ([]priorities.Repo, error) {
			return priorities.Build(ctx, srcs, ov)
		})
}

// serveInbox is the inbox source of serve, built from its two caches: read is the cached
// overview, prioRead the cached planning. No forge is read beyond those caches.
func serveInbox(repos []overview.RepoSource, read func(context.Context) (overview.Overview, error),
	prioRead func(context.Context) ([]priorities.Repo, error)) func(context.Context) (inbox.InboxBody, error) {
	labels := inboxLabels(repos)
	return func(ctx context.Context) (inbox.InboxBody, error) {
		return inbox.Load(ctx, labels, read,
			// The planning cache built itself on its own read of the overview, so the overview
			// that Load passes is not needed here; the CLI adapter in loadInbox does use it.
			func(ctx context.Context, _ overview.Overview) ([]priorities.Repo, error) { return prioRead(ctx) })
	}
}

// writeInbox prints each group under a heading with its count, one line per issue, and
// "no items" for an empty stack; under Needs session one line with the repos whose
// needs_session issues fall outside their milestone focus, when there are any.
func writeInbox(out io.Writer, body inbox.InboxBody) error {
	if err := writeStack(out, "Needs action", body.NeedsAction); err != nil {
		return err
	}
	if err := writeStack(out, "Needs session", body.NeedsSession); err != nil {
		return err
	}
	if err := writeHidden(out, body.NeedsSessionHidden); err != nil {
		return err
	}
	return writeMilestones(out, body.EmptyMilestones)
}

// writeHidden prints one line with the repos whose needs_session issues the milestone focus
// left out; nothing when there are none.
func writeHidden(out io.Writer, hidden []inbox.HiddenCount) error {
	if len(hidden) == 0 {
		return nil
	}
	parts := make([]string, 0, len(hidden))
	for _, h := range hidden {
		parts = append(parts, fmt.Sprintf("%s (%d)", h.Repo, h.Count))
	}
	_, err := fmt.Fprintln(out, "not shown, outside the milestone focus: "+strings.Join(parts, ", "))
	return err
}

// writeMilestones prints the open milestones without an open issue: one line each, then its
// Definition of Done points.
func writeMilestones(out io.Writer, items []inbox.InboxMilestone) error {
	if _, err := fmt.Fprintf(out, "Milestones without open issues (%d)\n", len(items)); err != nil {
		return err
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(out, "no items")
		return err
	}
	for _, m := range items {
		if _, err := fmt.Fprintf(out, "%s milestone #%d %s %s\n", m.Repo, m.Number, m.Title, m.URL); err != nil {
			return err
		}
		for _, p := range m.DoD {
			if _, err := fmt.Fprintf(out, "  - %s\n", p); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeStack(out io.Writer, heading string, items []inbox.InboxItem) error {
	if _, err := fmt.Fprintf(out, "%s (%d)\n", heading, len(items)); err != nil {
		return err
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(out, "no items")
		return err
	}
	for _, it := range items {
		if _, err := fmt.Fprintln(out, inboxLine(it)); err != nil {
			return err
		}
	}
	return nil
}

// inboxLine is "repo#nr title", plus the open question and the reason of a return when set.
func inboxLine(it inbox.InboxItem) string {
	line := fmt.Sprintf("%s#%d %s", it.Repo, it.Number, it.Title)
	if it.Question != "" {
		line += " ? " + it.Question
	}
	if it.Returned != "" {
		line += " returned: " + it.Returned
	}
	return line
}
