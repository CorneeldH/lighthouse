package dispatch

import (
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/runs"
)

// A scheduled job's green PR that widens [decisions] never merges and asks no human: the run
// closes failed with the literal reason, the PR named, before the merge rule. Red when prPhase
// merges a widening PR, asks a Question about it, or words the reason otherwise.
func TestScheduledWideningFails(t *testing.T) {
	t.Parallel()
	pr := ownPR("OPEN", "MERGEABLE", "SUCCESS")
	pr.Number, pr.WidensDecisions = 57, true
	in := finishInput(40*time.Minute, 90*time.Minute)
	inPRPhase(&in, scheduledNow.Add(-10*time.Minute), pr)
	got := Decide(in)
	if want := []Action{closeAction(runs.Failed, "PR #57 widens [decisions]", 57, false, false)}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// A scheduled job's green PR whose widening the tick could not measure (a failed fetch) neither
// merges nor fails: the run stays open and the next tick measures again. Red when prPhase merges
// on an unknown measurement (mergeNow ignores WideningUnknown) or refuses the PR for it.
func TestScheduledWideningUnknownWaits(t *testing.T) {
	t.Parallel()
	pr := ownPR("OPEN", "MERGEABLE", "SUCCESS")
	pr.Number, pr.WideningUnknown = 57, true
	in := finishInput(40*time.Minute, 90*time.Minute)
	inPRPhase(&in, scheduledNow.Add(-10*time.Minute), pr)
	if got := Decide(in); len(got) != 0 {
		t.Errorf("got %+v, want no action while the widening is unknown", got)
	}
}
