package server

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/inbox"
	"github.com/CorneeldH/lighthouse/internal/inboxact"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
)

// InboxRole lives in inbox; the alias keeps the OpenAPI schema name.
type InboxRole = inbox.InboxRole

// actionKey is the [labels] key Done takes off an issue without an open question.
var actionKey = string(issuestate.NeedsAction)

// InboxAnswerRequest answers the open question QuestionID on issue Issue of Repo: with options one
// 0-based option index per sub-question in Choice, without options the text Free.
type InboxAnswerRequest struct {
	Repo       string `json:"repo" minLength:"1" doc:"slug of the repo of the issue"`
	Issue      int    `json:"issue" minimum:"1"`
	QuestionID int64  `json:"question_id" minimum:"1" doc:"comment id of the open question the page showed"`
	Choice     []int  `json:"choice,omitempty" doc:"0-based option index per sub-question"`
	Free       string `json:"free,omitempty" doc:"the answer of a question without options"`
	Confirm    bool   `json:"confirm,omitempty" doc:"confirms an answer that grants rights"`
}

// InboxDoneRequest reports issue Issue of Repo done: with QuestionID its open need: do question,
// without it (0) its needs_action label.
type InboxDoneRequest struct {
	Repo       string `json:"repo" minLength:"1" doc:"slug of the repo of the issue"`
	Issue      int    `json:"issue" minimum:"1"`
	QuestionID int64  `json:"question_id,omitempty" minimum:"0" doc:"comment id of the open question; 0 or absent reports the needs_action label done"`
}

// InboxActionResult is a landed action: URL is that of the posted comment, "" when none.
type InboxActionResult struct {
	Posted bool   `json:"posted"`
	URL    string `json:"url"`
}

type inboxAnswerInput struct {
	Body InboxAnswerRequest
}

// Resolve refuses a cross-origin or non-JSON request; see jsonSameOrigin.
func (in *inboxAnswerInput) Resolve(ctx huma.Context) []error { return jsonSameOrigin(ctx) }

type inboxDoneInput struct {
	Body InboxDoneRequest
}

// Resolve refuses a cross-origin or non-JSON request; see jsonSameOrigin.
func (in *inboxDoneInput) Resolve(ctx huma.Context) []error { return jsonSameOrigin(ctx) }

type inboxActionOutput struct {
	Body InboxActionResult
}

// inboxActions are the two actions and the cache they patch after a landed write.
type inboxActions struct {
	answer func(ctx context.Context, repo string, req inboxact.AnswerRequest) (inboxact.Result, error)
	done   func(ctx context.Context, repo string, nr int, questionID int64) (inboxact.Result, error)
	cache  *RepoCache
}

// registerInboxActions adds the endpoints that answer an open question and report an item done.
// inboxact checks the role and reads the issue live on every call; a refusal is 422 with its
// Dutch reason and nothing written. After a landed write the cached inbox of that repo drops the
// item at once, so /api/inbox does not show it again until the next build says otherwise.
func registerInboxActions(api huma.API, a inboxActions) {
	huma.Register(api, huma.Operation{
		OperationID: "post-inbox-answer",
		Method:      http.MethodPost,
		Path:        "/api/inbox/answer",
		Errors:      []int{403, 415, 422, 500},
	}, func(ctx context.Context, in *inboxAnswerInput) (*inboxActionOutput, error) {
		b := in.Body
		res, err := a.answer(ctx, b.Repo, inboxact.AnswerRequest{
			Issue: b.Issue, QuestionID: b.QuestionID, Choice: b.Choice, Free: b.Free, Confirm: b.Confirm})
		if err != nil {
			return nil, actionError(err)
		}
		a.patchOverview(b.Repo, withoutQuestion(b.Issue))
		return actionOutput(res), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "post-inbox-done",
		Method:      http.MethodPost,
		Path:        "/api/inbox/done",
		Errors:      []int{403, 415, 422, 500},
	}, func(ctx context.Context, in *inboxDoneInput) (*inboxActionOutput, error) {
		b := in.Body
		res, err := a.done(ctx, b.Repo, b.Issue, b.QuestionID)
		if err != nil {
			return nil, actionError(err)
		}
		if b.QuestionID != 0 {
			a.patchOverview(b.Repo, withoutQuestion(b.Issue))
		} else {
			a.patchOverview(b.Repo, withoutReturnedAction(b.Issue))
			a.patchPlanning(b.Repo, withoutActionLabel(b.Issue))
		}
		return actionOutput(res), nil
	})
}

// actionError maps an error of an action: a refusal is 422 with its reason, any other 500.
func actionError(err error) error {
	var r *inboxact.Refusal
	if errors.As(err, &r) {
		return huma.Error422UnprocessableEntity(r.Reason)
	}
	return huma.Error500InternalServerError(err.Error())
}

// actionOutput is the body of a landed action.
func actionOutput(res inboxact.Result) *inboxActionOutput {
	return &inboxActionOutput{Body: InboxActionResult{Posted: res.Posted, URL: res.URL}}
}

// patchOverview applies fn to the cached overview of repo, if any.
func (a inboxActions) patchOverview(repo string, fn func(overview.Overview) overview.Overview) {
	if a.cache != nil {
		a.cache.PatchOverview(repo, fn)
	}
}

// patchPlanning applies fn to the cached planning of repo, if any.
func (a inboxActions) patchPlanning(repo string, fn func(priorities.Repo) priorities.Repo) {
	if a.cache != nil {
		a.cache.PatchPlanning(repo, fn)
	}
}

// withoutQuestion drops the open question of issue nr: it was answered.
func withoutQuestion(nr int) func(overview.Overview) overview.Overview {
	return func(o overview.Overview) overview.Overview {
		o.Questions = slices.DeleteFunc(slices.Clone(o.Questions), func(q overview.Question) bool { return q.Number == nr })
		return o
	}
}

// withoutReturnedAction clears the needs_action key of returned issue nr: its label is gone.
func withoutReturnedAction(nr int) func(overview.Overview) overview.Overview {
	return func(o overview.Overview) overview.Overview {
		o.Returned = slices.Clone(o.Returned)
		for k, r := range o.Returned {
			if r.Number == nr && r.Needs == actionKey {
				o.Returned[k].Needs = ""
			}
		}
		return o
	}
}

// withoutActionLabel takes the needs_action key off planning issue nr and keeps its other labels.
func withoutActionLabel(nr int) func(priorities.Repo) priorities.Repo {
	return func(r priorities.Repo) priorities.Repo {
		r.Issues = slices.Clone(r.Issues)
		for k, is := range r.Issues {
			if is.Number == nr {
				r.Issues[k].Labels = slices.DeleteFunc(slices.Clone(is.Labels), func(l string) bool { return l == actionKey })
			}
		}
		return r
	}
}

// answerRole is the answer role /api/inbox reports: that of role, nil (left out) without one.
func answerRole(ctx context.Context, role func(context.Context) InboxRole) *InboxRole {
	if role == nil {
		return nil
	}
	r := role(ctx)
	return &r
}
