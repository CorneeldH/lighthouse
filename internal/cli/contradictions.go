package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/contradiction"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	contradictionsName = "contradictions"
	exitFindings       = 1
	exitBroken         = 2
)

// newContradictionsCommand is `lighthouse contradictions`. It has the flags of the overview
// commands but not their exit codes: 1 is a finding here, 2 a broken configuration or forge.
func newContradictionsCommand(env overviewEnv) *cobra.Command {
	var repo, forgeURL, dbPath string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   contradictionsName + " [--repo owner/name] [--forge-url URL] [--db PATH] [--json]",
		Short: "Report open issues that contradict themselves (labels, board status, blockers, milestone)",
		Long: "Checks the open issues of the served repos by fixed rules, without a model, and only reports:\n" +
			"nothing is written to an issue. A rule that cannot be measured is listed as \"niet gecontroleerd\".\n\n" +
			"Exit: 0 everything fits, also when only rules are unchecked | 1 findings | 2 configuration or\n" +
			"forge broken, or wrong usage.",
		Example: "  lighthouse " + contradictionsName + " --repo CorneeldH/lighthouse --json",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageErr(fmt.Errorf("%s: unrecognized arguments: %v", cmd.CommandPath(), args))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return contradictionsRun(cmd, env, repo, forgeURL, dbPath, asJSON)
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&repo, "repo", env.Getenv("LIGHTHOUSE_FORGE_REPO"), "the repo to read when host.toml has no [dispatch] repos (owner/name)")
	cmd.Flags().StringVar(&forgeURL, "forge-url", env.Getenv("LIGHTHOUSE_FORGE_URL"), "the base URL of the GitHub API")
	cmd.Flags().StringVar(&dbPath, "db", "", "path of the SQLite database for the open runs (default: the lighthouse data directory)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the findings and the unchecked rules as JSON")
	return cmd
}

func contradictionsRun(cmd *cobra.Command, env overviewEnv, repo, forgeURL, dbPath string, asJSON bool) error {
	served, err := overviewSources(cmd, env, repo, forgeURL)
	if err != nil {
		return brokenError(err)
	}
	if len(served.sources) == 0 {
		return brokenError(forge.ErrNotConfigured)
	}
	db, closeDB, err := openRunsDB(cmd.Context(), dbPath)
	if err != nil {
		return brokenError(err)
	}
	defer closeDB()
	res, err := contradiction.Load(cmd.Context(), contradictionSources(served, db))
	if err != nil {
		return brokenError(err)
	}
	if err := writeContradictions(cmd.OutOrStdout(), res, asJSON); err != nil {
		return brokenError(err)
	}
	if len(res.Findings) > 0 {
		return &exitError{code: exitFindings}
	}
	return nil
}

// brokenError is exit 2: a configuration or forge that does not work.
func brokenError(err error) error {
	if errors.Is(err, forge.ErrNotConfigured) {
		err = errors.New(notConfiguredText)
	}
	return &exitError{code: exitBroken, err: err}
}

// openRunsDB opens the runs database read-only. A database that does not exist is no error: the
// open runs are then unreadable (nil db), and the rules that need them are unchecked.
func openRunsDB(ctx context.Context, path string) (*sql.DB, func(), error) {
	if path == "" {
		p, err := store.DefaultPath()
		if err != nil {
			return nil, func() {}, err
		}
		path = p
	}
	st, err := store.OpenReadOnlyLive(ctx, path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, func() {}, nil
	}
	if err != nil {
		return nil, func() {}, err
	}
	return st.DB, func() { _ = st.Close() }, nil
}

// contradictionSources turns the served repos into sources of contradiction.Load. Without db the
// open runs are not readable (OpenRuns nil).
func contradictionSources(served serveForge, db *sql.DB) []contradiction.Source {
	out := make([]contradiction.Source, 0, len(served.sources))
	for _, r := range served.sources {
		s := contradiction.Source{Slug: r.Slug, Forge: r.Src, Labels: r.Labels, Board: r.Board,
			OwnParked: ownParkedOf(r)}
		if db != nil {
			s.OpenRuns = openRunsOf(db, r.Slug)
		}
		out = append(out, s)
	}
	return out
}

func openRunsOf(db *sql.DB, slug string) func(context.Context) (map[int]bool, error) {
	return func(ctx context.Context) (map[int]bool, error) {
		open, err := runs.Open(ctx, db, slug)
		if err != nil {
			return nil, err
		}
		ids := make(map[int]bool, len(open))
		for _, o := range open {
			ids[o.Issue] = true
		}
		return ids, nil
	}
}

// ownParkedOf reads whether the tick parked an issue itself, with the login of the token and the
// trust check of the repo, both made at the first call: most runs never need them.
func ownParkedOf(r overview.RepoSource) func(context.Context, int, time.Time) (bool, error) {
	var login string
	var trusted overview.Trusted
	return func(ctx context.Context, issue int, _ time.Time) (bool, error) {
		if trusted == nil {
			who, err := r.Src.Login(ctx)
			if err != nil {
				return false, err
			}
			login, trusted = who, trustOfRepo(r)
		}
		return dispatch.OwnParked(ctx, r.Src, issue, login, trusted)
	}
}

// trustOfRepo is the trust check of r; a repo without one trusts every author, as overview does.
func trustOfRepo(r overview.RepoSource) overview.Trusted {
	if r.NewTrusted == nil {
		return func(context.Context, string) (bool, error) { return true, nil }
	}
	return r.NewTrusted()
}

func writeContradictions(out io.Writer, res contradiction.Result, asJSON bool) error {
	if asJSON {
		return writeJSON(out, res)
	}
	multi := multiRepo(res)
	for _, f := range res.Findings {
		if _, err := fmt.Fprintf(out, "%s#%d  %s  %s\n", repoPrefix(f.Repo, multi), f.Issue, f.Rule, f.Reason); err != nil {
			return err
		}
		if f.Fix == "" {
			continue
		}
		if _, err := fmt.Fprintf(out, "       herstel: %s\n", f.Fix); err != nil {
			return err
		}
	}
	for _, u := range res.Unchecked {
		if _, err := fmt.Fprintf(out, "niet gecontroleerd: %s%s — %s\n", uncheckedPrefix(u.Repo, multi), u.Rule, u.Reason); err != nil {
			return err
		}
	}
	return nil
}

// multiRepo is true when the result names more than one repo: only then a line carries its repo.
func multiRepo(res contradiction.Result) bool {
	seen := map[string]bool{}
	for _, f := range res.Findings {
		seen[f.Repo] = true
	}
	for _, u := range res.Unchecked {
		seen[u.Repo] = true
	}
	return len(seen) > 1
}

func repoPrefix(repo string, multi bool) string {
	if multi {
		return repo
	}
	return ""
}

// uncheckedPrefix is the repo in front of the rule of an unchecked line, with a separator.
func uncheckedPrefix(repo string, multi bool) string {
	if multi {
		return repo + ": "
	}
	return ""
}
