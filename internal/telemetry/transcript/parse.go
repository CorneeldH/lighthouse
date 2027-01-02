// Package transcript parses Claude Code session transcripts (JSONL) into
// de-duplicated per-message token usage. It is pure: no files, no database.
//
// The parser is frozen (#793) for new harnesses: Codex and OpenCode are read through agentsview,
// not here. Bugs in the Claude Code format stay fixed. There are two deliberate extensions, and
// neither keeps text: the scope-drift counts (#855), Entry.Signals, and the per-message skill mark
// (#1265), Message.Skill, Message.Agent and Entry.Prompt, names only. The decision is in
// telemetry-bronnen.md (architectuurdocs).
package transcript

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

// File is one transcript file. Name is relative, with slashes;
// "<session>/subagents/..." is a sidechain.
type File struct {
	Name string
	R    io.Reader
}

// builder fills a reading.Reading while the files are parsed; it also holds the
// state only the Claude Code format needs.
type builder struct {
	reading.Reading
	session string
	pending []string // skill names announced but not yet loaded
}

type usageJSON struct {
	Input         int64 `json:"input_tokens"`
	Output        int64 `json:"output_tokens"`
	CacheRead     int64 `json:"cache_read_input_tokens"`
	CacheCreation int64 `json:"cache_creation_input_tokens"`
	Split         *struct {
		M5 int64 `json:"ephemeral_5m_input_tokens"`
		H1 int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
}

type lineJSON struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	SessionID string `json:"sessionId"`
	RequestID string `json:"requestId"`
	Sidechain bool   `json:"isSidechain"`
	Effort    string `json:"effort"`
	Version   string `json:"version"`
	GitBranch string `json:"gitBranch"`
	IsMeta    bool   `json:"isMeta"`
	Origin    *struct {
		Kind string `json:"kind"`
	} `json:"origin"`
	Message *msgJSON `json:"message"`
}

type msgJSON struct {
	ID    string     `json:"id"`
	Model string     `json:"model"`
	Usage *usageJSON `json:"usage"`
	// Content is a string (user) or a list of blocks; see contentBlocks.
	Content json.RawMessage `json:"content"`
}

func (u usageJSON) tokens() telemetry.Tokens {
	t := telemetry.Tokens{Input: u.Input, Output: u.Output, CacheRead: u.CacheRead}
	if u.Split != nil && (u.Split.M5 != 0 || u.Split.H1 != 0) {
		t.CacheWrite5m, t.CacheWrite1h = u.Split.M5, u.Split.H1
	} else {
		t.CacheWrite5m = u.CacheCreation
	}
	return t
}

func maxTokens(a, b telemetry.Tokens) telemetry.Tokens {
	m := func(x, y int64) int64 {
		if y > x {
			return y
		}
		return x
	}
	// The cache-write pair is taken whole from the line with the larger total, so a
	// split and an unsplit duplicate never add up to more than one line's total.
	cw := a
	if b.CacheWrite() > a.CacheWrite() {
		cw = b
	}
	return telemetry.Tokens{
		Input: m(a.Input, b.Input), Output: m(a.Output, b.Output), CacheRead: m(a.CacheRead, b.CacheRead),
		CacheWrite5m: cw.CacheWrite5m, CacheWrite1h: cw.CacheWrite1h,
	}
}

// Parse reads all files, skips lines that are not a JSON object (also a
// half-written last line) and counts only user and assistant lines. A message
// seen on several lines or files counts once; its tokens are the per-field
// maximum, since streamed lines of one message may carry partial counts.
func Parse(files []File) (reading.Reading, error) {
	b, err := parse(files)
	if err != nil {
		return reading.Reading{}, err
	}
	return b.Reading, nil
}

func parse(files []File) (builder, error) {
	r := builder{Reading: reading.Reading{Harness: "claude-code"}}
	index := map[string]int{} // dedupe key -> index in r.Messages
	lineNo := 0
	for _, f := range files {
		sidechain := strings.Contains(f.Name, "/subagents/")
		agent := ""
		if sidechain {
			agent = strings.TrimSuffix(path.Base(f.Name), ".jsonl")
		}
		r.pending = nil // announcements never pair across files
		br := bufio.NewReader(f.R)
		for {
			raw, err := br.ReadString('\n')
			if line := strings.TrimSpace(raw); line != "" {
				lineNo++
				r.addLine(line, f.Name, agent, sidechain, lineNo, index)
			}
			if err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				return builder{}, err
			}
		}
	}
	r.markSkills()
	return r, nil
}

func (r *builder) addLine(line, name, agent string, sidechain bool, lineNo int, index map[string]int) {
	if !strings.HasPrefix(line, "{") {
		return
	}
	var l lineJSON
	if json.Unmarshal([]byte(line), &l) != nil {
		return
	}
	if l.Type != "user" && l.Type != "assistant" {
		return
	}
	at, _ := time.Parse(time.RFC3339Nano, l.Timestamp)
	r.widenBounds(at)
	if r.session == "" && !sidechain {
		r.setSession(l.SessionID, name)
	}
	e := reading.Entry{At: at, Type: l.Type, Sidechain: sidechain || l.Sidechain, Agent: agent, SessionID: l.SessionID, Effort: l.Effort, Version: l.Version}
	if l.Message != nil {
		e.Skill = r.skillOf(l.Type, l.IsMeta, l.Message.Content)
		e.Branch, e.Issue = l.GitBranch, issueOf(l.Type, l.Message.Content)
		e.Writes, e.Asks, e.Results = toolTraffic(l.Message.Content)
		e.Signals = scopeSignals(l.Type, l.Message.Content)
	}
	e.Prompt = isPrompt(&l, e)
	r.Entries = append(r.Entries, e)
	if l.Type != "assistant" || l.Message == nil || l.Message.Usage == nil {
		return
	}
	r.addMessage(&l, at, name, agent, sidechain, lineNo, index)
}

// widenBounds stretches Started and Ended to take in at, when it is set.
func (r *builder) widenBounds(at time.Time) {
	if at.IsZero() {
		return
	}
	if r.Started.IsZero() || at.Before(r.Started) {
		r.Started = at
	}
	if at.After(r.Ended) {
		r.Ended = at
	}
}

// setSession takes the session id of a main-transcript line, or the file
// name when the line has none and the name is no path.
func (r *builder) setSession(sessionID, name string) {
	if sessionID != "" {
		r.session = sessionID
	} else if !strings.Contains(name, "/") {
		r.session = strings.TrimSuffix(name, ".jsonl")
	}
}

// addMessage records the usage of an assistant line, merging it into the
// message with the same dedupe key.
func (r *builder) addMessage(l *lineJSON, at time.Time, name, agent string, sidechain bool, lineNo int, index map[string]int) {
	m := l.Message
	if m.Model == "" || strings.HasPrefix(m.Model, "<") { // "<synthetic>"
		return
	}
	key := "line:" + name + ":" + strconv.Itoa(lineNo)
	if m.ID != "" {
		key = "id:" + m.ID
	} else if l.RequestID != "" {
		key = "req:" + l.RequestID
	}
	tok := m.Usage.tokens()
	if i, ok := index[key]; ok {
		prev := &r.Messages[i]
		prev.Tokens = maxTokens(prev.Tokens, tok)
		if !at.IsZero() && (prev.At.IsZero() || at.Before(prev.At)) {
			prev.At = at
		}
		return
	}
	index[key] = len(r.Messages)
	r.Messages = append(r.Messages, reading.Message{At: at, Model: m.Model, Tokens: tok, Sidechain: sidechain || l.Sidechain, Agent: agent})
}

// SessionKey is the session id of the main transcript ("" when unknown).
func (r builder) SessionKey() string { return r.session }

// isPrompt reports whether a line is a real user prompt: not a tool result, skill body,
// meta line (reminder, local command output) or machine notice (task notification).
func isPrompt(l *lineJSON, e reading.Entry) bool {
	if l.Type != "user" || e.Sidechain || e.Skill != nil || len(e.Results) > 0 || l.IsMeta {
		return false
	}
	return l.Origin == nil || l.Origin.Kind == "" || l.Origin.Kind == "human"
}
