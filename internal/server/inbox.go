package server

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/inbox"
)

type inboxOutput struct {
	Body inbox.InboxBody
}

// registerInbox adds the endpoint that serves the three inbox groups. A failed read maps as
// forgeError does, a nil read leaves the endpoint out, a nil group is served as [], and it touches no other endpoint.
func registerInbox(api huma.API, read func(context.Context) (inbox.InboxBody, error)) {
	if read == nil {
		return
	}
	huma.Get(api, "/api/inbox", func(ctx context.Context, _ *struct{}) (*inboxOutput, error) {
		body, err := read(ctx)
		if err != nil {
			return nil, forgeError(err)
		}
		if body.NeedsAction == nil {
			body.NeedsAction = []inbox.InboxItem{}
		}
		if body.NeedsSession == nil {
			body.NeedsSession = []inbox.InboxItem{}
		}
		if body.NeedsSessionHidden == nil {
			body.NeedsSessionHidden = []inbox.HiddenCount{}
		}
		if body.EmptyMilestones == nil {
			body.EmptyMilestones = []inbox.InboxMilestone{}
		}
		return &inboxOutput{Body: body}, nil
	}, func(op *huma.Operation) { op.OperationID = "get-inbox" })
}
