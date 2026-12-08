package forge

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCreateAdvisoryGitLab(t *testing.T) {
	srv, g := glClient(t)
	got, err := g.CreateAdvisory(context.Background(), NewAdvisory{Title: "Leak", Body: "Details", Severity: "high"})
	if err != nil {
		t.Fatal(err)
	}
	w := lastWrite(t, srv)
	if w.Method != "POST" || w.Path != glBase+"/issues" {
		t.Errorf("write = %s %s, want POST %s/issues", w.Method, w.Path, glBase)
	}
	checkGitLabAdvisoryBody(t, w.Body)
	if got.ID != "1" || !strings.HasSuffix(got.URL, "/-/issues/1") {
		t.Errorf("advisory = %+v, want the iid 1 as ID and the web_url", got)
	}
}

func TestVisibilityGitLab(t *testing.T) {
	for _, tc := range []struct {
		visibility, want string
		fails            bool
	}{{"public", "public", false}, {"private", "private", false}, {"internal", "internal", false}, {"", "", true}, {"foo", "", true}} {
		srv, g := glClient(t)
		srv.Visibility = tc.visibility
		got, err := g.Visibility(context.Background())
		if (err != nil) != tc.fails || got != tc.want {
			t.Errorf("visibility %q: got %q, %v; want %q, error %v", tc.visibility, got, err, tc.want, tc.fails)
		}
	}
}

func checkGitLabAdvisoryBody(t *testing.T, body map[string]any) {
	t.Helper()
	if body["confidential"] != true || body["title"] != "Leak" {
		t.Errorf("body = %v, want confidential true and title Leak", body)
	}
	if d, _ := body["description"].(string); !strings.HasPrefix(d, "Severity: high\n") || !strings.Contains(d, "Details") {
		t.Errorf("description = %q, want Severity: high on the first line and the body", d)
	}
	if _, set := body["labels"]; set {
		t.Errorf("body = %v, want no labels", body)
	}
}

func TestCreateAdvisoryGitLabDeniedAndUnavailable(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   error
	}{{403, ErrAdvisoryDenied}, {404, ErrAdvisoryUnavailable}} {
		srv, g := glClient(t)
		srv.FailIssueCreate = tc.status
		_, err := g.CreateAdvisory(context.Background(), NewAdvisory{Title: "t", Body: "b", Severity: "low"})
		if !errors.Is(err, tc.want) {
			t.Errorf("status %d: err = %v, want %v", tc.status, err, tc.want)
		}
	}
}

// Classification: fails when CreateAdvisory reports an issue as filed that GitLab created as an
// ordinary, public issue (no "confidential": true in the answer).
func TestCreateAdvisoryGitLabRefusesNonConfidentialAnswer(t *testing.T) {
	srv, g := glClient(t)
	srv.DropConfidential = true
	got, err := g.CreateAdvisory(context.Background(), NewAdvisory{Title: "t", Body: "b", Severity: "low"})
	if err == nil || got != (Advisory{}) {
		t.Fatalf("CreateAdvisory = %+v, %v; want an error and no advisory", got, err)
	}
	if !strings.Contains(err.Error(), "not confidential") {
		t.Errorf("err = %v, want it to say the issue is not confidential", err)
	}
}

// Classification: fails when the 403 message claims a role GitLab does not document as the cause.
func TestCreateAdvisoryGitLabDeniedNamesNoRole(t *testing.T) {
	srv, g := glClient(t)
	srv.FailIssueCreate = 403
	_, err := g.CreateAdvisory(context.Background(), NewAdvisory{Title: "t", Body: "b", Severity: "low"})
	if err == nil || strings.Contains(err.Error(), "Reporter") || !strings.Contains(err.Error(), "may not create issues") {
		t.Errorf("err = %v, want the may-not-create-issues text without a role", err)
	}
}
