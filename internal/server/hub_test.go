package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/hubsync"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	hubIngestURL = "/api/hub/ingest"
	hubLevelURL  = "/api/hub/level?repo=o/r"
	hubToken     = "tok-laptop"
	hubMachine   = "laptop"
	hubComponent = "md-link-check"
)

func hubDeps(t *testing.T) (Deps, *store.Store) {
	t.Helper()
	st, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	tok := filepath.Join(t.TempDir(), "laptop.token")
	if err := os.WriteFile(tok, []byte(hubToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hub := hostconfig.Hub{Machine: "hub", Machines: map[string]hostconfig.HubMachine{hubMachine: {TokenFile: tok}}}
	d := testDeps(stubSource{}, nil)
	d.HubIngest = hubsync.NewHandler(hubsync.HandlerDeps{Hub: hub, DB: st.DB, Version: "test"})
	d.HubLevel = func(ctx context.Context, repo string) (hubsync.HubLevelReport, error) {
		return hubsync.Level(ctx, st.DB, repo, time.Time{}, nil, hub.Machine)
	}
	return d, st
}

func postHub(h http.Handler, token string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, hubIngestURL, bytes.NewReader(body))
	req.Host = "127.0.0.1"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func getHubLevel(h http.Handler) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, hubLevelURL, nil)
	req.Host = "127.0.0.1"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func logRequest(t *testing.T) []byte {
	t.Helper()
	data, err := json.Marshal(hubsync.Request{
		Protocol: hubsync.ProtocolVersion, Version: "v", Machine: hubMachine,
		Items: []hubsync.Item{},
		Log: []hubsync.LogLine{{FileKey: "k", Offset: 1, Repo: "o/r", Component: hubComponent,
			At: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC), Line: "x"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestHubIngestRouteOffWithoutDep(t *testing.T) {
	d, _ := hubDeps(t)
	d.HubIngest, d.HubLevel = nil, nil
	h := New(testSite(), d)
	if rec := postHub(h, hubToken, logRequest(t)); rec.Code != http.StatusNotFound {
		t.Errorf("ingest status = %d, want 404", rec.Code)
	}
	if rec := get(h, "/api/hub/level"); rec.Code != http.StatusNotFound {
		t.Errorf("level status = %d, want 404", rec.Code)
	}
}

func TestHubIngestRouteRequiresToken(t *testing.T) {
	d, _ := hubDeps(t)
	if rec := postHub(New(testSite(), d), "", logRequest(t)); rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401: %s", rec.Code, rec.Body)
	}
}

func TestHubIngestThroughServerNewWritesRow(t *testing.T) {
	d, st := hubDeps(t)
	rec := postHub(New(testSite(), d), hubToken, logRequest(t))
	if rec.Code/100 != 2 {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var n int
	if err := st.DB.QueryRow(`SELECT count(*) FROM hub_levellog WHERE machine = ?`, hubMachine).Scan(&n); err != nil || n != 1 {
		t.Errorf("hub_levellog rows = %d (%v), want 1", n, err)
	}
}

func TestHubLevelEndpointJSON(t *testing.T) {
	d, _ := hubDeps(t)
	h := New(testSite(), d)
	if rec := postHub(h, hubToken, logRequest(t)); rec.Code/100 != 2 {
		t.Fatalf("ingest status = %d: %s", rec.Code, rec.Body)
	}
	rec := getHubLevel(h)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var rep hubsync.HubLevelReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Counts[hubComponent][hubMachine] != 1 || len(rep.Machines) != 1 || rep.Machines[0].Machine != hubMachine {
		t.Errorf("report = %+v", rep)
	}
}
