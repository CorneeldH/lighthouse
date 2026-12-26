package issuestate

import (
	"reflect"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

func TestMayActivate(t *testing.T) {
	open := forge.Blocker{Repo: "o/r", Issue: 1, State: "OPEN", Status: "Todo"}
	open2 := forge.Blocker{Repo: "o/r", Issue: 2, State: "OPEN"}
	closed := forge.Blocker{Repo: "o/r", Issue: 3, State: "CLOSED", MergedPR: true}
	lapsed := forge.Blocker{Repo: "o/r", Issue: 4, State: "CLOSED"}
	openMerged := forge.Blocker{Repo: "o/r", Issue: 5, State: "OPEN", MergedPR: true}
	always := func(forge.Blocker) bool { return true }

	tests := []struct {
		name       string
		bs         []forge.Blocker
		soleActive SoleActive
		wantOK     bool
		want       []forge.Blocker
	}{
		{"no blockers", nil, nil, true, nil},
		{"one closed", []forge.Blocker{closed}, nil, true, nil},
		{"one open with merged PR", []forge.Blocker{openMerged}, nil, true, nil},
		{"lapsed closed without PR", []forge.Blocker{lapsed}, nil, true, nil},
		{"one active without predicate", []forge.Blocker{open}, nil, false, []forge.Blocker{open}},
		{"one active, predicate true", []forge.Blocker{open}, always, true, nil},
		{"one active, predicate false", []forge.Blocker{open}, func(forge.Blocker) bool { return false }, false, []forge.Blocker{open}},
		{"two active, predicate true for both", []forge.Blocker{open, open2}, always, false, []forge.Blocker{open, open2}},
		{"one active among inactive, predicate true", []forge.Blocker{closed, open, lapsed}, always, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ok, got := MayActivate(tt.bs, tt.soleActive)
			if ok != tt.wantOK {
				t.Errorf("ok = %v, want %v", ok, tt.wantOK)
			}
			if tt.wantOK {
				return
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("blockers = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestActiveBlockers(t *testing.T) {
	a := forge.Blocker{Repo: "o/r", Issue: 1, State: "OPEN"}
	b := forge.Blocker{Repo: "o/r", Issue: 2, State: "OPEN", MergedPR: true}
	c := forge.Blocker{Repo: "o/r", Issue: 3, State: "OPEN"}
	if got := ActiveBlockers([]forge.Blocker{a, b, c}); !reflect.DeepEqual(got, []forge.Blocker{a, c}) {
		t.Errorf("ActiveBlockers = %v, want a and c in input order", got)
	}
	if got := ActiveBlockers([]forge.Blocker{b}); got != nil {
		t.Errorf("ActiveBlockers = %v, want nil", got)
	}
}
