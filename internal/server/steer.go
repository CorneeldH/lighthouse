package server

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/steer"
)

// nullableSteerReport is the Steer report of an available repo, or JSON null for one that is not,
// like nullableLevelReport.
type nullableSteerReport struct{ *steer.SteerReport }

// MarshalJSON writes null for a missing report, else the report itself.
func (n nullableSteerReport) MarshalJSON() ([]byte, error) {
	if n.SteerReport == nil {
		return []byte("null"), nil
	}
	return json.Marshal(n.SteerReport)
}

// Schema is the SteerReport schema or null.
func (nullableSteerReport) Schema(r huma.Registry) *huma.Schema {
	return &huma.Schema{OneOf: []*huma.Schema{r.Schema(reflect.TypeFor[steer.SteerReport](), true, "SteerReport"), {Type: "null"}}}
}

type steerInput struct {
	Repo string `query:"repo" required:"true" doc:"repository slug owner/name"`
}

type steerOutput struct {
	Body struct {
		Repo      string              `json:"repo"`
		Available bool                `json:"available"`
		Reason    string              `json:"reason"`
		Report    nullableSteerReport `json:"report"`
	}
}

// registerSteer adds GET /api/steer, the report of `lighthouse steer`. An unknown repo is 404, an
// unavailable one 200 with available false and its reason.
func registerSteer(api huma.API, r LevelReader) {
	huma.Get(api, "/api/steer", func(ctx context.Context, in *steerInput) (*steerOutput, error) {
		rep, err := r.Steer(ctx, in.Repo)
		ok, reason, herr := levelState(err)
		if herr != nil {
			return nil, herr
		}
		out := &steerOutput{}
		out.Body.Repo, out.Body.Available, out.Body.Reason = in.Repo, ok, reason
		if ok {
			out.Body.Report = nullableSteerReport{&rep}
		}
		return out, nil
	}, func(op *huma.Operation) { op.OperationID = "get-steer" })
}
