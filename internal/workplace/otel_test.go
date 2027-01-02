package workplace

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestMergeResourceAttributes(t *testing.T) {
	cases := []struct {
		name string
		user string
		ours map[string]string
		want string
	}{
		{"ours win, order kept", "a=1,b=2", map[string]string{"b": "9", "c": "3"}, "a=1,b=9,c=3"},
		{"empty user", "", map[string]string{"x": "1"}, "x=1"},
		{"empty entry dropped, bytes kept", "k=v%2Cw,", map[string]string{}, "k=v%2Cw"},
		{"junk dropped", "junk,a=1", map[string]string{"a": "2"}, "a=2"},
		{"stale lighthouse key dropped", "lighthouse.issue=9,a=1", map[string]string{"lighthouse.repo": "o/r"}, "a=1,lighthouse.repo=o/r"},
		{"every lighthouse key dropped", "lighthouse.chain_part=plan,lighthouse.x=1,lighthousex=2", map[string]string{}, "lighthousex=2"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := MergeResourceAttributes(c.user, c.ours); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestNewTraceparentFormat(t *testing.T) {
	re := regexp.MustCompile(`^00-([0-9a-f]{32})-[0-9a-f]{16}-01$`)
	raw := bytes.Repeat([]byte{0x01}, 24)
	id, tp, err := NewTraceparent(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	m := re.FindStringSubmatch(tp)
	if m == nil || m[1] != id {
		t.Fatalf("traceparent %q, id %q", tp, id)
	}
	if _, _, err := NewTraceparent(bytes.NewReader(make([]byte, 24))); err == nil {
		t.Fatal("all-zero ids must fail")
	}
	zeroTrace := append(make([]byte, 16), bytes.Repeat([]byte{1}, 8)...)
	if _, _, err := NewTraceparent(bytes.NewReader(zeroTrace)); err == nil {
		t.Fatal("zero trace id must fail")
	}
	zeroSpan := append(bytes.Repeat([]byte{1}, 16), make([]byte, 8)...)
	if _, _, err := NewTraceparent(bytes.NewReader(zeroSpan)); err == nil {
		t.Fatal("zero span id must fail")
	}
	if _, _, err := NewTraceparent(bytes.NewReader([]byte{1, 2})); err == nil {
		t.Fatal("short reader must fail")
	}
}

const (
	envResourceAttrs = "OTEL_RESOURCE_ATTRIBUTES"
	envTracesEnd     = "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"
)

func settingsEnv(t *testing.T, o OtelSpec) (map[string]string, string) {
	t.Helper()
	b, err := o.SettingsJSON()
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	return got.Env, string(b)
}

func TestSettingsJSONHasNoSecrets(t *testing.T) {
	o := OtelSpec{Endpoint: "http://127.0.0.1:4318", Repo: "o/r", Issue: 7, RunID: 42, ChainPart: "plan", Lane: "a", UserResourceAttrs: "team=x"}
	env, raw := settingsEnv(t, o)
	for _, k := range []string{
		"CLAUDE_CODE_ENABLE_TELEMETRY", "CLAUDE_CODE_ENHANCED_TELEMETRY_BETA", "OTEL_LOGS_EXPORTER", "OTEL_METRICS_EXPORTER", "OTEL_TRACES_EXPORTER",
		"OTEL_EXPORTER_OTLP_PROTOCOL", "OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", envTracesEnd, "OTEL_LOG_TOOL_DETAILS", envResourceAttrs,
	} {
		if env[k] == "" {
			t.Errorf("missing %s", k)
		}
	}
	if env[envTracesEnd] != o.Endpoint+"/v1/traces" {
		t.Errorf("traces endpoint %q", env[envTracesEnd])
	}
	want := "team=x,lighthouse.chain_part=plan,lighthouse.issue=7,lighthouse.lane=a,lighthouse.repo=o/r,lighthouse.run_id=42"
	if env[envResourceAttrs] != want {
		t.Errorf("attrs %q, want %q", env[envResourceAttrs], want)
	}
	if strings.Contains(raw, "HEADERS") || strings.Contains(raw, "TOKEN") {
		t.Errorf("secrets in output: %s", raw)
	}
}

func TestSettingsJSONOmitsEmptyChainPartAndIssue(t *testing.T) {
	_, raw := settingsEnv(t, OtelSpec{Endpoint: "e", Repo: "r", RunID: 1, Lane: "l", UserResourceAttrs: "lighthouse.issue=9,lighthouse.chain_part=plan"})
	if strings.Contains(raw, "chain_part") || strings.Contains(raw, "lighthouse.issue") {
		t.Errorf("empty chain_part/issue must be omitted: %s", raw)
	}
}

func TestUserResourceAttributesFallbacks(t *testing.T) {
	dir := t.TempDir()
	getenv := func(k string) string {
		if k == envResourceAttrs {
			return "from=env"
		}
		return ""
	}
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cases := []struct{ name, path, want string }{
		{"empty settings value wins", write("d.json", `{"env":{"OTEL_RESOURCE_ATTRIBUTES":""}}`), ""},
		{"settings win", write("a.json", `{"env":{"OTEL_RESOURCE_ATTRIBUTES":"from=settings"}}`), "from=settings"},
		{"missing file", filepath.Join(dir, "nope.json"), "from=env"},
		{"broken json", write("b.json", `{`), "from=env"},
		{"no env", write("c.json", `{"x":1}`), "from=env"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := UserResourceAttributes(c.path, getenv); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestSettingsJSONSignalEndpoints(t *testing.T) {
	for _, base := range []string{"http://h:4318", "http://h:4318/"} {
		env, _ := settingsEnv(t, OtelSpec{Endpoint: base, Repo: "r", RunID: 1, Lane: "l"})
		want := map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT":         "http://h:4318" + strings.TrimPrefix(base, "http://h:4318"),
			"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT":    "http://h:4318/v1/logs",
			"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": "http://h:4318/v1/metrics",
			envTracesEnd:                          "http://h:4318/v1/traces",
		}
		for k, v := range want {
			if env[k] != v {
				t.Errorf("base %q: %s = %q, want %q", base, k, env[k], v)
			}
		}
	}
}

func TestSettingsJSONPinsProtocolPerSignal(t *testing.T) {
	env, _ := settingsEnv(t, OtelSpec{Endpoint: "http://h:4318", Repo: "r", RunID: 1, Lane: "l"})
	for _, k := range []string{
		"OTEL_EXPORTER_OTLP_PROTOCOL", "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL",
		"OTEL_EXPORTER_OTLP_METRICS_PROTOCOL", "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL",
	} {
		if env[k] != "http/protobuf" {
			t.Errorf("%s = %q, want http/protobuf", k, env[k])
		}
	}
}
