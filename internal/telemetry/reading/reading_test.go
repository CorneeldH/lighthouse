package reading

import (
	"testing"
	"time"
)

func TestSetupBetweenHarnessFromReading(t *testing.T) {
	r := Reading{Harness: "codex", Entries: []Entry{{At: time.Unix(10, 0), Type: "user"}}}
	got := r.SetupBetween(time.Time{}, time.Time{})
	if got.Harness == nil || *got.Harness != "codex" {
		t.Fatalf("Harness = %v, want codex", got.Harness)
	}
	empty := Reading{Harness: "codex"}
	if h := empty.SetupBetween(time.Time{}, time.Time{}).Harness; h != nil {
		t.Fatalf("Harness without entries = %q, want nil", *h)
	}
}

func fptr(f float64) *float64 { return &f }

func TestUsageBetweenCostKind(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		name     string
		msgs     []Message
		wantKind string
		wantCost *float64
	}{
		{"all reported", []Message{{At: at, Model: "claude-sonnet-5-5", Cost: fptr(0.25)}, {At: at, Model: "claude-sonnet-5-5", Cost: fptr(0.5)}}, "reported", fptr(0.75)},
		{"one without reported cost falls back to estimate", []Message{{At: at, Model: "claude-sonnet-5-5", Cost: fptr(0.25)}, {At: at, Model: "claude-sonnet-5-5"}}, "estimate", fptr(0)},
		{"unpriced model without cost", []Message{{At: at, Model: "no-such-model"}}, "", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := Reading{Messages: c.msgs}.UsageBetween(time.Time{}, time.Time{})[c.msgs[0].Model]
			if u.CostKind != c.wantKind {
				t.Fatalf("CostKind = %q, want %q", u.CostKind, c.wantKind)
			}
			if (u.Cost == nil) != (c.wantCost == nil) || (c.wantCost != nil && *u.Cost != *c.wantCost) {
				t.Fatalf("Cost = %v, want %v", u.Cost, c.wantCost)
			}
		})
	}
}

func TestReadingScopeSignalsSums(t *testing.T) {
	r := Reading{Entries: []Entry{
		{Signals: ScopeSignals{Handoffs: 1, NewIssues: 2}},
		{},
		{Signals: ScopeSignals{Handoffs: 1, IgnoreMarks: 3}},
	}}
	want := ScopeSignals{Handoffs: 2, NewIssues: 2, IgnoreMarks: 3}
	if got := r.ScopeSignals(); got != want {
		t.Errorf("ScopeSignals() = %+v, want %+v", got, want)
	}
}
