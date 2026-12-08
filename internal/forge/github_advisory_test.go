package forge

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCreateAdvisoryGitHub(t *testing.T) {
	srv, c := boardClient(t)
	got, err := c.CreateAdvisory(context.Background(), NewAdvisory{Title: "Leak", Body: "Details", Severity: "high"})
	if err != nil {
		t.Fatal(err)
	}
	post := srv.Posts[len(srv.Posts)-1]
	if post.Method != "POST" || post.Path != "/repos/o/r/security-advisories" {
		t.Fatalf("request = %s %s, want POST /repos/o/r/security-advisories", post.Method, post.Path)
	}
	checkAdvisoryBody(t, post.Body)
	if got.ID != "GHSA-abcd-efgh-ijkl" || !strings.HasSuffix(got.URL, "/security/advisories/GHSA-abcd-efgh-ijkl") {
		t.Errorf("advisory = %+v, want the ghsa_id and html_url of the answer", got)
	}
}

func checkAdvisoryBody(t *testing.T, body map[string]any) {
	t.Helper()
	if body["summary"] != "Leak" || body["description"] != "Details" || body["severity"] != "high" {
		t.Errorf("body = %v, want summary, description and severity", body)
	}
	vulns, _ := body["vulnerabilities"].([]any)
	if len(vulns) != 1 {
		t.Fatalf("vulnerabilities = %v, want one", body["vulnerabilities"])
	}
	pkg, _ := vulns[0].(map[string]any)["package"].(map[string]any)
	if pkg["ecosystem"] != "other" || pkg["name"] != "r" {
		t.Errorf("package = %v, want ecosystem other and name r", pkg)
	}
}

func TestCreateAdvisoryGitHubRefusesBadInput(t *testing.T) {
	srv, c := boardClient(t)
	for _, in := range []NewAdvisory{{Title: "t", Severity: "urgent"}, {Title: "", Severity: "low"}} {
		if _, err := c.CreateAdvisory(context.Background(), in); err == nil {
			t.Errorf("CreateAdvisory(%+v) succeeded, want an error", in)
		}
	}
	if len(srv.Posts) != 0 {
		t.Errorf("%d posts, want none for refused input", len(srv.Posts))
	}
}

func TestCreateAdvisoryGitHubDenied(t *testing.T) {
	srv, c := boardClient(t)
	srv.Fail = map[string]int{"POST /repos/o/r/security-advisories": 403}
	_, err := c.CreateAdvisory(context.Background(), NewAdvisory{Title: "t", Body: "b", Severity: "low"})
	if !errors.Is(err, ErrAdvisoryDenied) {
		t.Fatalf("err = %v, want ErrAdvisoryDenied", err)
	}
	if !strings.Contains(err.Error(), "repository_advisories:write") {
		t.Errorf("err = %q, want it to name repository_advisories:write", err)
	}
	for _, p := range srv.Posts {
		if p.Path == "/repos/o/r/issues" {
			t.Errorf("a public issue was posted after the denial")
		}
	}
}

func TestCreateAdvisoryGitHubUnavailable(t *testing.T) {
	for _, tc := range []struct {
		status int
		msg    string
	}{{404, "Not Found"}, {422, "Private vulnerability reporting is not enabled for this repository"}} {
		srv, c := boardClient(t)
		key := "POST /repos/o/r/security-advisories"
		srv.Fail = map[string]int{key: tc.status}
		srv.FailMessage = map[string]string{key: tc.msg}
		_, err := c.CreateAdvisory(context.Background(), NewAdvisory{Title: "t", Body: "b", Severity: "low"})
		if !errors.Is(err, ErrAdvisoryUnavailable) {
			t.Errorf("%d: err = %v, want ErrAdvisoryUnavailable", tc.status, err)
			continue
		}
		if !strings.Contains(err.Error(), "not enabled") || !strings.Contains(err.Error(), "repository_advisories:write") {
			t.Errorf("%d: err = %q, want both possible causes named", tc.status, err)
		}
	}
}

func TestCreateAdvisoryGitHubOtherValidationIsPlainError(t *testing.T) {
	srv, c := boardClient(t)
	key := "POST /repos/o/r/security-advisories"
	srv.Fail = map[string]int{key: 422}
	srv.FailMessage = map[string]string{key: "Validation Failed: summary is too long"}
	_, err := c.CreateAdvisory(context.Background(), NewAdvisory{Title: "t", Body: "b", Severity: "low"})
	if err == nil || errors.Is(err, ErrAdvisoryUnavailable) || errors.Is(err, ErrAdvisoryDenied) {
		t.Errorf("err = %v, want a plain API error", err)
	}
}

func TestVisibilityGitHub(t *testing.T) {
	for _, tc := range []struct {
		visibility, want string
		fails            bool
	}{{"public", "public", false}, {"private", "private", false}, {"internal", "internal", false}, {"", "", true}, {"foo", "", true}} {
		srv, c := boardClient(t)
		srv.Visibility = tc.visibility
		got, err := c.Visibility(context.Background())
		if (err != nil) != tc.fails || got != tc.want {
			t.Errorf("visibility %q: got %q, %v; want %q, error %v", tc.visibility, got, err, tc.want, tc.fails)
		}
		if n := srv.Count("/repos/o/r"); n != 1 || len(srv.Posts) != 0 {
			t.Errorf("visibility %q: %d reads of /repos/o/r, want exactly one and no other call", tc.visibility, n)
		}
	}
}
