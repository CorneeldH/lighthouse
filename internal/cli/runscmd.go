package cli

import (
	"database/sql"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/server"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// runsEnv is what `lighthouse runs` and `lighthouse cleanup` take from their surroundings, so a test can replace it.
type runsEnv struct {
	DBPath func() (string, error) // the path of lighthouse.db
	// Host returns the slugs whose runs are shown and the workspace URL and night window of host.toml;
	// skip lines go to errOut.
	Host func(repo string, errOut io.Writer) (slugs []string, workspaceURL, night string, err error)
}

func defaultRunsEnv() runsEnv {
	return runsEnv{DBPath: store.DefaultPath, Host: hostMeta}
}

// hostMeta is the Host of defaultRunsEnv: the slugs forgeRepos finds and the meta serve shows.
func hostMeta(repo string, errOut io.Writer) ([]string, string, string, error) {
	_, slugs, err := forgeRepos(hostconfig.Path(), repo, "", os.Getenv, errOut)
	if err != nil {
		return nil, "", "", hostHint(err)
	}
	cfg, err := hostconfig.LoadDispatch(hostconfig.Path())
	if err != nil {
		return nil, "", "", hostHint(err)
	}
	meta := runsMetaOf(cfg)
	return slugs, meta.WorkspaceURL, meta.Night, nil
}

// hostHint names the next step for a host.toml that does not load.
func hostHint(err error) error {
	return fmt.Errorf("%w (fix or remove %s; $LIGHTHOUSE_HOST_TOML selects another file)", err, hostconfig.Path())
}

// runsMetaOf is the host configuration /api/runs repeats for the page.
func runsMetaOf(cfg hostconfig.Dispatch) server.RunsMeta {
	return server.RunsMeta{WorkspaceURL: strings.TrimRight(cfg.Forge.LinkURL(), "/"), Night: cfg.Night}
}

// docCommand is the shape both commands share: no arguments, usage errors exit 2, --json.
func docCommand(use, short, long, exit string, run func(cmd *cobra.Command, db *sql.DB, asJSON bool) error, env runsEnv) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Long:  long + "\n\nExit: " + exit,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageErr(fmt.Errorf("%s: unrecognized arguments: %v", cmd.CommandPath(), args))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withSharedDB(cmd.Context(), env.DBPath, func(db *sql.DB) error { return run(cmd, db, asJSON) })
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the same JSON as the server endpoint")
	return cmd
}

// newRunsCommand is `lighthouse runs`, the content of GET /api/runs.
func newRunsCommand(env runsEnv) *cobra.Command {
	var repo string
	run := func(cmd *cobra.Command, db *sql.DB, asJSON bool) error {
		slugs, workspaceURL, night, err := env.Host(repo, cmd.ErrOrStderr())
		if err != nil {
			return &exitError{code: 1, err: err}
		}
		doc, err := dispatch.LoadRunsDoc(cmd.Context(), db, slugs, workspaceURL, night)
		if err != nil {
			return err
		}
		if asJSON {
			return writeJSON(cmd.OutOrStdout(), doc)
		}
		return writeRuns(cmd.OutOrStdout(), doc)
	}
	cmd := docCommand("runs [--repo <owner/name>] [--json]", "List the open and parked runs and the deferred starts",
		"The runs and deferred starts of the served repos, the same as /api/runs.",
		"0 done, also when nothing is listed | 1 a host.toml or database error | 2 wrong usage.", run, env)
	cmd.Example = "  lighthouse runs --repo CorneeldH/lighthouse --json"
	cmd.Flags().StringVar(&repo, "repo", os.Getenv("LIGHTHOUSE_FORGE_REPO"),
		"GitHub repository as owner/name (default: $LIGHTHOUSE_FORGE_REPO); ignored when host.toml has [dispatch] repos")
	return cmd
}

// runsTarget is repo#issue, or repo#schedule for a scheduled run.
func runsTarget(repo string, issue int, schedule string) string {
	if issue == 0 {
		return fmt.Sprintf("%s#%s", repo, schedule)
	}
	return fmt.Sprintf("%s#%d", repo, issue)
}

// writeRuns prints one line per run and per deferred start, then a section Waiting on issue with
// one line per waiting issue, or "no runs" when there is none of the three.
func writeRuns(out io.Writer, doc dispatch.RunsDoc) error {
	if len(doc.Runs) == 0 && len(doc.Deferred) == 0 && len(doc.Waiting) == 0 {
		_, err := fmt.Fprintln(out, "no runs")
		return err
	}
	for _, r := range doc.Runs {
		if _, err := fmt.Fprintf(out, "%s %s %s %s\n", runsTarget(r.Repo, r.Issue, r.Schedule), r.State, r.Phase, r.Title); err != nil {
			return err
		}
	}
	for _, d := range doc.Deferred {
		if _, err := fmt.Fprintf(out, "deferred %s %s\n", runsTarget(d.Repo, d.Issue, d.Schedule), d.Reason); err != nil {
			return err
		}
	}
	return writeWaiting(out, doc.Waiting)
}

// writeWaiting prints the section Waiting on issue, nothing for an empty list.
func writeWaiting(out io.Writer, waiting []dispatch.WaitingView) error {
	if len(waiting) == 0 {
		return nil
	}
	if _, err := fmt.Fprintln(out, "Waiting on issue"); err != nil {
		return err
	}
	for _, w := range waiting {
		nums := make([]string, len(w.Numbers))
		for i, n := range w.Numbers {
			nums[i] = strconv.Itoa(n)
		}
		if _, err := fmt.Fprintf(out, "%s %s waits on %s\n", runsTarget(w.Repo, w.Issue, ""), w.Title, strings.Join(nums, ", ")); err != nil {
			return err
		}
	}
	return nil
}

// newCleanupCommand is `lighthouse cleanup`, the content of GET /api/cleanup.
func newCleanupCommand(env runsEnv) *cobra.Command {
	run := func(cmd *cobra.Command, db *sql.DB, asJSON bool) error {
		doc, err := workplace.LoadCleanupDoc(cmd.Context(), db)
		if err != nil {
			return err
		}
		if asJSON {
			return writeJSON(cmd.OutOrStdout(), doc)
		}
		return writeCleanup(cmd.OutOrStdout(), doc)
	}
	cmd := docCommand("cleanup [--json]", "List the workspaces a finished run left behind",
		"The leftover workspaces, the same as /api/cleanup.",
		"0 done, also when nothing is listed | 1 a database error | 2 wrong usage.", run, env)
	cmd.Example = "  lighthouse cleanup --json"
	return cmd
}

// writeCleanup prints one line per leftover workspace, or "no leftover workspaces".
func writeCleanup(out io.Writer, doc workplace.CleanupDoc) error {
	if len(doc.Cleanup) == 0 {
		_, err := fmt.Fprintln(out, "no leftover workspaces")
		return err
	}
	for _, l := range doc.Cleanup {
		line := fmt.Sprintf("%s %s %s: %s", l.Repo, l.WorkspaceID, l.Path, l.Reason)
		if l.Recovery != "" {
			line += "; recover: " + l.Recovery
		}
		if _, err := fmt.Fprintln(out, line); err != nil {
			return err
		}
	}
	return nil
}
