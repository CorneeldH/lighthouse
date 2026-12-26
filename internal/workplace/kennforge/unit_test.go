package kennforge

import (
	"errors"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/workplace"
)

func TestParseUnitShow(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want workplace.UnitState
		err  bool
	}{
		{"active", "LoadState=loaded\nActiveState=active\nResult=success\nMemoryMax=8589934592\n",
			workplace.UnitState{Active: true, MemoryMax: 8 << 30}, false},
		{"oom", "LoadState=loaded\nActiveState=failed\nResult=oom-kill\nMemoryMax=8589934592\n",
			workplace.UnitState{Result: "oom-kill", MemoryMax: 8 << 30}, false},
		{"not found", "LoadState=not-found\nActiveState=inactive\nResult=success\nMemoryMax=infinity\n",
			workplace.UnitState{Result: "success"}, false},
		{"no active state", "LoadState=loaded\n", workplace.UnitState{}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseUnitShow(c.out)
			if c.err {
				if !errors.Is(err, workplace.ErrNotMeasurable) {
					t.Fatalf("err = %v, want ErrNotMeasurable", err)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, c.want)
			}
		})
	}
}
