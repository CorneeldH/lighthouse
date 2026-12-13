package forge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// A GitLab read gets the same one retry on a 502, 503 or 504 as a GitHub read, and a 500 none.
func TestGitLabReadRetriesTransient5xxOnce(t *testing.T) {
	for _, tc := range []struct {
		status, first, want int
		transient           bool
	}{
		{502, 200, 2, false}, // the second request answers 200
		{504, 502, 2, true},  // the retry fails too
		{500, 200, 1, false}, // not retried
	} {
		var n atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if n.Add(1) == 1 || tc.first != 200 {
				w.WriteHeader(tc.status)
				return
			}
			_, _ = w.Write([]byte(`{}`))
		}))
		g := &GitLab{Repo: "g/p", Token: "t", BaseURL: srv.URL, HTTP: srv.Client()}
		var out map[string]any
		_, err := g.send(context.Background(), http.MethodGet, srv.URL+"/x", nil, &out)
		srv.Close()
		if got := int(n.Load()); got != tc.want {
			t.Errorf("status %d: requests = %d, want %d", tc.status, got, tc.want)
		}
		if tc.first == 200 && tc.status != 500 && err != nil {
			t.Errorf("status %d: err = %v, want success after the retry", tc.status, err)
		}
		if tc.status == 500 && (err == nil || IsTransient(err)) {
			t.Errorf("500: err = %v, want a non-transient error", err)
		}
		if tc.transient && !IsTransient(err) {
			t.Errorf("status %d twice: err = %v, want transient", tc.status, err)
		}
	}
}
