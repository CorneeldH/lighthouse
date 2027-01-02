package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/meminfo"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/usage"
)

// hostFacts is what the brake and the usage resume read from the host, once per tick.
type hostFacts struct {
	Brake      dispatch.Brake
	PauseUntil time.Time                // zero: no active pause
	Markers    map[string][]park.Marker // per repo slug: controller markers whose last run is there
	MarkerDirs []string
	// Unreadable are the sessions with a marker file the controller cannot read (#513).
	Unreadable []string
	// MarkersIncomplete is whether a node's markers were not readable this tick: a parked run
	// without a marker may then still have one there.
	MarkersIncomplete bool
	// MarkerNode is the node_id each marker read from a node came from, per session; a marker of
	// this host is not in it. A resume or drop_marker removes the marker there.
	MarkerNode map[string]string
	// NodeFaults is the one-line read error per node_id whose markers were not readable this tick.
	NodeFaults map[string]string
}

// meter is env.Meter, or a meter on the default cache directory and the [usage] table of host.toml.
func (e tickEnv) meter() (usage.Meter, error) {
	if e.Meter != nil {
		return *e.Meter, nil
	}
	paths, err := usage.DefaultPaths()
	if err != nil {
		return usage.Meter{}, err
	}
	cfg, err := usage.LoadConfig(e.HostToml)
	if err != nil {
		return usage.Meter{}, err
	}
	return usage.NewMeter(paths, cfg), nil
}

// memInfo is MemInfo, or /proc/meminfo.
func (e tickEnv) memInfo() string {
	if e.MemInfo != "" {
		return e.MemInfo
	}
	return "/proc/meminfo"
}

// pressure is Pressure, or /proc/pressure/memory.
func (e tickEnv) pressure() string {
	if e.Pressure != "" {
		return e.Pressure
	}
	return "/proc/pressure/memory"
}

// cpuPressure is CPUPressure, or /proc/pressure/cpu.
func (e tickEnv) cpuPressure() string {
	if e.CPUPressure != "" {
		return e.CPUPressure
	}
	return "/proc/pressure/cpu"
}

// measureMemPressure sets b.MemPressurePct from the PSI file. A missing file (a kernel without PSI)
// is silent; any other failure leaves it nil with one line on errOut. Both keep the brake open.
func measureMemPressure(path string, b *dispatch.Brake, errOut io.Writer) {
	pct, err := meminfo.PressureFullAvg60(path)
	switch {
	case err == nil:
		b.MemPressurePct = &pct
	case !errors.Is(err, fs.ErrNotExist):
		_, _ = fmt.Fprintf(errOut, "lighthouse: memory pressure not measured: %s\n", oneLine(err))
	}
}

// measureCPUPressure sets b.CPUPressurePct from the PSI cpu file ("some" line). A missing file is
// silent; any other failure leaves it nil with one line on errOut. Both keep the brake open.
func measureCPUPressure(path string, b *dispatch.Brake, errOut io.Writer) {
	pct, err := meminfo.PressureAvg60(path, "some")
	switch {
	case err == nil:
		b.CPUPressurePct = &pct
	case !errors.Is(err, fs.ErrNotExist):
		_, _ = fmt.Fprintf(errOut, "lighthouse: cpu pressure not measured: %s\n", oneLine(err))
	}
}

// readHostFacts reads the pause flag, the usage, the free memory, the memory and CPU pressure, the runs
// and the resume markers, those of this host and those of every node (GET markers through env's
// serve clients). A run counts once: open, or parked (a controller marker whose last run is
// resumable). A marker whose session has no run counts for nothing. An unreadable meter, marker
// directory or database is an error, because the brake cannot check; a missing meminfo is not, it
// only closes the memory brake. A missing PSI file leaves the pressure brake open without a word;
// an unreadable or unparsable one leaves it open with one line on errOut. The pressure reading is
// the explicit exception to "unmeasured keeps the brake closed", for memory and CPU alike. A node whose markers do not read
// is not an error either: it gets a line on errOut and NodeSlots.Unmeasured, which closes its
// brake for tick and lighthouse run alike.
func readHostFacts(ctx context.Context, env tickEnv, db *sql.DB, cfg hostconfig.Dispatch, errOut io.Writer) (hostFacts, error) {
	if env.serves == nil {
		env = env.withServes(cfg, errOut)
	}
	var f hostFacts
	pauseFile, err := park.PauseFile(env.Getenv)
	if err != nil {
		return hostFacts{}, err
	}
	stateDir, err := env.stateDir()
	if err != nil {
		return hostFacts{}, err
	}
	if f.MarkerDirs, err = park.HostMarkerDirs(env.Getenv, stateDir); err != nil {
		return hostFacts{}, err
	}
	f.Unreadable = park.UnreadableIn(f.MarkerDirs)
	meter, err := env.meter()
	if err != nil {
		return hostFacts{}, fmt.Errorf("usage meter: %w", err)
	}
	var paused bool
	f.PauseUntil, paused = park.ReadPause(pauseFile, env.now())
	b := dispatch.Brake{
		Paused: paused, HaltPctSession: meter.Config.HaltPctSession, HaltPctWeek: meter.Config.HaltPctWeek,
		MinMemAvailableGB: cfg.MinMemAvailableGB, ReservePerRunGB: cfg.ReservePerRunGB,
		Slots: cfg.Slots, MaxSoftware: cfg.MaxSoftware, MaxMemPressurePct: cfg.MaxMemPressurePct,
		MaxCPUPressurePct: cfg.MaxCPUPressurePct,
	}
	measureUsage(meter, &b)
	measureMemPressure(env.pressure(), &b, errOut)
	measureCPUPressure(env.cpuPressure(), &b, errOut)
	if gib, err := meminfo.AvailableGiB(env.memInfo()); err == nil {
		b.MemAvailableGiB = &gib
	}

	open, err := runs.OpenAll(ctx, db)
	if err != nil {
		return hostFacts{}, err
	}
	b.Nodes = nodeSlots(cfg)
	for _, r := range open {
		b.CountRun(r.Node, r.Profile, r.Command)
	}
	all, err := park.ReadMarkersIn(f.MarkerDirs)
	if err != nil {
		return hostFacts{}, fmt.Errorf("resume markers: %w", err)
	}
	onNodes, from, unread := env.nodeMarkers(ctx)
	f.MarkersIncomplete = len(unread) > 0
	f.NodeFaults = markUnmeasured(b.Nodes, unread, errOut)
	markers, parked, err := controllerMarkers(ctx, db, append(all, onNodes...))
	if err != nil {
		return hostFacts{}, err
	}
	f.Markers, f.MarkerNode = markers, from
	for _, rows := range parked {
		for _, last := range rows {
			b.CountRun(last.Node, last.Profile, last.Command)
		}
	}
	f.Brake = b
	return f, nil
}

// markUnmeasured marks each node in unread as Unmeasured, says so on errOut and returns the
// one-line error per node_id.
func markUnmeasured(nodes map[string]dispatch.NodeSlots, unread map[string]error, errOut io.Writer) map[string]string {
	faults := map[string]string{}
	for _, id := range slices.Sorted(maps.Keys(unread)) {
		n := nodes[id]
		n.Unmeasured = true
		nodes[id] = n
		faults[id] = oneLine(unread[id])
		_, _ = fmt.Fprintf(errOut, "lighthouse: markers of node %s: %s\n", n.Name, faults[id])
	}
	return faults
}

// nodeSlots lists the nodes of host.toml by node_id; nil without nodes.
func nodeSlots(cfg hostconfig.Dispatch) map[string]dispatch.NodeSlots {
	if len(cfg.Nodes) == 0 {
		return nil
	}
	out := make(map[string]dispatch.NodeSlots, len(cfg.Nodes))
	for name, n := range cfg.Nodes {
		out[n.NodeID] = dispatch.NodeSlots{Name: name, Slots: n.Slots}
	}
	return out
}

// nodeNames maps the node_id of each node in host.toml to its name; empty without nodes.
func nodeNames(cfg hostconfig.Dispatch) map[string]string {
	out := make(map[string]string, len(cfg.Nodes))
	for name, n := range cfg.Nodes {
		out[n.NodeID] = name
	}
	return out
}

// controllerMarkers sorts the controller markers of all per repo slug of the last run of their
// session, and gives per repo slug the last runs that are resumable for their marker: the parked
// runs. A marker whose session has no run counts for nothing. An unreadable database is an error.
func controllerMarkers(ctx context.Context, db *sql.DB, all []park.Marker) (markers map[string][]park.Marker,
	parked map[string][]runs.Row, err error) {
	markers, parked = map[string][]park.Marker{}, map[string][]runs.Row{}
	for _, m := range all {
		if !m.Controller {
			continue
		}
		repo, last, ok, err := runs.LastOfSession(ctx, db, m.SessionID)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			continue
		}
		markers[repo] = append(markers[repo], m)
		if runs.Resumable(last, m.Key()) {
			parked[repo] = append(parked[repo], last)
		}
	}
	return markers, parked, nil
}

// measureUsage measures the usage into b. When the measurement fails and a failure is on record,
// b.UsageError carries its description.
func measureUsage(m usage.Meter, b *dispatch.Brake) {
	if state, ok := m.Measure(); ok {
		b.UsageMeasured, b.SessionPct, b.WeekPct = true, state.Session.Pct, state.Week.Pct
		b.WeekResetAt = weekReset(state)
		return
	}
	if f, ok := m.Failure(); ok {
		loc := m.Loc
		if loc == nil {
			loc = time.Local
		}
		b.UsageError = f.Describe(m.Now(), loc)
	}
}

// weekReset is the reset of the week window of state, zero when the measurement has none.
func weekReset(state usage.State) time.Time {
	at, err := time.Parse(time.RFC3339, state.Week.ResetAt)
	if err != nil {
		return time.Time{}
	}
	return at
}
