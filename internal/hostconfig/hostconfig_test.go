package hostconfig

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/testpath"
)

func TestPath(t *testing.T) {
	t.Run("env override", func(t *testing.T) {
		want := testpath.Abs("a", "b.toml")
		t.Setenv("LIGHTHOUSE_HOST_TOML", want)
		if got := Path(); got != want {
			t.Errorf("Path() = %q, want %s", got, want)
		}
	})
	t.Run("home default", func(t *testing.T) {
		t.Setenv("LIGHTHOUSE_HOST_TOML", "")
		home := testpath.Abs("h")
		testpath.SetHome(t, home)
		want := filepath.Join(home, ".config", "lighthouse", "host.toml")
		if got := Path(); got != want {
			t.Errorf("Path() = %q, want %s", got, want)
		}
	})
}

// lit quotes s as a TOML literal string, so a Windows path keeps its backslashes.
func lit(s string) string { return "'" + s + "'" }

// tokT is a TOML literal for an absolute token file path that only has to be absolute.
var tokT = lit(testpath.Abs("t"))

func writeHost(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "host.toml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadDispatchDefaults(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	want := Dispatch{
		Slots:             4,
		MaxSoftware:       2,
		MinMemAvailableGB: 8,
		ReservePerRunGB:   3,
		MaxMemPressurePct: 5.0,
		MaxCPUPressurePct: 25.0,
		Night:             "21:00-08:00",
		MaxRuntime:        8 * time.Hour,
		MaxWait:           time.Hour,
		FaultAlertAfter:   30 * time.Minute,
		AnswerPermissions: []string{"admin", "maintain"},
		Workplace:         "kenn-forge",
		Forge: DispatchForge{
			URL:       "http://127.0.0.1:8091",
			TokenFile: filepath.Join(home, ".kenn", "forge", "auth_token"),
		},
	}
	cases := map[string]string{
		"no path":         "",
		"missing file":    filepath.Join(t.TempDir(), "nope.toml"),
		"no dispatch tbl": writeHost(t, "[usage]\nhalt_pct_week = 90\n"),
	}
	for name, path := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := LoadDispatch(path)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestLoadDispatchRepos(t *testing.T) {
	srvB, srvA := testpath.Abs("srv", "b"), testpath.Abs("srv", "a")
	p := writeHost(t, "[dispatch]\nrepos = ["+lit(srvB)+", "+lit(srvA)+"]\nslots = 6\nmax_runtime = \"2h30m\"\n"+
		"[dispatch.forge]\nurl = \"http://x:1\"\n")
	got, err := LoadDispatch(p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Repos, []string{srvB, srvA}) {
		t.Errorf("Repos = %v", got.Repos)
	}
	if got.Slots != 6 || got.MaxSoftware != 2 {
		t.Errorf("Slots/MaxSoftware = %d/%d, want 6/2", got.Slots, got.MaxSoftware)
	}
	if got.MaxRuntime != 150*time.Minute || got.MaxWait != time.Hour {
		t.Errorf("MaxRuntime/MaxWait = %v/%v", got.MaxRuntime, got.MaxWait)
	}
	if got.Forge.URL != "http://x:1" || got.Forge.TokenFile == "" {
		t.Errorf("Forge = %+v, want url overridden and default token file kept", got.Forge)
	}
}

func TestLoadDispatchRelativeRepo(t *testing.T) {
	_, err := LoadDispatch(writeHost(t, "[dispatch]\nrepos = ["+lit(testpath.Abs("ok"))+", \"rel/repo\"]\n"))
	if err == nil {
		t.Fatal("want error")
	}
	for _, s := range []string{"dispatch.repos", "rel/repo"} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("error %q lacks %q", err, s)
		}
	}
}

func TestLoadDispatchInvalid(t *testing.T) {
	cases := []struct{ body, key string }{
		{"slots = 0", "dispatch.slots"},
		{"max_software = 0", "dispatch.max_software"},
		{"min_mem_available_gb = -1", "dispatch.min_mem_available_gb"},
		{"reserve_per_run_gb = -2", "dispatch.reserve_per_run_gb"},
		{"memory_max_gb = -1", "dispatch.memory_max_gb"},
		{"max_mem_pressure_pct = -1", "dispatch.max_mem_pressure_pct"},
		{"max_mem_pressure_pct = nan", "dispatch.max_mem_pressure_pct"},
		{"max_mem_pressure_pct = inf", "dispatch.max_mem_pressure_pct"},
		{"max_cpu_pressure_pct = -1", "dispatch.max_cpu_pressure_pct"},
		{"max_cpu_pressure_pct = nan", "dispatch.max_cpu_pressure_pct"},
		{`night = "21-08"`, "dispatch.night"},
		{`night = "25:00-08:00"`, "dispatch.night"},
		{`max_wait = "soon"`, "dispatch.max_wait"},
		{`max_runtime = "0s"`, "dispatch.max_runtime"},
		{`max_runtime = "-1h"`, "dispatch.max_runtime"},
		{`transcript_url = "ftp://x/{session}"`, "dispatch.transcript_url"},
		{`transcript_url = "http://x/sessions"`, "dispatch.transcript_url"},
		{`transcript_url = "http://x/{session} y"`, "dispatch.transcript_url"},
		{`transcript_url = "http://x/{session}\nreason: x"`, "dispatch.transcript_url"},
	}
	for _, c := range cases {
		t.Run(c.body, func(t *testing.T) {
			_, err := LoadDispatch(writeHost(t, "[dispatch]\n"+c.body+"\n"))
			if err == nil {
				t.Fatal("want error")
			}
			if !strings.Contains(err.Error(), c.key) {
				t.Errorf("error %q lacks key %q", err, c.key)
			}
		})
	}
}

func TestLoadDispatchMaxMemPressurePct(t *testing.T) {
	for body, want := range map[string]float64{
		"max_mem_pressure_pct = 12.5": 12.5,
		"max_mem_pressure_pct = 0":    0,
		"max_mem_pressure_pct = 7":    7,
	} {
		t.Run(body, func(t *testing.T) {
			got, err := LoadDispatch(writeHost(t, "[dispatch]\n"+body+"\n"))
			if err != nil {
				t.Fatal(err)
			}
			if got.MaxMemPressurePct != want {
				t.Errorf("MaxMemPressurePct = %v, want %v", got.MaxMemPressurePct, want)
			}
		})
	}
}

func TestFaultAlertAfterDefault(t *testing.T) {
	got, err := LoadDispatch(writeHost(t, "[dispatch]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got.FaultAlertAfter != 30*time.Minute {
		t.Errorf("FaultAlertAfter = %v, want 30m", got.FaultAlertAfter)
	}
}

func TestFaultAlertAfterOwnValue(t *testing.T) {
	got, err := LoadDispatch(writeHost(t, "[dispatch]\nfault_alert_after = \"10m\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got.FaultAlertAfter != 10*time.Minute {
		t.Errorf("FaultAlertAfter = %v, want 10m", got.FaultAlertAfter)
	}
}

func TestFaultAlertAfterInvalid(t *testing.T) {
	for _, v := range []string{"0s", "-5m", "soon"} {
		t.Run(v, func(t *testing.T) {
			_, err := LoadDispatch(writeHost(t, "[dispatch]\nfault_alert_after = \""+v+"\"\n"))
			if err == nil || !strings.Contains(err.Error(), "dispatch.fault_alert_after") {
				t.Errorf("error %v lacks dispatch.fault_alert_after", err)
			}
		})
	}
}

func TestLoadDispatchTranscriptURL(t *testing.T) {
	got, err := LoadDispatch(writeHost(t, "[dispatch]\ntranscript_url = \"http://100.76.126.126:8080/sessions/{session}\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got.TranscriptURL != "http://100.76.126.126:8080/sessions/{session}" {
		t.Errorf("TranscriptURL = %q", got.TranscriptURL)
	}
	if d, _ := LoadDispatch(writeHost(t, "[dispatch]\n")); d.TranscriptURL != "" {
		t.Errorf("default TranscriptURL = %q, want empty", d.TranscriptURL)
	}
	d, err := LoadDispatch(writeHost(t, "[dispatch]\ntranscript_url = \"\"\n"))
	if err != nil || d.TranscriptURL != "" {
		t.Errorf("empty transcript_url: %q, %v; want empty, nil", d.TranscriptURL, err)
	}
}

func TestLoadDispatchUnknownKey(t *testing.T) {
	cases := []struct{ body, key string }{
		{"[dispatch]\nrepo = [" + lit(testpath.Abs("a")) + "]\n", "dispatch.repo"},
		{"[dispatch]\nmax_runtme = \"1h\"\n", "dispatch.max_runtme"},
		{"[dispatch.forge]\nurll = \"x\"\n", "dispatch.forge.urll"},
		{"[dispatch.profiles.x]\ntarget = \"y\"\n", "dispatch.profiles.x.target"},
	}
	for _, c := range cases {
		t.Run(c.key, func(t *testing.T) {
			_, err := LoadDispatch(writeHost(t, c.body))
			if err == nil || !strings.Contains(err.Error(), c.key) {
				t.Errorf("err = %v, want it to name %s", err, c.key)
			}
		})
	}
}

func TestLoadDispatchIgnoresOtherTables(t *testing.T) {
	if _, err := LoadDispatch(writeHost(t, "[usage]\nanything = 1\n[dispatch]\nslots = 3\n")); err != nil {
		t.Errorf("err = %v, want nil", err)
	}
}

func TestLoadDispatchParseErrorNamesPath(t *testing.T) {
	p := writeHost(t, "[dispatch\nslots = \n")
	_, err := LoadDispatch(p)
	if err == nil || !strings.Contains(err.Error(), p) {
		t.Errorf("err = %v, want it to name %s", err, p)
	}
}

func TestLoadDispatchProfiles(t *testing.T) {
	p := writeHost(t, "[dispatch.profiles.software]\ntarget_key = \"paia-software\"\nmcp_config = \"/etc/mcp.json\"\n"+
		"[dispatch.profiles.infra]\ntarget_key = \"paia-infra\"\nscratch_tmpdir = true\n")
	got, err := LoadDispatch(p)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Profile{
		"software": {TargetKey: "paia-software", MCPConfig: "/etc/mcp.json"},
		"infra":    {TargetKey: "paia-infra", ScratchTmpdir: true},
	}
	if !reflect.DeepEqual(got.Profiles, want) {
		t.Errorf("Profiles = %+v, want %+v", got.Profiles, want)
	}
}

func TestLoadDispatchScratchTmpdirOnNodeRefused(t *testing.T) {
	p := writeHost(t, "[dispatch.profiles.mac]\nnode = \"m\"\nscratch_tmpdir = true\n"+
		"[dispatch.nodes.m]\nnode_id = \"n\"\nslots = 1\nserve_url = \"https://m\"\nserve_token_file = "+lit(testpath.Abs("t"))+"\n")
	if _, err := LoadDispatch(p); err == nil || !strings.Contains(err.Error(), "dispatch.profiles.mac.scratch_tmpdir") {
		t.Errorf("err = %v, want it to refuse scratch_tmpdir on a node", err)
	}
}

func TestLoadDispatchPermissionMode(t *testing.T) {
	cases := []struct{ name, mode, want, errHas string }{
		{"missing", "", "", ""},
		{"auto", "auto", "", ""},
		{"bypass", "bypassPermissions", "bypassPermissions", ""},
		{"wrong case", "bypasspermissions", "", `dispatch.profiles.software.permission_mode: "bypasspermissions" is neither "auto" nor "bypassPermissions"`},
		{"plan", "plan", "", `is neither "auto" nor "bypassPermissions"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := loadSoftwareMode(t, c.mode)
			if c.errHas != "" {
				if err == nil || !strings.Contains(err.Error(), c.errHas) {
					t.Fatalf("err = %v, want containing %q", err, c.errHas)
				}
				return
			}
			if err != nil || got != c.want {
				t.Errorf("PermissionMode = %q, err = %v, want %q", got, err, c.want)
			}
		})
	}
}

// loadSoftwareMode loads a host.toml with one profile that sets permission_mode to mode ("" omits it).
func loadSoftwareMode(t *testing.T, mode string) (string, error) {
	t.Helper()
	body := "[dispatch.profiles.software]\ntarget_key = \"k\"\n"
	if mode != "" {
		body += "permission_mode = \"" + mode + "\"\n"
	}
	d, err := LoadDispatch(writeHost(t, body))
	return d.Profiles["software"].PermissionMode, err
}

func TestLoadDispatchWorkplace(t *testing.T) {
	cases := []struct{ name, body, want, errHas string }{
		{"missing", "[dispatch]\nslots = 2\n", "kenn-forge", ""},
		{"existing forge table", "[dispatch.forge]\nurl = \"http://127.0.0.1:9\"\n", "kenn-forge", ""},
		{"kenn-forge", "[dispatch]\nworkplace = \"kenn-forge\"\n", "kenn-forge", ""},
		{"local", "[dispatch]\nworkplace = \"local\"\n", "local", ""},
		{"other", "[dispatch]\nworkplace = \"podman\"\n", "", "dispatch.workplace"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, err := LoadDispatch(writeHost(t, c.body))
			if c.errHas != "" {
				if err == nil || !strings.Contains(err.Error(), c.errHas) {
					t.Fatalf("err = %v, want containing %q", err, c.errHas)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if d.Workplace != c.want {
				t.Errorf("Workplace = %q, want %q", d.Workplace, c.want)
			}
			if c.name == "existing forge table" && d.Forge.URL != "http://127.0.0.1:9" {
				t.Errorf("Forge.URL = %q", d.Forge.URL)
			}
		})
	}
}

func TestLoadDispatchForgeWebURL(t *testing.T) {
	cases := []struct {
		name, body, wantURL, wantLink string
	}{
		{"default", "", "http://127.0.0.1:8091", "http://127.0.0.1:8091"},
		{"only url", "[dispatch.forge]\nurl = \"http://x:1\"\n", "http://x:1", "http://x:1"},
		{"web_url apart", "[dispatch.forge]\nweb_url = \"https://h.ts.net:8091\"\n",
			"http://127.0.0.1:8091", "https://h.ts.net:8091"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := LoadDispatch(writeHost(t, c.body))
			if err != nil {
				t.Fatal(err)
			}
			if got.Forge.URL != c.wantURL {
				t.Errorf("Forge.URL = %q, want %q", got.Forge.URL, c.wantURL)
			}
			if link := got.Forge.LinkURL(); link != c.wantLink {
				t.Errorf("Forge.LinkURL() = %q, want %q", link, c.wantLink)
			}
		})
	}
}

func TestLoadDispatchUnitPrefix(t *testing.T) {
	cases := map[string]string{
		"kenn-forge": "[dispatch.forge]\nunit_prefix = \"x-\"\n",
		"local":      "[dispatch]\nworkplace = \"local\"\n[dispatch.forge]\nunit_prefix = \"x-\"\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			d, err := LoadDispatch(writeHost(t, body))
			if err != nil {
				t.Fatal(err)
			}
			if d.Forge.UnitPrefix != "x-" {
				t.Errorf("Forge.UnitPrefix = %q, want %q", d.Forge.UnitPrefix, "x-")
			}
		})
	}
}

func TestDefaultDispatchHasNoUnitPrefix(t *testing.T) {
	if got := DefaultDispatch().Forge.UnitPrefix; got != "" {
		t.Errorf("DefaultDispatch().Forge.UnitPrefix = %q, want empty", got)
	}
}

func TestLoadDispatchNodes(t *testing.T) {
	tokA, tokB := testpath.Abs("tok", "a"), testpath.Abs("tok", "b")
	d, err := LoadDispatch(writeHost(t, `[dispatch.nodes.a]
node_id = "node-a"
slots = 1
serve_url = "https://a.test"
serve_token_file = `+lit(tokA)+`
[dispatch.nodes.b]
node_id = "node-b"
slots = 2
serve_url = "http://127.0.0.1:9"
serve_token_file = `+lit(tokB)+`
[dispatch.profiles.p]
node = "a"
[dispatch.profiles.software]
target_key = "x"
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Nodes["a"]; got != (Node{"node-a", 1, "https://a.test", tokA}) {
		t.Errorf("Nodes[a] = %+v", got)
	}
	if got := d.Nodes["b"]; got != (Node{"node-b", 2, "http://127.0.0.1:9", tokB}) {
		t.Errorf("Nodes[b] = %+v", got)
	}
	if got := d.NodeID("p"); got != "node-a" {
		t.Errorf("NodeID(p) = %q", got)
	}
	if got := d.NodeID("software"); got != "" {
		t.Errorf("NodeID(software) = %q, want empty", got)
	}
	if got := d.NodeID("unknown"); got != "" {
		t.Errorf("NodeID(unknown) = %q, want empty", got)
	}
	names := map[string]string{"": "self", "node-a": "a", "node-b": "b", "node-z": "node-z"}
	for id, want := range names {
		if got := d.NodeName(id); got != want {
			t.Errorf("NodeName(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestLoadDispatchWithoutNodes(t *testing.T) {
	d, err := LoadDispatch(writeHost(t, "[dispatch]\nslots = 2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Nodes != nil {
		t.Errorf("Nodes = %v, want nil", d.Nodes)
	}
}

func TestLoadDispatchNodeErrors(t *testing.T) {
	cases := []struct{ name, body, key string }{
		{"missing node_id", "[dispatch.nodes.a]\nslots = 1\nserve_url = \"https://x\"\nserve_token_file = " + tokT + "\n", "dispatch.nodes.a.node_id"},
		{"zero slots", "[dispatch.nodes.a]\nnode_id = \"node-a\"\nslots = 0\n", "dispatch.nodes.a.slots"},
		{"duplicate node_id", "[dispatch.nodes.a]\nnode_id = \"node-a\"\nslots = 1\nserve_url = \"https://x\"\nserve_token_file = " + tokT + "\n[dispatch.nodes.b]\nnode_id = \"node-a\"\nslots = 1\nserve_url = \"https://x\"\nserve_token_file = " + tokT + "\n", "node_id"},
		{"reserved name", "[dispatch.nodes.self]\nnode_id = \"node-a\"\nslots = 1\nserve_url = \"https://x\"\nserve_token_file = " + tokT + "\n", "dispatch.nodes.self"},
		{"node_id self", "[dispatch.nodes.a]\nnode_id = \"self\"\nslots = 1\nserve_url = \"https://x\"\nserve_token_file = " + tokT + "\n", "dispatch.nodes.a.node_id"},
		{"unknown key", "[dispatch.nodes.a]\nnode_id = \"node-a\"\nslots = 1\nserve_url = \"https://x\"\nserve_token_file = " + tokT + "\nhost = \"h\"\n", "dispatch.nodes.a.host"},
		{"unknown node of profile", "[dispatch.profiles.p]\nnode = \"x\"\n", "dispatch.profiles.p.node"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := LoadDispatch(writeHost(t, c.body))
			if err == nil {
				t.Fatal("want error")
			}
			if !strings.Contains(err.Error(), c.key) {
				t.Errorf("error %q lacks %q", err, c.key)
			}
		})
	}
}

const workflowPushFull = `
[dispatch.workflow_push]
token_file = "~/.config/lighthouse/workflow-push.token"
review     = "enforce"
timeout    = "10m"

[[dispatch.workflow_push.reviewers]]
topic   = "supply-chain"
command = ["codex", "exec", "--sandbox", "read-only", "--output-last-message", "{out}", "-"]
binds   = ["~/.codex/auth.json"]
env     = ["CODEX_HOME"]

[[dispatch.workflow_push.reviewers]]
topic   = "injection"
command = ["claude", "-p", "--tools", ""]
`

func TestLoadDispatchWorkflowPush(t *testing.T) {
	home := t.TempDir()
	testpath.SetHome(t, home)
	d, err := LoadDispatch(writeHost(t, workflowPushFull))
	if err != nil {
		t.Fatal(err)
	}
	want := &WorkflowPush{
		TokenFile: filepath.Join(home, ".config", "lighthouse", "workflow-push.token"),
		Review:    "enforce",
		Timeout:   10 * time.Minute,
		Reviewers: []Reviewer{
			{
				Topic:   "supply-chain",
				Command: []string{"codex", "exec", "--sandbox", "read-only", "--output-last-message", "{out}", "-"},
				Binds:   []string{filepath.Join(home, ".codex", "auth.json")},
				Env:     []string{"CODEX_HOME"},
			},
			{Topic: "injection", Command: []string{"claude", "-p", "--tools", ""}},
		},
	}
	if !reflect.DeepEqual(d.WorkflowPush, want) {
		t.Errorf("WorkflowPush = %+v, want %+v", d.WorkflowPush, want)
	}
}

func TestLoadDispatchWorkflowPushDefaults(t *testing.T) {
	d, err := LoadDispatch(writeHost(t, "[dispatch.workflow_push]\ntoken_file = \"/run/t\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if d.WorkflowPush == nil || d.WorkflowPush.Review != "shadow" || d.WorkflowPush.Timeout != 30*time.Minute {
		t.Errorf("WorkflowPush = %+v, want review shadow and timeout 30m", d.WorkflowPush)
	}
	if d.WorkflowPush.TokenFile != "/run/t" {
		t.Errorf("TokenFile = %q, want an absolute path unchanged", d.WorkflowPush.TokenFile)
	}
}

func TestLoadDispatchWorkflowPushAbsent(t *testing.T) {
	d, err := LoadDispatch(writeHost(t, "[dispatch]\nslots = 2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if d.WorkflowPush != nil {
		t.Errorf("WorkflowPush = %+v, want nil", d.WorkflowPush)
	}
}

func TestLoadDispatchWorkflowPushInvalid(t *testing.T) {
	const head = "[dispatch.workflow_push]\ntoken_file = \"/run/t\"\n"
	const rev = "\n[[dispatch.workflow_push.reviewers]]\n"
	tests := []struct {
		name, body, want string
	}{
		{"review", head + "review = \"x\"\n", "review"},
		{"topic", head + rev + "topic = \"x\"\ncommand = [\"a\"]\n", "topic"},
		{"empty command", head + rev + "topic = \"secrets\"\ncommand = []\n", "command"},
		{"missing command", head + rev + "topic = \"secrets\"\n", "command"},
		{"GH_TOKEN env", head + rev + "topic = \"secrets\"\ncommand = [\"a\"]\nenv = [\"GH_TOKEN\"]\n", "GH_TOKEN"},
		{"GITHUB_TOKEN env", head + rev + "topic = \"secrets\"\ncommand = [\"a\"]\nenv = [\"GITHUB_TOKEN\"]\n", "GITHUB_TOKEN"},
		{"bind under config", head + rev + "topic = \"secrets\"\ncommand = [\"a\"]\nbinds = [\"~/.config/lighthouse/host.toml\"]\n", "binds"},
		{"bind bare dir", head + rev + "topic = \"secrets\"\ncommand = [\"a\"]\nbinds = [\"~/.config/lighthouse\"]\n", "binds"},
		{"bind dir slash", head + rev + "topic = \"secrets\"\ncommand = [\"a\"]\nbinds = [\"~/.config/lighthouse/\"]\n", "binds"},
		{"bind dir dot", head + rev + "topic = \"secrets\"\ncommand = [\"a\"]\nbinds = [\"~/.config/lighthouse/.\"]\n", "binds"},
		{"bind dotdot", head + rev + "topic = \"secrets\"\ncommand = [\"a\"]\nbinds = [\"~/x/../.config/lighthouse\"]\n", "binds"},
		{"missing token_file", "[dispatch.workflow_push]\nreview = \"shadow\"\n", "token_file"},
		{"bad timeout", head + "timeout = \"soon\"\n", "timeout"},
		{"timeout under 10m", head + "timeout = \"9m59s\"\n", "timeout: \"9m59s\" is under the minimum of 10m"},
		{"unknown key", head + "bogus = 1\n", "bogus"},
		{"one reviewer", head + rev + "topic = \"secrets\"\ncommand = [\"a\"]\n", "one reviewer"},
		{"duplicate topic", head + rev + "topic = \"secrets\"\ncommand = [\"a\"]\n" + rev + "topic = \"secrets\"\ncommand = [\"b\"]\n", "has a reviewer already"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testpath.SetHome(t, t.TempDir())
			_, err := LoadDispatch(writeHost(t, tt.body))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func nodeBody(extra string) string {
	return "[dispatch.nodes.a]\nnode_id = \"node-a\"\nslots = 1\n" + extra
}

func TestNodeRequiresServeKeys(t *testing.T) {
	cases := []struct{ name, body, key string }{
		{"no serve_url", nodeBody("serve_token_file = " + tokT + "\n"), "dispatch.nodes.a.serve_url"},
		{"no serve_token_file", nodeBody("serve_url = \"https://x\"\n"), "dispatch.nodes.a.serve_token_file"},
		{"empty serve_url", nodeBody("serve_url = \"\"\nserve_token_file = " + tokT + "\n"), "dispatch.nodes.a.serve_url"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := LoadDispatch(writeHost(t, c.body))
			if err == nil {
				t.Fatal("want error")
			}
			if !strings.Contains(err.Error(), c.key) || !strings.Contains(err.Error(), "add") {
				t.Errorf("error %q lacks %q or the step add", err, c.key)
			}
		})
	}
}

func TestServeURLScheme(t *testing.T) {
	cases := []struct {
		url string
		ok  bool
	}{
		{"https://x", true},
		{"http://127.0.0.1:1", true},
		{"http://[::1]:1", true},
		{"http://localhost:1", true},
		{"http://example.test", false},
		{"ftp://127.0.0.1", false},
		{"https://", false},
		{"x", false},
	}
	for _, c := range cases {
		t.Run(c.url, func(t *testing.T) {
			_, err := LoadDispatch(writeHost(t, nodeBody("serve_url = \""+c.url+"\"\nserve_token_file = "+tokT+"\n")))
			if c.ok && err != nil {
				t.Fatalf("err = %v", err)
			}
			if !c.ok && (err == nil || !strings.Contains(err.Error(), "dispatch.nodes.a.serve_url")) {
				t.Fatalf("err = %v, want one naming serve_url", err)
			}
		})
	}
}

func TestLoadDispatchWorkflowPushNoHome(t *testing.T) {
	testpath.SetHome(t, "")
	body := "[dispatch.workflow_push]\ntoken_file = \"~/t\"\n"
	if _, err := LoadDispatch(writeHost(t, body)); err == nil || !strings.Contains(err.Error(), "home") {
		t.Errorf("err = %v, want a home directory error", err)
	}
}

func TestLoadDispatchWorkflowPushAbsoluteBindUnderConfig(t *testing.T) {
	home := t.TempDir()
	protected := filepath.Join(home, ".config", "lighthouse")
	for name, bind := range map[string]string{
		"exact":     protected,
		"slash":     protected + "/",
		"dot":       protected + "/.",
		"dotdot":    home + "/x/../.config/lighthouse",
		"file":      protected + "/host.toml",
		"dotdotsub": protected + "/a/../host.toml",
	} {
		t.Run(name, func(t *testing.T) {
			testpath.SetHome(t, home)
			body := "[dispatch.workflow_push]\ntoken_file = \"/run/t\"\n[[dispatch.workflow_push.reviewers]]\n" +
				"topic = \"secrets\"\ncommand = [\"a\"]\nbinds = [" + lit(bind) + "]\n"
			if _, err := LoadDispatch(writeHost(t, body)); err == nil || !strings.Contains(err.Error(), "binds") {
				t.Errorf("err = %v, want a binds error", err)
			}
		})
	}
}

func TestServeTokenFileMustBeAbsolute(t *testing.T) {
	_, err := LoadDispatch(writeHost(t, nodeBody("serve_url = \"https://x\"\nserve_token_file = \"rel/tok\"\n")))
	if err == nil || !strings.Contains(err.Error(), "dispatch.nodes.a.serve_token_file") {
		t.Fatalf("err = %v, want one naming serve_token_file", err)
	}
}

func TestIntentReviewerRead(t *testing.T) {
	home := t.TempDir()
	testpath.SetHome(t, home)
	body := "[dispatch.workflow_push]\ntoken_file = " + tokT + "\n[dispatch.workflow_push.intent]\n" +
		"command = [\"claude\", \"-p\"]\nbinds = [\"~/x\"]\nenv = [\"CODEX_HOME\"]\n"
	d, err := LoadDispatch(writeHost(t, body))
	if err != nil {
		t.Fatal(err)
	}
	want := &Reviewer{Command: []string{"claude", "-p"}, Binds: []string{filepath.Join(home, "x")}, Env: []string{"CODEX_HOME"}}
	if !reflect.DeepEqual(d.WorkflowPush.Intent, want) {
		t.Errorf("Intent = %+v, want %+v", d.WorkflowPush.Intent, want)
	}
	if len(d.WorkflowPush.Reviewers) != 0 {
		t.Errorf("Reviewers = %+v, want empty", d.WorkflowPush.Reviewers)
	}
}

func TestIntentReviewerAbsent(t *testing.T) {
	d, err := LoadDispatch(writeHost(t, "[dispatch.workflow_push]\ntoken_file = "+tokT+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if d.WorkflowPush.Intent != nil {
		t.Errorf("Intent = %+v, want nil", d.WorkflowPush.Intent)
	}
}

func TestIntentReviewerInvalid(t *testing.T) {
	head := "[dispatch.workflow_push]\ntoken_file = " + tokT + "\n[dispatch.workflow_push.intent]\n"
	tests := []struct{ name, body, want string }{
		{"no command", head + "binds = [\"~/x\"]\n", "intent.command"},
		{"GH_TOKEN", head + "command = [\"a\"]\nenv = [\"GH_TOKEN\"]\n", "GH_TOKEN"},
		{"bind under config", head + "command = [\"a\"]\nbinds = [\"~/.config/lighthouse/host.toml\"]\n", "intent.binds"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testpath.SetHome(t, t.TempDir())
			_, err := LoadDispatch(writeHost(t, tt.body))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want one containing %q", err, tt.want)
			}
		})
	}
}

func TestLoadTelemetry(t *testing.T) {
	cases := []struct {
		name, path, want string
	}{
		{"no path", "", ""},
		{"missing file", filepath.Join(t.TempDir(), "nope.toml"), ""},
		{"no table", writeHost(t, "[dispatch]\nslots = 2\n"), ""},
		{"table without key", writeHost(t, "[telemetry]\n"), ""},
		{"set", writeHost(t, "[telemetry]\nproposals_repo = \"o/r\"\n"), "o/r"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := LoadTelemetry(c.path)
			if err != nil || got.ProposalsRepo != c.want {
				t.Errorf("LoadTelemetry = %+v, %v; want %q", got, err, c.want)
			}
		})
	}
	for name, body := range map[string]string{
		"no slash":    "[telemetry]\nproposals_repo = \"nope\"\n",
		"three parts": "[telemetry]\nproposals_repo = \"a/b/c\"\n",
		"empty part":  "[telemetry]\nproposals_repo = \"a/\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := LoadTelemetry(writeHost(t, body))
			if err == nil || !strings.Contains(err.Error(), "proposals_repo") {
				t.Errorf("err = %v, want one naming proposals_repo", err)
			}
		})
	}
	t.Run("unknown key", func(t *testing.T) {
		_, err := LoadTelemetry(writeHost(t, "[telemetry]\nproposal_repo = \"o/r\"\n"))
		if err == nil || !strings.Contains(err.Error(), "proposal_repo") {
			t.Errorf("err = %v, want one naming the key", err)
		}
	})
}

func TestLoadTelemetryOtelDir(t *testing.T) {
	dir := t.TempDir()
	got, err := LoadTelemetry(writeHost(t, "[telemetry]\notel_dir = '"+dir+"'\n"))
	if err != nil || got.OtelDir != dir {
		t.Errorf("absolute: LoadTelemetry = %+v, %v; want OtelDir %q", got, err, dir)
	}
	got, err = LoadTelemetry(writeHost(t, "[telemetry]\nproposals_repo = \"o/r\"\n"))
	if err != nil || got.OtelDir != "" {
		t.Errorf("absent: LoadTelemetry = %+v, %v; want empty OtelDir", got, err)
	}
	_, err = LoadTelemetry(writeHost(t, "[telemetry]\notel_dir = \"rel/dir\"\n"))
	want := `telemetry.otel_dir: "rel/dir" is not an absolute path`
	if err == nil || err.Error() != want {
		t.Errorf("relative: err = %v, want %q", err, want)
	}
}

func TestLoadAgentsViewUrl(t *testing.T) {
	got, err := LoadAgentsView(writeHost(t, "[agentsview]\nurl = \"http://127.0.0.1:8080\"\n"))
	want := AgentsView{URL: "http://127.0.0.1:8080", Enabled: true, Decided: true}
	if err != nil || got != want {
		t.Errorf("LoadAgentsView = %+v, %v; want %+v", got, err, want)
	}
}

func TestLoadAgentsViewDisabled(t *testing.T) {
	got, err := LoadAgentsView(writeHost(t, "[agentsview]\nenabled = false\n"))
	if err != nil || got.Enabled || !got.Decided {
		t.Errorf("LoadAgentsView = %+v, %v; want Enabled=false Decided=true", got, err)
	}
}

func TestLoadAgentsViewAbsent(t *testing.T) {
	for name, path := range map[string]string{
		"no path":      "",
		"missing file": filepath.Join(t.TempDir(), "nope.toml"),
		"no table":     writeHost(t, "[dispatch]\nslots = 2\n"),
	} {
		got, err := LoadAgentsView(path)
		if err != nil || got != (AgentsView{}) {
			t.Errorf("%s: LoadAgentsView = %+v, %v; want zero value", name, got, err)
		}
	}
}

func TestLoadAgentsViewRejectsBadURL(t *testing.T) {
	for _, u := range []string{"ftp://x", "http://a b", "http://x/{session}"} {
		_, err := LoadAgentsView(writeHost(t, "[agentsview]\nurl = \""+u+"\"\n"))
		if err == nil || !strings.Contains(err.Error(), "agentsview.url") {
			t.Errorf("url %q: err = %v; want one naming agentsview.url", u, err)
		}
	}
}

func TestLoadAgentsViewEnabledWithoutURL(t *testing.T) {
	_, err := LoadAgentsView(writeHost(t, "[agentsview]\nenabled = true\n"))
	if err == nil || !strings.Contains(err.Error(), "agentsview.url") {
		t.Errorf("err = %v; want one naming agentsview.url", err)
	}
}

func TestLoadAgentsViewUnknownKey(t *testing.T) {
	_, err := LoadAgentsView(writeHost(t, "[agentsview]\nbogus = 1\n"))
	if err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Errorf("err = %v; want one naming bogus", err)
	}
}

func TestLoadAgentsViewUrlAndDisabled(t *testing.T) {
	got, err := LoadAgentsView(writeHost(t, "[agentsview]\nurl = \"http://h:1\"\nenabled = false\n"))
	want := AgentsView{URL: "http://h:1", Enabled: false, Decided: true, Off: true}
	if err != nil || got != want {
		t.Errorf("LoadAgentsView = %+v, %v; want %+v", got, err, want)
	}
}

func TestLoadAgentsViewEmptyTable(t *testing.T) {
	got, err := LoadAgentsView(writeHost(t, "[agentsview]\n"))
	if err != nil || got != (AgentsView{Decided: true}) {
		t.Errorf("LoadAgentsView = %+v, %v; want Decided only", got, err)
	}
}

func TestLoadDispatchIgnoresBadAgentsView(t *testing.T) {
	if _, err := LoadDispatch(writeHost(t, "[agentsview]\nurl = \"ftp://x\"\n")); err != nil {
		t.Errorf("LoadDispatch failed on a bad [agentsview]: %v", err)
	}
}

func TestLoadDispatchWorkflowPushTokenFiles(t *testing.T) {
	home := t.TempDir()
	testpath.SetHome(t, home)
	body := "[dispatch.workflow_push]\ntoken_file = \"/run/t\"\n[dispatch.workflow_push.token_files]\nCeferoNL = \"~/c.token\"\n"
	d, err := LoadDispatch(writeHost(t, body))
	if err != nil {
		t.Fatal(err)
	}
	wp := d.WorkflowPush
	want := filepath.Join(home, "c.token")
	if got := wp.TokenFiles["ceferonl"]; got != want {
		t.Errorf("TokenFiles[ceferonl] = %q, want %q", got, want)
	}
	for slug, file := range map[string]string{"ceferonl/srdp": want, "CEFERONL/x": want, "o/r": "/run/t", "": "/run/t"} {
		if got := wp.TokenFileFor(slug); got != file {
			t.Errorf("TokenFileFor(%q) = %q, want %q", slug, got, file)
		}
	}
	if got := wp.AllTokenFiles(); strings.Join(got, ",") != "/run/t,"+want {
		t.Errorf("AllTokenFiles = %q, want the default and the owner file", got)
	}
}

func TestLoadDispatchWorkflowPushTokenFilesInvalid(t *testing.T) {
	const head = "[dispatch.workflow_push]\ntoken_file = \"/run/t\"\n[dispatch.workflow_push.token_files]\n"
	tests := map[string]string{
		"empty path":      head + "o = \"\"\n",
		"empty owner":     head + "\"\" = \"/run/o\"\n",
		"slash in owner":  head + "\"o/r\" = \"/run/o\"\n",
		"duplicate owner": head + "O = \"/run/a\"\no = \"/run/b\"\n",
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			testpath.SetHome(t, t.TempDir())
			_, err := LoadDispatch(writeHost(t, body))
			if err == nil || !strings.Contains(err.Error(), "dispatch.workflow_push.token_files") {
				t.Errorf("err = %v, want it to name dispatch.workflow_push.token_files", err)
			}
		})
	}
}

func TestLoadDispatchQuestionJudgeAbsent(t *testing.T) {
	d, err := LoadDispatch(writeHost(t, "[dispatch]\nslots = 2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if d.QuestionJudge != nil {
		t.Errorf("QuestionJudge = %+v, want nil", d.QuestionJudge)
	}
}

func TestLoadDispatchQuestionJudgeValid(t *testing.T) {
	home := t.TempDir()
	testpath.SetHome(t, home)
	body := "[dispatch.question_judge]\nsettings = \"~/judge.json\"\nenv = [\"ANTHROPIC_API_KEY\"]\n"
	d, err := LoadDispatch(writeHost(t, body))
	if err != nil {
		t.Fatal(err)
	}
	want := &QuestionJudge{Settings: filepath.Join(home, "judge.json"), Env: []string{"ANTHROPIC_API_KEY"}}
	if !reflect.DeepEqual(d.QuestionJudge, want) {
		t.Errorf("QuestionJudge = %+v, want %+v", d.QuestionJudge, want)
	}
	d, err = LoadDispatch(writeHost(t, "[dispatch.question_judge]\n"))
	if err != nil || d.QuestionJudge == nil {
		t.Errorf("empty table = %+v, %v; want a non-nil judge", d.QuestionJudge, err)
	}
}

func TestLoadDispatchQuestionJudgeUnknownKey(t *testing.T) {
	_, err := LoadDispatch(writeHost(t, "[dispatch.question_judge]\nmodel = \"x\"\n"))
	if err == nil || !strings.Contains(err.Error(), "question_judge") {
		t.Errorf("err = %v, want an unknown key error naming question_judge", err)
	}
}

func TestLoadDispatchMaxCPUPressurePct(t *testing.T) {
	for body, want := range map[string]float64{
		"max_cpu_pressure_pct = 40":   40,
		"max_cpu_pressure_pct = 0":    0,
		"max_cpu_pressure_pct = 12.5": 12.5,
	} {
		t.Run(body, func(t *testing.T) {
			got, err := LoadDispatch(writeHost(t, "[dispatch]\n"+body+"\n"))
			if err != nil {
				t.Fatal(err)
			}
			if got.MaxCPUPressurePct != want {
				t.Errorf("MaxCPUPressurePct = %v, want %v", got.MaxCPUPressurePct, want)
			}
		})
	}
}

// Red when JudgeOf stops preferring the table of the point, falls back to the shared judge no
// more, or returns a non-nil judge without any table.
func TestJudgeOf(t *testing.T) {
	d, err := LoadDispatch(writeHost(t, "[dispatch.question_judge]\nenv = [\"SHARED\"]\n[dispatch.judges.adopt]\nenv = [\"OWN\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if j := d.JudgeOf("adopt"); j == nil || !reflect.DeepEqual(j.Env, []string{"OWN"}) {
		t.Errorf("JudgeOf(adopt) = %+v, want the own table", j)
	}
	if j := d.JudgeOf("resume"); j == nil || !reflect.DeepEqual(j.Env, []string{"SHARED"}) {
		t.Errorf("JudgeOf(resume) = %+v, want the shared judge", j)
	}
}

// Red when JudgeOf invents a judge without a table, or lets a table of one point serve another.
func TestJudgeOfWithoutSharedTable(t *testing.T) {
	d, err := LoadDispatch(writeHost(t, "[dispatch]\nslots = 2\n"))
	if err != nil || d.JudgeOf("adopt") != nil {
		t.Errorf("no tables: %+v, %v; want nil", d.JudgeOf("adopt"), err)
	}
	d, err = LoadDispatch(writeHost(t, "[dispatch.judges.adopt]\nsettings = \"/x/judge.json\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if j := d.JudgeOf("adopt"); j == nil || j.Settings != "/x/judge.json" {
		t.Errorf("JudgeOf(adopt) = %+v, want the own table", j)
	}
	if j := d.JudgeOf("question"); j != nil {
		t.Errorf("JudgeOf(question) = %+v, want nil", j)
	}
}

// Red when a judge table of a point that is not a judge point loads silently.
func TestLoadDispatchJudgesUnknownPoint(t *testing.T) {
	for _, point := range []string{"workflow-push", "nope"} {
		_, err := LoadDispatch(writeHost(t, "[dispatch.judges."+point+"]\n"))
		if err == nil || !strings.Contains(err.Error(), point) {
			t.Errorf("%s: err = %v, want it to name the point", point, err)
		}
	}
}

// Red when an unknown subkey of [dispatch.judges.<point>] loads silently, as one of
// [dispatch.question_judge] does not.
func TestLoadDispatchJudgesUnknownSubkey(t *testing.T) {
	for _, table := range []string{"dispatch.judges.adopt", "dispatch.question_judge"} {
		_, err := LoadDispatch(writeHost(t, "["+table+"]\nsetings = \"/x/judge.json\"\n"))
		if err == nil || !strings.Contains(err.Error(), "setings") {
			t.Errorf("%s: err = %v, want it to name the unknown key", table, err)
		}
	}
}

func TestLoadOtelCollectorAbsent(t *testing.T) {
	for name, path := range map[string]string{
		"empty path":   "",
		"absent file":  filepath.Join(t.TempDir(), "nope.toml"),
		"absent table": writeHost(t, "[dispatch]\nslots = 2\n"),
	} {
		got, err := LoadOtelCollector(path)
		if err != nil || !reflect.DeepEqual(got, OtelCollector{}) {
			t.Errorf("%s: LoadOtelCollector = %+v, %v; want zero value", name, got, err)
		}
	}
}

func TestLoadOtelCollectorOff(t *testing.T) {
	got, err := LoadOtelCollector(writeHost(t, "[otel_collector]\nenabled = false\n"))
	if err != nil || got.Enabled || !got.Decided || !got.Off {
		t.Errorf("LoadOtelCollector = %+v, %v; want Decided Off, not Enabled", got, err)
	}
}

func TestLoadOtelCollectorFull(t *testing.T) {
	body := "[otel_collector]\nenabled = true\nmax_size_mb = 10\nmax_age_days = 3\n" +
		"forward = \"https://otel.example.invalid:4318\"\nforward_protocol = \"grpc\"\n" +
		"headers = [\"Authorization\", \"x-api-key\"]\n"
	got, err := LoadOtelCollector(writeHost(t, body))
	want := OtelCollector{
		Enabled: true, Decided: true, MaxSizeMB: 10, MaxAgeDays: 3,
		Forward: "https://otel.example.invalid:4318", Protocol: "grpc",
		Headers: []string{"Authorization", "x-api-key"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("LoadOtelCollector = %+v, %v; want %+v", got, err, want)
	}
}

func TestLoadOtelCollectorEmptyTable(t *testing.T) {
	got, err := LoadOtelCollector(writeHost(t, "[otel_collector]\n"))
	if err != nil || !got.Decided || !got.Enabled || got.Off {
		t.Errorf("LoadOtelCollector = %+v, %v; want Decided Enabled, not Off", got, err)
	}
}

func TestLoadOtelCollectorRejects(t *testing.T) {
	for body, key := range map[string]string{
		"forward = \"ftp://x\"":             "otel_collector.forward",
		"forward = \"http://a b\"":          "otel_collector.forward",
		"forward_protocol = \"udp\"":        "otel_collector.forward_protocol",
		"bogus = 1":                         "bogus",
		"headers = [\"Authorization=abc\"]": "headers must be header names",
		"headers = [\"Bearer abc\"]":        "headers must be header names",
		"max_size_mb = -1":                  "otel_collector.max_size_mb",
		"max_age_days = -1":                 "otel_collector.max_age_days",
	} {
		_, err := LoadOtelCollector(writeHost(t, "[otel_collector]\n"+body+"\n"))
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s: err = %v; want one containing %q", body, err, key)
		}
	}
}

func TestLoadDispatchIgnoresBadOtelCollector(t *testing.T) {
	if _, err := LoadDispatch(writeHost(t, "[otel_collector]\nbogus = 1\n")); err != nil {
		t.Errorf("LoadDispatch: %v; a bad [otel_collector] must not stop a tick", err)
	}
}

// Classification: fails when a forward with credentials or a query is accepted, or when the
// error echoes the value (it may hold a token).
func TestLoadOtelCollectorForwardWithSecretIsRejectedWithoutEcho(t *testing.T) {
	for _, v := range []string{"https://u:tok-not-real@o.example.invalid", "https://o.example.invalid/?token=tok-not-real", "tok-not-real"} {
		_, err := LoadOtelCollector(writeHost(t, "[otel_collector]\nforward = \""+v+"\"\n"))
		if err == nil {
			t.Errorf("forward %q accepted", v)
			continue
		}
		if strings.Contains(err.Error(), "tok-not-real") {
			t.Errorf("error echoes the value: %v", err)
		}
	}
}

func TestLoadOtelCollector_claudeEnv(t *testing.T) {
	for name, tc := range map[string]struct {
		body   string
		claude Tristate
		codex  Tristate
	}{
		"true":   {"[otel_collector]\nclaude_env = true\ncodex_env = false\n", On, Off},
		"false":  {"[otel_collector]\nclaude_env = false\ncodex_env = true\n", Off, On},
		"absent": {"[otel_collector]\n", Unset, Unset},
	} {
		got, err := LoadOtelCollector(writeHost(t, tc.body))
		if err != nil || got.ClaudeEnv != tc.claude || got.CodexEnv != tc.codex {
			t.Errorf("%s: ClaudeEnv, CodexEnv = %v, %v (err %v); want %v, %v",
				name, got.ClaudeEnv, got.CodexEnv, err, tc.claude, tc.codex)
		}
	}
}

func TestLoadOtelCollector_codexEnvWrongType(t *testing.T) {
	_, err := LoadOtelCollector(writeHost(t, "[otel_collector]\ncodex_env = \"yes\"\n"))
	if err == nil {
		t.Fatal("LoadOtelCollector accepted a string codex_env")
	}
}
