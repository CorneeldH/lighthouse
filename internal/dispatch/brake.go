package dispatch

import (
	"fmt"
	"maps"
	"time"
)

// ProfileSoftware is the repo profile the software limit counts.
const ProfileSoftware = "software"

// triggerUsage is the trigger of a resume of a run parked by the usage brake.
const triggerUsage = "usage"

// Brake is the host-wide state the brake reads, once per tick (spec "De rem"); nil in Input is no brake.
type Brake struct {
	Paused        bool   `json:"paused"`
	Manual        bool   `json:"manual"` // lighthouse run: only pause, usage and unreadable node markers
	UsageMeasured bool   `json:"usage_measured"`
	UsageError    string `json:"usage_error,omitempty"` // why the measurement failed; only with !UsageMeasured
	SessionPct    int    `json:"session_pct"`
	WeekPct       int    `json:"week_pct"`
	// WeekResetAt is the reset of the week window; zero when it was not measured.
	WeekResetAt       time.Time `json:"week_reset_at,omitzero"`
	HaltPctSession    int       `json:"halt_pct_session"`
	HaltPctWeek       int       `json:"halt_pct_week"`
	MemAvailableGiB   *float64  `json:"mem_available_gib"` // nil: not measured
	MinMemAvailableGB int       `json:"min_mem_available_gb"`
	ReservePerRunGB   int       `json:"reserve_per_run_gb"`
	// MemPressurePct is PSI full avg60 in percent; nil: not measured, which leaves the brake open.
	MemPressurePct    *float64 `json:"mem_pressure_pct"`
	MaxMemPressurePct float64  `json:"max_mem_pressure_pct"` // 0: pressure brake off
	// CPUPressurePct is CPU PSI some avg60 in percent; nil: not measured, which leaves the brake open.
	CPUPressurePct    *float64 `json:"cpu_pressure_pct"`
	MaxCPUPressurePct float64  `json:"max_cpu_pressure_pct"` // 0: CPU pressure brake off
	Slots             int      `json:"slots"`
	MaxSoftware       int      `json:"max_software"`
	InUse             int      `json:"in_use"`          // open plus parked runs on the host
	SoftwareInUse     int      `json:"software_in_use"` // of those, profile "software"
	// Nodes are the slots of the nodes of host.toml, per node_id; InUse and Slots above are of this host.
	Nodes map[string]NodeSlots `json:"nodes,omitempty"`
}

// NodeSlots is the slot state of one node: its name in host.toml, its slots and its open runs.
type NodeSlots struct {
	Name  string `json:"name"`
	Slots int    `json:"slots"`
	InUse int    `json:"in_use"`
	// Unmeasured: the markers of the node could not be read this tick, so its parked runs are
	// not counted; the brake of the node is closed.
	Unmeasured bool `json:"unmeasured,omitempty"`
}

// apply walks the starts and resumes of ps in order and lets each through, drops it (pause)
// or turns it into a defer with the text of the first closed brake: pause, usage, memory, cpu,
// slots, milestone, software. A push and the judge of ci-rerun start no run: only the pause and the
// usage brake hold them (usageThrough). Other actions pass untouched. A start or resume whose run already
// holds a slot (planned.holdsSlot) skips slots, milestone and software and does not count in their
// totals, but counts for memory and cpu. The starts are tested against the brake after subtracting
// the slots the closes in ps free (freed); b itself stays the measurement.
func (b *Brake) apply(ps []planned) []planned {
	ps = b.withoutHeldAdopt(ps)
	out := make([]planned, 0, len(ps))
	eff := b.freed(ps)
	var n admitCount
	n.on = map[string]int{}
	for _, p := range ps {
		if p.Kind == KindPushRecover {
			out = append(out, b.recoverPassed(p))
			continue
		}
		if p.group() != 2 && p.Kind != KindCIRerunJudge {
			out = append(out, p)
			continue
		}
		if b.Paused {
			continue
		}
		if p.Kind == KindPush || p.Kind == KindCIRerunJudge {
			out = append(out, b.usageThrough(p))
			continue
		}
		if reason := eff.closed(p, n.passed, n.admitted, n.software, n.on); reason != "" {
			out = append(out, planned{Action: Action{
				Kind: KindDefer, Repo: p.Repo, Issue: p.Issue, Schedule: p.Schedule, Slot: p.Slot,
				Language: p.Language, Reason: reason,
			}})
			continue
		}
		n.admit(p)
		out = append(out, p)
	}
	return out
}

// admitCount is what the starts let through so far count in the brake (apply).
type admitCount struct {
	passed, admitted, software int
	on                         map[string]int
}

// admit counts the start p that passed the brake.
func (n *admitCount) admit(p planned) {
	if p.node == "" {
		n.passed++
	}
	if !p.holdsSlot {
		if p.node == "" {
			n.admitted++
		} else {
			n.on[p.node]++
		}
		if p.software {
			n.software++
		}
	}
}

// recoverPassed is the recover p with Braked set: a recover is never dropped, apply reads Braked
// to answer in plain language.
func (b *Brake) recoverPassed(p planned) planned {
	if b.Paused {
		p.Braked = "pause"
	} else {
		p.Braked = b.UsageClosed()
	}
	return p
}

// usageThrough is p, or the defer of the usage brake: a push runs no session and the judge of
// ci-rerun is one model call about a run that stays open, so only the pause and the usage brake hold
// them back, and they count for no slot, no software limit and no memory reserve.
func (b *Brake) usageThrough(p planned) planned {
	if reason := b.UsageClosed(); reason != "" {
		return planned{Action: Action{
			Kind: KindDefer, Repo: p.Repo, Issue: p.Issue, Language: p.Language, Reason: reason,
		}}
	}
	return p
}

// holdsJudge reports whether the pause or a closed usage brake holds back the judge of ci-rerun; a nil
// b holds nothing.
func (b *Brake) holdsJudge() bool { return b != nil && (b.Paused || b.UsageClosed() != "") }

// UsageClosed returns the defer text of the usage brake, or "" when it is open. The triage round
// uses it too, so both brakes close on the same text and thresholds.
func (b *Brake) UsageClosed() string {
	if !b.UsageMeasured {
		if b.UsageError != "" {
			return "usage: not measured (" + b.UsageError + ")"
		}
		return "usage: not measured"
	}
	if b.SessionPct >= b.HaltPctSession || b.WeekPct >= b.HaltPctWeek {
		return fmt.Sprintf("usage: session %d%%, week %d%%", b.SessionPct, b.WeekPct)
	}
	return ""
}

// closed returns the defer text of the first closed brake for p, or "" when all are open.
func (b *Brake) closed(p planned, passed, admitted, admittedSoftware int, admittedOn map[string]int) string {
	if reason := b.UsageClosed(); reason != "" {
		return reason
	}
	if reason := b.blind(p); reason != "" {
		return reason
	}
	if b.Manual {
		return ""
	}
	if p.node != "" {
		return b.nodeClosed(p, admittedOn[p.node], admittedSoftware)
	}
	if b.MemAvailableGiB == nil {
		return "memory: MemAvailable not measured"
	}
	if *b.MemAvailableGiB-float64(passed*b.ReservePerRunGB) < float64(b.MinMemAvailableGB) {
		return fmt.Sprintf("memory: MemAvailable %.1f GiB - %d x %d GiB < %d GiB",
			*b.MemAvailableGiB, passed, b.ReservePerRunGB, b.MinMemAvailableGB)
	}
	if b.MaxMemPressurePct > 0 && b.MemPressurePct != nil && *b.MemPressurePct >= b.MaxMemPressurePct {
		return fmt.Sprintf("memory: pressure full avg60 %.1f %% >= %.1f %%", *b.MemPressurePct, b.MaxMemPressurePct)
	}
	if b.MaxCPUPressurePct > 0 && b.CPUPressurePct != nil && *b.CPUPressurePct >= b.MaxCPUPressurePct {
		return fmt.Sprintf("cpu: pressure some avg60 %.1f %% >= %.1f %%", *b.CPUPressurePct, b.MaxCPUPressurePct)
	}
	if p.holdsSlot {
		return ""
	}
	if b.InUse+admitted >= b.Slots {
		return fmt.Sprintf("slots: %d of %d in use", b.InUse+admitted, b.Slots)
	}
	if reason := milestoneClosed(p.reserve, b.Slots, b.InUse+admitted, ""); reason != "" {
		return reason
	}
	if p.software && b.SoftwareInUse+admittedSoftware >= b.MaxSoftware {
		return fmt.Sprintf("software: %d of %d in use", b.SoftwareInUse+admittedSoftware, b.MaxSoftware)
	}
	return ""
}

// milestoneClosed is the defer text of a start (reserve) that must keep one slot free for
// milestone work: it is closed when exactly one slot is free. A single-slot pool never holds
// one back (the start would never run), and two or more free leave one over. name is the node
// ("" is this host).
func milestoneClosed(reserve bool, slots, inUse int, name string) string {
	if !reserve || slots <= 1 || slots-inUse >= 2 {
		return ""
	}
	reason := fmt.Sprintf("milestone: %d of %d slots free, one kept for milestone work", slots-inUse, slots)
	if name != "" {
		reason += " on " + name
	}
	return reason
}

// blind is closed for a run on a node whose markers were not readable this tick: an unknown
// occupancy never lets an extra run in, a parked one included, and not for lighthouse run
// (Manual) either.
func (b *Brake) blind(p planned) string {
	if n, ok := b.Nodes[p.node]; ok && p.node != "" && n.Unmeasured {
		return "markers not readable"
	}
	return ""
}

// nodeClosed is closed for a run on a node: no memory brake (the memory is not this host's), the
// slots of the node, then the software limit, which is host-wide.
func (b *Brake) nodeClosed(p planned, admitted, admittedSoftware int) string {
	n, ok := b.Nodes[p.node]
	if p.holdsSlot {
		return ""
	}
	if !ok {
		return fmt.Sprintf("slots: node %s not configured", p.node)
	}
	if n.InUse+admitted >= n.Slots {
		return fmt.Sprintf("slots: %d of %d in use on %s", n.InUse+admitted, n.Slots, n.Name)
	}
	if reason := milestoneClosed(p.reserve, n.Slots, n.InUse+admitted, n.Name); reason != "" {
		return reason
	}
	if p.software && b.SoftwareInUse+admittedSoftware >= b.MaxSoftware {
		return fmt.Sprintf("software: %d of %d in use", b.SoftwareInUse+admittedSoftware, b.MaxSoftware)
	}
	return ""
}

// CountRun counts one open or parked run on node ("" is this host) of profile with command: a run
// on this host takes one of its slots, a run on a node one of that node's, and a software run
// counts toward the host-wide software limit either way. A run on a node that is not in Nodes is
// not counted there. A push row (command push-workflows) or a decision row (command decision)
// runs no session and counts for nothing.
func (b *Brake) CountRun(node, profile, command string) {
	if command == cmdPush || command == cmdDecision {
		return
	}
	if node == "" {
		b.InUse++
	} else if n, ok := b.Nodes[node]; ok {
		n.InUse++
		b.Nodes[node] = n
	}
	if profile == ProfileSoftware {
		b.SoftwareInUse++
	}
}

// freed returns a copy of b, with its own Nodes, in which every close in ps that frees a slot
// (planned.frees) is subtracted the way CountRun counted its run: one of InUse for a run on this
// host, one of its node's InUse for a run on a node in Nodes, nothing for a node outside Nodes,
// and one of SoftwareInUse for a software run. No count drops below zero.
func (b *Brake) freed(ps []planned) *Brake {
	f := *b
	f.Nodes = maps.Clone(b.Nodes)
	for _, p := range ps {
		if !p.frees {
			continue
		}
		if p.node == "" {
			f.InUse = max(f.InUse-1, 0)
		} else if n, ok := f.Nodes[p.node]; ok {
			n.InUse = max(n.InUse-1, 0)
			f.Nodes[p.node] = n
		}
		if p.software {
			f.SoftwareInUse = max(f.SoftwareInUse-1, 0)
		}
	}
	return &f
}
