package forge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// gitlabGet makes one GET through a GitLab client against a server that answers first on the
// first request and then on every later one; it returns the error and the request count.
func gitlabGet(first, later int) (int, error) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		status := later
		if n.Add(1) == 1 {
			status = first
		}
		w.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()
	g := &GitLab{Repo: "g/p", Token: "t", BaseURL: srv.URL, HTTP: srv.Client()}
	var out map[string]any
	_, err := g.send(context.Background(), http.MethodGet, srv.URL+"/x", nil, &out)
	return int(n.Load()), err
}

// A GitLab read gets the same one retry on a 502, 503 or 504 as a GitHub read, and a 500 none.
func TestGitLabReadRetriesTransient5xxOnce(t *testing.T) {
	if n, err := gitlabGet(502, 200); err != nil || n != 2 {
		t.Errorf("502 then 200: err = %v, requests = %d, want success after 2", err, n)
	}
	if n, err := gitlabGet(504, 502); !IsTransient(err) || n != 2 {
		t.Errorf("504 then 502: err = %v, requests = %d, want a transient error after 2", err, n)
	}
	if n, err := gitlabGet(500, 200); err == nil || IsTransient(err) || n != 1 {
		t.Errorf("500: err = %v, requests = %d, want a non-transient error after 1", err, n)
	}
}
