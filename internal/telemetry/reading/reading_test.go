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

// TestUsageByPartBetweenSplitsByChainPart proves the key (model, chain part): one model in two
// parts gives two sums, each with its own reported cost, and UsageBetween still sums the model.
func TestUsageByPartBetweenSplitsByChainPart(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	const model = "claude-sonnet-5-5"
	r := Reading{Messages: []Message{
		{At: at, Model: model, Cost: fptr(0.25), ChainPart: "spec_review"},
		{At: at, Model: model, Cost: fptr(0.5)},
		{At: at, Model: model, Cost: fptr(1), ChainPart: "spec_review"},
	}}
	got := r.UsageByPartBetween(time.Time{}, time.Time{})
	if len(got) != 2 {
		t.Fatalf("keys = %v, want 2", got)
	}
	review := got[UsageKey{Model: model, ChainPart: "spec_review"}]
	if review.Cost == nil || *review.Cost != 1.25 || review.CostKind != CostReported {
		t.Errorf("spec_review = %v %q, want 1.25 reported", review.Cost, review.CostKind)
	}
	if rest := got[UsageKey{Model: model}]; rest.Cost == nil || *rest.Cost != 0.5 {
		t.Errorf("no part = %v, want 0.5", rest.Cost)
	}
	if all := r.UsageBetween(time.Time{}, time.Time{})[model]; all.Cost == nil || *all.Cost != 1.75 {
		t.Errorf("UsageBetween = %v, want 1.75", all.Cost)
	}
}
