package agentsview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The Session API shapes below come from the upstream OpenAPI document
// (openapi.yaml in https://github.com/kenn-io/agentsview, v0.51.0, api_version 57), issue #793.
const (
	// VersionPath answers a VersionInfo object; its `api_version` integer is the API version.
	// `/api/ping` carries only the string `version`, no `api_version`.
	VersionPath = "/api/v1/version"
	// MinAPIVersion is the oldest api_version that has every parameter the client sends
	// (include_one_shot, include_automated, include_children, flat, active_since, cursor,
	// messages from/limit). Verified against api_version 57 (agentsview v0.51.0, the upstream
	// source read for this client); the spec measured api_version 69 on v0.52.0, which is not
	// needed. A newer version only adds fields.
	MinAPIVersion = 57

	sessionsPath  = "/api/v1/sessions"
	sessionsLimit = 500  // the server maximum
	messagesLimit = 1000 // the server maximum
	maxBody       = 64 << 20
)

// State is what Ping learns about the server.
type State int

// The states of Ping.
const (
	StateOK State = iota
	StateUnreachable
	StateAuthRequired
	StateTooOld
)

// ErrUnavailable marks a network error, a 5xx or an answer that is not agentsview: the caller
// reads it as StateUnreachable.
var ErrUnavailable = errors.New("agentsview unavailable")

// ErrAuthRequired marks a 401: the caller reads it as StateAuthRequired.
var ErrAuthRequired = errors.New("agentsview requires authentication")

// StatusError is a response status other than 200, 401 and 5xx (for example a 404 or a 400 on a
// parameter a future server rejects).
type StatusError struct {
	Path string
	Code int
}

func (e *StatusError) Error() string { return fmt.Sprintf("agentsview %s: HTTP %d", e.Path, e.Code) }

// Client reads the agentsview Session API. It never retries; the deadline is the context's.
//
// Error contract: Sessions and Messages return an error for any failure (ErrUnavailable,
// ErrAuthRequired, *StatusError, a decoding error). The caller treats every one as "note a
// reason and continue", never as a reason to abort the pass.
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// Session is one agentsview session, reduced to what lighthouse reads.
type Session struct {
	ID, SourceSessionID, Agent, SourceVersion, GitBranch, Cwd string
	StartedAt, EndedAt                                        time.Time
	ParentID                                                  string
	// HealthGrade is the session health grade ("" when agentsview has not graded the session);
	// HealthScore is its number. SignalsPendingSince is set while agentsview has not finished
	// computing the signals of the session.
	HealthGrade         string
	HealthScore         *int
	SignalsPendingSince string
	Friction            Friction
}

// Friction holds the friction counters of a session (schema DbSession, api_version 57).
type Friction struct {
	ToolFailures, ToolRetries, EditChurn, Compactions, MidTaskCompactions, FailureStreak int
}

// FrictionCount is one friction kind with its count.
type FrictionCount struct {
	Kind string
	N    int
}

// Counts lists all six friction kinds in a fixed order, zero counts included.
func (f Friction) Counts() []FrictionCount {
	return []FrictionCount{
		{"tool_failure", f.ToolFailures}, {"tool_retry", f.ToolRetries}, {"edit_churn", f.EditChurn},
		{"compaction", f.Compactions}, {"mid_task_compaction", f.MidTaskCompactions},
		{"failure_streak", f.FailureStreak},
	}
}

// Message is one agentsview message. ID and Ordinal are unique within a session. The messages
// of a session do not contain the messages of its child sessions (those are sessions of their
// own, linked by ParentID); IsSidechain marks messages of a side thread inside one transcript.
type Message struct {
	ID, Ordinal                                                     int64
	Role, Model, ReasoningEffort                                    string
	Timestamp                                                       time.Time
	InputTokens, OutputTokens, CacheReadTokens, CacheCreationTokens int64
	IsSidechain                                                     bool
	ToolCalls                                                       []ToolCall
}

// ToolCall is one tool call of a message; InputJSON is the (secret-masked) input as JSON.
type ToolCall struct {
	ToolName          string
	InputJSON         json.RawMessage
	SkillName         string
	SubagentSessionID string
}

type apiSession struct {
	ID              string  `json:"id"`
	SourceSessionID string  `json:"source_session_id"`
	Agent           string  `json:"agent"`
	SourceVersion   string  `json:"source_version"`
	GitBranch       string  `json:"git_branch"`
	Cwd             string  `json:"cwd"`
	StartedAt       *string `json:"started_at"`
	EndedAt         *string `json:"ended_at"`
	ParentID        string  `json:"parent_session_id"`

	HealthGrade         string `json:"health_grade"`
	HealthScore         *int   `json:"health_score"`
	SignalsPendingSince string `json:"signals_pending_since"`
	ToolFailures        int    `json:"tool_failure_signal_count"`
	ToolRetries         int    `json:"tool_retry_count"`
	EditChurn           int    `json:"edit_churn_count"`
	Compactions         int    `json:"compaction_count"`
	MidTaskCompactions  int    `json:"mid_task_compaction_count"`
	FailureStreak       int    `json:"final_failure_streak"`
}

type apiSessionList struct {
	Sessions   []apiSession `json:"sessions"`
	NextCursor string       `json:"next_cursor"`
}

type apiToolCall struct {
	ToolName          string `json:"tool_name"`
	InputJSON         string `json:"input_json"`
	SkillName         string `json:"skill_name"`
	SubagentSessionID string `json:"subagent_session_id"`
}

type apiMessage struct {
	ID              int64           `json:"id"`
	Ordinal         int64           `json:"ordinal"`
	Role            string          `json:"role"`
	Model           string          `json:"model"`
	ReasoningEffort string          `json:"reasoning_effort"`
	Timestamp       string          `json:"timestamp"`
	OutputTokens    json.RawMessage `json:"output_tokens"`
	// TokenUsage is typed `{}` in the OpenAPI document. The Claude-style keys read below
	// (input_tokens, cache_read_input_tokens, ...) are verified for Claude only; for Codex and
	// OpenCode they are an assumption. Anything else decodes to zero tokens, never an error.
	TokenUsage  json.RawMessage `json:"token_usage"`
	IsSidechain bool            `json:"is_sidechain"`
	ToolCalls   []apiToolCall   `json:"tool_calls"`
}

type apiMessageList struct {
	Messages    []apiMessage `json:"messages"`
	LastOrdinal int64        `json:"last_ordinal"`
}

func (c Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

// get fetches path with query and returns the body. Errors wrap ErrUnavailable (network, 5xx,
// the server went away) or ErrAuthRequired (401); other statuses are plain errors.
func (c Client) get(ctx context.Context, path string, q url.Values) ([]byte, error) {
	u := strings.TrimRight(c.BaseURL, "/") + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, ErrAuthRequired
	case resp.StatusCode >= 500:
		return nil, fmt.Errorf("%w: %s", ErrUnavailable, resp.Status)
	case resp.StatusCode != http.StatusOK:
		return nil, &StatusError{Path: path, Code: resp.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return body, nil
}

// Ping reports the state of the server: unreachable, authentication required, too old
// (api_version below MinAPIVersion, from VersionPath) or ok. The error explains a state other
// than StateOK.
func (c Client) Ping(ctx context.Context) (State, error) {
	if err := c.checkService(ctx); err != nil {
		return stateOf(err), err
	}
	v, err := c.apiVersion(ctx)
	var se *StatusError
	if errors.As(err, &se) && se.Code == http.StatusNotFound {
		return StateTooOld, err // an old server has no version endpoint
	}
	if err != nil {
		return stateOf(err), err
	}
	if v < MinAPIVersion {
		return StateTooOld, fmt.Errorf("agentsview api_version %d is below %d", v, MinAPIVersion)
	}
	return StateOK, nil
}

func (c Client) checkService(ctx context.Context) error {
	body, err := c.get(ctx, ProbePath, nil)
	if err != nil {
		return err
	}
	var ping struct {
		Service string `json:"service"`
	}
	if json.Unmarshal(body, &ping) != nil || ping.Service != Marker {
		return fmt.Errorf("%w: not agentsview", ErrUnavailable)
	}
	return nil
}

func (c Client) apiVersion(ctx context.Context) (int, error) {
	body, err := c.get(ctx, VersionPath, nil)
	if err != nil {
		return 0, err
	}
	var v struct {
		APIVersion int `json:"api_version"`
	}
	if err := json.Unmarshal(body, &v); err != nil {
		return 0, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return v.APIVersion, nil
}

func stateOf(err error) State {
	if errors.Is(err, ErrAuthRequired) {
		return StateAuthRequired
	}
	return StateUnreachable
}

// Sessions lists the sessions of the given agents, one-shot, automated and child sessions
// included. A non-zero since becomes the server filter `active_since` (sessions active on or
// after that instant); a zero since sends no filter. The server takes one agent per request, so
// each agent is listed on its own, all pages, and a session in the answer whose agent is not in
// agents is dropped. A session seen twice (the list moved between pages) is returned once, at
// its first position.
func (c Client) Sessions(ctx context.Context, agents []string, since time.Time) ([]Session, error) {
	var out []Session
	seen := map[string]bool{}
	for _, agent := range agents {
		pages, err := c.sessionsOf(ctx, agent, since)
		if err != nil {
			return nil, err
		}
		for _, s := range pages {
			if s.Agent != agent || seen[s.ID] {
				continue
			}
			seen[s.ID] = true
			out = append(out, s)
		}
	}
	return out, nil
}

func (c Client) sessionsOf(ctx context.Context, agent string, since time.Time) ([]Session, error) {
	q := url.Values{
		"agent":             {agent},
		"include_one_shot":  {"true"},
		"include_automated": {"true"},
		"include_children":  {"true"},
		"flat":              {"true"},
		"limit":             {strconv.Itoa(sessionsLimit)},
	}
	if !since.IsZero() {
		q.Set("active_since", since.UTC().Format(time.RFC3339))
	}
	var out []Session
	for seenCursors := map[string]bool{}; ; {
		list, err := c.sessionPage(ctx, q)
		if err != nil {
			return nil, err
		}
		for _, s := range list.Sessions {
			out = append(out, s.session())
		}
		if list.NextCursor == "" || seenCursors[list.NextCursor] {
			return out, nil
		}
		seenCursors[list.NextCursor] = true
		q.Set("cursor", list.NextCursor)
	}
}

func (c Client) sessionPage(ctx context.Context, q url.Values) (apiSessionList, error) {
	var list apiSessionList
	body, err := c.get(ctx, sessionsPath, q)
	if err != nil {
		return list, err
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return list, fmt.Errorf("agentsview sessions: %w", err)
	}
	return list, nil
}

func (s apiSession) session() Session {
	return Session{
		ID: s.ID, SourceSessionID: s.SourceSessionID, Agent: s.Agent, SourceVersion: s.SourceVersion,
		GitBranch: s.GitBranch, Cwd: s.Cwd, ParentID: s.ParentID,
		StartedAt: parseTime(s.StartedAt), EndedAt: parseTime(s.EndedAt),
		HealthGrade: s.HealthGrade, HealthScore: s.HealthScore, SignalsPendingSince: s.SignalsPendingSince,
		Friction: Friction{ToolFailures: s.ToolFailures, ToolRetries: s.ToolRetries, EditChurn: s.EditChurn,
			Compactions: s.Compactions, MidTaskCompactions: s.MidTaskCompactions, FailureStreak: s.FailureStreak},
	}
}

func parseTime(s *string) time.Time {
	if s == nil {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, *s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Messages lists all messages of session id (the agentsview id), in ordinal order, all pages.
// It pages by ordinal (`from`), so a message appended while reading is picked up and none is
// returned twice.
func (c Client) Messages(ctx context.Context, id string) ([]Message, error) {
	path := sessionsPath + "/" + url.PathEscape(id) + "/messages"
	var out []Message
	for from := int64(0); ; {
		q := url.Values{
			"direction": {"asc"},
			"from":      {strconv.FormatInt(from, 10)},
			"limit":     {strconv.Itoa(messagesLimit)},
		}
		list, err := c.messagePage(ctx, path, q)
		if err != nil {
			return nil, err
		}
		next := from
		for _, m := range list.Messages {
			if m.Ordinal < from {
				continue
			}
			out = append(out, m.message())
			next = max(next, m.Ordinal+1)
		}
		if next == from {
			return out, nil
		}
		from = next
	}
}

func (c Client) messagePage(ctx context.Context, path string, q url.Values) (apiMessageList, error) {
	var list apiMessageList
	body, err := c.get(ctx, path, q)
	if err != nil {
		return list, err
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return list, fmt.Errorf("agentsview messages: %w", err)
	}
	return list, nil
}

// number reads a JSON integer; anything else (absent, string, array) is 0.
func number(raw json.RawMessage) int64 {
	var n int64
	if json.Unmarshal(raw, &n) != nil {
		return 0
	}
	return n
}

// usageOf reads the token counts of a token_usage value; a non-object gives all zeros.
func usageOf(raw json.RawMessage) map[string]json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

func (m apiMessage) message() Message {
	u := usageOf(m.TokenUsage)
	out := Message{
		ID: m.ID, Ordinal: m.Ordinal, Role: m.Role, Model: m.Model, ReasoningEffort: m.ReasoningEffort,
		Timestamp:   parseTime(&m.Timestamp),
		InputTokens: number(u["input_tokens"]), CacheReadTokens: number(u["cache_read_input_tokens"]),
		CacheCreationTokens: number(u["cache_creation_input_tokens"]),
		OutputTokens:        max(number(m.OutputTokens), number(u["output_tokens"])),
		IsSidechain:         m.IsSidechain,
	}
	for _, tc := range m.ToolCalls {
		call := ToolCall{ToolName: tc.ToolName, SkillName: tc.SkillName, SubagentSessionID: tc.SubagentSessionID}
		if tc.InputJSON != "" {
			call.InputJSON = json.RawMessage(tc.InputJSON)
		}
		out.ToolCalls = append(out.ToolCalls, call)
	}
	return out
}
