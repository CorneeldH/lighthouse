package initcmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/otelcollector"
	"github.com/CorneeldH/lighthouse/internal/otelenv"
	"github.com/CorneeldH/lighthouse/internal/prompt"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
)

const (
	otelTable      = "[otel_collector]"
	otelConfigFile = "otelcol.yaml"
	otelEnvFile    = "otelcol.env"
	otelSubdir     = "otel"
	otelUnitFile   = "lighthouse-otelcol.service"
	otelBinary     = "otelcol-contrib"
	protoGRPC      = "grpc"
	// userSettingsName is the file name of the user settings of Claude Code.
	userSettingsName = "settings.json"

	envOTLPEndpoint = "OTEL_EXPORTER_OTLP_ENDPOINT"
	envOTLPProtocol = "OTEL_EXPORTER_OTLP_PROTOCOL"
	envOTLPHeaders  = "OTEL_EXPORTER_OTLP_HEADERS"
)

// otelPlan is what the confirmed answers add to host.toml and the generated config.
type otelPlan struct {
	dir      string // [telemetry] otel_dir, the existing one or the proposed one
	addDir   bool   // otel_dir is not in host.toml yet
	forward  *otelcollector.Forward
	protocol string // the protocol of the user env, as read
	endpoint string // the endpoint found in the user env, "" when none or rejected
	// endpointRejected is true when settings.json holds an endpoint that cannot be a forward
	// (credentials or a query in the URL); its value is never printed.
	endpointRejected bool
}

// offerOtelCollector proposes the local OTel collector in host.toml, after offerAgentsview.
// --yes enables it but never confirms a forward endpoint; --upgrade only notes.
func offerOtelCollector(o Options, in *prompt.Reader) error {
	if o.WorktreeOnly {
		return nil
	}
	content, oc, ok := otelHost(o)
	if !ok {
		return nil
	}
	if oc.Decided {
		return refreshOtelCollector(o, oc)
	}
	if o.Upgrade {
		_, _ = fmt.Fprintf(o.Err, "note: host.toml heeft geen %s-tabel; draai init zonder --upgrade om de lokale OTel-collector voor te stellen\n", otelTable)
		return nil
	}
	switch otelAnswer(o, in) {
	case answerYes:
		return enableOtelCollector(o, in, content)
	case answerNo:
		merged := appendTable(content, otelTable+"\nenabled = false\n")
		if !mergeChecked(o, content, merged) {
			return nil
		}
		return writeOtelHost(o, merged)
	case answerUnknown:
		_, _ = fmt.Fprintln(o.Err, "note: antwoord niet herkend; er is niets gewijzigd")
	}
	return nil
}

// otelHost returns the content and the [otel_collector] table of host.toml; ok is false when the
// file is missing or the table is malformed (one note: nothing is proposed or refreshed).
func otelHost(o Options) ([]byte, hostconfig.OtelCollector, bool) {
	if o.HostTOML == "" {
		return nil, hostconfig.OtelCollector{}, false
	}
	content, err := os.ReadFile(o.HostTOML)
	if err != nil {
		return nil, hostconfig.OtelCollector{}, false
	}
	oc, err := hostconfig.LoadOtelCollector(o.HostTOML)
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: %s in %s wordt genegeerd en niets is voorgesteld: %v\n", otelTable, hostLabel(o.HostTOML), err)
		return nil, hostconfig.OtelCollector{}, false
	}
	return content, oc, true
}

// refreshOtelCollector regenerates otelcol.yaml from the decided, enabled [otel_collector] table
// and [telemetry] otel_dir, so a later edit of host.toml reaches the collector. --upgrade only
// notes; an off table, or a table without otel_dir, does nothing. A config the generator
// refuses (a forward equal to the receiver) is one note and never stops init.
func refreshOtelCollector(o Options, oc hostconfig.OtelCollector) error {
	if !oc.Enabled {
		return nil
	}
	if o.Upgrade {
		_, _ = fmt.Fprintf(o.Err, "note: de lokale OTel-collector staat aan; draai `lighthouse init` om %s te vernieuwen\n", otelConfigFile)
		return nil
	}
	tel, err := hostconfig.LoadTelemetry(o.HostTOML)
	if err != nil || tel.OtelDir == "" {
		_, _ = fmt.Fprintf(o.Err, "note: %s niet vernieuwd: [telemetry] otel_dir ontbreekt of is ongeldig\n", otelConfigFile)
		return nil
	}
	opts := otelcollector.Options{OtelDir: tel.OtelDir, MaxSizeMB: oc.MaxSizeMB, MaxAgeDays: oc.MaxAgeDays}
	if oc.Forward != "" {
		opts.Forward = &otelcollector.Forward{Endpoint: oc.Forward, Protocol: forwardProtocol(oc.Protocol), HeaderNames: oc.Headers}
	}
	if err := writeOtelConfig(o, tel.OtelDir, opts); err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: %s niet vernieuwd: %v\n", otelConfigFile, err)
	}
	return nil
}

type answer int

const (
	answerSkip answer = iota // empty: nothing is recorded, the question comes back next time
	answerYes
	answerNo
	answerUnknown
)

// otelAnswer asks the one question; --yes counts as y. An empty answer (also a closed input)
// records nothing: only an explicit n or nee is written as a no.
func otelAnswer(o Options, in *prompt.Reader) answer {
	return askAnswer(o, in, "Schakel de lokale OTel-collector in (ontvangt de telemetrie op 127.0.0.1 en schrijft alleen wat lighthouse leest)? [y/n, Enter beslist niets] ")
}

// askAnswer asks question and maps the reply; --yes counts as y.
func askAnswer(o Options, in *prompt.Reader, question string) answer {
	reply := "y"
	if !o.Yes {
		reply = in.Line(o.Out, question)
	}
	switch strings.ToLower(reply) {
	case "y", "yes":
		return answerYes
	case "":
		return answerSkip
	case "n", "nee":
		return answerNo
	}
	return answerUnknown
}

// enableOtelCollector plans, shows and writes the yes answer.
func enableOtelCollector(o Options, in *prompt.Reader, content []byte) error {
	plan, err := planOtelCollector(o, in)
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: de lokale OTel-collector is niet voorgesteld: %v\n", err)
		return nil
	}
	merged := mergeOtelCollector(content, plan)
	if !mergeChecked(o, content, merged) {
		return nil
	}
	_, _ = fmt.Fprint(o.Out, unified(content, merged, hostLabel(o.HostTOML), hostLabel(o.HostTOML)))
	// The files first: a failed write must not leave host.toml enabled without a config.
	if err := writeOtelFiles(o, plan); err != nil {
		return err
	}
	if err := writeOtelHost(o, merged); err != nil {
		return err
	}
	showOtelHints(o, plan)
	return writeOtelUnit(o)
}

// mergeChecked reports whether merged is a safe addition to content; when not, it prints one note.
func mergeChecked(o Options, content, merged []byte) bool {
	err := checkMerge(content, merged)
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: %s is niet veilig aan te vullen (%v); er is niets gewijzigd\n", hostLabel(o.HostTOML), err)
	}
	return err == nil
}

// writeOtelHost writes the checked merged content over host.toml.
func writeOtelHost(o Options, merged []byte) error {
	if err := replaceFile(o.HostTOML, merged); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(o.Out, "Wrote %s.\n", hostLabel(o.HostTOML))
	return nil
}

// planOtelCollector settles the output directory and, when the user confirms it, the forward.
func planOtelCollector(o Options, in *prompt.Reader) (otelPlan, error) {
	dir, add, err := otelDir(o)
	if err != nil {
		return otelPlan{}, err
	}
	endpoint, protocol, names := readOtelEnv(o)
	plan := otelPlan{dir: dir, addDir: add, protocol: protocol, endpoint: endpoint}
	if err := otelcollector.CheckEndpoint(endpoint); endpoint != "" && err != nil {
		// The value is never printed: it may hold a token.
		_, _ = fmt.Fprintf(o.Err, "note: het endpoint in settings.json is niet als forward voorgesteld: %v\n", err)
		plan.endpoint, plan.endpointRejected = "", true
		endpoint = ""
	}
	plan.forward = confirmForward(o, in, plan, endpoint, names)
	return plan, nil
}

// otelDir is the existing [telemetry] otel_dir, else <state dir>/otel (add true).
func otelDir(o Options) (dir string, add bool, err error) {
	tel, err := hostconfig.LoadTelemetry(o.HostTOML)
	if err != nil {
		return "", false, err
	}
	if tel.OtelDir != "" {
		return tel.OtelDir, false, nil
	}
	stateDir := o.StateDir
	if stateDir == nil {
		stateDir = func() (string, error) { return collect.DispatchStateDir(os.Getenv) }
	}
	state, err := stateDir()
	if err != nil {
		return "", false, err
	}
	return filepath.Join(state, otelSubdir), true, nil
}

// readOtelEnv reads the OTLP env of the user; an error is a note and an empty result.
func readOtelEnv(o Options) (endpoint, protocol string, names []string) {
	read := o.ReadUserEnv
	if read == nil {
		read = func() (string, string, []string, error) { return readUserEnv(o) }
	}
	endpoint, protocol, names, err := read()
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: de OTLP-instellingen van de gebruiker zijn niet gelezen: %v\n", err)
		return "", "", nil
	}
	return endpoint, protocol, names
}

// confirmForward proposes the endpoint of the user as forward. Without an interactive yes (also
// with --yes) nothing is forwarded; an endpoint the generator refuses is never proposed.
func confirmForward(o Options, in *prompt.Reader, plan otelPlan, endpoint string, names []string) *otelcollector.Forward {
	if endpoint == "" || o.Yes {
		return nil
	}
	fw := &otelcollector.Forward{Endpoint: endpoint, Protocol: forwardProtocol(plan.protocol), HeaderNames: names}
	if _, err := otelcollector.Generate(otelcollector.Options{OtelDir: plan.dir, Forward: fw}); err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: %s is niet als forward voorgesteld (eigen ontvanger of ongeldig endpoint): %v\n", endpoint, err)
		return nil
	}
	if !in.Confirm(o.Out, "Stuur een kopie van de ongewijzigde telemetrie door naar "+endpoint+"? [y/N] ") {
		return nil
	}
	return fw
}

func forwardProtocol(userProtocol string) string {
	if userProtocol == protoGRPC {
		return protoGRPC
	}
	return "http"
}

// mergeOtelCollector adds the [otel_collector] table and, when the key is missing, the
// [telemetry] otel_dir to content, without rebuilding what the user wrote.
func mergeOtelCollector(content []byte, plan otelPlan) []byte {
	out := appendTable(content, otelTable+"\n"+forwardLines(plan.forward))
	if !plan.addDir {
		return out
	}
	line := fmt.Sprintf("otel_dir = %q\n", plan.dir)
	if at, _ := tableSpot(out, "[telemetry]", "otel_dir"); at >= 0 {
		return insertAt(out, at, line)
	}
	return appendTable(out, "[telemetry]\n"+line)
}

func forwardLines(fw *otelcollector.Forward) string {
	if fw == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "forward = %q\n", fw.Endpoint)
	if fw.Protocol == protoGRPC {
		fmt.Fprintf(&b, "forward_protocol = %q\n", protoGRPC)
	}
	if len(fw.HeaderNames) > 0 {
		quoted := make([]string, len(fw.HeaderNames))
		for i, n := range fw.HeaderNames {
			quoted[i] = fmt.Sprintf("%q", n)
		}
		fmt.Fprintf(&b, "headers = [%s]\n", strings.Join(quoted, ", "))
	}
	return b.String()
}

// writeOtelFiles writes the directory and config of a confirmed plan.
func writeOtelFiles(o Options, plan otelPlan) error {
	return writeOtelConfig(o, plan.dir, otelcollector.Options{OtelDir: plan.dir, Forward: plan.forward})
}

// writeOtelConfig creates the output directory (0700) and writes the generated config (0600)
// next to host.toml; an unchanged config is left alone and not reported.
func writeOtelConfig(o Options, dir string, opts otelcollector.Options) error {
	cfg, err := otelcollector.Generate(opts)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(filepath.Dir(o.HostTOML), otelConfigFile)
	if old, err := os.ReadFile(path); err == nil && string(old) == cfg {
		return os.Chmod(path, 0o600)
	}
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(o.Out, "Wrote %s.\n", path)
	return nil
}

// showOtelHints tells what the user does by hand: the endpoint line, even when offerOtelEnv
// writes it later, and never a header value.
func showOtelHints(o Options, plan otelPlan) {
	port := "4318"
	if plan.protocol == protoGRPC {
		port = "4317"
	}
	_, _ = fmt.Fprintf(o.Out, "Zet in ~/.claude/settings.json onder `env`: %s=http://127.0.0.1:%s (het protocol blijft zoals het is).\n", envOTLPEndpoint, port)
	if plan.forward == nil {
		if plan.endpointRejected {
			_, _ = fmt.Fprintf(o.Out, "Let op: je huidige endpoint ontvangt niets meer zodra je dat doet, en init kan het niet als `forward` zetten (geen gegevens of query in de URL); zet een schone URL in %s van host.toml, eerst forward, daarna pas de regel in settings.json.\n", otelTable)
		}
		if plan.endpoint != "" {
			_, _ = fmt.Fprintf(o.Out, "Let op: je huidige endpoint %s ontvangt niets meer zodra je dat doet, tot `forward = %q` in %s van host.toml staat; zet eerst forward, daarna pas de regel in settings.json.\n", plan.endpoint, plan.endpoint, otelTable)
		}
		return
	}
	_, _ = fmt.Fprintf(o.Out, "Het oude endpoint %s is nu `forward`: de collector stuurt de ongewijzigde stroom daarheen.\n", plan.forward.Endpoint)
	envFile := filepath.Join(filepath.Dir(hostLabel(o.HostTOML)), otelEnvFile)
	for _, n := range plan.forward.HeaderNames {
		_, _ = fmt.Fprintf(o.Out, "Zet %s=<waarde van de header %s> in %s (0600, door de unit geladen).\n", otelcollector.ForwardEnvName(n), n, envFile)
	}
}

// readUserEnv reads the OTLP part of the user env. Only header names leave this function,
// never a value.
func readUserEnv(o Options) (endpoint, protocol string, headerNames []string, err error) {
	env, err := readUserSettingsEnv(o)
	if err != nil {
		return "", "", nil, err
	}
	endpoint, protocol, headerNames = parseOtelEnv(env)
	return endpoint, protocol, headerNames, nil
}

// readUserAttributes is OTEL_RESOURCE_ATTRIBUTES of the user env.
func readUserAttributes(o Options) (string, error) {
	env, err := readUserSettingsEnv(o)
	return env[otelenv.KeyAttributes], err
}

// userSettingsPath is the user settings file of Claude Code: Options.UserSettings, else
// <CLAUDE_CONFIG_DIR or ~/.claude>/settings.json.
func userSettingsPath(o Options) (string, error) {
	if o.UserSettings != nil {
		return o.UserSettings()
	}
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".claude")
	}
	return filepath.Join(dir, userSettingsName), nil
}

// readUserSettingsEnv reads the `env` of the user settings file. A missing file is no error and
// an empty env.
func readUserSettingsEnv(o Options) (map[string]string, error) {
	path, err := userSettingsPath(o)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", userSettingsName, err)
	}
	return s.Env, nil
}

// parseOtelEnv picks the endpoint, the protocol and the header names (the part before the first
// `=` of each `k=v` pair) out of env; the header values are dropped here. A name must be a
// valid header name. A value with a raw space was not percent-encoded, so a comma in it is
// ambiguous: that pair is the last one read and no fragment after it is taken for a name.
func parseOtelEnv(env map[string]string) (endpoint, protocol string, names []string) {
	for _, pair := range strings.Split(env[envOTLPHeaders], ",") {
		name, value, found := strings.Cut(pair, "=")
		name = strings.TrimSpace(name)
		if !found || !otelcollector.ValidHeaderName(name) {
			continue
		}
		names = append(names, name)
		if strings.ContainsAny(strings.TrimSpace(value), " \t") {
			break
		}
	}
	return env[envOTLPEndpoint], env[envOTLPProtocol], names
}

// writeOtelUnit writes the systemd user unit when systemd runs, and only shows the command that
// enables it: init never starts a service. Without systemd, or when the unit cannot be
// written, it explains how to run the collector by hand; it never fails init.
func writeOtelUnit(o Options) error {
	has := o.HasSystemd
	if has == nil {
		has = otelcollector.HasSystemd
	}
	cfg := filepath.Join(filepath.Dir(o.HostTOML), otelConfigFile)
	if !has() {
		showManualStart(o, cfg, "Geen systemd (--user) gevonden: er is geen unit geschreven.")
		return nil
	}
	path, err := installOtelUnit(o, cfg)
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: de systemd-unit is niet geschreven: %v\n", err)
		showManualStart(o, cfg, "Er is geen unit geschreven.")
		return nil
	}
	_, _ = fmt.Fprintf(o.Out, "Wrote %s.\nStart de collector met: systemctl --user enable --now %s\n", path, otelUnitFile)
	return nil
}

func showManualStart(o Options, cfg, why string) {
	_, _ = fmt.Fprintf(o.Out, "%s Start de collector zelf met `%s --config=%s`.\n", why, otelBinary, cfg)
}

// installOtelUnit writes the unit file and returns its path.
func installOtelUnit(o Options, cfg string) (string, error) {
	dir, err := unitDir(o)
	if err != nil {
		return "", err
	}
	envFile := filepath.Join(filepath.Dir(o.HostTOML), otelEnvFile)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, otelUnitFile)
	return path, os.WriteFile(path, []byte(otelcollector.RenderUnit(otelBinaryPath(o), cfg, envFile)), 0o644)
}

// otelBinaryPath is the path of otelcol-contrib; when it is not installed the unit still names
// the bare binary and a note says it must be installed (pinned) before the unit can start.
func otelBinaryPath(o Options) string {
	look := o.LookPath
	if look == nil {
		look = exec.LookPath
	}
	bin, err := look(otelBinary)
	if err != nil {
		_, _ = fmt.Fprintf(o.Err, "note: %s staat niet op het PATH; installeer (en pin) hem voordat je de unit start, de unit verwijst naar %s\n", otelBinary, otelBinary)
		return otelBinary
	}
	return bin
}

func unitDir(o Options) (string, error) {
	if o.UnitDir != nil {
		return o.UnitDir()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "systemd", "user"), nil
}
