package dispatch

import (
	"slices"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

// afterWeekInput is brake-open (issue 7 on Controller, every brake open) with body as an extra
// comment, made one hour before now.
func afterWeekInput(t *testing.T, body string) Input {
	in := loadInput(t, "brake-open")
	if body != "" {
		it := item7(&in)
		it.Comments = append(it.Comments, Comment{ID: 61, Author: "owner", Body: body + "\n\nx",
			CreatedAt: in.Now.Add(-time.Hour).Format(time.RFC3339)})
	}
	return in
}

// Red when a start slips through before the reset of the week, or stays held after it.
func TestDecideAfterWeek(t *testing.T) {
	t.Parallel()
	reset := loadInput(t, "brake-open").Now.Add(48 * time.Hour)
	on := waitdate.RenderAfterWeek(reset)
	const waits = "defer:after week: waits for the reset of the week window at 2026-11-02 12:00 UTC:"
	const unmeasured = "defer:after week: reset of the week window not measured:"
	for _, tc := range []struct {
		name  string
		body  string
		now   time.Time
		meter time.Time
		want  string
	}{
		{"no choice starts as before", "", time.Time{}, reset, "start::"},
		{"week still runs", on, time.Time{}, reset, waits},
		{"last second of the week", on, reset.Add(-time.Second), reset, waits},
		{"first tick after the reset", on, reset, reset.Add(7 * 24 * time.Hour), "start::"},
		{"reset never measured", waitdate.RenderAfterWeek(time.Time{}), time.Time{}, time.Time{}, unmeasured},
		{"reset measured by the tick", waitdate.RenderAfterWeek(time.Time{}), time.Time{}, reset, waits},
		{"choice taken back", waitdate.RenderAfterWeekOff(), time.Time{}, reset, "start::"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := afterWeekInput(t, tc.body)
			if !tc.now.IsZero() {
				in.Now = tc.now
			}
			in.Brake.WeekResetAt = tc.meter
			if got := summary(Decide(in)); !slices.Equal(got, []string{tc.want}) {
				t.Errorf("Decide = %q, want %q", got, tc.want)
			}
		})
	}
}

// Red when an unmeasured usage still hands decide a reset.
func TestWeekResetNeedsAMeasurement(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 31, 14, 0, 0, 0, time.UTC)
	if got := (&Brake{WeekResetAt: at}).weekReset(); !got.IsZero() {
		t.Errorf("unmeasured: %v, want zero", got)
	}
	if got := (&Brake{UsageMeasured: true, WeekResetAt: at}).weekReset(); !got.Equal(at) {
		t.Errorf("measured: %v, want %v", got, at)
	}
	if got := (*Brake)(nil).weekReset(); !got.IsZero() {
		t.Errorf("no brake: %v, want zero", got)
	}
}

// Red when an investigation, which keeps the place of its run and skips planned, starts in the week.
func TestInvestigateWaitsForTheWeek(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "investigate-brake-usage")
	in.Brake = nil
	reset := in.Now.Add(time.Hour)
	it := item7(&in)
	it.Comments = append(it.Comments, Comment{ID: 90, Author: "owner", Body: waitdate.RenderAfterWeek(reset),
		CreatedAt: in.Now.Add(-time.Minute).Format(time.RFC3339)})
	if got := Decide(in); len(got) != 1 || got[0].Kind != KindDefer {
		t.Errorf("in the week: Decide = %+v, want one defer", got)
	}
	in.Now = reset
	if got := investigateSummary(Decide(in)); !slices.Equal(got, []string{"start:investigate:63"}) {
		t.Errorf("after the reset: Decide = %q, want the investigation", got)
	}
}
