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

// harnessByService maps the service.name resource attribute to a harness name.
var harnessByService = map[string]string{
	"claude-code": harnessClaudeCode, "codex": harnessCodex, "codex_cli_rs": harnessCodex,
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

// recordTime is the record's timestamp in UTC, the zero time when absent.
func recordTime(rec logRecord) time.Time {
	n, err := rec.TimeUnixNano.Int64()
	if err != nil || n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n).UTC()
}

// recordStamp is the record's timeUnixNano as written, "0" when absent. It ends every source id:
// two records that share a sequence number or a span stay two events, and a re-read of the
// same record gives the same id.
func recordStamp(rec logRecord) string {
	if s := rec.TimeUnixNano.String(); s != "" {
		return s
	}
	return "0"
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
	codexTokenKeys  = tokenKeys{"gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens", "gen_ai.usage.cache_read.input_tokens", ""}
)

// ReadLogAttributes lists every log-record attribute the translation reads. The collector
// configuration keeps exactly these (an allowlist); a key read in the code belongs here.
var ReadLogAttributes = []string{
	attrEventName, attrEventSequence, attrSessionID, attrModel, attrEventKind, attrCostUSD, attrConversationID, attrGenAIModel,
	claudeTokenKeys.input, claudeTokenKeys.output, claudeTokenKeys.cacheRead, claudeTokenKeys.cacheWrite,
	codexTokenKeys.input, codexTokenKeys.output, codexTokenKeys.cacheRead,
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

// translateCodex handles a record of the codex harness; only response.completed carries usage.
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
	ev.SessionKey = a.str(attrConversationID)
	ev.Model = a.str(attrGenAIModel)
	if ev.Model == "" {
		ev.Model = a.str(attrModel)
	}
	stamp := rec.TimeUnixNano.String()
	if ev.SessionKey == "" || ev.Model == "" || (rec.SpanID == "" && stamp == "") {
		return outcomeBad
	}
	ev.SourceID = sourceID(harnessCodex, ev.SessionKey, recordStamp(rec))
	if rec.SpanID != "" {
		ev.SourceID = sourceID(harnessCodex, ev.SessionKey, rec.SpanID, recordStamp(rec))
	}
	ev.Tokens = readTokens(a, codexTokenKeys)
	// OpenAI counts the cached tokens inside input_tokens; the price table charges
	// input and cache read separately, so take the cached part out of the input.
	ev.Tokens.Input = max(ev.Tokens.Input-ev.Tokens.CacheRead, 0)
	return outcomeUsage
}
