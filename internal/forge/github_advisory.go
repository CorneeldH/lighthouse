package forge

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// CreateAdvisory files a draft repository security advisory, the private report of GitHub.
//
// Status codes of POST /repos/{owner}/{repo}/security-advisories, from GitHub's REST
// documentation (not measured against a live repository, which would file a real advisory):
//   - 201 created; the body has ghsa_id and html_url.
//   - 400 bad request.
//   - 403 forbidden: the token lacks repository_advisories:write (fine-grained) or
//     security_events/repo scope, or the user is no admin or security manager of the repository.
//   - 404 not found: the repository does not exist for this token, or advisories are not
//     available; GitHub also hides a missing right behind 404.
//   - 422 validation failed, or private reporting is not enabled ("not enabled"); also
//     returned when the endpoint is spammed. Only "not enabled" is taken as unavailable.
//   - 429 rate limited.
//
// Advisories exist on private repositories too. Without admin (or the security manager role,
// or a custom role with the right) the call fails with 403 or 404.
func (c *GitHub) CreateAdvisory(ctx context.Context, in NewAdvisory) (Advisory, error) {
	if err := c.configured(); err != nil {
		return Advisory{}, err
	}
	if err := checkAdvisory(in); err != nil {
		return Advisory{}, err
	}
	body := map[string]any{
		"summary":     in.Title,
		"description": in.Body,
		"severity":    in.Severity,
		"vulnerabilities": []map[string]any{{
			"package": map[string]any{"ecosystem": "other", "name": c.name()},
		}},
	}
	var out struct {
		GHSAID  string `json:"ghsa_id"`
		HTMLURL string `json:"html_url"`
	}
	_, err := c.do(ctx, http.MethodPost, c.repoURL("/security-advisories"), body, &out)
	switch code := statusCode(err); {
	case err == nil:
		return Advisory{ID: out.GHSAID, URL: out.HTMLURL}, nil
	case code == http.StatusForbidden:
		return Advisory{}, fmt.Errorf("%w: the token needs the repository_advisories:write permission and an admin or security manager role: %w", ErrAdvisoryDenied, err)
	case code == http.StatusNotFound || (code == http.StatusUnprocessableEntity && advisoryNotEnabled(err)):
		return Advisory{}, fmt.Errorf("%w: private reporting is not enabled, or the token lacks repository_advisories:write (GitHub answers a missing right with 404 at times): %w", ErrAdvisoryUnavailable, err)
	}
	return Advisory{}, err
}

func advisoryNotEnabled(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "not enabled")
}

// Visibility is the visibility of the repository: public, internal or private. It reads only
// GET /repos/{repo}; Security reads more. Any other value, "" included, is an error.
func (c *GitHub) Visibility(ctx context.Context) (string, error) {
	if err := c.configured(); err != nil {
		return "", err
	}
	var repo struct {
		Visibility string `json:"visibility"`
	}
	if _, err := c.do(ctx, http.MethodGet, c.repoURL(""), nil, &repo); err != nil {
		return "", err
	}
	return checkVisibility(repo.Visibility)
}
