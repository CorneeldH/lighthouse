package transcript

import (
	"fmt"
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

// skillAtSecond is the Skill of the message whose timestamp has these seconds ("03.000").
func skillAtSecond(t *testing.T, r builder, at string) string {
	t.Helper()
	for _, m := range r.Messages {
		if m.Agent == "" && m.At.Format("05.000") == at {
			return m.Skill
		}
	}
	t.Fatalf("no main message at %s", at)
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
		if got := skillAtSecond(t, r, at); got != want {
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
	got := map[int64][2]string{}
	for _, m := range r.Messages {
		got[m.Tokens.Input] = [2]string{m.Agent, m.Skill}
	}
	want := map[int64][2]string{
		2: {"agent-x", "lighthouse-start-issue"},
		3: {"agent-x", "lighthouse-start-issue"},
		4: {"agent-y", ""},
	}
	for in, w := range want {
		if got[in] != w {
			t.Errorf("message with input %d: Agent/Skill = %q, want %q", in, got[in], w)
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

func TestParseSidechainLineInMainFileOpensNoWindow(t *testing.T) {
	main := f("s1.jsonl",
		`{"type":"user","isMeta":true,"isSidechain":true,"sessionId":"s1","timestamp":"2026-01-01T10:00:00Z","message":{"content":[{"type":"text","text":"Base directory for this skill: /x/skills/side\n\nbody"}]}}`,
		asst("m1", "r1", "model-a", "2026-01-01T10:00:01Z", use(1, 1, 0, 0), ""))
	r := mustParse(t, main)
	if got := r.Messages[0].Skill; got != "" {
		t.Errorf("Skill = %q, want none", got)
	}
}

// Red when a line that only quotes the skill marker opens a window, stores transcript text as a
// skill name, or stops counting as a prompt.
func TestParseQuotedMarkerIsNoSkillLoad(t *testing.T) {
	for name, tc := range map[string]struct {
		extra, text string
		prompt      bool
	}{
		"prompt":             {"", "Base directory for this skill: /x/skills/quoted", true},
		"peer":               {`"origin":{"kind":"peer"},`, "Base directory for this skill: /x/skills/quoted", false},
		"meta_mid_text":      {meta, "see: Base directory for this skill: /x/skills/quoted", false},
		"meta_name_not_name": {meta, "Base directory for this skill: prints a/my secret words\nARGUMENTS: 7", false},
	} {
		t.Run(name, func(t *testing.T) {
			r := mustParse(t, f("s1.jsonl", line("user", "2026-01-01T10:00:00Z", tc.extra, fmt.Sprintf("%q", tc.text))))
			if e := r.Entries[0]; e.Skill != nil || e.Prompt != tc.prompt {
				t.Errorf("Skill = %v, Prompt = %v, want no skill and prompt %v", e.Skill, e.Prompt, tc.prompt)
			}
		})
	}
}

// Red when a base directory written with backslashes no longer counts as a skill load.
func TestParseSkillLoadBackslashPath(t *testing.T) {
	r := mustParse(t, f("s1.jsonl", line("user", "2026-01-01T10:00:00Z", meta, skillText(`C:\x\skills\side`, "body", ""))))
	if s := r.Entries[0].Skill; s == nil || s.Name != "side" {
		t.Errorf("Skill = %v, want side", s)
	}
}
