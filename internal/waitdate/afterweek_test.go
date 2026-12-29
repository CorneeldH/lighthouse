package waitdate

import (
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

var (
	chosen = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	reset  = time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)
)

// Red when the wait ends before the reset, outlives it, or starts without a known reset.
func TestAfterWeekWaits(t *testing.T) {
	var none time.Time
	next := reset.Add(week)
	for _, tc := range []struct {
		name               string
		marker, now, meter time.Time
		until              time.Time
		waits              bool
	}{
		{"just before the reset", reset, reset.Add(-time.Second), reset, reset, true},
		{"on the reset", reset, reset, reset, none, false},
		{"on the reset, meter down", reset, reset, none, none, false},
		{"meter down before the reset", reset, chosen, none, reset, true},
		{"no reset known at all", none, chosen, none, none, true},
		{"measured only later", none, chosen, reset, reset, true},
		{"measured only after the reset", none, reset.Add(time.Hour), next, none, false},
		{"stale meter after the reset", none, reset.Add(time.Hour), reset, none, false},
		{"meter from before the choice", none, chosen, chosen.Add(-time.Hour), none, true},
		{"marker with the reset of the week before", chosen.Add(-time.Minute), chosen.Add(time.Hour), reset, reset, true},
		{"marker and meter of the week before", chosen.Add(-time.Minute), chosen, chosen.Add(-time.Minute), none, true},
		{"window reset early", reset, chosen.Add(2 * time.Hour), chosen.Add(week + time.Hour), none, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			until, waits := AfterWeek{Since: chosen, Reset: tc.marker}.Waits(tc.now, tc.meter)
			if waits != tc.waits || !until.Equal(tc.until) {
				t.Errorf("Waits = %v, %v; want %v, %v", until, waits, tc.until, tc.waits)
			}
		})
	}
}

// Red when the newest marker does not win or another marker kind is read as the choice.
func TestCurrentAfterWeek(t *testing.T) {
	at := func(body string) protocol.Comment {
		return protocol.Comment{Body: body + "\n\nx", CreatedAt: chosen.Format(time.RFC3339)}
	}
	on, off := at(RenderAfterWeek(reset)), at(RenderAfterWeekOff())
	other := at(Render(Wait{Form: FormNone}))
	for _, tc := range []struct {
		name     string
		comments []protocol.Comment
		ok       bool
	}{
		{"none", nil, false},
		{"chosen", []protocol.Comment{on, other}, true},
		{"taken back", []protocol.Comment{on, off}, false},
		{"chosen again", []protocol.Comment{on, off, on}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, ok := CurrentAfterWeek(tc.comments)
			if ok != tc.ok || ok && (!w.Reset.Equal(reset) || !w.Since.Equal(chosen)) {
				t.Errorf("CurrentAfterWeek = %+v, %v; want ok %v", w, ok, tc.ok)
			}
		})
	}
	if w, ok := CurrentAfterWeek([]protocol.Comment{at(RenderAfterWeek(time.Time{}))}); !ok || !w.Reset.IsZero() {
		t.Errorf("unmeasured choice = %+v, %v; want a zero reset", w, ok)
	}
}
