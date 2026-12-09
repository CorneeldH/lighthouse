package brakefaults

import (
	"reflect"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
)

// Classification: pure function. These tests fail if Detect reports a real limit as a fault,
// misses a measurement that failed, or couples the fields (usage closing hides memory).

func gib(v float64) *float64 { return &v }

// open is a brake in which every measurement succeeded and no limit is reached.
func open() dispatch.Brake {
	return dispatch.Brake{UsageMeasured: true, SessionPct: 10, WeekPct: 10, HaltPctSession: 90, HaltPctWeek: 90,
		MemAvailableGiB: gib(32), MinMemAvailableGB: 4, Slots: 2}
}

func TestDetectUsage(t *testing.T) {
	b := open()
	b.UsageMeasured = false
	want := []Detected{{Brake: "usage", Reason: b.UsageClosed()}}
	if got := Detect(b, nil); !reflect.DeepEqual(got, want) || want[0].Reason == "" {
		t.Errorf("Detect = %+v, want %+v", got, want)
	}
}

func TestDetectMemory(t *testing.T) {
	b := open()
	b.MemAvailableGiB = nil
	want := []Detected{{Brake: "memory", Reason: "memory: MemAvailable not measured"}}
	if got := Detect(b, nil); !reflect.DeepEqual(got, want) {
		t.Errorf("Detect = %+v, want %+v", got, want)
	}
}

func TestDetectMemoryWhileUsageClosed(t *testing.T) {
	b := open()
	b.UsageMeasured, b.MemAvailableGiB = false, nil
	got := Detect(b, nil)
	if len(got) != 2 || got[0].Brake != "usage" || got[1].Brake != "memory" {
		t.Errorf("Detect = %+v, want usage and memory", got)
	}
}

func TestDetectMarkersPerNode(t *testing.T) {
	b := open()
	b.Nodes = map[string]dispatch.NodeSlots{
		"n2": {Name: "two", Unmeasured: true}, "n1": {Name: "one", Unmeasured: true}, "n3": {Name: "three"},
	}
	got := Detect(b, map[string]string{"n1": "boom", "n2": "bang"})
	want := []Detected{
		{Brake: "markers", Node: "n1", Reason: "markers not readable: boom"},
		{Brake: "markers", Node: "n2", Reason: "markers not readable: bang"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Detect = %+v, want %+v", got, want)
	}
}

func TestDetectRealLimitsNothing(t *testing.T) {
	b := open()
	b.SessionPct, b.MemAvailableGiB, b.InUse = 95, gib(1), 2
	b.Nodes = map[string]dispatch.NodeSlots{"n1": {Name: "one", Slots: 1, InUse: 1}}
	if got := Detect(b, nil); len(got) != 0 {
		t.Errorf("Detect = %+v, want none: real limits are no faults", got)
	}
}
