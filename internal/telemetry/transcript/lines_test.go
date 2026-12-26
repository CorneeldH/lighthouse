package transcript

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

func toolUse(id, name, path string) string {
	return fmt.Sprintf(`[{"type":"tool_use","id":%q,"name":%q,"input":{"file_path":%q}}]`, id, name, path)
}

func commandArgs(name, args string) string {
	return fmt.Sprintf("%q", "<command-name>/"+name+"</command-name>\n<command-args>"+args+"</command-args>")
}

func issuesOf(r builder) []int {
	var out []int
	for _, l := range r.Lines() {
		out = append(out, l.Issue)
	}
	return out
}

func TestLinesIssueFromArguments(t *testing.T) {
	r := mustParse(t, f("s.jsonl",
		line("user", "2026-01-01T10:00:00Z", `"gitBranch":"issue-433-x",`, skillText("/x/superpowers/1.0/skills/foo", "body", "433")),
	))
	ls := r.Lines()
	if len(ls) != 1 || ls[0].Issue != 433 || ls[0].Branch != "issue-433-x" {
		t.Fatalf("Lines = %+v, want issue 433 on issue-433-x", ls)
	}
}

func TestLinesIssueFromCommandArgs(t *testing.T) {
	r := mustParse(t, f("s.jsonl",
		line("user", "2026-01-01T10:00:00Z", "", commandArgs("lighthouse-start-issue", "433 extra")),
	))
	if got := issuesOf(r); len(got) != 1 || got[0] != 433 {
		t.Fatalf("issues = %v, want [433]", got)
	}
}

func TestLinesIgnoreFreeTextHash(t *testing.T) {
	r := mustParse(t, f("s.jsonl",
		line("user", "2026-01-01T10:00:00Z", "", `"please look at #433 now"`),
	))
	if got := issuesOf(r); len(got) != 1 || got[0] != 0 {
		t.Fatalf("issues = %v, want [0]", got)
	}
}

func TestLinesIssueNotAtStartIgnored(t *testing.T) {
	r := mustParse(t, f("s.jsonl",
		line("user", "2026-01-01T10:00:00Z", "", skillText("/x/skills/foo", "body", "see 433")),
		line("user", "2026-01-01T10:01:00Z", "", commandArgs("foo", "see 433")),
	))
	for _, n := range issuesOf(r) {
		if n != 0 {
			t.Fatalf("issues = %v, want all 0", issuesOf(r))
		}
	}
}

func TestQuestionsPairToolResult(t *testing.T) {
	r := mustParse(t, f("s.jsonl",
		line("assistant", "2026-01-01T10:00:00Z", "", toolUse("q1", "AskUserQuestion", "")),
		line("user", "2026-01-01T10:05:00Z", "", `[{"type":"tool_result","tool_use_id":"q1","content":"yes"}]`),
	))
	qs := r.Questions()
	if len(qs) != 1 || qs[0].ToolUseID != "q1" || !qs[0].Asked.Equal(ts("2026-01-01T10:00:00Z")) ||
		qs[0].Answered == nil || !qs[0].Answered.Equal(ts("2026-01-01T10:05:00Z")) {
		t.Fatalf("Questions = %+v", qs)
	}
}

func TestQuestionUnanswered(t *testing.T) {
	r := mustParse(t, f("s.jsonl",
		line("assistant", "2026-01-01T10:00:00Z", "", toolUse("q1", "AskUserQuestion", "")),
		line("user", "2026-01-01T10:05:00Z", "", `[{"type":"tool_result","tool_use_id":"other","content":"x"}]`),
	))
	qs := r.Questions()
	if len(qs) != 1 || qs[0].Answered != nil {
		t.Fatalf("Questions = %+v, want one unanswered", qs)
	}
}

func TestWrittenFilesChronological(t *testing.T) {
	r := mustParse(t, f("s.jsonl",
		line("assistant", "2026-01-01T10:02:00Z", "", toolUse("t2", "Edit", "/b")),
		line("assistant", "2026-01-01T10:00:00Z", "", toolUse("t1", "Write", "/a")),
		line("assistant", "2026-01-01T10:01:00Z", "", toolUse("t3", "Read", "/c")),
		line("assistant", "2026-01-01T10:03:00Z", "", toolUse("t4", "Write", "/a")),
	))
	want := []reading.WrittenFile{
		{Path: "/a", At: ts("2026-01-01T10:00:00Z")},
		{Path: "/b", At: ts("2026-01-01T10:02:00Z")},
		{Path: "/a", At: ts("2026-01-01T10:03:00Z")},
	}
	got := r.WrittenFiles()
	if len(got) != len(want) {
		t.Fatalf("WrittenFiles = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Path != want[i].Path || !got[i].At.Equal(want[i].At) {
			t.Fatalf("WrittenFiles = %+v, want %+v", got, want)
		}
	}
}

const (
	testHandoff   = "lighthouse-write-handoff"
	testAssistant = "assistant"
)

func skillUse(skill string) json.RawMessage {
	return json.RawMessage(`[{"type":"tool_use","name":"Skill","id":"a","input":{"skill":"` + skill + `"}}]`)
}

func bashUse(cmd string) json.RawMessage {
	return json.RawMessage(`[{"type":"tool_use","name":"Bash","id":"a","input":{"command":"` + cmd + `"}}]`)
}

func TestScopeSignalsHandoffSkill(t *testing.T) {
	for _, skill := range []string{testHandoff, "/" + testHandoff} {
		if got := scopeSignals(testAssistant, skillUse(skill)); got.Handoffs != 1 {
			t.Errorf("skill %q: Handoffs = %d, want 1", skill, got.Handoffs)
		}
	}
	if got := scopeSignals(testAssistant, skillUse("lighthouse-write-pr")); got.Handoffs != 0 {
		t.Errorf("other skill: Handoffs = %d, want 0", got.Handoffs)
	}
}

func TestScopeSignalsNewIssueBash(t *testing.T) {
	for _, cmd := range []string{"lighthouse forge issue create --title x", "gh issue create -t y"} {
		if got := scopeSignals(testAssistant, bashUse(cmd)); got.NewIssues != 1 {
			t.Errorf("command %q: NewIssues = %d, want 1", cmd, got.NewIssues)
		}
	}
	if got := scopeSignals(testAssistant, bashUse("gh issue list")); got.NewIssues != 0 {
		t.Errorf("gh issue list: NewIssues = %d, want 0", got.NewIssues)
	}
}

func TestScopeSignalsIgnoreMarkOnlyInText(t *testing.T) {
	notText := json.RawMessage(`[{"type":"tool_use","name":"Bash","text":"pre-existing","input":{"command":"echo pre-existing"}},{"type":"tool_result","tool_use_id":"a","text":"pre-existing","content":"pre-existing failure"}]`)
	if got := scopeSignals(testAssistant, notText); got.IgnoreMarks != 0 {
		t.Errorf("tool blocks: IgnoreMarks = %d, want 0", got.IgnoreMarks)
	}
	text := json.RawMessage(`[{"type":"text","text":"This failure is pre-existing and unrelated."},{"type":"text","text":"Dit bestond al."}]`)
	if got := scopeSignals(testAssistant, text); got.IgnoreMarks != 2 {
		t.Errorf("text blocks: IgnoreMarks = %d, want 2 (one per block)", got.IgnoreMarks)
	}
}

func TestScopeSignalsUserLineIsZero(t *testing.T) {
	content := json.RawMessage(`[{"type":"text","text":"pre-existing"},{"type":"tool_use","name":"Skill","id":"a","input":{"skill":"` + testHandoff + `"}}]`)
	if got := scopeSignals("user", content); got != (reading.ScopeSignals{}) {
		t.Errorf("user line = %+v, want zero", got)
	}
}
