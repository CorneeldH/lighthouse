package forge

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type secAnswer struct {
	status int
	body   string
}

// secServer answers by "METHOD path" and logs every request as "METHOD path body".
func secServer(t *testing.T, answers map[string]secAnswer) (*GitHub, *[]string) {
	t.Helper()
	var mu sync.Mutex
	var log []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		log = append(log, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(raw)))
		mu.Unlock()
		a, ok := answers[r.Method+" "+r.URL.Path]
		if !ok {
			a = secAnswer{status: 404, body: `{"message":"Not Found"}`}
		}
		w.WriteHeader(a.status)
		_, _ = io.WriteString(w, a.body)
	}))
	t.Cleanup(srv.Close)
	c := New("o/r", "secret-token")
	c.BaseURL = srv.URL
	return c, &log
}

func TestSecurityReadsVisibilityAndAdmin(t *testing.T) {
	c, _ := secServer(t, map[string]secAnswer{
		"GET /repos/o/r":                             {200, `{"visibility":"public","permissions":{"admin":true}}`},
		"GET /repos/o/r/vulnerability-alerts":        {204, ""},
		"GET /repos/o/r/automated-security-fixes":    {200, `{"enabled":false}`},
		"GET /repos/o/r/code-scanning/default-setup": {200, `{"state":"not-configured"}`},
	})
	got, err := c.Security(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Visibility != "public" || !got.Admin {
		t.Errorf("visibility/admin = %q/%v", got.Visibility, got.Admin)
	}
	if got.Alerts.Status != StatusOn || got.SecurityUpdates.Status != StatusOff || got.CodeQL.Status != StatusOff {
		t.Errorf("states = %+v", got)
	}
	if got.CodeQLState != "not-configured" {
		t.Errorf("CodeQLState = %q", got.CodeQLState)
	}
}

func TestSecurityAlertsOff(t *testing.T) {
	c, _ := secServer(t, map[string]secAnswer{
		"GET /repos/o/r": {200, `{"visibility":"public","permissions":{"admin":true}}`},
	})
	got, err := c.Security(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Alerts.Status != StatusOff {
		t.Errorf("alerts = %+v, want off on 404", got.Alerts)
	}
}

func TestSecurityUpdatesOffOn404(t *testing.T) {
	c, _ := secServer(t, map[string]secAnswer{
		"GET /repos/o/r": {200, `{"visibility":"public","permissions":{"admin":true}}`},
		"GET /repos/o/r/automated-security-fixes": {404, `{"message":"Not Found"}`},
	})
	got, err := c.Security(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.SecurityUpdates.Status != StatusOff {
		t.Errorf("security updates = %+v, want off on 404", got.SecurityUpdates)
	}
}

func TestSecurityWithoutAdminIsUnknownAndAsksNoFeatureEndpoint(t *testing.T) {
	c, log := secServer(t, map[string]secAnswer{
		"GET /repos/o/r": {200, `{"visibility":"public","permissions":{"admin":false}}`},
	})
	got, err := c.Security(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]FeatureState{"alerts": got.Alerts, "updates": got.SecurityUpdates, "codeql": got.CodeQL} {
		if f.Status != StatusUnknown || f.Reason == "" {
			t.Errorf("%s = %+v, want unknown with reason", name, f)
		}
	}
	if len(*log) != 1 {
		t.Errorf("requests = %q, want only the repo read", *log)
	}
}

func TestSecurityOneEndpointFailingOnlyMakesThatOneUnknown(t *testing.T) {
	c, _ := secServer(t, map[string]secAnswer{
		"GET /repos/o/r":                             {200, `{"visibility":"public","permissions":{"admin":true}}`},
		"GET /repos/o/r/vulnerability-alerts":        {204, ""},
		"GET /repos/o/r/automated-security-fixes":    {403, `{"message":"Forbidden"}`},
		"GET /repos/o/r/code-scanning/default-setup": {200, `{"state":"configured"}`},
	})
	got, err := c.Security(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.SecurityUpdates.Status != StatusUnknown || got.SecurityUpdates.Reason == "" {
		t.Errorf("updates = %+v", got.SecurityUpdates)
	}
	if got.Alerts.Status != StatusOn || got.CodeQL.Status != StatusOn || got.CodeQLState != "configured" {
		t.Errorf("others = %+v", got)
	}
	if got.Visibility != "public" {
		t.Errorf("visibility = %q", got.Visibility)
	}
}

func TestSecurityRepoReadFailureIsAnError(t *testing.T) {
	c, _ := secServer(t, map[string]secAnswer{"GET /repos/o/r": {500, `{"message":"boom"}`}})
	if _, err := c.Security(context.Background()); err == nil {
		t.Fatal("want error")
	}
}

func TestSecurityInternalVisibilityIsKept(t *testing.T) {
	c, _ := secServer(t, map[string]secAnswer{
		"GET /repos/o/r": {200, `{"visibility":"internal","permissions":{"admin":false}}`},
	})
	got, err := c.Security(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Visibility != "internal" {
		t.Errorf("visibility = %q", got.Visibility)
	}
}

func TestEnableSecurityRequests(t *testing.T) {
	c, log := secServer(t, map[string]secAnswer{
		"PUT /repos/o/r/vulnerability-alerts":          {204, ""},
		"PUT /repos/o/r/automated-security-fixes":      {204, ""},
		"PATCH /repos/o/r/code-scanning/default-setup": {202, `{}`},
	})
	ctx := context.Background()
	for _, r := range []SecurityRequest{
		{Feature: FeatureAlerts},
		{Feature: FeatureSecurityUpdates},
		{Feature: FeatureCodeQL, Languages: []string{"go", "actions"}},
	} {
		if err := c.EnableSecurity(ctx, r); err != nil {
			t.Fatalf("%s: %v", r.Feature, err)
		}
	}
	want := []string{
		"PUT /repos/o/r/vulnerability-alerts",
		"PUT /repos/o/r/automated-security-fixes",
		`PATCH /repos/o/r/code-scanning/default-setup {"state":"configured","languages":["go","actions"]}`,
	}
	if strings.Join(*log, "\n") != strings.Join(want, "\n") {
		t.Errorf("requests = %q, want %q", *log, want)
	}
}

func TestEnableSecurityForbiddenIsAnError(t *testing.T) {
	c, _ := secServer(t, map[string]secAnswer{
		"PUT /repos/o/r/vulnerability-alerts": {403, `{"message":"Forbidden"}`},
	})
	if err := c.EnableSecurity(context.Background(), SecurityRequest{Feature: FeatureAlerts}); err == nil {
		t.Fatal("want error")
	}
}

func TestEnableSecurityUnknownFeature(t *testing.T) {
	c, _ := secServer(t, nil)
	if err := c.EnableSecurity(context.Background(), SecurityRequest{Feature: "nope"}); err == nil {
		t.Fatal("want error")
	}
}
