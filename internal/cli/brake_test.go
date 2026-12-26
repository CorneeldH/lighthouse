package cli

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

const (
	markerCreated = "2026-10-31T10:00:00Z"
	markerReset   = "2026-10-31T15:00:00Z"
)

// writeMarker writes the marker of session in the marker directory of env.
func writeMarker(t *testing.T, env tickEnv, session string, controller bool) park.Marker {
	t.Helper()
	m := park.Marker{SessionID: session, Cwd: "/work", Window: "session", ResetAt: markerReset,
		CreatedAt: markerCreated, Source: "guard", Controller: controller}
	dir, err := park.MarkerDir(env.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, session+".json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return m
}

// claim opens a run of session on repo#issue; closeAs, when not empty, closes it.
func claim(t *testing.T, db *sql.DB, repo string, issue int, session, profile, trigger, key string, closeAs runs.Outcome) {
	t.Helper()
	ctx := context.Background()
	r, err := runs.Take(ctx, db, runs.Claim{Repo: repo, Issue: issue, SessionID: session, Mode: "start", Trigger: trigger,
		TriggerKey: key, Command: "/lighthouse-start-issue", Prompt: "p", Profile: profile, Branch: "b", Now: t0.Add(-3 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	if closeAs != "" {
		if err := runs.Release(ctx, db, r.ID, closeAs, "", t0.Add(-2*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
}

func facts(t *testing.T, env tickEnv, db *sql.DB) hostFacts {
	t.Helper()
	f, err := readHostFacts(context.Background(), env, db, hostconfig.DefaultDispatch(), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// Open runs of every repo count, and so does a parked run: a controller marker whose last run
// closed as parked. A marker of a plain session counts for nothing.
func TestReadHostFactsCounts(t *testing.T) {
	env, dbPath := tickFixture(t)
	db := openStore(t, dbPath)
	claim(t, db, "o/a", 1, "sess-a", "software", "handoff", "start:1", "")
	claim(t, db, "o/b", 2, "sess-b", "infra", "handoff", "start:2", "")
	claim(t, db, "o/a", 3, "sess-p", "software", "handoff", "start:3", runs.Parked)
	claim(t, db, "o/a", 4, "sess-q", "software", "handoff", "start:4", runs.Parked)
	m := writeMarker(t, env, "sess-p", true)
	writeMarker(t, env, "sess-q", false)

	f := facts(t, env, db)
	if f.Brake.InUse != 3 || f.Brake.SoftwareInUse != 2 {
		t.Errorf("InUse %d, SoftwareInUse %d; want 3 and 2 (two open runs and one parked)", f.Brake.InUse, f.Brake.SoftwareInUse)
	}
	if got := f.Markers["o/a"]; len(got) != 1 || got[0] != m || len(f.Markers) != 1 {
		t.Errorf("Markers = %+v, want only the controller marker under o/a", f.Markers)
	}
}

// A run that is open and has a fresh marker (the guard parked it, the tick has not closed it yet)
// is counted once.
func TestReadHostFactsOpenRunNotDoubled(t *testing.T) {
	env, dbPath := tickFixture(t)
	db := openStore(t, dbPath)
	claim(t, db, "o/a", 1, "sess-a", "software", "handoff", "start:1", "")
	writeMarker(t, env, "sess-a", true)

	f := facts(t, env, db)
	if f.Brake.InUse != 1 || f.Brake.SoftwareInUse != 1 {
		t.Errorf("InUse %d, SoftwareInUse %d; want 1 and 1", f.Brake.InUse, f.Brake.SoftwareInUse)
	}
	if len(f.Markers["o/a"]) != 1 {
		t.Errorf("Markers = %+v, want the marker of the open run, for settling it as parked", f.Markers)
	}
}

// A marker whose session has no run is a plain session or a foreign one: not counted, not given
// to any repo.
func TestHostLoadIgnoresMarkerWithoutRun(t *testing.T) {
	env, dbPath := tickFixture(t)
	db := openStore(t, dbPath)
	writeMarker(t, env, "sess-unknown", true)

	f := facts(t, env, db)
	if f.Brake.InUse != 0 || f.Brake.SoftwareInUse != 0 || len(f.Markers) != 0 {
		t.Errorf("InUse %d, SoftwareInUse %d, Markers %+v; want a marker without a run to count for nothing",
			f.Brake.InUse, f.Brake.SoftwareInUse, f.Markers)
	}
}

// A marker that will not resume is not parked, but its repo still gets it, so Decide drops it.
func TestReadHostFactsNotResumable(t *testing.T) {
	m := park.Marker{SessionID: "sess-p", CreatedAt: markerCreated, ResetAt: markerReset}
	for name, tc := range map[string]struct {
		setup      func(t *testing.T, db *sql.DB)
		wantInUse  int
		wantMarker bool
	}{
		"closed as handoff": {func(t *testing.T, db *sql.DB) {
			claim(t, db, "o/a", 1, "sess-p", "software", "handoff", "start:1", runs.Handoff)
		}, 0, true},
		"usage key already resumed": {func(t *testing.T, db *sql.DB) {
			claim(t, db, "o/a", 1, "sess-p", "software", "handoff", "start:1", runs.Parked)
			claim(t, db, "o/a", 1, "sess-p", "software", "usage", m.Key(), runs.Handoff)
		}, 0, true},
		"usage resume failed to start once": {func(t *testing.T, db *sql.DB) {
			claim(t, db, "o/a", 1, "sess-p", "software", "handoff", "start:1", runs.Parked)
			claim(t, db, "o/a", 1, "sess-p", "software", "usage", m.Key(), runs.StartFailed)
		}, 1, true},
	} {
		t.Run(name, func(t *testing.T) {
			env, dbPath := tickFixture(t)
			db := openStore(t, dbPath)
			tc.setup(t, db)
			writeMarker(t, env, "sess-p", true)

			f := facts(t, env, db)
			if f.Brake.InUse != tc.wantInUse {
				t.Errorf("InUse = %d, want %d", f.Brake.InUse, tc.wantInUse)
			}
			if got := len(f.Markers["o/a"]); (got == 1) != tc.wantMarker {
				t.Errorf("Markers = %+v, want the marker under o/a: %v", f.Markers, tc.wantMarker)
			}
		})
	}
}

// Without a readable meminfo the memory brake cannot check, but the tick can: nil, no error.
func TestReadHostFactsMemInfoMissing(t *testing.T) {
	env, dbPath := tickFixture(t)
	env.MemInfo = filepath.Join(t.TempDir(), "nothing")
	f := facts(t, env, openStore(t, dbPath))
	if f.Brake.MemAvailableGiB != nil {
		t.Errorf("MemAvailableGiB = %v, want nil", *f.Brake.MemAvailableGiB)
	}
}

func TestReadHostFactsBrake(t *testing.T) {
	env, dbPath := tickFixture(t)
	db := openStore(t, dbPath)
	setUsage(t, env, 90, 20)
	pause, err := park.PauseFile(env.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	until := t0.Add(3 * time.Hour)
	if err := park.WritePause(pause, until); err != nil {
		t.Fatal(err)
	}
	env.Now = func() time.Time { return t0 }

	f := facts(t, env, db)
	b := f.Brake
	if !b.Paused || !f.PauseUntil.Equal(until) {
		t.Errorf("Paused %v, PauseUntil %v; want a pause until %v", b.Paused, f.PauseUntil, until)
	}
	if !b.UsageMeasured || b.SessionPct != 90 || b.WeekPct != 20 || b.HaltPctSession != 85 || b.HaltPctWeek != 95 {
		t.Errorf("usage = %+v, want measured 90/20 against 85/95", b)
	}
	if b.MemAvailableGiB == nil || *b.MemAvailableGiB != 32 || b.Slots != 4 || b.MaxSoftware != 2 ||
		b.MinMemAvailableGB != 8 || b.ReservePerRunGB != 3 || b.Manual {
		t.Errorf("brake = %+v, want 32 GiB free, the default limits and not manual", b)
	}
}

// An unmeasurable usage is a closed brake, not a tick error.
func TestReadHostFactsUsageNotMeasured(t *testing.T) {
	env, dbPath := tickFixture(t)
	if err := os.Remove(env.Meter.Paths.Cache()); err != nil {
		t.Fatal(err)
	}
	env.Meter.RunUsage = func(context.Context, string) ([]byte, error) { return nil, errors.New("claude is down") }
	f := facts(t, env, openStore(t, dbPath))
	if f.Brake.UsageMeasured {
		t.Error("UsageMeasured = true without a cache")
	}
	if !strings.HasSuffix(f.Brake.UsageError, ": claude /usage: claude is down") {
		t.Errorf("UsageError = %q, want suffix %q", f.Brake.UsageError, ": claude /usage: claude is down")
	}
}

// Open runs count per node_id and the local slots count only runs on this host; a node without runs is listed with 0.
func TestReadHostFactsPerNode(t *testing.T) {
	env, dbPath := tickFixture(t)
	db := openStore(t, dbPath)
	claim(t, db, "o/a", 1, "sess-a", "software", "handoff", "start:1", "")
	for issue, node := range map[int]string{2: "node-a", 3: "node-a"} {
		if _, err := runs.Take(context.Background(), db, runs.Claim{Repo: "o/a", Issue: issue,
			SessionID: "sess-" + node + string(rune('0'+issue)), Mode: "start", Trigger: "handoff",
			TriggerKey: "start:" + string(rune('0'+issue)), Command: "c", Prompt: "p", Profile: "mac", Node: node,
			Branch: "b", Now: t0.Add(-3 * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	hub := newFleetHub(t, "node-a", "node-b") // serve on each node: its markers read
	a, b := hub.nodes["node-a"], hub.nodes["node-b"]
	cfg := hostconfig.DefaultDispatch()
	cfg.Nodes = map[string]hostconfig.Node{
		"alpha": {NodeID: "node-a", Slots: 2, ServeURL: a.serveSrv.URL, ServeTokenFile: a.tokenFile(t)},
		"beta":  {NodeID: "node-b", Slots: 1, ServeURL: b.serveSrv.URL, ServeTokenFile: b.tokenFile(t)},
	}
	f, err := readHostFacts(context.Background(), env, db, cfg, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]dispatch.NodeSlots{
		"node-a": {Name: "alpha", Slots: 2, InUse: 2},
		"node-b": {Name: "beta", Slots: 1, InUse: 0},
	}
	if !reflect.DeepEqual(f.Brake.Nodes, want) {
		t.Errorf("Nodes = %+v, want %+v", f.Brake.Nodes, want)
	}
	if f.Brake.InUse != 1 || f.Brake.SoftwareInUse != 1 {
		t.Errorf("InUse %d, SoftwareInUse %d; want 1 and 1: runs on a node take no local slot", f.Brake.InUse, f.Brake.SoftwareInUse)
	}
}

// A controller marker on a node counts like one on this host: its parked run takes a slot of
// that node, Decide gets the marker with the repo of its run, and the tick remembers the node it
// came from, so a resume or drop removes it there.
func TestReadHostFactsCountsNodeMarkers(t *testing.T) {
	env, dbPath := tickFixture(t)
	db := openStore(t, dbPath)
	hub := newFleetHub(t, randomNode(), randomNode())
	one, two := hub.ids[0], hub.ids[1]
	const sess = "sess-on-node"
	parkOn(t, db, "o/a", 3, sess, one)
	m := controllerMarker(sess, t0.Add(time.Hour))
	hub.nodes[one].set(func(n *hubNode) { n.markers = []park.Marker{m} })
	var errOut bytes.Buffer
	f, err := readHostFacts(context.Background(), env, db, nodeConfig(t, hub), &errOut)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string][]park.Marker{"o/a": {m}}; !reflect.DeepEqual(f.Markers, want) {
		t.Errorf("Markers = %+v, want %+v", f.Markers, want)
	}
	want := map[string]dispatch.NodeSlots{
		one: {Name: "n0", Slots: 1, InUse: 1},
		two: {Name: "n1", Slots: 1, InUse: 0},
	}
	if !reflect.DeepEqual(f.Brake.Nodes, want) {
		t.Errorf("Nodes = %+v, want %+v", f.Brake.Nodes, want)
	}
	if f.Brake.InUse != 0 {
		t.Errorf("InUse = %d, want 0: the parked run is on a node", f.Brake.InUse)
	}
	if want := map[string]string{sess: one}; !reflect.DeepEqual(f.MarkerNode, want) {
		t.Errorf("MarkerNode = %v, want %v", f.MarkerNode, want)
	}
	if errOut.Len() != 0 {
		t.Errorf("errOut = %q, want empty", errOut.String())
	}
}

// A node whose GET markers fails is unmeasured this tick, with a line naming it; the other node
// is not, and it is no error: the brake closes only that node.
func TestReadHostFactsNodeMarkersUnreadableSetsUnmeasured(t *testing.T) {
	env, dbPath := tickFixture(t)
	db := openStore(t, dbPath)
	hub := newFleetHub(t, randomNode(), randomNode())
	one, two := hub.ids[0], hub.ids[1]
	hub.nodes[one].set(func(n *hubNode) { n.markersStatus = http.StatusInternalServerError })
	var errOut bytes.Buffer
	f, err := readHostFacts(context.Background(), env, db, nodeConfig(t, hub), &errOut)
	if err != nil {
		t.Fatalf("readHostFacts = %v, want no error", err)
	}
	if !f.Brake.Nodes[one].Unmeasured || f.Brake.Nodes[two].Unmeasured {
		t.Errorf("Nodes = %+v, want only %s unmeasured", f.Brake.Nodes, one)
	}
	if !strings.HasPrefix(errOut.String(), "lighthouse: markers of node n0: ") || strings.Count(errOut.String(), "\n") != 1 {
		t.Errorf("errOut = %q, want one markers line for node n0", errOut.String())
	}
	if !f.MarkersIncomplete {
		t.Error("MarkersIncomplete = false, want true: a node did not read")
	}
}

// All nodes read: the markers are complete, so a parked run without one has lost it.
func TestReadHostFactsNodeMarkersReadComplete(t *testing.T) {
	env, dbPath := tickFixture(t)
	db := openStore(t, dbPath)
	hub := newFleetHub(t, randomNode(), randomNode())
	f, err := readHostFacts(context.Background(), env, db, nodeConfig(t, hub), io.Discard)
	if err != nil || f.MarkersIncomplete {
		t.Errorf("readHostFacts = MarkersIncomplete %v, %v; want false, nil", f.MarkersIncomplete, err)
	}
}

// NodeFaults carries, per node whose markers did not read, the one-line error that the errOut
// line shows, and nothing for the node that read.
func TestReadHostFactsNodeFaults(t *testing.T) {
	env, dbPath := tickFixture(t)
	db := openStore(t, dbPath)
	hub := newFleetHub(t, randomNode(), randomNode())
	one, two := hub.ids[0], hub.ids[1]
	hub.nodes[one].set(func(n *hubNode) { n.markersStatus = http.StatusInternalServerError })
	var errOut bytes.Buffer
	f, err := readHostFacts(context.Background(), env, db, nodeConfig(t, hub), &errOut)
	if err != nil {
		t.Fatal(err)
	}
	reason, ok := f.NodeFaults[one]
	if _, other := f.NodeFaults[two]; !ok || reason == "" || other || len(f.NodeFaults) != 1 {
		t.Fatalf("NodeFaults = %v, want only node %s with a reason", f.NodeFaults, one)
	}
	if want := "lighthouse: markers of node n0: " + reason + "\n"; errOut.String() != want {
		t.Errorf("errOut = %q, want %q: the fault reason is the one-line error", errOut.String(), want)
	}
}

// pressureFacts reads the host facts with the PSI file at path and returns them with what went to errOut.
func pressureFacts(t *testing.T, path string) (hostFacts, string) {
	t.Helper()
	env, dbPath := tickFixture(t)
	env.Pressure = path
	var out strings.Builder
	f, err := readHostFacts(context.Background(), env, openStore(t, dbPath), hostconfig.DefaultDispatch(), &out)
	if err != nil {
		t.Fatalf("readHostFacts: %v, want no error for the PSI file at %s", err, path)
	}
	return f, out.String()
}

func writePressure(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pressure")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadHostFactsMemPressure(t *testing.T) {
	f, out := pressureFacts(t, writePressure(t, "some avg10=0.00 avg60=20.00 avg300=0.00 total=1\nfull avg10=0.00 avg60=10.10 avg300=0.00 total=1\n"))
	b := f.Brake
	if b.MemPressurePct == nil || *b.MemPressurePct != 10.1 || b.MaxMemPressurePct != 5.0 {
		t.Errorf("brake = %+v, want pressure 10.1 against the limit 5", b)
	}
	if out != "" {
		t.Errorf("errOut = %q, want nothing", out)
	}
}

// A host without PSI is not an error and not a message: the brake stays open.
func TestReadHostFactsMemPressureMissing(t *testing.T) {
	f, out := pressureFacts(t, filepath.Join(t.TempDir(), "nothing"))
	if f.Brake.MemPressurePct != nil || out != "" || f.Brake.MaxMemPressurePct != 5.0 {
		t.Errorf("pressure = %v, errOut = %q, limit = %v; want nil, nothing and the limit 5", f.Brake.MemPressurePct, out, f.Brake.MaxMemPressurePct)
	}
}

// A file that exists but does not read or parse leaves the pressure nil and says so on one line.
func TestReadHostFactsMemPressureUnreadable(t *testing.T) {
	cases := map[string]string{
		"without a full line": writePressure(t, "some avg10=0.00 avg60=1.00\n"),
		"a directory":         t.TempDir(),
	}
	for name, path := range cases {
		t.Run(name, func(t *testing.T) {
			f, out := pressureFacts(t, path)
			if f.Brake.MemPressurePct != nil {
				t.Errorf("MemPressurePct = %v, want nil", *f.Brake.MemPressurePct)
			}
			if strings.Count(out, "\n") != 1 || !strings.HasSuffix(out, "\n") {
				t.Errorf("errOut = %q, want exactly one line", out)
			}
		})
	}
}

// cpuFacts reads the host facts with the CPU PSI file at path and returns them with what went to errOut.
func cpuFacts(t *testing.T, path string) (hostFacts, string) {
	t.Helper()
	env, dbPath := tickFixture(t)
	env.CPUPressure = path
	var out strings.Builder
	f, err := readHostFacts(context.Background(), env, openStore(t, dbPath), hostconfig.DefaultDispatch(), &out)
	if err != nil {
		t.Fatalf("readHostFacts: %v, want no error for the CPU PSI file at %s", err, path)
	}
	return f, out.String()
}

func TestReadHostFactsCPUPressure(t *testing.T) {
	f, out := cpuFacts(t, writePressure(t, "some avg10=0.00 avg60=3.40 avg300=0.00 total=1\n"))
	b := f.Brake
	if b.CPUPressurePct == nil || *b.CPUPressurePct != 3.4 || b.MaxCPUPressurePct != hostconfig.DefaultDispatch().MaxCPUPressurePct {
		t.Errorf("brake = %+v, want CPU pressure 3.4 against the configured limit", b)
	}
	if out != "" {
		t.Errorf("errOut = %q, want nothing", out)
	}
}

// A host without PSI is not an error and not a message: the CPU brake stays open.
func TestReadHostFactsCPUPressureMissing(t *testing.T) {
	f, out := cpuFacts(t, filepath.Join(t.TempDir(), "nothing"))
	if f.Brake.CPUPressurePct != nil || out != "" {
		t.Errorf("pressure = %v, errOut = %q; want nil and nothing", f.Brake.CPUPressurePct, out)
	}
}

// A file that exists but does not parse leaves the pressure nil and says so on one line.
func TestReadHostFactsCPUPressureUnparsable(t *testing.T) {
	f, out := cpuFacts(t, writePressure(t, "full avg10=0.00 avg60=1.00\n"))
	if f.Brake.CPUPressurePct != nil {
		t.Errorf("CPUPressurePct = %v, want nil", *f.Brake.CPUPressurePct)
	}
	if !strings.HasPrefix(out, "lighthouse: cpu pressure not measured: ") || strings.Count(out, "\n") != 1 {
		t.Errorf("errOut = %q, want one line starting with the cpu pressure notice", out)
	}
}
