package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scopedrift"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// scopeEnv is what `lighthouse telemetry scope` takes from its surroundings, so a test can replace it.
type scopeEnv struct {
	DBPath func() (string, error)
	Now    func() time.Time
	// Forge opens the forge of the repo in repoDir.
	Forge func(ctx context.Context, repoDir string) (forge.Forge, error)
	// Trust builds, over the forge of the measured repo, the function that says whether a comment
	// author may steer; the plan and spec chains are read through it.
	Trust    func(f forge.Forge) func(login string) (bool, error)
	Getenv   func(string) string
	HostToml string
}

func defaultScopeEnv() scopeEnv {
	return scopeEnv{
		DBPath: store.DefaultPath,
		Now:    time.Now,
		Forge: func(ctx context.Context, repoDir string) (forge.Forge, error) {
			return forgeOpenFrom(newDefaultForgeOpener(), repoDir)(ctx)
		},
		Trust:    scopeTrust,
		Getenv:   os.Getenv,
		HostToml: hostconfig.Path(),
	}
}

// scopeTrust is dispatch.Trust on [dispatch] answer_permissions of the host configuration, over f.
// The configuration is read at the first author.
func scopeTrust(f forge.Forge) func(string) (bool, error) {
	var trust *dispatch.Trust
	return func(login string) (bool, error) {
		if trust == nil {
			cfg, err := hostconfig.LoadDispatch(hostconfig.Path())
			if err != nil {
				return false, err
			}
			trust = dispatch.NewTrust(f, cfg.AnswerPermissions)
		}
		return trust.Trusted(context.Background(), login)
	}
}

// scopeOpts are the switches of one measurement.
type scopeOpts struct {
	RepoDir, DB    string
	Since          time.Duration
	DryRun, AsJSON bool
}

// Statuses of one trajectory in the report.
const (
	scopeMeasured     = "measured"
	scopeUnmeasurable = "unmeasurable"
	scopeFailed       = "failed"
)

// scopeResult is the report of one trajectory.
type scopeResult struct {
	Issue        int            `json:"issue"`
	TrajectoryID int64          `json:"trajectory_id"`
	Status       string         `json:"status"`
	Label        string         `json:"label,omitempty"`
	Scores       map[string]int `json:"scores,omitempty"`
	Sessions     string         `json:"sessions,omitempty"`
	Error        string         `json:"error,omitempty"`
}

// scopeTotal counts the trajectories of one run.
type scopeTotal struct {
	Measured        int `json:"measured"`
	Unmeasurable    int `json:"unmeasurable"`
	Failed          int `json:"failed"`
	AlreadyMeasured int `json:"already_measured"`
}

// scopeReport is the whole output of one run.
type scopeReport struct {
	Trajectories []scopeResult `json:"trajectories"`
	Total        scopeTotal    `json:"total"`
	DryRun       bool          `json:"dry_run"`
}

// newTelemetryScopeCommand is `lighthouse telemetry scope [--since <duration>] [--dry-run] [--json]`.
func newTelemetryScopeCommand(env scopeEnv) *cobra.Command {
	opts := scopeOpts{}
	cmd := &cobra.Command{
		Example: "  lighthouse telemetry scope --dry-run\n  lighthouse telemetry scope --since 168h --json",
		Use:     "scope [--since <duration>] [--dry-run] [--json] [--repo-dir <path>] [--db <path>]",
		Short:   "Measure the work of merged trajectories outside their plan",
		Long: "Measure, per trajectory whose pull request is merged within --since, the files of the diff\n" +
			"that the plan and spec do not name (files_outside_plan), the handoffs to the user, the new\n" +
			"issues and the failures marked as pre-existing (ignore_candidates), and write them as scope.*\n" +
			"scores to lighthouse.db. The plan comes from the plan review record, the plan path or the\n" +
			"newest plan chain of the issue; a transcript that is no file (workplace: and agentsview:\n" +
			"sessions) is not readable and is named in the line.\n\n" +
			"One line per trajectory: #<issue>: files_outside_plan=<n> handoffs=<n> new_issues=<n>\n" +
			"ignore_candidates=<n>, or #<issue>: niet te meten (<label>), or #<issue>: fout: <reason>,\n" +
			"then a total line. A trajectory that has the numeric scores is left alone, so a second run\n" +
			"writes nothing new. --dry-run writes nothing and opens the database read-only. --json\n" +
			"prints the report as one JSON object.\n\n" +
			"Exit: 0 measured | 1 a trajectory failed, or a config, forge or database error | 2 wrong usage.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageErr(fmt.Errorf("%s: takes no arguments, got %d", cmd.CommandPath(), len(args)))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			rep, err := runScope(cmd.Context(), env, opts)
			if err != nil {
				return &exitError{code: 1, err: err}
			}
			if err := writeScopeReport(cmd.OutOrStdout(), rep, opts.AsJSON); err != nil {
				return err
			}
			if rep.Total.Failed > 0 {
				return &exitError{code: 1, err: fmt.Errorf("%d of the trajectories failed", rep.Total.Failed)}
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&opts.RepoDir, "repo-dir", ".", "the checkout of the repo to measure")
	cmd.Flags().StringVar(&opts.DB, "db", "", "the database; default the lighthouse.db of the state directory")
	cmd.Flags().DurationVar(&opts.Since, "since", 720*time.Hour, "only pull requests merged within this duration")
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "write nothing; open the database read-only")
	cmd.Flags().BoolVar(&opts.AsJSON, "json", false, "print the report as JSON")
	return cmd
}

// runScope measures every trajectory in scope and, unless dry-run, writes its records.
func runScope(ctx context.Context, env scopeEnv, opts scopeOpts) (scopeReport, error) {
	rep := scopeReport{Trajectories: []scopeResult{}, DryRun: opts.DryRun}
	repoDir, err := filepath.Abs(opts.RepoDir)
	if err != nil {
		return rep, err
	}
	repo, err := repoconfig.Load(repoDir)
	if err != nil {
		return rep, err
	}
	st, err := openScopeStore(ctx, env, opts)
	if err != nil {
		return rep, err
	}
	defer func() { _ = st.Close() }()
	f, err := env.Forge(ctx, repoDir)
	if err != nil {
		return rep, err
	}
	merged, err := mergedByBranch(ctx, f, env.Now().Add(-opts.Since))
	if err != nil {
		return rep, err
	}
	trajs, done, err := loadScopeTrajectories(ctx, st, repo.Slug)
	if err != nil {
		return rep, err
	}
	rd := newScopeReader(ctx, env, f, repo, repoDir, merged)
	for _, tr := range trajs {
		if done[tr.ID] {
			rep.Total.AlreadyMeasured++
			continue
		}
		res, recs, ok := measureScopeTrajectory(ctx, rd, tr)
		if !ok {
			continue
		}
		storeScopeRecords(ctx, st, opts, recs, &res)
		rep.add(res)
	}
	return rep, nil
}

func openScopeStore(ctx context.Context, env scopeEnv, opts scopeOpts) (*store.Store, error) {
	path := opts.DB
	if path == "" {
		p, err := env.DBPath()
		if err != nil {
			return nil, err
		}
		path = p
	}
	if opts.DryRun {
		return store.OpenReadOnly(ctx, path)
	}
	return store.OpenShared(ctx, path)
}

// mergedByBranch maps the head branch of every pull request merged after cutoff to that request.
func mergedByBranch(ctx context.Context, f forge.Forge, cutoff time.Time) (map[string]forge.Change, error) {
	changes, err := f.ListChanges(ctx, "merged")
	if err != nil {
		return nil, err
	}
	out := map[string]forge.Change{}
	for _, c := range changes {
		if prev, dup := out[c.HeadRef]; c.HeadRef != "" && c.MergedAt.After(cutoff) && (!dup || c.MergedAt.After(prev.MergedAt)) {
			out[c.HeadRef] = c
		}
	}
	return out, nil
}

// measureScopeTrajectory is scopedrift.Measure for one trajectory; ok is false for a trajectory
// whose branch has no pull request merged within --since, which is not in scope at all.
func measureScopeTrajectory(ctx context.Context, rd *scopeReader, tr scopeTrajectory) (scopeResult, []telemetry.ScoreRecord, bool) {
	branch := rd.branchOf(tr)
	if branch == "" {
		return scopeResult{}, nil, false
	}
	t := tr.Trajectory
	t.Branch = branch
	res := scopeResult{Issue: t.Issue, TrajectoryID: t.ID}
	recs, err := scopedrift.Measure(ctx, rd.deps(), t)
	if err != nil {
		res.Status, res.Error = scopeFailed, err.Error()
		return res, nil, true
	}
	res.Sessions = rd.note(t.ID)
	fillScopeResult(&res, recs)
	return res, recs, true
}

// fillScopeResult reads the status, label and counts off the records Measure made.
func fillScopeResult(res *scopeResult, recs []telemetry.ScoreRecord) {
	res.Status = scopeMeasured
	res.Scores = map[string]int{}
	for _, r := range recs {
		if r.Value == nil {
			res.Status, res.Label, res.Scores = scopeUnmeasurable, r.Label, nil
			return
		}
		res.Scores[strings.TrimPrefix(r.Name, "scope.")] = int(*r.Value)
	}
}

// storeScopeRecords writes the records of one trajectory in one transaction, except in a dry run.
// A write that fails is the failure of that trajectory, not of the run.
func storeScopeRecords(ctx context.Context, st *store.Store, opts scopeOpts, recs []telemetry.ScoreRecord, res *scopeResult) {
	if opts.DryRun || len(recs) == 0 {
		return
	}
	if err := telemetry.RecordScores(ctx, st.DB, recs); err != nil {
		res.Status, res.Error, res.Label, res.Scores = scopeFailed, err.Error(), "", nil
	}
}

func (r *scopeReport) add(res scopeResult) {
	r.Trajectories = append(r.Trajectories, res)
	switch res.Status {
	case scopeMeasured:
		r.Total.Measured++
	case scopeUnmeasurable:
		r.Total.Unmeasurable++
	default:
		r.Total.Failed++
	}
}

func writeScopeReport(w io.Writer, rep scopeReport, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	var sb strings.Builder
	for _, res := range rep.Trajectories {
		sb.WriteString(scopeLine(res) + "\n")
	}
	sb.WriteString(scopeTotalLine(rep) + "\n")
	_, err := io.WriteString(w, sb.String())
	return err
}

// scopeLine is the line of one trajectory.
func scopeLine(res scopeResult) string {
	prefix := fmt.Sprintf("#%d: ", res.Issue)
	suffix := ""
	if res.Sessions != "" {
		suffix = " (" + res.Sessions + ")"
	}
	switch res.Status {
	case scopeMeasured:
		s := res.Scores
		return fmt.Sprintf("%sfiles_outside_plan=%d handoffs=%d new_issues=%d ignore_candidates=%d%s", prefix,
			s["files_outside_plan"], s["handoffs"], s["new_issues"], s["ignore_candidates"], suffix)
	case scopeUnmeasurable:
		return fmt.Sprintf("%sniet te meten (%s)%s", prefix, res.Label, suffix)
	}
	return prefix + "fout: " + res.Error
}

func scopeTotalLine(rep scopeReport) string {
	t := rep.Total
	line := fmt.Sprintf("totaal: %d gemeten, %d niet te meten, %d fout, %d al gemeten", t.Measured, t.Unmeasurable, t.Failed, t.AlreadyMeasured)
	if rep.DryRun {
		line += " (dry-run: niets geschreven)"
	}
	return line
}
