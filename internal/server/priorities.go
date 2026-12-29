package server

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/priorities"
)

type prioritiesInput struct {
	Repos  string `query:"repos" doc:"Comma-separated repo slugs to read; absent or empty is every repo, none is no repo. An unknown slug is ignored."`
	Hidden string `query:"hidden" doc:"Comma-separated repo slugs to leave out of repos, so a new repo shows. An unknown slug is ignored."`
}

type prioritiesOutput struct {
	Body priorities.Result
}

// registerPriorities adds the endpoint that serves the prioritisation lists of the repos asked
// for and, next to them, the runs the view marks beside an issue. It reads only what cache holds
// and never waits for the forge: a repo that fails is a failed source, not a 502. Without a
// configured repo it is 503; the runs come from the local tick state, so a failed read of those
// is a 500.
func registerPriorities(api huma.API, cache *RepoCache,
	runs func(context.Context) ([]dispatch.RunView, []dispatch.DeferredView, []dispatch.WaitingView, error)) {
	huma.Get(api, "/api/priorities", func(ctx context.Context, in *prioritiesInput) (*prioritiesOutput, error) {
		if !cache.configured() {
			return nil, forgeError(forge.ErrNotConfigured)
		}
		repos, _, sources := cache.read(priorities.ForPriorities, visibleRepos(in.Hidden, askedRepos(in.Repos, cache.Slugs())))
		res, err := priorities.WithRuns(ctx, repos, sources, func(ctx context.Context) ([]priorities.Run, []priorities.Waiting, error) {
			views, _, waiting, err := runs(ctx)
			return dispatch.PriorityRuns(views), dispatch.PriorityWaiting(waiting), err
		})
		if err != nil { // only a *priorities.RunsError
			return nil, huma.Error500InternalServerError(err.Error())
		}
		return &prioritiesOutput{Body: res}, nil
	}, func(op *huma.Operation) { op.OperationID = "get-priorities" })
}
