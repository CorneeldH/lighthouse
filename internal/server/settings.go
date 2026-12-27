package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CorneeldH/lighthouse/internal/settingspr"
)

// SettingsAPI reads and changes the settings of a served repository; every error that is a
// *settingspr.Error carries its HTTP status.
type SettingsAPI interface {
	Settings(ctx context.Context, repo string) (settingspr.Settings, error)
	SetSetting(ctx context.Context, repo string, layer, key string, value any, unset bool) (settingspr.Settings, error)
	MakePR(ctx context.Context, repo string) (settingspr.PRInfo, error)
	Discard(ctx context.Context, repo string) error
}

// SettingRequest sets one key of one layer; a null value removes the key.
type SettingRequest struct {
	Repo  string `json:"repo" minLength:"1" doc:"repository slug owner/name"`
	Layer string `json:"layer" enum:"lighthouse.toml,stand,host.toml"`
	Key   string `json:"key" minLength:"1"`
	Value any    `json:"value" doc:"the new value; null removes the key"`
}

// RepoRequest names the repository of a settings round.
type RepoRequest struct {
	Repo string `json:"repo" minLength:"1" doc:"repository slug owner/name"`
}

type settingsInput struct {
	Repo string `query:"repo" required:"true" doc:"repository slug owner/name"`
}

type settingsOutput struct{ Body settingspr.Settings }

type settingInput struct{ Body SettingRequest }

// Resolve refuses a cross-origin or non-JSON request; see jsonSameOrigin.
func (in *settingInput) Resolve(ctx huma.Context) []error { return jsonSameOrigin(ctx) }

type repoInput struct{ Body RepoRequest }

// Resolve refuses a cross-origin or non-JSON request; see jsonSameOrigin.
func (in *repoInput) Resolve(ctx huma.Context) []error { return jsonSameOrigin(ctx) }

type prOutput struct{ Body settingspr.PRInfo }

// settingsErrors are the statuses a settings endpoint answers besides 200.
var settingsErrors = []int{403, 404, 409, 415, 422, 502}

// registerSettings adds the settings endpoints: read the three layers of a repo, set or unset
// one key, open the pull request of the settings round, and throw the local round away.
func registerSettings(api huma.API, s SettingsAPI) {
	huma.Register(api, huma.Operation{
		OperationID: "get-settings", Method: http.MethodGet, Path: "/api/settings",
		Errors: []int{404, 409, 500},
	}, func(ctx context.Context, in *settingsInput) (*settingsOutput, error) {
		out, err := s.Settings(ctx, in.Repo)
		return &settingsOutput{Body: out}, settingsError(err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "post-settings", Method: http.MethodPost, Path: "/api/settings",
		Errors: settingsErrors,
	}, func(ctx context.Context, in *settingInput) (*settingsOutput, error) {
		b := in.Body
		out, err := s.SetSetting(ctx, b.Repo, b.Layer, b.Key, b.Value, b.Value == nil)
		return &settingsOutput{Body: out}, settingsError(err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "post-settings-pr", Method: http.MethodPost, Path: "/api/settings/pr",
		Errors: settingsErrors,
	}, func(ctx context.Context, in *repoInput) (*prOutput, error) {
		out, err := s.MakePR(ctx, in.Body.Repo)
		return &prOutput{Body: out}, settingsError(err)
	})
	huma.Register(api, huma.Operation{
		OperationID: "post-settings-discard", Method: http.MethodPost, Path: "/api/settings/discard",
		DefaultStatus: http.StatusNoContent, Errors: settingsErrors,
	}, func(ctx context.Context, in *repoInput) (*struct{}, error) {
		return nil, settingsError(s.Discard(ctx, in.Body.Repo))
	})
}

// settingsError turns a *settingspr.Error into its HTTP status; any other error is a 500.
func settingsError(err error) error {
	if err == nil {
		return nil
	}
	var se *settingspr.Error
	if errors.As(err, &se) {
		return huma.NewError(se.Code, se.Msg)
	}
	return huma.Error500InternalServerError(err.Error())
}
