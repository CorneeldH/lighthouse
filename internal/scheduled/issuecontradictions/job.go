// Package issuecontradictions is the scheduled job issue-contradictions: a weekly, unattended
// model run that reads the open issues and reports the contradictions between them that the
// fixed rules of package contradiction cannot see, in one decision issue. It reports only: no
// write call reaches a controlled issue. This file holds the registration, the gate and the
// launch.
package issuecontradictions

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Name is the job name a [[schedule]] block names in `job`.
const Name = "issue-contradictions"

const (
	// corpusPath is where Stage writes the open issues for the agent.
	corpusPath = ".lighthouse/run/issue-contradictions-corpus.json"
	// resultPath is the one file the agent writes.
	resultPath = "issue-contradictions-result.json"
)

func init() { scheduled.Register(New()) }

// Job is the issue-contradictions job. The registered instance has no params: Configure returns
// the instance for one schedule.
type Job struct {
	cfg   config
	bound bool
}

var (
	_ scheduled.Job          = (*Job)(nil)
	_ scheduled.Configurable = (*Job)(nil)
)

// New returns the unconfigured job, as the registry holds it.
func New() scheduled.Job { return &Job{cfg: defaults()} }

// Configure implements scheduled.Configurable: it validates the params of s.
func (j *Job) Configure(s repoconfig.Schedule) (scheduled.Job, error) {
	c, err := parse(s.Params)
	if err != nil {
		return nil, err
	}
	return &Job{cfg: c, bound: true}, nil
}

// Name implements scheduled.Job.
func (*Job) Name() string { return Name }

var (
	errUnbound = errors.New("issuecontradictions: job is not configured for a schedule (scheduled.Bind)")
	// errNotYet fails a run of a step that is not built yet, so nothing is published half.
	errNotYet = errors.New("issuecontradictions: this step is not implemented yet")
)

// skipUnchanged is the skip of a slot whose open issues have the fingerprint of the last round.
const skipUnchanged = "no issue changed since the last round"

// runIDLayout is the time layout of a run id after "contradictions-".
const runIDLayout = "20060102T1504"

func runIDAt(t time.Time) string { return "contradictions-" + t.UTC().Format(runIDLayout) }

// Gate implements scheduled.Job: it lists the open issues (no model), and skips when their
// fingerprint equals the one of the last round. That one is in the marker of the open decision
// issue; without an open decision issue it is the Head of the last done run of this schedule, so
// a failed run measures again the next week. Every failure is an error, never a skip: the tick
// then keeps the slot and the next tick tries again.
func (j *Job) Gate(ctx context.Context, env scheduled.Env) (scheduled.Verdict, error) {
	if !j.bound {
		return scheduled.Verdict{}, errUnbound
	}
	if env.Forge == nil {
		return scheduled.Verdict{}, fmt.Errorf("%s: the repo has no forge", Name)
	}
	label := env.Repo.Labels.NeedsSession
	if label == "" {
		return scheduled.Verdict{}, fmt.Errorf("%s: labels.needs_session is not set", Name)
	}
	issues, err := env.Forge.ListIssues(ctx, forge.IssueFilter{State: "open"})
	if err != nil {
		return scheduled.Verdict{}, fmt.Errorf("%s: list open issues: %w", Name, err)
	}
	fp := Fingerprint(issues)
	open, err := scheduled.FindDecisionIssue(ctx, env.Forge, Name, label, "open")
	if err != nil {
		return scheduled.Verdict{}, fmt.Errorf("%s: %w", Name, err)
	}
	last := lastDone(env).Head
	if len(open) > 0 {
		m, _ := scheduled.ParseMarker(open[0].Body)
		last = m.Fingerprint
	}
	if last == fp {
		return scheduled.Verdict{Skip: skipUnchanged}, nil
	}
	return scheduled.Verdict{RunID: runIDAt(env.Now), Head: fp}, nil
}

// lastDone is the verdict of the last done run of the schedule in env.History, as its Record
// keeps it. An open run, a failed one, another schedule's and a row that does not decode do not
// count.
func lastDone(env scheduled.Env) scheduled.Verdict {
	var last scheduled.Verdict
	for _, row := range env.History {
		if row.Open || row.Schedule != env.Schedule.Name || row.Outcome != runs.Done {
			continue
		}
		if rec, err := scheduled.DecodeRecord(row.Verdict); err == nil {
			last = rec.Verdict
		}
	}
	return last
}

// Launch implements scheduled.Job.
func (j *Job) Launch(scheduled.Verdict, scheduled.Env) (scheduled.LaunchPlan, error) {
	if !j.bound {
		return scheduled.LaunchPlan{}, errUnbound
	}
	return scheduled.LaunchPlan{
		Command:      j.cfg.command + " --corpus " + corpusPath + " --out " + resultPath,
		Instructions: instructions,
		Tools:        slices.Clone(j.cfg.tools),
		MaxRuntime:   j.cfg.maxRuntime,
	}, nil
}

const instructions = "You are running unattended from a schedule. There is no human to answer questions: ask none.\n" +
	"Read the issues only from the corpus file you get with --corpus (`" + corpusPath + "`), not from the forge.\n" +
	"Write exactly one file, at the path you get with --out (`" + resultPath + "`). Create no issues, " +
	"change no issue, label or relation: report only. " +
	"Do NOT create a git commit and do NOT push: the controller checks the result and publishes it itself.\n" +
	"A file anywhere else, or a symlink, fails the run.\n"

// Stage implements scheduled.Job. Not built yet: the run fails before the agent starts.
func (j *Job) Stage(context.Context, scheduled.Env, scheduled.Verdict) error {
	if !j.bound {
		return errUnbound
	}
	return errNotYet
}

// Cleanup implements scheduled.Job. Not built yet.
func (j *Job) Cleanup(context.Context, scheduled.Env, string) error {
	if !j.bound {
		return errUnbound
	}
	return errNotYet
}

// Allowed implements scheduled.Job: the run may write the result file and nothing else.
func (*Job) Allowed(path string) bool { return path == resultPath }

// Check implements scheduled.Job. Not built yet: no result passes.
func (j *Job) Check(context.Context, scheduled.Env, string) error {
	if !j.bound {
		return errUnbound
	}
	return errNotYet
}

// Finish implements scheduled.Job. Not built yet: nothing is published.
func (j *Job) Finish(context.Context, scheduled.Env, string, scheduled.Verdict) error {
	if !j.bound {
		return errUnbound
	}
	return errNotYet
}
