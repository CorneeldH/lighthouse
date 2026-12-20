package hubsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/telemetry"

	// A go test that runs from a git hook inherits GIT_DIR; without this import the fixture
	// repositories of the tests would point into the real repository (#463).
	_ "github.com/CorneeldH/lighthouse/internal/gitenvscrub"
)

const (
	machineLaptop = "laptop"
	tokenValue    = "tok-1"
	senderVersion = "test-1"
	homeDir       = "/home/u"
	findingBad    = "bad"
	componentWT   = "worktree-check"
)

// call is one request the fake hub received.
type call struct {
	req  Request
	body []byte
	auth string
}

// fakeHub is a hub that records every request and answers with respond.
type fakeHub struct {
	mu      sync.Mutex
	calls   []call
	respond func(n int, c call) (int, Response)
}

func newHub(t *testing.T, respond func(n int, c call) (int, Response)) (*fakeHub, *httptest.Server) {
	t.Helper()
	h := &fakeHub{respond: respond}
	srv := httptest.NewServer(http.HandlerFunc(h.serve))
	t.Cleanup(srv.Close)
	return h, srv
}

func (h *fakeHub) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	c := call{body: body, auth: r.Header.Get("Authorization")}
	_ = json.Unmarshal(body, &c.req)
	if r.URL.Path != "/api/hub/ingest" || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	h.mu.Lock()
	n := len(h.calls)
	h.calls = append(h.calls, c)
	h.mu.Unlock()
	status, resp := h.respond(n, c)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *fakeHub) received() []call {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]call(nil), h.calls...)
}

// accept answers 200 under version v.
func accept(v string) func(int, call) (int, Response) {
	return func(int, call) (int, Response) {
		return http.StatusOK, Response{Protocol: ProtocolVersion, Version: v}
	}
}

func status(code int) func(int, call) (int, Response) {
	return func(int, call) (int, Response) {
		return code, Response{Protocol: ProtocolVersion, Version: hubV1}
	}
}

func sendEnv(t *testing.T, db *sql.DB, url string) SendEnv {
	t.Helper()
	tok := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tok, []byte(tokenValue+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return SendEnv{
		Hub:     hostconfig.Hub{URL: url, TokenFile: tok, Machine: machineLaptop},
		DB:      db,
		State:   State{Dir: filepath.Join(t.TempDir(), "state")},
		Home:    homeDir,
		Version: senderVersion,
	}
}

func mustSend(t *testing.T, env SendEnv) SendResult {
	t.Helper()
	res, err := Send(context.Background(), env)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	return res
}

func rowsCursor(t *testing.T, s State) int64 {
	t.Helper()
	n, err := s.RowsCursor()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// sentItems lists the non-parent items of the accepted requests, in arrival order.
func sentItems(calls []call, accepted func(call) bool) []Item {
	var out []Item
	for _, c := range calls {
		if !accepted(c) {
			continue
		}
		for _, it := range c.req.Items {
			if !it.Parent {
				out = append(out, it)
			}
		}
	}
	return out
}

func all(call) bool { return true }

func hasItem(items []Item, table, sourceID string) bool {
	_, it := find(items, table, sourceID, false)
	return it != nil
}

func TestSendAdvancesCursorOn2xx(t *testing.T) {
	db := openDB(t)
	sid := seedSession(t, db, keyA)
	seedUsage(t, db, sid, "u1", modelOpus)
	seedFinding(t, db, "f1", "high", "")
	hub, srv := newHub(t, accept(hubV1))
	env := sendEnv(t, db, srv.URL)
	res := mustSend(t, env)
	if got, want := rowsCursor(t, env.State), maxSeq(t, db); got != want {
		t.Errorf("rows cursor = %d, want %d", got, want)
	}
	calls := hub.received()
	if len(calls) != 1 {
		t.Fatalf("requests = %d, want 1", len(calls))
	}
	c := calls[0]
	head := [4]any{c.auth, c.req.Machine, c.req.Version, c.req.Protocol}
	if want := [4]any{"Bearer tok-1", machineLaptop, senderVersion, ProtocolVersion}; head != want {
		t.Errorf("request head = %v, want %v", head, want)
	}
	items := sentItems(calls, all)
	if !hasItem(items, tabUsage, "u1") || !hasItem(items, tabFindings, "f1") {
		t.Errorf("items = %+v; want usage u1 and finding f1", items)
	}
	if res.Items != len(items) || res.HubVersion != hubV1 {
		t.Errorf("result = %+v, want Items %d and HubVersion v1", res, len(items))
	}
}

func TestSendKeepsCursorOn500(t *testing.T) {
	db := openDB(t)
	seedFinding(t, db, "f1", "low", "")
	_, ok := newHub(t, accept(hubV1))
	env := sendEnv(t, db, ok.URL)
	mustSend(t, env)
	before := rowsCursor(t, env.State)
	seedFinding(t, db, "f2", "low", "")
	_, bad := newHub(t, status(http.StatusInternalServerError))
	env.Hub.URL = bad.URL
	_, err := Send(context.Background(), env)
	if err == nil || errors.Is(err, ErrRefused) {
		t.Fatalf("Send on 500: err = %v, want a plain error", err)
	}
	if got := rowsCursor(t, env.State); got != before {
		t.Errorf("rows cursor = %d after 500, want %d", got, before)
	}
}

func TestSendRefusalHoldsCursorAndWritesState(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			db := openDB(t)
			seedFinding(t, db, "f1", "low", "")
			_, srv := newHub(t, status(code))
			env := sendEnv(t, db, srv.URL)
			if _, err := Send(context.Background(), env); !errors.Is(err, ErrRefused) {
				t.Fatalf("err = %v, want ErrRefused", err)
			}
			if got := rowsCursor(t, env.State); got != 0 {
				t.Errorf("rows cursor = %d, want 0", got)
			}
			r, found, err := env.State.Refused()
			if err != nil || !found || r.Status != code {
				t.Fatalf("Refused = %+v, %v, %v; want status %d", r, found, err, code)
			}
			_, okSrv := newHub(t, accept(hubV1))
			env.Hub.URL = okSrv.URL
			mustSend(t, env)
			if _, found, _ := env.State.Refused(); found {
				t.Error("refusal still recorded after a 2xx")
			}
		})
	}
}

// seedFindings records n findings fa, fb, ..., each in its own trajectory (issue 1..n), so every
// finding needs a trajectory parent of its own.
func seedFindings(t *testing.T, db *sql.DB, n int, severity string) {
	t.Helper()
	for i := range n {
		id := "f" + string(rune('a'+i))
		_, _, err := telemetry.RecordFinding(context.Background(), db, telemetry.FindingRecord{
			Origin: origin(id), Repo: repoName, Issue: i + 1, Component: "plan_review",
			FindingKey: id, Severity: severity, RecordSum: "sum",
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestSend413SplitsAndKeepsOrder(t *testing.T) {
	db := openDB(t)
	seedFindings(t, db, 8, "low")
	// From this cursor on only the findings are new: their trajectories travel as Parent items,
	// which every split request must carry itself.
	after := maxSeq(t, db)
	seedFindings(t, db, 8, "high")
	const limit = 1500
	var env SendEnv
	var mu sync.Mutex
	confirmed := after
	var cursorErrs []string
	hub, srv := newHub(t, func(_ int, c call) (int, Response) {
		mu.Lock()
		defer mu.Unlock()
		if cur, _ := env.State.RowsCursor(); cur > confirmed {
			cursorErrs = append(cursorErrs, "cursor passed the highest confirmed seq")
		}
		if len(c.body) > limit {
			return http.StatusRequestEntityTooLarge, Response{Protocol: ProtocolVersion, Version: hubV1}
		}
		for _, it := range c.req.Items {
			if !it.Parent && it.Seq > confirmed {
				confirmed = it.Seq
			}
		}
		return http.StatusOK, Response{Protocol: ProtocolVersion, Version: hubV1}
	})
	env = sendEnv(t, db, srv.URL)
	if err := env.State.SetRowsCursor(after); err != nil {
		t.Fatal(err)
	}
	mustSend(t, env)
	if len(cursorErrs) > 0 {
		t.Error(cursorErrs[0])
	}
	small := func(c call) bool { return len(c.body) <= limit }
	assertSplitDelivery(t, hub.received(), small)
	if got, want := rowsCursor(t, env.State), maxSeq(t, db); got != want {
		t.Errorf("rows cursor = %d, want %d", got, want)
	}
}

// assertSplitDelivery checks that more than one request was accepted, that every finding arrived
// once in ascending Seq, and that each accepted request carries the trajectory of its findings
// before them.
func assertSplitDelivery(t *testing.T, calls []call, accepted func(call) bool) {
	t.Helper()
	n := 0
	for _, c := range calls {
		if accepted(c) {
			n++
			assertParentsFirst(t, c.req.Items)
		}
	}
	if n < 2 {
		t.Fatalf("accepted requests = %d, want the batch split in more than one", n)
	}
	items := sentItems(calls, accepted)
	for _, it := range items {
		if it.Table != tabFindings {
			t.Errorf("non-parent %s item sent; want only findings", it.Table)
		}
	}
	if len(items) != 8 {
		t.Fatalf("findings delivered = %d, want 8: %+v", len(items), items)
	}
	for i := 1; i < len(items); i++ {
		if items[i].Seq <= items[i-1].Seq {
			t.Errorf("seq %d after %d: not ascending", items[i].Seq, items[i-1].Seq)
		}
	}
}

func assertParentsFirst(t *testing.T, items []Item) {
	t.Helper()
	seen := map[string]bool{}
	for _, it := range items {
		for _, ref := range it.Refs {
			if !seen[refKey(ref)] {
				t.Errorf("item %s before its parent %s in one request", it.SourceID, refKey(ref))
			}
		}
		seen[itemKey(it)] = true
	}
}

// rejectBad answers 400 for the request that holds finding "bad", naming it, and 200 otherwise.
func rejectBad(v string) func(int, call) (int, Response) { return rejectItem(v, findingBad, 1) }

// rejectItem answers 400 for the request that holds the item with source id id, naming its index
// times times, and 200 otherwise.
func rejectItem(v, id string, times int) func(int, call) (int, Response) {
	return func(_ int, c call) (int, Response) {
		for i, it := range c.req.Items {
			if it.SourceID == id && !it.Parent {
				rejected := make([]Rejected, times)
				for k := range rejected {
					rejected[k] = Rejected{Index: i, Reason: "broken"}
				}
				return http.StatusBadRequest, Response{Protocol: ProtocolVersion, Version: v, Rejected: rejected}
			}
		}
		return http.StatusOK, Response{Protocol: ProtocolVersion, Version: v}
	}
}

func seedWithBad(t *testing.T, db *sql.DB) {
	t.Helper()
	seedFinding(t, db, "f1", "low", "")
	seedFinding(t, db, findingBad, "low", "")
	seedFinding(t, db, "f2", "low", "")
}

// wantQuarantined checks that the quarantine holds exactly one entry: source id, hub version and
// reason.
func wantQuarantined(t *testing.T, s State, want [3]string) {
	t.Helper()
	q, err := s.Quarantine()
	if err != nil || len(q) != 1 {
		t.Fatalf("quarantine = %+v, %v; want one entry", q, err)
	}
	if got := [3]string{q[0].Item.SourceID, q[0].HubVersion, q[0].Reason}; got != want {
		t.Errorf("quarantined = %q, want %q", got, want)
	}
}

func TestSend400QuarantinesOneAndSendsRest(t *testing.T) {
	db := openDB(t)
	seedWithBad(t, db)
	hub, srv := newHub(t, rejectBad(hubV1))
	env := sendEnv(t, db, srv.URL)
	res := mustSend(t, env)
	ok := func(c call) bool { return !strings.Contains(string(c.body), `"`+findingBad+`"`) }
	items := sentItems(hub.received(), ok)
	if !hasItem(items, tabFindings, "f1") || !hasItem(items, tabFindings, "f2") || hasItem(items, tabFindings, findingBad) {
		t.Errorf("accepted items = %+v; want f1 and f2 without bad", items)
	}
	wantQuarantined(t, env.State, [3]string{findingBad, hubV1, "broken"})
	if res.Quarantined != 1 {
		t.Errorf("Quarantined = %d, want 1", res.Quarantined)
	}
	if got, want := rowsCursor(t, env.State), maxSeq(t, db); got != want {
		t.Errorf("rows cursor = %d, want %d", got, want)
	}
}

func TestSendRequeuesQuarantineOnHubVersionChange(t *testing.T) {
	db := openDB(t)
	seedWithBad(t, db)
	_, srv1 := newHub(t, rejectBad(hubV1))
	env := sendEnv(t, db, srv1.URL)
	mustSend(t, env)

	same, srvSame := newHub(t, accept(hubV1))
	env.Hub.URL, env.State = srvSame.URL, State{Dir: env.State.Dir}
	mustSend(t, env)
	if hasItem(sentItems(same.received(), all), tabFindings, findingBad) {
		t.Error("quarantined item resent under the same hub version")
	}

	next, srv2 := newHub(t, accept(hubV2))
	env.Hub.URL, env.State = srv2.URL, State{Dir: env.State.Dir}
	mustSend(t, env)
	if !hasItem(sentItems(next.received(), all), tabFindings, findingBad) {
		t.Errorf("bad not resent under a new hub version: %+v", next.received())
	}
	if q, err := env.State.Quarantine(); err != nil || len(q) != 0 {
		t.Errorf("quarantine = %+v, %v; want empty after the 2xx", q, err)
	}
}

func TestSendSecondRunSendsNothing(t *testing.T) {
	db := openDB(t)
	sid := seedSession(t, db, keyA)
	seedUsage(t, db, sid, "u1", modelOpus)
	hub, srv := newHub(t, accept(hubV1))
	env := sendEnv(t, db, srv.URL)
	mustSend(t, env)
	first := len(hub.received())
	res := mustSend(t, env)
	if res.Items != 0 || res.Log != 0 || len(hub.received()) != first {
		t.Errorf("second run = %+v with %d new requests; want nothing sent", res, len(hub.received())-first)
	}
}

func TestSendSkipsWhenLocked(t *testing.T) {
	db := openDB(t)
	seedFinding(t, db, "f1", "low", "")
	hub, srv := newHub(t, accept(hubV1))
	env := sendEnv(t, db, srv.URL)
	unlock, ok, err := env.State.TryLock()
	if err != nil || !ok {
		t.Fatalf("TryLock = %v, %v", ok, err)
	}
	defer unlock()
	res := mustSend(t, env)
	if !res.Skipped || len(hub.received()) != 0 {
		t.Errorf("result = %+v with %d requests; want skipped, none sent", res, len(hub.received()))
	}
}

func TestSendNoURLIsNoop(t *testing.T) {
	db := openDB(t)
	seedFinding(t, db, "f1", "low", "")
	env := sendEnv(t, db, "")
	res := mustSend(t, env)
	if !res.Skipped {
		t.Errorf("result = %+v, want Skipped", res)
	}
	if _, err := os.Stat(env.State.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("state dir touched without a hub url: %v", err)
	}
}

// gitRepo makes an empty git repository; its logbook goes under the XDG_STATE_HOME the test set.
func gitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	return dir
}

func appendLog(t *testing.T, root, line string) {
	t.Helper()
	if err := levellog.Append(root, componentWT, line, t0); err != nil {
		t.Fatal(err)
	}
}

func fileKey(t *testing.T, root string) string {
	t.Helper()
	k, err := levellog.FileKey(root)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// genKey is the file key of the current generation of root's logbook, as the lines travel.
func genKey(t *testing.T, root string) string {
	t.Helper()
	head, err := levellog.Head(root)
	if err != nil || head == "" {
		t.Fatalf("Head = %q, %v", head, err)
	}
	return fileKey(t, root) + "-" + head
}

func logSize(t *testing.T, root string) int64 {
	t.Helper()
	dir, err := levellog.Dir()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, fileKey(t, root)+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

func sentLog(calls []call) []LogLine {
	var out []LogLine
	for _, c := range calls {
		out = append(out, c.req.Log...)
	}
	return out
}

func TestSendScrubsHomeInLogLines(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := gitRepo(t)
	appendLog(t, root, "blocked a write in /home/u/repo/x.go")
	db := openDB(t)
	hub, srv := newHub(t, accept(hubV1))
	env := sendEnv(t, db, srv.URL)
	env.Repos = []LogRepo{{Root: root, Slug: repoName}}
	res := mustSend(t, env)
	lines := sentLog(hub.received())
	if len(lines) != 1 || res.Log != 1 {
		t.Fatalf("log lines = %+v (result %+v), want 1", lines, res)
	}
	got := lines[0]
	want := LogLine{FileKey: genKey(t, root), Offset: 0, Repo: repoName, Component: componentWT, At: t0,
		Line: "blocked a write in ~/repo/x.go"}
	if got != want {
		t.Errorf("log line = %+v, want %+v", got, want)
	}
	if strings.Contains(string(hub.received()[0].body), homeDir) {
		t.Error("home dir on the wire")
	}
}

func TestSendLogCursorPerFile(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	a, b := gitRepo(t), gitRepo(t)
	appendLog(t, a, "one")
	appendLog(t, a, "two")
	appendLog(t, b, "three")
	db := openDB(t)
	hub, srv := newHub(t, accept(hubV1))
	env := sendEnv(t, db, srv.URL)
	env.Repos = []LogRepo{{Root: a, Slug: "o/a"}, {Root: b, Slug: "o/b"}}
	mustSend(t, env)
	sizeA := logSize(t, a)
	wantLog(t, env.State, genKey(t, a), sizeA)
	wantLog(t, env.State, genKey(t, b), logSize(t, b))

	appendLog(t, a, "four")
	before := len(hub.received())
	mustSend(t, env)
	lines := sentLog(hub.received()[before:])
	if len(lines) != 1 || lines[0].Line != "four" || lines[0].Offset != sizeA || lines[0].Repo != "o/a" {
		t.Errorf("second run log = %+v; want only line four at offset %d", lines, sizeA)
	}
	wantLog(t, env.State, genKey(t, a), logSize(t, a))
}

func seedLedgerFinding(t *testing.T, db *sql.DB, sourceID string) {
	t.Helper()
	_, _, err := telemetry.RecordFinding(context.Background(), db, telemetry.FindingRecord{
		Origin: telemetry.Origin{Source: "sdd-ledger", SourceID: sourceID, RecordedAt: t0},
		Repo:   repoName, Issue: 5, Component: "task_review", FindingKey: "task-1-ruling-1", RecordSum: "sum",
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNoAbsolutePathsOrHomeInSourceIDs(t *testing.T) {
	db := openDB(t)
	seedLedgerFinding(t, db, "/home/u/repo/.lighthouse/work/plans/p-issue-5.md#1#1")
	seedLedgerFinding(t, db, "/elsewhere/plans/q.md#2#1")
	err := telemetry.InTransaction(context.Background(), db, func(tx *telemetry.Tx) error {
		_, _, err := tx.DeleteChain(context.Background(), "sdd-ledger", "/elsewhere/", "")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	hub, srv := newHub(t, accept(hubV1))
	env := sendEnv(t, db, srv.URL)
	env.Roots = PathRoots{DataDir: "/data", RepoDir: "/home/u/repo"}
	mustSend(t, env)
	calls := hub.received()
	if len(calls) != 1 {
		t.Fatalf("requests = %d, want 1", len(calls))
	}
	body := string(calls[0].body)
	for _, bad := range []string{homeDir, `"/elsewhere`, `"source_id":"/`} {
		if strings.Contains(body, bad) {
			t.Errorf("wire body contains %q: %s", bad, body)
		}
	}
	var ids []string
	for _, it := range calls[0].req.Items {
		if it.Table == tabFindings {
			ids = append(ids, it.SourceID)
		}
	}
	want := []string{"e9ff1921d612#1#1", "d5619ade173e#2#1"}
	if strings.Join(ids, " ") != strings.Join(want, " ") {
		t.Errorf("finding source ids = %q, want %q", ids, want)
	}
}

// tooLargeWithBad answers 413 for every request that holds finding "bad", and 200 otherwise.
func tooLargeWithBad(n int, c call) (int, Response) { return tooLargeWith(findingBad)(n, c) }

// tooLargeWith answers 413 for every request that holds the string id, and 200 otherwise.
func tooLargeWith(id string) func(int, call) (int, Response) {
	return func(_ int, c call) (int, Response) {
		if holds(c, id) {
			return http.StatusRequestEntityTooLarge, Response{}
		}
		return http.StatusOK, Response{Protocol: ProtocolVersion, Version: hubV1}
	}
}

func holds(c call, id string) bool { return strings.Contains(string(c.body), `"`+id+`"`) }

func TestSend413OnOneItemQuarantinesIt(t *testing.T) {
	db := openDB(t)
	// bad comes last, so only the quarantine lets the cursor reach the end.
	seedFinding(t, db, "f1", "low", "")
	seedFinding(t, db, "f2", "low", "")
	seedFinding(t, db, findingBad, "low", "")
	hub, srv := newHub(t, tooLargeWithBad)
	env := sendEnv(t, db, srv.URL)
	res := mustSend(t, env)
	ok := func(c call) bool { return !strings.Contains(string(c.body), `"`+findingBad+`"`) }
	items := sentItems(hub.received(), ok)
	if !hasItem(items, tabFindings, "f1") || !hasItem(items, tabFindings, "f2") {
		t.Errorf("accepted items = %+v; want f1 and f2", items)
	}
	wantQuarantined(t, env.State, [3]string{findingBad, hubV1, "request too large"})
	if res.Quarantined != 1 {
		t.Errorf("Quarantined = %d, want 1", res.Quarantined)
	}
	if got, want := rowsCursor(t, env.State), maxSeq(t, db); got != want {
		t.Errorf("rows cursor = %d, want %d", got, want)
	}
}

func TestSend400WithoutRejectedItemIsAnError(t *testing.T) {
	db := openDB(t)
	seedFinding(t, db, "f1", "low", "")
	_, srv := newHub(t, status(http.StatusBadRequest))
	env := sendEnv(t, db, srv.URL)
	if _, err := Send(context.Background(), env); err == nil || errors.Is(err, ErrRefused) {
		t.Fatalf("err = %v, want a plain error", err)
	}
	if got := rowsCursor(t, env.State); got != 0 {
		t.Errorf("rows cursor = %d, want 0", got)
	}
}

func TestSendReadsTokenPerCall(t *testing.T) {
	db := openDB(t)
	seedFinding(t, db, "f1", "low", "")
	hub, srv := newHub(t, accept(hubV1))
	env := sendEnv(t, db, srv.URL)
	mustSend(t, env)
	if err := os.WriteFile(env.Hub.TokenFile, []byte("tok-2"), 0o600); err != nil {
		t.Fatal(err)
	}
	seedFinding(t, db, "f2", "low", "")
	mustSend(t, env)
	calls := hub.received()
	if len(calls) != 2 || calls[0].auth != "Bearer "+tokenValue || calls[1].auth != "Bearer tok-2" {
		t.Errorf("auth headers = %+v; want tok-1 then tok-2", calls)
	}
}

func TestWireSourceID(t *testing.T) {
	cases := []struct{ source, id, want string }{
		{ledgerSource, "/repo/plans/p.md#1#1", "1878baf516a0#1#1"},
		{ledgerSource, "/elsewhere/plans/q.md#1#1", "d5619ade173e#1#1"},
		{ledgerSource, "/elsewhere/plans/q.md#2#1", "d5619ade173e#2#1"},
		{ledgerSource, "/elsewhere/plans/r.md#1#1", "db9fe036c354#1#1"},
		{ledgerSource, ".lighthouse/plans/p.md#1#1", ".lighthouse/plans/p.md#1#1"},
		{"test", "/elsewhere/plans/q.md#1#1", "/elsewhere/plans/q.md#1#1"},
	}
	for _, c := range cases {
		if got := wireSourceID(c.source, c.id); got != c.want {
			t.Errorf("wireSourceID(%q, %q) = %q, want %q", c.source, c.id, got, c.want)
		}
	}
}

// TestSendLedgerIDIndependentOfRepoDir: collect and hub send run from any directory, so the wire
// id of a ledger finding must not depend on the RepoDir of the send, or the hub counts it twice.
func TestSendLedgerIDIndependentOfRepoDir(t *testing.T) {
	db := openDB(t)
	_, _, err := telemetry.RecordFinding(context.Background(), db, telemetry.FindingRecord{
		Origin: telemetry.Origin{Source: ledgerSource, SourceID: "/repo/plans/p.md#1#1", RecordedAt: t0},
		Repo:   repoName, Issue: 5, Component: "task_review", FindingKey: "task-1-ruling-1", RecordSum: "sum",
	})
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, repoDir := range []string{"/repo", "/repo/sub"} {
		hub, srv := newHub(t, accept(hubV1))
		env := sendEnv(t, db, srv.URL)
		env.Roots = PathRoots{DataDir: "/data", RepoDir: repoDir}
		mustSend(t, env)
		for _, it := range sentItems(hub.received(), func(call) bool { return true }) {
			if it.Source == ledgerSource {
				ids = append(ids, it.SourceID)
			}
		}
	}
	if len(ids) != 2 || ids[0] != ids[1] || ids[0] != "1878baf516a0#1#1" {
		t.Errorf("ledger wire ids = %q; want 1878baf516a0#1#1 twice", ids)
	}
}

// TestSendDeliversParentWhoseReferrerDrops: a session that changed after its usage travels only as
// that usage's parent. When the hub drops the usage, the session's change must still arrive before
// the cursor passes it.
func TestSendDeliversParentWhoseReferrerDrops(t *testing.T) {
	answers := map[string]func(int, call) (int, Response){
		"400": rejectItem(hubV1, "u1", 1),
		"413": tooLargeWith("u1"),
	}
	for name, respond := range answers {
		t.Run(name, func(t *testing.T) {
			db := openDB(t)
			sid := seedSession(t, db, keyA)
			seedUsage(t, db, sid, "u1", modelOpus)
			if _, err := db.Exec(`UPDATE sessions SET ended_at = '2026-05-01T11:00:00Z'`); err != nil {
				t.Fatal(err)
			}
			seedFinding(t, db, "f1", "low", "")
			hub, srv := newHub(t, respond)
			env := sendEnv(t, db, srv.URL)
			mustSend(t, env)
			if !sessionDelivered(hub.received(), "2026-05-01T11:00:00Z") {
				t.Errorf("updated session never accepted: %+v", hub.received())
			}
			if got, want := rowsCursor(t, env.State), maxSeq(t, db); got != want {
				t.Errorf("rows cursor = %d, want %d", got, want)
			}
		})
	}
}

// sessionDelivered reports whether an accepted request (one without u1) carried session sess-a
// with endedAt.
func sessionDelivered(calls []call, endedAt string) bool {
	for _, c := range calls {
		if holds(c, "u1") {
			continue
		}
		if _, it := find(c.req.Items, tabSessions, "sess-a", true); it != nil && it.Fields["ended_at"] == endedAt {
			return true
		}
	}
	return false
}

func TestSend400NamesAnItemTwiceQuarantinesOnce(t *testing.T) {
	db := openDB(t)
	seedWithBad(t, db)
	_, srv := newHub(t, rejectItem(hubV1, findingBad, 2))
	env := sendEnv(t, db, srv.URL)
	res := mustSend(t, env)
	wantQuarantined(t, env.State, [3]string{findingBad, hubV1, "broken"})
	if res.Quarantined != 1 {
		t.Errorf("Quarantined = %d, want 1", res.Quarantined)
	}
}
