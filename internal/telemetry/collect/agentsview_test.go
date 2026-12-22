package collect

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/agentsview"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

var avT0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func avRoot() agentsview.Session {
	return agentsview.Session{
		ID: "codex:abc", SourceSessionID: "abc", Agent: "Codex", SourceVersion: "0.9.1",
		GitBranch: "issue-1-x", StartedAt: avT0, EndedAt: avT0.Add(time.Hour),
	}
}

func avMsg(id int64, at time.Duration, model string, in, out int64) agentsview.Message {
	return agentsview.Message{
		ID: id, Ordinal: id, Role: "assistant", Model: model, Timestamp: avT0.Add(at),
		InputTokens: in, OutputTokens: out, CacheReadTokens: 3, CacheCreationTokens: 4,
	}
}

func TestAgentsviewReadingTokensAndModel(t *testing.T) {
	own := []agentsview.Message{avMsg(1, time.Minute, "gpt-5", 10, 20), avMsg(2, 2*time.Minute, "gpt-5", 1, 2)}
	r := ReadingFromAgentsview(avRoot(), own, nil)
	u := r.UsageBetween(time.Time{}, time.Time{})["gpt-5"]
	if want := (telemetry.Tokens{Input: 11, Output: 22, CacheRead: 6, CacheWrite5m: 8}); u.Tokens != want {
		t.Fatalf("tokens = %+v", u.Tokens)
	}
	if r.Harness != "codex" {
		t.Fatalf("harness = %q", r.Harness)
	}
	s := r.SetupBetween(time.Time{}, time.Time{})
	if got := []string{deref(s.Model), deref(s.HarnessVersion)}; got[0] != "gpt-5" || got[1] != "0.9.1" {
		t.Fatalf("setup = %v", got)
	}
	if l := r.Lines(); len(l) != 2 || l[0].Branch != "issue-1-x" {
		t.Fatalf("lines = %+v", l)
	}
}

func TestAgentsviewMessageMapping(t *testing.T) {
	user := agentsview.Message{ID: 1, Role: "user", Timestamp: avT0}
	noTokens := agentsview.Message{ID: 2, Role: "assistant", Model: "gpt-5", Timestamp: avT0}
	noModel := agentsview.Message{ID: 3, Role: "assistant", Timestamp: avT0, OutputTokens: 5}
	r := ReadingFromAgentsview(avRoot(), []agentsview.Message{user, noTokens, noModel}, nil)
	if len(r.Messages) != 0 {
		t.Fatalf("messages = %+v", r.Messages)
	}
	if len(r.Entries) != 3 || r.Entries[0].Type != "user" || r.Entries[1].Type != "assistant" {
		t.Fatalf("entries = %+v", r.Entries)
	}
}

func TestAgentsviewChildrenCountOnce(t *testing.T) {
	own := []agentsview.Message{avMsg(1, time.Minute, "main-model", 1, 5)}
	child := []agentsview.Message{avMsg(2, 2*time.Minute, "child-model", 1, 900)}
	dup := avMsg(1, time.Minute, "main-model", 1, 5)
	r := ReadingFromAgentsview(avRoot(), append(own, dup), map[string][]agentsview.Message{"codex:c1": child})
	if len(r.Messages) != 2 {
		t.Fatalf("messages = %+v", r.Messages)
	}
	if r.Messages[0].Sidechain || !r.Messages[1].Sidechain {
		t.Fatalf("sidechain flags = %+v", r.Messages)
	}
	if got := *r.SetupBetween(time.Time{}, time.Time{}).Model; got != "main-model" {
		t.Fatalf("topModel = %q", got)
	}
	if len(r.Entries) != 2 || !r.Entries[1].Sidechain {
		t.Fatalf("entries = %+v", r.Entries)
	}
}

func TestAgentsviewEmptySession(t *testing.T) {
	r := ReadingFromAgentsview(avRoot(), nil, nil)
	if s, e := r.Bounds(); !s.Equal(avT0) || !e.Equal(avT0.Add(time.Hour)) {
		t.Fatalf("bounds = %v %v", s, e)
	}
	root := avRoot()
	root.StartedAt, root.EndedAt = time.Time{}, time.Time{}
	if s, e := ReadingFromAgentsview(root, nil, nil).Bounds(); !s.IsZero() || !e.IsZero() {
		t.Fatalf("bounds = %v %v", s, e)
	}
}

func TestAgentsviewBoundsFromMessages(t *testing.T) {
	own := []agentsview.Message{avMsg(1, 5*time.Minute, "m", 1, 1), avMsg(2, time.Minute, "m", 1, 1)}
	s, e := ReadingFromAgentsview(avRoot(), own, nil).Bounds()
	if !s.Equal(avT0.Add(time.Minute)) || !e.Equal(avT0.Add(5*time.Minute)) {
		t.Fatalf("bounds = %v %v", s, e)
	}
}

func TestAgentsviewOpenCodeNoEffortNoBranch(t *testing.T) {
	root := avRoot()
	root.Agent, root.GitBranch = "opencode", ""
	r := ReadingFromAgentsview(root, []agentsview.Message{avMsg(1, time.Minute, "m", 1, 1)}, nil)
	if s := r.SetupBetween(time.Time{}, time.Time{}); s.Effort != nil {
		t.Fatalf("effort = %v", *s.Effort)
	}
	if l := r.Lines(); len(l) != 1 || l[0].Branch != "" {
		t.Fatalf("lines = %+v", l)
	}
	if r.Harness != "opencode" {
		t.Fatalf("harness = %q", r.Harness)
	}
}

func TestAgentsviewEffortFromMessage(t *testing.T) {
	m := avMsg(1, time.Minute, "m", 1, 1)
	m.ReasoningEffort = "high"
	s := ReadingFromAgentsview(avRoot(), []agentsview.Message{m}, nil).SetupBetween(time.Time{}, time.Time{})
	if s.Effort == nil || *s.Effort != "high" {
		t.Fatalf("effort = %v", s.Effort)
	}
}

func TestAgentsviewNoSkillNoQuestions(t *testing.T) {
	m := avMsg(1, time.Minute, "m", 1, 1)
	m.ToolCalls = []agentsview.ToolCall{{ToolName: "Skill", SkillName: "superpowers:executing-plans"}}
	r := ReadingFromAgentsview(avRoot(), []agentsview.Message{m}, nil)
	s := r.SetupBetween(time.Time{}, time.Time{})
	if s.SkillsHash != nil || s.Lane != nil || len(r.Questions()) != 0 {
		t.Fatalf("setup = %+v questions = %+v", s, r.Questions())
	}
}

func TestAgentsviewWrittenFiles(t *testing.T) {
	call := func(tool, in string) agentsview.ToolCall {
		return agentsview.ToolCall{ToolName: tool, InputJSON: json.RawMessage(in)}
	}
	m := avMsg(1, time.Minute, "m", 1, 1)
	m.ToolCalls = []agentsview.ToolCall{
		call("Write", `{"file_path":"a.go"}`), call("edit", `{"path":"b.go"}`),
		call("apply_patch", `{"path":"c.go"}`), call("Read", `{"file_path":"no.go"}`),
		call("Write", `not json`), call("Write", ``),
	}
	var got []string
	for _, w := range ReadingFromAgentsview(avRoot(), []agentsview.Message{m}, nil).WrittenFiles() {
		got = append(got, w.Path)
	}
	if want := []string{"a.go", "b.go", "c.go"}; !slices.Equal(got, want) {
		t.Fatalf("written = %v", got)
	}
}

func TestChildrenOfTransitive(t *testing.T) {
	all := []agentsview.Session{
		{ID: "r"}, {ID: "c1", ParentID: "r"}, {ID: "g1", ParentID: "c1"},
		{ID: "other", ParentID: "x"}, {ID: "c2", ParentID: "r"}, {ID: "loop", ParentID: "loop"},
	}
	var ids []string
	for _, s := range ChildrenOf(all, "r") {
		ids = append(ids, s.ID)
	}
	if want := []string{"c1", "g1", "c2"}; !slices.Equal(ids, want) {
		t.Fatalf("children = %v", ids)
	}
	if got := ChildrenOf(all, "none"); len(got) != 0 {
		t.Fatalf("children = %v", got)
	}
}

// Message.ID is unique within a session only (the PostgreSQL store uses the ordinal), so a
// child whose IDs equal the root's must still count.
func TestAgentsviewChildIDsCollidingWithRootCountOnce(t *testing.T) {
	own := []agentsview.Message{avMsg(1, time.Minute, "main-model", 1, 5), avMsg(2, 2*time.Minute, "main-model", 1, 6)}
	child := []agentsview.Message{avMsg(1, 3*time.Minute, "child-model", 1, 900), avMsg(2, 4*time.Minute, "child-model", 1, 800)}
	child[1].ToolCalls = []agentsview.ToolCall{{ToolName: "Write", InputJSON: []byte(`{"file_path":"a.go"}`)}}
	r := ReadingFromAgentsview(avRoot(), own, map[string][]agentsview.Message{"codex:c1": child})
	if len(r.Messages) != 4 || len(r.Entries) != 4 {
		t.Fatalf("messages = %+v entries = %+v", r.Messages, r.Entries)
	}
	var out int64
	for _, m := range r.Messages {
		out += m.Tokens.Output
	}
	if out != 5+6+900+800 {
		t.Fatalf("output tokens = %d", out)
	}
	if len(r.Entries[3].Writes) != 1 {
		t.Fatalf("child writes = %+v", r.Entries[3].Writes)
	}
}
