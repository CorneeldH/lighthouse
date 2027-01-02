// Package backlogsuggest is the scheduled job backlog-suggest: per served repo it has the judge
// place the backlog issues in the open milestones (backlogjudge.Run), in the controller's process
// (scheduled.Direct). The judge itself is env.Judge; the job starts no workplace.
package backlogsuggest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/CorneeldH/lighthouse/internal/backlogjudge"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/triage"
)

// Name is the job name a [[schedule]] block names in `job`.
const Name = "backlog-suggest"

func init() { scheduled.Register(New()) }

// Job is the backlog-suggest job.
type Job struct{}

var _ scheduled.Direct = (*Job)(nil)

// New returns the job, as the registry holds it.
func New() scheduled.Job { return &Job{} }

var (
	errInAgent = errors.New("backlog-suggest: runs in process (scheduled.Direct); it has no workplace")
	errNoForge = errors.New("backlog-suggest: no forge for the repo in this tick")
	errNoJudge = errors.New("backlog-suggest: no judge for this tick (Env.Judge is not set)")
)

// Name implements scheduled.Job.
func (*Job) Name() string { return Name }

// Gate implements scheduled.Job: every slot gets a run; the judgment skips what it cannot judge.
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

// Run implements scheduled.Direct: it judges env.Repo in its clone (env.Repo.Dir) with the tick's
// forge and judge, into db. A held slot means another judgment runs: that is done, not a failure.
func (*Job) Run(ctx context.Context, db *sql.DB, env scheduled.Env) error {
	if env.Forge == nil {
		return errNoForge
	}
	if env.Judge == nil {
		return errNoJudge
	}
	src := backlogjudge.Source{
		Repo: env.Repo.Slug, Forge: env.Forge, Root: env.Repo.Dir, Paths: env.Repo.Paths,
		Language: env.Repo.Language, Model: triage.Model, Exec: env.Judge, Log: os.Stderr,
	}
	err := backlogjudge.Run(ctx, db, src, func() time.Time { return env.Now })
	if errors.Is(err, backlogjudge.ErrBusy) {
		// A failing log write must not turn a skipped run into a failure.
		_, _ = fmt.Fprintf(os.Stderr, "backlog-suggest: %s: a judgment already runs\n", env.Repo.Slug)
		return nil
	}
	return err
}
