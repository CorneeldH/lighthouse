// Package coconutaudit is the scheduled job coconut-audit: per served repo it runs the coconut
// audit (internal/coconut), which measures per gate, skill, section and test what it ran and
// caught, and opens or updates one decision issue with the parts that propose to be pruned. It
// only proposes; a human decides. It runs in the controller's process and without an agent
// (scheduled.Direct) and changes nothing but the decision issue.
package coconutaudit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Name is the job name a [[schedule]] block names in `job`.
const Name = "coconut-audit"

func init() { scheduled.Register(New()) }

// build returns the audit report of a repo; a test replaces it to inject a report.
var build = coconut.Build

// logbookExists tells whether the level logbook of the repo at root exists; a test replaces it.
// Without a logbook every count is zero, which would read as gates that never ran.
var logbookExists = defaultLogbookExists

func defaultLogbookExists(root string) bool {
	key, err := levellog.FileKey(root)
	if err != nil {
		return false
	}
	dir, err := levellog.Dir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, key+".jsonl"))
	return err == nil
}

// Job is the coconut-audit job. It has no params.
type Job struct{}

var _ scheduled.Direct = (*Job)(nil)

// New returns the job, as the registry holds it.
func New() scheduled.Job { return &Job{} }

var errInAgent = errors.New("coconut-audit: runs in process (scheduled.Direct); it has no workplace")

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

// candidates are the parts of the report that carry a proposal or flagged PRs, in report order.
func candidates(r coconut.Report) []coconut.Part {
	var out []coconut.Part
	for _, p := range r.Parts {
		if p.Proposal != "" || len(p.Candidates) > 0 {
			out = append(out, p)
		}
	}
	return out
}

// Run implements scheduled.Direct. It fails on an audit error and on a failed publication of the
// decision issue; a repo without a logbook, an unmeasured report, no candidate or no forge is a
// quiet no-op.
func (*Job) Run(ctx context.Context, _ *sql.DB, env scheduled.Env) error {
	if !logbookExists(env.Repo.Dir) {
		return nil
	}
	rep, err := build(env.Repo.Dir, coconut.Options{Forge: env.Forge, Ctx: ctx}, env.Now)
	if err != nil {
		return fmt.Errorf("coconut-audit: %w", err)
	}
	if rep.Unmeasured != "" || len(candidates(rep)) == 0 || env.Forge == nil {
		return nil
	}
	fresh, err := newCandidates(ctx, env, rep)
	if err != nil || len(fresh) == 0 {
		return err
	}
	return publish(ctx, env, rep, fresh)
}
