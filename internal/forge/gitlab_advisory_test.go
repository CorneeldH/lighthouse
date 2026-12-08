package forge

import (
	"context"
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
	if w.Body["confidential"] != true || w.Body["title"] != "Leak" {
		t.Errorf("body = %v, want confidential true and title Leak", w.Body)
	}
	if d, _ := w.Body["description"].(string); !strings.HasPrefix(d, "Severity: high\n") || !strings.Contains(d, "Details") {
		t.Errorf("description = %q, want Severity: high on the first line and the body", d)
	}
	if _, set := w.Body["labels"]; set {
		t.Errorf("body = %v, want no labels", w.Body)
	}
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
