package transcript

import (
	"os"
	"strings"
	"testing"
)

func skillFixture(t *testing.T) File {
	t.Helper()
	raw, err := os.ReadFile("testdata/skill-window.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	return File{Name: "s1.jsonl", R: strings.NewReader(string(raw))}
}

func skillOfMsg(t *testing.T, r builder, id string) string {
	t.Helper()
	for _, m := range r.Messages {
		if m.Tokens.Input == 1 && m.At.Format("05.000") == id {
			return m.Skill
		}
	}
	t.Fatalf("no message at %s", id)
	return ""
}

func TestParseAssignsSkillWindow(t *testing.T) {
	r := mustParse(t, skillFixture(t))
	for at, want := range map[string]string{
		"03.000": "lighthouse-start-issue",
		"06.000": "superpowers:writing-plans",
		"10.000": "",
		"01.000": "", // the Skill tool use itself runs before the load
	} {
		if got := skillOfMsg(t, r, at); got != want {
			t.Errorf("message at %s: Skill = %q, want %q", at, got, want)
		}
	}
}

func TestParsePromptMarksOnlyRealPrompts(t *testing.T) {
	r := mustParse(t, skillFixture(t))
	n := 0
	for _, e := range r.Entries {
		if e.Prompt {
			n++
		}
	}
	// "prompt one" and "prompt two"; not tool results, skill bodies, reminders or task notices.
	if n != 2 {
		t.Errorf("prompts = %d, want 2", n)
	}
}

func TestParseSlashCommandStartsWindow(t *testing.T) {
	main := f("s1.jsonl",
		`{"type":"user","sessionId":"s1","timestamp":"2026-01-01T10:00:00Z","origin":{"kind":"human"},"message":{"content":"<command-name>/superpowers:executing-plans</command-name>"}}`,
		`{"type":"user","isMeta":true,"sessionId":"s1","timestamp":"2026-01-01T10:00:00.1Z","message":{"content":[{"type":"text","text":"Base directory for this skill: /x/superpowers/7.0.2/skills/executing-plans\n\nbody"}]}}`,
		asst("m1", "r1", "model-a", "2026-01-01T10:00:01Z", use(1, 1, 0, 0), ""))
	r := mustParse(t, main)
	if got := r.Messages[0].Skill; got != "superpowers:executing-plans" {
		t.Errorf("Skill = %q", got)
	}
	if !r.Entries[0].Prompt || r.Entries[1].Prompt {
		t.Errorf("prompt flags = %v %v, want true false", r.Entries[0].Prompt, r.Entries[1].Prompt)
	}
}

func TestParseSubagentFileGetsSkillOfStart(t *testing.T) {
	main := skillFixture(t)
	// starts in the start-issue window (03.000-04.000); runs on past the next skill.
	sub := f("s1/subagents/agent-x.jsonl",
		`{"type":"user","isSidechain":true,"sessionId":"s1","timestamp":"2026-01-01T10:00:03.500Z","message":{"content":"task"}}`,
		asst("sa1", "rs1", "model-a", "2026-01-01T10:00:03.600Z", use(2, 2, 0, 0), ""),
		asst("sa2", "rs2", "model-a", "2026-01-01T10:00:08Z", use(3, 3, 0, 0), ""))
	// starts before any skill.
	early := f("s1/subagents/agent-y.jsonl",
		`{"type":"user","isSidechain":true,"sessionId":"s1","timestamp":"2026-01-01T10:00:00.500Z","message":{"content":"task"}}`,
		asst("sb1", "rb1", "model-a", "2026-01-01T10:00:03.700Z", use(4, 4, 0, 0), ""))
	r := mustParse(t, main, sub, early)
	want := map[string][2]string{"sa1": {"agent-x", "lighthouse-start-issue"}, "sa2": {"agent-x", "lighthouse-start-issue"}, "sb1": {"agent-y", ""}}
	byIn := map[int64]string{2: "sa1", 3: "sa2", 4: "sb1"}
	seen := 0
	for _, m := range r.Messages {
		id, ok := byIn[m.Tokens.Input]
		if !ok || m.Tokens.Input == 1 && m.Agent == "" {
			continue
		}
		seen++
		if m.Agent != want[id][0] || m.Skill != want[id][1] {
			t.Errorf("%s: Agent/Skill = %q/%q, want %q/%q", id, m.Agent, m.Skill, want[id][0], want[id][1])
		}
	}
	if seen != 3 {
		t.Errorf("saw %d subagent messages, want 3", seen)
	}
	for _, m := range r.Messages {
		if m.Tokens.Input == 1 && m.Agent != "" {
			t.Errorf("main message got Agent %q", m.Agent)
		}
	}
}

func TestParseSubagentZeroTimestampUsesEarliestValid(t *testing.T) {
	sub := f("s1/subagents/agent-z.jsonl",
		`{"type":"user","isSidechain":true,"sessionId":"s1","timestamp":"garbage","message":{"content":"task"}}`,
		asst("sz1", "rz1", "model-a", "2026-01-01T10:00:03.600Z", use(5, 5, 0, 0), ""))
	r := mustParse(t, skillFixture(t), sub)
	for _, m := range r.Messages {
		if m.Tokens.Input == 5 && m.Skill != "lighthouse-start-issue" {
			t.Errorf("Skill = %q, want lighthouse-start-issue", m.Skill)
		}
	}
}
