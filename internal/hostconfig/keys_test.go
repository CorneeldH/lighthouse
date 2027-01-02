package hostconfig

import (
	"maps"
	"testing"
)

// Each list is compared with a literal: a new field in a loader struct changes the list, so this
// test goes red until the field is written here, and with it the settings inventory follows.
func TestKeyListsMatchLoaders(t *testing.T) {
	cases := []struct {
		name string
		got  map[string]string
		want map[string]string
	}{
		{"dispatch", DispatchKeys(), map[string]string{
			"dispatch.repos":                        "list[str]",
			"dispatch.slots":                        "int",
			"dispatch.max_software":                 "int",
			"dispatch.min_mem_available_gb":         "int",
			"dispatch.reserve_per_run_gb":           "int",
			"dispatch.memory_max_gb":                "int",
			"dispatch.max_mem_pressure_pct":         "float",
			"dispatch.max_cpu_pressure_pct":         "float",
			"dispatch.night":                        "str",
			"dispatch.max_runtime":                  "str",
			"dispatch.max_wait":                     "str",
			"dispatch.fault_alert_after":            "str",
			"dispatch.answer_permissions":           "list[str]",
			"dispatch.transcript_url":               "str",
			"dispatch.workplace":                    "str",
			"dispatch.forge.url":                    "str",
			"dispatch.forge.web_url":                "str",
			"dispatch.forge.token_file":             "str",
			"dispatch.forge.unit_prefix":            "str",
			"dispatch.profiles":                     "table",
			"dispatch.nodes":                        "table",
			"dispatch.judges":                       "table",
			"dispatch.question_judge.settings":      "str",
			"dispatch.question_judge.env":           "list[str]",
			"dispatch.workflow_push.token_file":     "str",
			"dispatch.workflow_push.token_files":    "table",
			"dispatch.workflow_push.review":         "str",
			"dispatch.workflow_push.timeout":        "str",
			"dispatch.workflow_push.reviewers":      "table",
			"dispatch.workflow_push.intent.command": "list[str]",
			"dispatch.workflow_push.intent.binds":   "list[str]",
			"dispatch.workflow_push.intent.env":     "list[str]",
		}},
		{"hub", HubKeys(), map[string]string{
			"hub.url":        "str",
			"hub.token_file": "str",
			"hub.machine":    "str",
			"hub.machines":   "table",
		}},
		{"telemetry", TelemetryKeys(), map[string]string{"telemetry.proposals_repo": "str", "telemetry.otel_dir": "str"}},
		{"agentsview", AgentsViewKeys(), map[string]string{"agentsview.url": "str", "agentsview.enabled": "bool"}},
		{"otel_collector", OtelCollectorKeys(), map[string]string{
			"otel_collector.enabled": "bool", "otel_collector.max_size_mb": "int",
			"otel_collector.max_age_days": "int", "otel_collector.forward": "str",
			"otel_collector.forward_protocol": "str", "otel_collector.headers": "list[str]",
			"otel_collector.claude_env": "bool", "otel_collector.codex_env": "bool",
		}},
		{"node", NodeKeys(), map[string]string{"node.token_file": "str"}},
	}
	for _, c := range cases {
		if !maps.Equal(c.got, c.want) {
			t.Errorf("%s keys:\n got  %v\n want %v", c.name, c.got, c.want)
		}
	}
}
