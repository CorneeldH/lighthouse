package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/runs"
)

// ErrUnknownRepo refuses a mark for a repo the server does not serve.
var ErrUnknownRepo = errors.New("server: repo is not served")

// ScheduledFailures is the list of unseen failed scheduled runs; never nil.
type ScheduledFailures struct {
	Failures []runs.Failure `json:"failures"`
}

// ScheduledSeenRequest marks the failures of one schedule as seen, through the ended_at of one.
type ScheduledSeenRequest struct {
	Repo     string `json:"repo" minLength:"1"`
	Schedule string `json:"schedule" minLength:"1"`
	Through  string `json:"through" format:"date-time" doc:"ended_at of the last failure to mark, RFC 3339"`
}

type scheduledSeenInput struct {
	Body ScheduledSeenRequest
}

// Resolve refuses a cross-origin or non-JSON request; see jsonSameOrigin.
func (in *scheduledSeenInput) Resolve(ctx huma.Context) []error { return jsonSameOrigin(ctx) }

type scheduledOutput struct {
	Body ScheduledFailures
}

// scheduledBody wraps list, nil as an empty list.
func scheduledBody(list []runs.Failure) *scheduledOutput {
	if list == nil {
		list = []runs.Failure{}
	}
	return &scheduledOutput{Body: ScheduledFailures{Failures: list}}
}

// registerScheduled adds the endpoints that list the unseen failed scheduled runs and mark them
// seen. A mark refused by ErrUnknownRepo or runs.ErrNotAFailure is 422 and changes nothing.
func registerScheduled(api huma.API, list func(context.Context) ([]runs.Failure, error),
	mark func(ctx context.Context, repo, schedule, through string) ([]runs.Failure, error)) {
	huma.Get(api, "/api/scheduled/failures", func(ctx context.Context, _ *struct{}) (*scheduledOutput, error) {
		l, err := list(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError(err.Error())
		}
		return scheduledBody(l), nil
	}, func(op *huma.Operation) { op.OperationID = "get-scheduled-failures" })

	huma.Register(api, huma.Operation{
		OperationID: "post-scheduled-seen",
		Method:      http.MethodPost,
		Path:        "/api/scheduled/seen",
		Errors:      []int{403, 415, 422, 500},
	}, func(ctx context.Context, in *scheduledSeenInput) (*scheduledOutput, error) {
		l, err := mark(ctx, in.Body.Repo, in.Body.Schedule, in.Body.Through)
		switch {
		case errors.Is(err, ErrUnknownRepo), errors.Is(err, runs.ErrNotAFailure):
			return nil, huma.Error422UnprocessableEntity(err.Error())
		case err != nil:
			return nil, huma.Error500InternalServerError(err.Error())
		}
		return scheduledBody(l), nil
	})
}
