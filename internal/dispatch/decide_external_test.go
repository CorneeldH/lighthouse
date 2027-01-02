package dispatch

import (
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// externalInput is the handoff-start fixture (a Controller issue whose last Handoff starts a run)
// with the labels of the test repo and only blocked_external on the issue.
func externalInput(t *testing.T) Input {
	t.Helper()
	in := loadInput(t, "handoff-start")
	in.Repos[0].Labels = testLabels
	item7(&in).Labels = []string{testLabels.BlockedExternal}
	return in
}

// Classification: pure-logic. Fails when a rule of next acts on an issue a human holds with
// blocked_external: each case acts without the label, so the label is what holds it. The spec
// phase runs free under a blocker (SpecPhase), so an open blocker must not lift the hold either.
func TestBlockedExternalOnControllerIsHeld(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		change  func(in *Input)
		without []Kind
	}{
		{"spec handoff", func(*Input) {}, []Kind{KindStart}},
		{"executing handoff", func(in *Input) { setNext(in, "/lighthouse-start-issue 7") }, []Kind{KindStart}},
		{"new issue", func(in *Input) {
			item7(in).Comments = nil
			in.Repos[0].History = nil
		}, []Kind{KindStart}},
		{"spec handoff with an open blocker", func(in *Input) {
			item7(in).BlockedBy = []forge.Blocker{{Repo: "o/r", Issue: 5, State: "OPEN"}}
		}, []Kind{KindStart}},
		{"handoff that goes back", func(in *Input) { setNext(in, "/superpowers:brainstorming") }, []Kind{KindReturn}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := externalInput(t)
			tt.change(&in)
			if got := Decide(in); len(got) != 0 {
				t.Errorf("with blocked_external: Decide = %v, want no action", kinds(got))
			}
			item7(&in).Labels = nil
			if got := kinds(Decide(in)); !reflect.DeepEqual(got, tt.without) {
				t.Errorf("without the label: Decide = %v, want %v", got, tt.without)
			}
		})
	}
}

// Classification: pure-logic. Fails when the hold comes after idle: an issue without a next step
// would then be counted, and go back with reason_no_rule on the third evaluation.
func TestBlockedExternalIsNeverIdle(t *testing.T) {
	t.Parallel()
	in := externalInput(t)
	item7(&in).Comments[len(item7(&in).Comments)-1].Rocket = true
	in.Repos[0].IdleTicks = map[int]int{7: idleTickLimit - 1}
	if got := Decide(in); len(got) != 0 {
		t.Errorf("with blocked_external: Decide = %+v, want no action", got)
	}
	item7(&in).Labels = nil
	if got := Decide(in); len(got) != 1 || got[0].Reason != "reason_no_rule" {
		t.Errorf("without the label: Decide = %+v, want one return with reason_no_rule", got)
	}
}

// Classification: pure-logic. Fails when the label is compared by case: the forge keeps the
// spelling a label was made with, and waitsweep reads it case-insensitively too.
func TestBlockedExternalHoldsInAnotherCase(t *testing.T) {
	t.Parallel()
	in := externalInput(t)
	item7(&in).Labels = []string{"Blocked_External"}
	if got := Decide(in); len(got) != 0 {
		t.Errorf("Decide = %v, want no action", kinds(got))
	}
}

// Classification: pure-logic. Fails when a lost run goes back while the label stands: that return
// moves the issue to To do and replaces blocked_external. It comes once the label is off.
func TestBlockedExternalHoldsALostRun(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "orphan-started")
	in.Repos[0].Labels = testLabels
	item7(&in).Labels = []string{testLabels.BlockedExternal}
	if got := Decide(in); len(got) != 0 {
		t.Errorf("with blocked_external: Decide = %v, want no action", kinds(got))
	}
	item7(&in).Labels = nil
	if got := Decide(in); len(got) != 1 || got[0].Reason != "reason_state_lost" {
		t.Errorf("without the label: Decide = %+v, want one return with reason_state_lost", got)
	}
}

// Classification: pure-logic. Fails when the hold also stops a run under way: the green PR of a
// run that ends merges, and a red one gets its fix-pr start, with the label on.
func TestBlockedExternalLeavesARunUnderWay(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		fixture string
		want    []Kind
	}{
		{"settle-green-pr-done", []Kind{KindNoteDone, KindMerge}},
		{"settle-red-pr", []Kind{KindNoteDone, KindClose, KindStart}},
	} {
		t.Run(tt.fixture, func(t *testing.T) {
			in := loadInput(t, tt.fixture)
			in.Repos[0].Labels = testLabels
			item7(&in).Labels = []string{testLabels.BlockedExternal}
			if got := kinds(Decide(in)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Decide = %v, want %v", got, tt.want)
			}
		})
	}
}

// setNext replaces the next: line of the last Handoff of issue 7.
func setNext(in *Input, next string) {
	cs := item7(in).Comments
	lines := strings.Split(cs[len(cs)-1].Body, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "next: ") {
			lines[i] = "next: " + next
		}
	}
	cs[len(cs)-1].Body = strings.Join(lines, "\n")
}
