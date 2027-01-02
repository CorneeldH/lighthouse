package server

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func hashToken(body string) string {
	sum := sha256.Sum256([]byte(body))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

func TestInlineScriptHashes(t *testing.T) {
	cases := []struct {
		name string
		html string
		want []string
	}{
		{"no script", `<html></html>`, nil},
		{"external script", `<script src="/x.js"></script>`, nil},
		{"module script with src", `<script type="module" src="/x.js"></script>`, nil},
		{"one inline", `<script>var a = 1;</script>`, []string{hashToken("var a = 1;")}},
		{"two inline", "<script>a()</script><p></p><script type=\"x\"> b() </script>",
			[]string{hashToken("a()"), hashToken(" b() ")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := inlineScriptHashes([]byte(c.html))
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func siteWithScript(body string) fstest.MapFS {
	return fstest.MapFS{"index.html": {Data: []byte("<html><script>" + body + "</script></html>")}}
}

func TestCSPFollowsInlineScript(t *testing.T) {
	a := get(spa(siteWithScript("x()")), "/").Header().Get("Content-Security-Policy")
	b := get(spa(siteWithScript("x() ")), "/").Header().Get("Content-Security-Policy")
	if a == "" || b == "" || a == b {
		t.Fatalf("policies must be set and differ:\n%q\n%q", a, b)
	}
	if !strings.Contains(a, hashToken("x()")) {
		t.Fatalf("policy lacks the hash: %q", a)
	}
}

func TestIndexCSPShape(t *testing.T) {
	h := spa(siteWithScript("x()"))
	get1 := get(h, "/").Header().Get("Content-Security-Policy")
	req := httptest.NewRequest(http.MethodHead, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("Content-Security-Policy"); got != get1 || got == "" {
		t.Fatalf("HEAD policy %q, GET policy %q", got, get1)
	}
	for _, want := range []string{"frame-ancestors 'none'", "object-src 'none'", "base-uri 'none'", "form-action 'self'"} {
		if !strings.Contains(get1, want) {
			t.Errorf("policy lacks %q: %s", want, get1)
		}
	}
	found := false
	for _, d := range strings.Split(get1, ";") {
		d = strings.TrimSpace(d)
		if strings.HasPrefix(d, "script-src ") {
			found = true
			if strings.Contains(d, "'unsafe-inline'") || strings.Contains(d, "'unsafe-eval'") {
				t.Errorf("script-src is unsafe: %s", d)
			}
			if !strings.HasPrefix(d, "script-src 'self' 'sha256-") {
				t.Errorf("hashes must follow 'self': %s", d)
			}
		}
	}
	if !found {
		t.Errorf("no script-src in %s", get1)
	}
}

func TestAssetHasNoCSP(t *testing.T) {
	site := siteWithScript("x()")
	site["assets/app.js"] = &fstest.MapFile{Data: []byte("1")}
	if got := get(spa(site), "/assets/app.js").Header().Get("Content-Security-Policy"); got != "" {
		t.Fatalf("asset carries CSP %q", got)
	}
}
