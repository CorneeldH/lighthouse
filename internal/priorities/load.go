package priorities

import "context"

// RunsError marks a failed read of the runs, as opposed to a failed read of the repos.
type RunsError struct{ Err error }

func (e *RunsError) Error() string { return e.Err.Error() }
func (e *RunsError) Unwrap() error { return e.Err }

// Load reads the repos and then the runs and joins them into a Result whose lists are never
// nil. An error from read is returned unchanged; an error from runs is wrapped in *RunsError.
func Load(ctx context.Context, read func(context.Context) ([]Repo, error),
	runs func(context.Context) ([]Run, []Waiting, error)) (Result, error) {
	repos, err := read(ctx)
	if err != nil {
		return Result{}, err
	}
	return WithRuns(ctx, repos, nil, runs)
}

// WithRuns reads the runs and joins them with repos and sources, which are already there, into
// a Result whose lists are never nil. An error from runs is wrapped in *RunsError.
func WithRuns(ctx context.Context, repos []Repo, sources []SourceStatus,
	runs func(context.Context) ([]Run, []Waiting, error)) (Result, error) {
	rs, waiting, err := runs(ctx)
	if err != nil {
		return Result{}, &RunsError{Err: err}
	}
	if repos == nil {
		repos = []Repo{}
	}
	if rs == nil {
		rs = []Run{}
	}
	if waiting == nil {
		waiting = []Waiting{}
	}
	if sources == nil {
		sources = []SourceStatus{}
	}
	return Result{Repos: repos, Runs: rs, Waiting: waiting, Sources: sources}, nil
}
