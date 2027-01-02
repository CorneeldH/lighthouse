package dispatch

import (
	"time"

	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

// afterWeek is the defer text of an issue a human handed over with *after the week* while that
// usage week still runs, "" otherwise. It.Comments holds trusted authors only.
func (c issueCtx) afterWeek() string {
	w, ok := waitdate.CurrentAfterWeek(c.it.ProtocolComments())
	if !ok {
		return ""
	}
	until, waits := w.Waits(c.now, c.weekReset)
	switch {
	case !waits:
		return ""
	case until.IsZero():
		return "after week: reset of the week window not measured"
	}
	return "after week: waits for the reset of the week window at " + until.In(c.now.Location()).Format("2006-01-02 15:04 MST")
}

// weekReset is the measured reset of the week window, zero without a brake or a measurement.
func (b *Brake) weekReset() time.Time {
	if b == nil || !b.UsageMeasured {
		return time.Time{}
	}
	return b.WeekResetAt
}
