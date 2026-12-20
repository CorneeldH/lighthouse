// Package designmetrics is the scheduled job design-metrics: per served repo it measures the
// design axes on origin/<default branch> (internal/designmetrics), stores the round in
// lighthouse.db, compares it with the basis round and, when an axis stands out or is stable, opens
// or updates one decision issue. It runs in the controller's process and without an agent
// (scheduled.Direct).
package designmetrics

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"

	lhconfig "github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/designmetrics"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Name is the job name a [[schedule]] block names in `job`.
const Name = "design-metrics"

// historyRounds is how many scheduled rounds the comparison reads back.
const historyRounds = 52

func init() { scheduled.Register(New()) }

// axes returns the axes of a round; a test replaces it to inject an axis.
var axes = designmetrics.DefaultAxes

// Job is the design-metrics job. It has no params.
type Job struct{}

var _ scheduled.Direct = (*Job)(nil)

// New returns the job, as the registry holds it.
func New() scheduled.Job { return &Job{} }

var errInAgent = errors.New("design-metrics: runs in process (scheduled.Direct); it has no workplace")

// Name implements scheduled.Job.
func (*Job) Name() string { return Name }

// Gate implements scheduled.Job: every slot gets a run.
func (*Job) Gate(context.Context, scheduled.Env) (scheduled.Verdict, error) {
	return scheduled.Verdict{}, nil
}

// Launch implements scheduled.Job: there is no agent, so the plan is empty.
func (*Job) Launch(scheduled.Verdict, scheduled.Env) (scheduled.LaunchPlan, error) {
	return scheduled.LaunchPlan{}, nil
}

// Stage implements scheduled.Job; a Direct job has no workplace, so it is never called.
func (*Job) Stage(context.Context, scheduled.Env, scheduled.Verdict) error { return errInAgent }

// Cleanup implements scheduled.Job; never called for a Direct job.
func (*Job) Cleanup(context.Context, scheduled.Env, string) error { return errInAgent }

// Allowed implements scheduled.Job: the job writes nothing in a workplace.
func (*Job) Allowed(string) bool { return false }

// Check implements scheduled.Job; never called for a Direct job.
func (*Job) Check(context.Context, scheduled.Env, string) error { return errInAgent }

// Finish implements scheduled.Job; never called for a Direct job.
func (*Job) Finish(context.Context, scheduled.Env, string, scheduled.Verdict) error {
	return errInAgent
}

// round is one run of the job: what it measured and what it compared.
type round struct {
	db      *sql.DB
	env     scheduled.Env
	cfg     designmetrics.Config
	rr      designmetrics.RoundResult
	verdict designmetrics.Verdict
	sub     designmetrics.Subject
}

// Run implements scheduled.Direct. It fails only on a config, repo or db error and on a failed
// publication of the decision issue; an axis that cannot be measured is recorded as not measured.
func (*Job) Run(ctx context.Context, db *sql.DB, env scheduled.Env) error {
	r, err := measure(ctx, db, env)
	if err != nil {
		return err
	}
	return r.decide(ctx)
}

// measure runs the round, compares it with the history and stores its records.
func measure(ctx context.Context, db *sql.DB, env scheduled.Env) (*round, error) {
	cfg, err := designmetrics.LoadConfig(env.Repo.Dir)
	if err != nil {
		return nil, err
	}
	g := designmetrics.NewGit(env.Run, env.Repo.Dir)
	tree, err := designmetrics.ResolveTree(ctx, g, env.Repo.DefaultBranch)
	if err != nil {
		return nil, fmt.Errorf("design-metrics: %w", err)
	}
	c, err := lhconfig.Load(filepath.Join(env.Repo.Dir, "lighthouse.toml"))
	if err != nil {
		return nil, fmt.Errorf("design-metrics: lighthouse.toml: %w", err)
	}
	dirs, err := designmetrics.SearchDirs(c)
	if err != nil {
		return nil, fmt.Errorf("design-metrics: %w", err)
	}
	rr := designmetrics.RunRound(ctx, designmetrics.Options{Cfg: cfg, SearchDirs: dirs, Now: env.Now, Tree: tree, Git: g}, axes())
	h, err := designmetrics.ReadHistory(ctx, db, env.Repo.Slug, historyRounds)
	if err != nil {
		return nil, err
	}
	r := &round{db: db, env: env, cfg: cfg, rr: rr, sub: designmetrics.ScheduledSubject(env.RunID),
		verdict: designmetrics.Compare(h, rr, cfg, tree.Fresh)}
	if err := designmetrics.WriteRound(ctx, db, env.Repo.Slug, r.sub, env.Now, rr, tree.Fresh); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *round) writeDecision(ctx context.Context, decision string) error {
	return designmetrics.WriteDecision(ctx, r.db, r.env.Repo.Slug, r.sub, r.env.Now, decision)
}

// writeCovered records the month this round compared, only for a fresh tree.
func (r *round) writeCovered(ctx context.Context) error {
	if !r.rr.Tree.Fresh || r.verdict.CoverMonth == "" {
		return nil
	}
	return designmetrics.WriteCovered(ctx, r.db, r.env.Repo.Slug, r.sub, r.env.Now, r.verdict.CoverMonth)
}

// settle writes the decision of a round that is dealt with and the month it covered.
func (r *round) settle(ctx context.Context, decision string) error {
	if err := r.writeDecision(ctx, decision); err != nil {
		return err
	}
	return r.writeCovered(ctx)
}

// decide turns the verdict into a decision record and, when something stands out or is stable,
// into the decision issue. Without a forge nothing is published and the round stays open, so the
// next round sees the jump again.
func (r *round) decide(ctx context.Context) error {
	var proposals []string
	if r.env.Forge != nil {
		var err error
		if proposals, err = r.newProposals(ctx); err != nil {
			return r.failOpen(ctx, err)
		}
	}
	if len(r.verdict.Notable) == 0 && len(proposals) == 0 {
		return r.settle(ctx, designmetrics.DecisionNothing)
	}
	if r.env.Forge == nil {
		return r.writeDecision(ctx, designmetrics.DecisionOpen)
	}
	if err := r.publish(ctx, proposals); err != nil {
		return r.failOpen(ctx, err)
	}
	return r.settle(ctx, designmetrics.DecisionPublished)
}

// failOpen records the round as open and returns err; a failing record is joined to it.
func (r *round) failOpen(ctx context.Context, err error) error {
	return errors.Join(err, r.writeDecision(ctx, designmetrics.DecisionOpen))
}
