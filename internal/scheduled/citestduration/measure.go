package citestduration

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

const (
	// sampleSize is how many runs per job the forge is asked for.
	sampleSize = 5
	// minRuns is the fewest runs a job needs before its median counts.
	minRuns = 3
)

// median is the middle of d, the mean of the two middle ones for an even count; 0 for none.
func median(d []time.Duration) time.Duration {
	if len(d) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(d))
	mid := len(s) / 2
	if len(s)%2 == 1 {
		return s[mid]
	}
	return (s[mid-1] + s[mid]) / 2
}

// selectJobs groups the runs of the selected jobs by job name, newest first as given. A run without
// a positive duration is no measurement and is dropped.
func selectJobs(runs []forge.JobRun, selected selector) map[string][]forge.JobRun {
	out := map[string][]forge.JobRun{}
	for _, r := range runs {
		if r.Duration > 0 && selected(r) {
			out[r.Name] = append(out[r.Name], r)
		}
	}
	return out
}

// overrun is a job whose median duration is over the threshold.
type overrun struct {
	Name   string
	Median time.Duration
	Runs   int
	Newest forge.JobRun
	// FromPRs says the runs are those of merged pull requests, not of the default branch.
	FromPRs bool
}

// overruns lists, by name, the jobs with at least minRuns runs whose median is strictly over
// threshold.
func overruns(jobs map[string][]forge.JobRun, threshold time.Duration) []overrun {
	var out []overrun
	for name, rs := range jobs {
		if len(rs) < minRuns {
			continue
		}
		ds := make([]time.Duration, len(rs))
		for i, r := range rs {
			ds[i] = r.Duration
		}
		if m := median(ds); m > threshold {
			out = append(out, overrun{Name: name, Median: m, Runs: len(rs), Newest: rs[0]})
		}
	}
	slices.SortFunc(out, func(a, b overrun) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// measure lists the overruns of the selected jobs. A job with fewer than minRuns runs on branch is
// measured on the runs of merged pull requests instead: many jobs run only there. When those cannot
// be read, the overruns on branch are returned next to the error.
func measure(ctx context.Context, f forge.Forge, branch string, selected selector, threshold time.Duration) ([]overrun, error) {
	runs, err := f.JobRuns(ctx, branch, "", sampleSize)
	if err != nil {
		return nil, err
	}
	onBranch := selectJobs(runs, selected)
	over := overruns(onBranch, threshold)
	runs, err = f.JobRuns(ctx, branch, "pull_request", sampleSize)
	if err != nil {
		return over, fmt.Errorf("pull requests: %w", err)
	}
	inPRs := selectJobs(runs, selected)
	maps.DeleteFunc(inPRs, func(name string, _ []forge.JobRun) bool { return len(onBranch[name]) >= minRuns })
	for _, o := range overruns(inPRs, threshold) {
		o.FromPRs = true
		over = append(over, o)
	}
	return over, nil
}
