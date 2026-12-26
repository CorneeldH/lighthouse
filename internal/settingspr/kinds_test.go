package settingspr

import (
	"slices"
	"testing"
)

type verdict struct {
	kind     string
	editable bool
	reason   string
	cli      string
	choices  []string
}

func TestClassifyKinds(t *testing.T) {
	cases := []struct {
		layer      Layer
		key        string
		schemaKind string
		want       verdict
	}{
		{LayerProject, "level", "str", verdict{"choice", true, "", "", []string{"light", "standard", "strict"}}},
		{LayerProject, "project.language", "known", verdict{"choice", true, "", "", []string{"nl", "en"}}},
		{LayerStand, "components.md-link-check", "known", verdict{"choice", true, "", "", []string{"off", "log", "on"}}},
		{LayerStand, `components."skill:review-spec"`, "known", verdict{"choice", true, "", "", []string{"off", "log", "on"}}},
		{LayerProject, "forge.default_branch", "str", verdict{"str", true, "", "", nil}},
		{LayerProject, "test_gate.slots", "int", verdict{"int", true, "", "", nil}},
		{LayerProject, "report.enabled", "bool", verdict{"bool", true, "", "", nil}},
		{LayerProject, "ci.test_duration_warn_minutes", "int|inf", verdict{"int|inf", false, "Not editable here",
			"lighthouse config set ci.test_duration_warn_minutes '<toml-literal>'", nil}},
		{LayerProject, "worktree_audit.protected_refs", "list[str]", verdict{"list[str]", false, "Not editable here",
			"lighthouse config set worktree_audit.protected_refs '<toml-literal>'", nil}},
		{LayerProject, "test_gate.unchecked_exit_codes", "list[int]", verdict{"list[int]", false, "Not editable here",
			"lighthouse config set test_gate.unchecked_exit_codes '<toml-literal>'", nil}},
		{LayerProject, "schedule.jobs", "unknown", verdict{"table", false, "Edit lighthouse.toml in a PR", "", nil}},
		{LayerProject, "pins.go", "unknown", verdict{"table", false, "Edit lighthouse.toml in a PR", "", nil}},
		{LayerProject, "vuln_scan.ignore", "unknown", verdict{"table", false, "Edit lighthouse.toml in a PR", "", nil}},
		{LayerProject, "forge.board.status_options.todo", "known", verdict{"table", false, "Edit lighthouse.toml in a PR", "", nil}},
		{LayerProject, "controller.triage.max_forwarded", "unknown", verdict{"table", false, "Edit lighthouse.toml in a PR", "", nil}},
		{LayerProject, "controller.locations", "unknown", verdict{"table", false, "Edit lighthouse.toml in a PR", "", nil}},
		{LayerProject, "controller.spec_review", "unknown", verdict{"bool", true, "", "", nil}},
		{LayerProject, "controller.profile", "unknown", verdict{"str", true, "", "", nil}},
		{LayerProject, "controller.nope", "unknown", verdict{"unknown", false, "Unknown key", "", nil}},
		{LayerProject, "test_gate.command", "str", verdict{"str", false, "Not editable in the UI: runs a command",
			"lighthouse config set test_gate.command '<value>'", nil}},
		{LayerProject, "python.coverage_command", "str", verdict{"str", false, "Not editable in the UI: runs a command",
			"lighthouse config set python.coverage_command '<value>'", nil}},
		{LayerProject, "forge.repo", "known", verdict{"str", false, "Not editable in the UI: identity of the repo",
			"lighthouse config set forge.repo '<value>'", nil}},
		{LayerProject, "forge.kind", "known", verdict{"str", false, "Not editable in the UI: identity of the repo",
			"lighthouse config set forge.kind '<value>'", nil}},
		{LayerProject, "forge.board.project_number", "known", verdict{"int", false, "Not editable in the UI: identity of the repo",
			"lighthouse config set forge.board.project_number '<toml-literal>'", nil}},
		{LayerProject, "nope.key", "unknown", verdict{"unknown", false, "Unknown key", "", nil}},
		{LayerHost, "dispatch.slots", "int", verdict{"int", true, "", "", nil}},
		{LayerHost, "dispatch.night", "str", verdict{"str", true, "", "", nil}},
		{LayerHost, "hub.url", "str", verdict{"str", false, "Not editable in the UI: receives a token", "", nil}},
		{LayerHost, "dispatch.workflow_push.intent.command", "list[str]", verdict{"list[str]", false, "Not editable in the UI: runs a command", "", nil}},
		{LayerHost, "dispatch.repos", "list[str]", verdict{"list[str]", false, "Not editable here",
			"lighthouse config set --host dispatch.repos '<toml-literal>'", nil}},
		{LayerHost, "dispatch.transcript_url", "str", verdict{"str", false, "Not editable here",
			"lighthouse config set --host dispatch.transcript_url '<value>'", nil}},
		{LayerHost, "dispatch.nodes.a.auth_token_file", "str", verdict{"str", false, "Not editable in the UI: token path", "", nil}},
		{LayerHost, "hub.token_file", "str", verdict{"str", false, "Not editable in the UI: token path", "", nil}},
		{LayerHost, "dispatch.profiles", "table", verdict{"table", false, "Edit host.toml by hand", "", nil}},
		{LayerHost, "spare.key", "unknown", verdict{"unknown", false, "Unknown table: no reader of host.toml knows it", "", nil}},
	}
	for _, c := range cases {
		kind, editable, reason, cli, choices := classify(c.layer, c.key, c.schemaKind)
		got := verdict{kind, editable, reason, cli, choices}
		if got.kind != c.want.kind || got.editable != c.want.editable || got.reason != c.want.reason ||
			got.cli != c.want.cli || !slices.Equal(got.choices, c.want.choices) {
			t.Errorf("classify(%s, %s, %s) = %+v, want %+v", c.layer, c.key, c.schemaKind, got, c.want)
		}
	}
}

// Red when KindOf takes the kind from another source than the one Read shows: the CLI parses a
// value by it, so a host key must use the host inventory and a stand key its choices.
func TestKindOfPerLayer(t *testing.T) {
	cases := []struct {
		layer     Layer
		key, want string
	}{
		{LayerProject, "project.language", "choice"},
		{LayerStand, "components.md-link-check", "choice"},
		{LayerProject, "worktree_audit.protected_refs", "list[str]"},
		{LayerProject, "test_gate.slots", "int"},
		{LayerProject, "nope.key", "unknown"},
		{LayerHost, "dispatch.slots", "int"},
		{LayerHost, "dispatch.repos", "list[str]"},
		{LayerHost, "spare.key", "unknown"},
	}
	for _, c := range cases {
		if got := KindOf(c.layer, c.key); got != c.want {
			t.Errorf("KindOf(%s, %s) = %q, want %q", c.layer, c.key, got, c.want)
		}
	}
}
