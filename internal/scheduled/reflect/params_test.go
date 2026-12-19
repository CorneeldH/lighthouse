package reflect

import (
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/pack"
)

// Classification: pure logic. These tests fail if a param loses its default, a typo in a key is
// silently ignored, or a value that would make the job write outside its directory is accepted.

const (
	keyOutputDir = "output_dir"
	keyMinLines  = "min_lines"
)

func TestDefaultsAreTheSpecDefaults(t *testing.T) {
	c, err := parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := config{command: "/lighthouse-reflect", minSessions: 20, minFindings: 30, minTrajectories: 3,
		windowMin: 14, windowMax: 90, maxCorpus: 400000, maxPrompt: 400, maxFindingsBytes: 600000,
		maxFindingChars: 400, tools: c.tools, maxRuntime: 60 * time.Minute}
	if !reflect.DeepEqual(c, want) {
		t.Errorf("defaults = %+v, want %+v", c, want)
	}
	if got := strings.Join(c.tools, " "); got != "Read Glob Grep Write" {
		t.Errorf("tools = %q, want the toolset without Bash", got)
	}
}

func TestParseRejectsWhatWouldRunWrong(t *testing.T) {
	for name, params := range map[string]map[string]any{
		"unknown key":      {"min_session": int64(5)},
		"window inverted":  {"window_min_days": int64(30), "window_max_days": int64(10)},
		"min_sessions 0":   {"min_sessions": int64(0)},
		"tiny corpus":      {"max_corpus_bytes": int64(10)},
		"empty command":    {"command": " "},
		"multiline cmd":    {"command": "/a\n/b"},
		"command not str":  {"command": int64(1)},
		"tools empty list": {"tools": []any{}},
		"labels not list":  {"labels": int64(1)},
		"labels blank":     {"labels": []any{" "}},
	} {
		if _, err := parse(params); err == nil {
			t.Errorf("%s: parse accepted %v", name, params)
		}
	}
}

func TestParseRejectsRemovedKeys(t *testing.T) {
	// Fails if a removed key is accepted again: an old [[schedule]] must give a clear config error.
	for _, key := range []string{keyOutputDir, keyMinLines} {
		_, err := parse(map[string]any{key: "x"})
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s: err = %v, want an error that names the key", key, err)
		}
	}
}

func TestParseRejectsNonPositive(t *testing.T) {
	for _, key := range []string{"min_findings", "min_trajectories", "max_findings_bytes", "max_finding_chars"} {
		if _, err := parse(map[string]any{key: int64(0)}); err == nil {
			t.Errorf("%s = 0 accepted", key)
		}
	}
}

func TestParseNewParams(t *testing.T) {
	c, err := parse(map[string]any{"min_findings": int64(5), "min_trajectories": int64(2), "max_findings_bytes": int64(9000),
		"max_finding_chars": int64(50), "labels": []any{"reflect", "x"}, "min_sessions": int64(3), "tools": "Read Write", "max_runtime": "10m"})
	if err != nil {
		t.Fatal(err)
	}
	if c.minFindings != 5 || c.minTrajectories != 2 || c.maxFindingsBytes != 9000 || c.maxFindingChars != 50 ||
		!slices.Equal(c.labels, []string{"reflect", "x"}) || c.minSessions != 3 || len(c.tools) != 2 || c.maxRuntime != 10*time.Minute {
		t.Errorf("config = %+v", c)
	}
}

// Classification: a contract between the job and the pack. Fails when the default command names
// a skill that pack/core does not ship, so a repo on the current pack gets COULD NOT CHECK at
// every gate instead of a run.
func TestReflectDefaultCommand(t *testing.T) {
	c, err := parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.command != "/lighthouse-reflect" {
		t.Fatalf("command = %q, want /lighthouse-reflect", c.command)
	}
	body, err := fs.ReadFile(pack.Files, "core/skills/reflect/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "\nname: "+strings.TrimPrefix(c.command, "/")+"\n") {
		t.Errorf("pack/core/skills/reflect/SKILL.md does not carry name: %s", strings.TrimPrefix(c.command, "/"))
	}
}
