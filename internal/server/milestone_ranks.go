package server

import (
	"context"
	"errors"
	"mime"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/priorities"
)

// The rank types live in priorities; the aliases keep the OpenAPI schema names.
type (
	RankChange   = priorities.RankChange
	RanksRequest = priorities.RanksRequest
	RanksResult  = priorities.RanksResult
)

type ranksInput struct {
	Body RanksRequest
}

// Resolve refuses a cross-origin or non-JSON request; see jsonSameOrigin.
func (in *ranksInput) Resolve(ctx huma.Context) []error { return jsonSameOrigin(ctx) }

// jsonSameOrigin is the guard of every writing endpoint: it refuses a body that is not
// application/json, which huma would otherwise assume when Content-Type is missing (415), and a
// request whose Origin is not the Host it was sent to (403).
func jsonSameOrigin(ctx huma.Context) []error {
	var errs []error
	mt, _, err := mime.ParseMediaType(ctx.Header("Content-Type"))
	if err != nil || mt != "application/json" {
		errs = append(errs, huma.Error415UnsupportedMediaType("body must be application/json"))
	}
	r := &http.Request{Host: ctx.Host(), Header: http.Header{}}
	r.Header.Set("Origin", ctx.Header("Origin"))
	if !sameOrigin(r) {
		errs = append(errs, huma.Error403Forbidden("Origin does not match Host"))
	}
	return errs
}

type ranksOutput struct {
	Body RanksResult
}

// registerMilestoneRanks adds the endpoint that writes the `Priority: N` line of milestones
// on the forge of one repo. It reads every milestone fresh and writes nothing when one rank
// differs from its From (409); it patches the cached planning of that repo alone (patch) after
// every write and on a 409, so the page shows what the forge holds without waiting for a build.
func registerMilestoneRanks(api huma.API, forges map[string]forge.Forge,
	patch func(slug string, fn func(priorities.Repo) priorities.Repo) bool) {
	huma.Register(api, huma.Operation{
		OperationID: "post-milestone-ranks",
		Method:      http.MethodPost,
		Path:        "/api/priorities/milestone-ranks",
		Errors:      []int{403, 404, 409, 415, 502, 503},
	}, func(ctx context.Context, in *ranksInput) (*ranksOutput, error) {
		res, err := priorities.Rank(ctx, forges, in.Body, priorities.RepoPatch(in.Body.Repo, patch))
		if err != nil {
			return nil, rankHTTPError(err)
		}
		return &ranksOutput{Body: res}, nil
	})
}

// rankHTTPError maps the errors of priorities.Rank to the status they have always had.
func rankHTTPError(err error) error {
	var stale *priorities.StaleError
	var werr *priorities.WriteError
	switch {
	case errors.Is(err, priorities.ErrUnknownRepo):
		return huma.Error404NotFound(err.Error())
	case errors.As(err, &stale):
		return huma.Error409Conflict(err.Error())
	case errors.As(err, &werr):
		status := http.StatusBadGateway
		if errors.Is(err, forge.ErrNotConfigured) {
			status = http.StatusServiceUnavailable
		}
		return huma.NewError(status, err.Error())
	}
	return forgeError(err)
}
