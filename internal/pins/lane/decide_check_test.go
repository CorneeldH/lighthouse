package lane

import (
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

func checkItem(n int, state, key, from, to string) forge.Item {
	return forge.Item{Number: n, State: state, Body: CheckMarker(key, from, to)}
}

func TestDecideCheck(t *testing.T) {
	tests := []struct {
		name     string
		found    []forge.Item
		wantOp   ActionOp // 0 = no actions
		wantItem int
		wantFrom string
	}{
		{"empty creates", nil, Create, 0, ""},
		{"open same target does nothing", []forge.Item{checkItem(1, "open", "k", "1.0", "2.0")}, 0, 0, "1.0"},
		{"open other target updates", []forge.Item{checkItem(1, "open", "k", "1.0", "1.5")}, Update, 1, "1.0"},
		{"closed for this target mutes", []forge.Item{checkItem(1, "closed", "k", "1.0", "2.0")}, 0, 0, ""},
		{"closed for older target creates", []forge.Item{checkItem(1, "closed", "k", "1.0", "1.5")}, Create, 0, ""},
		{"other key creates", []forge.Item{checkItem(1, "open", "other", "1.0", "2.0")}, Create, 0, ""},
		{"no check marker creates", []forge.Item{{Number: 1, State: "open", Body: Marker("k", KindPR, "2.0")}}, Create, 0, ""},
		{"second open item ignored", []forge.Item{
			checkItem(1, "open", "k", "1.0", "2.0"), checkItem(2, "open", "k", "0.5", "1.5")}, 0, 0, "1.0"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			acts, from := DecideCheck("k", "2.0", tc.found)
			if from != tc.wantFrom {
				t.Errorf("from = %q, want %q", from, tc.wantFrom)
			}
			if tc.wantOp == 0 {
				if len(acts) != 0 {
					t.Fatalf("actions = %v, want none", acts)
				}
				return
			}
			if len(acts) != 1 || acts[0].Op != tc.wantOp || acts[0].Kind != KindCheck || acts[0].Target != "2.0" || acts[0].Item.Number != tc.wantItem {
				t.Fatalf("actions = %+v", acts)
			}
		})
	}
}

func TestParseMarkerRejectsCheck(t *testing.T) {
	if _, _, _, ok := ParseMarker(CheckMarker("k", "1", "2")); ok {
		t.Fatal("ParseMarker accepted a check marker")
	}
}
