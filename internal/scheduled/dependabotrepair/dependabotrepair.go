// Package dependabotrepair is the scheduled job dependabot-repair: per served repo it opens one
// issue for every red Dependabot PR (marker on line 1, label dependabot-repair, board status
// Controller) so the controller starts a session that repairs it, keeps the marker on the PR's
// head SHA, and closes the issue when the PR is merged, closed or green. It runs in the
// controller's process and without an agent of its own (scheduled.Direct).
package dependabotrepair

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Name is the job name a [[schedule]] block names in `job`.
const Name = "dependabot-repair"

// Label is the label of every repair issue.
const Label = "dependabot-repair"

const labelColor = "0e8a16"

func init() { scheduled.Register(New()) }

// Job is the dependabot-repair job.
type Job struct{}

var _ scheduled.Direct = (*Job)(nil)

// New returns the job, as the registry holds it.
func New() scheduled.Job { return &Job{} }

var errInAgent = errors.New("dependabot-repair: runs in process (scheduled.Direct); it has no workplace")

// Name implements scheduled.Job.
func (*Job) Name() string { return Name }

// Gate implements scheduled.Job: a slot runs only when a Dependabot PR is red or an issue is
// settled; a failing read is an error, not a skip.
func (*Job) Gate(ctx context.Context, env scheduled.Env) (scheduled.Verdict, error) {
	if env.Forge != nil && env.Forge.Kind() == "gitlab" {
		return scheduled.Verdict{Skip: "no dependabot on gitlab"}, nil
	}
	reds, _, settled, err := survey(ctx, env)
	if err != nil {
		return scheduled.Verdict{}, err
	}
	if len(reds) == 0 && len(settled) == 0 {
		return scheduled.Verdict{Skip: "no red dependabot PR"}, nil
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

// Run implements scheduled.Direct. Every failure is collected and returned; nothing is skipped
// silently.
func (*Job) Run(ctx context.Context, _ *sql.DB, env scheduled.Env) error {
	reds, open, settled, err := survey(ctx, env)
	if err != nil {
		return err
	}
	errs := repairReds(ctx, env, reds, open)
	for _, st := range settled {
		if !openRun(env, st.Issue.Number) {
			errs = append(errs, closeSettled(ctx, env.Forge, env.Repo.Language, st))
		}
	}
	return errors.Join(errs...)
}

// repairReds opens an issue per red PR without one and keeps the issues of the others current.
// A failing label step skips every create, with one error.
func repairReds(ctx context.Context, env scheduled.Env, reds []red, open []forge.Issue) []error {
	byPR := map[int]forge.Issue{}
	for _, is := range open {
		if m, ok := ParseMarker(is.Body); ok {
			byPR[m.PR] = is
		}
	}
	var errs []error
	labelErr, labelDone := error(nil), false
	for _, r := range reds {
		if is, found := byPR[r.Number]; found {
			errs = append(errs, keepCurrent(ctx, env.Forge, is, r)...)
			continue
		}
		if !labelDone {
			labelDone = true
			if labelErr = ensureLabel(ctx, env.Forge); labelErr != nil {
				errs = append(errs, labelErr)
			}
		}
		if labelErr == nil {
			errs = append(errs, create(ctx, env.Forge, env.Repo.Language, r))
		}
	}
	return errs
}

// keepCurrent moves the marker of issue is to the head of r and puts the issue back on the board.
func keepCurrent(ctx context.Context, f forge.Forge, is forge.Issue, r red) []error {
	var errs []error
	if m, _ := ParseMarker(is.Body); m.SHA != r.HeadSHA {
		errs = append(errs, refreshMarker(ctx, f, is, m, r))
	}
	if _, ok, err := f.IssueItem(ctx, is.Number); err != nil {
		errs = append(errs, fmt.Errorf("#%d: board item: %w", is.Number, err))
	} else if !ok {
		errs = append(errs, putOnBoard(ctx, f, is.Number))
	}
	return errs
}

// openRun reports whether a run of issue number is still open in the history.
func openRun(env scheduled.Env, number int) bool {
	return slices.ContainsFunc(env.History, func(r runs.Row) bool { return r.Issue == number && r.Open })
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

// putOnBoard adds issue number to the board at Controller, behind the block gate: with an active
// blocker the item stays on the board without a status, and the error names the blockers for the
// tick's log. A failed board read lets the move through (fail-open).
func putOnBoard(ctx context.Context, f forge.Forge, number int) error {
	item, err := f.AddToBoard(ctx, number)
	if err != nil {
		return fmt.Errorf("#%d: put on the board: %w", number, err)
	}
	if ok, bs, _ := issuestate.MayMoveTo(ctx, f, item, config.ControllerStatusOption); !ok {
		return fmt.Errorf("#%d: not moved to %s: it waits on %s", number, config.ControllerStatusOption, issuestate.BlockerRefs(bs, item.Repo))
	}
	if err := f.SetStatus(ctx, item, config.ControllerStatusOption); err != nil {
		return fmt.Errorf("#%d: put on the board: %w", number, err)
	}
	return nil
}

func create(ctx context.Context, f forge.Forge, language string, r red) error {
	fails, err := failingChecks(ctx, f, r.Number)
	if err != nil {
		return err
	}
	m := Marker{Kind: Name, Version: markerVersion, PR: r.Number, SHA: r.HeadSHA, Ref: r.HeadRef}
	title, text := issueText(language, r, fails)
	is, err := f.CreateIssue(ctx, forge.NewIssue{Title: title, Body: m.String() + "\n\n" + text, Labels: []string{Label}})
	if err != nil {
		return fmt.Errorf("PR #%d: create issue: %w", r.Number, err)
	}
	return putOnBoard(ctx, f, is.Number)
}

// refreshMarker rewrites line 1 of issue is for the new head SHA of r; the rest stays.
func refreshMarker(ctx context.Context, f forge.Forge, is forge.Issue, old Marker, r red) error {
	m := old
	m.SHA = r.HeadSHA
	_, rest, _ := strings.Cut(is.Body, "\n")
	body := m.String() + "\n" + rest
	if _, err := f.EditIssue(ctx, is.Number, forge.IssueEdit{Body: &body}); err != nil {
		return fmt.Errorf("#%d: update marker: %w", is.Number, err)
	}
	return nil
}

func closeSettled(ctx context.Context, f forge.Forge, language string, st settledIssue) error {
	m, _ := ParseMarker(st.Issue.Body)
	if err := f.CloseIssue(ctx, st.Issue.Number, closeComment(language, m.PR, st.State)); err != nil {
		return fmt.Errorf("#%d: close: %w", st.Issue.Number, err)
	}
	return nil
}

// failingChecks names the failing checks of pull request number.
func failingChecks(ctx context.Context, f forge.Forge, number int) ([]string, error) {
	checks, err := f.Checks(ctx, number)
	if err != nil {
		return nil, fmt.Errorf("PR #%d: checks: %w", number, err)
	}
	var names []string
	for _, c := range checks {
		if c.Bucket == "fail" {
			names = append(names, c.Name)
		}
	}
	return names, nil
}
