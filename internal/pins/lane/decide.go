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

// found items of one key, indexed for Decide.
type index struct {
	openError   *forge.Item
	openBehind  []*forge.Item   // open behind-track items, in found order
	humanClosed map[string]bool // target -> a human closed a behind-track item for it
	kinds       map[itemID]ItemKind
	targets     map[itemID]string
}

// Issues and merge requests number independently on GitLab: key by (IsPR, Number).
type itemID struct {
	pr bool
	n  int
}

func idOf(it forge.Item) itemID { return itemID{it.IsPR, it.Number} }

func indexItems(key string, found []forge.Item) index {
	ix := index{humanClosed: map[string]bool{}, kinds: map[itemID]ItemKind{}, targets: map[itemID]string{}}
	for i := range found {
		it := found[i]
		k, kind, target, ok := ParseMarker(it.Body)
		if !ok || k != key {
			continue
		}
		ix.kinds[idOf(it)], ix.targets[idOf(it)] = kind, target
		switch {
		case it.State == "open" && kind == KindError:
			if ix.openError == nil {
				ix.openError = &found[i]
			}
		case it.State == "open":
			ix.openBehind = append(ix.openBehind, &found[i])
		case kind != KindError && !strings.Contains(it.Body, LaneClosedMarker):
			ix.humanClosed[target] = true
		}
	}
	return ix
}

// Decide applies the two tracks of "Geen dubbel werk" (behind track: pr, conflict, behind;
// error track: error) to the items found for key. It is pure: no I/O.
func Decide(key string, out Outcome, found []forge.Item) []Action {
	ix := indexItems(key, found)
	if !out.Measurable {
		if ix.openError != nil {
			return []Action{{Op: Update, Item: *ix.openError, Kind: KindError, Target: out.Target}}
		}
		return []Action{{Op: Create, Kind: KindError, Target: out.Target}}
	}
	var actions []Action
	if ix.openError != nil {
		actions = append(actions, Action{Op: CloseByLane, Item: *ix.openError})
	}
	if out.Kind == "" { // current: an open item stays for the human to close
		return actions
	}
	return append(actions, ix.behindActions(out)...)
}

func (ix index) behindActions(out Outcome) []Action {
	var keep *forge.Item // the open item of the outcome's kind wins over any other
	for _, it := range ix.openBehind {
		if ix.kinds[idOf(*it)] == out.Kind {
			keep = it
			break
		}
	}
	var actions []Action
	switch {
	case keep != nil:
		if ix.targets[idOf(*keep)] != out.Target {
			actions = append(actions, Action{Op: Update, Item: *keep, Kind: out.Kind, Target: out.Target})
		}
		// A run in which the new item existed but closing the old one failed repairs itself here.
		for _, it := range ix.openBehind {
			if it != keep {
				actions = append(actions, Action{Op: CloseByLane, Item: *it, Keep: *keep})
			}
		}
	case len(ix.openBehind) > 0:
		actions = append(actions, Action{Op: Create, Kind: out.Kind, Target: out.Target})
		for _, it := range ix.openBehind {
			actions = append(actions, Action{Op: CloseByLane, Item: *it, AfterCreate: true})
		}
	case ix.humanClosed[out.Target]:
	default:
		actions = append(actions, Action{Op: Create, Kind: out.Kind, Target: out.Target})
	}
	return actions
}
