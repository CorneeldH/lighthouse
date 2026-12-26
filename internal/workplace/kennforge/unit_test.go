package kennforge

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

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

// The software profile reads its unit too (#1207): it runs `devcontainer exec` and lives as long as
// claude does. The state is marked Shared, so the tick only counts it with a forge that names no
// session; any other profile is not shared.
func TestUnitReadsSoftwareProfileAsShared(t *testing.T) {
	for profile, shared := range map[string]bool{"software": true, "devcontainer": false} {
		t.Run(profile, func(t *testing.T) {
			f, a := newFakeForge(t)
			f.path = "/work/issue-7-x"
			a.Profile, a.UnitPrefix = profile, "lh-"
			var asked []string
			a.Run = func(_ context.Context, _ time.Duration, name string, args ...string) (string, int, error) {
				asked = append(asked, name+" "+strings.Join(args, " "))
				return "LoadState=loaded\nActiveState=failed\nResult=exit-code\nMemoryMax=infinity\n", 0, nil
			}
			got, err := a.Unit(context.Background(), "ws1")
			if err != nil {
				t.Fatal(err)
			}
			want := workplace.UnitState{Result: "exit-code", Shared: shared}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
			if len(asked) != 1 || !strings.Contains(asked[0], "show lh-"+profile+"-issue-7-x") {
				t.Errorf("asked %q, want one systemctl show of the unit", asked)
			}
		})
	}
}
