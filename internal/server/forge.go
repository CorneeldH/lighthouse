package server

import (
	"context"
	"errors"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

type questionsOutput struct {
	Body overview.QuestionsBody
}

type returnedOutput struct {
	Body overview.ReturnedBody
}

type cleanupOutput struct {
	Body struct {
		Cleanup []workplace.Leftover `json:"cleanup"`
	}
}

// registerCleanup adds the endpoint that lists the workspaces cleanup left behind.
func registerCleanup(api huma.API, leftovers func(context.Context) ([]workplace.Leftover, error)) {
	huma.Get(api, "/api/cleanup", func(ctx context.Context, _ *struct{}) (*cleanupOutput, error) {
		list, err := leftovers(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError(err.Error())
		}
		out := &cleanupOutput{}
		out.Body = struct {
			Cleanup []workplace.Leftover `json:"cleanup"`
		}(workplace.NewCleanupDoc(list))
		return out, nil
	}, func(op *huma.Operation) { op.OperationID = "get-cleanup" })
}

// RunsMeta is the host configuration /api/runs repeats for the page.
type RunsMeta struct {
	WorkspaceURL string // kenn-forge base URL without a trailing slash; "" when unset
	Night        string // night window as "HH:MM-HH:MM"
}

type runsOutput struct {
	Body struct {
		Runs         []dispatch.RunView      `json:"runs"`
		Deferred     []dispatch.DeferredView `json:"deferred"`
		Waiting      []dispatch.WaitingView  `json:"waiting"`
		WorkspaceURL string                  `json:"workspace_url"`
		Night        string                  `json:"night"`
	}
}

// registerRuns adds the endpoint that lists the open and parked runs and the deferred starts,
// as the last tick wrote them.
func registerRuns(api huma.API, list func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error), meta RunsMeta) {
	huma.Get(api, "/api/runs", func(ctx context.Context, _ *struct{}) (*runsOutput, error) {
		runViews, deferred, waiting, err := list(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError(err.Error())
		}
		out := &runsOutput{}
		out.Body = struct {
			Runs         []dispatch.RunView      `json:"runs"`
			Deferred     []dispatch.DeferredView `json:"deferred"`
			Waiting      []dispatch.WaitingView  `json:"waiting"`
			WorkspaceURL string                  `json:"workspace_url"`
			Night        string                  `json:"night"`
		}(dispatch.NewRunsDoc(runViews, deferred, waiting, meta.WorkspaceURL, meta.Night))
		return out, nil
	}, func(op *huma.Operation) { op.OperationID = "get-runs" })
}

// registerForge adds the endpoints that serve the forge overview read returns.
func registerForge(api huma.API, read func(context.Context) (overview.Overview, error)) {
	huma.Get(api, "/api/questions", func(ctx context.Context, _ *struct{}) (*questionsOutput, error) {
		o, err := read(ctx)
		if err != nil {
			return nil, forgeError(err)
		}
		out := &questionsOutput{}
		out.Body = overview.QuestionsOf(o)
		return out, nil
	}, func(op *huma.Operation) { op.OperationID = "get-questions" })

	huma.Get(api, "/api/returned", func(ctx context.Context, _ *struct{}) (*returnedOutput, error) {
		o, err := read(ctx)
		if err != nil {
			return nil, forgeError(err)
		}
		out := &returnedOutput{}
		out.Body = overview.ReturnedOf(o)
		return out, nil
	}, func(op *huma.Operation) { op.OperationID = "get-returned" })
}

// forgeError maps a failed build to 503 when the forge is not configured, 502 otherwise.
func forgeError(err error) error {
	if errors.Is(err, forge.ErrNotConfigured) {
		return huma.Error503ServiceUnavailable(err.Error())
	}
	return huma.Error502BadGateway(err.Error())
}
