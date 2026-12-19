package hubsync

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

const (
	hubVersion = "hub-1"
	tokenDesk  = "tok-desk"
	tokenNew   = "tok-new"
)

type hubFixture struct {
	db      *sql.DB
	h       http.Handler
	tokens  map[string]string // machine -> token file
	tempDir string
}

func newHubFixture(t *testing.T) *hubFixture {
	t.Helper()
	f := &hubFixture{db: openDB(t), tokens: map[string]string{}, tempDir: t.TempDir()}
	machines := map[string]hostconfig.HubMachine{}
	for name, tok := range map[string]string{machineLaptop: tokenValue, machineDesk: tokenDesk} {
		path := filepath.Join(f.tempDir, name+".token")
		f.tokens[name] = path
		f.writeToken(t, name, tok+"\n")
		machines[name] = hostconfig.HubMachine{TokenFile: path}
	}
	f.h = NewHandler(HandlerDeps{
		Hub: hostconfig.Hub{Machine: "hub", Machines: machines}, DB: f.db, Version: hubVersion,
		Now: func() time.Time { return tNext },
	})
	return f
}

func (f *hubFixture) writeToken(t *testing.T, machine, content string) {
	t.Helper()
	if err := os.WriteFile(f.tokens[machine], []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func body(t *testing.T, req Request) []byte {
	t.Helper()
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func laptopReq(items ...Item) Request {
	return Request{Protocol: ProtocolVersion, Version: senderVersion, Machine: machineLaptop, Items: items}
}

// post sends data with the bearer token (none when token is "") and decodes the answer.
func (f *hubFixture) post(t *testing.T, token string, data []byte) (int, Response) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, ingestPath, bytes.NewReader(data))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return f.do(t, r)
}

func (f *hubFixture) do(t *testing.T, r *http.Request) (int, Response) {
	t.Helper()
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	var resp Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("answer %d is no JSON: %q", w.Code, w.Body.String())
	}
	if resp.Protocol != ProtocolVersion || resp.Version != hubVersion {
		t.Errorf("answer %d carries protocol %d version %q, want %d %q", w.Code, resp.Protocol, resp.Version, ProtocolVersion, hubVersion)
	}
	return w.Code, resp
}

func (f *hubFixture) wantNoFindings(t *testing.T) {
	t.Helper()
	if n := f.findings(t); n != 0 {
		t.Errorf("findings = %d, want 0", n)
	}
}

func (f *hubFixture) findings(t *testing.T) int {
	t.Helper()
	return countOf(t, f.db, `SELECT count(*) FROM findings`)
}

func TestHandlerNoHeader401(t *testing.T) {
	f := newHubFixture(t)
	if code, _ := f.post(t, "", body(t, laptopReq(findingItem(1, findingF1, severityLow)))); code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", code)
	}
	f.wantNoFindings(t)
}

func TestHandlerUnknownToken403(t *testing.T) {
	f := newHubFixture(t)
	if code, _ := f.post(t, "nope", body(t, laptopReq(findingItem(1, findingF1, severityLow)))); code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", code)
	}
	f.wantNoFindings(t)
}

func TestHandlerMachineMismatch403(t *testing.T) {
	f := newHubFixture(t)
	// The desk token with machine laptop in the request.
	if code, _ := f.post(t, tokenDesk, body(t, laptopReq(findingItem(1, findingF1, severityLow)))); code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", code)
	}
	f.wantNoFindings(t)
}

func TestHandlerReadsTokenPerRequest(t *testing.T) {
	f := newHubFixture(t)
	data := body(t, laptopReq(findingItem(1, findingF1, severityLow)))
	if code, _ := f.post(t, tokenValue, data); code != http.StatusOK {
		t.Fatalf("first status = %d, want 200", code)
	}
	f.writeToken(t, machineLaptop, tokenNew)
	if code, _ := f.post(t, tokenValue, data); code != http.StatusForbidden {
		t.Errorf("old token status = %d, want 403", code)
	}
	if code, _ := f.post(t, tokenNew, data); code != http.StatusOK {
		t.Errorf("new token status = %d, want 200", code)
	}
}

func TestHandlerEmptyTokenFile500(t *testing.T) {
	cases := map[string]func(t *testing.T, f *hubFixture){
		"empty":   func(t *testing.T, f *hubFixture) { f.writeToken(t, machineDesk, " \n") },
		"missing": func(t *testing.T, f *hubFixture) { _ = os.Remove(f.tokens[machineDesk]) },
	}
	for name, breakFile := range cases {
		t.Run(name, func(t *testing.T) {
			f := newHubFixture(t)
			breakFile(t, f)
			for _, token := range []string{tokenValue, " "} {
				if code, _ := f.post(t, token, body(t, laptopReq())); code != http.StatusInternalServerError {
					t.Errorf("token %q: status = %d, want 500", token, code)
				}
			}
		})
	}
}

func TestHandlerProtocolMismatch409CarriesVersions(t *testing.T) {
	f := newHubFixture(t)
	req := laptopReq(findingItem(1, findingF1, severityLow))
	req.Protocol = ProtocolVersion + 1
	if code, _ := f.post(t, tokenValue, body(t, req)); code != http.StatusConflict {
		t.Errorf("status = %d, want 409", code)
	}
	f.wantNoFindings(t)
}

func TestHandler413(t *testing.T) {
	f := newHubFixture(t)
	big := laptopReq()
	big.Log = []LogLine{{FileKey: fileKeyLog, Line: strings.Repeat("x", MaxRequestBytes)}}
	data := body(t, big)
	if code, _ := f.post(t, tokenValue, data); code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want 413", code)
	}
	r := httptest.NewRequest(http.MethodPost, ingestPath, bytes.NewReader(data))
	r.ContentLength = -1 // a body without a length is cut off at the limit as well
	r.Header.Set("Authorization", "Bearer "+tokenValue)
	if code, _ := f.do(t, r); code != http.StatusRequestEntityTooLarge {
		t.Errorf("status without Content-Length = %d, want 413", code)
	}
	if n := countOf(t, f.db, `SELECT count(*) FROM hub_levellog`); n != 0 {
		t.Errorf("log lines = %d, want 0", n)
	}
}

func TestHandler400OnRejected(t *testing.T) {
	f := newHubFixture(t)
	bad := findingItem(2, "bad", severityLow)
	bad.Refs = nil // a finding needs a trajectory
	code, resp := f.post(t, tokenValue, body(t, laptopReq(findingItem(1, findingF1, severityLow), bad)))
	if code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", code)
	}
	if len(resp.Rejected) != 1 || resp.Rejected[0].Index != 1 {
		t.Errorf("rejected = %+v, want index 1", resp.Rejected)
	}
	if code, _ := f.post(t, tokenValue, []byte(`{"protocol":`)); code != http.StatusBadRequest {
		t.Errorf("broken JSON status = %d, want 400", code)
	}
	f.wantNoFindings(t)
}

func TestHandlerResponseCarriesVersions(t *testing.T) {
	f := newHubFixture(t)
	code, resp := f.post(t, tokenValue, body(t, laptopReq(findingItem(1, findingF1, severityLow))))
	if code != http.StatusOK || len(resp.Rejected) != 0 {
		t.Errorf("status = %d rejected %+v, want 200 and none", code, resp.Rejected)
	}
	if got := text(t, f.db, `SELECT last_sent FROM hub_machines WHERE machine = ?`, machineLaptop); got != "2026-05-01T12:00:00Z" {
		t.Errorf("last_sent = %q, want the handler's now", got)
	}
}

func TestHandlerAcceptsSend(t *testing.T) {
	f := newHubFixture(t)
	srv := httptest.NewServer(f.h)
	t.Cleanup(srv.Close)
	env := sendEnv(t, seedWork(t), srv.URL)
	res := mustSend(t, env)
	if res.HubVersion != hubVersion {
		t.Errorf("hub version = %q, want %q", res.HubVersion, hubVersion)
	}
	got := text(t, f.db, `SELECT s.source_id || '|' || u.model FROM usage u JOIN sessions s ON s.id = u.session_id`)
	if got != "laptop:sess-a|opus" {
		t.Errorf("usage on hub = %q, want laptop:sess-a|opus", got)
	}
	if n := f.findings(t); n != 1 {
		t.Errorf("findings = %d, want 1", n)
	}
}

// TestHandler500LogsCauseNotInAnswer: a failure of the hub itself answers a generic 500, and
// the cause goes to the hub's log, never into the answer.
func TestHandler500LogsCauseNotInAnswer(t *testing.T) {
	f := newHubFixture(t)
	var log bytes.Buffer
	f.h = NewHandler(HandlerDeps{
		Hub: hostconfig.Hub{Machines: map[string]hostconfig.HubMachine{machineLaptop: {TokenFile: f.tokens[machineLaptop]}}},
		DB:  f.db, Version: hubVersion, Log: &log,
	})
	if err := f.db.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, ingestPath, bytes.NewReader(body(t, laptopReq())))
	r.Header.Set("Authorization", "Bearer "+tokenValue)
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "closed") {
		t.Errorf("answer = %d %q; want 500 without the cause", w.Code, w.Body.String())
	}
	if got := log.String(); !strings.Contains(got, "laptop") || !strings.Contains(got, "database is closed") {
		t.Errorf("hub log = %q; want the machine and the cause", got)
	}
}

// TestHandlerTokenOfTwoMachines500: two machines whose token files hold the same token cannot be
// told apart; the hub refuses rather than pick one, and names no machine in the answer.
func TestHandlerTokenOfTwoMachines500(t *testing.T) {
	f := newHubFixture(t)
	f.writeToken(t, machineDesk, tokenValue+"\n")
	code, _ := f.post(t, tokenValue, body(t, laptopReq()))
	if code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500 for a token two machines share", code)
	}
	if n := countOf(t, f.db, `SELECT count(*) FROM hub_machines`); n != 0 {
		t.Errorf("hub_machines = %d, want 0: nothing ingested", n)
	}
}
