package hostconfig

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/testpath"
)

// orderFragment is one host.toml piece with exactly one error. top holds keys of [dispatch],
// tables holds whole tables that follow them; key is what the error message starts with.
type orderFragment struct {
	name, top, tables, key string
}

// loadOrder lists the fragments in the order LoadDispatch checks them: when two of them are in
// one host.toml, the error of the earlier one is the one reported.
func loadOrder() []orderFragment {
	const wp = "[dispatch.workflow_push]\nreview = \"shadow\"\n"
	return []orderFragment{
		{"unknown key", "bogus = 1\n", "", "dispatch.bogus"},
		{"repos", "repos = [\"rel\"]\n", "", "dispatch.repos"},
		{"workplace", "workplace = \"x\"\n", "", "dispatch.workplace"},
		{"slots", "slots = 0\n", "", "dispatch.slots"},
		{"max_software", "max_software = 0\n", "", "dispatch.max_software"},
		{"min_mem_available_gb", "min_mem_available_gb = -1\n", "", "dispatch.min_mem_available_gb"},
		{"reserve_per_run_gb", "reserve_per_run_gb = -1\n", "", "dispatch.reserve_per_run_gb"},
		{"max_mem_pressure_pct", "max_mem_pressure_pct = -1\n", "", "dispatch.max_mem_pressure_pct"},
		{"max_cpu_pressure_pct", "max_cpu_pressure_pct = -1\n", "", "dispatch.max_cpu_pressure_pct"},
		{"night", "night = \"x\"\n", "", "dispatch.night"},
		{"max_runtime", "max_runtime = \"0s\"\n", "", "dispatch.max_runtime"},
		{"max_wait", "max_wait = \"0s\"\n", "", "dispatch.max_wait"},
		{"fault_alert_after", "fault_alert_after = \"0s\"\n", "", "dispatch.fault_alert_after"},
		{"transcript_url", "transcript_url = \"ftp://x\"\n", "", "dispatch.transcript_url"},
		{"node", "", "[dispatch.nodes.a]\nslots = 1\n", "dispatch.nodes.a.node_id"},
		{"profile", "", "[dispatch.profiles.p]\nnode = \"x\"\n", "dispatch.profiles.p.node"},
		{"workflow_push", "", wp, "dispatch.workflow_push.token_file"},
	}
}

func orderBody(fs ...orderFragment) string {
	var top, tables strings.Builder
	for _, f := range fs {
		top.WriteString(f.top)
		tables.WriteString(f.tables)
	}
	return "[dispatch]\n" + top.String() + tables.String()
}

// TestLoadDispatchReportsFirstError pins which error wins when a host.toml has two: every
// pair of sections, written in reverse order in the file.
func TestLoadDispatchReportsFirstError(t *testing.T) {
	order := loadOrder()
	for i := range order {
		for j := i + 1; j < len(order); j++ {
			first, second := order[i], order[j]
			t.Run(first.name+" before "+second.name, func(t *testing.T) {
				testpath.SetHome(t, t.TempDir())
				_, err := LoadDispatch(writeHost(t, orderBody(second, first)))
				if err == nil || !strings.HasPrefix(err.Error(), first.key+":") {
					t.Errorf("err = %v, want it to start with %q", err, first.key+":")
				}
			})
		}
	}
}

// TestLoadDispatchNodeErrorOrder pins the order of the checks inside one node, and the order
// of the nodes themselves (by name, whatever the order in the file).
func TestLoadDispatchNodeErrorOrder(t *testing.T) {
	good := "serve_url = \"https://x\"\nserve_token_file = " + tokT + "\n"
	cases := []struct{ name, body, key string }{
		{"name before node_id", "[dispatch.nodes.self]\nslots = 0\n", "dispatch.nodes.self:"},
		{"missing node_id before slots", "[dispatch.nodes.a]\nslots = 0\n", "dispatch.nodes.a.node_id:"},
		{"empty node_id", "[dispatch.nodes.a]\nnode_id = \"\"\nslots = 1\n" + good, "dispatch.nodes.a.node_id:"},
		{"reserved node_id before slots", "[dispatch.nodes.a]\nnode_id = \"self\"\nslots = 0\n", "dispatch.nodes.a.node_id:"},
		{"duplicate before slots", "[dispatch.nodes.a]\nnode_id = \"n\"\nslots = 1\n" + good +
			"[dispatch.nodes.b]\nnode_id = \"n\"\n", "dispatch.nodes.b.node_id:"},
		{"missing slots before serve_url", "[dispatch.nodes.a]\nnode_id = \"n\"\n", "dispatch.nodes.a.slots:"},
		{"zero slots before serve_url", "[dispatch.nodes.a]\nnode_id = \"n\"\nslots = 0\n", "dispatch.nodes.a.slots:"},
		{"missing serve_url before token", "[dispatch.nodes.a]\nnode_id = \"n\"\nslots = 1\n", "dispatch.nodes.a.serve_url:"},
		{"bad serve_url before token", "[dispatch.nodes.a]\nnode_id = \"n\"\nslots = 1\nserve_url = \"ftp://x\"\n", "dispatch.nodes.a.serve_url:"},
		{"missing token before relative token", "[dispatch.nodes.a]\nnode_id = \"n\"\nslots = 1\nserve_url = \"https://x\"\n", "dispatch.nodes.a.serve_token_file:"},
		{"relative token", "[dispatch.nodes.a]\nnode_id = \"n\"\nslots = 1\nserve_url = \"https://x\"\nserve_token_file = \"rel\"\n", "dispatch.nodes.a.serve_token_file:"},
		{"nodes by name", manyTables("nodes", "slots = 1\n"), "dispatch.nodes.a.node_id:"},
		{"profiles by name", manyTables("profiles", "node = \"x\"\n"), "dispatch.profiles.a.node:"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := LoadDispatch(writeHost(t, c.body))
			if err == nil || !strings.HasPrefix(err.Error(), c.key) {
				t.Errorf("err = %v, want it to start with %q", err, c.key)
			}
		})
	}
}

// manyTables writes the tables dispatch.<kind>.h down to a, each with body: enough of them that
// a map order that happened to start at a is unlikely.
func manyTables(kind, body string) string {
	var b strings.Builder
	for _, name := range strings.Split("hgfedcba", "") {
		b.WriteString("[dispatch." + kind + "." + name + "]\n" + body)
	}
	return b.String()
}

// TestLoadDispatchErrorGivesDefaults pins that every error comes with the defaults, not with
// the part of the file that was read before the error.
func TestLoadDispatchErrorGivesDefaults(t *testing.T) {
	for _, f := range loadOrder() {
		t.Run(f.name, func(t *testing.T) {
			testpath.SetHome(t, t.TempDir())
			body := orderBody(orderFragment{top: "answer_permissions = [\"x\"]\nrepos = [" + lit(testpath.Abs("r")) + "]\n"}, f)
			if f.name == "repos" {
				body = orderBody(f)
			}
			got, err := LoadDispatch(writeHost(t, body))
			if err == nil {
				t.Fatal("want error")
			}
			if want := DefaultDispatch(); !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want the defaults %+v", got, want)
			}
		})
	}
}

// TestLoadDispatchEverySection pins that every key of [dispatch] reaches its field.
func TestLoadDispatchEverySection(t *testing.T) {
	testpath.SetHome(t, t.TempDir())
	repo, tok, serveTok := testpath.Abs("r"), testpath.Abs("forge-token"), testpath.Abs("serve-token")
	d, err := LoadDispatch(writeHost(t, "[dispatch]\nrepos = ["+lit(repo)+"]\nworkplace = \"local\"\nslots = 7\nmax_software = 5\n"+
		"min_mem_available_gb = 0\nreserve_per_run_gb = 9\nmax_mem_pressure_pct = 0\nmax_cpu_pressure_pct = 0\nnight = \"22:00-06:00\"\nmax_runtime = \"3h\"\nmax_wait = \"5m\"\nfault_alert_after = \"10m\"\n"+
		"answer_permissions = [\"admin\"]\ntranscript_url = \"https://t/{session}\"\n"+
		"[dispatch.forge]\nurl = \"http://f:1\"\nweb_url = \"http://w:2\"\ntoken_file = "+lit(tok)+"\nunit_prefix = \"u-\"\n"+
		"[dispatch.profiles.p]\ntarget_key = \"k\"\nmcp_config = \"m\"\nnode = \"a\"\n"+
		"[dispatch.nodes.a]\nnode_id = \"na\"\nslots = 2\nserve_url = \"https://a\"\nserve_token_file = "+lit(serveTok)+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Dispatch{
		Repos: []string{repo}, Slots: 7, MaxSoftware: 5, MinMemAvailableGB: 0, ReservePerRunGB: 9,
		Night: "22:00-06:00", MaxRuntime: 3 * time.Hour, MaxWait: 5 * time.Minute, FaultAlertAfter: 10 * time.Minute,
		AnswerPermissions: []string{"admin"}, TranscriptURL: "https://t/{session}", Workplace: WorkplaceLocal,
		Forge:    DispatchForge{URL: "http://f:1", WebURL: "http://w:2", TokenFile: tok, UnitPrefix: "u-"},
		Profiles: map[string]Profile{"p": {TargetKey: "k", MCPConfig: "m", Node: "a"}},
		Nodes:    map[string]Node{"a": {NodeID: "na", Slots: 2, ServeURL: "https://a", ServeTokenFile: serveTok}},
	}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("got %+v, want %+v", d, want)
	}
}
