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
