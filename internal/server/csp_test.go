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

// directive returns the directive of policy that starts with name, or "".
func directive(policy, name string) string {
	for _, d := range strings.Split(policy, ";") {
		if d = strings.TrimSpace(d); strings.HasPrefix(d, name+" ") {
			return d
		}
	}
	return ""
}

func TestIndexCSPShape(t *testing.T) {
	h := spa(siteWithScript("x()"))
	policy := get(h, "/").Header().Get("Content-Security-Policy")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/", nil))
	if got := rec.Header().Get("Content-Security-Policy"); got != policy || got == "" {
		t.Fatalf("HEAD policy %q, GET policy %q", got, policy)
	}
	for _, want := range []string{"frame-ancestors 'none'", "object-src 'none'", "base-uri 'none'", "form-action 'self'"} {
		if directive(policy, strings.Fields(want)[0]) != want {
			t.Errorf("policy lacks %q: %s", want, policy)
		}
	}
}

func TestScriptSrcIsStrict(t *testing.T) {
	script := directive(contentSecurityPolicy([]byte("<script>x()</script>")), "script-src")
	if strings.Contains(script, "'unsafe-inline'") || strings.Contains(script, "'unsafe-eval'") {
		t.Errorf("script-src is unsafe: %s", script)
	}
	if !strings.HasPrefix(script, "script-src 'self' 'sha256-") {
		t.Errorf("hashes must follow 'self': %s", script)
	}
}

func TestCSPWithoutInlineScript(t *testing.T) {
	policy := contentSecurityPolicy([]byte(`<script src="/x.js"></script>`))
	if got := directive(policy, "script-src"); got != "script-src 'self'" {
		t.Fatalf("script-src = %q", got)
	}
	if strings.Contains(policy, "sha256-") {
		t.Fatalf("unexpected hash: %s", policy)
	}
}

func TestNoIndexNoCSP(t *testing.T) {
	site := fstest.MapFS{"assets/app.js": {Data: []byte("1")}}
	rec := get(spa(site), "/")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != "" {
		t.Fatalf("404 carries CSP %q", got)
	}
}

func TestAssetHasNoCSP(t *testing.T) {
	site := siteWithScript("x()")
	site["assets/app.js"] = &fstest.MapFile{Data: []byte("1")}
	if got := get(spa(site), "/assets/app.js").Header().Get("Content-Security-Policy"); got != "" {
		t.Fatalf("asset carries CSP %q", got)
	}
}

func TestIndexPathsAllCarryCSP(t *testing.T) {
	site := fstest.MapFS{"index.html": {Data: []byte("<html><script>x()</script></html>")}}
	want := get(spa(site), "/").Header().Get("Content-Security-Policy")
	if want == "" {
		t.Fatal("index has no CSP")
	}
	for _, p := range []string{"/index.html", "/index.html/", "/index.html%2F.", "/deep/link"} {
		if got := get(spa(site), p).Header().Get("Content-Security-Policy"); got != want {
			t.Errorf("%s: CSP = %q, want %q", p, got, want)
		}
	}
}

func TestInlineScriptHashIgnoresLineEndingStyle(t *testing.T) {
	lf := inlineScriptHashes([]byte("<script>a\nb\n</script>"))
	crlf := inlineScriptHashes([]byte("<script>a\r\nb\r\n</script>"))
	if len(lf) != 1 || len(crlf) != 1 || lf[0] != crlf[0] {
		t.Errorf("lf = %v, crlf = %v, want equal", lf, crlf)
	}
}
