package hubsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const (
	e2eSharedFinding = "same"
	e2eChainPrefix   = "chain-"
	e2eHubName       = "hub"
	queryFindingSev  = `SELECT severity FROM findings WHERE source_id = ?`
)

// e2eHub is a real hub handler on a test server that can be switched offline: an offline hub
// drops the connection, as a machine that is away from the network sees it. It keeps every body.
type e2eHub struct {
	db      *sql.DB
	srv     *httptest.Server
	offline atomic.Bool
	mu      sync.Mutex
	bodies  [][]byte
}

func newE2EHub(t *testing.T, tokens map[string]string) *e2eHub {
	t.Helper()
	h := &e2eHub{db: openDB(t)}
	machines := map[string]hostconfig.HubMachine{}
	for name, file := range tokens {
		machines[name] = hostconfig.HubMachine{TokenFile: file}
	}
	inner := NewHandler(HandlerDeps{
		Hub: hostconfig.Hub{Machine: e2eHubName, Machines: machines}, DB: h.db, Version: hubVersion,
		Now: func() time.Time { return tNext },
	})
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.offline.Load() {
			dropConnection(w)
			return
		}
		data, _ := io.ReadAll(r.Body)
		h.mu.Lock()
		h.bodies = append(h.bodies, data)
		h.mu.Unlock()
		r.Body = io.NopCloser(strings.NewReader(string(data)))
		inner.ServeHTTP(w, r)
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func dropConnection(w http.ResponseWriter) {
	conn, _, err := w.(http.Hijacker).Hijack()
	if err == nil {
		_ = conn.Close()
	}
}

func (h *e2eHub) captured() [][]byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([][]byte(nil), h.bodies...)
}

// e2eMachine is one work machine: its own database, state directory and logbook.
type e2eMachine struct {
	name, xdg, repo string
	db              *sql.DB
	env             SendEnv
}

func newE2EMachine(t *testing.T, name, url, tokenFile string) *e2eMachine {
	t.Helper()
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	m := &e2eMachine{name: name, xdg: t.TempDir(), repo: repo, db: openDB(t)}
	m.env = SendEnv{
		Hub: hostconfig.Hub{URL: url, TokenFile: tokenFile, Machine: name}, DB: m.db,
		State: State{Dir: filepath.Join(t.TempDir(), "state"), DBKey: "db-" + name},
		Roots: PathRoots{RepoDir: repo}, Repos: []LogRepo{{Root: repo, Slug: repoName}},
		Home: homeDir, Version: senderVersion,
	}
	return m
}

// use points the process at the logbook directory of this machine.
func (m *e2eMachine) use(t *testing.T) { t.Setenv("XDG_STATE_HOME", m.xdg) }

func (m *e2eMachine) log(t *testing.T, component, line string, at time.Time) {
	t.Helper()
	m.use(t)
	if err := levellog.Append(m.repo, component, line, at); err != nil {
		t.Fatal(err)
	}
}

func (m *e2eMachine) send(t *testing.T) (SendResult, error) {
	t.Helper()
	m.use(t)
	return Send(context.Background(), m.env)
}

// seed records the first working day: a session with usage, the finding both machines also
// know under one source id, and a chain finding that is deleted later.
func (m *e2eMachine) seed(t *testing.T) {
	t.Helper()
	sid := seedSession(t, m.db, "key-"+m.name)
	seedUsage(t, m.db, sid, "u-"+m.name, modelOpus)
	seedFinding(t, m.db, e2eSharedFinding, severityLow, filepath.Join(m.repo, "docs", "plan.md"))
	seedFinding(t, m.db, e2eChainPrefix+m.name, severityLow, "")
	m.log(t, componentWT, "first "+homeDir+"/x", t0)
	m.log(t, componentLink, "second", t0.Add(time.Minute))
}

// offlineDay is the work done while the hub is away: new rows, an update in place, a deleted
// chain and a log line.
func (m *e2eMachine) offlineDay(t *testing.T) {
	t.Helper()
	seedFinding(t, m.db, "new-"+m.name, severityLow, "")
	seedFinding(t, m.db, e2eSharedFinding, severityHigh, "")
	err := telemetry.InTransaction(context.Background(), m.db, func(tx *telemetry.Tx) error {
		_, _, err := tx.DeleteChain(context.Background(), sourceTest, e2eChainPrefix, "")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	m.log(t, componentWT, "third", t0.Add(2*time.Minute))
}

type e2eWorld struct {
	hub            *e2eHub
	laptop, remote *e2eMachine
}

func newE2EWorld(t *testing.T) *e2eWorld {
	t.Helper()
	dir := t.TempDir()
	tokens := map[string]string{}
	for name, tok := range map[string]string{machineLaptop: tokenValue, machineDesk: tokenDesk} {
		tokens[name] = filepath.Join(dir, name+".token")
		if err := os.WriteFile(tokens[name], []byte(tok+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	hub := newE2EHub(t, tokens)
	return &e2eWorld{
		hub:    hub,
		laptop: newE2EMachine(t, machineLaptop, hub.srv.URL, tokens[machineLaptop]),
		remote: newE2EMachine(t, machineDesk, hub.srv.URL, tokens[machineDesk]),
	}
}

func (w *e2eWorld) seedAndSend(t *testing.T) {
	t.Helper()
	for _, m := range []*e2eMachine{w.laptop, w.remote} {
		m.seed(t)
		if _, err := m.send(t); err != nil {
			t.Fatalf("first send of %s: %v", m.name, err)
		}
	}
}

func TestTwoMachinesOneHubOfflineDayTwiceSent(t *testing.T) {
	w := newE2EWorld(t)
	w.seedAndSend(t)
	held := rowsCursor(t, w.laptop.env.State)
	w.laptop.use(t)
	logKey := genKey(t, w.laptop.repo)
	logHeld := logSize(t, w.laptop.repo)
	wantLog(t, w.laptop.env.State, logKey, logHeld)

	w.hub.offline.Store(true)
	w.laptop.offlineDay(t)
	if _, err := w.laptop.send(t); err == nil {
		t.Fatal("send to an offline hub succeeded")
	}
	if got := rowsCursor(t, w.laptop.env.State); got != held {
		t.Errorf("rows cursor = %d after the failed send, want it held at %d", got, held)
	}
	wantLog(t, w.laptop.env.State, logKey, logHeld)

	w.hub.offline.Store(false)
	res, err := w.laptop.send(t)
	if err != nil || res.Items == 0 || res.Log != 1 {
		t.Fatalf("send after the hub is back = %+v, %v; want items and one log line", res, err)
	}
	again, err := w.laptop.send(t)
	if err != nil || again.Items != 0 || again.Log != 0 {
		t.Errorf("second send = %+v, %v; want nothing left", again, err)
	}
	assertHubState(t, w.hub.db)
}

func assertHubState(t *testing.T, hub *sql.DB) {
	t.Helper()
	sev := func(machine string) string { return text(t, hub, queryFindingSev, machine+":"+e2eSharedFinding) }
	if sev(machineLaptop) != severityHigh || sev(machineDesk) != severityLow {
		t.Errorf("shared finding: laptop %q, desk %q; want the update and an untouched desk row",
			sev(machineLaptop), sev(machineDesk))
	}
	if n := countOf(t, hub, `SELECT count(*) FROM findings WHERE source_id LIKE ?`, "%:"+e2eSharedFinding); n != 2 {
		t.Errorf("rows of the shared source id = %d, want 2 (one per machine)", n)
	}
	if n := countOf(t, hub, `SELECT count(*) FROM findings`); n != 4 {
		t.Errorf("findings = %d, want 4: shared x2, new-laptop, chain-desk", n)
	}
	if n := countOf(t, hub, `SELECT count(*) FROM findings WHERE source_id = ?`, machineLaptop+":"+e2eChainPrefix+machineLaptop); n != 0 {
		t.Error("deleted chain finding still on the hub")
	}
	if n := countOf(t, hub, `SELECT count(*) FROM usage`); n != 2 {
		t.Errorf("usage rows = %d, want 2 (one per machine)", n)
	}
	assertHubLog(t, hub)
}

func assertHubLog(t *testing.T, hub *sql.DB) {
	t.Helper()
	if n := countOf(t, hub, `SELECT count(*) FROM hub_machines WHERE last_sent IS NOT NULL`); n != 2 {
		t.Errorf("machines with last_sent = %d, want 2", n)
	}
	lines := `SELECT count(*) FROM hub_levellog WHERE machine = ?`
	if n := countOf(t, hub, lines, machineLaptop); n != 3 {
		t.Errorf("log lines of the laptop = %d, want 3: two of the first day, one offline", n)
	}
	if n := countOf(t, hub, lines, machineDesk); n != 2 {
		t.Errorf("log lines of the desk = %d, want 2", n)
	}
	rep, err := Level(context.Background(), hub, repoName, t0.Add(-time.Hour), nil, e2eHubName)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]int{
		componentWT:   {machineLaptop: 2, machineDesk: 1},
		componentLink: {machineLaptop: 1, machineDesk: 1},
	}
	for component, counts := range want {
		if !maps.Equal(rep.Counts[component], counts) {
			t.Errorf("level counts of %s = %v, want %v", component, rep.Counts[component], counts)
		}
	}
	if len(rep.Machines) != 2 {
		t.Errorf("machines = %+v, want both", rep.Machines)
	}
}

func TestNoAbsolutePathsOrHomeOnTheWire(t *testing.T) {
	w := newE2EWorld(t)
	w.seedAndSend(t)
	w.laptop.offlineDay(t)
	if _, err := w.laptop.send(t); err != nil {
		t.Fatal(err)
	}
	bodies := w.hub.captured()
	if len(bodies) < 3 {
		t.Fatalf("captured %d requests, want at least 3", len(bodies))
	}
	for _, b := range bodies {
		if strings.Contains(string(b), homeDir) || strings.Contains(string(b), "transcript_path") {
			t.Errorf("request carries the home directory or a transcript path: %s", b)
		}
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatal(err)
		}
		if s, ok := absoluteString(v); ok {
			t.Errorf("request carries the absolute path %q", s)
		}
	}
}

// absoluteString finds a string value, in a nested JSON value, that starts with a slash.
func absoluteString(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, strings.HasPrefix(x, "/")
	case []any:
		for _, e := range x {
			if s, ok := absoluteString(e); ok {
				return s, true
			}
		}
	case map[string]any:
		for _, e := range x {
			if s, ok := absoluteString(e); ok {
				return s, true
			}
		}
	}
	return "", false
}

// TestRestartedLogbookReachesTheHub: a logbook that is deleted and written again, shorter or
// longer than what was sent, must reach the hub whole. Same-length lines land at the offsets the
// hub already holds for the old file, and a longer new file passes the old cursor.
func TestRestartedLogbookReachesTheHub(t *testing.T) {
	for _, c := range []struct {
		name  string
		lines int
	}{{"shorter", 1}, {"longer", 3}} {
		t.Run(c.name, func(t *testing.T) { checkRestartedLogbook(t, c.lines) })
	}
}

// checkRestartedLogbook sends two lines, restarts the logbook with the given number of new ones, sends again
// and expects every line on the hub.
func checkRestartedLogbook(t *testing.T, lines int) {
	t.Helper()
	w := newE2EWorld(t)
	m := w.laptop
	m.log(t, componentWT, "old-1", t0)
	m.log(t, componentWT, "old-2", t0)
	if _, err := m.send(t); err != nil {
		t.Fatal(err)
	}
	removeLogbook(t, m.repo)
	for i := range lines {
		m.log(t, componentWT, "new-"+string(rune('1'+i)), t0.Add(time.Hour))
	}
	res, err := m.send(t)
	if err != nil || res.Log != lines {
		t.Fatalf("send after the restart = %+v, %v; want %d log lines", res, err, lines)
	}
	want := 2 + lines
	if n := countOf(t, w.hub.db, `SELECT count(*) FROM hub_levellog WHERE machine = ?`, machineLaptop); n != want {
		t.Errorf("hub log lines of the laptop = %d, want %d", n, want)
	}
}

func removeLogbook(t *testing.T, repo string) {
	t.Helper()
	dir, err := levellog.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, fileKey(t, repo)+".jsonl")); err != nil {
		t.Fatal(err)
	}
}
