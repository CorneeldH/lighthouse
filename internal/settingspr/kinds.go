package settingspr

import (
	"slices"
	"strings"
	"sync"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/pack"
)

// Reasons a row is not editable in the UI.
const (
	reasonNotHere      = "Not editable here"
	reasonPRTable      = "Edit lighthouse.toml in a PR"
	reasonUnknownKey   = "Unknown key"
	reasonCommand      = "Not editable in the UI: runs a command"
	reasonIdentity     = "Not editable in the UI: identity of the repo"
	reasonToken        = "Not editable in the UI: receives a token"
	reasonTokenPath    = "Not editable in the UI: token path"
	reasonStartsCmds   = "Not editable in the UI: config that starts commands"
	reasonAnswer       = "Not editable in the UI: decides who may answer a run"
	reasonHostTable    = "Edit host.toml by hand"
	reasonUnknownHost  = "Unknown table: no reader of host.toml knows it"
	reasonHostNotParse = "host.toml does not parse"
)

// readOnlyTables are the owned tables of lighthouse.toml (decision 4) that stay read-only;
// controller is owned too, but its scalar keys are editable.
var readOnlyTables = []string{"design_metrics", "experiment", "map", "pins", "schedule", "vuln_scan"}

// optionPrefixes are the free-form option tables of [forge.board].
var optionPrefixes = []string{"forge.board.status_options.", "forge.board.priority_options."}

// identityKinds are the keys that say which repository this is, with their kind; every
// other forge.board key is one too.
var identityKinds = map[string]string{
	"forge.repo": "str", "forge.kind": "str", "forge.host": "str", "forge.owner": "str",
	"forge.name": "str", "forge.board.project_number": "int",
}

// class is the verdict of classify for one key.
type class struct {
	kind     string
	editable bool
	reason   string
	cli      string
	choices  []string
}

// classify decides the kind of a key and whether the UI may edit it (decisions 2-5 and the
// table of what is editable in the spec of #873). schemaKind is config.KindOf for
// lighthouse.toml and the stand, and the inventory kind for host.toml. When the UI may not
// edit the key, reason says why and cli, when set, is the command that does change it.
func classify(layer Layer, key string, schemaKind string) (kind string, editable bool, reason, cli string, choices []string) {
	var c class
	if layer == LayerHost {
		c = hostClass(key, schemaKind)
	} else {
		c = projectClass(key, schemaKind)
	}
	return c.kind, c.editable, c.reason, c.cli, c.choices
}

// KindOf is the kind Read shows for key in layer, "unknown" when no reader knows it. The CLI
// parses a value by it: bare text for "str" and "choice", a TOML literal for the rest.
func KindOf(layer Layer, key string) string {
	schemaKind := config.KindOf(key)
	if layer == LayerHost {
		var ok bool
		if schemaKind, ok = hostInventory()[key]; !ok {
			schemaKind = "unknown"
		}
	}
	kind, _, _, _, _ := classify(layer, key, schemaKind)
	return kind
}

// projectClass classifies a key of lighthouse.toml or of the stand layer.
func projectClass(key, schemaKind string) class {
	if choices := choicesOf(key); choices != nil {
		return class{kind: "choice", editable: true, choices: choices}
	}
	if inReadOnlyTable(key) {
		return class{kind: "table", reason: reasonPRTable}
	}
	if table, name, ok := strings.Cut(key, "."); ok && table == "controller" {
		return controllerClass(name)
	}
	if kind, ok := identityKind(key); ok {
		return class{kind: kind, reason: reasonIdentity, cli: cliFor("", key, kind)}
	}
	if isCommandKey(key) {
		return class{kind: schemaKind, reason: reasonCommand, cli: cliFor("", key, schemaKind)}
	}
	return classByKind(key, schemaKind)
}

// classByKind classifies a plain schema key by its kind alone.
func classByKind(key, kind string) class {
	switch kind {
	case "str", "int", "bool":
		return class{kind: kind, editable: true}
	case "list[str]", "list[int]", "int|inf":
		return class{kind: kind, reason: reasonNotHere, cli: cliFor("", key, kind)}
	}
	return class{kind: "unknown", reason: reasonUnknownKey}
}

// controllerClass classifies controller.<name>: a scalar of repoconfig.ControllerKeys is
// editable, a sub-table (triage, locations) is read-only, anything else unknown.
func controllerClass(name string) class {
	if kind, ok := repoconfig.ControllerKeys()[name]; ok {
		return class{kind: kind, editable: true}
	}
	if head, _, _ := strings.Cut(name, "."); head == "triage" || head == "locations" {
		return class{kind: "table", reason: reasonPRTable}
	}
	return class{kind: "unknown", reason: reasonUnknownKey}
}

func inReadOnlyTable(key string) bool {
	table, _, _ := strings.Cut(key, ".")
	if slices.Contains(readOnlyTables, table) {
		return true
	}
	for _, p := range optionPrefixes {
		if strings.HasPrefix(key, p) {
			return true
		}
	}
	return false
}

func identityKind(key string) (string, bool) {
	if kind, ok := identityKinds[key]; ok {
		return kind, true
	}
	if strings.HasPrefix(key, "forge.board.") {
		return "str", true
	}
	return "", false
}

// isCommandKey reports whether the last part of key names a command: `command` or `*_command`.
func isCommandKey(key string) bool {
	name := key[strings.LastIndex(key, ".")+1:]
	return name == "command" || strings.HasSuffix(name, "_command")
}

// cliFor is the `lighthouse config set` command for key; flag is "" or "--host ". A str takes
// bare text, every other kind a TOML literal.
func cliFor(flag, key, kind string) string {
	value := "'<toml-literal>'"
	if kind == "str" {
		value = "'<value>'"
	}
	return "lighthouse config set " + flag + key + " " + value
}

// choicesOf is the fixed list of values of key, or nil when key is not a choice.
func choicesOf(key string) []string {
	switch {
	case key == "level":
		return levelOrder()
	case key == "project.language":
		names, _ := config.SchemaDump()["languages"].([]string)
		return slices.Clone(names)
	case strings.HasPrefix(key, "components.") && len(key) > len("components."):
		return []string{string(levels.StandOff), string(levels.StandLog), string(levels.StandOn)}
	}
	return nil
}

// levelOrder is the `order` of the core pack's levels.toml in this binary.
var levelOrder = sync.OnceValue(func() []string {
	data, err := pack.Files.ReadFile("core/levels.toml")
	if err != nil {
		return nil
	}
	f, err := levels.Parse(data)
	if err != nil {
		return nil
	}
	return slices.Clone(f.Order)
})
