package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/contradiction"
	"github.com/CorneeldH/lighthouse/internal/inbox"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

func newInboxCommand(env overviewEnv) *cobra.Command {
	return newOverviewCommand(env, "inbox", "List what waits on you: needs action, needs session and milestones without open issues",
		"The same groups as GET /api/inbox (needs action, needs session, milestones without open issues and\n"+
			"the stack \"Klopt niet\": issues that contradict themselves, with the rules that could not be\n"+
			"measured), read from the forge without a running serve. A failed read of the overview, of the\n"+
			"planning or of the contradictions, or a runs database at the default path that cannot be read,\n"+
			"fails the command: it never prints an empty stack for half of the data.",
		func(ctx context.Context, served serveForge, out io.Writer, asJSON bool) error {
			body, err := loadInbox(ctx, served)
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
// planning on that same overview. Its sources are those of readSources.
func loadInbox(ctx context.Context, served serveForge) (inbox.InboxBody, error) {
	repos := served.sources
	srcs, _ := prioritySources(repos)
	at := time.Now().UTC()
	body, err := inbox.Load(ctx, inboxLabels(repos),
		func(ctx context.Context) (overview.Overview, error) { return overview.BuildAll(ctx, repos) },
		func(ctx context.Context, ov overview.Overview) ([]priorities.Repo, error) {
			return priorities.Build(ctx, srcs, ov)
		})
	if err != nil {
		return inbox.InboxBody{}, err
	}
	body.Sources = readSources(at, served)
	return withContradictions(ctx, served, body)
}

// withContradictions adds the stack "Klopt niet", read fresh like the rest. The open runs come
// from the runs database of the default path; without one those rules are unchecked.
func withContradictions(ctx context.Context, served serveForge, body inbox.InboxBody) (inbox.InboxBody, error) {
	db, closeDB, err := openRunsDB(ctx, "")
	if err != nil {
		return inbox.InboxBody{}, err
	}
	defer closeDB()
	res, err := contradiction.Load(ctx, contradictionSources(served, db))
	if err != nil {
		return inbox.InboxBody{}, fmt.Errorf("inbox: %s: %w", contradictionsName, err)
	}
	body.Contradictions, body.ContradictionsUnchecked = res.Findings, res.Unchecked
	return body, nil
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
	if err := writeMilestones(out, body.EmptyMilestones); err != nil {
		return err
	}
	return writeContradictionsStack(out, body.Contradictions, body.ContradictionsUnchecked)
}

// writeContradictionsStack prints the stack "Klopt niet" (a heading, per finding "#nr  rule  reason"
// and under it "herstel: fix"; no heading without findings), then every unchecked rule as "niet
// gecontroleerd: ...", also without findings. Several repos get their slug in front.
func writeContradictionsStack(out io.Writer, findings []contradiction.Finding, unchecked []contradiction.Unchecked) error {
	if len(findings) > 0 {
		if _, err := fmt.Fprintf(out, "Klopt niet (%d)\n", len(findings)); err != nil {
			return err
		}
	}
	return writeContradictions(out, contradiction.Result{Findings: findings, Unchecked: unchecked}, false)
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
