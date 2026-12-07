package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
)

// Security reads the visibility and the admin right of the repository and, with admin, the state
// of the three security features. An endpoint that fails makes only its own feature unknown.
func (c *GitHub) Security(ctx context.Context) (SecurityState, error) {
	if err := c.configured(); err != nil {
		return SecurityState{}, err
	}
	var repo struct {
		Visibility  string `json:"visibility"`
		Permissions struct {
			Admin bool `json:"admin"`
		} `json:"permissions"`
	}
	if _, err := c.do(ctx, http.MethodGet, fmt.Sprintf("%s/repos/%s", c.BaseURL, c.Repo), nil, &repo); err != nil {
		return SecurityState{}, err
	}
	st := SecurityState{Visibility: repo.Visibility, Admin: repo.Permissions.Admin}
	if !st.Admin {
		unknown := FeatureState{Status: StatusUnknown, Reason: "no admin right on the repository"}
		st.Alerts, st.SecurityUpdates, st.CodeQL = unknown, unknown, unknown
		return st, nil
	}
	base := fmt.Sprintf("%s/repos/%s", c.BaseURL, c.Repo)

	_, err := c.do(ctx, http.MethodGet, base+"/vulnerability-alerts", nil, nil)
	switch {
	case err == nil:
		st.Alerts = FeatureState{Status: StatusOn}
	case statusCode(err) == http.StatusNotFound:
		st.Alerts = FeatureState{Status: StatusOff}
	default:
		st.Alerts = FeatureState{Status: StatusUnknown, Reason: err.Error()}
	}

	var fixes struct {
		Enabled bool `json:"enabled"`
	}
	if _, err := c.do(ctx, http.MethodGet, base+"/automated-security-fixes", nil, &fixes); statusCode(err) == http.StatusNotFound {
		st.SecurityUpdates = FeatureState{Status: StatusOff}
	} else if err != nil {
		st.SecurityUpdates = FeatureState{Status: StatusUnknown, Reason: err.Error()}
	} else if fixes.Enabled {
		st.SecurityUpdates = FeatureState{Status: StatusOn}
	} else {
		st.SecurityUpdates = FeatureState{Status: StatusOff}
	}

	var setup struct {
		State string `json:"state"`
	}
	if _, err := c.do(ctx, http.MethodGet, base+"/code-scanning/default-setup", nil, &setup); err != nil {
		st.CodeQL = FeatureState{Status: StatusUnknown, Reason: err.Error()}
	} else {
		st.CodeQLState = setup.State
		if setup.State == "configured" {
			st.CodeQL = FeatureState{Status: StatusOn}
		} else {
			st.CodeQL = FeatureState{Status: StatusOff}
		}
	}
	return st, nil
}

// EnableSecurity turns one feature on. Any non-2xx answer is an error.
func (c *GitHub) EnableSecurity(ctx context.Context, r SecurityRequest) error {
	if err := c.configured(); err != nil {
		return err
	}
	base := fmt.Sprintf("%s/repos/%s", c.BaseURL, c.Repo)
	var err error
	switch r.Feature {
	case FeatureAlerts:
		_, err = c.do(ctx, http.MethodPut, base+"/vulnerability-alerts", nil, nil)
	case FeatureSecurityUpdates:
		_, err = c.do(ctx, http.MethodPut, base+"/automated-security-fixes", nil, nil)
	case FeatureCodeQL:
		body := struct {
			State     string   `json:"state"`
			Languages []string `json:"languages"`
		}{State: "configured", Languages: r.Languages}
		_, err = c.do(ctx, http.MethodPatch, base+"/code-scanning/default-setup", body, nil)
	default:
		return fmt.Errorf("forge: unknown security feature %q", r.Feature)
	}
	return err
}

// statusCode is the HTTP status of err, 0 when err is not a status error.
func statusCode(err error) int {
	var se *httpStatusError
	if errors.As(err, &se) {
		return se.Code
	}
	return 0
}
