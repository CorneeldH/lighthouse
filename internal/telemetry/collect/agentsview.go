package collect

import (
	"cmp"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/agentsview"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

// writeTools are the lower-cased names of tool calls that write a file. A tool whose input is
// not a JSON object with a file_path or path (an apply_patch with a raw patch text) yields none.
var writeTools = map[string]bool{
	"write": true, "edit": true, "multiedit": true, "apply_patch": true,
	"write_file": true, "edit_file": true, "str_replace_editor": true,
}

// ChildrenOf lists the sessions below root (an agentsview session id), transitively through
// ParentID, in list order with every session after its parent. root itself is not included.
func ChildrenOf(all []agentsview.Session, root string) []agentsview.Session {
	var out []agentsview.Session
	seen := map[string]bool{root: true}
	var walk func(parent string)
	walk = func(parent string) {
		for _, s := range all {
			if s.ParentID != parent || seen[s.ID] {
				continue
			}
			seen[s.ID] = true
			out = append(out, s)
			walk(s.ID)
		}
	}
	walk(root)
	return out
}

// ReadingFromAgentsview turns the root session, its own messages and the messages of its child
// sessions (keyed by child session id) into a reading. Child messages count once, in the root,
// as sidechain. A message seen twice in one session (same non-zero ID) is taken once; IDs are only unique per session. It is a pure function.
//
// An assistant message with a model and tokens becomes a usage message; every message becomes
// an entry. Skill and Asks stay empty: the lane, skills hash and questions are unknown for
// Codex and OpenCode.
func ReadingFromAgentsview(root agentsview.Session, own []agentsview.Message, children map[string][]agentsview.Message) reading.Reading {
	r := reading.Reading{Harness: strings.ToLower(strings.TrimSpace(root.Agent))}
	type key struct {
		session string
		id      int64
	}
	seen := map[key]bool{}
	add := func(session string, msgs []agentsview.Message, child bool) {
		for _, m := range msgs {
			// Message.ID is unique within one session only, so dedupe per session.
			k := key{session, m.ID}
			if m.ID != 0 && seen[k] {
				continue
			}
			seen[k] = true
			addMessage(&r, root, m, child)
		}
	}
	add(root.ID, own, false)
	ids := make([]string, 0, len(children))
	for id := range children {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		add(id, children[id], true)
	}
	r.Started, r.Ended = boundsOf(r.Entries, root)
	return r
}

// boundsOf is the first and last message time, else the session's own start and end.
func boundsOf(entries []reading.Entry, root agentsview.Session) (started, ended time.Time) {
	for _, e := range entries {
		if e.At.IsZero() {
			continue
		}
		if started.IsZero() || e.At.Before(started) {
			started = e.At
		}
		if e.At.After(ended) {
			ended = e.At
		}
	}
	if started.IsZero() {
		return root.StartedAt, root.EndedAt
	}
	return started, ended
}

func hasUsage(m agentsview.Message) bool {
	return m.Role == "assistant" && m.Model != "" &&
		(m.InputTokens != 0 || m.OutputTokens != 0 || m.CacheReadTokens != 0 || m.CacheCreationTokens != 0)
}

func addMessage(r *reading.Reading, root agentsview.Session, m agentsview.Message, child bool) {
	side := child || m.IsSidechain
	r.Entries = append(r.Entries, reading.Entry{
		At: m.Timestamp, Type: m.Role, Sidechain: side, Effort: m.ReasoningEffort,
		Version: root.SourceVersion, Branch: root.GitBranch, Writes: writesOf(m.ToolCalls),
	})
	if hasUsage(m) {
		r.Messages = append(r.Messages, reading.Message{
			At: m.Timestamp, Model: m.Model, Sidechain: side,
			Tokens: telemetry.Tokens{
				Input: m.InputTokens, Output: m.OutputTokens,
				CacheRead: m.CacheReadTokens, CacheWrite5m: m.CacheCreationTokens,
			},
		})
	}
}

func writesOf(calls []agentsview.ToolCall) []string {
	var out []string
	for _, c := range calls {
		if !writeTools[strings.ToLower(c.ToolName)] {
			continue
		}
		var in struct {
			FilePath string `json:"file_path"`
			Path     string `json:"path"`
		}
		if json.Unmarshal(c.InputJSON, &in) != nil {
			continue
		}
		if p := cmp.Or(in.FilePath, in.Path); p != "" {
			out = append(out, p)
		}
	}
	return out
}
