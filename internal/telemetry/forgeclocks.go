// This file carries the forge side of the clocks: the times a trajectory starts and ends.

package telemetry

import (
	"context"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// ClockForge is the part of a forge that ForgeClockTimes uses. A forge that also implements
// forge.LabelEventer (GitHub) gives the label times.
type ClockForge interface {
	Issue(ctx context.Context, number int) (forge.Issue, error)
}

// ClockTimes are the forge times of one issue. A zero time is unknown. LabelEventsKnown is true
// once the label events were read, also when they hold none of the two labels.
type ClockTimes struct {
	CreatedAt, NeedsMindAt, TodoPickupAt, ClosedAt time.Time
	LabelEventsKnown                               bool
}

// ForgeClockTimes returns a source of the forge times of an issue. NeedsMindAt is the first
// time needsMindLabel was added, TodoPickupAt the first time inProgressLabel was added. A forge
// without label events leaves LabelEventsKnown false. ClosedAt is the close of the issue as
// the forge reports it (the latest one for a reopened issue).
func ForgeClockTimes(f ClockForge, needsMindLabel, inProgressLabel string) func(ctx context.Context, issue int) (ClockTimes, error) {
	return func(ctx context.Context, number int) (ClockTimes, error) {
		is, err := f.Issue(ctx, number)
		if err != nil {
			return ClockTimes{}, err
		}
		out := ClockTimes{CreatedAt: is.CreatedAt, ClosedAt: is.ClosedAt}
		le, ok := f.(forge.LabelEventer)
		if !ok {
			return out, nil
		}
		events, err := le.LabelEvents(ctx, number)
		if err != nil {
			return ClockTimes{}, fmt.Errorf("label events of issue %d: %w", number, err)
		}
		out.LabelEventsKnown = true
		out.NeedsMindAt = firstAdded(events, needsMindLabel)
		out.TodoPickupAt = firstAdded(events, inProgressLabel)
		return out, nil
	}
}

// firstAdded is the earliest time label was added, zero when it never was.
func firstAdded(events []forge.LabelEvent, label string) time.Time {
	var first time.Time
	for _, e := range events {
		if e.Added && e.Label == label && (first.IsZero() || e.At.Before(first)) {
			first = e.At
		}
	}
	return first
}
