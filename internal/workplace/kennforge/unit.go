package kennforge

import (
	"bufio"
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/workplace"
)

var _ workplace.UnitReader = (*Adapter)(nil)

// Unit reads the systemd unit of the agent of a workspace: whether it still runs, and why it
// stopped when it does not. Only this host can answer it: on another node, or without unit_prefix,
// it is workplace.ErrNotMeasurable, never "gone". With the software profile claude runs in the
// shared devcontainer, outside the cgroup of the unit: the unit runs `devcontainer exec` and lives
// as long as claude does, so it is read too, but marked Shared (#1207).
func (a *Adapter) Unit(ctx context.Context, workspaceID string) (workplace.UnitState, error) {
	if err := notForge(workspaceID); err != nil {
		return workplace.UnitState{}, err
	}
	n, err := a.serve()
	if err != nil {
		return workplace.UnitState{}, err
	}
	if n != nil || a.UnitPrefix == "" {
		return workplace.UnitState{}, workplace.ErrNotMeasurable
	}
	w, err := a.readWorkspace(ctx, workspaceID)
	if err != nil {
		return workplace.UnitState{}, err
	}
	unit := UnitName(a.UnitPrefix, a.Profile, w.WorktreeDir)
	out, code, err := a.Run(ctx, stopTimeout, "systemctl", "--user", "show", unit,
		"--property=LoadState,ActiveState,Result,MemoryMax")
	if err != nil {
		return workplace.UnitState{}, fmt.Errorf("systemctl show %s: %w", unit, err)
	}
	if code != 0 {
		return workplace.UnitState{}, fmt.Errorf("systemctl show %s: exit %d: %w", unit, code, workplace.ErrNotMeasurable)
	}
	st, err := ParseUnitShow(out)
	st.Shared = a.Profile == "software"
	return st, err
}

// ParseUnitShow reads the `key=value` lines of `systemctl show`. A unit that systemd does not
// know (LoadState not-found) has no processes; so does one that is inactive or failed. Any other
// answer, such as one without ActiveState, is not measurable.
func ParseUnitShow(out string) (workplace.UnitState, error) {
	props := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			props[k] = strings.TrimSpace(v)
		}
	}
	active, ok := props["ActiveState"]
	if !ok {
		return workplace.UnitState{}, fmt.Errorf("systemctl show has no ActiveState: %w", workplace.ErrNotMeasurable)
	}
	st := workplace.UnitState{}
	// MemoryMax is "infinity" for no limit, else a byte count.
	if n, err := strconv.ParseInt(props["MemoryMax"], 10, 64); err == nil && n > 0 {
		st.MemoryMax = n
	}
	switch {
	case props["LoadState"] == "not-found", active == "inactive", active == "failed":
		st.Result = props["Result"]
	default:
		st.Active = true
	}
	return st, nil
}
