package initcmd

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/created"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/otelenv"
	"github.com/CorneeldH/lighthouse/internal/prompt"
)

const (
	oeRepo       = "o/r"
	oeRepoAttr   = "lighthouse.repo=o/r"
	oeMarker     = "user-marker-7f3a"
	oeUserURL    = "https://otel.user-marker-7f3a.invalid:4318"
	oeUserAttrs  = "team=user-marker-7f3a"
	oeMerged     = "team=user-marker-7f3a,lighthouse.repo=o/r"
	oeOtherURL   = "https://other.example.invalid:4318"
	oeQuestion   = "Zet de OTel-omgeving voor Claude Code in de projectinstellingen?"
	oeIgnoreLine = ".claude/settings.local.json\n"
	oeShared     = ".claude/settings.json"
	oeLocal      = ".claude/settings.local.json"
	oeYes        = "y\n"
	oeKept       = "kept:"
	oeAttrKey    = "OTEL_RESOURCE_ATTRIBUTES"
)

// oeSharedEnv is the env every contributor gets in .claude/settings.json, written out by hand.
var oeSharedEnv = map[string]string{
	"CLAUDE_CODE_ENABLE_TELEMETRY": "1",
	"OTEL_METRICS_EXPORTER":        "otlp",
	"OTEL_LOGS_EXPORTER":           "otlp",
	"OTEL_EXPORTER_OTLP_PROTOCOL":  "http/protobuf",
	"OTEL_EXPORTER_OTLP_ENDPOINT":  "http://127.0.0.1:4318",
	"OTEL_LOG_TOOL_DETAILS":        "1",
	oeAttrKey:                      oeRepoAttr,
}

type oeRun struct {
	root, host, dir    string
	endpoint, protocol string
	names              []string
	attrs              string
	repo               string
	out, err           bytes.Buffer
}

// newOE sets up a git repo and a host.toml with an enabled [otel_collector] (extra lines under
// the table); extra "-" means no [otel_collector] table at all.
func newOE(t *testing.T, extra string) *oeRun {
	t.Helper()
	dir := t.TempDir()
	r := &oeRun{root: newRepo(t), dir: dir, host: filepath.Join(dir, "host.toml"), repo: oeRepo}
	body := hostBase + "[telemetry]\notel_dir = " + tomlString(filepath.Join(dir, "otel")) + "\n"
	if extra != "-" {
		body += "\n" + otelTableHeader + "\n" + extra
	}
	if err := os.WriteFile(r.host, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *oeRun) options(mod func(*Options)) Options {
	o := Options{
		HostTOML:           r.host,
		Out:                &r.out,
		Err:                &r.err,
		ReadUserEnv:        userEnv(r.endpoint, r.protocol, r.names...),
		ReadUserAttributes: func() (string, error) { return r.attrs, nil },
		StateDir:           func() (string, error) { return filepath.Join(r.dir, "state"), nil },
		HasSystemd:         func() bool { return false },
		LookPath:           func(string) (string, error) { return otelFakeBin, nil },
	}
	if mod != nil {
		mod(&o)
	}
	return o
}

func (r *oeRun) offer(t *testing.T, answers string, mod func(*Options)) bool {
	t.Helper()
	wrote, err := offerOtelEnv(r.options(mod), prompt.NewReader(strings.NewReader(answers)), r.root, r.repo)
	if err != nil {
		t.Fatal(err)
	}
	return wrote
}

func (r *oeRun) hostFile(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(r.host)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (r *oeRun) collector(t *testing.T) hostconfig.OtelCollector {
	t.Helper()
	oc, err := hostconfig.LoadOtelCollector(r.host)
	if err != nil {
		t.Fatal(err)
	}
	return oc
}

func (r *oeRun) output() string { return r.out.String() + r.err.String() }

// envOf is the env object of rel; nil when the file or the object is missing.
func envOf(t *testing.T, root, rel string) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatalf("%s: %v\n%s", rel, err, b)
	}
	return doc.Env
}

func recordsOf(t *testing.T, root string) created.Created {
	t.Helper()
	c, _, err := created.Read(root)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func writeRecords(t *testing.T, root string, blocks map[string]string) {
	t.Helper()
	write(t, root, created.Path, string(created.Encode(created.Created{OtelBlocks: blocks})))
}

func wantEnv(t *testing.T, root, rel string, want map[string]string) {
	t.Helper()
	if got := envOf(t, root, rel); !maps.Equal(got, want) {
		t.Errorf("%s env = %v, want %v", rel, got, want)
	}
}

func wantNoFile(t *testing.T, root, rel string) {
	t.Helper()
	if exists(root, rel) {
		t.Errorf("%s was written:\n%s", rel, read(t, root, rel))
	}
}

// sharedRecords is the [otel_blocks] of a fresh yes without own attributes, built from oeSharedEnv.
func sharedRecords() map[string]string {
	out := map[string]string{}
	for k, v := range oeSharedEnv {
		out[oeShared+"#"+k] = otelenv.Fingerprint(v)
	}
	return out
}

// Row: WorktreeOnly, no [otel_collector], or enabled = false: nothing, no question, no note.
func TestOfferOtelEnv_offWhenCollectorOffOrWorktreeOnly(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra string
		mod   func(*Options)
	}{
		{"no table", "-", nil},
		{"disabled", "enabled = false\n", nil},
		{"worktree only", "", func(o *Options) { o.WorktreeOnly = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newOE(t, tc.extra)
			if r.offer(t, oeYes, tc.mod) {
				t.Error("wrote = true")
			}
			if r.output() != "" {
				t.Errorf("output %q", r.output())
			}
			wantNoFile(t, r.root, oeShared)
		})
	}
}

// Row: --upgrade without a record proposes nothing, also with claude_env = true, own attributes
// and an ignored settings.local.json that exists.
func TestOfferOtelEnv_upgradeWithoutRecordDoesNothing(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	write(t, r.root, gitignorePath, oeIgnoreLine)
	write(t, r.root, oeLocal, "{}\n")
	r.attrs = oeUserAttrs
	if r.offer(t, oeYes, upgrade) {
		t.Error("wrote = true")
	}
	if r.output() != "" {
		t.Errorf("output %q", r.output())
	}
	wantNoFile(t, r.root, oeShared)
	if got := read(t, r.root, oeLocal); got != "{}\n" {
		t.Errorf("settings.local.json = %q", got)
	}
}

// Row: interactive, unset, no record: y writes claude_env = true in the one table and the env.
func TestOfferOtelEnv_askYesRecordsClaudeEnvTrue(t *testing.T) {
	r := newOE(t, "")
	if !r.offer(t, oeYes, nil) {
		t.Error("wrote = false")
	}
	if strings.Count(r.out.String(), oeQuestion) != 1 {
		t.Errorf("question not asked once:\n%s", r.out.String())
	}
	if got := r.collector(t).ClaudeEnv; got != hostconfig.On {
		t.Errorf("claude_env = %v, want On", got)
	}
	if n := strings.Count(r.hostFile(t), otelTableHeader); n != 1 {
		t.Errorf("%d [otel_collector] headers:\n%s", n, r.hostFile(t))
	}
	wantEnv(t, r.root, oeShared, oeSharedEnv)
	if got := recordsOf(t, r.root).OtelBlocks; !maps.Equal(got, sharedRecords()) {
		t.Errorf("records = %v, want %v", got, sharedRecords())
	}
}

// Row: n writes claude_env = false and nothing else; the question does not come back.
func TestOfferOtelEnv_askNoRecordsClaudeEnvFalse(t *testing.T) {
	r := newOE(t, "")
	r.offer(t, "n\n", nil)
	if got := r.collector(t).ClaudeEnv; got != hostconfig.Off {
		t.Errorf("claude_env = %v, want Off", got)
	}
	wantNoFile(t, r.root, oeShared)
	r.out.Reset()
	r.offer(t, oeYes, nil)
	if strings.Contains(r.out.String(), oeQuestion) {
		t.Error("asked again after n")
	}
	wantNoFile(t, r.root, oeShared)
}

// Row: Enter decides nothing: host.toml stays byte for byte, nothing is written.
func TestOfferOtelEnv_enterDecidesNothing(t *testing.T) {
	r := newOE(t, "")
	before := r.hostFile(t)
	if r.offer(t, "\n", nil) {
		t.Error("wrote = true")
	}
	if r.hostFile(t) != before {
		t.Errorf("host.toml changed:\n%s", r.hostFile(t))
	}
	wantNoFile(t, r.root, oeShared)
}

// Row: --yes counts as yes, without a question.
func TestOfferOtelEnv_yesFlagCountsAsYes(t *testing.T) {
	r := newOE(t, "")
	r.offer(t, "", yes)
	if strings.Contains(r.out.String(), oeQuestion) {
		t.Error("asked with --yes")
	}
	if got := r.collector(t).ClaudeEnv; got != hostconfig.On {
		t.Errorf("claude_env = %v, want On", got)
	}
	wantEnv(t, r.root, oeShared, oeSharedEnv)
}

// Row: a user endpoint that is the collector itself is no conflict.
func TestOfferOtelEnv_userEndpointIsCollectorItself(t *testing.T) {
	for _, ep := range []string{"http://127.0.0.1:4318", "http://localhost:4318"} {
		t.Run(ep, func(t *testing.T) {
			r := newOE(t, "claude_env = true\n")
			r.endpoint = ep
			r.offer(t, "", nil)
			wantEnv(t, r.root, oeShared, oeSharedEnv)
			if r.collector(t).Forward != "" {
				t.Error("forward set for the collector itself")
			}
		})
	}
}

// Row: another endpoint, no forward, interactive yes: forward in host.toml, config refreshed, env written.
func TestOfferOtelEnv_userEndpointBecomesForward(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	r.endpoint, r.names = oeOtherURL, []string{otelHeaderName}
	if !r.offer(t, oeYes, nil) {
		t.Error("wrote = false")
	}
	oc := r.collector(t)
	if oc.Forward != oeOtherURL || strings.Join(oc.Headers, ",") != otelHeaderName {
		t.Errorf("collector = %+v", oc)
	}
	cfg, err := os.ReadFile(filepath.Join(r.dir, otelConfigName))
	if err != nil || !strings.Contains(string(cfg), oeOtherURL) {
		t.Errorf("otelcol.yaml lacks the forward: %v\n%s", err, cfg)
	}
	mustContain(t, "output", r.output(), "doorstuurdoel")
	wantEnv(t, r.root, oeShared, oeSharedEnv)
}

// Row: another endpoint, no forward, no (or --yes): block skipped with one note.
func TestOfferOtelEnv_userEndpointNotForwardedSkips(t *testing.T) {
	for _, tc := range []struct {
		name    string
		answers string
		mod     func(*Options)
	}{
		{"declined", "n\n", nil},
		{"yes flag", "", yes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newOE(t, "claude_env = true\n")
			r.endpoint = oeOtherURL
			r.offer(t, tc.answers, tc.mod)
			if r.collector(t).Forward != "" {
				t.Error("forward set")
			}
			wantNoFile(t, r.root, oeShared)
			if n := strings.Count(r.err.String(), "ontvangt"); n != 1 {
				t.Errorf("want one note that the endpoint receives nothing, got:\n%s", r.err.String())
			}
		})
	}
}

// Row: another endpoint and a forward to something else: skipped, forward never overwritten.
func TestOfferOtelEnv_otherForwardSkips(t *testing.T) {
	r := newOE(t, "claude_env = true\nforward = \"https://third.example.invalid:4318\"\n")
	r.endpoint = oeOtherURL
	r.offer(t, oeYes, nil)
	if got := r.collector(t).Forward; got != "https://third.example.invalid:4318" {
		t.Errorf("forward = %q", got)
	}
	wantNoFile(t, r.root, oeShared)
	if !strings.Contains(r.err.String(), "note:") {
		t.Errorf("no note:\n%s", r.err.String())
	}
}

// Row: forward equals the user endpoint: go on.
func TestOfferOtelEnv_forwardEqualsEndpointProceeds(t *testing.T) {
	r := newOE(t, "claude_env = true\nforward = \""+oeOtherURL+"\"\n")
	r.endpoint = oeOtherURL
	r.offer(t, "", nil)
	wantEnv(t, r.root, oeShared, oeSharedEnv)
}

// Row: shared keys; an absent settings.json is created.
func TestOfferOtelEnv_createsMissingSettings(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	r.offer(t, "", nil)
	wantEnv(t, r.root, oeShared, oeSharedEnv)
	if c := recordsOf(t, r.root); !maps.Equal(c.OtelBlocks, sharedRecords()) || len(c.Files) != 1 || c.Files[0] != oeShared {
		t.Errorf("created = %+v", c)
	}
}

// Row: present and equal: nothing, not recorded; the other keys of the file keep their order.
func TestOfferOtelEnv_equalSharedValueNotRecorded(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	write(t, r.root, oeShared, "{\n  \"zeta\": 1,\n  \"env\": {\n    \"OTEL_LOGS_EXPORTER\": \"otlp\",\n    \"MINE\": \"x\"\n  },\n  \"alpha\": 2\n}\n")
	r.offer(t, "", nil)
	recs := recordsOf(t, r.root).OtelBlocks
	if _, ok := recs[oeShared+"#OTEL_LOGS_EXPORTER"]; ok {
		t.Error("an equal existing value was recorded")
	}
	if len(recs) != len(oeSharedEnv)-1 {
		t.Errorf("records = %v", recs)
	}
	got := read(t, r.root, oeShared)
	if !strings.HasPrefix(got, "{\n  \"zeta\": 1,\n  \"env\": {\n    \"OTEL_LOGS_EXPORTER\": \"otlp\",\n    \"MINE\": \"x\",\n    \"CLAUDE_CODE_ENABLE_TELEMETRY\": \"1\",") || !strings.HasSuffix(got, "  },\n  \"alpha\": 2\n}\n") {
		t.Errorf("order not kept:\n%s", got)
	}
}

// Row (Review Focus 3): an own value stays, kept: note, not recorded.
func TestOfferOtelEnv_existingSharedValueKept(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	write(t, r.root, oeShared, "{\"env\": {\"CLAUDE_CODE_ENABLE_TELEMETRY\": \"0\"}}\n")
	r.offer(t, "", nil)
	if got := envOf(t, r.root, oeShared)["CLAUDE_CODE_ENABLE_TELEMETRY"]; got != "0" {
		t.Errorf("value = %q, want 0", got)
	}
	if _, ok := recordsOf(t, r.root).OtelBlocks[oeShared+"#CLAUDE_CODE_ENABLE_TELEMETRY"]; ok {
		t.Error("own value recorded")
	}
	mustContain(t, "stderr", r.err.String(), "kept: .claude/settings.json CLAUDE_CODE_ENABLE_TELEMETRY heeft een eigen waarde")
}

// Row: without own attributes, OTEL_RESOURCE_ATTRIBUTES is only in settings.json; no local file.
func TestOfferOtelEnv_noUserAttributesNoLocalFile(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	write(t, r.root, gitignorePath, oeIgnoreLine)
	r.offer(t, "", nil)
	wantEnv(t, r.root, oeShared, oeSharedEnv)
	wantNoFile(t, r.root, oeLocal)
}

// Row: own attributes, ignored local file: settings.json unchanged in content, the merge in
// settings.local.json (created, and listed in created.Files).
func TestOfferOtelEnv_userAttributesGoToIgnoredLocalFile(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	write(t, r.root, gitignorePath, oeIgnoreLine)
	r.attrs = oeUserAttrs
	r.offer(t, "", nil)
	wantEnv(t, r.root, oeShared, oeSharedEnv)
	wantEnv(t, r.root, oeLocal, map[string]string{oeAttrKey: oeMerged})
	c := recordsOf(t, r.root)
	if c.OtelBlocks[oeLocal+"#"+oeAttrKey] != otelenv.Fingerprint(oeMerged) {
		t.Errorf("local record = %v", c.OtelBlocks)
	}
	if !strings.Contains(strings.Join(c.Files, ","), oeLocal) {
		t.Errorf("files = %v", c.Files)
	}
}

// Row (Review Focus 2): a local file git does not ignore gets nothing; one note with the rule.
func TestOfferOtelEnv_settingsLocalNotIgnored(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	r.attrs = oeUserAttrs
	r.offer(t, "", nil)
	wantEnv(t, r.root, oeShared, oeSharedEnv)
	wantNoFile(t, r.root, oeLocal)
	if strings.Contains(read(t, r.root, oeShared)+read(t, r.root, created.Path), oeMarker) {
		t.Error("user value in a project file")
	}
	if n := strings.Count(r.err.String(), strings.TrimSpace(oeIgnoreLine)); n != 1 {
		t.Errorf("want one note naming the .gitignore rule:\n%s", r.err.String())
	}
}

// Row: a local install writes everything to settings.local.json, the merge included.
func TestOfferOtelEnv_localInstall(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	write(t, r.root, ".git/info/exclude", oeIgnoreLine)
	r.attrs = oeUserAttrs
	r.offer(t, "", func(o *Options) { o.files.local = true })
	want := maps.Clone(oeSharedEnv)
	want[oeAttrKey] = oeMerged
	wantEnv(t, r.root, oeLocal, want)
	wantNoFile(t, r.root, oeShared)
}

// Row: a local install whose settings.local.json git does not ignore keeps the user value out.
func TestOfferOtelEnv_localInstallNotIgnored(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	r.attrs = oeUserAttrs
	r.offer(t, "", func(o *Options) { o.files.local = true })
	wantEnv(t, r.root, oeLocal, oeSharedEnv)
	mustContain(t, "stderr", r.err.String(), strings.TrimSpace(oeIgnoreLine))
}

// Row: --upgrade with a record rewrites a value that still has its fingerprint, removes one no
// longer wanted, and replaces the record.
func TestOfferOtelEnv_upgradeRewritesOwnValues(t *testing.T) {
	r := newOE(t, "")
	write(t, r.root, oeShared, "{\"env\": {\"OTEL_LOG_TOOL_DETAILS\": \"0\", \"OTEL_RETIRED\": \"x\", \"OTEL_METRICS_EXPORTER\": \"otlp\"}}\n")
	writeRecords(t, r.root, map[string]string{
		oeShared + "#OTEL_LOG_TOOL_DETAILS": otelenv.Fingerprint("0"),
		oeShared + "#OTEL_RETIRED":          otelenv.Fingerprint("x"),
		oeShared + "#OTEL_GONE":             otelenv.Fingerprint("y"),
		oeShared + "#OTEL_METRICS_EXPORTER": "sha256:stale",
		".codex/config.toml#[otel]":         "sha256:keep",
	})
	if !r.offer(t, "", upgrade) {
		t.Error("wrote = false")
	}
	wantEnv(t, r.root, oeShared, oeSharedEnv)
	want := sharedRecords()
	want[".codex/config.toml#[otel]"] = "sha256:keep"
	if got := recordsOf(t, r.root).OtelBlocks; !maps.Equal(got, want) {
		t.Errorf("records = %v, want %v", got, want)
	}
	if strings.Contains(r.out.String(), oeQuestion) {
		t.Error("--upgrade asked")
	}
}

// Row (Review Focus 4): a hand-edited value stays on --upgrade, with kept:.
func TestOfferOtelEnv_handEditedValueKept(t *testing.T) {
	r := newOE(t, "")
	write(t, r.root, oeShared, "{\"env\": {\"OTEL_LOG_TOOL_DETAILS\": \"mine\"}}\n")
	writeRecords(t, r.root, map[string]string{oeShared + "#OTEL_LOG_TOOL_DETAILS": otelenv.Fingerprint("1")})
	r.offer(t, "", upgrade)
	if got := envOf(t, r.root, oeShared)["OTEL_LOG_TOOL_DETAILS"]; got != "mine" {
		t.Errorf("value = %q", got)
	}
	mustContain(t, "stderr", r.err.String(), oeKept, "OTEL_LOG_TOOL_DETAILS")
}

// Row: --upgrade with a record of a colleague's settings.local.json, the file absent here.
func TestOfferOtelEnv_upgradeLeavesColleagueLocalRecord(t *testing.T) {
	r := newOE(t, "")
	write(t, r.root, gitignorePath, oeIgnoreLine)
	r.attrs = oeUserAttrs
	records := sharedRecords()
	records[oeLocal+"#"+oeAttrKey] = "sha256:colleague"
	writeRecords(t, r.root, records)
	shared, err := json.Marshal(map[string]any{"env": oeSharedEnv})
	if err != nil {
		t.Fatal(err)
	}
	write(t, r.root, oeShared, string(shared))
	before := read(t, r.root, created.Path)
	if r.offer(t, "", upgrade) {
		t.Error("wrote = true")
	}
	wantNoFile(t, r.root, oeLocal)
	if got := recordsOf(t, r.root).OtelBlocks; !maps.Equal(got, records) {
		t.Errorf("records = %v, want %v", got, records)
	}
	if read(t, r.root, created.Path) != before || r.output() != "" {
		t.Errorf("created.toml changed or a note: %q", r.output())
	}
}

// Review Focus 5: own attributes removed, --upgrade drops the local value, settings.json stays.
func TestOfferOtelEnv_userAttributesRemoved(t *testing.T) {
	r := newOE(t, "")
	write(t, r.root, gitignorePath, oeIgnoreLine)
	r.attrs = oeUserAttrs
	r.offer(t, oeYes, nil)
	wantEnv(t, r.root, oeLocal, map[string]string{oeAttrKey: oeMerged})
	r.attrs = ""
	r.offer(t, "", upgrade)
	if _, ok := envOf(t, r.root, oeLocal)[oeAttrKey]; ok {
		t.Error("local value still there")
	}
	wantEnv(t, r.root, oeShared, oeSharedEnv)
	if _, ok := recordsOf(t, r.root).OtelBlocks[oeLocal+"#"+oeAttrKey]; ok {
		t.Error("local record still there")
	}
}

// Without a repo, OTEL_RESOURCE_ATTRIBUTES is left out, with a note, also with own attributes.
func TestOfferOtelEnv_noRepoLeavesAttributesOut(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	write(t, r.root, gitignorePath, oeIgnoreLine)
	r.repo, r.attrs = "", oeUserAttrs
	r.offer(t, "", nil)
	want := maps.Clone(oeSharedEnv)
	delete(want, oeAttrKey)
	wantEnv(t, r.root, oeShared, want)
	wantNoFile(t, r.root, oeLocal)
	mustContain(t, "stderr", r.err.String(), oeAttrKey)
}

// The proof of the issue: no user value in any file git tracks, created.toml included.
func TestOfferOtelEnv_userValuesNeverInTrackedFiles(t *testing.T) {
	r := newOE(t, "forward = \""+oeUserURL+"\"\nheaders = [\"Authorization\"]\n")
	write(t, r.root, gitignorePath, oeIgnoreLine)
	r.endpoint, r.names, r.attrs = oeUserURL, []string{otelHeaderName}, oeUserAttrs
	r.offer(t, oeYes, nil)
	r.offer(t, "", upgrade)
	gitIn(t, r.root, "add", "-A")
	out, err := exec.Command("git", "-C", r.root, "ls-files").Output()
	if err != nil {
		t.Fatal(err)
	}
	tracked := strings.Fields(string(out))
	if len(tracked) == 0 {
		t.Fatal("nothing tracked")
	}
	for _, rel := range tracked {
		if strings.Contains(read(t, r.root, rel), oeMarker) {
			t.Errorf("%s holds the user marker:\n%s", rel, read(t, r.root, rel))
		}
	}
	mustContain(t, oeLocal, read(t, r.root, oeLocal), oeMarker)
	mustContain(t, "tracked", strings.Join(tracked, ","), oeShared, created.Path)
}

// Row: nothing changes: wrote false, the run ends on No changes. (through the whole init).
func TestOfferOtelEnv_upgradeIdempotent(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "remote", "add", "origin", "https://github.com/o/r.git")
	host := hostTOMLFor(t)
	body := hostBase + "[telemetry]\notel_dir = " + tomlString(filepath.Join(filepath.Dir(host), "otel")) + "\n\n" + otelTableHeader + "\n"
	if err := os.WriteFile(host, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	initYes(t, root)
	wantEnv(t, root, oeShared, oeSharedEnv)
	first := run(t, root, "", upgrade)
	before := snapshot(t, root)
	second := run(t, root, "", upgrade)
	if first.code != 0 || second.code != 0 || !strings.HasSuffix(second.out, "No changes.\n") || !strings.HasSuffix(first.out, "No changes.\n") {
		t.Fatalf("upgrade output:\n%q\n%q\n%s", first.out, second.out, second.err)
	}
	if !sameSnapshot(before, snapshot(t, root)) {
		t.Fatal("files changed")
	}
	wrote, err := offerOtelEnv(Options{HostTOML: host, Upgrade: true, Out: &bytes.Buffer{}, Err: &bytes.Buffer{},
		ReadUserEnv: userEnv("", ""), ReadUserAttributes: func() (string, error) { return "", nil }},
		prompt.NewReader(strings.NewReader("")), root, oeRepo)
	if err != nil || wrote {
		t.Errorf("wrote = %v, %v", wrote, err)
	}
}

// finishOffers: a write of the offer is a change, so the run does not end on No changes.
func TestOfferOtelEnv_upgradeWriteIsAChange(t *testing.T) {
	root := newRepo(t)
	host := hostTOMLFor(t)
	body := hostBase + "[telemetry]\notel_dir = " + tomlString(filepath.Join(filepath.Dir(host), "otel")) + "\n\n" + otelTableHeader + "\n"
	if err := os.WriteFile(host, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	initYes(t, root)
	c := recordsOf(t, root)
	blocks := maps.Clone(c.OtelBlocks)
	blocks[oeShared+"#OTEL_RETIRED"] = otelenv.Fingerprint("x")
	write(t, root, created.Path, string(created.Encode(c.ReplaceOtelBlocks(blocks))))
	settings := strings.Replace(read(t, root, oeShared), "\"OTEL_LOG_TOOL_DETAILS\": \"1\"", "\"OTEL_LOG_TOOL_DETAILS\": \"1\",\n    \"OTEL_RETIRED\": \"x\"", 1)
	write(t, root, oeShared, settings)
	r := run(t, root, "", upgrade)
	if r.code != 0 || strings.Contains(r.out, "No changes.") {
		t.Fatalf("rc %d out %q err %q", r.code, r.out, r.err)
	}
	if _, ok := envOf(t, root, oeShared)["OTEL_RETIRED"]; ok {
		t.Error("retired key not removed")
	}
}

// --upgrade adds nothing to the settings.local.json of a user who never chose claude_env = true,
// even when the block is recorded for settings.json.
func TestOfferOtelEnv_upgradeLeavesUnchosenLocalFile(t *testing.T) {
	r := newOE(t, "")
	write(t, r.root, gitignorePath, oeIgnoreLine)
	write(t, r.root, oeLocal, "{}\n")
	r.attrs = oeUserAttrs
	writeRecords(t, r.root, sharedRecords())
	r.offer(t, "", upgrade)
	if got := read(t, r.root, oeLocal); got != "{}\n" {
		t.Errorf("settings.local.json = %q", got)
	}
	if got := recordsOf(t, r.root).OtelBlocks; !maps.Equal(got, sharedRecords()) {
		t.Errorf("records = %v", got)
	}
}

// Review fix (a): a colleague's record of settings.local.json (the file absent here) does not
// keep a plain init from writing this user's own merged value; the write replaces the record.
func TestOfferOtelEnv_colleagueRecordDoesNotBlockOwnValue(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	write(t, r.root, gitignorePath, oeIgnoreLine)
	r.attrs = oeUserAttrs
	writeRecords(t, r.root, map[string]string{oeLocal + "#" + oeAttrKey: "sha256:colleague"})
	r.offer(t, "", nil)
	wantEnv(t, r.root, oeLocal, map[string]string{oeAttrKey: oeMerged})
	if got := recordsOf(t, r.root).OtelBlocks[oeLocal+"#"+oeAttrKey]; got != otelenv.Fingerprint(oeMerged) {
		t.Errorf("local record = %q", got)
	}
}

// Review fix (b): a plain init of a user without own attributes keeps a colleague's record.
func TestOfferOtelEnv_colleagueRecordKeptWithoutOwnAttributes(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	write(t, r.root, gitignorePath, oeIgnoreLine)
	writeRecords(t, r.root, map[string]string{oeLocal + "#" + oeAttrKey: "sha256:colleague"})
	r.offer(t, "", nil)
	wantNoFile(t, r.root, oeLocal)
	if got := recordsOf(t, r.root).OtelBlocks[oeLocal+"#"+oeAttrKey]; got != "sha256:colleague" {
		t.Errorf("colleague record = %q", got)
	}
}

// A local install that creates settings.local.json lists it in created.Files.
func TestOfferOtelEnv_localInstallCreatedFileListed(t *testing.T) {
	r := newOE(t, "claude_env = true\n")
	write(t, r.root, ".git/info/exclude", oeIgnoreLine)
	r.offer(t, "", func(o *Options) { o.files.local = true })
	if files := recordsOf(t, r.root).Files; len(files) != 1 || files[0] != oeLocal {
		t.Errorf("files = %v", files)
	}
}

const (
	oeCodex         = ".codex/config.toml"
	oeCodexRecord   = oeCodex + "#[otel]"
	oeCodexQuestion = "Zet ook de [otel]-sectie voor Codex in .codex/config.toml?"
	oeCodexEndpoint = "http://127.0.0.1:4318/v1/logs"
	oeCodexBlock    = "[otel]\nexporter = { otlp-http = { endpoint = \"" + oeCodexEndpoint + "\", protocol = \"binary\" } }\n\n[otel.span_attributes]\n\"lighthouse.repo\" = \"o/r\"\n"
	oeOtelHeader    = "[otel]"
	oeUserOtel      = "[otel]\nexporter = \"none\"\nenvironment = \"user-marker-7f3a\"\n"
)

// Red when the Codex block holds anything of the user (attributes, endpoint), or lacks the local
// endpoint or the repo, or the file is not listed as created.
func TestOfferCodexOtel_writesLocalOnly(t *testing.T) {
	r := newOE(t, "claude_env = false\n")
	r.attrs = oeUserAttrs
	r.endpoint = oeUserURL
	if !r.offer(t, oeYes, nil) {
		t.Error("wrote = false")
	}
	if strings.Count(r.out.String(), oeCodexQuestion) != 1 {
		t.Errorf("question not asked once:\n%s", r.out.String())
	}
	got := read(t, r.root, oeCodex)
	if got != oeCodexBlock {
		t.Errorf("config.toml = %q, want %q", got, oeCodexBlock)
	}
	if strings.Contains(got, oeMarker) || strings.Contains(read(t, r.root, created.Path), oeMarker) {
		t.Error("user data in a tracked file")
	}
	if got := r.collector(t).CodexEnv; got != hostconfig.On {
		t.Errorf("codex_env = %v, want On", got)
	}
	c := recordsOf(t, r.root)
	if c.OtelBlocks[oeCodexRecord] != otelenv.Fingerprint(oeCodexBlock) {
		t.Errorf("records = %v", c.OtelBlocks)
	}
	if len(c.Files) != 1 || c.Files[0] != oeCodex {
		t.Errorf("files = %v", c.Files)
	}
}

// Red when the block is appended to a file that exists: the user's content must stay, and the file
// is not init's to delete.
func TestOfferCodexOtel_appendsToExistingFile(t *testing.T) {
	r := newOE(t, "claude_env = false\n")
	write(t, r.root, oeCodex, "model = \"x\"\n")
	r.offer(t, oeYes, nil)
	if got, want := read(t, r.root, oeCodex), "model = \"x\"\n\n"+oeCodexBlock; got != want {
		t.Errorf("config.toml = %q, want %q", got, want)
	}
	if files := recordsOf(t, r.root).Files; len(files) != 0 {
		t.Errorf("files = %v", files)
	}
}

// Red when an [otel] section of the user is touched, recorded, or asked about.
func TestOfferCodexOtel_existingOtelSectionUntouched(t *testing.T) {
	r := newOE(t, "claude_env = false\n")
	write(t, r.root, oeCodex, oeUserOtel)
	r.offer(t, oeYes, nil)
	if got := read(t, r.root, oeCodex); got != oeUserOtel {
		t.Errorf("config.toml = %q", got)
	}
	if _, has := recordsOf(t, r.root).OtelBlocks[oeCodexRecord]; has {
		t.Error("record written")
	}
	if strings.Contains(r.out.String(), oeCodexQuestion) {
		t.Error("asked although [otel] exists")
	}
	if !strings.Contains(r.err.String(), "note: "+oeCodex+" heeft al een [otel]") {
		t.Errorf("no note:\n%s", r.err.String())
	}
}

// Red when --yes answers the Codex question: a project-local config is not written unasked.
func TestOfferCodexOtel_yesFlagSkips(t *testing.T) {
	r := newOE(t, "claude_env = false\n")
	r.offer(t, "", yes)
	wantNoFile(t, r.root, oeCodex)
	if got := r.collector(t).CodexEnv; got != hostconfig.Unset {
		t.Errorf("codex_env = %v, want Unset", got)
	}
}

// Red when --upgrade asks or writes the Codex block without a record.
func TestOfferCodexOtel_upgradeDoesNothing(t *testing.T) {
	r := newOE(t, "claude_env = false\n")
	r.offer(t, oeYes, func(o *Options) { o.Upgrade = true })
	wantNoFile(t, r.root, oeCodex)
	if strings.Contains(r.out.String(), oeCodexQuestion) {
		t.Error("asked on --upgrade")
	}
}

// Red when n is not remembered (codex_env = false) or writes the file.
func TestOfferCodexOtel_declineRecorded(t *testing.T) {
	r := newOE(t, "claude_env = false\n")
	r.offer(t, "n\n", nil)
	if got := r.collector(t).CodexEnv; got != hostconfig.Off {
		t.Errorf("codex_env = %v, want Off", got)
	}
	wantNoFile(t, r.root, oeCodex)
	r.out.Reset()
	r.offer(t, oeYes, nil)
	if strings.Contains(r.out.String(), oeCodexQuestion) {
		t.Error("asked again after n")
	}
	wantNoFile(t, r.root, oeCodex)
}

// Red when a second run writes the block again, or when the Codex record makes the Claude part
// lose its records (or the reverse): both land in one created.toml.
func TestOfferCodexOtel_withClaudeKeepsBothRecords(t *testing.T) {
	r := newOE(t, "")
	r.offer(t, "y\ny\n", nil)
	want := sharedRecords()
	want[oeCodexRecord] = otelenv.Fingerprint(oeCodexBlock)
	if got := recordsOf(t, r.root).OtelBlocks; !maps.Equal(got, want) {
		t.Errorf("records = %v, want %v", got, want)
	}
	before := read(t, r.root, oeCodex)
	if r.offer(t, "y\ny\n", nil) {
		t.Error("second run wrote")
	}
	if read(t, r.root, oeCodex) != before {
		t.Error("block written twice")
	}
}

// Red when a record already in created.toml (the user deleted the block by hand) is asked again.
func TestOfferCodexOtel_recordSuppressesQuestion(t *testing.T) {
	r := newOE(t, "claude_env = false\n")
	writeRecords(t, r.root, map[string]string{oeCodexRecord: otelenv.Fingerprint(oeCodexBlock)})
	r.offer(t, oeYes, nil)
	if strings.Contains(r.out.String(), oeCodexQuestion) {
		t.Error("asked despite a record")
	}
	wantNoFile(t, r.root, oeCodex)
}

// Red when otelSpan stops at a sub-table of [otel] instead of taking it along.
func TestOtelSpan_includesSubtables(t *testing.T) {
	content := "a = 1\n\n[otel]\nx = 1\n\n[otel.span_attributes]\ny = 2\n\n[otel.tracestate.foo]\nz = 3\n\n[other]\nw = 4\n"
	start, end, ok := otelSpan(content)
	if !ok {
		t.Fatal("no span")
	}
	want := "[otel]\nx = 1\n\n[otel.span_attributes]\ny = 2\n\n[otel.tracestate.foo]\nz = 3\n"
	if got := content[start:end]; got != want {
		t.Errorf("span = %q, want %q", got, want)
	}
}

// Red when otelSpan runs into a table that only starts with the letters otel, or into the next
// table, or misses the end of a file without a final newline.
func TestOtelSpan_stopsAtOtherTable(t *testing.T) {
	for name, tc := range map[string]struct{ content, want string }{
		"other table":  {"[otel]\nx = 1\n\n[otelx]\ny = 2\n", "[otel]\nx = 1\n"},
		"no newline":   {"[other]\na = 1\n[otel]\nx = 1", "[otel]\nx = 1"},
		"comment head": {"[otel] # mine\nx = 1\n[m]\n", "[otel] # mine\nx = 1\n"},
	} {
		t.Run(name, func(t *testing.T) {
			start, end, ok := otelSpan(tc.content)
			if !ok || tc.content[start:end] != tc.want {
				t.Errorf("span = %q (ok %v), want %q", tc.content[start:end], ok, tc.want)
			}
		})
	}
	if _, _, ok := otelSpan("[otelx]\na = 1\n"); ok {
		t.Error("span found without [otel]")
	}
}
