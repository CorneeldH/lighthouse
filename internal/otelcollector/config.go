// Package otelcollector generates the configuration of the local OpenTelemetry collector
// (otelcol-contrib) that receives the harness telemetry, strips it down to what the ingest
// reads and writes it to <otel_dir>. Non-test code imports no lighthouse package, so
// internal/config can import it.
package otelcollector

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	defaultGRPC       = "127.0.0.1:4317"
	defaultHTTP       = "127.0.0.1:4318"
	defaultMaxSizeMB  = 50
	defaultMaxAgeDays = 7
	maxBackups        = 3
	logsFile          = "lighthouse-logs.jsonl"
	forwardEnvPrefix  = "LIGHTHOUSE_OTEL_FORWARD_"
)

// allowedAttributes are the log-record attributes the ingest reads
// (internal/telemetry/otel ReadLogAttributes); everything else is dropped by transform/strip.
var allowedAttributes = []string{
	"event.name", "event.sequence", "session.id", "model", "event.kind", "cost_usd", "conversation.id",
	"gen_ai.request.model",
	"input_tokens", "output_tokens", "cache_read_tokens", "cache_creation_tokens",
	"gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens", "gen_ai.usage.cache_read.input_tokens",
}

// allowedResourceAttributes are the resource attributes the ingest reads.
var allowedResourceAttributes = []string{
	"service.name", "service.version", "lighthouse.chain_part", "lighthouse.repo", "lighthouse.issue", "lighthouse.run_id",
}

// Forward describes where a copy of the untouched telemetry goes.
type Forward struct {
	Endpoint    string   // e.g. "https://otel.example.invalid:4318"
	Protocol    string   // "http" (default, otlphttp exporter) or "grpc" (otlp exporter)
	HeaderNames []string // names only; each value comes from env LIGHTHOUSE_OTEL_FORWARD_<NAME>
}

// Options is the input of Generate.
type Options struct {
	ReceiverGRPC string   // default 127.0.0.1:4317
	ReceiverHTTP string   // default 127.0.0.1:4318
	OtelDir      string   // absolute; the file exporter writes here
	MaxSizeMB    int      // default 50
	MaxAgeDays   int      // default 7
	Forward      *Forward // nil = no forwarding
}

// Defaults fills the zero fields of o.
func Defaults(o Options) Options {
	if o.ReceiverGRPC == "" {
		o.ReceiverGRPC = defaultGRPC
	}
	if o.ReceiverHTTP == "" {
		o.ReceiverHTTP = defaultHTTP
	}
	if o.MaxSizeMB == 0 {
		o.MaxSizeMB = defaultMaxSizeMB
	}
	if o.MaxAgeDays == 0 {
		o.MaxAgeDays = defaultMaxAgeDays
	}
	return o
}

type m = map[string]any

var headerName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// keepPattern builds the anchored alternation of the keys, each one quoted, as an OTTL
// string literal (so a backslash is doubled).
func keepPattern(keys []string) string {
	q := make([]string, len(keys))
	for i, k := range keys {
		q[i] = regexp.QuoteMeta(k)
	}
	return strings.ReplaceAll("^("+strings.Join(q, "|")+")$", `\`, `\\`)
}

// filterCondition is true for a log the ingest does not read: it drops everything except
// api_request (also as claude_code.api_request) and codex.sse_event response.completed,
// the name taken from event.name or from the body.
func filterCondition() string {
	api := `^(claude_code\\.)?api_request$`
	return `not (IsMatch(attributes["event.name"], "` + api + `") or IsMatch(body.string, "` + api + `")` +
		` or ((attributes["event.name"] == "codex.sse_event" or body.string == "codex.sse_event")` +
		` and attributes["event.kind"] == "response.completed"))`
}

// Generate returns the YAML configuration for otelcol-contrib.
func Generate(o Options) (string, error) {
	o = Defaults(o)
	if !filepath.IsAbs(o.OtelDir) {
		return "", fmt.Errorf("otelcollector: otel_dir %q is not an absolute path", o.OtelDir)
	}
	exporters := m{
		"nop": m{},
		"file/logs": m{
			"path":                  filepath.Join(o.OtelDir, logsFile),
			"format":                "json",
			"create_directory":      true,
			"directory_permissions": "0700",
			"rotation":              m{"max_megabytes": o.MaxSizeMB, "max_days": o.MaxAgeDays, "max_backups": maxBackups},
		},
	}
	recv := []string{"otlp"}
	pipelines := m{
		"logs/lighthouse":    m{"receivers": recv, "processors": []string{"filter/lighthouse", "transform/strip", "batch"}, "exporters": []string{"file/logs"}},
		"traces/lighthouse":  m{"receivers": recv, "exporters": []string{"nop"}},
		"metrics/lighthouse": m{"receivers": recv, "exporters": []string{"nop"}},
	}
	if o.Forward != nil {
		name, exp, err := forwardExporter(o)
		if err != nil {
			return "", err
		}
		exporters[name] = exp
		for _, sig := range []string{"logs", "traces", "metrics"} {
			pipelines[sig+"/forward"] = m{"receivers": recv, "processors": []string{"batch"}, "exporters": []string{name}}
		}
	}
	cfg := m{
		"receivers": m{"otlp": m{"protocols": m{"grpc": m{"endpoint": o.ReceiverGRPC}, "http": m{"endpoint": o.ReceiverHTTP}}}},
		"processors": m{
			"batch":             m{},
			"filter/lighthouse": m{"error_mode": "ignore", "logs": m{"log_record": []string{filterCondition()}}},
			"transform/strip": m{"error_mode": "ignore", "log_statements": []m{
				{"context": "log", "statements": []string{`keep_matching_keys(attributes, "` + keepPattern(allowedAttributes) + `")`}},
				{"context": "resource", "statements": []string{`keep_matching_keys(attributes, "` + keepPattern(allowedResourceAttributes) + `")`}},
			}},
		},
		"exporters": exporters,
		"service":   m{"pipelines": pipelines},
	}
	out, err := yaml.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("otelcollector: marshal config: %w", err)
	}
	return string(out), nil
}

// forwardExporter validates o.Forward and returns the exporter name and body.
func forwardExporter(o Options) (string, m, error) {
	f := o.Forward
	u, err := url.Parse(f.Endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || strings.ContainsAny(f.Endpoint, " \t\r\n") {
		return "", nil, fmt.Errorf("otelcollector: forward endpoint %q is not an http(s) URL", f.Endpoint)
	}
	if loopsToSelf(u, o.ReceiverGRPC, o.ReceiverHTTP) {
		return "", nil, fmt.Errorf("otelcollector: forward endpoint %q is the collector's own receiver", f.Endpoint)
	}
	headers := m{}
	for _, h := range f.HeaderNames {
		if !headerName.MatchString(h) {
			return "", nil, fmt.Errorf("otelcollector: forward header name %q is invalid", h)
		}
		env := forwardEnvPrefix + strings.ToUpper(strings.ReplaceAll(h, "-", "_"))
		headers[h] = "${env:" + env + "}"
	}
	exp := m{"endpoint": f.Endpoint}
	if len(headers) > 0 {
		exp["headers"] = headers
	}
	switch f.Protocol {
	case "", "http":
		return "otlphttp/forward", exp, nil
	case "grpc":
		return "otlp/forward", exp, nil
	}
	return "", nil, fmt.Errorf("otelcollector: forward protocol %q is not http or grpc", f.Protocol)
}

// loopsToSelf reports whether u points at one of the collector's own receiver addresses.
func loopsToSelf(u *url.URL, receivers ...string) bool {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	host := normalizeHost(u.Hostname())
	for _, r := range receivers {
		rh, rp, err := net.SplitHostPort(r)
		if err == nil && rp == port && normalizeHost(rh) == host {
			return true
		}
	}
	return false
}

func normalizeHost(h string) string {
	h = strings.ToLower(h)
	switch h {
	case "localhost", "::1", "0.0.0.0", "::", "":
		return "127.0.0.1"
	}
	return h
}
