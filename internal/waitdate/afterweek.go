package waitdate

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

const (
	afterWeekKind = "after_week"
	week          = 7 * 24 * time.Hour
)

// AfterWeek is the choice to start an issue only after the usage week it was made in. Since is
// when it was made; Reset is the end of that week as measured then, zero when it was not measured.
type AfterWeek struct {
	Since, Reset time.Time
}

type afterWeekJSON struct {
	Kind    string    `json:"kind"`
	Version int       `json:"version"`
	Wait    bool      `json:"wait"`
	ResetAt time.Time `json:"reset_at,omitzero"`
}

// RenderAfterWeek writes the marker line of the choice; reset may be zero (not measured).
func RenderAfterWeek(reset time.Time) string {
	return encode(afterWeekJSON{Kind: afterWeekKind, Version: 1, Wait: true, ResetAt: reset.UTC()})
}

// RenderAfterWeekOff writes the marker line that takes an earlier choice back.
func RenderAfterWeekOff() string {
	return encode(afterWeekJSON{Kind: afterWeekKind, Version: 1})
}

// CurrentAfterWeek returns the choice of the newest after_week marker among trusted comments
// (oldest first); ok is false without one, or when the newest takes the choice back.
func CurrentAfterWeek(trusted []protocol.Comment) (w AfterWeek, ok bool) {
	for _, c := range slices.Backward(trusted) {
		raw, found := firstLineJSON(c.Body)
		if !found {
			continue
		}
		var m afterWeekJSON
		if json.Unmarshal([]byte(raw), &m) != nil || m.Kind != afterWeekKind || m.Version != 1 {
			continue
		}
		since, err := time.Parse(time.RFC3339, c.CreatedAt)
		if !m.Wait || err != nil {
			return AfterWeek{}, false
		}
		return AfterWeek{Since: since, Reset: m.ResetAt}, true
	}
	return AfterWeek{}, false
}

// Waits reports whether the week of the choice still runs at now, and until when. measured is the
// reset of the week window as measured now, zero when it is not measured. until is zero when the
// issue waits because no reset is known. A window that was reset early (measured lies more than a
// week after the choice) ends the wait as well. A Reset from before the choice came from a stale
// measurement of the week before it and counts as unknown.
func (w AfterWeek) Waits(now, measured time.Time) (until time.Time, waits bool) {
	if !w.Reset.After(w.Since) {
		w.Reset = time.Time{}
	}
	if !w.Reset.IsZero() && !now.Before(w.Reset) {
		return time.Time{}, false
	}
	if !measured.IsZero() {
		if w.Since.Before(measured.Add(-week)) || w.Since.Before(measured) && !now.Before(measured) {
			return time.Time{}, false
		}
		if now.Before(measured) {
			return measured, true
		}
	}
	return w.Reset, true
}
