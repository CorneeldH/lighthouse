package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/brakefaults"
)

// BrakeFaults is the list of visible brake faults; never nil.
type BrakeFaults struct {
	Faults []brakefaults.Fault `json:"faults"`
}

// BrakeSeenRequest marks one fault period as seen.
type BrakeSeenRequest struct {
	ID int64 `json:"id" minimum:"1" doc:"id of the fault period to mark"`
}

type brakeSeenInput struct {
	Body BrakeSeenRequest
}

// Resolve refuses a cross-origin or non-JSON request; see jsonSameOrigin.
func (in *brakeSeenInput) Resolve(ctx huma.Context) []error { return jsonSameOrigin(ctx) }

type brakeOutput struct {
	Body BrakeFaults
}

// brakeBody wraps list, nil as an empty list.
func brakeBody(list []brakefaults.Fault) *brakeOutput {
	if list == nil {
		list = []brakefaults.Fault{}
	}
	return &brakeOutput{Body: BrakeFaults{Faults: list}}
}

// registerBrake adds the endpoints that list the visible brake faults and mark one seen. A mark
// refused by brakefaults.ErrStillOpen or brakefaults.ErrUnknown is 422 and changes nothing.
func registerBrake(api huma.API, list func(context.Context) ([]brakefaults.Fault, error),
	mark func(ctx context.Context, id int64) ([]brakefaults.Fault, error)) {
	huma.Get(api, "/api/brake/faults", func(ctx context.Context, _ *struct{}) (*brakeOutput, error) {
		l, err := list(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError(err.Error())
		}
		return brakeBody(l), nil
	}, func(op *huma.Operation) { op.OperationID = "get-brake-faults" })

	huma.Register(api, huma.Operation{
		OperationID: "post-brake-seen",
		Method:      http.MethodPost,
		Path:        "/api/brake/seen",
		Errors:      []int{403, 415, 422, 500},
	}, func(ctx context.Context, in *brakeSeenInput) (*brakeOutput, error) {
		l, err := mark(ctx, in.Body.ID)
		switch {
		case errors.Is(err, brakefaults.ErrStillOpen), errors.Is(err, brakefaults.ErrUnknown):
			return nil, huma.Error422UnprocessableEntity(err.Error())
		case err != nil:
			return nil, huma.Error500InternalServerError(err.Error())
		}
		return brakeBody(l), nil
	})
}
