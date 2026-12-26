package forge

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
)

const (
	needsMind  = "needs-mind"
	inProgress = "in-progress"
)

func TestLabelEvents(t *testing.T) {
	srv, c := boardClient(t)
	srv.Issues = knownIssue(5)
	t1 := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Hour)
	srv.LabelEvents = map[int][]forgetest.LabelEvent{5: {
		{Label: inProgress, Added: false, At: t2},
		{Label: needsMind, Added: true, At: t1},
	}}
	got, err := c.LabelEvents(context.Background(), 5)
	if err != nil {
		t.Fatal(err)
	}
	want := []LabelEvent{{Label: needsMind, Added: true, At: t1}, {Label: inProgress, Added: false, At: t2}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("LabelEvents = %+v, want %+v", got, want)
	}
}

func TestLabelEventsFollowsPages(t *testing.T) {
	srv, c := boardClient(t)
	srv.Issues = knownIssue(5)
	base := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	var evs []forgetest.LabelEvent
	for i := range 150 {
		evs = append(evs, forgetest.LabelEvent{Label: fmt.Sprint("l", i), Added: true, At: base.Add(time.Duration(i) * time.Minute)})
	}
	srv.LabelEvents = map[int][]forgetest.LabelEvent{5: evs}
	got, err := c.LabelEvents(context.Background(), 5)
	if err != nil || len(got) != 150 {
		t.Fatalf("LabelEvents = %d events, %v; want 150", len(got), err)
	}
}

func TestLabelEventsFailingPageIsAnError(t *testing.T) {
	srv, c := boardClient(t)
	srv.Issues = knownIssue(5)
	var evs []forgetest.LabelEvent
	for range 150 {
		evs = append(evs, forgetest.LabelEvent{Label: "x", Added: true})
	}
	srv.LabelEvents = map[int][]forgetest.LabelEvent{5: evs}
	srv.LabelEventsPage2Fails = map[int]bool{5: true}
	if got, err := c.LabelEvents(context.Background(), 5); err == nil || got != nil {
		t.Errorf("LabelEvents = %+v, %v; want nil and an error", got, err)
	}
}

func TestLabelEventsUnknownIssueIsEmpty(t *testing.T) {
	_, c := boardClient(t)
	got, err := c.LabelEvents(context.Background(), 9)
	if err != nil || len(got) != 0 {
		t.Errorf("LabelEvents = %+v, %v; want empty and no error", got, err)
	}
}

// knownIssue is the Issues of a server that knows issue number.
func knownIssue(number int) map[int]map[string]any {
	return map[int]map[string]any{number: {"number": number}}
}
