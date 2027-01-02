package dispatch

import (
	"reflect"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// stayingParked is a Parked of the tick that stays on Controller.
const stayingParked = "🤖 Geparkeerd\nblocked_by: o/r#5\nstays: controller"

// setLastParked replaces the body of the (single) comment of item 7 with body.
func setLastParked(in *Input, body string) {
	cs := item7(in).Comments
	cs[len(cs)-1].Body = body
}

// A To do item whose last protocol comment is a new Parked (stays: controller) is not unparked;
// the same item with a legacy Parked is. Dropping the legacy check in unparkToDo turns the first
// case red; making it ignore the line turns the second red.
func TestToDoWithNewParkedIsNotUnparked(t *testing.T) {
	t.Parallel()
	in := unparkInput(t)
	setLastParked(&in, stayingParked)
	if got := kinds(Decide(in)); len(got) != 0 {
		t.Errorf("new Parked: Decide = %v, want nothing", got)
	}
}

func TestToDoWithLegacyParkedStillUnparks(t *testing.T) {
	t.Parallel()
	in := unparkInput(t)
	if got := kinds(Decide(in)); !reflect.DeepEqual(got, []Kind{KindUnpark}) {
		t.Errorf("legacy Parked: Decide = %v, want one unpark", got)
	}
}

func TestOnHoldWithNewParkedIsNotUnparked(t *testing.T) {
	t.Parallel()
	in := unparkInput(t)
	item7(&in).Status = statusOnHold
	setLastParked(&in, stayingParked)
	if got := kinds(Decide(in)); len(got) != 0 {
		t.Errorf("On hold, new Parked: Decide = %v, want nothing", got)
	}
}

func TestOwnLegacyParkedBy(t *testing.T) {
	t.Parallel()
	mk := func(author, body string) []parsed {
		h, _ := protocol.ParseHeader(body)
		return []parsed{{Header: h, Comment: Comment{Author: author, Body: body}}}
	}
	legacy := "🤖 Geparkeerd\nblocked_by: o/r#5"
	for _, tc := range []struct {
		name string
		hs   []parsed
		want bool
	}{
		{"legacy own", mk("bot", legacy), true},
		{"new own", mk("bot", stayingParked), false},
		{"legacy other author", mk("x", legacy), false},
		{"none", nil, false},
	} {
		if got := ownLegacyParkedBy(tc.hs, "bot"); got != tc.want {
			t.Errorf("%s: ownLegacyParkedBy = %v, want %v", tc.name, got, tc.want)
		}
	}
	if !ownParkedBy(mk("bot", stayingParked), "bot") {
		t.Errorf("ownParkedBy must still see a new Parked")
	}
}
