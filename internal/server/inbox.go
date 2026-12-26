package server

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/inbox"
	"github.com/CorneeldH/lighthouse/internal/priorities"
)

type inboxInput struct {
	Hidden string `query:"hidden" doc:"Comma-separated repo slugs not to read; every other repo is read, so a new repo shows. An unknown slug is ignored."`
}

type inboxOutput struct {
	Body inbox.InboxBody
}

// registerInbox adds the endpoint that serves the inbox stacks (and the contradictions) of every repo that is not
// hidden. It reads only what cache holds and never waits for the forge: a repo that fails is a
// failed source, not a 502. Without a configured repo it is 503. role is the answer role it
// reports (see answerRole).
func registerInbox(api huma.API, cache *RepoCache, role func(context.Context) InboxRole) {
	huma.Get(api, "/api/inbox", func(ctx context.Context, in *inboxInput) (*inboxOutput, error) {
		if !cache.configured() {
			return nil, forgeError(forge.ErrNotConfigured)
		}
		wanted := visibleRepos(in.Hidden, cache.Slugs())
		repos, ov, sources := cache.read(priorities.ForInbox, wanted)
		body := inbox.Of(repos, ov, cache.labels())
		body.Sources = sources
		body.AnswerRole = answerRole(ctx, role)
		body.Contradictions, body.ContradictionsUnchecked = cache.contradictions(wanted)
		return &inboxOutput{Body: body}, nil
	}, func(op *huma.Operation) { op.OperationID = "get-inbox" })
}
