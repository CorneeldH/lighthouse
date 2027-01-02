package hostconfig

import (
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/testpath"
)

// model and effort of a profile load as written; without them a profile sets neither.
func TestLoadDispatchProfileModel(t *testing.T) {
	cases := []struct{ name, lines, model, effort, errHas string }{
		{"missing", "", "", "", ""},
		{"alias", "model = \"sonnet\"\neffort = \"medium\"\n", "sonnet", "medium", ""},
		{"full id", "model = \"claude-sonnet-5-6\"\n", "claude-sonnet-5-6", "", ""},
		{"context suffix", "model = \"opus[1m]\"\n", "opus[1m]", "", ""},
		{"max", "effort = \"max\"\n", "", "max", ""},
		{"flag as model", "model = \"--resume\"\n", "", "", `dispatch.profiles.software.model: "--resume"`},
		{"space in model", "model = \"sonnet 5\"\n", "", "", `dispatch.profiles.software.model: "sonnet 5"`},
		{"unknown effort", "effort = \"hoog\"\n", "", "", `dispatch.profiles.software.effort: "hoog"`},
		{"wrong case", "effort = \"Medium\"\n", "", "", `dispatch.profiles.software.effort: "Medium"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, err := LoadDispatch(writeHost(t, "[dispatch.profiles.software]\ntarget_key = \"k\"\n"+c.lines))
			if c.errHas != "" {
				if err == nil || !strings.Contains(err.Error(), c.errHas) {
					t.Fatalf("err = %v, want containing %q", err, c.errHas)
				}
				return
			}
			p := d.Profiles["software"]
			if err != nil || p.Model != c.model || p.Effort != c.effort {
				t.Errorf("model %q, effort %q, err %v; want %q, %q", p.Model, p.Effort, err, c.model, c.effort)
			}
		})
	}
}

// A run on a node does not get the keys, so a profile with a node refuses them.
func TestLoadDispatchProfileModelOnNodeRefused(t *testing.T) {
	for key, line := range map[string]string{"model": "model = \"sonnet\"\n", "effort": "effort = \"medium\"\n"} {
		p := writeHost(t, "[dispatch.profiles.mac]\nnode = \"m\"\n"+line+
			"[dispatch.nodes.m]\nnode_id = \"n\"\nslots = 1\nserve_url = \"https://m\"\nserve_token_file = "+lit(testpath.Abs("t"))+"\n")
		if _, err := LoadDispatch(p); err == nil || !strings.Contains(err.Error(), "dispatch.profiles.mac."+key) {
			t.Errorf("%s: err = %v, want it to refuse the key on a node", key, err)
		}
	}
}
