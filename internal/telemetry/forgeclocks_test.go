package telemetry

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

const (
	needsMind  = "needs-mind"
	inProgress = "in-progress"
)

type fakeClockForge struct {
	issue  forge.Issue
	events []forge.LabelEvent
	err    error
}

func (f fakeClockForge) Issue(context.Context, int) (forge.Issue, error) { return f.issue, nil }

// fakeLabelClockForge adds the LabelEventer a GitHub has.
type fakeLabelClockForge struct{ fakeClockForge }

func (f fakeLabelClockForge) LabelEvents(context.Context, int) ([]forge.LabelEvent, error) {
	return f.events, f.err
}

func TestForgeClockTimes(t *testing.T) {
	t0 := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	h := func(n int) time.Time { return t0.Add(time.Duration(n) * time.Hour) }
	issue := forge.Issue{CreatedAt: t0, ClosedAt: h(10)}
	events := []forge.LabelEvent{
		{Label: needsMind, Added: true, At: h(1)},
		{Label: needsMind, Added: false, At: h(2)},
		{Label: needsMind, Added: true, At: h(3)},
		{Label: inProgress, Added: true, At: h(4)},
		{Label: inProgress, Added: true, At: h(5)},
	}
	got, err := ForgeClockTimes(fakeLabelClockForge{fakeClockForge{issue: issue, events: events}}, needsMind, inProgress)(context.Background(), 7)
	want := ClockTimes{CreatedAt: t0, NeedsMindAt: h(1), TodoPickupAt: h(4), ClosedAt: h(10), LabelEventsKnown: true}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestForgeClockTimesNoEvents(t *testing.T) {
	f := fakeLabelClockForge{fakeClockForge{issue: forge.Issue{}}}
	got, err := ForgeClockTimes(f, needsMind, inProgress)(context.Background(), 7)
	if err != nil || !got.LabelEventsKnown || !got.NeedsMindAt.IsZero() || !got.TodoPickupAt.IsZero() {
		t.Fatalf("got %+v, %v; want known with zero times", got, err)
	}
}

func TestForgeClockTimesWithoutLabelEventer(t *testing.T) {
	got, err := ForgeClockTimes(fakeClockForge{}, needsMind, inProgress)(context.Background(), 7)
	if err != nil || got.LabelEventsKnown {
		t.Fatalf("got %+v, %v; want LabelEventsKnown false", got, err)
	}
}

func TestForgeClockTimesEventError(t *testing.T) {
	boom := errors.New("boom")
	f := fakeLabelClockForge{fakeClockForge{err: boom}}
	_, err := ForgeClockTimes(f, needsMind, inProgress)(context.Background(), 7)
	if !errors.Is(err, boom) || err == nil || !strings.Contains(err.Error(), "label events of issue 7") {
		t.Fatalf("err = %v; want it to wrap boom and name the label events of issue 7", err)
	}
}
