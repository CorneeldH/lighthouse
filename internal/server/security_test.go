package server

import "testing"

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	h := New(testSite(), testDeps(stubSource{}, nil))
	cases := []struct {
		path string
		host string
		code int
	}{
		{"/", "127.0.0.1", 200},
		{"/api/onbekend", "127.0.0.1", 404},
		{"/api/usage", "127.0.0.1", 200},
		{"/", "evil.example", 403},
	}
	for _, c := range cases {
		t.Run(c.host+c.path, func(t *testing.T) {
			rec := getWithHost(h, c.host, c.path)
			if rec.Code != c.code {
				t.Fatalf("status = %d, want %d", rec.Code, c.code)
			}
			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
			}
			if got := rec.Header().Get("Referrer-Policy"); got != "same-origin" {
				t.Errorf("Referrer-Policy = %q, want same-origin", got)
			}
		})
	}
}
