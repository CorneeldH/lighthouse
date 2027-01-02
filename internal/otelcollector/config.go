// Package otelcollector generates the configuration of the local OpenTelemetry collector
// (otelcol-contrib) that receives the harness telemetry, strips it down to what the ingest
// reads and writes it to <otel_dir>. Non-test code imports no lighthouse package, so
// internal/config can import it.
package otelcollector

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	defaultGRPC       = hostLoopback + ":4317"
	defaultHTTP       = hostLoopback + ":4318"
	defaultMaxSizeMB  = 50
	defaultMaxAgeDays = 7
	maxBackups        = 3
	logsFile          = "lighthouse-logs.jsonl"
	forwardEnvPrefix  = "LIGHTHOUSE_OTEL_FORWARD_"

	// errorMode is "propagate" on the privacy processors: when an OTTL statement fails, the
	// batch is dropped with an error instead of passing on unstripped. Data loss over a leak.
	errorMode = "propagate"

	keyEventName   = "event.name"
	keyEventKind   = "event.kind"
	protoHTTP      = schemeHTTP
	protoGRPC      = "grpc"
	exporterNop    = "nop"
	exporterFile   = "file/logs"
	exporterHTTPFw = "otlphttp/forward"
	exporterGRPCFw = "otlp/forward"
	hostLoopback   = "127.0.0.1"
	sigLogs        = "logs"
	sigTraces      = "traces"
	sigMetrics     = "metrics"
	keyReceivers   = "receivers"
	keyProcessors  = "processors"
	keyExporters   = "exporters"
	keyStatements  = "statements"
	keyContext     = "context"
	keyErrorMode   = "error_mode"
	keyEndpoint    = "endpoint"
	procBatch      = "batch"
	procForward    = "filter/forward"
	suffixLH       = "/lighthouse"
	schemeHTTP     = "http"
)

// allowedAttributes are the log-record attributes the ingest reads
// (internal/telemetry/otel ReadLogAttributes), plus reasoning_token_count, which is part of
// output_token_count and not read yet; everything else is dropped by transform/strip.
var allowedAttributes = []string{
	keyEventName, "event.sequence", "session.id", "model", keyEventKind, "cost_usd", "conversation.id",
	"gen_ai.request.model",
	"input_tokens", "output_tokens", "cache_read_tokens", "cache_creation_tokens",
	"input_token_count", "output_token_count", "cached_token_count", "cache_write_token_count", "reasoning_token_count",
	"gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens", "gen_ai.usage.cache_read.input_tokens",
}

// allowedResourceAttributes are the resource attributes the ingest reads, plus lighthouse.lane,
// which the ingest does not read yet but is let through for later use.
var allowedResourceAttributes = []string{
	"service.name", "service.version", "lighthouse.chain_part", "lighthouse.repo", "lighthouse.issue", "lighthouse.run_id", "lighthouse.lane",
}

// reviewCondition is true for a log record of a Codex review: only `lighthouse review-run` sets
// lighthouse.review_id (internal/review/otel.go). Such a record never leaves the machine.
const reviewCondition = `resource.attributes["lighthouse.review_id"] != nil`

// Forward describes where a copy of the untouched telemetry goes, without the logs of a Codex
// review (reviewCondition).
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
	name, kind := `attributes["`+keyEventName+`"]`, `attributes["`+keyEventKind+`"]`
	// A nil or non-string value must not error: guard each test, so the record falls through
	// to "not matched" and is dropped.
	isName := func(want string) string {
		return `((` + name + ` != nil and IsString(` + name + `) and ` + name + ` == "` + want + `") or (body != nil and IsString(body) and body.string == "` + want + `"))`
	}
	matchAPI := `((` + name + ` != nil and IsString(` + name + `) and IsMatch(` + name + `, "` + api + `")) or (body != nil and IsString(body) and IsMatch(body.string, "` + api + `")))`
	return `not (` + matchAPI + ` or (` + isName("codex.sse_event") + ` and ` + kind + ` != nil and ` + kind + ` == "response.completed"))`
}

// validate checks the options that Generate cannot repair.
func validate(o Options) error {
	if !filepath.IsAbs(o.OtelDir) {
		return fmt.Errorf("otelcollector: otel_dir %q is not an absolute path", o.OtelDir)
	}
	if o.MaxSizeMB < 0 || o.MaxAgeDays < 0 {
		return fmt.Errorf("otelcollector: rotation limits must not be negative (max size %d MB, max age %d days)", o.MaxSizeMB, o.MaxAgeDays)
	}
	return nil
}

// strip is the transform/strip processor: an allowlist per context.
func strip() m {
	keep := func(ctx string, keys []string) m {
		return m{keyContext: ctx, keyStatements: []string{`keep_matching_keys(attributes, "` + keepPattern(keys) + `")`}}
	}
	return m{keyErrorMode: errorMode, "log_statements": []m{keep("log", allowedAttributes), keep("resource", allowedResourceAttributes)}}
}

// Generate returns the YAML configuration for otelcol-contrib.
func Generate(o Options) (string, error) {
	if err := validate(o); err != nil {
		return "", err
	}
	o = Defaults(o)
	exporters := m{
		exporterNop: m{},
		exporterFile: m{
			"path":                  filepath.Join(o.OtelDir, logsFile),
			"format":                "json",
			"create_directory":      true,
			"directory_permissions": "0700",
			"rotation":              m{"max_megabytes": o.MaxSizeMB, "max_days": o.MaxAgeDays, "max_backups": maxBackups},
		},
	}
	recv := []string{"otlp"}
	pipelines := m{
		sigLogs + suffixLH:    m{keyReceivers: recv, keyProcessors: []string{"filter/lighthouse", "transform/strip", procBatch}, keyExporters: []string{exporterFile}},
		sigTraces + suffixLH:  m{keyReceivers: recv, keyExporters: []string{exporterNop}},
		sigMetrics + suffixLH: m{keyReceivers: recv, keyExporters: []string{exporterNop}},
	}
	processors := m{
		procBatch:           m{},
		"filter/lighthouse": m{keyErrorMode: errorMode, sigLogs: m{"log_record": []string{filterCondition()}}},
		"transform/strip":   strip(),
	}
	if o.Forward != nil {
		name, exp, err := forwardExporter(o)
		if err != nil {
			return "", err
		}
		exporters[name] = exp
		processors[procForward] = m{keyErrorMode: errorMode, sigLogs: m{"log_record": []string{reviewCondition}}}
		for _, sig := range []string{sigLogs, sigTraces, sigMetrics} {
			procs := []string{procBatch}
			if sig == sigLogs { // review-run turns the traces and metrics of Codex off
				procs = []string{procForward, procBatch}
			}
			pipelines[sig+"/forward"] = m{keyReceivers: recv, keyProcessors: procs, keyExporters: []string{name}}
		}
	}
	cfg := m{
		keyReceivers:  m{"otlp": m{"protocols": m{protoGRPC: m{keyEndpoint: o.ReceiverGRPC}, protoHTTP: m{keyEndpoint: o.ReceiverHTTP}}}},
		keyProcessors: processors,
		keyExporters:  exporters,
		"service":     m{"pipelines": pipelines},
	}
	out, err := yaml.Marshal(cfg)
	if err != nil {
		return "", fmt.Errorf("otelcollector: marshal config: %w", err)
	}
	return string(out), nil
}

// parseEndpoint returns the URL of a forward endpoint, or an error when it is no http(s) URL or
// carries credentials, a query or a fragment (a token must not sit in a URL that ends up in a
// config file). The errors never echo the endpoint: it may hold exactly such a token.
func parseEndpoint(endpoint string) (*url.URL, error) {
	u, err := url.Parse(endpoint)
	if err != nil || strings.ContainsAny(endpoint, " \t\r\n") {
		return nil, errors.New("otelcollector: forward endpoint is not an http(s) URL")
	}
	if (u.Scheme != schemeHTTP && u.Scheme != "https") || u.Hostname() == "" {
		return nil, errors.New("otelcollector: forward endpoint is not an http(s) URL")
	}
	if u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("otelcollector: forward endpoint must not contain credentials, a query or a fragment (put a token in a header)")
	}
	return u, nil
}

// CheckEndpoint reports why endpoint cannot be a forward endpoint; the error never holds the value.
func CheckEndpoint(endpoint string) error {
	_, err := parseEndpoint(endpoint)
	return err
}

// ValidHeaderName reports whether name is a header name Generate accepts.
func ValidHeaderName(name string) bool { return headerName.MatchString(name) }

// ForwardEnvName is the environment variable that holds the value of the forward header name.
func ForwardEnvName(header string) string {
	return forwardEnvPrefix + strings.ToUpper(strings.ReplaceAll(header, "-", "_"))
}

// forwardHeaders maps each header name to the env reference of its value.
func forwardHeaders(names []string) (m, error) {
	headers := m{}
	for _, h := range names {
		if !headerName.MatchString(h) {
			return nil, fmt.Errorf("otelcollector: forward header name %q is invalid", h)
		}
		headers[h] = "${env:" + ForwardEnvName(h) + "}"
	}
	return headers, nil
}

// forwardExporter validates o.Forward and returns the exporter name and body.
func forwardExporter(o Options) (string, m, error) {
	f := o.Forward
	u, err := parseEndpoint(f.Endpoint)
	if err != nil {
		return "", nil, err
	}
	if loopsToSelf(u, o.ReceiverGRPC, o.ReceiverHTTP) {
		return "", nil, errors.New("otelcollector: forward endpoint is the collector's own receiver")
	}
	headers, err := forwardHeaders(f.HeaderNames)
	if err != nil {
		return "", nil, err
	}
	exp := m{keyEndpoint: f.Endpoint}
	if len(headers) > 0 {
		exp["headers"] = headers
	}
	switch f.Protocol {
	case "", protoHTTP:
		return exporterHTTPFw, exp, nil
	case protoGRPC:
		return exporterGRPCFw, exp, nil
	}
	return "", nil, fmt.Errorf("otelcollector: forward protocol %q is not http or grpc", f.Protocol)
}

// loopsToSelf reports whether u points at one of the collector's own receiver addresses.
func loopsToSelf(u *url.URL, receivers ...string) bool {
	port := u.Port()
	if port == "" {
		port = map[string]string{schemeHTTP: "80", "https": "443"}[u.Scheme]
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
		return hostLoopback
	}
	return h
}
