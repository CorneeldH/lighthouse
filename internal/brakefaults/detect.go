package brakefaults

import (
	"maps"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
)

// memoryReason is the reason of a memory fault: the same text the brake defers with.
const memoryReason = "memory: MemAvailable not measured"

// Detect lists the faults of one tick: a measurement that failed, never a limit that is reached.
// Each field is read apart, so a closed usage brake does not hide a memory fault. nodeReasons
// holds the read error per node id whose markers were not readable.
func Detect(b dispatch.Brake, nodeReasons map[string]string) []Detected {
	var out []Detected
	if !b.UsageMeasured {
		out = append(out, Detected{Brake: "usage", Reason: b.UsageClosed()})
	}
	if b.MemAvailableGiB == nil {
		out = append(out, Detected{Brake: "memory", Reason: memoryReason})
	}
	for _, id := range slices.Sorted(maps.Keys(b.Nodes)) {
		if b.Nodes[id].Unmeasured {
			out = append(out, Detected{Brake: "markers", Node: id, Reason: "markers not readable: " + nodeReasons[id]})
		}
	}
	return out
}
