package report

import (
	"context"
	"errors"
)

// Source serves the telemetry reports; Reader is the production one.
type Source interface {
	Components(ctx context.Context, f Filter) (ComponentsReport, error)
	Timeline(ctx context.Context, f Filter) (TimelineReport, error)
	Trajectories(ctx context.Context, f Filter) ([]ListRow, error)
	// Detail is false when trajectory id does not exist.
	Detail(ctx context.Context, id int64) (Detail, bool, error)
	Coverage(ctx context.Context, repo string) (CoverageReport, error)
}

// TrajectoriesReport is the list of trajectories as the endpoint and the CLI show it.
type TrajectoriesReport struct {
	Trajectories []ListRow `json:"trajectories"`
}

// ErrTrajectoryNotFound is returned by TrajectoryView when the id does not exist.
var ErrTrajectoryNotFound = errors.New("no trajectory with this id")

// orEmpty returns s, or an empty slice when s is nil, so JSON shows [] and never null.
func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// ComponentsView reads the components report with every list non-nil.
func ComponentsView(ctx context.Context, s Source, f Filter) (ComponentsReport, error) {
	rep, err := s.Components(ctx, f)
	if err != nil {
		return ComponentsReport{}, err
	}
	rep.Blocks = orEmpty(rep.Blocks)
	o := &rep.Options
	o.Repos, o.Routes, o.Sizes, o.PRSizes = orEmpty(o.Repos), orEmpty(o.Routes), orEmpty(o.Sizes), orEmpty(o.PRSizes)
	o.Areas, o.Models, o.Harnesses = orEmpty(o.Areas), orEmpty(o.Models), orEmpty(o.Harnesses)
	return rep, nil
}

// TimelineView reads the timeline of one repo with every list non-nil.
func TimelineView(ctx context.Context, s Source, repo string) (TimelineReport, error) {
	rep, err := s.Timeline(ctx, Filter{Repo: repo})
	if err != nil {
		return TimelineReport{}, err
	}
	rep.Weeks, rep.Markers = orEmpty(rep.Weeks), orEmpty(rep.Markers)
	return rep, nil
}

// TrajectoriesView reads the trajectory list with every list non-nil.
func TrajectoriesView(ctx context.Context, s Source, f Filter) (TrajectoriesReport, error) {
	rows, err := s.Trajectories(ctx, f)
	if err != nil {
		return TrajectoriesReport{}, err
	}
	out := TrajectoriesReport{Trajectories: orEmpty(rows)}
	for i := range out.Trajectories {
		out.Trajectories[i].Components = orEmpty(out.Trajectories[i].Components)
	}
	return out, nil
}

// TrajectoryView reads one trajectory with every list non-nil and ByCause never nil.
// An unknown id is ErrTrajectoryNotFound.
func TrajectoryView(ctx context.Context, s Source, id int64) (Detail, error) {
	d, ok, err := s.Detail(ctx, id)
	if err != nil {
		return Detail{}, err
	}
	if !ok {
		return Detail{}, ErrTrajectoryNotFound
	}
	d.Runs, d.Sessions, d.Reviews = orEmpty(d.Runs), orEmpty(d.Sessions), orEmpty(d.Reviews)
	d.Findings, d.Recoveries, d.Events = orEmpty(d.Findings), orEmpty(d.Recoveries), orEmpty(d.Events)
	if d.ByCause == nil {
		d.ByCause = map[string]*float64{}
	}
	return d, nil
}

// CoverageView reads the coverage report with every list non-nil.
func CoverageView(ctx context.Context, s Source, repo string) (CoverageReport, error) {
	rep, err := s.Coverage(ctx, repo)
	if err != nil {
		return CoverageReport{}, err
	}
	rep.Lines = orEmpty(rep.Lines)
	return rep, nil
}
