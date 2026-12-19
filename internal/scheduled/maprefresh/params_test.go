package maprefresh

import (
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/pack"
)

// Classification: pure logic. These tests fail if a param loses its default, a typo in a key is
// silently ignored, or a value is accepted or rejected with another message than before.

func TestParseDefaults(t *testing.T) {
	c, err := parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.command != "/lighthouse-gsd-map-codebase" || c.fastArgs != "--fast --focus tech+arch" || c.mapDir != ".planning/codebase" ||
		c.publishDir != "" || c.minLines != 20 || c.driftLow != 25 || c.driftHigh != 150 || c.newDirWeight != 10 ||
		c.maxFast != 45*time.Minute || c.maxFull != 120*time.Minute {
		t.Errorf("defaults = %+v", c)
	}
	if got := strings.Join(c.tools, " "); got != "Read Write Glob Grep Bash Agent" {
		t.Errorf("tools = %q", got)
	}
	if got := strings.Join(c.documents, " "); got != "STACK INTEGRATIONS ARCHITECTURE STRUCTURE CONVENTIONS TESTING CONCERNS" {
		t.Errorf("documents = %q", got)
	}
	if got := strings.Join(c.driftPaths, " "); got != "src apps scripts deploy tests" {
		t.Errorf("drift_paths = %q", got)
	}
}

func TestParseReportsEveryProblem(t *testing.T) {
	for name, tc := range map[string]struct {
		params map[string]any
		want   string
	}{
		"unknown key":        {map[string]any{"max_runtime": "5m"}, `params: unknown key "max_runtime"`},
		"command not string": {map[string]any{"command": int64(1)}, "params command: must be a string"},
		"command multiline":  {map[string]any{"command": "/a\n/b"}, "params command: must be one line"},
		"command empty":      {map[string]any{"command": " "}, "params command: must not be empty"},
		"map_dir empty":      {map[string]any{"map_dir": ""}, "params map_dir: must not be empty"},
		"min_lines zero":     {map[string]any{"min_lines": int64(0)}, "params min_lines: must be between 1 and 1000000"},
		"min_lines too big":  {map[string]any{"min_lines": int64(1_000_001)}, "params min_lines: must be between 1 and 1000000"},
		"drift_low negative": {map[string]any{"drift_low": int64(-1)}, "params drift_low: must be between 0 and 1000000"},
		"num not whole":      {map[string]any{"min_lines": "5"}, "params min_lines: must be a whole number"},
		"documents empty":    {map[string]any{"documents": []any{}}, "params documents: must not be empty"},
		"documents mixed":    {map[string]any{"documents": []any{"A", int64(1)}}, "params documents: must be a list of strings"},
		"documents scalar":   {map[string]any{"documents": "A"}, "params documents: must be a list of strings"},
		"tools empty string": {map[string]any{"tools": "  "}, "params tools: must not be empty"},
		"tools empty list":   {map[string]any{"tools": []string{}}, "params tools: must not be empty"},
		"tools not list":     {map[string]any{"tools": int64(3)}, "params tools: must be a list of strings"},
		"fast not string":    {map[string]any{"max_runtime_fast": int64(5)}, `params max_runtime_fast: must be a duration string such as "45m"`},
		"fast zero":          {map[string]any{"max_runtime_fast": "0s"}, `params max_runtime_fast: must be a positive duration such as "45m"`},
		"full garbage":       {map[string]any{"max_runtime_full": "soon"}, `params max_runtime_full: must be a positive duration such as "45m"`},
		"drift inverted":     {map[string]any{"drift_low": int64(9), "drift_high": int64(3)}, "params: drift_low 9 is above drift_high 3"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := parse(tc.params)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestParseAcceptsValues(t *testing.T) {
	c, err := parse(map[string]any{
		"command":          " /x ",
		"fast_args":        "",
		"publish_dir":      "",
		"min_lines":        5,
		"drift_low":        int64(0),
		"documents":        []any{"A", "B"},
		"drift_paths":      []string{"src"},
		"tools":            "Read  Write",
		"max_runtime_fast": "10m",
		"max_runtime_full": "1h",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.command != "/x" || c.fastArgs != "" || c.minLines != 5 || c.driftLow != 0 ||
		strings.Join(c.documents, " ") != "A B" || strings.Join(c.driftPaths, " ") != "src" ||
		strings.Join(c.tools, " ") != "Read Write" || c.maxFast != 10*time.Minute || c.maxFull != time.Hour {
		t.Errorf("config = %+v", c)
	}
	c, err = parse(map[string]any{"tools": []any{"Read"}})
	if err != nil || strings.Join(c.tools, " ") != "Read" {
		t.Errorf("tools list: %v, %v", c.tools, err)
	}
}

func TestParseJoinsAllErrors(t *testing.T) {
	_, err := parse(map[string]any{"bogus": 1, "command": int64(1), "min_lines": int64(0)})
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{`unknown key "bogus"`, "params command: must be a string", "params min_lines: must be between 1 and 1000000"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, missing %q", err, want)
		}
	}
}

// Classification: a contract between the job and the pack. Fails when the default command names
// a skill that pack/core does not ship, so a repo on the current pack gets COULD NOT CHECK at
// every gate instead of a run.
func TestMapRefreshDefaultCommand(t *testing.T) {
	c, err := parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.command != "/lighthouse-gsd-map-codebase" {
		t.Fatalf("command = %q, want /lighthouse-gsd-map-codebase", c.command)
	}
	body, err := fs.ReadFile(pack.Files, "core/skills/gsd-map-codebase/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "\nname: "+strings.TrimPrefix(c.command, "/")+"\n") {
		t.Errorf("pack/core/skills/gsd-map-codebase/SKILL.md does not carry name: %s", strings.TrimPrefix(c.command, "/"))
	}
}
