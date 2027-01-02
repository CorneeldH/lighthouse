package server

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/inbox"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

type inboxInput struct {
	Hidden    string `query:"hidden" doc:"Comma-separated repo slugs not to read; every other repo is read, so a new repo shows. An unknown slug is ignored."`
	Milestone string `query:"milestone" doc:"yes: only issues in a milestone; no: only issues without one; absent: both. Another value is 400."`
	Priority  string `query:"priority" doc:"yes: only issues with a priority weight above 0; no: only those with weight 0; absent: both. Another value is 400."`
}

type inboxOutput struct {
	Body inbox.InboxBody
}

// registerInbox adds the endpoint that serves the inbox stacks (and the contradictions) of every repo that is not
// hidden. It reads only what cache holds and never waits for the forge: a repo that fails is a
// failed source, not a 502. Without a configured repo it is 503. role is the answer role it
// reports (see answerRole); now is the clock whose local date a check_on wait date is compared with.
func registerInbox(api huma.API, cache *RepoCache, role func(context.Context) InboxRole, now func() time.Time) {
	huma.Get(api, "/api/inbox", func(ctx context.Context, in *inboxInput) (*inboxOutput, error) {
		opt, err := inboxOptions(in, now)
		if err != nil {
			return nil, err
		}
		if !cache.configured() {
			return nil, forgeError(forge.ErrNotConfigured)
		}
		wanted := visibleRepos(in.Hidden, cache.Slugs())
		repos, ov, sources := cache.read(priorities.ForInbox, wanted)
		body := inbox.Of(repos, ov, cache.labels(), opt)
		body.Sources = sources
		body.AnswerRole = answerRole(ctx, role)
		body.Contradictions, body.ContradictionsUnchecked = cache.contradictions(wanted)
		return &inboxOutput{Body: body}, nil
	}, func(op *huma.Operation) { op.OperationID = "get-inbox" })
}

// inboxOptions reads the filter of the query and today from now (time.Now when nil); a filter
// value other than yes or no is 400.
func inboxOptions(in *inboxInput, now func() time.Time) (inbox.Options, error) {
	ms, err := inbox.ParseTri(in.Milestone)
	if err != nil {
		return inbox.Options{}, huma.Error400BadRequest("milestone: " + err.Error())
	}
	prio, err := inbox.ParseTri(in.Priority)
	if err != nil {
		return inbox.Options{}, huma.Error400BadRequest("priority: " + err.Error())
	}
	if now == nil {
		now = time.Now
	}
	return inbox.Options{Today: waitdate.Today(now(), time.Local), Filter: inbox.Filter{Milestone: ms, Priority: prio}}, nil
}
