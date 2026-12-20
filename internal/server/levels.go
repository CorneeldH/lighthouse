package server

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/steer"
)

// ErrUnknownLevelRepo is returned for a repo slug that is not in LevelReader.Repos.
var ErrUnknownLevelRepo = errors.New("unknown repo")

// ErrLevelUnavailable is returned, wrapped with the reason, for a repo that is listed but cannot
// be read.
var ErrLevelUnavailable = errors.New("level not available")

// LevelRepo is one repo the levels endpoints can show.
type LevelRepo struct {
	Repo      string `json:"repo"`
	Available bool   `json:"available"`
	Reason    string `json:"reason"` // why not available; "" when available
}

// LevelReader reads the level report and the level log of a repo by slug.
type LevelReader interface {
	Repos() []LevelRepo
	// Report and Log return ErrUnknownLevelRepo for a slug not in Repos, and
	// ErrLevelUnavailable (wrapped, with the reason) for one that is not available.
	Report(repo string, since time.Time) (levelreport.LevelReport, error)
	Log(repo string, f levellog.Filter) ([]levellog.Entry, int, error)
	// Steer returns the report of `lighthouse steer` for the repo, with the errors of Report.
	Steer(ctx context.Context, repo string) (steer.SteerReport, error)
}

type levelReposOutput struct {
	Body struct {
		Repos []LevelRepo `json:"repos"`
	}
}

// nullableLevelReport is the report of an available repo, or JSON null for one that is not.
// huma cannot mark a referenced struct nullable, so it describes itself as the report or null.
type nullableLevelReport struct{ *levelreport.LevelReport }

// MarshalJSON writes null for a missing report, else the report itself.
func (n nullableLevelReport) MarshalJSON() ([]byte, error) {
	if n.LevelReport == nil {
		return []byte("null"), nil
	}
	return json.Marshal(n.LevelReport)
}

// Schema is the LevelReport schema or null.
func (nullableLevelReport) Schema(r huma.Registry) *huma.Schema {
	return &huma.Schema{OneOf: []*huma.Schema{r.Schema(reflect.TypeFor[levelreport.LevelReport](), true, "LevelReport"), {Type: "null"}}}
}

type levelsInput struct {
	Repo  string `query:"repo" required:"true" doc:"repository slug owner/name"`
	Since string `query:"since" doc:"count from this moment (RFC3339 or YYYY-MM-DD); empty counts from the install"`
}

type levelsOutput struct {
	Body struct {
		Repo      string              `json:"repo"`
		Available bool                `json:"available"`
		Reason    string              `json:"reason"`
		Report    nullableLevelReport `json:"report"`
	}
}

type levelLogInput struct {
	Repo      string `query:"repo" required:"true" doc:"repository slug owner/name"`
	Component string `query:"component" doc:"only this component"`
	Since     string `query:"since" doc:"from this moment (RFC3339 or YYYY-MM-DD)"`
	Until     string `query:"until" doc:"until this moment (RFC3339, or YYYY-MM-DD including that day)"`
	Limit     int    `query:"limit" default:"200" minimum:"1" maximum:"5000" doc:"only the newest N lines"`
}

type levelLogOutput struct {
	Body struct {
		Repo      string           `json:"repo"`
		Available bool             `json:"available"`
		Reason    string           `json:"reason"`
		Entries   []levellog.Entry `json:"entries"`
		Total     int              `json:"total"`
	}
}

// levelPeriod parses since and until like the CLI (levellog.ParseMoment, a bare until date
// includes that day) and rejects a period that ends before it starts, as a 422.
func levelPeriod(since, until string) (s, u time.Time, err error) {
	if s, err = levellog.ParseMoment(since, false); err != nil {
		return s, u, huma.Error422UnprocessableEntity(err.Error())
	}
	if u, err = levellog.ParseMoment(until, true); err != nil {
		return s, u, huma.Error422UnprocessableEntity(err.Error())
	}
	if !u.IsZero() && s.After(u) {
		return s, u, huma.Error422UnprocessableEntity("since " + since + " is after until " + until)
	}
	return s, u, nil
}

// levelState says whether err leaves the repo readable: nil means yes, an unavailable repo gives
// the reason the reader wrapped in the error, any other error is the HTTP error to return.
func levelState(err error) (available bool, reason string, herr error) {
	switch {
	case err == nil:
		return true, "", nil
	case errors.Is(err, ErrUnknownLevelRepo):
		return false, "", huma.Error404NotFound(err.Error())
	case errors.Is(err, ErrLevelUnavailable):
		reason = strings.TrimPrefix(err.Error(), ErrLevelUnavailable.Error()+": ")
		if reason == "" {
			reason = err.Error()
		}
		return false, reason, nil
	}
	return false, "", huma.Error500InternalServerError(err.Error())
}

// registerLevels adds the read-only level endpoints. An unknown repo is 404, an unavailable one
// 200 with available false and its reason, a bad moment or period 422.
func registerLevels(api huma.API, r LevelReader) {
	registerSteer(api, r)
	huma.Get(api, "/api/levels/repos", func(context.Context, *struct{}) (*levelReposOutput, error) {
		out := &levelReposOutput{}
		out.Body.Repos = append([]LevelRepo{}, r.Repos()...)
		return out, nil
	}, func(op *huma.Operation) { op.OperationID = "get-level-repos" })

	huma.Get(api, "/api/levels", func(_ context.Context, in *levelsInput) (*levelsOutput, error) {
		since, err := levellog.ParseMoment(in.Since, false)
		if err != nil {
			return nil, huma.Error422UnprocessableEntity(err.Error())
		}
		rep, err := r.Report(in.Repo, since)
		ok, reason, herr := levelState(err)
		if herr != nil {
			return nil, herr
		}
		out := &levelsOutput{}
		out.Body.Repo, out.Body.Available, out.Body.Reason = in.Repo, ok, reason
		if ok {
			out.Body.Report = nullableLevelReport{&rep}
		}
		return out, nil
	}, func(op *huma.Operation) { op.OperationID = "get-levels" })

	huma.Get(api, "/api/levels/log", func(_ context.Context, in *levelLogInput) (*levelLogOutput, error) {
		since, until, err := levelPeriod(in.Since, in.Until)
		if err != nil {
			return nil, err
		}
		entries, total, err := r.Log(in.Repo, levellog.Filter{Component: in.Component, Since: since, Until: until, Limit: in.Limit})
		ok, reason, herr := levelState(err)
		if herr != nil {
			return nil, herr
		}
		out := &levelLogOutput{}
		out.Body.Repo, out.Body.Available, out.Body.Reason = in.Repo, ok, reason
		out.Body.Entries, out.Body.Total = append([]levellog.Entry{}, entries...), total
		return out, nil
	}, func(op *huma.Operation) { op.OperationID = "get-level-log" })
}
