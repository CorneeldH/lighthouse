package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/settingspr"
)

// setCall is one SetSetting call as fakeSettings got it.
type setCall struct {
	repo, layer, key string
	value            any
	unset            bool
}

// fakeSettings answers every call with settings, pr and err, and records what it got.
type fakeSettings struct {
	settings settingspr.Settings
	pr       settingspr.PRInfo
	err      error
	sets     []setCall
	calls    []string // "settings <repo>", "set <repo>", "pr <repo>", "discard <repo>"
}

func (f *fakeSettings) Settings(_ context.Context, repo string) (settingspr.Settings, error) {
	f.calls = append(f.calls, "settings "+repo)
	return f.settings, f.err
}

func (f *fakeSettings) SetSetting(_ context.Context, repo, layer, key string, value any, unset bool) (settingspr.Settings, error) {
	f.calls = append(f.calls, "set "+repo)
	f.sets = append(f.sets, setCall{repo, layer, key, value, unset})
	return f.settings, f.err
}

func (f *fakeSettings) MakePR(_ context.Context, repo string) (settingspr.PRInfo, error) {
	f.calls = append(f.calls, "pr "+repo)
	return f.pr, f.err
}

func (f *fakeSettings) Discard(_ context.Context, repo string) error {
	f.calls = append(f.calls, "discard "+repo)
	return f.err
}

func settingsHandler(f *fakeSettings) http.Handler {
	d := testDeps(populated(), nil)
	d.Settings = f
	return New(testSite(), d)
}

// postSettings posts body to path with Host rankHost and headers.
func postSettings(h http.Handler, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Host = rankHost
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGetSettings(t *testing.T) {
	f := &fakeSettings{settings: settingspr.Settings{
		Repo: slugOfFix, Available: true,
		Rows: []settingspr.Row{{Layer: settingspr.LayerProject, Key: "ci.runs_on", Kind: "str",
			Active: "ubuntu-latest", Proposed: "self-hosted", State: "local", Editable: true}},
		Branch:    settingspr.BranchState{Exists: true, Name: "settings/serve-x", Ahead: 1},
		CheckedAt: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC),
	}}
	req := httptest.NewRequest(http.MethodGet, "/api/settings?repo=o/r", nil)
	req.Host = rankHost
	rec := httptest.NewRecorder()
	settingsHandler(f).ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200, body %s", rec.Code, rec.Body)
	}
	// The wire shape the UI and `config --all --json` share, written out.
	const want = `{"repo":"o/r","available":true,"reason":"","checked_at":"2026-12-21T10:00:00Z",
		"rows":[{"layer":"lighthouse.toml","key":"ci.runs_on","kind":"str","active":"ubuntu-latest",
			"proposed":"self-hosted","state":"local","editable":true,"reason":"","cli":"","choices":null}],
		"branch":{"exists":true,"name":"settings/serve-x","ahead":1,"pr":null,"pack_ok":false,"pack_reason":""}}`
	var got, wantDoc any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	if err := json.Unmarshal([]byte(want), &wantDoc); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, wantDoc) {
		t.Errorf("body = %s\nwant %s", rec.Body, want)
	}
	if len(f.calls) != 1 || f.calls[0] != "settings o/r" {
		t.Errorf("calls = %v, want [settings o/r]", f.calls)
	}
}

const (
	hOrigin   = "Origin"
	hType     = "Content-Type"
	typeJSON  = "application/json"
	setPath   = "/api/settings"
	slugOfFix = "o/r"
)

var settingsOK = map[string]string{hOrigin: "http://" + rankHost, hType: typeJSON}

// settingsPosts are the three writing routes, each with a valid body.
var settingsPosts = []struct{ path, body string }{
	{setPath, `{"repo":"o/r","layer":"lighthouse.toml","key":"ci.runs_on","value":"x"}`},
	{"/api/settings/pr", `{"repo":"o/r"}`},
	{"/api/settings/discard", `{"repo":"o/r"}`},
}

func TestPostSettingsMapsErrorCodes(t *testing.T) {
	for _, p := range settingsPosts {
		for _, code := range []int{404, 409, 422, 502} {
			f := &fakeSettings{err: &settingspr.Error{Code: code, Msg: "refused here"}}
			rec := postSettings(settingsHandler(f), p.path, p.body, settingsOK)
			if rec.Code != code {
				t.Errorf("%s with Error %d: status = %d, body %s", p.path, code, rec.Code, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), "refused here") {
				t.Errorf("%s with Error %d: body %s lacks the message", p.path, code, rec.Body)
			}
		}
		f := &fakeSettings{err: errors.New("disk on fire")}
		if rec := postSettings(settingsHandler(f), p.path, p.body, settingsOK); rec.Code != 500 {
			t.Errorf("%s with a plain error: status = %d, want 500", p.path, rec.Code)
		}
	}
}

func TestPostSettingsSuccess(t *testing.T) {
	f := &fakeSettings{settings: settingspr.Settings{Repo: slugOfFix, Available: true},
		pr: settingspr.PRInfo{Number: 7, State: "OPEN", URL: "https://example.test/pr/7"}}
	h := settingsHandler(f)
	if rec := postSettings(h, settingsPosts[0].path, settingsPosts[0].body, settingsOK); rec.Code != 200 ||
		!strings.Contains(rec.Body.String(), `"repo":"o/r"`) {
		t.Errorf("post-settings: %d %s", rec.Code, rec.Body)
	}
	if rec := postSettings(h, settingsPosts[1].path, settingsPosts[1].body, settingsOK); rec.Code != 200 ||
		!strings.Contains(rec.Body.String(), `"number":7`) {
		t.Errorf("post-settings-pr: %d %s", rec.Code, rec.Body)
	}
	if rec := postSettings(h, settingsPosts[2].path, settingsPosts[2].body, settingsOK); rec.Code != 204 {
		t.Errorf("post-settings-discard: %d %s", rec.Code, rec.Body)
	}
	want := []string{"set o/r", "pr o/r", "discard o/r"}
	if strings.Join(f.calls, ",") != strings.Join(want, ",") {
		t.Errorf("calls = %v, want %v", f.calls, want)
	}
}

func TestSettingsPostsRequireSameOriginAndJSON(t *testing.T) {
	for _, p := range settingsPosts {
		f := &fakeSettings{}
		h := settingsHandler(f)
		if rec := postSettings(h, p.path, p.body, map[string]string{hType: typeJSON}); rec.Code != 403 {
			t.Errorf("%s without Origin: status = %d, want 403", p.path, rec.Code)
		}
		if rec := postSettings(h, p.path, p.body, map[string]string{hOrigin: "http://evil.test", hType: typeJSON}); rec.Code != 403 {
			t.Errorf("%s with a foreign Origin: status = %d, want 403", p.path, rec.Code)
		}
		if rec := postSettings(h, p.path, p.body, map[string]string{hOrigin: "http://" + rankHost}); rec.Code != 415 {
			t.Errorf("%s without Content-Type: status = %d, want 415", p.path, rec.Code)
		}
		if len(f.calls) != 0 {
			t.Errorf("%s: a refused request reached the API: %v", p.path, f.calls)
		}
	}
}

func TestSettingsNullValueIsUnset(t *testing.T) {
	cases := []struct {
		body      string
		wantValue any
		wantUnset bool
	}{
		{`{"repo":"o/r","layer":"stand","key":"components.x","value":null}`, nil, true},
		{`{"repo":"o/r","layer":"stand","key":"components.x","value":"off"}`, "off", false},
		{`{"repo":"o/r","layer":"host.toml","key":"a.b","value":3}`, 3.0, false},
	}
	for _, c := range cases {
		f := &fakeSettings{}
		rec := postSettings(settingsHandler(f), setPath, c.body, settingsOK)
		if rec.Code != 200 || len(f.sets) != 1 {
			t.Fatalf("%s: status %d, sets %v, body %s", c.body, rec.Code, f.sets, rec.Body)
		}
		got := f.sets[0]
		if got.value != c.wantValue || got.unset != c.wantUnset || got.repo != slugOfFix {
			t.Errorf("%s: got %+v, want value %v unset %v", c.body, got, c.wantValue, c.wantUnset)
		}
	}
	// Without a value key the request is malformed, not an unset.
	f := &fakeSettings{}
	rec := postSettings(settingsHandler(f), setPath, `{"repo":"o/r","layer":"stand","key":"level"}`, settingsOK)
	if rec.Code != 422 || len(f.sets) != 0 {
		t.Errorf("missing value: status %d, sets %v, want 422 and no call", rec.Code, f.sets)
	}
}

// Red when the description of a settings endpoint leaves out a status the handler answers: Read
// answers 404, 409 (a branch whose lighthouse.toml does not read) and 500, every settings
// endpoint 500 for an error that is not a refusal.
func TestSettingsDeclaredErrors(t *testing.T) {
	rec := get(New(testSite(), testDeps(stubSource{}, nil)), "/api/openapi.json")
	var doc struct {
		Paths map[string]map[string]struct {
			Responses map[string]any `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, method string
		want         []string
	}{
		{"/api/settings", "get", []string{"404", "409", "500"}},
		{"/api/settings", "post", []string{"409", "422", "500", "502"}},
		{"/api/settings/pr", "post", []string{"409", "500", "502"}},
		{"/api/settings/discard", "post", []string{"409", "500", "502"}},
	} {
		responses := doc.Paths[tc.path][tc.method].Responses
		for _, status := range tc.want {
			if _, ok := responses[status]; !ok {
				t.Errorf("%s %s declares no %s", tc.method, tc.path, status)
			}
		}
	}
}
