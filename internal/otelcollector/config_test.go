package otelcollector

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const (
	testDir      = "/var/state/otel"
	testEndpoint = "https://otel.example.invalid:4318"
	lighthouseP  = "/lighthouse"
	forwardP     = "/forward"
	fileLogs     = "file/logs"
)

type parsed struct {
	Processors map[string]struct {
		ErrorMode string `yaml:"error_mode"`
	} `yaml:"processors"`
	Exporters map[string]map[string]any `yaml:"exporters"`
	Service   struct {
		Pipelines map[string]struct {
			Receivers  []string `yaml:"receivers"`
			Processors []string `yaml:"processors"`
			Exporters  []string `yaml:"exporters"`
		} `yaml:"pipelines"`
	} `yaml:"service"`
}

func gen(t *testing.T, o Options) (string, parsed) {
	t.Helper()
	if o.OtelDir == "" {
		o.OtelDir = testDir
	}
	out, err := Generate(o)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var p parsed
	if err := yaml.Unmarshal([]byte(out), &p); err != nil {
		t.Fatalf("output is no YAML: %v\n%s", err, out)
	}
	return out, p
}

func TestGenerate_LighthousePipelinesHaveStripAndFilter(t *testing.T) {
	_, p := gen(t, Options{})
	logs := p.Service.Pipelines["logs"+lighthouseP]
	if got := strings.Join(logs.Processors, ","); got != "filter/lighthouse,transform/strip,batch" {
		t.Errorf("logs processors = %s", got)
	}
	if got := strings.Join(logs.Exporters, ","); got != fileLogs {
		t.Errorf("logs exporters = %s", got)
	}
	for _, name := range []string{"traces" + lighthouseP, "metrics" + lighthouseP} {
		if got := strings.Join(p.Service.Pipelines[name].Exporters, ","); got != "nop" {
			t.Errorf("%s exporters = %q, want nop only", name, got)
		}
	}
}

func TestGenerate_NoFileExporterForTracesAndMetrics(t *testing.T) {
	_, p := gen(t, Options{Forward: &Forward{Endpoint: testEndpoint}})
	for name := range p.Exporters {
		if strings.HasPrefix(name, "file") && name != fileLogs {
			t.Errorf("unexpected file exporter %s", name)
		}
	}
}

// The forward pipelines change nothing, except that the logs pipeline drops the records of
// review-run first.
func TestGenerate_ForwardPipelines(t *testing.T) {
	for proto, want := range map[string]string{"": "otlphttp/forward", "http": "otlphttp/forward", "grpc": "otlp/forward"} {
		_, p := gen(t, Options{Forward: &Forward{Endpoint: testEndpoint, Protocol: proto}})
		for sig, processors := range map[string]string{"logs": "filter/forward,batch", "traces": "batch", "metrics": "batch"} {
			pl, ok := p.Service.Pipelines[sig+forwardP]
			if !ok {
				t.Fatalf("%s: no %s/forward pipeline", proto, sig)
			}
			if strings.Join(pl.Processors, ",") != processors || strings.Join(pl.Exporters, ",") != want {
				t.Errorf("%s %s/forward = %v %v", proto, sig, pl.Processors, pl.Exporters)
			}
		}
	}
}

func TestGenerate_NoForwardWithoutOption(t *testing.T) {
	out, p := gen(t, Options{})
	for name := range p.Service.Pipelines {
		if strings.HasSuffix(name, forwardP) {
			t.Errorf("pipeline %s without Forward", name)
		}
	}
	if strings.Contains(out, "forward") {
		t.Error("output without Forward mentions forward")
	}
}

func TestGenerate_RejectsLoopToOwnReceiver(t *testing.T) {
	for _, ep := range []string{"http://127.0.0.1:4318", "http://localhost:4318", "http://localhost:4317", "https://LOCALHOST:4318/v1"} {
		if _, err := Generate(Options{OtelDir: testDir, Forward: &Forward{Endpoint: ep}}); err == nil {
			t.Errorf("endpoint %s accepted", ep)
		}
	}
	o := Options{OtelDir: testDir, ReceiverHTTP: "127.0.0.1:5000", Forward: &Forward{Endpoint: "http://localhost:5000"}}
	if _, err := Generate(o); err == nil {
		t.Error("custom receiver loop accepted")
	}
}

func TestGenerate_NeverContainsHeaderValue(t *testing.T) {
	const token = "Bearer test-token-not-real"
	t.Setenv("LIGHTHOUSE_OTEL_FORWARD_AUTHORIZATION", token)
	out, p := gen(t, Options{Forward: &Forward{Endpoint: testEndpoint, HeaderNames: []string{"Authorization", "x-api-key"}}})
	headers, _ := p.Exporters["otlphttp/forward"]["headers"].(map[string]any)
	if headers["Authorization"] != "${env:LIGHTHOUSE_OTEL_FORWARD_AUTHORIZATION}" || headers["x-api-key"] != "${env:LIGHTHOUSE_OTEL_FORWARD_X_API_KEY}" {
		t.Errorf("headers = %v", headers)
	}
	if strings.Contains(out, token) {
		t.Error("header value in output")
	}
}

func TestGenerate_RejectsBadHeaderName(t *testing.T) {
	if _, err := Generate(Options{OtelDir: testDir, Forward: &Forward{Endpoint: "https://o.example.invalid", HeaderNames: []string{"a b"}}}); err == nil {
		t.Error("bad header name accepted")
	}
}

func TestGenerate_AllowlistExcludesPersonalData(t *testing.T) {
	out, _ := gen(t, Options{})
	for _, k := range []string{"user.email", "user.account_uuid", "user.account_id", "user.id", "organization.id"} {
		for _, list := range [][]string{allowedAttributes, allowedResourceAttributes} {
			for _, a := range list {
				if a == k {
					t.Errorf("%s in allowlist", k)
				}
			}
		}
		if strings.Contains(out, k) {
			t.Errorf("output mentions %s", k)
		}
	}
}

func TestGenerate_AllowlistSizes(t *testing.T) {
	if len(allowedAttributes) != 20 || len(allowedResourceAttributes) != 7 {
		t.Errorf("allowlists have %d and %d keys, want 20 and 7", len(allowedAttributes), len(allowedResourceAttributes))
	}
}

func TestStripKeepsLane(t *testing.T) {
	out, _ := gen(t, Options{})
	if !strings.Contains(out, `lighthouse\\.lane`) {
		t.Error("lighthouse.lane is not in the generated strip allowlist")
	}
}

func TestStripDropsToolDetails(t *testing.T) {
	out, _ := gen(t, Options{})
	if strings.Contains(out, "tool_parameters") {
		t.Error("tool_parameters is in the generated config")
	}
}

func TestGenerate_FileExporter(t *testing.T) {
	_, p := gen(t, Options{OtelDir: "/state/otel"})
	f := p.Exporters[fileLogs]
	if f["path"] != "/state/otel/lighthouse-logs.jsonl" || f["format"] != "json" || f["create_directory"] != true || f["directory_permissions"] != "0700" {
		t.Errorf("%s = %v", fileLogs, f)
	}
	rot, _ := f["rotation"].(map[string]any)
	if rot["max_megabytes"] != 50 || rot["max_days"] != 7 || rot["max_backups"] != 3 {
		t.Errorf("rotation = %v", rot)
	}
}

func TestGenerate_ReceiversAndDeterminism(t *testing.T) {
	out, _ := gen(t, Options{OtelDir: testDir})
	for _, want := range []string{"127.0.0.1:4317", "127.0.0.1:4318"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s", want)
		}
	}
	again, _ := Generate(Options{OtelDir: testDir})
	if again != out {
		t.Error("output not deterministic")
	}
}

func TestGenerate_FilterAndStripPatterns(t *testing.T) {
	out, _ := gen(t, Options{})
	for _, want := range []string{`event\\.name`, "api_request", "codex.sse_event", "response.completed", "keep_matching_keys", `gen_ai\\.usage\\.input_tokens`} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q", want)
		}
	}
}

func TestGenerate_RejectsRelativeOtelDir(t *testing.T) {
	for _, d := range []string{"", "otel", "./otel"} {
		if _, err := Generate(Options{OtelDir: d}); err == nil {
			t.Errorf("OtelDir %q accepted", d)
		}
	}
}

func TestGenerate_RejectsBadEndpoint(t *testing.T) {
	for _, ep := range []string{"", "ftp://x.example.invalid", "otel.example.invalid:4318", "http://a b.example.invalid", "http://"} {
		if _, err := Generate(Options{OtelDir: testDir, Forward: &Forward{Endpoint: ep}}); err == nil {
			t.Errorf("endpoint %q accepted", ep)
		}
	}
	if _, err := Generate(Options{OtelDir: testDir, Forward: &Forward{Endpoint: "https://o.example.invalid", Protocol: "udp"}}); err == nil {
		t.Error("protocol udp accepted")
	}
}

func TestGenerate_PrivacyProcessorsPropagateErrors(t *testing.T) {
	_, p := gen(t, Options{Forward: &Forward{Endpoint: testEndpoint}})
	for _, name := range []string{"filter/lighthouse", "transform/strip", "filter/forward"} {
		if got := p.Processors[name].ErrorMode; got != "propagate" {
			t.Errorf("%s error_mode = %q, want propagate (an OTTL error must drop, not leak)", name, got)
		}
	}
}

// wantFilter is the exact drop condition: every branch (event.name, body, event.kind) guards
// against nil and a non-string value before it compares, so an odd record is not kept by error.
const wantFilter = `not (` +
	`((attributes["event.name"] != nil and IsString(attributes["event.name"]) and IsMatch(attributes["event.name"], "^(claude_code\\.)?api_request$"))` +
	` or (body != nil and IsString(body) and IsMatch(body.string, "^(claude_code\\.)?api_request$")))` +
	` or (((attributes["event.name"] != nil and IsString(attributes["event.name"]) and attributes["event.name"] == "codex.sse_event")` +
	` or (body != nil and IsString(body) and body.string == "codex.sse_event"))` +
	` and attributes["event.kind"] != nil and attributes["event.kind"] == "response.completed"))`

func TestGenerate_FilterGuardsNilAndNonString(t *testing.T) {
	out, _ := gen(t, Options{})
	var cfg struct {
		Processors struct {
			Filter struct {
				Logs struct {
					LogRecord []string `yaml:"log_record"`
				} `yaml:"logs"`
			} `yaml:"filter/lighthouse"`
		} `yaml:"processors"`
	}
	if err := yaml.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Processors.Filter.Logs.LogRecord; len(got) != 1 || got[0] != wantFilter {
		t.Errorf("filter condition = %q\nwant %q", got, wantFilter)
	}
}

func TestGenerate_RejectsNegativeRotation(t *testing.T) {
	for _, o := range []Options{{OtelDir: testDir, MaxSizeMB: -1}, {OtelDir: testDir, MaxAgeDays: -1}} {
		if _, err := Generate(o); err == nil {
			t.Errorf("%+v accepted", o)
		}
	}
}

// Classification: fails when an endpoint with credentials or a token in the query is accepted,
// or when an error echoes it.
func TestGenerate_RejectsEndpointWithSecretAndNeverEchoesIt(t *testing.T) {
	for _, ep := range []string{"https://u:tok-not-real@o.example.invalid", "https://o.example.invalid/v1?token=tok-not-real", "https://o.example.invalid/#tok-not-real", "https://o.example.invalid?"} {
		_, err := Generate(Options{OtelDir: testDir, Forward: &Forward{Endpoint: ep}})
		if err == nil {
			t.Errorf("endpoint %q accepted", ep)
			continue
		}
		if strings.Contains(err.Error(), "tok-not-real") || strings.Contains(err.Error(), "o.example.invalid") {
			t.Errorf("error echoes the endpoint: %v", err)
		}
	}
}
