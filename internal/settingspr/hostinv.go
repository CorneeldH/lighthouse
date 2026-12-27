package settingspr

import (
	"maps"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/usage"
)

// hostAllowlist are the only keys of host.toml the UI may edit (decision 5): single limits,
// times and flags. A key that is not here is read-only, so a new key is closed by default.
var hostAllowlist = []string{
	"dispatch.slots",
	"dispatch.max_runtime",
	"dispatch.night",
	"dispatch.max_software",
	"dispatch.min_mem_available_gb",
	"dispatch.reserve_per_run_gb",
	"dispatch.max_wait",
	"dispatch.fault_alert_after",
	"host.gate_slots",
	"host.gate_min_mem_available_gb",
	"host.gate_min_swap_free_gb",
	"host.scan_memory_max",
	"host.scan_cpu_quota",
	"usage.halt_pct_session",
	"usage.halt_pct_week",
	"usage.cache_ttl_seconds",
	"agentsview.enabled",
}

// forbiddenLeaves are key names never editable in host.toml, wherever they sit, with the reason;
// any name ending in token_file or command is one too (forbiddenReason).
var forbiddenLeaves = map[string]string{
	"command":    reasonCommand,
	"serve_url":  reasonToken,
	"mcp_config": reasonStartsCmds,
}

// forbiddenKeys are full keys never editable in host.toml, with the reason.
var forbiddenKeys = map[string]string{
	"hub.url":                     reasonToken,
	"dispatch.forge.url":          reasonToken,
	"dispatch.answer_permissions": reasonAnswer,
}

// hostInventory is every key a reader of host.toml decodes, with its kind: the loaders of
// internal/hostconfig, [host] of internal/config and [usage] and the [codex_usage] review limits of internal/usage.
func hostInventory() map[string]string {
	inv := map[string]string{}
	for _, keys := range []map[string]string{
		hostconfig.DispatchKeys(), hostconfig.HubKeys(), hostconfig.TelemetryKeys(),
		hostconfig.AgentsViewKeys(), hostconfig.OtelCollectorKeys(), hostconfig.NodeKeys(), config.HostKeys(), usage.ConfigKeys(),
		usage.CodexLimitKeys(),
	} {
		maps.Copy(inv, keys)
	}
	return inv
}

// forbiddenReason is the reason key may never be edited in host.toml, if it is one of those.
func forbiddenReason(key string) (string, bool) {
	if r, ok := forbiddenKeys[key]; ok {
		return r, true
	}
	if isCommandKey(key) {
		return reasonCommand, true
	}
	leaf := key[strings.LastIndex(key, ".")+1:]
	if strings.HasSuffix(leaf, "token_file") {
		return reasonTokenPath, true
	}
	r, ok := forbiddenLeaves[leaf]
	return r, ok
}

// hostClass classifies a key of host.toml with its inventory kind ("unknown" without a reader).
func hostClass(key, kind string) class {
	if kind == "unknown" {
		return class{kind: kind, reason: reasonUnknownHost}
	}
	if r, ok := forbiddenReason(key); ok {
		return class{kind: kind, reason: r}
	}
	if kind == "table" {
		return class{kind: kind, reason: reasonHostTable}
	}
	if slices.Contains(hostAllowlist, key) {
		return class{kind: kind, editable: true}
	}
	return class{kind: kind, reason: reasonNotHere, cli: cliFor("--host ", key, kind)}
}

// HostRows is one row per key of the host.toml inventory, sorted by key, with the value data
// gives it, plus one read-only "unknown" row per table or key of data that no reader knows.
// When data does not parse, every row is read-only and carries no value.
func HostRows(data []byte) []Row {
	inv := hostInventory()
	var doc map[string]any
	_, err := toml.Decode(string(data), &doc)
	var rows []Row
	for _, key := range slices.Sorted(maps.Keys(inv)) {
		rows = append(rows, hostRow(key, inv[key], doc, err != nil))
	}
	if err == nil {
		rows = append(rows, unknownRows(doc, "", inv)...)
	}
	slices.SortFunc(rows, func(a, b Row) int { return strings.Compare(a.Key, b.Key) })
	return rows
}

func hostRow(key, kind string, doc map[string]any, broken bool) Row {
	kind, editable, reason, cli, choices := classify(LayerHost, key, kind)
	if broken {
		editable, reason, cli = false, reasonHostNotParse, ""
	}
	return Row{
		Layer: LayerHost, Key: key, Kind: kind, Active: lookup(doc, key), State: "active",
		Editable: editable, Reason: reason, CLI: cli, Choices: choices,
	}
}

// unknownRows walks table under prefix and gives a row for each entry that is neither an
// inventory key nor a table holding one.
func unknownRows(table map[string]any, prefix string, inv map[string]string) []Row {
	var rows []Row
	for _, name := range slices.Sorted(maps.Keys(table)) {
		key := prefix + name
		if _, ok := inv[key]; ok {
			continue
		}
		if sub, isTable := table[name].(map[string]any); isTable && holdsInventoryKey(inv, key) {
			rows = append(rows, unknownRows(sub, key+".", inv)...)
			continue
		}
		rows = append(rows, Row{
			Layer: LayerHost, Key: key, Kind: "unknown", Active: table[name], State: "active",
			Reason: reasonUnknownHost,
		})
	}
	return rows
}

func holdsInventoryKey(inv map[string]string, table string) bool {
	for key := range inv {
		if strings.HasPrefix(key, table+".") {
			return true
		}
	}
	return false
}

// lookup is the value of the dotted key in doc, nil when it is absent.
func lookup(doc map[string]any, key string) any {
	var cur any = doc
	for part := range strings.SplitSeq(key, ".") {
		table, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = table[part]
	}
	return cur
}
