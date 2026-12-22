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
	pr := ownPR("OPEN", "MERGEABLE", "SUCCESS")
	pr.Number, pr.WidensDecisions = 57, true
	in := finishInput(40*time.Minute, 90*time.Minute)
	inPRPhase(&in, scheduledNow.Add(-10*time.Minute), pr)
	got := Decide(in)
	if want := []Action{closeAction(runs.Failed, "PR #57 widens [decisions]", 57, false, false)}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
