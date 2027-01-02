package server

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/direction"
)

// DirectionReader reads the direction of the repo slug. ErrLevelUnavailable (wrapped, with the
// reason) is "no checkout" or "checkout is another repo"; any other error is a 500.
type DirectionReader func(ctx context.Context, repo string) (direction.Direction, error)

// nullableDirection is the direction of an available repo, or JSON null for one that is not,
// like nullableSteerReport.
type nullableDirection struct{ *direction.Direction }

// MarshalJSON writes null for a missing direction, else the direction itself.
func (n nullableDirection) MarshalJSON() ([]byte, error) {
	if n.Direction == nil {
		return []byte("null"), nil
	}
	// No HTML escaping: the markdown of the items reads the same as in `direction show --json`.
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	err := enc.Encode(n.Direction)
	return b.Bytes(), err
}

// Schema is the Direction schema or null.
func (nullableDirection) Schema(r huma.Registry) *huma.Schema {
	return &huma.Schema{OneOf: []*huma.Schema{r.Schema(reflect.TypeFor[direction.Direction](), true, "Direction"), {Type: "null"}}}
}

type directionInput struct {
	Repo string `query:"repo" required:"true" doc:"repository slug owner/name"`
}

type directionOutput struct {
	Body struct {
		Repo      string            `json:"repo"`
		Available bool              `json:"available"`
		Reason    string            `json:"reason"`
		Direction nullableDirection `json:"direction"`
	}
}

// registerDirection adds GET /api/direction, the direction of a repo. An unavailable repo is 200
// with available false and its reason.
func registerDirection(api huma.API, read DirectionReader) {
	huma.Get(api, "/api/direction", func(ctx context.Context, in *directionInput) (*directionOutput, error) {
		dir, err := read(ctx, in.Repo)
		ok, reason, herr := levelState(err)
		if herr != nil {
			return nil, herr
		}
		out := &directionOutput{}
		out.Body.Repo, out.Body.Available, out.Body.Reason = in.Repo, ok, reason
		if ok {
			out.Body.Direction = nullableDirection{&dir}
		}
		return out, nil
	}, func(op *huma.Operation) { op.OperationID = "get-direction" })
}
