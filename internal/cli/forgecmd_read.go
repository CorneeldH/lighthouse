package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// read is one read command: it opens the forge, runs get and prints the result, filtered
// by --field. The result is rendered first and filtered after, so --field sees the JSON shape.
func (e *forgeEnv) read(cmd *cobra.Command, field string, get func(f forge.Forge) (any, error)) error {
	f, err := e.open(cmd.Context())
	if err != nil {
		return e.fail(cmd, err)
	}
	v, err := get(f)
	if err != nil {
		return e.fail(cmd, err)
	}
	text, err := forgeResult{value: v, field: field}.render()
	if err != nil {
		return e.fail(cmd, err)
	}
	_, err = fmt.Fprint(e.stdout(cmd), text)
	return err
}

func addFieldFlag(cmd *cobra.Command, field *string) {
	cmd.Flags().StringVar(field, "field", "", "print one field (dotted path) instead of the JSON")
}

// forgeNumber parses a number argument; a bad one is exit 2.
func forgeNumber(cmd *cobra.Command, s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, forgeUsage(cmd, fmt.Sprintf("invalid number %q", s))
	}
	return n, nil
}

func newForgeIssueCommand(env *forgeEnv) *cobra.Command {
	cmd := forgeGroup("issue", "Read and write issues")
	cmd.AddCommand(newForgeIssueViewCommand(env), newForgeIssueListCommand(env),
		newForgeIssueSearchCommand(env), newForgeIssueBlockersCommand(env), newForgeIssueBlockingCommand(env),
		newForgeIssueChangesCommand(env))
	cmd.AddCommand(newForgeIssueWriteCommands(env)...)
	return cmd
}

func newForgeIssueViewCommand(env *forgeEnv) *cobra.Command {
	var field string
	var comments bool
	cmd := &cobra.Command{
		Example:     "  lighthouse forge issue view 123 --comments",
		Annotations: agentNotes(annOutput, "json", annExit, todoExit),
		Use:         "view <number> [--comments] [--field PATH]", Short: "Show an issue as JSON", Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := forgeNumber(cmd, args[0])
			if err != nil {
				return err
			}
			return env.read(cmd, field, func(f forge.Forge) (any, error) {
				issue, err := f.Issue(cmd.Context(), n)
				if err != nil {
					return nil, err
				}
				out := renderIssue(issue)
				if comments {
					cs, err := f.Comments(cmd.Context(), n)
					if err != nil {
						return nil, err
					}
					out["comments"] = renderComments(cs)
				}
				return out, nil
			})
		},
	}
	cmd.Flags().BoolVar(&comments, "comments", false, "add the comments")
	addFieldFlag(cmd, &field)
	return cmd
}

func newForgeIssueListCommand(env *forgeEnv) *cobra.Command {
	var field string
	var filter forge.IssueFilter
	cmd := &cobra.Command{
		Example:     "  lighthouse forge issue list --state all --label bug",
		Annotations: agentNotes(annOutput, "json", annExit, todoExit),
		Use:         "list [--state S] [--label L] [--milestone TITLE] [--field PATH]", Short: "List issues as JSON", Args: forgeArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			switch filter.State {
			case "", "open", "closed", "all":
			default:
				return forgeUsage(cmd, fmt.Sprintf("--state %q is not open, closed or all", filter.State))
			}
			return env.read(cmd, field, func(f forge.Forge) (any, error) {
				issues, err := f.ListIssues(cmd.Context(), filter)
				if err != nil {
					return nil, err
				}
				out := make([]any, len(issues))
				for i, is := range issues {
					out[i] = renderIssue(is)
				}
				return out, nil
			})
		},
	}
	cmd.Flags().StringVar(&filter.State, "state", "", "open (default), closed or all")
	cmd.Flags().StringVar(&filter.Label, "label", "", "only issues with this label")
	cmd.Flags().StringVar(&filter.Milestone, "milestone", "", "only issues in the milestone with this title")
	addFieldFlag(cmd, &field)
	return cmd
}

func newForgeIssueSearchCommand(env *forgeEnv) *cobra.Command {
	var field string
	cmd := &cobra.Command{
		Example:     "  lighthouse forge issue search \"flaky test\"",
		Annotations: agentNotes(annOutput, "json", annExit, todoExit),
		Use:         "search <text> [--field PATH]", Short: "Search issues as JSON", Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return env.read(cmd, field, func(f forge.Forge) (any, error) {
				issues, err := f.SearchIssues(cmd.Context(), args[0])
				if err != nil {
					return nil, err
				}
				out := make([]any, len(issues))
				for i, is := range issues {
					out[i] = renderIssue(is)
				}
				return out, nil
			})
		},
	}
	addFieldFlag(cmd, &field)
	return cmd
}

func newForgeIssueBlockersCommand(env *forgeEnv) *cobra.Command {
	return newForgeBlockerListCommand(env, "blockers", "List the issues that block an issue", forge.Forge.BlockedBy)
}

func newForgeIssueBlockingCommand(env *forgeEnv) *cobra.Command {
	return newForgeBlockerListCommand(env, "blocking", "List the issues an issue blocks", forge.Forge.Blocking)
}

// newForgeBlockerListCommand is `<name> <number>`: the list that get returns, as blockers.
func newForgeBlockerListCommand(env *forgeEnv, name, short string, get func(forge.Forge, context.Context, int) ([]forge.Blocker, error)) *cobra.Command {
	var field string
	cmd := &cobra.Command{
		Example:     "  lighthouse forge issue " + name + " 123",
		Annotations: agentNotes(annOutput, "json", annExit, todoExit),
		Use:         name + " <number> [--field PATH]", Short: short, Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := forgeNumber(cmd, args[0])
			if err != nil {
				return err
			}
			return env.read(cmd, field, func(f forge.Forge) (any, error) {
				bs, err := get(f, cmd.Context(), n)
				if err != nil {
					return nil, err
				}
				return renderList(bs, renderBlocker), nil
			})
		},
	}
	addFieldFlag(cmd, &field)
	return cmd
}

// newForgeIssueChangesCommand is `issue changes <number>`: the pull requests around an issue
// and the one that closed it, null when none did.
func newForgeIssueChangesCommand(env *forgeEnv) *cobra.Command {
	var field string
	cmd := &cobra.Command{
		Example:     "  lighthouse forge issue changes 123",
		Annotations: agentNotes(annOutput, "json", annExit, todoExit),
		Use:         "changes <number> [--field PATH]", Short: "List the pull requests that close or mention an issue", Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := forgeNumber(cmd, args[0])
			if err != nil {
				return err
			}
			return env.read(cmd, field, func(f forge.Forge) (any, error) {
				issue, err := f.Issue(cmd.Context(), n)
				if err != nil {
					return nil, err
				}
				changes, err := f.IssueChanges(cmd.Context(), n)
				if err != nil {
					return nil, err
				}
				closer, err := f.Closer(cmd.Context(), n)
				if err != nil {
					return nil, err
				}
				var closerOut any
				if closer != 0 {
					closerOut = closer
				}
				return map[string]any{"state": issue.State, "closer": closerOut, "changes": renderList(changes, renderIssueChange)}, nil
			})
		},
	}
	addFieldFlag(cmd, &field)
	return cmd
}

func newForgePRCommand(env *forgeEnv) *cobra.Command {
	cmd := forgeGroup("pr", "Read and write pull requests (merge requests)")
	var field string
	var comments bool
	view := &cobra.Command{
		Example:     "  lighthouse forge pr view 45 --comments",
		Annotations: agentNotes(annOutput, "json", annExit, todoExit),
		Use:         "view <number> [--comments] [--field PATH]", Short: "Show a pull request as JSON", Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := forgeNumber(cmd, args[0])
			if err != nil {
				return err
			}
			return env.read(cmd, field, func(f forge.Forge) (any, error) {
				c, err := f.Change(cmd.Context(), n)
				if err != nil {
					return nil, err
				}
				out := renderChange(c)
				if comments {
					cs, err := f.ChangeComments(cmd.Context(), n)
					if err != nil {
						return nil, err
					}
					out["comments"] = renderComments(cs)
				}
				return out, nil
			})
		},
	}
	view.Flags().BoolVar(&comments, "comments", false, "add the comments")
	addFieldFlag(view, &field)
	cmd.AddCommand(view, newForgePRListCommand(env), newForgePRChecksCommand(env))
	cmd.AddCommand(newForgePRWriteCommands(env)...)
	return cmd
}

func newForgePRListCommand(env *forgeEnv) *cobra.Command {
	var field, state string
	cmd := &cobra.Command{
		Example:     "  lighthouse forge pr list --state merged",
		Annotations: agentNotes(annOutput, "json", annExit, todoExit),
		Use:         "list [--state open|merged|closed|all] [--field PATH]", Short: "List pull requests as JSON", Args: forgeArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			switch state {
			case "", "open", "merged", "closed", "all":
			default:
				return forgeUsage(cmd, fmt.Sprintf("--state %q is not open, merged, closed or all", state))
			}
			return env.read(cmd, field, func(f forge.Forge) (any, error) {
				cs, err := f.ListChanges(cmd.Context(), state)
				if err != nil {
					return nil, err
				}
				return renderList(cs, renderChange), nil
			})
		},
	}
	cmd.Flags().StringVar(&state, "state", "", "open (default), merged, closed (not merged) or all")
	addFieldFlag(cmd, &field)
	return cmd
}

func newForgeMilestoneCommand(env *forgeEnv) *cobra.Command {
	cmd := forgeGroup("milestone", "Read and write milestones")
	var listField, listState, viewField string
	list := &cobra.Command{
		Example:     "  lighthouse forge milestone list --state all",
		Annotations: agentNotes(annOutput, "json", annExit, todoExit),
		Use:         "list [--state S] [--field PATH]", Short: "List milestones as JSON", Args: forgeArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			switch listState {
			case "", "open", "closed", "all":
			default:
				return forgeUsage(cmd, fmt.Sprintf("--state %q is not open, closed or all", listState))
			}
			return env.read(cmd, listField, func(f forge.Forge) (any, error) {
				ms, err := f.Milestones(cmd.Context(), listState)
				if err != nil {
					return nil, err
				}
				out := make([]any, len(ms))
				for i, m := range ms {
					out[i] = renderMilestone(m)
				}
				return out, nil
			})
		},
	}
	list.Flags().StringVar(&listState, "state", "", "open (default), closed or all")
	addFieldFlag(list, &listField)
	view := &cobra.Command{
		Example:     "  lighthouse forge milestone view \"v1.0\"",
		Annotations: agentNotes(annOutput, "json", annExit, todoExit),
		Use:         "view <title> [--field PATH]", Short: "Show the milestone with this title as JSON", Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return env.read(cmd, viewField, func(f forge.Forge) (any, error) {
				m, err := milestoneByTitle(cmd, f, args[0])
				if err != nil {
					return nil, err
				}
				return renderMilestone(m), nil
			})
		},
	}
	addFieldFlag(view, &viewField)
	cmd.AddCommand(list, view)
	cmd.AddCommand(newForgeMilestoneWriteCommands(env)...)
	return cmd
}

// milestoneByTitle finds the one milestone, open or closed, with title. A title that fits two
// milestones is a usage error (exit 2) naming both; none is a forge error.
func milestoneByTitle(cmd *cobra.Command, f forge.Forge, title string) (forge.Milestone, error) {
	ms, err := f.Milestones(cmd.Context(), "all")
	if err != nil {
		return forge.Milestone{}, err
	}
	var hits []forge.Milestone
	for _, m := range ms {
		if m.Title == title {
			hits = append(hits, m)
		}
	}
	switch len(hits) {
	case 0:
		return forge.Milestone{}, fmt.Errorf("%w: %q", forge.ErrMilestoneNotFound, title)
	case 1:
		return hits[0], nil
	}
	nums := make([]string, len(hits))
	for i, m := range hits {
		nums[i] = strconv.Itoa(m.Number)
	}
	return forge.Milestone{}, &exitError{code: forgeExitUsage,
		err: errors.New("milestone title " + strconv.Quote(title) + " matches " + strings.Join(nums, " and ") + "; use the api command")}
}

func newForgeLabelCommand(env *forgeEnv) *cobra.Command {
	cmd := forgeGroup("label", "Read labels")
	var field string
	list := &cobra.Command{
		Example:     "  lighthouse forge label list",
		Annotations: agentNotes(annOutput, "json", annExit, todoExit),
		Use:         "list [--field PATH]", Short: "List the label names as JSON", Args: forgeArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return env.read(cmd, field, func(f forge.Forge) (any, error) {
				names, err := f.Labels(cmd.Context())
				if err != nil {
					return nil, err
				}
				return renderLabels(names), nil
			})
		},
	}
	addFieldFlag(list, &field)
	cmd.AddCommand(list, newForgeLabelCreateCommand(env))
	return cmd
}

func newForgePRChecksCommand(env *forgeEnv) *cobra.Command {
	var field string
	var failedLog bool
	cmd := &cobra.Command{
		Example:     "  lighthouse forge pr checks 45 --failed-log",
		Annotations: agentNotes(annOutput, "json", annExit, todoExit),
		Use:         "checks <number> [--failed-log] [--field PATH]", Short: "Show the CI checks of a pull request as JSON", Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := forgeNumber(cmd, args[0])
			if err != nil {
				return err
			}
			if failedLog {
				return env.printFailedLogs(cmd, n)
			}
			return env.read(cmd, field, func(f forge.Forge) (any, error) {
				cs, err := f.Checks(cmd.Context(), n)
				if err != nil {
					return nil, err
				}
				out := make([]any, 0, len(cs)) // never nil: no checks prints [], not null
				for _, c := range cs {
					out = append(out, map[string]any{"name": c.Name, "bucket": c.Bucket, "link": c.Link, "job": c.Job})
				}
				return out, nil
			})
		},
	}
	cmd.Flags().BoolVar(&failedLog, "failed-log", false, "print the log of every failed check instead of the JSON")
	addFieldFlag(cmd, &field)
	return cmd
}

// printFailedLogs prints, per failed check, a header and the raw log. A check without a log
// prints "no log for job <id>" and the loop goes on; only a forge error fails.
func (e *forgeEnv) printFailedLogs(cmd *cobra.Command, number int) error {
	f, err := e.open(cmd.Context())
	if err != nil {
		return e.fail(cmd, err)
	}
	cs, err := f.Checks(cmd.Context(), number)
	if err != nil {
		return e.fail(cmd, err)
	}
	var sb strings.Builder
	for _, c := range cs {
		if c.Bucket != "fail" {
			continue
		}
		if c.Job == 0 {
			sb.WriteString("no log for job 0\n")
			continue
		}
		log, err := f.JobLog(cmd.Context(), c.Job)
		if errors.Is(err, forge.ErrNoJobLog) {
			fmt.Fprintf(&sb, "no log for job %d\n", c.Job)
			continue
		}
		if err != nil {
			return e.fail(cmd, err)
		}
		fmt.Fprintf(&sb, "--- job %d %s ---\n%s", c.Job, c.Name, log)
		if !strings.HasSuffix(log, "\n") {
			sb.WriteString("\n")
		}
	}
	_, err = fmt.Fprint(e.stdout(cmd), sb.String())
	return err
}

func newForgeVisibilityCommand(env *forgeEnv) *cobra.Command {
	var asJSON *bool
	cmd := &cobra.Command{
		Example:     "  lighthouse forge visibility",
		Annotations: agentNotes(annExit, todoExit),
		Use:         "visibility", Short: "Print the visibility of the repository: public, internal or private", Args: forgeArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return env.write(cmd, func(f forge.Forge) error {
				v, err := f.Visibility(cmd.Context())
				if err != nil {
					return err
				}
				return env.emit(cmd, *asJSON, func(w io.Writer) error {
					_, err := fmt.Fprintln(w, v)
					return err
				}, func() any { return renderVisibility(v) })
			})
		},
	}
	asJSON = addJSONFlag(cmd)
	return cmd
}
