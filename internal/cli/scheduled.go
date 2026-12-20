package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// scheduledEnv is what `lighthouse scheduled` takes from its surroundings, so a test can replace it.
type scheduledEnv struct {
	DBPath   func() (string, error) // the path of lighthouse.db
	Now      func() time.Time
	RepoSlug func() (string, error) // [forge] repo of the repo around the cwd; an error outside one
}

func defaultScheduledEnv() scheduledEnv {
	return scheduledEnv{DBPath: store.DefaultPath, Now: time.Now, RepoSlug: repoSlugHere}
}

// repoSlugHere is [forge] repo of the lighthouse.toml at the repo root, or an error without one.
func repoSlugHere() (string, error) {
	root, err := config.RepoRoot()
	if err != nil {
		return "", err
	}
	repo, err := repoconfig.Load(root)
	if err != nil {
		return "", err
	}
	if repo.Slug == "" {
		return "", errors.New("lighthouse.toml sets no [forge] repo")
	}
	return repo.Slug, nil
}

// newScheduledCommand is `lighthouse scheduled failures|seen`.
func newScheduledCommand(env scheduledEnv) *cobra.Command {
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyParentJSON, annExample, whyParentExample),
		Use:         "scheduled failures|seen",
		Short:       "List the failed scheduled runs nobody has seen yet, or mark them seen",
		Long: "A failed scheduled run stays in the list until it is marked seen. The repo is --repo,\n" +
			"else [forge] repo of the repo around the cwd; failures outside a repo lists every repo.\n\n" +
			"Exit: 0 done, also when nothing is listed or marked | 1 an invalid --through or a\n" +
			"database error | 2 wrong usage.",
		Args: func(cmd *cobra.Command, args []string) error {
			return usageErr(fmt.Errorf("%s: a subcommand is required: failures or seen", cmd.CommandPath()))
		},
		RunE: func(*cobra.Command, []string) error { return nil },
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.AddCommand(newScheduledFailuresCommand(env), newScheduledSeenCommand(env))
	return cmd
}

func newScheduledFailuresCommand(env scheduledEnv) *cobra.Command {
	var repo string
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "failures [--repo <owner/name>] [--json]",
		Short:   "List the unseen failed scheduled runs, one line per job",
		Long:    "List the unseen failed scheduled runs, one line per job, or with --json as a JSON array.\n\nExit: 0 listed, also when nothing is listed | 1 a database error | 2 wrong usage.",
		Example: "  lighthouse scheduled failures --repo CorneeldH/lighthouse --json",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageErr(fmt.Errorf("%s: unrecognized arguments: %v", cmd.CommandPath(), args))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withSharedDB(cmd.Context(), env.DBPath, func(db *sql.DB) error {
				list, err := runs.Unseen(cmd.Context(), db, failureRepos(env, repo))
				if err != nil {
					return err
				}
				return writeFailures(cmd.OutOrStdout(), list, asJSON)
			})
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&repo, "repo", "", "the repo owner/name; default the repo around the cwd, outside one every repo")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the list as a JSON array")
	return cmd
}

// failureRepos is the repos to list: repo, else the repo around the cwd, else nil for every repo.
func failureRepos(env scheduledEnv, repo string) []string {
	if repo == "" {
		if slug, err := env.RepoSlug(); err == nil {
			repo = slug
		}
	}
	if repo == "" {
		return nil
	}
	return []string{repo}
}

// writeFailures prints list as JSON, or as one line per job.
func writeFailures(out io.Writer, list []runs.Failure, asJSON bool) error {
	if asJSON {
		return writeJSON(out, list)
	}
	if len(list) == 0 {
		_, err := fmt.Fprintln(out, "no unseen failed scheduled runs")
		return err
	}
	for _, f := range list {
		since := f.SeenAt
		if since == "" {
			since = "start"
		}
		if _, err := fmt.Fprintf(out, "%s %s: %d failed since %s; last slot %s: %s; through %s\n",
			f.Repo, f.Schedule, f.Count, since, f.Slot, f.Reason, f.EndedAt); err != nil {
			return err
		}
	}
	return nil
}

func newScheduledSeenCommand(env scheduledEnv) *cobra.Command {
	var repo, through string
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON, annExit, whyParentExit),
		Use:         "seen <job> [--repo <owner/name>] [--through <ended_at>]",
		Example:     "  lighthouse scheduled seen architecture-scan\n  lighthouse scheduled seen architecture-scan --repo owner/name --through 2026-12-19T03:00:00Z",
		Short:       "Mark the failed scheduled runs of a job seen, through the last one or --through",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageErr(fmt.Errorf("%s: expected one job, got %d arguments", cmd.CommandPath(), len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			repo, at, err := seenTarget(env, repo, through, cmd.CommandPath())
			if err != nil {
				return err
			}
			return withSharedDB(cmd.Context(), env.DBPath, func(db *sql.DB) error {
				return markSeen(cmd.Context(), env, db, repo, args[0], at, cmd.OutOrStdout(), cmd.ErrOrStderr(), cmd.CommandPath())
			})
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&repo, "repo", "", "the repo owner/name; default the repo around the cwd")
	cmd.Flags().StringVar(&through, "through", "", "the ended_at of the last failure to mark; default the last unseen one")
	return cmd
}

// seenTarget resolves the repo (the flag, else the repo around the cwd) and the through time of
// "seen"; a zero time is through the last unseen failure.
func seenTarget(env scheduledEnv, repo, through, path string) (string, time.Time, error) {
	if repo == "" {
		slug, err := env.RepoSlug()
		if err != nil {
			return "", time.Time{}, usageErr(fmt.Errorf("%s: outside a repo --repo is required", path))
		}
		repo = slug
	}
	if through == "" {
		return repo, time.Time{}, nil
	}
	at, err := time.Parse(time.RFC3339, through)
	if err != nil {
		return "", time.Time{}, &exitError{code: 1, err: fmt.Errorf("argument --through: not an ended_at (RFC 3339): %q", through)}
	}
	return repo, at, nil
}

// markSeen marks the failures of job in repo through at, or through the last unseen one when at
// is zero, and prints the slot and ended_at it marked through.
func markSeen(ctx context.Context, env scheduledEnv, db *sql.DB, repo, job string, at time.Time, out, errOut io.Writer, path string) error {
	var last runs.Failure
	var err error
	if at.IsZero() {
		var found bool
		if last, found, err = lastUnseen(ctx, db, repo, job); err != nil {
			return err
		}
		if !found {
			_, err := fmt.Fprintf(errOut, "%s: %s %s has no unseen failed scheduled run; nothing marked\n", path, repo, job)
			return err
		}
		if at, err = time.Parse(time.RFC3339, last.EndedAt); err != nil {
			return fmt.Errorf("ended_at of run %d: %w", last.RunID, err)
		}
	} else if last, err = failureEndedAt(ctx, db, repo, job, at); err != nil {
		return err
	}
	if err := runs.MarkSeen(ctx, db, repo, job, at, env.Now()); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "marked through %s (%s)\n", last.Slot, at.UTC().Format(time.RFC3339))
	return err
}

// lastUnseen is the last unseen failure of job in repo, false when there is none.
func lastUnseen(ctx context.Context, db *sql.DB, repo, job string) (runs.Failure, bool, error) {
	list, err := runs.Unseen(ctx, db, []string{repo})
	if err != nil {
		return runs.Failure{}, false, err
	}
	for _, f := range list {
		if f.Schedule == job {
			return f, true, nil
		}
	}
	return runs.Failure{}, false, nil
}

// failureEndedAt is the failure of job in repo that ended at at, zero when there is none.
func failureEndedAt(ctx context.Context, db *sql.DB, repo, job string, at time.Time) (runs.Failure, error) {
	ended, err := runs.Failures(ctx, db, repo, at.UTC().Format(time.RFC3339), at.Add(time.Second).UTC().Format(time.RFC3339))
	if err != nil {
		return runs.Failure{}, err
	}
	var last runs.Failure
	for _, f := range ended {
		if f.Schedule == job {
			last = f
		}
	}
	return last, nil
}

// withSharedDB runs f on lighthouse.db, opened without the single-server lock so it works next
// to a running serve. Any error is exit 1.
func withSharedDB(ctx context.Context, dbPath func() (string, error), f func(*sql.DB) error) error {
	path, err := dbPath()
	if err != nil {
		return &exitError{code: 1, err: err}
	}
	st, err := store.OpenShared(ctx, path)
	if err != nil {
		return &exitError{code: 1, err: err}
	}
	defer func() { _ = st.Close() }()
	if err := f(st.DB); err != nil {
		var ee *exitError
		if errors.As(err, &ee) {
			return err
		}
		return &exitError{code: 1, err: err}
	}
	return nil
}
