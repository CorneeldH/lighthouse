package mapreview

import (
	"strings"
	"testing"
	"time"
)

// Classification: pure logic. These tests fail if a param loses its default, a typo in a key is
// silently ignored, or a bad value is accepted.

func TestParams(t *testing.T) {
	c, err := parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.maxRuntime != 30*time.Minute || c.maxItems != 20 {
		t.Errorf("defaults = %+v", c)
	}
	if got := strings.Join(c.tools, " "); got != "Read Edit Glob Grep Bash" {
		t.Errorf("tools = %q", got)
	}
}

func TestParamsValues(t *testing.T) {
	c, err := parse(map[string]any{keyMaxRuntime: "45m", keyMaxItems: int64(5), keyTools: "Read  Edit"})
	if err != nil {
		t.Fatal(err)
	}
	if c.maxRuntime != 45*time.Minute || c.maxItems != 5 || strings.Join(c.tools, " ") != "Read Edit" {
		t.Errorf("config = %+v", c)
	}
	c, err = parse(map[string]any{keyTools: []any{"Read"}})
	if err != nil || strings.Join(c.tools, " ") != "Read" {
		t.Errorf("tools list: %v, %v", c.tools, err)
	}
}

func TestParamsRejects(t *testing.T) {
	const (
		runtime = `params max_runtime: must be a positive duration such as "30m"`
		items   = "params max_items: must be between 1 and 1000"
	)
	for _, tc := range []struct {
		name   string
		params map[string]any
		want   string
	}{
		{"unknown key", map[string]any{"max_runtime_fast": "5m"}, `params: unknown key "max_runtime_fast"`},
		{"runtime not string", map[string]any{keyMaxRuntime: int64(5)}, runtime},
		{"runtime zero", map[string]any{keyMaxRuntime: "0s"}, runtime},
		{"items zero", map[string]any{keyMaxItems: int64(0)}, items},
		{"items too many", map[string]any{keyMaxItems: int64(1001)}, items},
		{"items not whole", map[string]any{keyMaxItems: "5"}, "params max_items: must be a whole number"},
		{"tools empty string", map[string]any{keyTools: "  "}, "params tools: must not be empty"},
		{"tools empty list", map[string]any{keyTools: []any{}}, "params tools: must not be empty"},
		{"tools not a list", map[string]any{keyTools: int64(3)}, "params tools: must be a list of strings or one string"},
		{"tools mixed in list", map[string]any{keyTools: []any{"Read", int64(1)}}, "params tools: must be a list of strings or one string"},
		{"every problem", map[string]any{"bogus": 1, keyMaxItems: int64(0)}, `unknown key "bogus"`},
		{"every problem, second", map[string]any{"bogus": 1, keyMaxItems: int64(0)}, items},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parse(tc.params)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}
