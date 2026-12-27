package settingspr

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/usage"
)

// forbiddenHostKeys are the keys the Global Constraints of #873 never allow in the UI.
var forbiddenHostKeys = []string{
	"dispatch.workflow_push.intent.command",
	"dispatch.forge.token_file",
	"dispatch.workflow_push.token_file",
	"hub.token_file",
	"node.token_file",
	"dispatch.nodes.a.serve_token_file",
	"hub.url",
	"dispatch.forge.url",
	"dispatch.nodes.a.serve_url",
	"dispatch.profiles.p.mcp_config",
	"dispatch.answer_permissions",
	"dispatch.nodes.a.auth_token_file", // any *token_file is a token path
}

func rowsByKey(rows []Row) map[string]Row {
	out := map[string]Row{}
	for _, r := range rows {
		out[r.Key] = r
	}
	return out
}

func TestHostAllowlistNeverContainsForbidden(t *testing.T) {
	for _, key := range forbiddenHostKeys {
		if slices.Contains(hostAllowlist, key) {
			t.Errorf("%s is on the host.toml allowlist", key)
		}
		if _, editable, reason, _, _ := classify(LayerHost, key, "str"); editable || reason == "" {
			t.Errorf("classify(host, %s) editable=%v reason=%q, want read-only with a reason", key, editable, reason)
		}
	}
	for _, key := range hostAllowlist {
		if _, ok := hostInventory()[key]; !ok {
			t.Errorf("allowlist key %s has no reader in the inventory", key)
		}
		if _, editable, _, _, _ := classify(LayerHost, key, hostInventory()[key]); !editable {
			t.Errorf("allowlist key %s is not editable", key)
		}
	}
	data := []byte("[hub]\nurl = \"http://hub:7777\"\ntoken_file = \"/t\"\nmachine = \"box\"\n")
	if r := rowsByKey(HostRows(data))["hub.url"]; r.Editable || r.Active != "http://hub:7777" {
		t.Errorf("hub.url row = %+v, want read-only with its value", r)
	}
}

func TestHostInventoryCoversReaders(t *testing.T) {
	rows := rowsByKey(HostRows(nil))
	lists := map[string]map[string]string{
		"dispatch":   hostconfig.DispatchKeys(),
		"hub":        hostconfig.HubKeys(),
		"telemetry":  hostconfig.TelemetryKeys(),
		"agentsview": hostconfig.AgentsViewKeys(),
		"node":       hostconfig.NodeKeys(),
		"otel":       hostconfig.OtelCollectorKeys(),
		"host":       config.HostKeys(),
		"usage":      usage.ConfigKeys(),
		"codex":      usage.CodexLimitKeys(),
	}
	for name, keys := range lists {
		if len(keys) == 0 {
			t.Errorf("%s: empty key list", name)
		}
		for key, kind := range keys {
			r, ok := rows[key]
			if !ok {
				t.Errorf("%s: %s missing from the host.toml inventory", name, key)
				continue
			}
			if r.Kind != kind || r.Layer != LayerHost {
				t.Errorf("%s: row %s = kind %q layer %q, want kind %q layer host.toml", name, key, r.Kind, r.Layer, kind)
			}
		}
	}
}

// The review limits of [codex_usage] are read by the tick, so the settings view lists them as
// read-only keys of their kind, not as unknown.
func TestHostCodexLimitKeysAreKnownReadOnly(t *testing.T) {
	data := []byte("[codex_usage]\nreview_pct_session = 80\n")
	rows := rowsByKey(HostRows(data))
	for _, key := range []string{"codex_usage.review_pct_session", "codex_usage.review_pct_week"} {
		r, ok := rows[key]
		if !ok {
			t.Fatalf("%s missing from the rows", key)
		}
		if r.Kind != "int" || r.Editable {
			t.Errorf("%s row = %+v, want read-only int", key, r)
		}
	}
	if got := rows["codex_usage.review_pct_session"].Active; got != int64(80) {
		t.Errorf("review_pct_session Active = %#v, want 80", got)
	}
}

func TestHostRowsValues(t *testing.T) {
	data := []byte("[dispatch]\nslots = 2\nnight = \"22:00-07:00\"\n[agentsview]\nenabled = false\n")
	rows := rowsByKey(HostRows(data))
	want := map[string]any{"dispatch.slots": int64(2), "dispatch.night": "22:00-07:00", "agentsview.enabled": false, "dispatch.max_wait": nil}
	for key, v := range want {
		if got := rows[key].Active; !reflect.DeepEqual(got, v) {
			t.Errorf("%s Active = %#v, want %#v", key, got, v)
		}
		if rows[key].State != "active" {
			t.Errorf("%s State = %q, want active", key, rows[key].State)
		}
	}
	keys := slices.Collect(maps.Keys(rows))
	if sorted := slices.Sorted(slices.Values(keys)); !slices.Equal(rowKeys(HostRows(data)), sorted) {
		t.Errorf("rows are not sorted by key")
	}
}

func rowKeys(rows []Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Key
	}
	return out
}

func TestHostUnknownTableShownReadOnly(t *testing.T) {
	data := []byte("[spare]\nx = 1\n[dispatch]\nslots = 2\nbogus = true\n")
	rows := rowsByKey(HostRows(data))
	cases := map[string]any{"spare": map[string]any{"x": int64(1)}, "dispatch.bogus": true}
	for key, active := range cases {
		r, ok := rows[key]
		if !ok {
			t.Fatalf("%s not shown; rows: %v", key, rowKeys(HostRows(data)))
		}
		if r.Kind != "unknown" || r.Editable || r.Reason != "Unknown table: no reader of host.toml knows it" ||
			!reflect.DeepEqual(r.Active, active) {
			t.Errorf("%s row = %+v, want read-only unknown with value %v", key, r, active)
		}
	}
	if _, ok := rows["spare.x"]; ok {
		t.Errorf("spare.x listed on its own; the unknown table is one row")
	}
}

func TestHostRowsUnparsable(t *testing.T) {
	r := rowsByKey(HostRows([]byte("[dispatch\n")))["dispatch.slots"]
	if r.Editable || r.Reason != "host.toml does not parse" {
		t.Errorf("dispatch.slots on a broken file = %+v, want read-only: host.toml does not parse", r)
	}
}
