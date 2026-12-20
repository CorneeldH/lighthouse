package server

import "testing"

// Classification: cli-output (status and body of GET /api/steer). These tests fail when an unknown
// repo stops being 404, an unavailable repo stops being 200 with its reason and a null report, the
// report is not nested under report, or the repo parameter stops being required.

func TestSteerRoute(t *testing.T) {
	t.Run("available repo carries the report", func(t *testing.T) {
		rec := levelsGet(newFakeLevels(), "/api/steer?repo=o/ok")
		wantBody(t, rec, 200, `"available":true`)
		wantBody(t, rec, 200, `"report":{"repo":"o/ok"`)
		wantBody(t, rec, 200, `"scope":"local"`)
	})
	t.Run("unknown repo is 404", func(t *testing.T) {
		if rec := levelsGet(newFakeLevels(), "/api/steer?repo=o/none"); rec.Code != 404 {
			t.Errorf("got %d, want 404", rec.Code)
		}
	})
	t.Run("unavailable repo is 200 with reason and null report", func(t *testing.T) {
		rec := levelsGet(newFakeLevels(), "/api/steer?repo=o/down")
		wantBody(t, rec, 200, `"available":false`)
		wantBody(t, rec, 200, `"reason":"no checkout"`)
		wantBody(t, rec, 200, `"report":null`)
	})
	t.Run("missing repo is 422", func(t *testing.T) {
		if rec := levelsGet(newFakeLevels(), "/api/steer"); rec.Code != 422 {
			t.Errorf("got %d, want 422", rec.Code)
		}
	})
}
