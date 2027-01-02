// Package citestduration is the scheduled job ci-test-duration: per served repo it reads the
// durations of the CI test jobs and opens one issue (marker on line 1, label ci-test-duration)
// for every job whose median duration is over ci.test_duration_warn_minutes. It runs in the
// controller's process, without an agent (scheduled.Direct), and never touches checks or the board.
package citestduration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	lhconfig "github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Name is the job name a [[schedule]] block names in `job`.
const Name = "ci-test-duration"

// Label is the label of every duration issue.
const Label = "ci-test-duration"

const labelColor = "fbca04"

// WarnMinutesKey is the config key (named here so the site-map `readers` check finds the reader) with the minutes a test job may take, or "inf" for no limit.
const WarnMinutesKey = "ci.test_duration_warn_minutes"

// JobNamesKey is the config key (named here for the same `readers` check) with the names of the CI jobs that count as test jobs.
const JobNamesKey = "ci.test_job_names"

func init() { scheduled.Register(New()) }

// Job is the ci-test-duration job.
type Job struct{}

var _ scheduled.Direct = (*Job)(nil)

// New returns the job, as the registry holds it.
func New() scheduled.Job { return &Job{} }

var errInAgent = errors.New("ci-test-duration: runs in process (scheduled.Direct); it has no workplace")

// settings is the configuration of one run.
type settings struct {
	Threshold time.Duration
	Names     []string
	Off       bool
}

func loadSettings(env scheduled.Env) (settings, error) {
	c, err := lhconfig.Load(filepath.Join(env.Repo.Dir, "lighthouse.toml"))
	if err != nil {
		return settings{}, fmt.Errorf("ci-test-duration: lighthouse.toml: %w", err)
	}
	mins, off, err := lhconfig.WarnMinutes(c)
	if err != nil {
		return settings{}, fmt.Errorf("ci-test-duration: %w", err)
	}
	names, err := lhconfig.TestJobNames(c)
	if err != nil {
		return settings{}, fmt.Errorf("ci-test-duration: %w", err)
	}
	return settings{Threshold: time.Duration(mins * float64(time.Minute)), Names: names, Off: off}, nil
}

// Name implements scheduled.Job.
func (*Job) Name() string { return Name }

// Gate implements scheduled.Job: a slot runs unless monitoring is off or the forge cannot say.
func (*Job) Gate(_ context.Context, env scheduled.Env) (scheduled.Verdict, error) {
	if env.Forge == nil {
		return scheduled.Verdict{}, errors.New("ci-test-duration: no forge")
	}
	if env.Forge.Kind() == "gitlab" {
		return scheduled.Verdict{Skip: "no job durations on gitlab"}, nil
	}
	s, err := loadSettings(env)
	if err != nil {
		return scheduled.Verdict{}, err
	}
	if s.Off {
		return scheduled.Verdict{Skip: "monitoring off (inf)"}, nil
	}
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

// Run implements scheduled.Direct. Every failure is collected and returned.
func (*Job) Run(ctx context.Context, _ *sql.DB, env scheduled.Env) error {
	if env.Forge == nil {
		return errors.New("ci-test-duration: no forge")
	}
	if env.Forge.Kind() == "gitlab" {
		return nil
	}
	s, err := loadSettings(env)
	if err != nil || s.Off {
		return err
	}
	selected, err := newSelector(env.Repo.Dir, s.Names)
	var errs []error
	if err != nil {
		errs = append(errs, fmt.Errorf("ci-test-duration: %w", err))
	}
	over, err := measure(ctx, env.Forge, env.Repo.DefaultBranch, selected, s.Threshold)
	if err != nil {
		return errors.Join(append(errs, fmt.Errorf("ci-test-duration: job runs: %w", err))...)
	}
	if len(over) == 0 {
		return errors.Join(errs...)
	}
	return errors.Join(append(errs, reportAll(ctx, env, over, s.Threshold))...)
}

// reportAll writes the issue of every overrun; an error in one does not stop the others.
func reportAll(ctx context.Context, env scheduled.Env, over []overrun, threshold time.Duration) error {
	open, err := scheduled.FindDecisionIssue(ctx, env.Forge, Name, Label, "open")
	if err != nil {
		return err
	}
	if err := ensureLabel(ctx, env.Forge); err != nil {
		return err
	}
	var errs []error
	for _, o := range over {
		errs = append(errs, report(ctx, env, open, o, threshold)...)
	}
	return errors.Join(errs...)
}

// report writes the issue of one overrun: an update of the open issue of the job, or a new one.
func report(ctx context.Context, env scheduled.Env, open []forge.Issue, o overrun, threshold time.Duration) []error {
	var errs []error
	slow, err := slowest(ctx, env.Forge, o.Newest.Job)
	if err != nil {
		errs = append(errs, fmt.Errorf("%s: job log: %w", o.Name, err))
	}
	title, text := issueText(env.Repo.Language, o, threshold, slow)
	body := Marker{Kind: Name, Version: markerVersion, Job: o.Name}.String() + "\n\n" + text
	idx := slices.IndexFunc(open, func(is forge.Issue) bool {
		m, ok := ParseMarker(is.Body)
		return ok && m.Job == o.Name
	})
	if idx >= 0 {
		_, err = env.Forge.EditIssue(ctx, open[idx].Number, forge.IssueEdit{Title: &title, Body: &body})
	} else {
		_, err = env.Forge.CreateIssue(ctx, forge.NewIssue{Title: title, Body: body, Labels: []string{Label}})
	}
	if err != nil {
		errs = append(errs, fmt.Errorf("%s: write issue: %w", o.Name, err))
	}
	return errs
}

// slowest reads the slowest tests from the log of job; none is no error.
func slowest(ctx context.Context, f forge.Forge, job int64) ([]string, error) {
	log, err := f.JobLog(ctx, job)
	if errors.Is(err, forge.ErrNoJobLog) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ParseSlowest(log, 5), nil
}

func ensureLabel(ctx context.Context, f forge.Forge) error {
	labels, err := f.Labels(ctx)
	if err != nil {
		return fmt.Errorf("list labels: %w", err)
	}
	if slices.Contains(labels, Label) {
		return nil
	}
	if err := f.CreateLabel(ctx, Label, labelColor); err != nil {
		return fmt.Errorf("create label %s: %w", Label, err)
	}
	return nil
}
