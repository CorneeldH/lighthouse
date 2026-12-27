package initcmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/prompt"
)

const (
	otelForwardURL  = "https://otel.example.invalid:4318"
	otelSentinel    = "Bearer test-token-not-real"
	otelTableHeader = "[otel_collector]"
	otelHeaderName  = "Authorization"
	otelConfigName  = "otelcol.yaml"
	otelFakeBin     = "/opt/otel/otelcol-contrib"
	otelUnitName    = "lighthouse-otelcol.service"
	otelEnableCmd   = "systemctl --user enable --now lighthouse-otelcol.service"
)

type otRun struct {
	dir      string
	path     string
	state    string
	unitDir  string
	out, err bytes.Buffer
}

// newOT sets up a host.toml in its own directory (content "" means no file).
func newOT(t *testing.T, content string) *otRun {
	t.Helper()
	dir := t.TempDir()
	r := &otRun{dir: dir, path: filepath.Join(dir, "host.toml"), state: filepath.Join(dir, "state", "dispatch"), unitDir: filepath.Join(dir, "units")}
	if content != "" {
		if err := os.WriteFile(r.path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// tomlString is a TOML basic string: a TMPDIR such as `lh link\x` holds a backslash.
func tomlString(s string) string { return strconv.Quote(s) }

// unitArg is a word of ExecStart= as the unit writes it: quoted when it holds a space or backslash.
func unitArg(s string) string {
	if strings.ContainsAny(s, " \"\\;") {
		return strconv.Quote(s)
	}
	return s
}

func userEnv(endpoint, protocol string, names ...string) func() (string, string, []string, error) {
	return func() (string, string, []string, error) { return endpoint, protocol, names, nil }
}

func (r *otRun) offer(t *testing.T, answers string, mod func(*Options)) {
	t.Helper()
	o := Options{
		HostTOML:    r.path,
		Out:         &r.out,
		Err:         &r.err,
		ReadUserEnv: userEnv("", ""),
		StateDir:    func() (string, error) { return r.state, nil },
		HasSystemd:  func() bool { return false },
		UnitDir:     func() (string, error) { return r.unitDir, nil },
		LookPath:    func(string) (string, error) { return otelFakeBin, nil },
	}
	if mod != nil {
		mod(&o)
	}
	if err := offerOtelCollector(o, prompt.NewReader(strings.NewReader(answers))); err != nil {
		t.Fatal(err)
	}
}

func (r *otRun) file(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(r.path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (r *otRun) config(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.dir, otelConfigName))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (r *otRun) questions() int { return strings.Count(r.out.String(), "OTel-collector") }

func mustContain(t *testing.T, what, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("%s lacks %q:\n%s", what, w, got)
		}
	}
}

func TestOfferOtelCollector_NoIsRecordedAndNotAskedAgain(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "n\n", nil)
	mustContain(t, "host.toml", r.file(t), otelTableHeader+"\nenabled = false\n")
	r.offer(t, "y\n", nil)
	if r.questions() != 1 {
		t.Errorf("questions = %d, want 1", r.questions())
	}
	if _, err := os.Stat(filepath.Join(r.dir, otelConfigName)); err == nil {
		t.Error("a no wrote a config")
	}
}

func TestOfferOtelCollector_YesWritesTableAndConfig0600(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "y\n", nil)
	got := r.file(t)
	mustContain(t, "host.toml", got, "# mine\n", otelTableHeader+"\n")
	oc, err := hostconfig.LoadOtelCollector(r.path)
	if err != nil || !oc.Enabled || oc.Forward != "" {
		t.Fatalf("LoadOtelCollector = %+v, %v", oc, err)
	}
	fi, err := os.Stat(filepath.Join(r.dir, otelConfigName))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("config mode = %v, want 0600", fi.Mode().Perm())
	}
	mustContain(t, "config", r.config(t), "file/logs", filepath.Join(r.state, "otel"))
}

func TestOfferOtelCollector_EndpointFromUserSettingsIsProposedNotApplied(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "y\n\n", func(o *Options) { o.ReadUserEnv = userEnv(otelForwardURL, "http/protobuf") })
	oc, err := hostconfig.LoadOtelCollector(r.path)
	if err != nil || oc.Forward != "" {
		t.Fatalf("no answer must leave forward unset: %+v, %v", oc, err)
	}
	mustContain(t, "output", r.out.String(), otelForwardURL)
	mustContain(t, "output", r.out.String(), "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318")
}

func TestOfferOtelCollector_ConfirmedEndpointIsForward(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "y\ny\n", func(o *Options) { o.ReadUserEnv = userEnv(otelForwardURL, "http/protobuf") })
	oc, err := hostconfig.LoadOtelCollector(r.path)
	if err != nil || oc.Forward != otelForwardURL {
		t.Fatalf("forward = %+v, %v", oc, err)
	}
	mustContain(t, "config", r.config(t), "otlphttp/forward")
}

// Classification: fails when the raw header string of settings.json (value included) reaches the
// output, host.toml or the config; the sentinel travels the real readUserEnv path.
func TestOfferOtelCollector_HeaderValueNeverReachesOutput(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	body := `{"env":{"OTEL_EXPORTER_OTLP_ENDPOINT":"` + otelForwardURL + `","` + envOTLPHeaders + `":"` + otelHeaderName + `=` + otelSentinel + `"}}`
	if err := os.WriteFile(filepath.Join(cfg, "settings.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newOT(t, hostBase)
	r.offer(t, "y\ny\n", func(o *Options) { o.ReadUserEnv = nil })
	for name, got := range map[string]string{"output": r.out.String() + r.err.String(), "host.toml": r.file(t), "config": r.config(t)} {
		for _, frag := range []string{otelSentinel, "test-token-not-real", "Bearer"} {
			if strings.Contains(got, frag) {
				t.Errorf("%s holds %q of the header value", name, frag)
			}
		}
	}
	mustContain(t, "config", r.config(t), "${env:LIGHTHOUSE_OTEL_FORWARD_AUTHORIZATION}")
}

func TestOfferOtelCollector_HeaderNamesNeverValues(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "y\ny\n", func(o *Options) { o.ReadUserEnv = userEnv(otelForwardURL, "", otelHeaderName, "x-api-key") })
	oc, err := hostconfig.LoadOtelCollector(r.path)
	if err != nil || strings.Join(oc.Headers, ",") != otelHeaderName+",x-api-key" {
		t.Fatalf("headers = %+v, %v", oc, err)
	}
	mustContain(t, "output", r.out.String(), "LIGHTHOUSE_OTEL_FORWARD_AUTHORIZATION=", "LIGHTHOUSE_OTEL_FORWARD_X_API_KEY=", "otelcol.env")
}

func TestOfferOtelCollector_NoHostTomlIsSilent(t *testing.T) {
	r := newOT(t, "")
	r.offer(t, "y\n", nil)
	if r.out.Len() != 0 || r.err.Len() != 0 {
		t.Errorf("output without host.toml: %q %q", r.out.String(), r.err.String())
	}
	if _, err := os.Stat(r.path); err == nil {
		t.Error("host.toml was created")
	}
}

func TestOfferOtelCollector_WorktreeOnlySkips(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "y\n", func(o *Options) { o.WorktreeOnly = true })
	if r.file(t) != hostBase || r.out.Len() != 0 {
		t.Errorf("WorktreeOnly changed something:\n%s", r.file(t))
	}
}

func TestOfferOtelCollector_AgentsviewDecidedStillAsksOtel(t *testing.T) {
	r := newOT(t, hostBase+"[agentsview]\nenabled = false\n")
	r.offer(t, "y\n", nil)
	if r.questions() != 1 {
		t.Errorf("questions = %d, want 1", r.questions())
	}
	mustContain(t, "host.toml", r.file(t), otelTableHeader)
}

func TestOfferOtelCollector_YesDoesNotSetForward(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "", func(o *Options) { o.Yes = true; o.ReadUserEnv = userEnv(otelForwardURL, "", otelHeaderName) })
	oc, err := hostconfig.LoadOtelCollector(r.path)
	if err != nil || !oc.Enabled || oc.Forward != "" || len(oc.Headers) != 0 {
		t.Fatalf("--yes must enable without forward: %+v, %v", oc, err)
	}
}

func TestOfferOtelCollector_SetsTelemetryOtelDirAndCreatesDir0700(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "y\n", nil)
	tel, err := hostconfig.LoadTelemetry(r.path)
	if err != nil || tel.OtelDir != filepath.Join(r.state, "otel") {
		t.Fatalf("otel_dir = %q, %v", tel.OtelDir, err)
	}
	fi, err := os.Stat(tel.OtelDir)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Errorf("dir mode = %v, want 0700", fi.Mode().Perm())
	}
}

func TestOfferOtelCollector_ExistingOtelDirIsKept(t *testing.T) {
	own := filepath.Join(t.TempDir(), "mine")
	r := newOT(t, hostBase+"[telemetry]\notel_dir = "+tomlString(own)+"\n")
	r.offer(t, "y\n", nil)
	tel, err := hostconfig.LoadTelemetry(r.path)
	if err != nil || tel.OtelDir != own {
		t.Fatalf("otel_dir = %q, %v", tel.OtelDir, err)
	}
	mustContain(t, "config", r.config(t), own)
}

func TestOfferOtelCollector_ExistingTelemetryTableGetsOtelDirKey(t *testing.T) {
	for name, content := range map[string]string{
		"table":    hostBase + "[telemetry]\nproposals_repo = \"a/b\"\n",
		"no table": hostBase,
	} {
		t.Run(name, func(t *testing.T) {
			r := newOT(t, content)
			r.offer(t, "y\n", nil)
			got := r.file(t)
			if n := strings.Count(got, "[telemetry]"); n != 1 {
				t.Errorf("[telemetry] headers = %d, want 1:\n%s", n, got)
			}
			tel, err := hostconfig.LoadTelemetry(r.path)
			if err != nil || tel.OtelDir == "" {
				t.Fatalf("otel_dir missing: %+v, %v\n%s", tel, err, got)
			}
			if strings.Contains(content, "proposals_repo") && tel.ProposalsRepo != "a/b" {
				t.Errorf("proposals_repo lost:\n%s", got)
			}
		})
	}
}

func TestOfferOtelCollector_ForwardEqualToReceiverIsRejected(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "y\ny\n", func(o *Options) { o.ReadUserEnv = userEnv("http://localhost:4318", "") })
	oc, err := hostconfig.LoadOtelCollector(r.path)
	if err != nil || oc.Forward != "" {
		t.Fatalf("a looping forward was written: %+v, %v", oc, err)
	}
	mustContain(t, "stderr", r.err.String(), "eigen ontvanger")
}

func TestOfferOtelCollector_GrpcProtocolFromUserEnvChoosesOtlpExporter(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "y\ny\n", func(o *Options) { o.ReadUserEnv = userEnv("https://otel.example.invalid:4317", "grpc") })
	oc, err := hostconfig.LoadOtelCollector(r.path)
	if err != nil || oc.Protocol != "grpc" {
		t.Fatalf("protocol = %+v, %v", oc, err)
	}
	mustContain(t, "config", r.config(t), "otlp/forward")
}

func TestOfferOtelCollector_GrpcUserEnvShowsMatchingReceiverLine(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "y\n\n", func(o *Options) { o.ReadUserEnv = userEnv("https://otel.example.invalid:4317", "grpc") })
	mustContain(t, "output", r.out.String(), "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4317")
}

func TestOfferOtelCollector_NeverTouchesUserSettings(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	settings := filepath.Join(cfg, "settings.json")
	const body = `{"env":{"OTEL_EXPORTER_OTLP_ENDPOINT":"` + otelForwardURL + `","` + envOTLPHeaders + `":"Authorization=` + otelSentinel + `"}}`
	if err := os.WriteFile(settings, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	r := newOT(t, hostBase)
	r.offer(t, "y\ny\n", func(o *Options) { o.ReadUserEnv = nil })
	got, err := os.ReadFile(settings)
	if err != nil || string(got) != body {
		t.Errorf("settings.json changed: %s, %v", got, err)
	}
	oc, err := hostconfig.LoadOtelCollector(r.path)
	if err != nil || oc.Forward != otelForwardURL || strings.Join(oc.Headers, ",") != otelHeaderName {
		t.Fatalf("real readUserEnv: %+v, %v", oc, err)
	}
	if strings.Contains(r.out.String()+r.err.String()+r.file(t)+r.config(t), otelSentinel) {
		t.Error("the header value leaked")
	}
}

func TestOfferOtelCollector_UpgradeOnlyNotes(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "y\n", func(o *Options) { o.Upgrade = true })
	if r.file(t) != hostBase {
		t.Errorf("--upgrade wrote:\n%s", r.file(t))
	}
	mustContain(t, "stderr", r.err.String(), otelTableHeader)
}

func TestParseOtelEnv(t *testing.T) {
	for _, tc := range []struct {
		name     string
		env      map[string]string
		endpoint string
		protocol string
		names    string
	}{
		{"empty", nil, "", "", ""},
		{"all", map[string]string{
			"OTEL_EXPORTER_OTLP_ENDPOINT": otelForwardURL, "OTEL_EXPORTER_OTLP_PROTOCOL": "grpc",
			envOTLPHeaders: "Authorization=" + strings.ReplaceAll(otelSentinel, " ", "%20") + ", x-api-key=k=1",
		}, otelForwardURL, "grpc", "Authorization,x-api-key"},
		{"no equals sign", map[string]string{envOTLPHeaders: "broken,=x"}, "", "", ""},
		{"comma in a value is no name", map[string]string{envOTLPHeaders: "Authorization=Basic a,b=c"}, "", "", "Authorization"},
		{"invalid name skipped", map[string]string{envOTLPHeaders: "bad name=1,ok=2"}, "", "", "ok"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ep, proto, names := parseOtelEnv(tc.env)
			if ep != tc.endpoint || proto != tc.protocol || strings.Join(names, ",") != tc.names {
				t.Errorf("got %q %q %v", ep, proto, names)
			}
			if strings.Contains(strings.Join(names, ","), otelSentinel) {
				t.Error("value in names")
			}
		})
	}
}

func TestOfferOtelCollector_EmptyAnswerRecordsNothing(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "\n", nil)
	r.offer(t, "", nil)
	if r.file(t) != hostBase {
		t.Errorf("an empty answer wrote:\n%s", r.file(t))
	}
	if r.questions() != 2 {
		t.Errorf("questions = %d, want 2 (asked again)", r.questions())
	}
}

func TestOfferOtelCollector_UnconfirmedForwardWarnsOldEndpointGetsNothing(t *testing.T) {
	r := newOT(t, hostBase)
	r.offer(t, "", func(o *Options) { o.Yes = true; o.ReadUserEnv = userEnv(otelForwardURL, "") })
	mustContain(t, "output", r.out.String(), "Let op", otelForwardURL+" ontvangt niets", "forward = ")
}

func TestOfferOtelCollector_MissingHostTomlTouchesNothing(t *testing.T) {
	r := newOT(t, "")
	r.offer(t, "", func(o *Options) {
		o.Yes = true
		o.ReadUserEnv = func() (string, string, []string, error) { t.Fatal("user env read"); return "", "", nil, nil }
		o.StateDir = func() (string, error) { t.Fatal("state dir read"); return "", nil }
	})
}

func TestOffer_NoSystemdPrintsConfigOnly(t *testing.T) {
	r := newOT(t, "[host]\n")
	r.offer(t, "y\n", nil)
	if _, err := os.Stat(filepath.Join(r.unitDir, otelUnitName)); !os.IsNotExist(err) {
		t.Fatalf("unit written without systemd: %v", err)
	}
	mustContain(t, "out", r.out.String(), "Geen systemd", "otelcol-contrib --config=")
	if strings.Contains(r.out.String(), otelEnableCmd) {
		t.Errorf("enable command shown without systemd:\n%s", r.out.String())
	}
	_ = r.config(t)
}

func TestOffer_SystemdWritesUnitAndShowsEnableCommand(t *testing.T) {
	r := newOT(t, "[host]\n")
	r.offer(t, "y\n", func(o *Options) { o.HasSystemd = func() bool { return true } })
	b, err := os.ReadFile(filepath.Join(r.unitDir, otelUnitName))
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, "unit", string(b), "ExecStart="+otelFakeBin+" "+unitArg("--config="+filepath.Join(r.dir, otelConfigName)), "otelcol.env")
	mustContain(t, "out", r.out.String(), otelEnableCmd)
}

func TestOffer_SystemdWithoutBinaryNotesAndStillWritesUnit(t *testing.T) {
	r := newOT(t, "[host]\n")
	r.offer(t, "y\n", func(o *Options) {
		o.HasSystemd = func() bool { return true }
		o.LookPath = func(string) (string, error) { return "", os.ErrNotExist }
	})
	if _, err := os.Stat(filepath.Join(r.unitDir, otelUnitName)); err != nil {
		t.Fatal(err)
	}
	mustContain(t, "err", r.err.String(), "otelcol-contrib", "installeer")
}

func TestOffer_UnitWriteFailureDegradesToNote(t *testing.T) {
	r := newOT(t, "[host]\n")
	blocker := filepath.Join(r.dir, "blocker")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r.offer(t, "y\n", func(o *Options) {
		o.HasSystemd = func() bool { return true }
		o.UnitDir = func() (string, error) { return filepath.Join(blocker, "sub"), nil }
	})
	mustContain(t, "err", r.err.String(), "note: de systemd-unit is niet geschreven")
	mustContain(t, "out", r.out.String(), "otelcol-contrib --config=")
	if !strings.Contains(r.file(t), otelTableHeader) {
		t.Error("host.toml not written")
	}
}

func TestOfferOtelCollector_EndpointWithSecretIsNeverPrintedOrForwarded(t *testing.T) {
	const secret = "tok-not-real"
	r := newOT(t, hostBase)
	r.offer(t, "y\ny\n", func(o *Options) { o.ReadUserEnv = userEnv("https://u:"+secret+"@o.example.invalid", "") })
	oc, err := hostconfig.LoadOtelCollector(r.path)
	if err != nil || oc.Forward != "" {
		t.Fatalf("forward = %+v, %v", oc, err)
	}
	for name, got := range map[string]string{"output": r.out.String() + r.err.String(), "host.toml": r.file(t), "config": r.config(t)} {
		if strings.Contains(got, secret) {
			t.Errorf("%s holds the endpoint secret", name)
		}
	}
	mustContain(t, "output", r.out.String(), "Let op")
}

// enabledOT sets up an enabled [otel_collector] (extra lines under the table) with otel_dir.
func enabledOT(t *testing.T, extra string) *otRun {
	t.Helper()
	r := newOT(t, "")
	body := hostBase + "[telemetry]\notel_dir = " + tomlString(filepath.Join(r.dir, "otel")) + "\n\n" + otelTableHeader + "\n" + extra
	if err := os.WriteFile(r.path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestOfferOtelCollector_RefreshRegeneratesConfigFromHostToml(t *testing.T) {
	r := enabledOT(t, "max_size_mb = 7\nforward = \""+otelForwardURL+"\"\nforward_protocol = \"grpc\"\nheaders = [\"x-api-key\"]\n")
	r.offer(t, "", nil)
	mustContain(t, "config", r.config(t), "max_megabytes: 7", "otlp/forward", otelForwardURL, "LIGHTHOUSE_OTEL_FORWARD_X_API_KEY")
	fi, err := os.Stat(filepath.Join(r.dir, otelConfigName))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("config: %v, %v", fi, err)
	}
	first := r.config(t)
	r.out.Reset()
	r.offer(t, "", nil)
	if r.config(t) != first || strings.Contains(r.out.String(), "Wrote") {
		t.Errorf("second run is not idempotent:\n%s", r.out.String())
	}
}

func TestOfferOtelCollector_RefreshFollowsAnEditedHostToml(t *testing.T) {
	r := enabledOT(t, "max_size_mb = 7\n")
	r.offer(t, "", nil)
	edited := strings.Replace(r.file(t), "max_size_mb = 7", "max_size_mb = 9", 1)
	if err := os.WriteFile(r.path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	r.offer(t, "", nil)
	mustContain(t, "config", r.config(t), "max_megabytes: 9")
}

func TestOfferOtelCollector_RefreshOffOrUpgradeWritesNothing(t *testing.T) {
	off := newOT(t, hostBase+otelTableHeader+"\nenabled = false\n")
	off.offer(t, "", nil)
	up := enabledOT(t, "")
	up.offer(t, "", func(o *Options) { o.Upgrade = true })
	for name, r := range map[string]*otRun{"off": off, "upgrade": up} {
		if _, err := os.Stat(filepath.Join(r.dir, otelConfigName)); err == nil {
			t.Errorf("%s wrote a config", name)
		}
	}
	mustContain(t, "stderr", up.err.String(), "lighthouse init", otelConfigName)
}

func TestOfferOtelCollector_RefreshForwardEqualToReceiverIsOneNote(t *testing.T) {
	r := enabledOT(t, "forward = \"http://127.0.0.1:4318\"\n")
	r.offer(t, "", nil)
	mustContain(t, "stderr", r.err.String(), "niet vernieuwd", "own receiver")
	if _, err := os.Stat(filepath.Join(r.dir, otelConfigName)); err == nil {
		t.Error("a looping config was written")
	}
}
