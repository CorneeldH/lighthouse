package lane

import (
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// Outcome is what one measurement of a pin asks of the lane.
type Outcome struct {
	// Kind is pr, conflict or behind; empty when the pin is current or not measurable.
	Kind ItemKind
	// Target is the target version (or upstream commit); for an error, the reason text.
	Target string
	// Measurable is false when the measurement ended in error.
	Measurable bool
}

// ActionOp is what the lane does to one item.
type ActionOp int

// The operations Decide returns.
const (
	Create ActionOp = iota + 1
	Update
	CloseByLane
)

// Action is one step for the lane. Item is the existing item for Update and CloseByLane;
// Kind and Target describe the item to create or the new body for an Update.
type Action struct {
	Op     ActionOp
	Item   forge.Item
	Kind   ItemKind
	Target string
	// Keep is, for a CloseByLane, the open item that replaces Item and that the closing comment
	// names. Zero for the other operations.
	Keep forge.Item
	// AfterCreate is set on a CloseByLane whose replacement is the item the Create before it
	// makes: the Applier names that item, and closes nothing when the Create failed.
	AfterCreate bool
}

// Decide applies the two tracks of "Geen dubbel werk" (behind track: pr, conflict, behind;
// error track: error) to the items found for key. It is pure: no I/O.
func Decide(key string, out Outcome, found []forge.Item) []Action {
	var openError *forge.Item
	var openBehind []*forge.Item     // open behind-track items, in found order
	humanClosed := map[string]bool{} // target -> a human closed a behind-track item for it
	// Issues and merge requests number independently on GitLab: key by (IsPR, Number).
	type itemID struct {
		pr bool
		n  int
	}
	idOf := func(it forge.Item) itemID { return itemID{it.IsPR, it.Number} }
	kinds := map[itemID]ItemKind{}
	targets := map[itemID]string{}
	for i := range found {
		it := found[i]
		k, kind, target, ok := ParseMarker(it.Body)
		if !ok || k != key {
			continue
		}
		kinds[idOf(it)], targets[idOf(it)] = kind, target
		switch {
		case it.State == "open" && kind == KindError:
			if openError == nil {
				openError = &found[i]
			}
		case it.State == "open":
			openBehind = append(openBehind, &found[i])
		case kind != KindError && !strings.Contains(it.Body, LaneClosedMarker):
			humanClosed[target] = true
		}
	}

	var actions []Action
	if !out.Measurable {
		if openError != nil {
			return append(actions, Action{Op: Update, Item: *openError, Kind: KindError, Target: out.Target})
		}
		return append(actions, Action{Op: Create, Kind: KindError, Target: out.Target})
	}
	if openError != nil {
		actions = append(actions, Action{Op: CloseByLane, Item: *openError})
	}
	if out.Kind == "" { // current: an open item stays for the human to close
		return actions
	}
	var keep *forge.Item // the open item of the outcome's kind wins over any other
	for _, it := range openBehind {
		if kinds[idOf(*it)] == out.Kind {
			keep = it
			break
		}
	}
	switch {
	case keep != nil:
		if targets[idOf(*keep)] != out.Target {
			actions = append(actions, Action{Op: Update, Item: *keep, Kind: out.Kind, Target: out.Target})
		}
		// A run in which the new item existed but closing the old one failed repairs itself here.
		for _, it := range openBehind {
			if it != keep {
				actions = append(actions, Action{Op: CloseByLane, Item: *it, Keep: *keep})
			}
		}
	case len(openBehind) > 0:
		actions = append(actions, Action{Op: Create, Kind: out.Kind, Target: out.Target})
		for _, it := range openBehind {
			actions = append(actions, Action{Op: CloseByLane, Item: *it, AfterCreate: true})
		}
	case humanClosed[out.Target]:
	default:
		actions = append(actions, Action{Op: Create, Kind: out.Kind, Target: out.Target})
	}
	return actions
}
