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
