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
	var it glIssue
	_, err := g.do(ctx, http.MethodPost, g.projectPath("/issues"), nil, body, &it)
	switch statusCode(err) {
	case http.StatusForbidden:
		return Advisory{}, fmt.Errorf("%w: a confidential issue needs the Reporter role on the project: %w", ErrAdvisoryDenied, err)
	case http.StatusNotFound:
		return Advisory{}, fmt.Errorf("%w: the project is not visible to the token, or issues are off: %w", ErrAdvisoryUnavailable, err)
	}
	if err != nil {
		return Advisory{}, err
	}
	return Advisory{ID: strconv.Itoa(it.IID), URL: it.WebURL}, nil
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
