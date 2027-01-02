// Package reading holds the source-neutral shape of one session as collect reads it:
// entries, messages and the folds over them (usage, set-up, lines, written files,
// questions). A parser or an adapter fills a Reading; nothing here knows a source.
package reading

import (
	"sort"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// Estimate prices one message; tests replace it with a fixed table.
var Estimate = telemetry.Estimate

// Entry is one parsed user or assistant line. It carries only what is needed
// later; no transcript text is kept.
type Entry struct {
	At        time.Time
	Type      string
	Sidechain bool
	Agent     string // subagent file name without extension ("agent-x"); "" for the main file
	Prompt    bool   // a real user prompt: not a tool result, skill body, meta line or machine notice
	SessionID string
	Effort    string // top-level "effort" of an assistant line
	Version   string // harness version of the line
	Skill     *SkillLoad
	Branch    string   // gitBranch of the line
	Issue     int      // issue number from skill or command arguments; 0 is none
	Writes    []string // file_path of Write and Edit tool uses
	Asks      []string // ids of AskUserQuestion tool uses
	Results   []string // tool_use_ids of tool results
	Signals   ScopeSignals
}

// ScopeSignals are counts of scope-drift signs on a line or a session; no text is kept.
type ScopeSignals struct {
	Handoffs    int // lighthouse-write-handoff skill uses
	NewIssues   int // issue create commands
	IgnoreMarks int // text blocks that call a failure pre-existing or unrelated
}

// Message is one unique API message (by message.id, else requestId, else line).
type Message struct {
	At        time.Time // first timestamp seen for the message
	Model     string
	Tokens    telemetry.Tokens
	Sidechain bool
	Cost      *float64 // cost the harness itself reports; nil when it reports none
	ChainPart string   // chain part the message ran in; "" outside a chain part or unknown
	Skill     string   // name of the skill window the message ran in; "" is none
	Agent     string   // subagent file name without extension; "" for the main file
}

// Reading is the parsed content of one session's source. Harness names the
// harness that produced it ("claude-code" from the transcript parser).
type Reading struct {
	Entries  []Entry
	Messages []Message
	Started  time.Time
	Ended    time.Time
	Harness  string
}

// Bounds are the first and last timestamp, also for unordered lines.
func (r Reading) Bounds() (started, ended time.Time) { return r.Started, r.Ended }

// Lines gives the branch and issue number of every parsed line.
func (r Reading) Lines() []telemetry.Line {
	out := make([]telemetry.Line, len(r.Entries))
	for i, e := range r.Entries {
		out[i] = telemetry.Line{Branch: e.Branch, Issue: e.Issue}
	}
	return out
}

// WrittenFile is a file a Write or Edit tool use targeted; no content.
type WrittenFile struct {
	Path string
	At   time.Time
}

// WrittenFiles lists the Write and Edit targets in chronological order.
func (r Reading) WrittenFiles() []WrittenFile {
	var out []WrittenFile
	for _, e := range r.Entries {
		for _, p := range e.Writes {
			out = append(out, WrittenFile{Path: p, At: e.At})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// Question is one AskUserQuestion tool use; Answered is nil until a tool
// result with the same id arrives.
type Question struct {
	ToolUseID string
	Asked     time.Time
	Answered  *time.Time
}

// Questions lists the AskUserQuestion tool uses in order of appearance, each
// paired with the first tool result that carries its id.
func (r Reading) Questions() []Question {
	var out []Question
	at := map[string]int{}
	for _, e := range r.Entries {
		for _, id := range e.Asks {
			if _, dup := at[id]; !dup {
				at[id] = len(out)
				out = append(out, Question{ToolUseID: id, Asked: e.At})
			}
		}
		for _, id := range e.Results {
			if i, ok := at[id]; ok && out[i].Answered == nil {
				t := e.At
				out[i].Answered = &t
			}
		}
	}
	return out
}

// ScopeSignals sums the signals of all entries.
func (r Reading) ScopeSignals() ScopeSignals {
	var s ScopeSignals
	for _, e := range r.Entries {
		s.Handoffs += e.Signals.Handoffs
		s.NewIssues += e.Signals.NewIssues
		s.IgnoreMarks += e.Signals.IgnoreMarks
	}
	return s
}
