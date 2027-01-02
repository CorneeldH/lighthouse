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
// elsewhere. The forms follow the otel section of the Codex configuration (otlp-http, protocol
// "binary", path /v1/logs). Keys with dots are quoted, or TOML reads them as nested tables.
// otel.span_attributes has no effect while traces are off: Codex puts them on spans only, and the
// labels on the logs come from Env. They are there for when traces go on.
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
// review: the inherited pairs first, byte for byte, then lighthouse.repo, chain_part, issue and
// review_id. The variable is replaced in place, or appended when base has none. An inherited
// lighthouse.repo stays as it is; an inherited chain_part, issue or review_id belongs to the
// session that started the review, so the value of this review replaces it (without an issue of
// its own, the review keeps the inherited one). base itself is not modified.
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

func (s *OTelSetup) mergeAttributes(inherited string) string {
	type pair struct{ key, value string }
	own := []pair{{"lighthouse.chain_part", s.ChainPart}}
	if s.Issue != 0 {
		own = append(own, pair{"lighthouse.issue", strconv.Itoa(s.Issue)})
	}
	own = append(own, pair{"lighthouse.review_id", s.ReviewID})
	replaced := map[string]bool{}
	for _, o := range own {
		replaced[o.key] = true
	}

	var parts []string
	hasRepo := false
	for _, part := range strings.Split(inherited, ",") {
		key, _, _ := strings.Cut(part, "=")
		key = strings.TrimSpace(key) // Codex trims the key too
		if part == "" || replaced[key] {
			continue
		}
		hasRepo = hasRepo || key == "lighthouse.repo"
		parts = append(parts, part)
	}
	if s.Repo != "" && !hasRepo {
		parts = append(parts, "lighthouse.repo="+s.Repo)
	}
	for _, o := range own {
		parts = append(parts, o.key+"="+o.value)
	}
	return strings.Join(parts, ",")
}
