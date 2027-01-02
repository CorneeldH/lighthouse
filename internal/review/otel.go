package review

import (
	"strconv"
	"strings"
)

const otelAttributesKey = "OTEL_RESOURCE_ATTRIBUTES"

// OTelSetup is what a Codex call needs to send its log events, with tokens, to the local
// collector, labelled with the review it belongs to. A nil *OTelSetup means "no telemetry":
// Args returns nil and Env returns base unchanged.
type OTelSetup struct {
	Endpoint  string // base URL of the collector, e.g. http://127.0.0.1:4318
	ChainPart string
	ReviewID  string
	Repo      string // empty: lighthouse.repo is left out
	Issue     int    // 0: lighthouse.issue is left out
}

// Args returns the `-c` overrides for `codex exec`. Only logs carry the tokens, so only the log
// exporter points at the collector; traces and metrics are off, so nothing goes to Statsig or
// elsewhere. The forms are derived from docs/developer/research/notes/2026-12-10-kwaliteitstelemetrie-coding-agents/otel_semconv_en_harnesses.md:127-131
// (otlp-http, protocol "binary", path /v1/logs). Keys with dots are quoted, or TOML reads them
// as nested tables.
func (s *OTelSetup) Args() []string {
	if s == nil {
		return nil
	}
	attrs := []string{quotedPair("lighthouse.chain_part", s.ChainPart)}
	if s.Issue != 0 {
		attrs = append(attrs, quotedPair("lighthouse.issue", strconv.Itoa(s.Issue)))
	}
	attrs = append(attrs, quotedPair("lighthouse.review_id", s.ReviewID))
	return []string{
		"-c", `otel.exporter={otlp-http={endpoint=` + strconv.Quote(s.Endpoint+"/v1/logs") + `,protocol="binary"}}`,
		"-c", `otel.trace_exporter="none"`,
		"-c", `otel.metrics_exporter="none"`,
		"-c", "otel.span_attributes={" + strings.Join(attrs, ",") + "}",
	}
}

func quotedPair(key, value string) string {
	return strconv.Quote(key) + "=" + strconv.Quote(value)
}

// Env returns base with OTEL_RESOURCE_ATTRIBUTES extended by the lighthouse.* attributes of the
// review: the user's own pairs first, byte for byte, then lighthouse.repo, chain_part, issue and
// review_id. The variable is replaced in place, or appended when base has none. An attribute the
// user already set stays as they set it. base itself is not modified.
func (s *OTelSetup) Env(base []string) []string {
	if s == nil {
		return base
	}
	prefix := otelAttributesKey + "="
	out := make([]string, 0, len(base)+1)
	user := ""
	at := -1
	for _, kv := range base {
		if strings.HasPrefix(kv, prefix) {
			if at < 0 {
				at = len(out)
				user = strings.TrimPrefix(kv, prefix)
				out = append(out, "")
			}
			continue
		}
		out = append(out, kv)
	}
	merged := prefix + s.mergeAttributes(user)
	if at < 0 {
		return append(out, merged)
	}
	out[at] = merged
	return out
}

func (s *OTelSetup) mergeAttributes(user string) string {
	var parts []string
	seen := map[string]bool{}
	for _, part := range strings.Split(user, ",") {
		if part == "" {
			continue
		}
		key, _, _ := strings.Cut(part, "=")
		seen[key] = true
		parts = append(parts, part)
	}
	add := func(key, value string) {
		if !seen[key] {
			parts = append(parts, key+"="+value)
		}
	}
	if s.Repo != "" {
		add("lighthouse.repo", s.Repo)
	}
	add("lighthouse.chain_part", s.ChainPart)
	if s.Issue != 0 {
		add("lighthouse.issue", strconv.Itoa(s.Issue))
	}
	add("lighthouse.review_id", s.ReviewID)
	return strings.Join(parts, ",")
}
