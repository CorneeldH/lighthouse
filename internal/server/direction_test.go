package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/direction"
)

// Classification: cli-output (status and body of GET /api/direction). These tests fail when an
// unavailable repo stops being 200 with its reason and a null direction, a read error stops being
// 500, the repo parameter stops being required, the endpoint is registered without a reader, or
// the schema loses the nullable direction and strategy.

func directionGet(read DirectionReader, target string) *httptest.ResponseRecorder {
	d := testDeps(populated(), nil)
	d.Direction = read
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Host = "127.0.0.1"
	rec := httptest.NewRecorder()
	New(testSite(), d).ServeHTTP(rec, req)
	return rec
}

func fakeDirection(dir direction.Direction, err error) DirectionReader {
	return func(context.Context, string) (direction.Direction, error) { return dir, err }
}

func TestDirectionOK(t *testing.T) {
	rec := directionGet(fakeDirection(direction.Direction{Configured: true}, nil), "/api/direction?repo=o/x")
	wantBody(t, rec, 200, `"available":true`)
	wantBody(t, rec, 200, `"repo":"o/x"`)
	wantBody(t, rec, 200, `"direction":{"configured":true`)
}

func TestDirectionUnavailableIs200(t *testing.T) {
	err := fmt.Errorf("%w: no checkout of o/x on this machine", ErrLevelUnavailable)
	rec := directionGet(fakeDirection(direction.Direction{}, err), "/api/direction?repo=o/x")
	wantBody(t, rec, 200, `"available":false`)
	wantBody(t, rec, 200, `"reason":"no checkout of o/x on this machine"`)
	wantBody(t, rec, 200, `"direction":null`)
}

func TestDirectionReadErrorIs500(t *testing.T) {
	rec := directionGet(fakeDirection(direction.Direction{}, errors.New("disk on fire")), "/api/direction?repo=o/x")
	wantBody(t, rec, 500, "disk on fire")
}

func TestDirectionMissingRepoIs422(t *testing.T) {
	rec := directionGet(fakeDirection(direction.Direction{}, nil), "/api/direction")
	if rec.Code != 422 {
		t.Errorf("got %d, want 422", rec.Code)
	}
}

func TestDirectionOmittedWithoutDeps(t *testing.T) {
	d := testDeps(populated(), nil)
	d.Direction = nil
	req := httptest.NewRequest(http.MethodGet, "/api/direction?repo=o/x", nil)
	req.Host = "127.0.0.1"
	rec := httptest.NewRecorder()
	New(testSite(), d).ServeHTTP(rec, req)
	if rec.Code != 404 {
		t.Errorf("got %d, want 404", rec.Code)
	}
}

func TestDirectionSchema(t *testing.T) {
	spec := get(New(testSite(), testDeps(stubSource{}, nil)), "/api/openapi.json").Body.String()
	compact := strings.ReplaceAll(strings.ReplaceAll(spec, " ", ""), "\n", "")
	// The response field is oneOf [Direction, null]; the Strategy component itself is nullable
	// (type ["object","null"]), so Direction.strategy is a plain $ref to it.
	for _, want := range []string{
		`"direction":{"oneOf":[{"$ref":"#/components/schemas/Direction"},{"type":"null"}]}`,
		`"strategy":{"$ref":"#/components/schemas/Strategy"}`,
		`"type":["object","null"]`,
	} {
		if !strings.Contains(compact, want) {
			t.Errorf("openapi.json lacks %s", want)
		}
	}
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Type any `json:"type"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal([]byte(spec), &doc); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(doc.Components.Schemas["Strategy"].Type); got != "[object null]" {
		t.Errorf("Strategy type = %s, want [object null]", got)
	}
}
