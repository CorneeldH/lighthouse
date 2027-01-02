package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/backlogjudge"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
	tri "github.com/CorneeldH/lighthouse/internal/triage"
)

// backlogEnv is what `lighthouse backlog` takes from its surroundings.
type backlogEnv struct {
	DBPath func() (string, error)
	// Repos are the repos of [dispatch] in host.toml, as loaded.
	Repos func() ([]repoconfig.Loaded, error)
	// Forge opens the forge of one repo.
	Forge func(ctx context.Context, repo repoconfig.Repo) (forge.Forge, error)
	// Judge is the judge of `backlog judge`.
	Judge func() backlogjudge.Exec
	Now   func() time.Time
}

// defaultBacklogEnv reads the same repos as `lighthouse serve`.
func defaultBacklogEnv() backlogEnv {
	return backlogEnv{
		DBPath: store.DefaultPath,
		Repos: func() ([]repoconfig.Loaded, error) {
			cfg, err := hostconfig.LoadDispatch(hostconfig.Path())
			if err != nil {
				return nil, err
			}
			return repoconfig.LoadAll(cfg.Repos), nil
		},
		Forge: func(ctx context.Context, repo repoconfig.Repo) (forge.Forge, error) {
			o := gatedOpener(os.Getenv, envOr("LIGHTHOUSE_FORGE_URL", ""), readCallTimeout)
			o.tokenFallback = forgeTokenFallback
			rf, err := o.forRepo(ctx, repo)
			return rf.Forge, err
		},
		Judge: NewBacklogExec,
		Now:   time.Now,
	}
}

func newBacklogCommand(env backlogEnv) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "backlog",
		Short: "Milestone suggestions for the backlog",
		Long: `The judgment that places backlog issues in the open milestones: read the last one, or run
one now.

Exit: 0 done | 1 a forge, database or judgment error | 2 wrong usage`,
		Args: func(cmd *cobra.Command, args []string) error {
			return usageErr(fmt.Errorf("%s: a subcommand is required: suggestions or judge", cmd.CommandPath()))
		},
		RunE:        func(*cobra.Command, []string) error { return nil },
		Annotations: agentNotes(annJSON, whyParentJSON, annExample, whyParentExample),
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.AddCommand(newBacklogSuggestionsCommand(env), newBacklogJudgeCommand(env))
	return cmd
}

func newBacklogSuggestionsCommand(env backlogEnv) *cobra.Command {
	var repo string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "suggestions [--json] [--repo <owner/name>]",
		Short: "Show the last backlog judgment",
		Long: `Show the last valid backlog judgment of a repo, filtered against the backlog and the open
milestones of now: groups, fits to open milestones, new milestones and issues that may be
obsolete. --repo is required when more than one repo is configured.

Exit: 0 done | 1 a forge, database or configuration error | 2 wrong usage`,
		Example: "  lighthouse backlog suggestions --repo CorneeldH/lighthouse --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rep, err := loadBacklogReport(cmd.Context(), env, repo)
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			return writeBacklogReport(cmd.OutOrStdout(), rep)
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&repo, "repo", "", "the repo as owner/name (required with more than one repo)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the report as one JSON object")
	return cmd
}

func newBacklogJudgeCommand(env backlogEnv) *cobra.Command {
	var repo string
	cmd := &cobra.Command{
		Use:   "judge [--repo <owner/name>]",
		Short: "Run the backlog judgment now",
		Long: `Run one backlog judgment for a repo and store it, as the daily job does. It exits 1 when a
judgment of that repo already runs. --repo is required when more than one repo is configured.

Exit: 0 judged | 1 a judgment already runs, or a forge, database or judge error | 2 wrong usage`,
		Example: "  lighthouse backlog judge --repo CorneeldH/lighthouse",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runBacklogJudge(cmd.Context(), env, repo, cmd.ErrOrStderr(), cmd.OutOrStdout())
		},
		Annotations: agentNotes(annJSON, whyWritesJSON),
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&repo, "repo", "", "the repo as owner/name (required with more than one repo)")
	return cmd
}

// pickBacklogRepo is the repo slug names among loaded; "" only when there is exactly one.
func pickBacklogRepo(loaded []repoconfig.Loaded, slug string) (repoconfig.Repo, error) {
	var slugs []string
	for _, l := range loaded {
		if l.Repo.Slug != "" {
			slugs = append(slugs, l.Repo.Slug)
		}
		if slug != "" && l.Repo.Slug == slug {
			if l.Err != nil {
				return repoconfig.Repo{}, fmt.Errorf("repo %s: %w", slug, l.Err)
			}
			return l.Repo, nil
		}
	}
	switch {
	case len(loaded) == 0:
		return repoconfig.Repo{}, errors.New("no repo configured: set [dispatch] repos in host.toml")
	case slug != "":
		return repoconfig.Repo{}, usageErr(fmt.Errorf("unknown repo %q; configured: %s", slug, strings.Join(slugs, ", ")))
	case len(loaded) > 1:
		return repoconfig.Repo{}, usageErr(fmt.Errorf("--repo is required: %d repos are configured (%s)", len(loaded), strings.Join(slugs, ", ")))
	}
	if loaded[0].Err != nil {
		return repoconfig.Repo{}, loaded[0].Err
	}
	return loaded[0].Repo, nil
}

// openBacklogRepo resolves the repo, its forge and the database for a backlog command.
func openBacklogRepo(ctx context.Context, env backlogEnv, slug string) (repoconfig.Repo, forge.Forge, *store.Store, error) {
	loaded, err := env.Repos()
	if err != nil {
		return repoconfig.Repo{}, nil, nil, &exitError{code: 1, err: fmt.Errorf("%w; check host.toml", err)}
	}
	repo, err := pickBacklogRepo(loaded, slug)
	if err != nil {
		var ee *exitError
		if errors.As(err, &ee) {
			return repoconfig.Repo{}, nil, nil, err
		}
		return repoconfig.Repo{}, nil, nil, &exitError{code: 1, err: err}
	}
	f, err := env.Forge(ctx, repo)
	if err != nil {
		return repoconfig.Repo{}, nil, nil, &exitError{code: 1, err: fmt.Errorf("%s: %w; check the forge token", repo.Slug, err)}
	}
	path, err := env.DBPath()
	if err != nil {
		return repoconfig.Repo{}, nil, nil, &exitError{code: 1, err: err}
	}
	st, err := store.OpenShared(ctx, path)
	if err != nil {
		return repoconfig.Repo{}, nil, nil, &exitError{code: 1, err: fmt.Errorf("%w; check the database at %s", err, path)}
	}
	return repo, f, st, nil
}

func loadBacklogReport(ctx context.Context, env backlogEnv, slug string) (backlogjudge.Report, error) {
	repo, f, st, err := openBacklogRepo(ctx, env, slug)
	if err != nil {
		return backlogjudge.Report{}, err
	}
	defer func() { _ = st.Close() }()
	planning, err := f.Planning(ctx)
	if err != nil {
		return backlogjudge.Report{}, &exitError{code: 1, err: fmt.Errorf("%s: planning: %w; check the forge token and the repo", repo.Slug, err)}
	}
	rep, err := backlogjudge.View(ctx, st.DB, repo.Slug, planning, env.Now())
	if err != nil {
		return backlogjudge.Report{}, &exitError{code: 1, err: err}
	}
	return rep, nil
}

func runBacklogJudge(ctx context.Context, env backlogEnv, slug string, errOut, out io.Writer) error {
	repo, f, st, err := openBacklogRepo(ctx, env, slug)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	src := backlogjudge.Source{Repo: repo.Slug, Forge: f, Root: repo.Dir, Paths: repo.Paths, Language: repo.Language,
		Model: tri.Model, Exec: env.Judge(), Log: errOut}
	err = backlogjudge.Run(ctx, st.DB, src, env.Now)
	switch {
	case errors.Is(err, backlogjudge.ErrBusy):
		return &exitError{code: 1, err: fmt.Errorf("%s: a judgment already runs; read it later with lighthouse backlog suggestions", repo.Slug)}
	case err != nil:
		return &exitError{code: 1, err: err}
	}
	_, err = fmt.Fprintf(out, "%s: judged; read it with lighthouse backlog suggestions\n", repo.Slug)
	return err
}

// writeBacklogReport prints rep as text: when it was made, then every group, fit, new milestone
// and obsolete issue with its reason.
func writeBacklogReport(out io.Writer, rep backlogjudge.Report) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: ", rep.Repo)
	if rep.GeneratedAt == "" {
		b.WriteString("no judgment yet\n")
	} else {
		fmt.Fprintf(&b, "judged at %s\n", rep.GeneratedAt)
	}
	if rep.Running {
		b.WriteString("a judgment is running\n")
	}
	if rep.LastError != "" {
		fmt.Fprintf(&b, "last error: %s\n", rep.LastError)
	}
	s := rep.Suggestions
	for _, g := range s.Groups {
		fmt.Fprintf(&b, "group %q %s: %s\n", g.Title, issueList(g.Issues), g.Reason)
	}
	for _, f := range s.Fits {
		fmt.Fprintf(&b, "fit #%d -> milestone %d: %s\n", f.Issue, f.Milestone, f.Reason)
	}
	for _, m := range s.NewMilestones {
		fmt.Fprintf(&b, "new milestone %q %s: %s\n", m.Title, issueList(m.Issues), m.Reason)
	}
	for _, o := range s.Obsolete {
		fmt.Fprintf(&b, "obsolete #%d: %s\n", o.Issue, o.Reason)
	}
	_, err := io.WriteString(out, b.String())
	return err
}

func issueList(nums []int) string {
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = fmt.Sprintf("#%d", n)
	}
	return strings.Join(parts, " ")
}

// NewBacklogExec is the judge of the backlog judgment: one claude call with no tools in an empty
// temporary directory, in a clean environment without forge tokens, bound by tri.JudgmentTimeout.
func NewBacklogExec() backlogjudge.Exec { return newBacklogExec(execJudge) }

func newBacklogExec(run func(ctx context.Context, dir, prompt string, cfg judgeConfig, spec judgeSpec) ([]byte, error)) backlogjudge.Exec {
	return func(ctx context.Context, prompt string) ([]byte, error) {
		cfg, err := loadJudgeConfig(judgeSettingsPath(os.Getenv))
		if err != nil {
			return nil, err
		}
		dir, err := os.MkdirTemp("", "lighthouse-backlog-")
		if err != nil {
			return nil, err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		spec := judgeSpec{Model: tri.Model, Tools: "", Schema: backlogjudge.Schema, Timeout: tri.JudgmentTimeout,
			Env: tickEnv{Getenv: os.Getenv}.cleanJudgeEnv}
		return run(ctx, dir, prompt, cfg, spec)
	}
}
