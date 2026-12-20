package server

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/CorneeldH/lighthouse/internal/hubsync"
)

const hubIngestPath = "/api/hub/ingest"

type hubIngestOutput struct{ Body hubsync.Response }

type hubLevelInput struct {
	Repo string `query:"repo" required:"true" doc:"slug of the repo, owner/name"`
}

type hubLevelOutput struct{ Body hubsync.HubLevelReport }

// registerHub adds the hub endpoints whose Dep is set.
func registerHub(api huma.API, d Deps) {
	if d.HubIngest != nil {
		registerHubIngest(api, d.HubIngest)
	}
	if d.HubLevel != nil {
		registerHubLevel(api, d.HubLevel)
	}
}

// registerHubIngest adds POST /api/hub/ingest. The input has no Body or RawBody, so huma never
// reads the request body: a middleware hands the raw request and writer to the ingest handler,
// which enforces MaxRequestBytes itself and writes the status and the body. The handler below
// never runs; it exists so the operation is in the OpenAPI description.
func registerHubIngest(api huma.API, ingest http.Handler) {
	huma.Register(api, huma.Operation{
		OperationID: "post-hub-ingest",
		Method:      http.MethodPost,
		Path:        hubIngestPath,
		Summary:     "Receive the records of a work machine (machine to machine, bearer token)",
		Middlewares: huma.Middlewares{func(ctx huma.Context, _ func(huma.Context)) {
			r, w := humago.Unwrap(ctx)
			ingest.ServeHTTP(w, r)
		}},
	}, func(context.Context, *struct{}) (*hubIngestOutput, error) {
		return &hubIngestOutput{}, nil
	})
}

// registerHubLevel adds GET /api/hub/level?repo=: the level log counts of one repo per machine.
func registerHubLevel(api huma.API, level func(context.Context, string) (hubsync.HubLevelReport, error)) {
	huma.Get(api, "/api/hub/level", func(ctx context.Context, in *hubLevelInput) (*hubLevelOutput, error) {
		rep, err := level(ctx, in.Repo)
		if err != nil {
			return nil, huma.Error500InternalServerError("cannot read the level log")
		}
		return &hubLevelOutput{Body: rep}, nil
	}, func(op *huma.Operation) { op.OperationID = "get-hub-level" })
}
