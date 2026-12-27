package lane

import "github.com/CorneeldH/lighthouse/internal/forge"

// KindCheck is the kind of an integration check issue. It has its own marker (CheckMarker), so
// ParseMarker does not accept it.
const KindCheck ItemKind = "check"

// DecideCheck is the third track: the integration check issue of one pin key. It is pure.
// An open item of key wins (the first one; the lane never closes a second): from is its
// from-version, and a different target gives an Update. Without an open item, a closed one for
// the same target means a human closed it: nothing. Otherwise one Create, with from empty for
// the caller to fill with the version of lighthouse.toml.
func DecideCheck(key, to string, found []forge.Item) (actions []Action, from string) {
	var closedForTarget bool
	for _, it := range found {
		k, f, t, ok := ParseCheckMarker(it.Body)
		if !ok || k != key {
			continue
		}
		if it.State == "open" {
			if t != to {
				return []Action{{Op: Update, Item: it, Kind: KindCheck, Target: to}}, f
			}
			return nil, f
		}
		if t == to {
			closedForTarget = true
		}
	}
	if closedForTarget {
		return nil, ""
	}
	return []Action{{Op: Create, Kind: KindCheck, Target: to}}, ""
}
