package server

import (
	"context"
	"errors"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/telemetry/report"
)

// TelemetryReader serves the telemetry reports; report.Reader is the production one.
type TelemetryReader = report.Source

// telemetryFilter is the filter set every comparison endpoint takes.
type telemetryFilter struct {
	Repo    string `query:"repo" doc:"repository slug owner/name; empty is every repo"`
	Route   string `query:"route" doc:"triage route"`
	Size    string `query:"size" doc:"plan size class"`
	PRSize  string `query:"pr_size" doc:"PR size class"`
	Area    string `query:"area" doc:"area label"`
	Model   string `query:"model" doc:"dominant model"`
	Harness string `query:"harness" doc:"harness"`
}

func (f telemetryFilter) filter() report.Filter {
	return report.Filter{Repo: f.Repo, Route: f.Route, Size: f.Size, PRSize: f.PRSize,
		Area: f.Area, Model: f.Model, Harness: f.Harness}
}

type telemetryRepo struct {
	Repo string `query:"repo" doc:"repository slug owner/name; empty is every repo"`
}

// telemetryTrajectoriesInput repeats the fields of telemetryFilter: huma skips an
// unexported embedded struct.
type telemetryTrajectoriesInput struct {
	Repo      string `query:"repo" doc:"repository slug owner/name; empty is every repo"`
	Route     string `query:"route" doc:"triage route"`
	Size      string `query:"size" doc:"plan size class"`
	PRSize    string `query:"pr_size" doc:"PR size class"`
	Area      string `query:"area" doc:"area label"`
	Model     string `query:"model" doc:"dominant model"`
	Harness   string `query:"harness" doc:"harness"`
	Component string `query:"component" doc:"keep only trajectories in which this component ran"`
}

type telemetryDetailInput struct {
	ID int64 `path:"id" doc:"trajectory id"`
}

type telemetryComponentsOutput struct{ Body report.ComponentsReport }

type telemetryTimelineOutput struct{ Body report.TimelineReport }

type telemetryTrajectoriesOutput struct {
	Body struct {
		Trajectories []report.ListRow `json:"trajectories"`
	}
}

type telemetryDetailOutput struct{ Body report.Detail }

type telemetryCoverageOutput struct{ Body report.CoverageReport }

// registerTelemetry adds the read-only telemetry endpoints. A read error is a 500; an
// unknown trajectory a 404.
func registerTelemetry(api huma.API, r TelemetryReader) {
	readErr := func(err error) error {
		if errors.Is(err, report.ErrTrajectoryNotFound) {
			return huma.Error404NotFound(err.Error())
		}
		return huma.Error500InternalServerError(err.Error())
	}

	huma.Get(api, "/api/telemetry/components", func(ctx context.Context, in *telemetryFilter) (*telemetryComponentsOutput, error) {
		rep, err := report.ComponentsView(ctx, r, in.filter())
		if err != nil {
			return nil, readErr(err)
		}
		return &telemetryComponentsOutput{Body: rep}, nil
	}, func(op *huma.Operation) { op.OperationID = "get-telemetry-components" })

	huma.Get(api, "/api/telemetry/timeline", func(ctx context.Context, in *telemetryRepo) (*telemetryTimelineOutput, error) {
		rep, err := report.TimelineView(ctx, r, in.Repo)
		if err != nil {
			return nil, readErr(err)
		}
		return &telemetryTimelineOutput{Body: rep}, nil
	}, func(op *huma.Operation) { op.OperationID = "get-telemetry-timeline" })

	huma.Get(api, "/api/telemetry/trajectories", func(ctx context.Context, in *telemetryTrajectoriesInput) (*telemetryTrajectoriesOutput, error) {
		f := report.Filter{Repo: in.Repo, Route: in.Route, Size: in.Size, PRSize: in.PRSize,
			Area: in.Area, Model: in.Model, Harness: in.Harness, Component: in.Component}
		v, err := report.TrajectoriesView(ctx, r, f)
		if err != nil {
			return nil, readErr(err)
		}
		out := &telemetryTrajectoriesOutput{}
		out.Body.Trajectories = v.Trajectories
		return out, nil
	}, func(op *huma.Operation) { op.OperationID = "get-telemetry-trajectories" })

	huma.Get(api, "/api/telemetry/trajectories/{id}", func(ctx context.Context, in *telemetryDetailInput) (*telemetryDetailOutput, error) {
		d, err := report.TrajectoryView(ctx, r, in.ID)
		if err != nil {
			return nil, readErr(err)
		}
		return &telemetryDetailOutput{Body: d}, nil
	}, func(op *huma.Operation) { op.OperationID = "get-telemetry-trajectory" })

	huma.Get(api, "/api/telemetry/coverage", func(ctx context.Context, in *telemetryRepo) (*telemetryCoverageOutput, error) {
		rep, err := report.CoverageView(ctx, r, in.Repo)
		if err != nil {
			return nil, readErr(err)
		}
		return &telemetryCoverageOutput{Body: rep}, nil
	}, func(op *huma.Operation) { op.OperationID = "get-telemetry-coverage" })
}
