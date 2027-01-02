package otel

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// SemconvVersion is the GenAI semantic-convention version the translation is written
// against; one place, pinned. See decision 11 of the plan: fixtures are hand-written, the first live files confirm the shape.
const SemconvVersion = "1.37.0"

// Event is one translated usage record, the unit stored in otel_events.
type Event struct {
	SourceID, Harness, SessionKey, Model, Version, ChainPart string
	At                                                       time.Time
	Tokens                                                   telemetry.Tokens
	Cost                                                     *float64 // reported by the harness; nil when it reports none
	Issue, RunID                                             int
	Repo                                                     string // lighthouse.repo resource attribute; "" when absent
}

const (
	harnessClaudeCode = "claude-code"
	harnessCodex      = "codex"

	attrServiceName    = "service.name"
	attrServiceVersion = "service.version"
	attrEventName      = "event.name"
	attrEventKind      = "event.kind"
	attrModel          = "model"
	attrGenAIModel     = "gen_ai.request.model"
	attrEventSequence  = "event.sequence"
	attrSessionID      = "session.id"
	attrCostUSD        = "cost_usd"
	attrConversationID = "conversation.id"

	eventAPIRequest    = "api_request"
	eventSSE           = "codex.sse_event"
	kindResponseDone   = "response.completed"
	claudeEventPrefix  = "claude_code."
	idSeparator        = ":"
	lighthouseIssue    = "lighthouse.issue"
	lighthouseRunID    = "lighthouse.run_id"
	lighthouseChain    = "lighthouse.chain_part"
	lighthouseRepoAttr = "lighthouse.repo"
)

// outcome is what one log record turns out to be.
type outcome int

const (
	outcomeUsage outcome = iota // carries an event
	outcomeSkip                 // a known record without usage
	outcomeBad                  // unknown, or lacks what the translation needs
)

// knownNonUsage lists, per harness, the event names that are ignored on purpose: they are
// not usage and are no untranslatable record either.
var knownNonUsage = map[string]map[string]bool{
	harnessClaudeCode: {"user_prompt": true, "tool_result": true, "tool_decision": true, "api_error": true, "skill_activated": true},
	harnessCodex: {
		"codex.conversation_starts": true, "codex.api_request": true, "codex.user_prompt": true,
		"codex.tool_decision": true, "codex.tool_result": true,
	},
}

// harnessByService maps the service.name resource attribute to a harness name. Codex 0.180.0
// sets codex_exec for `codex exec`, codex-app-server for its app server (the IDE extensions) and
// codex_cli_rs when nothing else is set.
var harnessByService = map[string]string{
	"claude-code": harnessClaudeCode,
	"codex":       harnessCodex, "codex_cli_rs": harnessCodex, "codex_exec": harnessCodex, "codex-app-server": harnessCodex,
}

// recordTranslators holds the per-harness translation of one log record; a harness that
// is not here is untranslatable.
var recordTranslators = map[string]func(rec logRecord, a attrs, ev *Event) outcome{
	harnessClaudeCode: translateClaudeCode,
	harnessCodex:      translateCodex,
}

// Translate decodes one OTLP/JSON log line (one batch) into events. Untranslatable is the
// number of log records in the line that carried no event of a known harness or lacked the
// fields the translation needs; a line that is not OTLP/JSON at all counts one. `ignoredSignals` is 1 for a line with `resourceMetrics` or `resourceSpans` and no `resourceLogs` (decision 11), never untranslatable.
func Translate(line []byte) (events []Event, untranslatable, ignoredSignals int, err error) {
	var batch otlpBatch
	if json.Unmarshal(line, &batch) != nil {
		return nil, 1, 0, nil
	}
	if len(batch.ResourceLogs) == 0 {
		if len(batch.ResourceMetrics) > 0 || len(batch.ResourceSpans) > 0 {
			return nil, 0, 1, nil
		}
		return nil, 1, 0, nil
	}
	for _, rl := range batch.ResourceLogs {
		ev, bad := translateResource(rl)
		events = append(events, ev...)
		untranslatable += bad
	}
	return events, untranslatable, 0, nil
}

// translateResource translates every log record of one resource.
func translateResource(rl resourceLogs) (events []Event, untranslatable int) {
	res := newAttrs(rl.Resource.Attributes)
	base := Event{
		Version: res.str(attrServiceVersion), ChainPart: res.str(lighthouseChain), Repo: res.str(lighthouseRepoAttr),
		Issue: smallInt(res, lighthouseIssue), RunID: smallInt(res, lighthouseRunID),
	}
	harness := harnessByService[res.str(attrServiceName)]
	translate := recordTranslators[harness]
	for _, sl := range rl.ScopeLogs {
		for _, rec := range sl.LogRecords {
			ev := base
			ev.Harness = harness
			if translate == nil {
				untranslatable++
				continue
			}
			ev.At = recordTime(rec)
			switch translate(rec, newAttrs(rec.Attributes), &ev) {
			case outcomeUsage:
				events = append(events, ev)
			case outcomeBad:
				untranslatable++
			case outcomeSkip:
			}
		}
	}
	return events, untranslatable
}

// smallInt reads a resource attribute as an int; non-numeric or absent is 0.
func smallInt(a attrs, key string) int {
	n, _ := a.int(key)
	if n < math.MinInt32 || n > math.MaxInt32 {
		return 0
	}
	return int(n)
}

// noStamp is the stamp of a record without any time.
const noStamp = "0"

// recordTime is the time of recordStamp in UTC, the zero time when absent.
func recordTime(rec logRecord) time.Time {
	n, err := strconv.ParseInt(recordStamp(rec), 10, 64)
	if err != nil || n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n).UTC()
}

// recordStamp is the record's timeUnixNano as written, or its observedTimeUnixNano when that is
// absent or 0 (Codex sets only the observed time), noStamp without either. It ends every source
// id: two records that share a sequence number or a span stay two events, and a re-read of the
// same record gives the same id.
func recordStamp(rec logRecord) string {
	for _, n := range []json.Number{rec.TimeUnixNano, rec.ObservedTimeUnixNano} {
		if s := n.String(); s != "" && s != noStamp {
			return s
		}
	}
	return noStamp
}

// sourceID joins the parts of a source id.
func sourceID(parts ...string) string { return strings.Join(parts, idSeparator) }

// eventName is the event.name attribute, or the body when that is absent.
func eventName(rec logRecord, a attrs) string {
	if n := a.str(attrEventName); n != "" {
		return n
	}
	if rec.Body.StringValue != nil {
		return *rec.Body.StringValue
	}
	return ""
}

// tokenKeys names the attributes of one harness that hold the token counts.
type tokenKeys struct{ input, output, cacheRead, cacheWrite string }

var (
	claudeTokenKeys = tokenKeys{"input_tokens", "output_tokens", "cache_read_tokens", "cache_creation_tokens"}
	codexTokenKeys  = tokenKeys{"input_token_count", "output_token_count", "cached_token_count", "cache_write_token_count"}
	// codexGenAITokenKeys is the fallback: Codex 0.180.0 sets these names on trace spans only.
	codexGenAITokenKeys = tokenKeys{"gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens", "gen_ai.usage.cache_read.input_tokens", ""}
)

// in reports whether the attributes hold an input or output count under these keys.
func (k tokenKeys) in(a attrs) bool {
	_, input := a.int(k.input)
	_, output := a.int(k.output)
	return input || output
}

// ReadLogAttributes lists every log-record attribute the translation reads. The collector
// configuration must keep each of them (an allowlist); a key read in the code belongs here.
var ReadLogAttributes = []string{
	attrEventName, attrEventSequence, attrSessionID, attrModel, attrEventKind, attrCostUSD, attrConversationID, attrGenAIModel,
	claudeTokenKeys.input, claudeTokenKeys.output, claudeTokenKeys.cacheRead, claudeTokenKeys.cacheWrite,
	codexTokenKeys.input, codexTokenKeys.output, codexTokenKeys.cacheRead, codexTokenKeys.cacheWrite,
	codexGenAITokenKeys.input, codexGenAITokenKeys.output, codexGenAITokenKeys.cacheRead,
}

// ReadResourceAttributes lists every resource attribute the translation reads.
var ReadResourceAttributes = []string{
	attrServiceName, attrServiceVersion, lighthouseChain, lighthouseRepoAttr, lighthouseIssue, lighthouseRunID,
}

// readTokens fills the token counts from the attributes; an empty key is skipped.
func readTokens(a attrs, k tokenKeys) telemetry.Tokens {
	var t telemetry.Tokens
	for _, f := range []struct {
		key string
		dst *int64
	}{{k.input, &t.Input}, {k.output, &t.Output}, {k.cacheRead, &t.CacheRead}, {k.cacheWrite, &t.CacheWrite5m}} {
		if f.key != "" {
			*f.dst, _ = a.int(f.key)
		}
	}
	return t
}

// translateClaudeCode handles a record of the claude-code harness.
func translateClaudeCode(rec logRecord, a attrs, ev *Event) outcome {
	name := strings.TrimPrefix(eventName(rec, a), claudeEventPrefix)
	if knownNonUsage[harnessClaudeCode][name] {
		return outcomeSkip
	}
	seq, hasSeq := a.int(attrEventSequence)
	ev.SessionKey, ev.Model = a.str(attrSessionID), a.str(attrModel)
	if name != eventAPIRequest || ev.SessionKey == "" || ev.Model == "" || !hasSeq {
		return outcomeBad
	}
	ev.SourceID = sourceID(harnessClaudeCode, ev.SessionKey, strconv.FormatInt(seq, 10), recordStamp(rec))
	ev.Tokens = readTokens(a, claudeTokenKeys)
	if c, ok := a.float(attrCostUSD); ok {
		ev.Cost = &c
	}
	return outcomeUsage
}

// codexUsageKeys picks the token names the record uses, the Codex names before the GenAI names;
// false when it holds neither.
func codexUsageKeys(a attrs) (tokenKeys, bool) {
	if codexTokenKeys.in(a) {
		return codexTokenKeys, true
	}
	return codexGenAITokenKeys, codexGenAITokenKeys.in(a)
}

// codexModel reads the GenAI model name, else the plain model attribute.
func codexModel(a attrs) string {
	if m := a.str(attrGenAIModel); m != "" {
		return m
	}
	return a.str(attrModel)
}

// translateCodex handles a record of the codex harness; only response.completed with a token
// count carries usage. Codex also logs response.completed with only duration_ms (the SSE
// transport) or only error.message (a failure): counting those would store a measured zero.
func translateCodex(rec logRecord, a attrs, ev *Event) outcome {
	name := eventName(rec, a)
	if knownNonUsage[harnessCodex][name] {
		return outcomeSkip
	}
	if name != eventSSE {
		return outcomeBad
	}
	if a.str(attrEventKind) != kindResponseDone {
		return outcomeSkip
	}
	keys, ok := codexUsageKeys(a)
	if !ok {
		return outcomeSkip
	}
	ev.SessionKey = a.str(attrConversationID)
	ev.Model = codexModel(a)
	stamp := recordStamp(rec)
	if ev.SessionKey == "" || ev.Model == "" || (rec.SpanID == "" && stamp == noStamp) {
		return outcomeBad
	}
	ev.SourceID = sourceID(harnessCodex, ev.SessionKey, stamp)
	if rec.SpanID != "" {
		ev.SourceID = sourceID(harnessCodex, ev.SessionKey, rec.SpanID, stamp)
	}
	ev.Tokens = readTokens(a, keys)
	// OpenAI counts cache reads and cache writes inside the input tokens (input_tokens_details);
	// the price table charges each separately, so take both out of the input.
	ev.Tokens.Input = max(ev.Tokens.Input-ev.Tokens.CacheRead-ev.Tokens.CacheWrite5m, 0)
	return outcomeUsage
}
