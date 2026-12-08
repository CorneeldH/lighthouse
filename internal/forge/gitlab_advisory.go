package forge

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
)

// CreateAdvisory files a confidential issue, the private report of GitLab. The severity is the
// first line of the description ("Severity: high"), not a label: the sweep changes no labels.
// ID is the issue number as text.
func (g *GitLab) CreateAdvisory(ctx context.Context, in NewAdvisory) (Advisory, error) {
	if err := g.configured(); err != nil {
		return Advisory{}, err
	}
	if err := checkAdvisory(in); err != nil {
		return Advisory{}, err
	}
	body := map[string]any{
		"title":        in.Title,
		"description":  "Severity: " + in.Severity + "\n\n" + in.Body,
		"confidential": true,
	}
	var it struct {
		glIssue
		Confidential bool `json:"confidential"`
	}
	_, err := g.do(ctx, http.MethodPost, g.projectPath("/issues"), nil, body, &it)
	if err != nil {
		return Advisory{}, advisoryCreateErr(err)
	}
	if !it.Confidential {
		return Advisory{}, fmt.Errorf("GitLab created issue %d as not confidential, so it may be public: make it confidential or delete it now: %s", it.IID, it.WebURL)
	}
	return Advisory{ID: strconv.Itoa(it.IID), URL: it.WebURL}, nil
}

// advisoryCreateErr maps a failed POST of the confidential issue. GitLab answers a missing right
// with 403 or with 404, depending on the project and the token, so both texts name it.
func advisoryCreateErr(err error) error {
	switch statusCode(err) {
	case http.StatusForbidden:
		return fmt.Errorf("%w: the token may not create issues in the project, or issues are off: %w", ErrAdvisoryDenied, err)
	case http.StatusNotFound:
		return fmt.Errorf("%w: the project is not visible to the token, the token may not create issues in it, or issues are off: %w", ErrAdvisoryUnavailable, err)
	}
	return err
}

// Visibility is the visibility of the project: public, internal or private. Any other value,
// "" included, is an error.
func (g *GitLab) Visibility(ctx context.Context) (string, error) {
	if err := g.configured(); err != nil {
		return "", err
	}
	var p struct {
		Visibility string `json:"visibility"`
	}
	if _, err := g.do(ctx, http.MethodGet, g.projectPath(""), nil, nil, &p); err != nil {
		return "", err
	}
	return checkVisibility(p.Visibility)
}
