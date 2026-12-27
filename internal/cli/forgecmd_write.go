package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// write is one write command: it opens the forge and runs do. A write error is a forge
// error (exit 1), except a title that fits two milestones, which is a usage error (exit 2).
func (e *forgeEnv) write(cmd *cobra.Command, do func(f forge.Forge) error) error {
	return e.writeNoting(cmd, nil, do)
}

// writeNoting is write, but onErr gets the raw error of open before fail turns it into errSilent.
func (e *forgeEnv) writeNoting(cmd *cobra.Command, onErr func(error), do func(f forge.Forge) error) error {
	f, err := e.open(cmd.Context())
	if err != nil {
		if onErr != nil {
			onErr(err)
		}
		return e.fail(cmd, err)
	}
	if err := do(f); err != nil {
		return e.fail(cmd, translateWriteError(err))
	}
	return nil
}

// keyNumber is the key of the issue number in the small objects the write commands print.
const keyNumber = "number"

// addJSONFlag registers --json on cmd and returns the value it will hold.
func addJSONFlag(cmd *cobra.Command) *bool {
	return cmd.Flags().Bool("json", false, "print the result as JSON")
}

// emit prints the result of a write command: as JSON when asJSON, else through text. Both go
// through e.stdout, and the error of text is returned, so a failed write stays exit 1.
func (e *forgeEnv) emit(cmd *cobra.Command, asJSON bool, text func(io.Writer) error, obj func() any) error {
	if asJSON {
		return writeJSON(e.stdout(cmd), obj())
	}
	return text(e.stdout(cmd))
}

// translateWriteError gives the milestone errors of the forge their exit code: an
// *forge.AmbiguousMilestone is exit 2 (its message names every number), a
// *forge.GroupMilestone is exit 1 with the way out, `lighthouse forge api`.
func translateWriteError(err error) error {
	var amb *forge.AmbiguousMilestone
	if errors.As(err, &amb) {
		return &exitError{code: forgeExitUsage, err: err}
	}
	var grp *forge.GroupMilestone
	if errors.As(err, &grp) {
		return fmt.Errorf("milestone %d belongs to a group, which the project API cannot edit; use `lighthouse forge api`", grp.Number)
	}
	return err
}

// readBodyFile reads the file named by flag; the flag is required and the file must hold text.
// There is no stdin: a missing flag, a missing file and an empty file are exit 2.
func readBodyFile(cmd *cobra.Command, flag string) (string, error) {
	path, _ := cmd.Flags().GetString(flag)
	if path == "" {
		return "", forgeUsage(cmd, "--"+flag+" is required")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", forgeUsage(cmd, fmt.Sprintf("--%s: %v", flag, err))
	}
	if strings.TrimSpace(string(b)) == "" {
		return "", forgeUsage(cmd, fmt.Sprintf("--%s %s is empty", flag, path))
	}
	return string(b), nil
}

func requireTitle(cmd *cobra.Command, title string) error {
	if strings.TrimSpace(title) == "" {
		return forgeUsage(cmd, "--title is required")
	}
	return nil
}

// changeWord is what the forge calls a pull request: "MR" on GitLab, "PR" otherwise.
func changeWord(f forge.Forge) string {
	if f.Kind() == "gitlab" {
		return "MR"
	}
	return "PR"
}

func newForgeIssueWriteCommands(env *forgeEnv) []*cobra.Command {
	return []*cobra.Command{
		newForgeIssueCreateCommand(env), newForgeIssueEditCommand(env), newForgeIssueCommentCommand(env),
		newForgeIssueBlockCommand(env), newForgeIssueStatusCommand(env),
		newForgeIssueStateCommand(env, "close", "Close an issue, after the comment in --body-file when given", "closed", forge.Forge.CloseIssue),
		newForgeIssueStateCommand(env, "reopen", "Reopen an issue, after the comment in --body-file when given", "open", forge.Forge.ReopenIssue),
	}
}

// newForgeIssueStateCommand is `<name> <number> [--body-file F]`: change applies the state
// change after the optional comment.
func newForgeIssueStateCommand(env *forgeEnv, name, short, state string, change func(forge.Forge, context.Context, int, string) error) *cobra.Command {
	var asJSON *bool
	cmd := &cobra.Command{
		Example: "  lighthouse forge issue " + name + " 123 --body-file comment.md",
		Use:     name + " <number> [--body-file F]", Short: short, Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := forgeNumber(cmd, args[0])
			if err != nil {
				return err
			}
			comment := ""
			if cmd.Flags().Changed("body-file") {
				if comment, err = readBodyFile(cmd, "body-file"); err != nil {
					return err
				}
			}
			return env.write(cmd, func(f forge.Forge) error {
				if err := change(f, cmd.Context(), n, comment); err != nil {
					return err
				}
				return env.emit(cmd, *asJSON, func(io.Writer) error { return nil },
					func() any { return map[string]any{keyNumber: n, "state": state} })
			})
		},
	}
	cmd.Flags().String("body-file", "", "file with the comment to post first")
	asJSON = addJSONFlag(cmd)
	return cmd
}

func newForgeIssueCreateCommand(env *forgeEnv) *cobra.Command {
	var in forge.NewIssue
	var asJSON *bool
	cmd := &cobra.Command{
		Example: "  lighthouse forge issue create --title \"Fix the parser\" --body-file body.md --label bug",
		Use:     "create --title T --body-file F [--label L]... [--milestone TITLE]", Short: "Create an issue; prints its number and URL",
		Args: forgeArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireTitle(cmd, in.Title); err != nil {
				return err
			}
			body, err := readBodyFile(cmd, "body-file")
			if err != nil {
				return err
			}
			in.Body = body
			return env.write(cmd, func(f forge.Forge) error {
				is, err := f.CreateIssue(cmd.Context(), in)
				if err != nil {
					return err
				}
				return env.emit(cmd, *asJSON, func(w io.Writer) error {
					_, err := fmt.Fprintf(w, "%d\n%s\n", is.Number, is.URL)
					return err
				}, func() any { return renderIssue(is) })
			})
		},
	}
	cmd.Flags().StringVar(&in.Title, "title", "", "the title (required)")
	cmd.Flags().String("body-file", "", "file with the body (required)")
	cmd.Flags().StringArrayVar(&in.Labels, "label", nil, "a label; repeatable")
	cmd.Flags().StringVar(&in.Milestone, "milestone", "", "the title of the milestone")
	asJSON = addJSONFlag(cmd)
	return cmd
}

// editIssue applies edit to issue n and prints the edited issue when asJSON.
func (e *forgeEnv) editIssue(cmd *cobra.Command, f forge.Forge, n int, edit forge.IssueEdit, asJSON bool) error {
	is, err := f.EditIssue(cmd.Context(), n, edit)
	if err != nil {
		return err
	}
	return e.emit(cmd, asJSON, func(io.Writer) error { return nil }, func() any { return renderIssue(is) })
}

// demoteBlocked moves issue n from In progress to To do when added holds the blocked_issue label.
// The labels come from lighthouse.toml, best effort and only when a label was added: without
// the file there is no demotion and no error. It runs after the label edit, so a failure keeps
// the label.
func (e *forgeEnv) demoteBlocked(cmd *cobra.Command, f forge.Forge, n int, added []string) error {
	if len(added) == 0 || e.repo == nil {
		return nil
	}
	r, err := e.repo()
	if err != nil || r.Labels.BlockedIssue == "" || !slices.Contains(added, r.Labels.BlockedIssue) {
		return nil
	}
	moved, err := issuestate.DemoteIfInProgress(cmd.Context(), f, n, issuestate.BlockedIssueKey, r.Labels, r.Board != nil || r.LabelStatus())
	if err == nil && moved {
		// On stderr, so that --json keeps stdout one document.
		_, _ = fmt.Fprintf(e.stderr(cmd), "board: #%d In progress → %s\n", n, issuestate.ToDo)
	}
	return err
}

func newForgeIssueEditCommand(env *forgeEnv) *cobra.Command {
	var title, milestone string
	var addLabels, removeLabels []string
	var asJSON *bool
	cmd := &cobra.Command{
		Example: "  lighthouse forge issue edit 123 --add-label bug --remove-label triage",
		Use:     "edit <number> [--title T] [--body-file F] [--milestone TITLE] [--add-label L]... [--remove-label L]...",
		Short:   "Edit an issue; an empty --milestone removes the milestone", Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := forgeNumber(cmd, args[0])
			if err != nil {
				return err
			}
			var e forge.IssueEdit
			flags := cmd.Flags()
			if flags.Changed("title") {
				if err := requireTitle(cmd, title); err != nil {
					return err
				}
				e.Title = &title
			}
			if flags.Changed("body-file") {
				body, err := readBodyFile(cmd, "body-file")
				if err != nil {
					return err
				}
				e.Body = &body
			}
			if flags.Changed("milestone") {
				e.Milestone = &milestone
			}
			e.AddLabels, e.RemoveLabels = addLabels, removeLabels
			if e.Title == nil && e.Body == nil && e.Milestone == nil && len(addLabels) == 0 && len(removeLabels) == 0 {
				return forgeUsage(cmd, "nothing to change: give --title, --body-file, --milestone, --add-label or --remove-label")
			}
			return env.write(cmd, func(f forge.Forge) error {
				if err := env.editIssue(cmd, f, n, e, *asJSON); err != nil {
					return err
				}
				return env.demoteBlocked(cmd, f, n, addLabels)
			})
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "the new title")
	cmd.Flags().String("body-file", "", "file with the new body")
	cmd.Flags().StringVar(&milestone, "milestone", "", "the title of the milestone; empty removes it")
	cmd.Flags().StringArrayVar(&addLabels, "add-label", nil, "a label to add; repeatable")
	cmd.Flags().StringArrayVar(&removeLabels, "remove-label", nil, "a label to remove; repeatable")
	asJSON = addJSONFlag(cmd)
	return cmd
}

// newForgeCommentCommand is `comment <number> --body-file F`; post sends it (issue or change).
// onFail, when not nil, hears of a failure to open the forge or to post, with the raw error;
// never of a failure to print the URL.
func newForgeCommentCommand(env *forgeEnv, kind, short string, post func(f forge.Forge, cmd *cobra.Command, n int, body string) (protocol.Comment, error), onFail func(cmd *cobra.Command, n int, body string, err error)) *cobra.Command {
	var asJSON *bool
	cmd := &cobra.Command{
		Example: "  lighthouse forge " + kind + " comment 123 --body-file comment.md",
		Use:     "comment <number> --body-file F", Short: short, Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := forgeNumber(cmd, args[0])
			if err != nil {
				return err
			}
			body, err := readBodyFile(cmd, "body-file")
			if err != nil {
				return err
			}
			var onOpen func(error)
			if onFail != nil {
				onOpen = func(err error) { onFail(cmd, n, body, err) }
			}
			return env.writeNoting(cmd, onOpen, func(f forge.Forge) error {
				c, err := post(f, cmd, n, body)
				if err != nil {
					if onFail != nil {
						onFail(cmd, n, body, err)
					}
					return err
				}
				return env.emit(cmd, *asJSON,
					func(w io.Writer) error { _, err := fmt.Fprintln(w, c.URL); return err },
					func() any { return renderPostedComment(c) })
			})
		},
	}
	cmd.Flags().String("body-file", "", "file with the comment (required)")
	asJSON = addJSONFlag(cmd)
	return cmd
}

func newForgeIssueCommentCommand(env *forgeEnv) *cobra.Command {
	return newForgeCommentCommand(env, "issue", "Comment on an issue; prints the comment URL",
		func(f forge.Forge, cmd *cobra.Command, n int, body string) (protocol.Comment, error) {
			return f.CreateComment(cmd.Context(), n, body)
		},
		func(cmd *cobra.Command, n int, body string, err error) {
			notePostFailed(env.env, env.clock(), env.stderr(cmd), n, "forge issue comment", body, err)
		})
}

func newForgeIssueBlockCommand(env *forgeEnv) *cobra.Command {
	var by int
	var asJSON *bool
	cmd := &cobra.Command{
		Example: "  lighthouse forge issue block 123 --by 120",
		Use:     "block <number> --by <blocker>", Short: "Make issue <blocker> block issue <number>", Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := forgeNumber(cmd, args[0])
			if err != nil {
				return err
			}
			if by < 1 {
				return forgeUsage(cmd, "--by <blocker number> is required")
			}
			return env.write(cmd, func(f forge.Forge) error {
				if err := f.AddBlocker(cmd.Context(), n, by); err != nil {
					return err
				}
				return env.emit(cmd, *asJSON, func(io.Writer) error { return nil },
					func() any { return map[string]any{keyNumber: n, "blocked_by": by} })
			})
		},
	}
	cmd.Flags().IntVar(&by, "by", 0, "the number of the blocking issue (required)")
	asJSON = addJSONFlag(cmd)
	return cmd
}

// labelStatusNames are the statuses a label mode repo can set, sorted.
var labelStatusNames = []string{"Controller", "Done", "In progress", "To do"}

// statusNames are the valid statuses: the keys of [forge.board] status_options, sorted, or the
// four of label mode. nil when the repo has no board config or the seam is absent: the forge then
// reports itself.
func (e *forgeEnv) statusNames() []string {
	if e.repo == nil {
		return nil
	}
	r, err := e.repo()
	if err != nil {
		return nil
	}
	if r.LabelStatus() {
		return slices.Clone(labelStatusNames)
	}
	if r.Board == nil {
		return nil
	}
	names := make([]string, 0, len(r.Board.StatusOptions))
	for name := range r.Board.StatusOptions {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func newForgeIssueStatusCommand(env *forgeEnv) *cobra.Command {
	return &cobra.Command{
		Annotations: agentNotes(annOutput, "json"),
		Example:     "  lighthouse forge issue status 123 \"In progress\"",
		Use:         "status <number> [<status>]", Short: "Read an issue's board status, or move it to one (adding it to the board first)", Args: forgeArgsRange(1, 2),
		Long: "With one argument: print {board, on_board, status} of the issue.\n" +
			"With a status: add the issue to the board when it is not on it, then set the status.\n\n" +
			"Controller and In progress pass the block gate first: an issue with an active blocker (open,\n" +
			"no merged PR) stays put and the command exits 1 naming the blockers. The blockers come from the\n" +
			"board read; a lone blocker at Controller on the board lets the move through (#1004), the\n" +
			"open-run branch of that exception does not apply here. An issue the board read does not list\n" +
			"has no known blockers, and a failed board read lets the move through with a warning.\n" +
			"Every other status, To do above all, is never refused.\n\n" +
			"Exit: 0 ok | 1 forge error or refused by the block gate | 2 wrong usage.",
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := forgeNumber(cmd, args[0])
			if err != nil {
				return err
			}
			if len(args) == 1 {
				return env.readIssueStatus(cmd, n)
			}
			status := args[1]
			if names := env.statusNames(); names != nil && !slices.Contains(names, status) {
				return forgeUsage(cmd, fmt.Sprintf("unknown status %q; valid: %s", status, strings.Join(names, ", ")))
			}
			return env.write(cmd, func(f forge.Forge) error { return env.setIssueStatus(cmd, f, n, status) })
		},
	}
}

// setIssueStatus moves issue n to status, adding it to the board first, behind the block gate.
func (e *forgeEnv) setIssueStatus(cmd *cobra.Command, f forge.Forge, n int, status string) error {
	item, ok, err := f.IssueItem(cmd.Context(), n)
	if err != nil {
		return err
	}
	if !ok {
		if item, err = f.AddToBoard(cmd.Context(), n); err != nil {
			return err
		}
	}
	if err := e.blockGate(cmd, f, item, status); err != nil {
		return err
	}
	return f.SetStatus(cmd.Context(), item, status)
}

// blockGate refuses a move of item to Controller or In progress while an active blocker holds
// it. A failed board read lets the move through with a warning on stderr (fail-open).
func (e *forgeEnv) blockGate(cmd *cobra.Command, f forge.Forge, item forge.BoardItem, status string) error {
	ok, bs, err := issuestate.MayMoveTo(cmd.Context(), f, item, status)
	if err != nil {
		_, _ = fmt.Fprintf(e.stderr(cmd), "%s: warning: blockers not checked: %v\n", cmd.CommandPath(), err)
		return nil
	}
	if !ok {
		return fmt.Errorf("#%d stays put, not moved to %s: it waits on %s", item.Issue, status, issuestate.BlockerRefs(bs, item.Repo))
	}
	return nil
}

// readIssueStatus prints {"board", "on_board", "status"}. Without [forge.board] (and outside label
// mode) there is no board to read: it says so without opening the forge.
func (e *forgeEnv) readIssueStatus(cmd *cobra.Command, n int) error {
	noBoard := e.repo == nil
	if !noBoard {
		r, err := e.loadRepo(cmd)
		if err != nil {
			return err
		}
		noBoard = r.Board == nil && !r.LabelStatus()
	}
	if noBoard {
		return e.printStatus(cmd, map[string]any{"board": false, "on_board": false, "status": nil})
	}
	return e.read(cmd, "", func(f forge.Forge) (any, error) {
		item, ok, err := f.IssueItem(cmd.Context(), n)
		if err != nil {
			return nil, err
		}
		var status any
		if item.Status != "" {
			status = item.Status
		}
		return map[string]any{"board": true, "on_board": ok, "status": status}, nil
	})
}

func (e *forgeEnv) printStatus(cmd *cobra.Command, v map[string]any) error {
	text, err := forgeResult{value: v}.render()
	if err != nil {
		return e.fail(cmd, err)
	}
	_, err = fmt.Fprint(e.stdout(cmd), text)
	return err
}

func newForgePRWriteCommands(env *forgeEnv) []*cobra.Command {
	return []*cobra.Command{newForgePRCreateCommand(env),
		newForgeCommentCommand(env, "pr", "Comment on a pull request (merge request); prints the comment URL",
			func(f forge.Forge, cmd *cobra.Command, n int, body string) (protocol.Comment, error) {
				return f.CreateChangeComment(cmd.Context(), n, body)
			}, nil)}
}

func newForgePRCreateCommand(env *forgeEnv) *cobra.Command {
	var in forge.NewPR
	var asJSON *bool
	cmd := &cobra.Command{
		Example: "  lighthouse forge pr create --title \"Fix the parser\" --body-file body.md",
		Use:     "create --title T --body-file F [--head BRANCH] [--base BRANCH] [--milestone TITLE]", Short: "Create a pull request (merge request); prints its number and URL",
		Args: forgeArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireTitle(cmd, in.Title); err != nil {
				return err
			}
			body, err := readBodyFile(cmd, "body-file")
			if err != nil {
				return err
			}
			in.Body = body
			if in.Head == "" {
				if in.Head, err = env.currentBranch(cmd); err != nil {
					return err
				}
			}
			if in.Base == "" {
				r, err := env.loadRepo(cmd)
				if err != nil {
					return err
				}
				in.Base = r.DefaultBranch
			}
			return env.write(cmd, func(f forge.Forge) error {
				c, createErr := f.CreateChange(cmd.Context(), in)
				if createErr != nil && c.Number == 0 {
					return createErr
				}
				// A change that exists is reported even when a later step failed.
				_, _ = fmt.Fprintf(env.stderr(cmd), "created %s #%d: %s -> %s\n", changeWord(f), c.Number, in.Head, in.Base)
				if err := env.emit(cmd, *asJSON, func(w io.Writer) error {
					_, err := fmt.Fprintf(w, "%d\n%s\n", c.Number, c.URL)
					return err
				}, func() any { return renderChange(c) }); err != nil {
					return err
				}
				return createErr
			})
		},
	}
	cmd.Flags().StringVar(&in.Title, "title", "", "the title (required)")
	cmd.Flags().String("body-file", "", "file with the body (required)")
	cmd.Flags().StringVar(&in.Head, "head", "", "the source branch (default: the current branch)")
	cmd.Flags().StringVar(&in.Base, "base", "", "the target branch (default: the forge's default branch)")
	cmd.Flags().StringVar(&in.Milestone, "milestone", "", "the title of the milestone")
	asJSON = addJSONFlag(cmd)
	return cmd
}

// currentBranch is the branch to open a change from. A detached HEAD has none: exit 2.
func (e *forgeEnv) currentBranch(cmd *cobra.Command) (string, error) {
	if e.branch == nil {
		return "", forgeUsage(cmd, "no --head given and the current branch is unknown")
	}
	b, err := e.branch()
	if err != nil || b == "" || b == "HEAD" {
		return "", forgeUsage(cmd, "no --head given and there is no current branch (detached HEAD?)")
	}
	return b, nil
}

// loadRepo reads lighthouse.toml through the env seam; a failure is a missing configuration, exit 2.
func (e *forgeEnv) loadRepo(cmd *cobra.Command) (repoconfig.Repo, error) {
	if e.repo == nil {
		return repoconfig.Repo{}, forgeUsage(cmd, "no --base given and lighthouse.toml is not available")
	}
	r, err := e.repo()
	if err != nil {
		return repoconfig.Repo{}, e.fail(cmd, &exitError{code: forgeExitUsage, err: err})
	}
	return r, nil
}

func newForgeMilestoneWriteCommands(env *forgeEnv) []*cobra.Command {
	var createTitle string
	var createJSON *bool
	create := &cobra.Command{
		Example: "  lighthouse forge milestone create --title \"v1.0\" --description-file description.md",
		Use:     "create --title T [--description-file F]", Short: "Create a milestone; prints its number", Args: forgeArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runMilestoneCreate(env, cmd, createTitle, *createJSON)
		},
	}
	createJSON = addJSONFlag(create)
	create.Flags().StringVar(&createTitle, "title", "", "the title (required)")
	create.Flags().String("description-file", "", "file with the description")

	var newTitle, newState string
	var editJSON *bool
	edit := &cobra.Command{
		Example: "  lighthouse forge milestone edit \"v1.0\" --state closed",
		Use:     "edit <title> [--title T] [--description-file F] [--state open|closed]", Short: "Edit the milestone with this title", Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMilestoneEdit(env, cmd, args[0], newTitle, newState, *editJSON)
		},
	}
	editJSON = addJSONFlag(edit)
	edit.Flags().StringVar(&newTitle, "title", "", "the new title")
	edit.Flags().String("description-file", "", "file with the new description")
	edit.Flags().StringVar(&newState, "state", "", "open or closed")
	return []*cobra.Command{create, edit}
}

// runMilestoneCreate is `milestone create`: the title is required, the description comes from the file.
func runMilestoneCreate(env *forgeEnv, cmd *cobra.Command, title string, asJSON bool) error {
	if err := requireTitle(cmd, title); err != nil {
		return err
	}
	desc := ""
	if cmd.Flags().Changed("description-file") {
		var err error
		if desc, err = readBodyFile(cmd, "description-file"); err != nil {
			return err
		}
	}
	return env.write(cmd, func(f forge.Forge) error {
		m, err := f.CreateMilestone(cmd.Context(), title, desc)
		if err != nil {
			return err
		}
		return env.emit(cmd, asJSON, func(w io.Writer) error {
			_, err := fmt.Fprintf(w, "%d\n", m.Number)
			return err
		}, func() any { return renderMilestoneWithURL(m) })
	})
}

// milestoneEdits are the fields `milestone edit` changes; nil is a field that stays as it is.
type milestoneEdits struct{ title, desc, state *string }

// readMilestoneEdits validates the flags that were given, in the order state, title, description.
func readMilestoneEdits(cmd *cobra.Command, newTitle, newState string) (milestoneEdits, error) {
	var e milestoneEdits
	if cmd.Flags().Changed("state") {
		if newState != "open" && newState != "closed" {
			return e, forgeUsage(cmd, fmt.Sprintf("--state %q is not open or closed", newState))
		}
		e.state = &newState
	}
	if cmd.Flags().Changed("title") {
		if err := requireTitle(cmd, newTitle); err != nil {
			return e, err
		}
		e.title = &newTitle
	}
	if cmd.Flags().Changed("description-file") {
		d, err := readBodyFile(cmd, "description-file")
		if err != nil {
			return e, err
		}
		e.desc = &d
	}
	if e.title == nil && e.desc == nil && e.state == nil {
		return e, forgeUsage(cmd, "nothing to change: give --title, --description-file or --state")
	}
	return e, nil
}

// runMilestoneEdit is `milestone edit <title>`: the flags are checked before the forge is touched.
func runMilestoneEdit(env *forgeEnv, cmd *cobra.Command, name, newTitle, newState string, asJSON bool) error {
	e, err := readMilestoneEdits(cmd, newTitle, newState)
	if err != nil {
		return err
	}
	return env.write(cmd, func(f forge.Forge) error {
		m, err := milestoneByTitle(cmd, f, name)
		if err != nil {
			return err
		}
		edited, err := f.EditMilestone(cmd.Context(), m.Number, e.title, e.desc, e.state)
		if err != nil {
			return err
		}
		return env.emit(cmd, asJSON, func(io.Writer) error { return nil }, func() any { return renderMilestoneWithURL(edited) })
	})
}

var labelColorRE = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)

// newForgeLabelCreateCommand is `label create <name> --color <hex>`: the label is created as
// written, the colour is six hex digits (a leading "#" is dropped; the forge adds what it needs).
// A label that exists already is no error. It is also the command `init --labels` prints.
func newForgeLabelCreateCommand(env *forgeEnv) *cobra.Command {
	var color string
	var asJSON *bool
	cmd := &cobra.Command{
		Example: "  lighthouse forge label create bug --color d73a4a",
		Use:     "create <name> --color <hex>", Short: "Create a label; a label that exists already is no error",
		Args: forgeArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			hex := strings.TrimPrefix(color, "#")
			if !labelColorRE.MatchString(hex) {
				return forgeUsage(cmd, "--color must be six hex digits, got "+strconv.Quote(color))
			}
			return env.write(cmd, func(f forge.Forge) error {
				if err := f.CreateLabel(cmd.Context(), args[0], hex); err != nil {
					return err
				}
				return env.emit(cmd, *asJSON, func(w io.Writer) error {
					_, err := fmt.Fprintf(w, "created %s\n", args[0])
					return err
				}, func() any { return renderLabel(args[0]) })
			})
		},
	}
	asJSON = addJSONFlag(cmd)
	cmd.Flags().StringVar(&color, "color", "", "the colour, six hex digits (required)")
	return cmd
}

func newForgeAdvisoryCommand(env *forgeEnv) *cobra.Command {
	cmd := forgeGroup("advisory", "File private security reports")
	cmd.AddCommand(newForgeAdvisoryCreateCommand(env))
	return cmd
}

func newForgeAdvisoryCreateCommand(env *forgeEnv) *cobra.Command {
	var in forge.NewAdvisory
	var asJSON *bool
	cmd := &cobra.Command{
		Example: "  lighthouse forge advisory create --title \"Token leak\" --body-file body.md --severity high",
		Use:     "create --title T --body-file F --severity critical|high|medium|low",
		Short:   "File a private report (a draft security advisory on GitHub, a confidential issue on GitLab); prints its id and URL",
		Args:    forgeArgs(0),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireTitle(cmd, in.Title); err != nil {
				return err
			}
			if !forge.ValidSeverity(in.Severity) {
				return forgeUsage(cmd, "--severity must be critical, high, medium or low")
			}
			body, err := readBodyFile(cmd, "body-file")
			if err != nil {
				return err
			}
			in.Body = body
			return env.write(cmd, func(f forge.Forge) error {
				adv, err := f.CreateAdvisory(cmd.Context(), in)
				if err != nil {
					return err
				}
				return env.emit(cmd, *asJSON, func(w io.Writer) error {
					_, err := fmt.Fprintf(w, "%s\n%s\n", adv.ID, adv.URL)
					return err
				}, func() any { return renderAdvisory(adv) })
			})
		},
	}
	asJSON = addJSONFlag(cmd)
	cmd.Flags().StringVar(&in.Title, "title", "", "the title (required)")
	cmd.Flags().String("body-file", "", "file with the body (required)")
	cmd.Flags().StringVar(&in.Severity, "severity", "", "critical, high, medium or low (required)")
	return cmd
}
