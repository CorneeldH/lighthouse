package dispatch

import (
	"reflect"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// parkedControllerInput is item 7 on Controller with the tick's own new Parked (stays: controller),
// the blocked_issue label and an active blocker (o/r#5 open).
func parkedControllerInput(t *testing.T) Input {
	t.Helper()
	in := loadInput(t, "controller-new-issue-active-blocker-parked")
	in.Repos[0].Labels = testLabels
	item7(&in).Labels = []string{"blocked_issue"}
	item7(&in).BlockedBy = []forge.Blocker{{Repo: "o/r", Issue: 5, State: "OPEN"}}
	setLastParked(&in, stayingParked)
	return in
}

// A parked Controller item with an active blocker is held, never parked again and never started.
// Making parkOrHold park again turns this red.
func TestParkedControllerItemIsHeldNotParkedAgain(t *testing.T) {
	t.Parallel()
	in := parkedControllerInput(t)
	if got := kinds(Decide(in)); !reflect.DeepEqual(got, []Kind{KindHold}) {
		t.Errorf("Decide = %v, want one hold", got)
	}
}

// Once the blocker is done the item is unparked in place (Kept) and nothing starts in the same
// tick. Dropping the parkedOnController rule turns this red.
func TestParkedControllerItemUnparksWhenBlockerDone(t *testing.T) {
	t.Parallel()
	in := parkedControllerInput(t)
	item7(&in).BlockedBy = []forge.Blocker{{Repo: "o/r", Issue: 5, State: "CLOSED"}}
	got := Decide(in)
	if len(got) != 1 || got[0].Kind != KindUnpark || !got[0].Kept || got[0].ItemID != "I7" {
		t.Errorf("Decide = %+v, want one Kept unpark of I7", got)
	}
}

// With the label gone the last Handoff starts: the tick after the unpark. Pins that the label is
// the only thing between the unpark and the start.
func TestAfterUnparkHandoffStarts(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "handoff-start")
	if item7(&in).Status != statusController {
		t.Fatalf("fixture premise: status %q, want Controller", item7(&in).Status)
	}
	if got := kinds(Decide(in)); !reflect.DeepEqual(got, []Kind{KindStart}) {
		t.Errorf("Decide = %v, want one start", got)
	}
}

// A human-held blocked_external item is held, also when the blocker is done: the tick plans
// nothing for it, no unpark and no start, while blocked_external stands. Before the hold the
// item fell through to the start with both labels on.
func TestParkedControllerItemWithBlockedExternalIsLeftAlone(t *testing.T) {
	t.Parallel()
	in := parkedControllerInput(t)
	item7(&in).BlockedBy = []forge.Blocker{{Repo: "o/r", Issue: 5, State: "CLOSED"}}
	item7(&in).Labels = []string{"blocked_issue", "blocked_external"}
	if got := Decide(in); len(got) != 0 {
		t.Errorf("Decide = %+v, want no action", got)
	}
}

// needsHuman stays first in controllerRule: a needs_* item goes to To do, not unparked.
func TestParkedControllerWithNeedsActionGoesToToDo(t *testing.T) {
	t.Parallel()
	in := parkedControllerInput(t)
	item7(&in).BlockedBy = []forge.Blocker{{Repo: "o/r", Issue: 5, State: "CLOSED"}}
	item7(&in).Labels = []string{"blocked_issue", "needs_action"}
	if got := kinds(Decide(in)); !reflect.DeepEqual(got, []Kind{KindToDo}) {
		t.Errorf("Decide = %v, want one todo", got)
	}
}
