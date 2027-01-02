package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/backlogjudge"
)

// ErrNoPlanning means the cache holds no planning of the repo yet, so the suggestions cannot be
// filtered against the backlog of now; a request wakes the repo, a later one answers.
var ErrNoPlanning = errors.New("server: no planning of the repo read yet")

// The backlog types mirror backlogjudge under their own names: Report, Result and Group are
// already schema names of other endpoints.
type (
	// BacklogReport is the last judgment of one repo, filtered against the planning of now, and
	// the state of its judgment slot; generated_at is empty without a judgment.
	BacklogReport struct {
		Repo        string             `json:"repo"`
		GeneratedAt string             `json:"generated_at"`
		Running     bool               `json:"running"`
		LastError   string             `json:"last_error"`
		Suggestions BacklogSuggestions `json:"suggestions"`
	}
	// BacklogSuggestions are the four kinds of suggestions; no list is ever nil.
	BacklogSuggestions struct {
		Groups        []BacklogGroup        `json:"groups"`
		Fits          []BacklogFit          `json:"fits"`
		NewMilestones []BacklogNewMilestone `json:"new_milestones"`
		Obsolete      []BacklogObsolete     `json:"obsolete"`
	}
	// BacklogGroup is backlog issues that belong together.
	BacklogGroup struct {
		Title  string `json:"title"`
		Issues []int  `json:"issues"`
		Reason string `json:"reason"`
	}
	// BacklogFit is a backlog issue that fits an open milestone; Basis is the direction ID it
	// rests on, absent without one.
	BacklogFit struct {
		Issue     int    `json:"issue"`
		Milestone int    `json:"milestone"`
		Reason    string `json:"reason"`
		Basis     string `json:"basis,omitempty"`
	}
	// BacklogNewMilestone is a milestone the backlog issues would make.
	BacklogNewMilestone struct {
		Title  string `json:"title"`
		Issues []int  `json:"issues"`
		Reason string `json:"reason"`
	}
	// BacklogObsolete is a backlog issue that may no longer be needed.
	BacklogObsolete struct {
		Issue  int    `json:"issue"`
		Reason string `json:"reason"`
	}
)

// BacklogJudgeRequest starts a judgment of one repo.
type BacklogJudgeRequest struct {
	Repo string `json:"repo" minLength:"1"`
}

// BacklogJudgeStarted is the answer to a judgment that started.
type BacklogJudgeStarted struct {
	Running bool `json:"running"`
}

type backlogSuggestionsInput struct {
	Repo string `query:"repo" required:"true" minLength:"1" doc:"the repo as owner/name"`
}

type backlogSuggestionsOutput struct {
	Body BacklogReport
}

type backlogJudgeInput struct {
	Body BacklogJudgeRequest
}

// Resolve refuses a cross-origin or non-JSON request; see jsonSameOrigin.
func (in *backlogJudgeInput) Resolve(ctx huma.Context) []error { return jsonSameOrigin(ctx) }

type backlogJudgeOutput struct {
	Body BacklogJudgeStarted
}

// backlogReport is rep under the schema names of the API.
func backlogReport(rep backlogjudge.Report) BacklogReport {
	s := rep.Suggestions
	out := BacklogSuggestions{
		Groups:        make([]BacklogGroup, 0, len(s.Groups)),
		Fits:          make([]BacklogFit, 0, len(s.Fits)),
		NewMilestones: make([]BacklogNewMilestone, 0, len(s.NewMilestones)),
		Obsolete:      make([]BacklogObsolete, 0, len(s.Obsolete)),
	}
	for _, g := range s.Groups {
		out.Groups = append(out.Groups, BacklogGroup(g))
	}
	for _, f := range s.Fits {
		out.Fits = append(out.Fits, BacklogFit(f))
	}
	for _, m := range s.NewMilestones {
		out.NewMilestones = append(out.NewMilestones, BacklogNewMilestone(m))
	}
	for _, o := range s.Obsolete {
		out.Obsolete = append(out.Obsolete, BacklogObsolete(o))
	}
	return BacklogReport{Repo: rep.Repo, GeneratedAt: rep.GeneratedAt, Running: rep.Running,
		LastError: rep.LastError, Suggestions: out}
}

// registerBacklog adds the endpoints that read the backlog suggestions of a repo and start a
// judgment of it, and leaves both out when either is nil. Neither writes to a forge; judge only
// claims the slot and returns.
func registerBacklog(api huma.API, suggestions func(context.Context, string) (backlogjudge.Report, error),
	judge func(context.Context, string) error) {
	if suggestions == nil || judge == nil {
		return
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-backlog-suggestions",
		Method:      http.MethodGet,
		Path:        "/api/backlog/suggestions",
		Errors:      []int{404, 500, 503},
	}, func(ctx context.Context, in *backlogSuggestionsInput) (*backlogSuggestionsOutput, error) {
		rep, err := suggestions(ctx, in.Repo)
		switch {
		case errors.Is(err, ErrUnknownRepo):
			return nil, huma.Error404NotFound(err.Error())
		case errors.Is(err, ErrNoPlanning):
			return nil, huma.Error503ServiceUnavailable(err.Error())
		case err != nil:
			return nil, huma.Error500InternalServerError(err.Error())
		}
		return &backlogSuggestionsOutput{Body: backlogReport(rep)}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "post-backlog-judge",
		Method:        http.MethodPost,
		Path:          "/api/backlog/judge",
		DefaultStatus: http.StatusAccepted,
		Errors:        []int{403, 404, 409, 415, 500},
	}, func(ctx context.Context, in *backlogJudgeInput) (*backlogJudgeOutput, error) {
		err := judge(ctx, in.Body.Repo)
		switch {
		case errors.Is(err, backlogjudge.ErrBusy):
			return nil, huma.Error409Conflict("a judgment is already running")
		case errors.Is(err, ErrUnknownRepo):
			return nil, huma.Error404NotFound(err.Error())
		case err != nil:
			return nil, huma.Error500InternalServerError(err.Error())
		}
		return &backlogJudgeOutput{Body: BacklogJudgeStarted{Running: true}}, nil
	})
}
