package initcmd

import (
	"bytes"
	"encoding/json"
	"fmt"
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
	oeQuestion   = "Zet de OTel-omgeving voor Claude Code?"
	oeIgnoreLine = ".claude/settings.local.json\n"
	oeShared     = ".claude/settings.json"
	oeLocal      = ".claude/settings.local.json"
	oeYes        = "y\n"
	oeKept       = "kept:"
	oeAttrKey    = "OTEL_RESOURCE_ATTRIBUTES"
	oeUserRec    = "user:settings.json#"
	oeEnableKey  = "CLAUDE_CODE_ENABLE_TELEMETRY"
	oeLogsKey    = "OTEL_LOGS_EXPORTER"
	oeDetailsKey = "OTEL_LOG_TOOL_DETAILS"
	oeEndKey     = "OTEL_EXPORTER_OTLP_ENDPOINT"
	oeLocalURL   = "http://127.0.0.1:4318"
	// oeHeaderSecret is the value of a header in the user settings; it must never be printed.
	oeHeaderSecret = "hdr-secret-5e2b"
	oeClaudeOn     = "claude_env = true\n"
)

// oeSharedEnv is the env every contributor gets in .claude/settings.json, written out by hand.
var oeSharedEnv = map[string]string{oeAttrKey: oeRepoAttr}

// oeUserEnv is the env init sets in the user settings, written out by hand.
var oeUserEnv = map[string]string{
	oeEnableKey:                   "1",
	"OTEL_METRICS_EXPORTER":       "otlp",
	oeLogsKey:                     "otlp",
	"OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf",
	oeEndKey:                      oeLocalURL,
	oeDetailsKey:                  "1",
}

type oeRun struct {
	root, host, dir    string
	user               string // the user settings file of this test, never the real ~/.claude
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
	r := &oeRun{root: newRepo(t), dir: dir, host: filepath.Join(dir, "host.toml"), repo: oeRepo, user: filepath.Join(dir, "claude", "settings.json")}
	if underRealClaude(r.user) {
		t.Fatalf("user settings %s under the real ~/.claude", r.user)
	}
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
		HostTOML:     r.host,
		Out:          &r.out,
		Err:          &r.err,
		UserSettings: func() (string, error) { return r.user, nil },
		StateDir:     func() (string, error) { return filepath.Join(r.dir, "state"), nil },
		HasSystemd:   func() bool { return false },
		LookPath:     func(string) (string, error) { return otelFakeBin, nil },
	}
	if mod != nil {
		mod(&o)
	}
	return o
}

// syncUser puts the endpoint, protocol, header names and attributes of r into the user settings
// file, keeping every other key; the real readers of the user env read them from there.
func (r *oeRun) syncUser(t *testing.T) {
	t.Helper()
	doc := map[string]any{}
	if b, err := os.ReadFile(r.user); err == nil {
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatal(err)
		}
	}
	env, _ := doc[envObjectKey].(map[string]any)
	if env == nil {
		env = map[string]any{}
	}
	before := fmt.Sprint(env)
	for k, v := range map[string]string{oeEndKey: r.endpoint, "OTEL_EXPORTER_OTLP_PROTOCOL": r.protocol} {
		if v != "" {
			env[k] = v
		}
	}
	var headers []string
	for _, n := range r.names {
		headers = append(headers, n+"="+oeHeaderSecret)
	}
	if len(headers) > 0 {
		env[envOTLPHeaders] = strings.Join(headers, ",")
	}
	if r.attrs != "" {
		env[oeAttrKey] = r.attrs
	} else {
		delete(env, oeAttrKey)
	}
	if fmt.Sprint(env) == before {
		return
	}
	doc[envObjectKey] = env
	r.writeUser(t, doc)
}

// writeUser writes doc as the user settings file.
func (r *oeRun) writeUser(t *testing.T, doc any) {
	t.Helper()
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(r.user), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.user, append(b, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (r *oeRun) offer(t *testing.T, answers string, mod func(*Options)) bool {
	t.Helper()
	r.syncUser(t)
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

// userEnvNow is the env object of the user settings file; nil when the file or the object is missing.
func (r *oeRun) userEnvNow(t *testing.T) map[string]string {
	t.Helper()
	return envOf(t, filepath.Dir(r.user), filepath.Base(r.user))
}

func (r *oeRun) wantUserEnv(t *testing.T, want map[string]string) {
	t.Helper()
	if got := r.userEnvNow(t); !maps.Equal(got, want) {
		t.Errorf("user settings env = %v, want %v", got, want)
	}
}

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

// sharedRecords is the [otel_blocks] of the project file after a fresh yes without own attributes.
func sharedRecords() map[string]string {
	out := map[string]string{}
	for k, v := range oeSharedEnv {
		out[oeShared+"#"+k] = otelenv.Fingerprint(v)
	}
	return out
}

// userRecords is the [otel_blocks] of the user settings after a fresh yes, built from oeUserEnv.
func userRecords() map[string]string {
	out := map[string]string{}
	for k, v := range oeUserEnv {
		out[oeUserRec+k] = otelenv.Fingerprint(v)
	}
	return out
}

// allRecords is sharedRecords and userRecords together.
func allRecords() map[string]string {
	out := sharedRecords()
	maps.Copy(out, userRecords())
	return out
}

// withUser is oeUserEnv with the given key set to value.
func withUser(key, value string) map[string]string {
	out := maps.Clone(oeUserEnv)
	out[key] = value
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
			if r.userEnvNow(t) != nil {
				t.Error("user settings written")
			}
		})
	}
}

// Row: --upgrade without a record proposes nothing, also with claude_env = true, own attributes
// and an ignored settings.local.json that exists; the user settings stay untouched.
func TestOfferOtelEnv_upgradeWithoutRecordDoesNothing(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	write(t, r.root, gitignorePath, oeIgnoreLine)
	write(t, r.root, oeLocal, "{}\n")
	r.attrs = oeUserAttrs
	r.syncUser(t)
	before := readUser(t, r)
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
	if readUser(t, r) != before {
		t.Errorf("user settings changed:\n%s", readUser(t, r))
	}
}

// readUser is the user settings file as text, "" when it does not exist.
func readUser(t *testing.T, r *oeRun) string {
	t.Helper()
	b, err := os.ReadFile(r.user)
	if os.IsNotExist(err) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Row: interactive, unset, no record: y writes claude_env = true in the one table, the repo
// attribute in the project file and the telemetry keys in the user settings.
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
	r.wantUserEnv(t, oeUserEnv)
	if got := recordsOf(t, r.root).OtelBlocks; !maps.Equal(got, allRecords()) {
		t.Errorf("records = %v, want %v", got, allRecords())
	}
	mustContain(t, "stdout", r.out.String(), "Wrote "+r.user+".")
}

// Row: the question names the user settings file and says it applies to every repo of the user.
func TestOfferOtelEnv_questionNamesUserSettingsForAllRepos(t *testing.T) {
	r := newOE(t, "")
	r.offer(t, "\n", nil)
	q := r.out.String()
	mustContain(t, "question", q, oeQuestion, r.user, "al je repos", "niet alleen deze")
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
	if r.userEnvNow(t) != nil {
		t.Error("user settings written after n")
	}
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
	if r.userEnvNow(t) != nil {
		t.Error("user settings written on Enter")
	}
}

// Row: --yes never writes the user settings: unset, it decides nothing (no question, a note);
// with claude_env = true it writes the project file and notes what the user settings lack.
func TestOfferOtelEnv_yesFlagNeverWritesUserSettings(t *testing.T) {
	t.Run("unset", func(t *testing.T) {
		r := newOE(t, "")
		before := r.hostFile(t)
		if r.offer(t, "", yes) {
			t.Error("wrote = true")
		}
		if strings.Contains(r.out.String(), oeQuestion) {
			t.Error("asked with --yes")
		}
		if r.hostFile(t) != before {
			t.Errorf("host.toml changed:\n%s", r.hostFile(t))
		}
		wantNoFile(t, r.root, oeShared)
		if readUser(t, r) != "" {
			t.Errorf("user settings written:\n%s", readUser(t, r))
		}
		mustContain(t, "stderr", r.err.String(), "note:", "--yes")
	})
	t.Run("claude_env true", func(t *testing.T) {
		r := newOE(t, oeClaudeOn)
		r.offer(t, "", yes)
		wantEnv(t, r.root, oeShared, oeSharedEnv)
		if readUser(t, r) != "" {
			t.Errorf("user settings written:\n%s", readUser(t, r))
		}
		if _, ok := recordsOf(t, r.root).OtelBlocks[oeUserRec+oeEnableKey]; ok {
			t.Error("user record without a write")
		}
		mustContain(t, "stderr", r.err.String(), "note: "+r.user, "--yes")
	})
}

// Row: an interactive run with claude_env = true in host.toml writes the user settings without a
// new question: the yes was given interactively before.
func TestOfferOtelEnv_claudeEnvTrueWritesUserSettingsWithoutQuestion(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	r.offer(t, "", nil)
	if strings.Contains(r.out.String(), oeQuestion) {
		t.Error("asked again")
	}
	r.wantUserEnv(t, oeUserEnv)
}

// Row: a user endpoint that is the collector itself is no conflict; a spelling other than the one
// init writes is the user's own value and stays, with the difference.
func TestOfferOtelEnv_userEndpointIsCollectorItself(t *testing.T) {
	for _, ep := range []string{oeLocalURL, "http://localhost:4318"} {
		t.Run(ep, func(t *testing.T) {
			r := newOE(t, oeClaudeOn)
			r.endpoint = ep
			r.offer(t, "", nil)
			wantEnv(t, r.root, oeShared, oeSharedEnv)
			r.wantUserEnv(t, withUser(oeEndKey, ep))
			if r.collector(t).Forward != "" {
				t.Error("forward set for the collector itself")
			}
			if ep != oeLocalURL {
				mustContain(t, "stderr", r.err.String(), "kept: "+r.user+" "+oeEndKey, `nu "`+ep+`"`, `init wil "`+oeLocalURL+`"`)
			}
		})
	}
}

// Row: another endpoint, no forward, interactive yes: forward in host.toml, config refreshed, the
// env written; the user's endpoint in the user settings is never overwritten, the difference shown.
func TestOfferOtelEnv_userEndpointBecomesForward(t *testing.T) {
	r := newOE(t, oeClaudeOn)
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
	want := withUser(oeEndKey, oeOtherURL)
	want[envOTLPHeaders] = otelHeaderName + "=" + oeHeaderSecret
	r.wantUserEnv(t, want)
	if _, ok := recordsOf(t, r.root).OtelBlocks[oeUserRec+oeEndKey]; ok {
		t.Error("the user's own endpoint recorded")
	}
	mustContain(t, "stderr", r.err.String(), "kept: "+r.user+" "+oeEndKey, `nu "`+oeOtherURL+`"`)
	if strings.Contains(r.output(), oeHeaderSecret) {
		t.Error("a header value was printed")
	}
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
			r := newOE(t, oeClaudeOn)
			r.endpoint = oeOtherURL
			r.syncUser(t)
			before := readUser(t, r)
			r.offer(t, tc.answers, tc.mod)
			if r.collector(t).Forward != "" {
				t.Error("forward set")
			}
			wantNoFile(t, r.root, oeShared)
			if readUser(t, r) != before {
				t.Errorf("user settings changed:\n%s", readUser(t, r))
			}
			if n := strings.Count(r.err.String(), "ontvangt"); n != 1 {
				t.Errorf("want one note that the endpoint receives nothing, got:\n%s", r.err.String())
			}
		})
	}
}

// Row: another endpoint and a forward to something else: skipped, forward never overwritten.
func TestOfferOtelEnv_otherForwardSkips(t *testing.T) {
	r := newOE(t, oeClaudeOn+"forward = \"https://third.example.invalid:4318\"\n")
	r.endpoint = oeOtherURL
	r.offer(t, oeYes, nil)
	if got := r.collector(t).Forward; got != "https://third.example.invalid:4318" {
		t.Errorf("forward = %q", got)
	}
	wantNoFile(t, r.root, oeShared)
	r.wantUserEnv(t, map[string]string{oeEndKey: oeOtherURL})
	if !strings.Contains(r.err.String(), "note:") {
		t.Errorf("no note:\n%s", r.err.String())
	}
}

// Row: forward equals the user endpoint: go on; the endpoint itself stays.
func TestOfferOtelEnv_forwardEqualsEndpointProceeds(t *testing.T) {
	r := newOE(t, oeClaudeOn+"forward = \""+oeOtherURL+"\"\n")
	r.endpoint = oeOtherURL
	r.offer(t, "", nil)
	wantEnv(t, r.root, oeShared, oeSharedEnv)
	r.wantUserEnv(t, withUser(oeEndKey, oeOtherURL))
}

// Row: absent project settings.json and user settings are created; only the project file is in
// created.Files (uninstall never deletes the user settings).
func TestOfferOtelEnv_createsMissingSettings(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	r.offer(t, "", nil)
	wantEnv(t, r.root, oeShared, oeSharedEnv)
	r.wantUserEnv(t, oeUserEnv)
	if c := recordsOf(t, r.root); !maps.Equal(c.OtelBlocks, allRecords()) || len(c.Files) != 1 || c.Files[0] != oeShared {
		t.Errorf("created = %+v", c)
	}
}

// Row: a user value present and equal: nothing, not recorded; the other keys of the user settings
// keep their order and their content.
func TestOfferOtelEnv_equalUserValueNotRecorded(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	if err := os.MkdirAll(filepath.Dir(r.user), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "{\n  \"zeta\": 1,\n  \"env\": {\n    \"OTEL_LOGS_EXPORTER\": \"otlp\",\n    \"MINE\": \"x\"\n  },\n  \"hooks\": {\"Stop\": []},\n  \"alpha\": 2\n}\n"
	if err := os.WriteFile(r.user, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	r.offer(t, "", nil)
	recs := recordsOf(t, r.root).OtelBlocks
	if _, ok := recs[oeUserRec+oeLogsKey]; ok {
		t.Error("an equal existing value was recorded")
	}
	if len(recs) != len(allRecords())-1 {
		t.Errorf("records = %v", recs)
	}
	got := readUser(t, r)
	if !strings.HasPrefix(got, "{\n  \"zeta\": 1,\n  \"env\": {\n    \"OTEL_LOGS_EXPORTER\": \"otlp\",\n    \"MINE\": \"x\",\n    \"CLAUDE_CODE_ENABLE_TELEMETRY\": \"1\",") || !strings.Contains(got, "\"hooks\"") || !strings.HasSuffix(got, "  \"alpha\": 2\n}\n") {
		t.Errorf("order or content not kept:\n%s", got)
	}
	fi, err := os.Stat(r.user)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, %v; want 0600 kept", fi.Mode().Perm(), err)
	}
}

// Row (Review Focus 3): an own value in the user settings stays, a kept: note with the difference,
// not recorded.
func TestOfferOtelEnv_existingUserValueKept(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	r.writeUser(t, map[string]any{envObjectKey: map[string]string{oeEnableKey: "0"}})
	r.offer(t, "", nil)
	if got := r.userEnvNow(t)[oeEnableKey]; got != "0" {
		t.Errorf("value = %q, want 0", got)
	}
	if _, ok := recordsOf(t, r.root).OtelBlocks[oeUserRec+oeEnableKey]; ok {
		t.Error("own value recorded")
	}
	mustContain(t, "stderr", r.err.String(), "kept: "+r.user+" CLAUDE_CODE_ENABLE_TELEMETRY heeft een eigen waarde: nu \"0\", init wil \"1\"")
}

// Row: a differing value is printed redacted: no userinfo, no query.
func TestOfferOtelEnv_keptNoteRedactsUserinfo(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	r.writeUser(t, map[string]any{envObjectKey: map[string]string{oeLogsKey: "https://tok-9c1d:pw-9c1d@logs.example.invalid/v1?key=q-9c1d"}})
	r.offer(t, "", nil)
	mustContain(t, "stderr", r.err.String(), `nu "https://***@logs.example.invalid/v1?***"`)
	if strings.Contains(r.output(), "9c1d") {
		t.Errorf("secret printed:\n%s", r.output())
	}
}

func TestRedactValue(t *testing.T) {
	for in, want := range map[string]string{
		"1":                                "1",
		"http://127.0.0.1:4318":            "http://127.0.0.1:4318",
		"https://u:p@h.invalid:4318/x":     "https://***@h.invalid:4318/x",
		"https://h.invalid/x?token=t#frag": "https://h.invalid/x?***",
		"https://a@b@h.invalid":            "https://***@h.invalid",
		"https://h.invalid/p@th":           "https://h.invalid/p@th",
		"u:p@h.invalid:4318":               "***@h.invalid:4318",
		"https://u@h.invalid?k=v":          "https://***@h.invalid?***",
	} {
		if got := redactValue(in); got != want {
			t.Errorf("redactValue(%q) = %q, want %q", in, got, want)
		}
	}
}

// Row: without own attributes, OTEL_RESOURCE_ATTRIBUTES is only in settings.json; no local file.
func TestOfferOtelEnv_noUserAttributesNoLocalFile(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	write(t, r.root, gitignorePath, oeIgnoreLine)
	r.offer(t, "", nil)
	wantEnv(t, r.root, oeShared, oeSharedEnv)
	wantNoFile(t, r.root, oeLocal)
}

// Row: own attributes, ignored local file: settings.json unchanged in content, the merge in
// settings.local.json (created, and listed in created.Files); the user's attributes stay.
func TestOfferOtelEnv_userAttributesGoToIgnoredLocalFile(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	write(t, r.root, gitignorePath, oeIgnoreLine)
	r.attrs = oeUserAttrs
	r.offer(t, "", nil)
	wantEnv(t, r.root, oeShared, oeSharedEnv)
	wantEnv(t, r.root, oeLocal, map[string]string{oeAttrKey: oeMerged})
	r.wantUserEnv(t, withUser(oeAttrKey, oeUserAttrs))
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
	r := newOE(t, oeClaudeOn)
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

// Row: a local install writes the merged attributes to settings.local.json, the rest to the user settings.
func TestOfferOtelEnv_localInstall(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	write(t, r.root, ".git/info/exclude", oeIgnoreLine)
	r.attrs = oeUserAttrs
	r.offer(t, "", func(o *Options) { o.files.local = true })
	wantEnv(t, r.root, oeLocal, map[string]string{oeAttrKey: oeMerged})
	wantNoFile(t, r.root, oeShared)
	r.wantUserEnv(t, withUser(oeAttrKey, oeUserAttrs))
}

// Row: a local install whose settings.local.json git does not ignore keeps the user value out.
func TestOfferOtelEnv_localInstallNotIgnored(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	r.attrs = oeUserAttrs
	r.offer(t, "", func(o *Options) { o.files.local = true })
	wantEnv(t, r.root, oeLocal, oeSharedEnv)
	mustContain(t, "stderr", r.err.String(), strings.TrimSpace(oeIgnoreLine))
}

// Row: --upgrade with a record rewrites a project value that still has its fingerprint, removes
// one no longer wanted (the telemetry keys an earlier init put in the project file included), and
// replaces the record.
func TestOfferOtelEnv_upgradeRewritesOwnValues(t *testing.T) {
	r := newOE(t, "")
	write(t, r.root, oeShared, "{\"env\": {\"OTEL_LOG_TOOL_DETAILS\": \"1\", \"OTEL_RETIRED\": \"x\", \"OTEL_RESOURCE_ATTRIBUTES\": \"lighthouse.repo=old\"}}\n")
	writeRecords(t, r.root, map[string]string{
		oeShared + "#OTEL_LOG_TOOL_DETAILS":    otelenv.Fingerprint("1"),
		oeShared + "#OTEL_RETIRED":             otelenv.Fingerprint("x"),
		oeShared + "#OTEL_GONE":                otelenv.Fingerprint("y"),
		oeShared + "#OTEL_RESOURCE_ATTRIBUTES": otelenv.Fingerprint("lighthouse.repo=old"),
		"other.toml#[otel]":                    "sha256:keep",
	})
	if !r.offer(t, "", upgrade) {
		t.Error("wrote = false")
	}
	wantEnv(t, r.root, oeShared, oeSharedEnv)
	want := sharedRecords()
	want["other.toml#[otel]"] = "sha256:keep"
	if got := recordsOf(t, r.root).OtelBlocks; !maps.Equal(got, want) {
		t.Errorf("records = %v, want %v", got, want)
	}
	if strings.Contains(r.out.String(), oeQuestion) {
		t.Error("--upgrade asked")
	}
}

// Row: --upgrade with claude_env = true maintains the user settings: a value init wrote is
// rewritten to the wanted one, an own value stays with kept:, a key the user removed stays removed
// and keeps its record, and nothing unrecorded is added.
func TestOfferOtelEnv_upgradeMaintainsUserSettings(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	r.writeUser(t, map[string]any{envObjectKey: map[string]string{oeDetailsKey: "0", oeLogsKey: "console", oeEnableKey: "1"}})
	recs := map[string]string{
		oeUserRec + oeDetailsKey:            otelenv.Fingerprint("0"),
		oeUserRec + oeLogsKey:               otelenv.Fingerprint("otlp"),
		oeUserRec + oeEnableKey:             otelenv.Fingerprint("1"),
		oeUserRec + "OTEL_METRICS_EXPORTER": otelenv.Fingerprint("otlp"),
	}
	writeRecords(t, r.root, recs)
	r.offer(t, "", upgrade)
	r.wantUserEnv(t, map[string]string{oeDetailsKey: "1", oeLogsKey: "console", oeEnableKey: "1"})
	want := maps.Clone(recs)
	want[oeUserRec+oeDetailsKey] = otelenv.Fingerprint("1")
	got := recordsOf(t, r.root).OtelBlocks
	for k, v := range want {
		if got[k] != v {
			t.Errorf("record %s = %q, want %q", k, got[k], v)
		}
	}
	mustContain(t, "stderr", r.err.String(), "kept: "+r.user+" "+oeLogsKey)
	if strings.Contains(r.out.String(), oeQuestion) {
		t.Error("--upgrade asked")
	}
}

// Row: --upgrade of a user who never chose claude_env = true leaves the user settings alone,
// also where a (colleague's) record matches.
func TestOfferOtelEnv_upgradeLeavesUserSettingsWithoutClaudeEnv(t *testing.T) {
	r := newOE(t, "")
	r.writeUser(t, map[string]any{envObjectKey: map[string]string{oeDetailsKey: "0"}})
	before := readUser(t, r)
	recs := sharedRecords()
	recs[oeUserRec+oeDetailsKey] = otelenv.Fingerprint("0")
	writeRecords(t, r.root, recs)
	r.offer(t, "", upgrade)
	if readUser(t, r) != before {
		t.Errorf("user settings changed:\n%s", readUser(t, r))
	}
	if got := recordsOf(t, r.root).OtelBlocks[oeUserRec+oeDetailsKey]; got != otelenv.Fingerprint("0") {
		t.Errorf("record = %q", got)
	}
}

// Row: a colleague's record of a user key (created.toml is tracked) neither blocks the write after
// a yes nor is dropped; against an own value it marks nothing as init's.
func TestOfferOtelEnv_colleagueUserRecordIgnored(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	r.writeUser(t, map[string]any{envObjectKey: map[string]string{oeLogsKey: "console"}})
	writeRecords(t, r.root, map[string]string{
		oeUserRec + oeEnableKey: otelenv.Fingerprint("1"),
		oeUserRec + oeLogsKey:   otelenv.Fingerprint("otlp"),
		oeUserRec + "OTEL_OLD":  otelenv.Fingerprint("z"),
	})
	r.offer(t, "", nil)
	r.wantUserEnv(t, withUser(oeLogsKey, "console"))
	got := recordsOf(t, r.root).OtelBlocks
	if got[oeUserRec+oeEnableKey] != otelenv.Fingerprint("1") {
		t.Errorf("enable record = %q", got[oeUserRec+oeEnableKey])
	}
	if got[oeUserRec+oeLogsKey] != otelenv.Fingerprint("otlp") || got[oeUserRec+"OTEL_OLD"] != otelenv.Fingerprint("z") {
		t.Errorf("colleague records dropped or changed: %v", got)
	}
	mustContain(t, "stderr", r.err.String(), "kept: "+r.user+" "+oeLogsKey+" heeft een eigen waarde")
}

// Row (Review Focus 4): a hand-edited project value stays on --upgrade, with kept:.
func TestOfferOtelEnv_handEditedValueKept(t *testing.T) {
	r := newOE(t, "")
	write(t, r.root, oeShared, "{\"env\": {\"OTEL_RESOURCE_ATTRIBUTES\": \"mine\"}}\n")
	writeRecords(t, r.root, map[string]string{oeShared + "#" + oeAttrKey: otelenv.Fingerprint(oeRepoAttr)})
	r.offer(t, "", upgrade)
	if got := envOf(t, r.root, oeShared)[oeAttrKey]; got != "mine" {
		t.Errorf("value = %q", got)
	}
	mustContain(t, "stderr", r.err.String(), oeKept, oeAttrKey)
}

// Row: --upgrade with a record of a colleague's settings.local.json, the file absent here.
func TestOfferOtelEnv_upgradeLeavesColleagueLocalRecord(t *testing.T) {
	r := newOE(t, "")
	write(t, r.root, gitignorePath, oeIgnoreLine)
	r.attrs = oeUserAttrs
	records := sharedRecords()
	records[oeLocal+"#"+oeAttrKey] = "sha256:colleague"
	writeRecords(t, r.root, records)
	shared, err := json.Marshal(map[string]any{envObjectKey: oeSharedEnv})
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

// Without a repo, OTEL_RESOURCE_ATTRIBUTES is left out, with a note, also with own attributes;
// the project file gets nothing, the user settings still get their keys.
func TestOfferOtelEnv_noRepoLeavesAttributesOut(t *testing.T) {
	r := newOE(t, oeClaudeOn)
	write(t, r.root, gitignorePath, oeIgnoreLine)
	r.repo, r.attrs = "", oeUserAttrs
	r.offer(t, "", nil)
	wantNoFile(t, r.root, oeShared)
	wantNoFile(t, r.root, oeLocal)
	r.wantUserEnv(t, withUser(oeAttrKey, oeUserAttrs))
	mustContain(t, "stderr", r.err.String(), oeAttrKey)
}

// The proof of the issue: no user value in any file git tracks, created.toml included; the user
// endpoint and attributes stay in the user settings, a header value is never printed.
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
		if body := read(t, r.root, rel); strings.Contains(body, oeMarker) || strings.Contains(body, oeHeaderSecret) {
			t.Errorf("%s holds a user value:\n%s", rel, body)
		}
	}
	mustContain(t, oeLocal, read(t, r.root, oeLocal), oeMarker)
	mustContain(t, "tracked", strings.Join(tracked, ","), oeShared, created.Path)
	if got := r.userEnvNow(t)[oeEndKey]; got != oeUserURL {
		t.Errorf("user endpoint = %q, want it kept", got)
	}
	mustContain(t, "stderr", r.err.String(), "kept: "+r.user+" "+oeEndKey)
	if strings.Contains(r.output(), oeHeaderSecret) {
		t.Error("a header value was printed")
	}
	if strings.Contains(read(t, r.root, created.Path), r.dir) {
		t.Error("the user settings path reached created.toml")
	}
}

// oeInitRepo is a repo with a remote and a host.toml whose [otel_collector] has claude_env = true,
// after a full `init --yes`; user is the user settings path of the test.
func oeInitRepo(t *testing.T) (root, host, user string) {
	t.Helper()
	root = newRepo(t)
	gitIn(t, root, "remote", "add", "origin", "https://github.com/o/r.git")
	host = hostTOMLFor(t)
	body := hostBase + "[telemetry]\notel_dir = " + tomlString(filepath.Join(filepath.Dir(host), "otel")) + "\n\n" + otelTableHeader + "\n" + oeClaudeOn
	if err := os.WriteFile(host, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	user = filepath.Join(t.TempDir(), "settings.json")
	initYes(t, root)
	return root, host, user
}

// offerAt runs offerOtelEnv on root with host and the user settings file user.
func offerAt(t *testing.T, root, host, user string, upgrade bool) bool {
	t.Helper()
	o := Options{HostTOML: host, Upgrade: upgrade, Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, UserSettings: func() (string, error) { return user, nil }}
	wrote, err := offerOtelEnv(o, prompt.NewReader(strings.NewReader("")), root, oeRepo)
	if err != nil {
		t.Fatal(err)
	}
	return wrote
}

// Row: nothing changes: wrote false, the run ends on No changes. (through the whole init), the
// user settings included.
func TestOfferOtelEnv_upgradeIdempotent(t *testing.T) {
	root, host, user := oeInitRepo(t)
	wantEnv(t, root, oeShared, oeSharedEnv)
	if !offerAt(t, root, host, user, false) {
		t.Fatal("interactive offer wrote nothing")
	}
	wantEnv(t, filepath.Dir(user), filepath.Base(user), oeUserEnv)
	withUserFile := func(o *Options) { o.Upgrade = true; o.UserSettings = func() (string, error) { return user, nil } }
	first := run(t, root, "", withUserFile)
	before := snapshot(t, root)
	userBefore := read(t, filepath.Dir(user), filepath.Base(user))
	second := run(t, root, "", withUserFile)
	for _, r := range []result{first, second} {
		if r.code != 0 || !strings.HasSuffix(r.out, "No changes.\n") {
			t.Fatalf("upgrade: rc %d\n%q\n%s", r.code, r.out, r.err)
		}
	}
	if !sameSnapshot(before, snapshot(t, root)) {
		t.Fatal("files changed")
	}
	if read(t, filepath.Dir(user), filepath.Base(user)) != userBefore {
		t.Fatal("user settings changed")
	}
	if offerAt(t, root, host, user, true) {
		t.Error("wrote = true")
	}
}

// finishOffers: a write of the offer is a change, so the run does not end on No changes.
func TestOfferOtelEnv_upgradeWriteIsAChange(t *testing.T) {
	root, _, _ := oeInitRepo(t)
	c := recordsOf(t, root)
	blocks := maps.Clone(c.OtelBlocks)
	blocks[oeShared+"#OTEL_RETIRED"] = otelenv.Fingerprint("x")
	write(t, root, created.Path, string(created.Encode(c.ReplaceOtelBlocks(blocks))))
	settings := strings.Replace(read(t, root, oeShared), "\"OTEL_RESOURCE_ATTRIBUTES\": \"lighthouse.repo=o/r\"", "\"OTEL_RESOURCE_ATTRIBUTES\": \"lighthouse.repo=o/r\",\n    \"OTEL_RETIRED\": \"x\"", 1)
	write(t, root, oeShared, settings)
	if _, ok := envOf(t, root, oeShared)["OTEL_RETIRED"]; !ok {
		t.Fatal("fixture: retired key not in settings.json")
	}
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
	r := newOE(t, oeClaudeOn)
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
	r := newOE(t, oeClaudeOn)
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
	r := newOE(t, oeClaudeOn)
	write(t, r.root, ".git/info/exclude", oeIgnoreLine)
	r.offer(t, "", func(o *Options) { o.files.local = true })
	if files := recordsOf(t, r.root).Files; len(files) != 1 || files[0] != oeLocal {
		t.Errorf("files = %v", files)
	}
}
