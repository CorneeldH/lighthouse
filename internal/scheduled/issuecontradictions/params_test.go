package issuecontradictions

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseDefaults(t *testing.T) {
	c, err := parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.command != "/lighthouse-issue-contradictions" || c.maxRuntime != 30*time.Minute {
		t.Errorf("defaults = %+v", c)
	}
	if want := []string{"Read", "Glob", "Grep", "Write"}; !reflect.DeepEqual(c.tools, want) {
		t.Errorf("tools = %v, want %v", c.tools, want)
	}
}

// Classification: security boundary. Fails if parse lets Bash or Agent through to the
// unattended agent: with either it could write to a controlled issue.
func TestParseRejectsBashAndAgent(t *testing.T) {
	for _, tool := range []string{"Bash", "Agent"} {
		_, err := parse(map[string]any{keyTools: []any{"Read", tool}})
		if err == nil || !strings.Contains(err.Error(), tool) {
			t.Errorf("tools [Read %s]: err = %v, want one naming %s", tool, err, tool)
		}
		_, err = parse(map[string]any{keyTools: tool})
		if err == nil || !strings.Contains(err.Error(), tool) {
			t.Errorf("tools %q: err = %v, want one naming %s", tool, err, tool)
		}
	}
}

func TestParseParams(t *testing.T) {
	c, err := parse(map[string]any{keyCommand: " /x ", keyTools: []any{"Read"}, keyMaxRuntime: "10m", keyLabels: []any{"2-area:core"}})
	if err != nil {
		t.Fatal(err)
	}
	if c.command != "/x" || !reflect.DeepEqual(c.tools, []string{"Read"}) || c.maxRuntime != 10*time.Minute ||
		!reflect.DeepEqual(c.labels, []string{"2-area:core"}) {
		t.Errorf("config = %+v", c)
	}
}

func TestParseRejects(t *testing.T) {
	for name, params := range map[string]map[string]any{
		"comand":      {"comand": "/x"},
		keyCommand:    {keyCommand: "a\nb"},
		keyMaxRuntime: {keyMaxRuntime: "-1m"},
		keyTools:      {keyTools: []any{}},
		keyLabels:     {keyLabels: []any{" "}},
	} {
		if _, err := parse(params); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: err = %v, want one naming %s", name, err, name)
		}
	}
}
