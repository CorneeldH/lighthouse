package agentsview

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func serve(t *testing.T, status int, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != ProbePath {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestProbe(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
		want   bool
	}{
		"agentsview":    {200, `{"ok":true,"service":"agentsview","version":"v0.51.0"}`, true},
		"other service": {200, `{"ok":true,"service":"other"}`, false},
		"not json":      {200, `hello`, false},
		"unauthorized":  {401, `{"service":"agentsview"}`, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := Probe(context.Background(), serve(t, c.status, c.body))
			if err != nil || got != c.want {
				t.Errorf("Probe = %v, %v; want %v, nil", got, err, c.want)
			}
		})
	}
}

func TestProbeConnectionRefused(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	if got, err := Probe(context.Background(), url); got || err == nil {
		t.Errorf("Probe = %v, %v; want false and an error", got, err)
	}
}
