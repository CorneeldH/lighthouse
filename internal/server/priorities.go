package server

import (
	"context"
	"errors"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/priorities"
)

type prioritiesOutput struct {
	Body priorities.Result
}

// registerPriorities adds the endpoint that serves the prioritisation lists and, next to
// them, the runs the view marks beside an issue. A failed build maps as forgeError does and
// touches no other endpoint; the runs come from the local tick state, so a failed read of
// those is a 500.
func registerPriorities(api huma.API, read func(context.Context) ([]priorities.Repo, error),
	runs func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, error)) {
	huma.Get(api, "/api/priorities", func(ctx context.Context, _ *struct{}) (*prioritiesOutput, error) {
		res, err := priorities.Load(ctx, read, func(ctx context.Context) ([]priorities.Run, error) {
			views, _, err := runs(ctx)
			return dispatch.PriorityRuns(views), err
		})
		var runsErr *priorities.RunsError
		if errors.As(err, &runsErr) {
			return nil, huma.Error500InternalServerError(err.Error())
		}
		if err != nil {
			return nil, forgeError(err)
		}
		out := &prioritiesOutput{Body: res}
		return out, nil
	}, func(op *huma.Operation) { op.OperationID = "get-priorities" })
}
