package workplace

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	// proofHelperEnv marks the re-executed test binary as the stand-in exporter.
	proofHelperEnv = "LIGHTHOUSE_OTEL_PROOF_HELPER"
	proofOn        = "1"
	proofUserAttrs = "team.name=demo"
	proofRunID     = 4242
	proofRunIDText = "4242"
	proofChainPart = "implement"
	proofRepo      = "CorneeldH/lighthouse"
	proofLane      = "standard"
	proofLogsPath  = "/v1/logs"
	// proofLiveTimeout bounds the live claude call, so a hung session fails the test.
	proofLiveTimeout = 2 * time.Minute
	proofKeyRunID    = "lighthouse.run_id"
	proofKeyChain    = "lighthouse.chain_part"
	proofKeyUser     = "team.name"
	proofUserValue   = "demo"
	proofSettingsArg = "--settings"
	proofResourceEnv = "OTEL_RESOURCE_ATTRIBUTES"
	proofLogsEnv     = "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT"
)

// proofSpec is the OtelSpec both proofs render into a settings file.
func proofSpec(endpoint string) OtelSpec {
	return OtelSpec{
		Endpoint: endpoint, Repo: proofRepo, Issue: 823, RunID: proofRunID,
		ChainPart: proofChainPart, Lane: proofLane, UserResourceAttrs: proofUserAttrs,
	}
}

// proofTraceparent is a fixed, valid traceparent and its trace and span id.
func proofTraceparent(t *testing.T) (traceID, spanID, traceparent string) {
	t.Helper()
	seed := bytes.Repeat([]byte{0xab}, 16)
	seed = append(seed, bytes.Repeat([]byte{0xcd}, 8)...)
	traceID, traceparent, err := NewTraceparent(bytes.NewReader(seed))
	if err != nil {
		t.Fatal(err)
	}
	return traceID, strings.Split(traceparent, "-")[2], traceparent
}

// writeProofSettings writes the settings file of spec into a temp dir and returns its path.
func writeProofSettings(t *testing.T, spec OtelSpec) string {
	t.Helper()
	data, err := spec.SettingsJSON()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "otel-settings.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// proofCarrier builds the carrier of a run with the settings file and traceparent.
func proofCarrier(t *testing.T, settings, traceparent string) Carrier {
	t.Helper()
	l := baseSpec()
	l.SettingsFile = settings
	l.Traceparent = traceparent
	c, err := NewCarrier(l, t.TempDir(), "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// settingsEnvFromArgs plays the harness: it follows --settings in args and returns the env block
// of that file. A carrier without --settings gives an error, as a harness would then apply nothing.
func settingsEnvFromArgs(args []string) (map[string]string, error) {
	i := slices.Index(args, proofSettingsArg)
	if i < 0 || i+1 >= len(args) {
		return nil, os.ErrNotExist
	}
	data, err := os.ReadFile(args[i+1])
	if err != nil {
		return nil, err
	}
	var s struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return s.Env, nil
}

// childEnv is the environment of the stand-in: PATH, then the carrier env, then the settings env
// on top (--settings wins over the inherited environment). Nothing else of the test process leaks.
func childEnv(carrier, settings map[string]string) []string {
	env := []string{"PATH=" + os.Getenv("PATH"), proofHelperEnv + "=" + proofOn}
	for _, m := range []map[string]string{carrier, settings} {
		for k, v := range m {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// proofReceiver is an httptest OTLP/HTTP receiver that keeps every body and path.
type proofReceiver struct {
	mu     sync.Mutex
	bodies [][]byte
	paths  []string
}

func (r *proofReceiver) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	r.mu.Lock()
	r.bodies = append(r.bodies, body)
	r.paths = append(r.paths, req.URL.Path)
	r.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

// requests returns copies of the recorded paths and bodies, read under the same mutex as
// ServeHTTP, so the test never races the handler goroutine.
func (r *proofReceiver) requests() (paths []string, bodies [][]byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.paths), slices.Clone(r.bodies)
}

// otlpLogs is the part of an OTLP/JSON logs request the proofs read.
type otlpLogs struct {
	ResourceLogs []struct {
		Resource struct {
			Attributes []otlpKV `json:"attributes"`
		} `json:"resource"`
		ScopeLogs []struct {
			LogRecords []struct {
				TraceID string `json:"traceId"`
				SpanID  string `json:"spanId"`
			} `json:"logRecords"`
		} `json:"scopeLogs"`
	} `json:"resourceLogs"`
}

type otlpKV struct {
	Key   string `json:"key"`
	Value struct {
		StringValue string `json:"stringValue"`
	} `json:"value"`
}

func attrMap(kvs []otlpKV) map[string]string {
	m := map[string]string{}
	for _, kv := range kvs {
		m[kv.Key] = kv.Value.StringValue
	}
	return m
}

// TestCarrierPlumbingReachesReceiver_PlumbingOnlyNotClaudeCode proves the plumbing only, not
// Claude Code itself: a carrier with a settings file and a traceparent, applied the way a harness
// applies --settings, gives a child process the resource attributes and the trace context, and a
// stand-in OTLP exporter in that child delivers both to a receiver. Whether Claude Code exports
// them is TestLiveClaudeCodeCarriesAttributes.
func TestCarrierPlumbingReachesReceiver_PlumbingOnlyNotClaudeCode(t *testing.T) {
	recv := &proofReceiver{}
	srv := httptest.NewServer(recv)
	defer srv.Close()
	traceID, spanID, traceparent := proofTraceparent(t)
	c := proofCarrier(t, writeProofSettings(t, proofSpec(srv.URL)), traceparent)
	settings, err := settingsEnvFromArgs(c.Args)
	if err != nil {
		t.Fatalf("carrier args %q: no readable --settings file: %v", c.Args, err)
	}
	cmd := exec.Command("sh", "-c", `exec "$0" -test.run='^TestOtelProofHelperProcess$'`, os.Args[0])
	cmd.Env = childEnv(c.Env, settings)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("stand-in exporter: %v\n%s", err, out)
	}
	paths, bodies := recv.requests()
	if len(bodies) != 1 {
		t.Fatalf("receiver got %d requests, want 1", len(bodies))
	}
	if paths[0] != proofLogsPath {
		t.Fatalf("receiver path %q, want %q", paths[0], proofLogsPath)
	}
	checkProofLogs(t, bodies[0], traceID, spanID)
}

// checkProofLogs checks one OTLP/JSON logs body for our attributes and the trace context.
func checkProofLogs(t *testing.T, body []byte, traceID, spanID string) {
	t.Helper()
	var req otlpLogs
	if err := json.Unmarshal(body, &req); err != nil || len(req.ResourceLogs) != 1 {
		t.Fatalf("body %s: %v", body, err)
	}
	rl := req.ResourceLogs[0]
	attrs := attrMap(rl.Resource.Attributes)
	want := map[string]string{proofKeyRunID: proofRunIDText, proofKeyChain: proofChainPart, proofKeyUser: proofUserValue}
	for k, v := range want {
		if attrs[k] != v {
			t.Errorf("resource attribute %s = %q, want %q (all: %v)", k, attrs[k], v, attrs)
		}
	}
	rec := rl.ScopeLogs[0].LogRecords[0]
	if rec.TraceID != traceID || rec.SpanID != spanID {
		t.Errorf("trace context %s/%s, want %s/%s", rec.TraceID, rec.SpanID, traceID, spanID)
	}
}

// TestOtelProofHelperProcess is the stand-in exporter the plumbing proof starts; it does nothing
// in a normal test run. Like an OTel SDK it exports only when telemetry and the logs exporter are
// on, and it posts to the signal-specific logs endpoint as is.
func TestOtelProofHelperProcess(t *testing.T) {
	if os.Getenv(proofHelperEnv) != proofOn {
		t.Skip("helper process of the plumbing proof")
	}
	if os.Getenv("CLAUDE_CODE_ENABLE_TELEMETRY") != proofOn || os.Getenv("OTEL_LOGS_EXPORTER") != "otlp" {
		t.Fatal("telemetry is not switched on in the environment")
	}
	body, err := json.Marshal(helperLogsBody(os.Getenv(proofResourceEnv), os.Getenv(traceparentKey)))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(os.Getenv(proofLogsEnv), "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
}

// helperLogsBody is one OTLP/JSON log record with the resource attributes and the trace context.
func helperLogsBody(resource, traceparent string) map[string]any {
	var attrs []map[string]any
	for _, entry := range strings.Split(resource, ",") {
		if k, v, ok := strings.Cut(entry, "="); ok {
			attrs = append(attrs, map[string]any{"key": k, "value": map[string]string{"stringValue": v}})
		}
	}
	record := map[string]any{"body": map[string]string{"stringValue": "proof"}}
	if parts := strings.Split(traceparent, "-"); len(parts) == 4 {
		record["traceId"], record["spanId"] = parts[1], parts[2]
	}
	return map[string]any{"resourceLogs": []any{map[string]any{
		"resource":  map[string]any{"attributes": attrs},
		"scopeLogs": []any{map[string]any{"logRecords": []any{record}}},
	}}}
}

// liveCollectorConfig is an own otelcol-contrib config: OTLP/HTTP in, traces and logs to a file.
// Not otelcollector.Generate: that sends traces to nop and keeps only api_request logs.
const liveCollectorConfig = `receivers:
  otlp:
    protocols:
      http:
        endpoint: %s
exporters:
  file:
    path: %s
service:
  pipelines:
    traces:
      receivers: [otlp]
      exporters: [file]
    logs:
      receivers: [otlp]
      exporters: [file]
`

// TestLiveClaudeCodeCarriesAttributes runs real Claude Code against a real collector. Opt-in:
// LIGHTHOUSE_LIVE_OTEL=1 with claude and otelcol-contrib on PATH; it needs an authenticated claude.
func TestLiveClaudeCodeCarriesAttributes(t *testing.T) {
	if os.Getenv("LIGHTHOUSE_LIVE_OTEL") != proofOn {
		t.Skip("set LIGHTHOUSE_LIVE_OTEL=1 for the live proof")
	}
	for _, bin := range []string{"claude", "otelcol-contrib"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not on PATH", bin)
		}
	}
	dir := t.TempDir()
	addr := freeLoopbackAddr(t)
	export := filepath.Join(dir, "export.jsonl")
	stop := startLiveCollector(t, dir, addr, export)
	traceID, spanID, traceparent := proofTraceparent(t)
	settings := writeProofSettings(t, proofSpec("http://"+addr))
	ctx, cancel := context.WithTimeout(context.Background(), proofLiveTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", "-p", proofSettingsArg, settings, "say ok")
	cmd.Env = append(os.Environ(), traceparentKey+"="+traceparent)
	out, err := cmd.CombinedOutput()
	t.Logf("claude: %s", out)
	if err != nil {
		t.Fatalf("claude: %v", err)
	}
	stop()
	data, err := os.ReadFile(export)
	if err != nil {
		t.Fatalf("export file: %v", err)
	}
	checkLiveExport(t, data, traceID, spanID)
}

// freeLoopbackAddr returns a loopback host:port that was free a moment ago.
func freeLoopbackAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

// startLiveCollector starts otelcol-contrib on addr and waits until it listens; stop ends it with
// SIGTERM, so the file exporter flushes, and waits for the exit.
func startLiveCollector(t *testing.T, dir, addr, export string) (stop func()) {
	t.Helper()
	cfg := filepath.Join(dir, "collector.yaml")
	if err := os.WriteFile(cfg, []byte(fmt.Sprintf(liveCollectorConfig, addr, export)), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("otelcol-contrib", "--config", cfg)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	stop = func() {
		once.Do(func() {
			_ = cmd.Process.Signal(os.Interrupt)
			_ = cmd.Wait()
		})
	}
	t.Cleanup(stop)
	waitListening(t, addr)
	return stop
}

// waitListening waits up to 20 seconds for a TCP listener on addr.
func waitListening(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("collector does not listen on %s", addr)
}

// otlpExportLine is one line of the file exporter: logs or traces.
type otlpExportLine struct {
	otlpLogs
	ResourceSpans []struct {
		Resource struct {
			Attributes []otlpKV `json:"attributes"`
		} `json:"resource"`
		ScopeSpans []struct {
			Spans []otlpSpan `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

type otlpSpan struct {
	Name         string `json:"name"`
	TraceID      string `json:"traceId"`
	ParentSpanID string `json:"parentSpanId"`
}

// liveFindings is what the live export showed.
type liveFindings struct {
	resources   []map[string]string
	interaction []otlpSpan
}

func (f *liveFindings) add(line otlpExportLine) {
	for _, rl := range line.ResourceLogs {
		f.resources = append(f.resources, attrMap(rl.Resource.Attributes))
	}
	for _, rs := range line.ResourceSpans {
		f.resources = append(f.resources, attrMap(rs.Resource.Attributes))
		for _, ss := range rs.ScopeSpans {
			for _, s := range ss.Spans {
				if s.Name == "claude_code.interaction" {
					f.interaction = append(f.interaction, s)
				}
			}
		}
	}
}

// checkLiveExport checks the export: our attributes and the user value on every resource, and a
// claude_code.interaction span in the trace of TRACEPARENT under its span.
func checkLiveExport(t *testing.T, data []byte, traceID, spanID string) {
	t.Helper()
	var f liveFindings
	for _, raw := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		var line otlpExportLine
		if err := json.Unmarshal(raw, &line); err != nil {
			t.Fatalf("export line %s: %v", raw, err)
		}
		f.add(line)
	}
	if len(f.resources) == 0 {
		t.Fatal("export holds no resource")
	}
	for _, attrs := range f.resources {
		checkLiveResource(t, attrs)
	}
	if len(f.interaction) == 0 {
		t.Fatal("export holds no claude_code.interaction span")
	}
	for _, s := range f.interaction {
		if s.TraceID != traceID || s.ParentSpanID != spanID {
			t.Errorf("interaction span %s/%s, want trace %s under parent %s", s.TraceID, s.ParentSpanID, traceID, spanID)
		}
	}
}

func checkLiveResource(t *testing.T, attrs map[string]string) {
	t.Helper()
	want := map[string]string{proofKeyRunID: proofRunIDText, proofKeyChain: proofChainPart, proofKeyUser: proofUserValue}
	for k, v := range want {
		if attrs[k] != v {
			t.Errorf("resource attribute %s = %q, want %q", k, attrs[k], v)
		}
	}
}
