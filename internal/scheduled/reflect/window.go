package reflect

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

const (
	day         = 24 * time.Hour
	runIDLayout = "20060102T1504"
)

// runIDAt is the id of the run a gate at t starts.
func runIDAt(t time.Time) string { return Name + "-" + t.UTC().Format(runIDLayout) }

// windows are the two starts of the round: newFrom is where what is new begins (the end of the
// last round, between window_min_days and window_max_days back), lookbackFrom is where the older
// context begins (window_max_days back). The end of the last round is the later of the marker
// until of the youngest reflect issue, open or closed, and the window until of the youngest done
// reflect run in env.History: a round that made no issue leaves only the second. Without any
// reflect issue the date of the newest legacy document on origin starts the first round.
func (j *Job) windows(ctx context.Context, env scheduled.Env) (newFrom, lookbackFrom time.Time, err error) {
	issue, found, err := youngestIssue(ctx, env)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	last := lastRunUntil(env)
	if found {
		if m, ok := scheduled.ParseMarker(issue.Body); ok {
			last = laterOf(last, parseDay(m.Until))
		}
	} else if last.IsZero() {
		if last, err = legacyDocDate(ctx, env); err != nil {
			return time.Time{}, time.Time{}, err
		}
	}
	lookbackFrom = env.Now.Add(-time.Duration(j.cfg.windowMax) * day)
	newest := env.Now.Add(-time.Duration(j.cfg.windowMin) * day)
	if last.IsZero() {
		return newest, lookbackFrom, nil
	}
	if clamped := laterOf(last, lookbackFrom); clamped.Before(newest) {
		return clamped, lookbackFrom, nil
	}
	return newest, lookbackFrom, nil
}

func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// parseDay reads a YYYY-MM-DD marker date; the zero time when it is empty or unreadable.
func parseDay(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return time.Time{}
	}
	return d
}

// youngestIssue is the reflect decision issue created last, open or closed.
func youngestIssue(ctx context.Context, env scheduled.Env) (forge.Issue, bool, error) {
	if env.Forge == nil {
		return forge.Issue{}, false, errNoForge
	}
	label := env.Repo.Labels.NeedsSession
	if label == "" {
		return forge.Issue{}, false, errNoLabel
	}
	var best forge.Issue
	found := false
	for _, state := range []string{"open", "closed"} {
		issues, err := scheduled.FindDecisionIssue(ctx, env.Forge, Name, label, state)
		if err != nil {
			return forge.Issue{}, false, fmt.Errorf("%s: %w", Name, err)
		}
		if n := len(issues); n > 0 && (!found || issues[n-1].CreatedAt.After(best.CreatedAt)) {
			best, found = issues[n-1], true
		}
	}
	return best, found, nil
}

// lastRunUntil is the window until of the youngest done run of this schedule; the zero time
// without one.
func lastRunUntil(env scheduled.Env) time.Time {
	var last time.Time
	for _, row := range env.History {
		if row.Open || row.Schedule != env.Schedule.Name || row.Outcome != runs.Done {
			continue
		}
		rec, err := scheduled.DecodeRecord(row.Verdict)
		if err != nil || rec.Verdict.Window == nil {
			continue
		}
		if u, err := time.Parse(time.RFC3339, rec.Verdict.Window.Until); err == nil {
			last = laterOf(last, u)
		}
	}
	return last
}

// legacyDocDate is the date of the newest docs/developer/reflect/<date>-skill-kandidaten.md on
// origin/<default>, the zero time without one.
func legacyDocDate(ctx context.Context, env scheduled.Env) (time.Time, error) {
	branch := env.Repo.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	out, err := git(ctx, env, env.Repo.Dir, "ls-tree", "--name-only", "origin/"+branch, legacyOutputDir+"/")
	if err != nil {
		return time.Time{}, err
	}
	var last time.Time
	for _, name := range strings.Split(out, "\n") {
		if m := docDate.FindStringSubmatch(filepath.Base(strings.TrimSpace(name))); m != nil {
			last = laterOf(last, parseDay(m[1]))
		}
	}
	return last, nil
}

// windowOf is the window of the round: the one the gate recorded in v, else computed anew with
// env.Now as its end. Stage reads findings up to the recorded until, the bound Check holds a new
// lesson to, so a finding indexed between Gate and Stage never reaches the corpus.
func (j *Job) windowOf(ctx context.Context, env scheduled.Env, v scheduled.Verdict) (findingWindow, error) {
	if w := v.Window; w != nil {
		n, errN := time.Parse(time.RFC3339, w.NewFrom)
		l, errL := time.Parse(time.RFC3339, w.LookbackFrom)
		u, errU := time.Parse(time.RFC3339, w.Until)
		if err := errors.Join(errN, errL, errU); err != nil {
			return findingWindow{}, fmt.Errorf("%s: window of the verdict: %w", Name, err)
		}
		return findingWindow{lookback: l, newSince: n, until: u}, nil
	}
	n, l, err := j.windows(ctx, env)
	return findingWindow{lookback: l, newSince: n, until: env.Now}, err
}
