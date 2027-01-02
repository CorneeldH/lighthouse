package otel

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const emailInFixtures = "redacted@example.invalid"

// fixtureLines returns the non-empty lines of testdata/<name>.
func fixtureLines(t *testing.T, name string) [][]byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	for _, l := range bytes.Split(raw, []byte("\n")) {
		if len(bytes.TrimSpace(l)) > 0 {
			out = append(out, l)
		}
	}
	return out
}

// translateFile translates every line and sums the counters.
func translateFile(t *testing.T, name string) (events []Event, untranslatable, ignored int) {
	t.Helper()
	for _, l := range fixtureLines(t, name) {
		ev, u, ig, err := Translate(l)
		if err != nil {
			t.Fatalf("Translate(%s): %v", name, err)
		}
		events = append(events, ev...)
		untranslatable += u
		ignored += ig
	}
	return events, untranslatable, ignored
}

func TestTranslateClaudeCode(t *testing.T) {
	events, untr, ignored := translateFile(t, "claude-code.logs.jsonl")
	if len(events) != 2 || untr != 0 || ignored != 0 {
		t.Fatalf("events=%d untranslatable=%d ignored=%d, want 2 0 0", len(events), untr, ignored)
	}
	cost := 0.0123
	want := Event{
		SourceID: "claude-code:sess-claude-1:1:1766700000000000000", Harness: "claude-code", SessionKey: "sess-claude-1",
		Model: "claude-sonnet-5-5", ChainPart: "plan_review", Repo: "example/repo",
		At:     time.Unix(0, 1766700000000000000).UTC(),
		Tokens: telemetry.Tokens{Input: 100, Output: 50, CacheRead: 20, CacheWrite5m: 10},
		Cost:   &cost, Issue: 7, RunID: 42,
	}
	got := events[0]
	if got.Cost == nil || *got.Cost != cost {
		t.Fatalf("cost = %v, want %v", got.Cost, cost)
	}
	got.Cost = &cost
	if got != want {
		t.Errorf("event 0 = %+v, want %+v", got, want)
	}
	if events[1].SourceID != "claude-code:sess-claude-1:2:1766700001000000000" || events[1].Cost == nil || *events[1].Cost != 0.0456 {
		t.Errorf("event 1 = %+v", events[1])
	}
}

// The Codex fixture has the log shape of Codex 0.180.0 (codex-rs/otel/src/events/session_telemetry.rs):
// service.name codex_exec, *_token_count, only observedTimeUnixNano, no span id, and next to the
// record with tokens a response.completed with only duration_ms and one with only error.message.
func TestTranslateCodex(t *testing.T) {
	events, untr, _ := translateFile(t, "codex.logs.jsonl")
	if len(events) != 1 || untr != 0 {
		t.Fatalf("events=%d untranslatable=%d, want 1 0", len(events), untr)
	}
	want := Event{
		SourceID: "codex:conv-codex-1:1766700003000000000", Harness: "codex", SessionKey: "conv-codex-1",
		Model: "gpt-5-codex", Version: "0.180.0", ChainPart: "plan_review", Repo: "example/repo",
		At:     time.Unix(0, 1766700003000000000).UTC(),
		Tokens: telemetry.Tokens{Input: 200, Output: 90, CacheRead: 40, CacheWrite5m: 60}, Issue: 7, RunID: 42,
	}
	if events[0] != want {
		t.Errorf("event = %+v, want %+v", events[0], want)
	}
}

// codexCompleted is the attribute list of a response.completed record, extra appended.
func codexCompleted(extra ...string) string {
	return strings.Join(append([]string{strAttr("event.name", "codex.sse_event"), strAttr("event.kind", "response.completed"),
		strAttr("conversation.id", "c"), strAttr("model", "m")}, extra...), ",")
}

func strAttr(key, v string) string {
	return `{"key":"` + key + `","value":{"stringValue":"` + v + `"}}`
}

func intAttr(key, v string) string {
	return `{"key":"` + key + `","value":{"intValue":"` + v + `"}}`
}

// logLine is one OTLP line of service holding the given log records.
func logLine(service string, records ...string) []byte {
	return []byte(`{"resourceLogs":[{"resource":{"attributes":[` + strAttr("service.name", service) +
		`]},"scopeLogs":[{"logRecords":[` + strings.Join(records, ",") + `]}]}]}`)
}

func TestTranslateCodexServiceNames(t *testing.T) {
	for _, name := range []string{"codex", "codex_cli_rs", "codex_exec", "codex-app-server"} {
		events, untr, _, err := Translate(usageLine(name, codexCompleted(strAttr("input_token_count", "1")), "100"))
		if err != nil || untr != 0 || len(events) != 1 || events[0].Harness != "codex" {
			t.Errorf("%s: events=%+v untranslatable=%d err=%v, want one codex event", name, events, untr, err)
		}
	}
}

// The SSE transport logs a second response.completed without tokens, and a failed one with an
// error: neither is a measured call of zero tokens, and neither is untranslatable.
func TestTranslateCodexCompletedWithoutTokensIsSkipped(t *testing.T) {
	for _, extra := range []string{strAttr("duration_ms", "12"), strAttr("error.message", "stream closed")} {
		events, untr, _, err := Translate(usageLine("codex_exec", codexCompleted(extra), "100"))
		if err != nil || len(events) != 0 || untr != 0 {
			t.Errorf("%s: events=%+v untranslatable=%d err=%v, want none", extra, events, untr, err)
		}
	}
}

// Without timeUnixNano (absent or 0) the observed time dates the event and ends its source id.
func TestTranslateObservedTimeFallback(t *testing.T) {
	attrs := `"attributes":[` + codexCompleted(strAttr("input_token_count", "1")) + `]}`
	events, untr, _, err := Translate(logLine("codex_exec",
		`{"observedTimeUnixNano":"100",`+attrs,
		`{"timeUnixNano":"0","observedTimeUnixNano":"200",`+attrs,
		`{"timeUnixNano":"300","observedTimeUnixNano":"999",`+attrs,
		`{`+attrs))
	if err != nil || len(events) != 3 || untr != 1 {
		t.Fatalf("events=%+v untranslatable=%d err=%v, want 3 events and 1 without any time", events, untr, err)
	}
	for i, want := range []struct {
		id string
		ns int64
	}{{"codex:c:100", 100}, {"codex:c:200", 200}, {"codex:c:300", 300}} {
		if events[i].SourceID != want.id || events[i].At.UnixNano() != want.ns {
			t.Errorf("event %d = %s at %d, want %s at %d", i, events[i].SourceID, events[i].At.UnixNano(), want.id, want.ns)
		}
	}
}

func TestTranslateOpenCodeUntranslatable(t *testing.T) {
	events, untr, _ := translateFile(t, "opencode.logs.jsonl")
	if len(events) != 0 || untr != 1 {
		t.Errorf("events=%d untranslatable=%d, want 0 1", len(events), untr)
	}
}

func TestTranslateGarbage(t *testing.T) {
	for _, l := range fixtureLines(t, "garbage.logs.jsonl") {
		events, untr, ignored, err := Translate(l)
		if err != nil || len(events) != 0 || untr != 1 || ignored != 0 {
			t.Errorf("Translate(%q) = %v %d %d %v, want none 1 0 nil", l, events, untr, ignored, err)
		}
	}
}

func TestTranslateNoPersonalData(t *testing.T) {
	for _, f := range []string{"claude-code.logs.jsonl", "codex.logs.jsonl"} {
		events, _, _ := translateFile(t, f)
		if len(events) == 0 {
			t.Fatalf("%s: no events", f)
		}
		if s := fmt.Sprintf("%+v", events); bytes.Contains([]byte(s), []byte(emailInFixtures)) {
			t.Errorf("%s: event holds the e-mail: %s", f, s)
		}
	}
}

func TestSourceIDStable(t *testing.T) {
	a, _, _ := translateFile(t, "codex.logs.jsonl")
	b, _, _ := translateFile(t, "codex.logs.jsonl")
	if a[0].SourceID != b[0].SourceID || a[0].SourceID == "" {
		t.Errorf("source ids differ: %q vs %q", a[0].SourceID, b[0].SourceID)
	}
}

// usageLine is one OTLP line of service with one log record per time, each with attrs.
func usageLine(service, attrs string, times ...string) []byte {
	recs := make([]string, len(times))
	for i, ts := range times {
		recs[i] = `{"timeUnixNano":"` + ts + `","spanId":"00f067aa0ba902b7","attributes":[` + attrs + `]}`
	}
	return []byte(`{"resourceLogs":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"` + service +
		`"}}]},"scopeLogs":[{"logRecords":[` + strings.Join(recs, ",") + `]}]}]}`)
}

func TestSourceIDKeepsRecordsApart(t *testing.T) {
	tests := []struct {
		name, service, attrs string
		want                 [2]string
	}{
		{"codex same span", "codex",
			`{"key":"event.name","value":{"stringValue":"codex.sse_event"}},{"key":"event.kind","value":{"stringValue":"response.completed"}},{"key":"conversation.id","value":{"stringValue":"c"}},{"key":"model","value":{"stringValue":"m"}},{"key":"input_token_count","value":{"stringValue":"1"}}`,
			[2]string{"codex:c:00f067aa0ba902b7:100", "codex:c:00f067aa0ba902b7:200"}},
		{"claude same sequence", "claude-code",
			`{"key":"event.name","value":{"stringValue":"api_request"}},{"key":"session.id","value":{"stringValue":"s"}},{"key":"model","value":{"stringValue":"m"}},{"key":"event.sequence","value":{"intValue":"3"}}`,
			[2]string{"claude-code:s:3:100", "claude-code:s:3:200"}},
	}
	for _, tc := range tests {
		events, untr, _, err := Translate(usageLine(tc.service, tc.attrs, "100", "200"))
		if err != nil || untr != 0 || len(events) != 2 {
			t.Fatalf("%s: %d events, %d untranslatable, %v; want 2 0 nil", tc.name, len(events), untr, err)
		}
		if got := [2]string{events[0].SourceID, events[1].SourceID}; got != tc.want {
			t.Errorf("%s: source ids %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestTranslateOtherSignals(t *testing.T) {
	for _, line := range []string{`{"resourceMetrics":[]}`, `{"resourceSpans":[]}`} {
		events, untr, ignored, err := Translate([]byte(line))
		if err != nil || len(events) != 0 || untr != 0 || ignored != 1 {
			t.Errorf("Translate(%s) = %v %d %d %v, want none 0 1 nil", line, events, untr, ignored, err)
		}
	}
}

func TestTranslateEdgeCases(t *testing.T) {
	tests := []struct {
		name, service, attrs string
		wantEv, wantUntr     int
	}{
		{"known non-usage", "claude-code", `{"key":"event.name","value":{"stringValue":"tool_result"}}`, 0, 0},
		{"skill_activated is no usage", "claude-code", `{"key":"event.name","value":{"stringValue":"skill_activated"}},{"key":"skill.name","value":{"stringValue":"executing-plans"}}`, 0, 0},
		{"unknown event", "claude-code", `{"key":"event.name","value":{"stringValue":"something_new"}}`, 0, 1},
		{"api_request without model", "claude-code", `{"key":"event.name","value":{"stringValue":"api_request"}},{"key":"session.id","value":{"stringValue":"s"}},{"key":"event.sequence","value":{"intValue":"1"}}`, 0, 1},
		{"api_request without session", "claude-code", `{"key":"event.name","value":{"stringValue":"api_request"}},{"key":"model","value":{"stringValue":"m"}},{"key":"event.sequence","value":{"intValue":"1"}}`, 0, 1},
		{"codex other kind", "codex", `{"key":"event.name","value":{"stringValue":"codex.sse_event"}},{"key":"event.kind","value":{"stringValue":"response.created"}}`, 0, 0},
	}
	for _, tc := range tests {
		line := `{"resourceLogs":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"` + tc.service + `"}},{"key":"lighthouse.issue","value":{"stringValue":"x"}}]},"scopeLogs":[{"logRecords":[{"attributes":[` + tc.attrs + `]}]}]}]}`
		events, untr, _, err := Translate([]byte(line))
		if err != nil || len(events) != tc.wantEv || untr != tc.wantUntr {
			t.Errorf("%s: events=%d untr=%d err=%v, want %d %d", tc.name, len(events), untr, err, tc.wantEv, tc.wantUntr)
		}
	}
}

func TestTranslateNonNumericIssueIsZero(t *testing.T) {
	line := `{"resourceLogs":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"claude-code"}},{"key":"lighthouse.issue","value":{"stringValue":"abc"}},{"key":"lighthouse.run_id","value":{"stringValue":"?"}}]},"scopeLogs":[{"logRecords":[{"timeUnixNano":"1","attributes":[{"key":"event.name","value":{"stringValue":"api_request"}},{"key":"session.id","value":{"stringValue":"s"}},{"key":"event.sequence","value":{"intValue":"1"}},{"key":"model","value":{"stringValue":"m"}}]}]}]}]}`
	events, untr, _, err := Translate([]byte(line))
	if err != nil || len(events) != 1 || untr != 0 || events[0].Issue != 0 || events[0].RunID != 0 || events[0].Cost != nil {
		t.Errorf("got %+v %d %v", events, untr, err)
	}
}

// OpenAI counts cache reads and cache writes inside the input tokens; each is priced on its own.
func TestTranslateCodexInputExcludesCache(t *testing.T) {
	for _, c := range []struct {
		name  string
		attrs []string
		want  telemetry.Tokens
	}{
		{"reads and writes are part of input",
			[]string{strAttr("input_token_count", "1000"), strAttr("output_token_count", "7"), intAttr("cached_token_count", "400"), intAttr("cache_write_token_count", "100")},
			telemetry.Tokens{Input: 500, Output: 7, CacheRead: 400, CacheWrite5m: 100}},
		{"never below zero",
			[]string{strAttr("input_token_count", "100"), intAttr("cached_token_count", "400")},
			telemetry.Tokens{CacheRead: 400}},
		{"gen_ai names as fallback",
			[]string{intAttr("gen_ai.usage.input_tokens", "1000"), intAttr("gen_ai.usage.output_tokens", "7"), intAttr("gen_ai.usage.cache_read.input_tokens", "400")},
			telemetry.Tokens{Input: 600, Output: 7, CacheRead: 400}},
		{"token counts win over the gen_ai names",
			[]string{strAttr("input_token_count", "10"), intAttr("gen_ai.usage.input_tokens", "1000"), intAttr("gen_ai.usage.cache_read.input_tokens", "400")},
			telemetry.Tokens{Input: 10}},
	} {
		events, _, _, err := Translate(usageLine("codex_exec", codexCompleted(c.attrs...), "100"))
		if err != nil || len(events) != 1 || events[0].Tokens != c.want {
			t.Errorf("%s: events=%+v err=%v, want tokens %+v", c.name, events, err, c.want)
		}
	}
}
