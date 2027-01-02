package workplace

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/testpath"
)

const testUUID = "0b8f3a52-6c1e-4d7a-9f20-3a1c5e7b9d11"

var (
	testInstr = testpath.Abs("abs", "instr.md")
	testMCP   = testpath.Abs("abs", "mcp.json")
	testState = testpath.Abs("state")
)

const modeResume = "resume"

func baseSpec() LaunchSpec {
	return LaunchSpec{
		Repo: "CorneeldH/lighthouse", Issue: 113, SessionID: testUUID,
		Mode: "start", Profile: "dev", Prompt: "do the thing",
		Native: true, InstructionsFile: testInstr, MCPConfig: testMCP,
	}
}

var testNow = time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)

func TestNewCarrierArgsStart(t *testing.T) {
	c, err := NewCarrier(baseSpec(), testState, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"--permission-mode", "auto", "--strict-mcp-config",
		"--allowedTools=Read(~/.claude/plugins/cache/**)",
		"--mcp-config", testMCP,
		"--append-system-prompt-file", testInstr,
		"--session-id", testUUID,
		"--model", "sonnet",
		"do the thing",
	}
	if !reflect.DeepEqual(c.Args, want) {
		t.Errorf("args:\n got %q\nwant %q", c.Args, want)
	}
	wantEnv := map[string]string{"LIGHTHOUSE_CONTROLLER_RUN": testUUID, "LIGHTHOUSE_STATE_DIR": testState}
	if !reflect.DeepEqual(c.Env, wantEnv) {
		t.Errorf("env: got %v, want %v", c.Env, wantEnv)
	}
	if c.Version != 1 || c.Repo != "CorneeldH/lighthouse" || c.Issue != 113 ||
		c.SessionID != testUUID || c.Mode != "start" || c.Profile != "dev" ||
		c.CreatedAt != "2026-10-31T12:00:00Z" {
		t.Errorf("fields: %+v", c)
	}
}

func TestNewCarrierArgsResumeNoMCP(t *testing.T) {
	l := baseSpec()
	l.Mode, l.MCPConfig, l.Native = modeResume, "", false
	c, err := NewCarrier(l, testState, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"--permission-mode", "auto", "--strict-mcp-config",
		"--allowedTools=Read(~/.claude/plugins/cache/**)",
		"--append-system-prompt-file", testInstr,
		"--resume", testUUID,
		"do the thing",
	}
	if !reflect.DeepEqual(c.Args, want) {
		t.Errorf("args:\n got %q\nwant %q", c.Args, want)
	}
}

// The model of the profile replaces that of the native lane, and the flags stand before the prompt.
func TestNewCarrierModelArgs(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*LaunchSpec)
		want   string // the arguments after the session id
	}{
		{"none", func(l *LaunchSpec) { l.Native = false }, "go"},
		{"both", func(l *LaunchSpec) { l.Native, l.Model, l.Effort = false, "haiku", "low" }, "--model haiku --effort low go"},
		{"on a resume", func(l *LaunchSpec) { l.Mode, l.Model, l.Effort = modeResume, "fable", "max" }, "--model fable --effort max go"},
		{"effort on the native lane", func(l *LaunchSpec) { l.Effort = "high" }, "--model sonnet --effort high go"},
		{"model before the native lane", func(l *LaunchSpec) { l.Model = "opus" }, "--model opus go"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := baseSpec()
			l.Prompt = "go"
			c.mutate(&l)
			got, err := NewCarrier(l, testState, "", testNow)
			if err != nil {
				t.Fatal(err)
			}
			if rest := strings.Join(got.Args[slices.Index(got.Args, testUUID)+1:], " "); rest != c.want {
				t.Errorf("args after the session id = %q, want %q", rest, c.want)
			}
		})
	}
}

func TestNewCarrierRejects(t *testing.T) {
	cases := map[string]func(*LaunchSpec){
		"session not uuid":   func(l *LaunchSpec) { l.SessionID = "abc" },
		"session upper case": func(l *LaunchSpec) { l.SessionID = strings.ToUpper(testUUID) },
		"mode x":             func(l *LaunchSpec) { l.Mode = "x" },
		"relative instr":     func(l *LaunchSpec) { l.InstructionsFile = "instr.md" },
		"empty instr":        func(l *LaunchSpec) { l.InstructionsFile = "" },
		"relative mcp":       func(l *LaunchSpec) { l.MCPConfig = "mcp.json" },
		"NUL in prompt":      func(l *LaunchSpec) { l.Prompt = "a\x00b" },
		"prompt is a flag":   func(l *LaunchSpec) { l.Prompt = "--help" },
		"prompt dash":        func(l *LaunchSpec) { l.Prompt = "-p x" },
	}
	for name, mutate := range cases {
		l := baseSpec()
		mutate(&l)
		if _, err := NewCarrier(l, testState, "", testNow); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func TestNewCarrierRejectsRelativeStateDir(t *testing.T) {
	for _, dir := range []string{"", "state"} {
		if _, err := NewCarrier(baseSpec(), dir, "", testNow); err == nil {
			t.Errorf("state dir %q: want error", dir)
		}
	}
}

func TestNewCarrierAcceptsDashInsidePrompt(t *testing.T) {
	l := baseSpec()
	l.Prompt = "fix a-b --now"
	c, err := NewCarrier(l, testState, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Args[len(c.Args)-1]; got != "fix a-b --now" {
		t.Errorf("last arg = %q", got)
	}
}

func TestWriteCarrierTightensExistingDir(t *testing.T) {
	dir := t.TempDir()
	carriers := filepath.Join(dir, "carriers")
	if err := os.Mkdir(carriers, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(carriers, 0o755); err != nil { // past the umask
		t.Fatal(err)
	}
	c, err := NewCarrier(baseSpec(), dir, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := WriteCarrier(dir, "", "ws-1", c); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(carriers)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o700 {
		t.Errorf("dir mode %v, want 0700", fi.Mode().Perm())
	}
}

func TestWriteCarrierAtomic0600(t *testing.T) {
	dir := t.TempDir()
	c, err := NewCarrier(baseSpec(), dir, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	path, err := WriteCarrier(dir, "", "ws-1", c)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "carriers", "ws-1.json"); path != want || CarrierPath(dir, "", "ws-1") != want {
		t.Errorf("path %q, CarrierPath %q, want %q", path, CarrierPath(dir, "", "ws-1"), want)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want 0600", fi.Mode().Perm())
	}
	raw, _ := os.ReadFile(path)
	var back Carrier
	if err := json.Unmarshal(raw, &back); err != nil || back.Version != 1 || back.SessionID != testUUID {
		t.Errorf("read back: %+v err=%v", back, err)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "carriers"))
	if len(entries) != 1 {
		t.Errorf("want only the carrier in the dir, got %d entries", len(entries))
	}
	if err := RemoveCarrier(dir, "", "ws-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("carrier still present: %v", err)
	}
	if err := RemoveCarrier(dir, "", "ws-1"); err != nil {
		t.Errorf("removing a missing carrier: %v", err)
	}
}

func TestWriteCarrierRejectsWorkspaceID(t *testing.T) {
	dir := t.TempDir()
	c, _ := NewCarrier(baseSpec(), dir, "", testNow)
	for _, id := range []string{"../x", ".x", "a/b", ""} {
		if _, err := WriteCarrier(dir, "", id, c); err == nil {
			t.Errorf("id %q: want error", id)
		}
		if err := RemoveCarrier(dir, "", id); err == nil {
			t.Errorf("remove id %q: want error", id)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("something was written under the state dir: %v (err %v)", entries, err)
	}
}

func TestCarrierHasNoToken(t *testing.T) {
	t.Setenv("GH_TOKEN", "ghp_secret")
	t.Setenv("GITHUB_TOKEN", "gho_secret")
	dir := t.TempDir()
	c, _ := NewCarrier(baseSpec(), dir, "", testNow)
	path, err := WriteCarrier(dir, "", "ws-1", c)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	for _, bad := range []string{"ghp_secret", "gho_secret"} {
		if bytes.Contains(raw, []byte(bad)) {
			t.Errorf("carrier contains %q", bad)
		}
	}
	var back Carrier
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	for k := range back.Env {
		if strings.Contains(strings.ToUpper(k), "TOKEN") {
			t.Errorf("carrier env has a token key %q", k)
		}
	}
}

func TestCarrierPathPerNode(t *testing.T) {
	dir := t.TempDir()
	if got, want := CarrierPath(dir, "", "ws-1"), filepath.Join(dir, "carriers", "ws-1.json"); got != want {
		t.Errorf("self path %q, want %q", got, want)
	}
	if got, want := CarrierPath(dir, "node-a", "ws-1"), filepath.Join(dir, "carriers", "node-a", "ws-1.json"); got != want {
		t.Errorf("node path %q, want %q", got, want)
	}
	c := Carrier{Version: CarrierVersion}
	for _, node := range []string{"../x", "a/b", ".", "-x"} {
		if _, err := WriteCarrier(dir, node, "ws-1", c); err == nil {
			t.Errorf("WriteCarrier accepted node %q", node)
		}
		if err := RemoveCarrier(dir, node, "ws-1"); err == nil {
			t.Errorf("RemoveCarrier accepted node %q", node)
		}
	}
}

func TestRemoveCarrierOtherNodeUntouched(t *testing.T) {
	dir := t.TempDir()
	c := Carrier{Version: CarrierVersion}
	for _, node := range []string{"", "node-a"} {
		if _, err := WriteCarrier(dir, node, "ws-1", c); err != nil {
			t.Fatal(err)
		}
	}
	if err := RemoveCarrier(dir, "node-a", "ws-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(CarrierPath(dir, "", "ws-1")); err != nil {
		t.Errorf("self carrier gone after removing node-a's: %v", err)
	}
	if _, err := os.Stat(CarrierPath(dir, "node-a", "ws-1")); !os.IsNotExist(err) {
		t.Errorf("node-a carrier still there: %v", err)
	}
	if err := RemoveCarrier(dir, "", "ws-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(CarrierPath(dir, "", "ws-1")); !os.IsNotExist(err) {
		t.Errorf("self carrier still there: %v", err)
	}
}

func TestNewCarrierToolsRestrictsAvailableTools(t *testing.T) {
	l := baseSpec()
	l.Tools = []string{"Read", "Glob", "Grep", "Write"}
	c, err := NewCarrier(l, testState, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	var tools []string
	for _, a := range c.Args {
		if strings.HasPrefix(a, "--tools") {
			tools = append(tools, a)
		}
		if a == "--allowedTools" || a == "--disallowedTools" {
			t.Errorf("tool restriction must not be a permission flag: %q", a)
		}
	}
	if !reflect.DeepEqual(tools, []string{"--tools=Read,Glob,Grep,Write"}) {
		t.Errorf("tools flags: got %q", tools)
	}
	for _, a := range c.Args {
		if strings.Contains(a, "Bash") {
			t.Errorf("Bash in args: %q", a)
		}
	}
	// The plugin cache read rule stays: it only pre-approves, the tool set is --tools.
	if len(c.Args) < 5 {
		t.Fatalf("args too short: %q", c.Args)
	}
	if !reflect.DeepEqual(c.Args[:5], []string{
		"--permission-mode", "auto", "--strict-mcp-config",
		"--allowedTools=Read(~/.claude/plugins/cache/**)", "--tools=Read,Glob,Grep,Write",
	}) {
		t.Errorf("args head: %q", c.Args[:5])
	}
}

func TestNewCarrierNoToolsHasNoToolsFlag(t *testing.T) {
	c, err := NewCarrier(baseSpec(), testState, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range c.Args {
		if strings.HasPrefix(a, "--tools") {
			t.Errorf("unexpected tools flag %q without Tools", a)
		}
	}
}

func TestNewCarrierToolsWithoutMCPConfigIsStrictAndHasNoMCPConfig(t *testing.T) {
	l := baseSpec() // the profile's MCP config is not passed on: MCPConfig stays empty
	l.MCPConfig = ""
	l.Tools = []string{"Read"}
	c, err := NewCarrier(l, testState, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	strict := 0
	for _, a := range c.Args {
		if a == "--strict-mcp-config" {
			strict++
		}
		if a == "--mcp-config" {
			t.Errorf("--mcp-config present: %q", c.Args)
		}
	}
	if strict != 1 {
		t.Errorf("--strict-mcp-config count %d, want 1: %q", strict, c.Args)
	}
}

// Finding B of the task 9 review. Fails if the carrier of a run without Unset gains an "unset"
// key (the contract the forge target reads stays as it was), if Unset does not reach the carrier
// sorted and once each, or if a name that is no environment variable name passes: it ends up in
// an argv (`env -u <name>`).
func TestNewCarrierUnset(t *testing.T) {
	dir := t.TempDir()
	c, err := NewCarrier(baseSpec(), dir, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	path, err := WriteCarrier(dir, "", "ws-1", c)
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path); bytes.Contains(raw, []byte("unset")) || c.Version != 1 {
		t.Errorf("carrier without Unset = %s, want version 1 and no unset key", raw)
	}

	l := baseSpec()
	l.Unset = []string{"GITHUB_TOKEN", "GH_TOKEN", "GITHUB_TOKEN"}
	c, err = NewCarrier(l, dir, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"GH_TOKEN", "GITHUB_TOKEN"}; !reflect.DeepEqual(c.Unset, want) {
		t.Errorf("Unset = %q, want %q", c.Unset, want)
	}
	// Fail closed: a target that does not know unset must refuse the carrier, not start the agent
	// with the variables in place, so a carrier with unset has a version a version-1 target rejects.
	if c.Version != 2 {
		t.Errorf("Version = %d with Unset, want 2", c.Version)
	}
	path, err = WriteCarrier(dir, "", "ws-2", c)
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	raw, _ := os.ReadFile(path)
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if got, ok := back["unset"].([]any); !ok || len(got) != 2 {
		t.Errorf("carrier unset = %v, want both names", back["unset"])
	}

	for _, bad := range []string{"-i", "A=B", "GH TOKEN", "", "1X", "X;rm"} {
		l.Unset = []string{bad}
		if _, err := NewCarrier(l, dir, "", testNow); err == nil || !strings.Contains(err.Error(), "unset") {
			t.Errorf("Unset %q: err = %v, want a refusal", bad, err)
		}
	}
}

func TestNewCarrierDenyIsAPermissionRule(t *testing.T) {
	l := baseSpec()
	l.Deny = []string{"Bash(git commit *)", "Bash(git -C * push *)"}
	c, err := NewCarrier(l, testState, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	var deny []string
	for _, a := range c.Args {
		if strings.HasPrefix(a, "--disallowedTools") {
			deny = append(deny, a)
		}
	}
	if !reflect.DeepEqual(deny, []string{"--disallowedTools=Bash(git commit *),Bash(git -C * push *)"}) {
		t.Errorf("deny flags: got %q", deny)
	}
	if c.Args[len(c.Args)-1] != "do the thing" {
		t.Errorf("the prompt must stay last: %q", c.Args)
	}
	l.Deny = nil
	c, _ = NewCarrier(l, testState, "", testNow)
	for _, a := range c.Args {
		if strings.HasPrefix(a, "--disallowedTools") {
			t.Errorf("no deny, yet %q", a)
		}
	}
}

func TestNewCarrierPermissionMode(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", "auto"}, {"auto", "auto"}, {"bypassPermissions", "bypassPermissions"},
	} {
		l := baseSpec()
		l.PermissionMode = tc.in
		c, err := NewCarrier(l, testState, "", testNow)
		if err != nil {
			t.Fatalf("mode %q: %v", tc.in, err)
		}
		if !reflect.DeepEqual(c.Args[0:2], []string{"--permission-mode", tc.want}) || c.Version != CarrierVersion {
			t.Errorf("mode %q: args %q, version %d", tc.in, c.Args[0:2], c.Version)
		}
	}
}

func TestNewCarrierPermissionModeRejected(t *testing.T) {
	for _, tc := range []struct {
		name, mode string
		deny       []string
	}{
		{"unknown", "plan", nil},
		{"bypass with deny", "bypassPermissions", []string{"Bash(git commit:*)"}},
	} {
		l := baseSpec()
		l.PermissionMode, l.Deny = tc.mode, tc.deny
		_, err := NewCarrier(l, testState, "", testNow)
		if err == nil || !strings.Contains(err.Error(), "permission mode") {
			t.Errorf("%s: err = %v, want one naming permission mode", tc.name, err)
		}
	}
}

// The memory limit of host.toml travels in the carrier as a systemd size; without it the field is
// absent and the carrier is as before (#1159).
func TestNewCarrierMemoryMax(t *testing.T) {
	l := baseSpec()
	c, err := NewCarrier(l, testState, "", testNow)
	if err != nil || c.MemoryMax != "" {
		t.Fatalf("without a limit: %+v, %v", c, err)
	}
	raw, _ := json.Marshal(c)
	if strings.Contains(string(raw), "memory_max") {
		t.Errorf("no limit must leave the field out: %s", raw)
	}
	l.MemoryMaxGB = 8
	if c, err = NewCarrier(l, testState, "", testNow); err != nil || c.MemoryMax != "8G" {
		t.Fatalf("with 8 GiB: %+v, %v", c, err)
	}
	l.MemoryMaxGB = -1
	if _, err = NewCarrier(l, testState, "", testNow); err == nil {
		t.Error("a negative limit must be refused")
	}
}

// The allow rule of a permission decision (#1082) travels as one extra --allowedTools flag, joined
// with "=" and commas, next to the fixed plugin cache rule, which keeps applying: two flags both
// apply (proven in task 1 of the plan). Red when Allow is dropped, merged into the plugin rule or
// placed after the prompt.
func TestNewCarrierAllowIsOneExtraFlag(t *testing.T) {
	l := baseSpec()
	l.Mode, l.MCPConfig, l.Native = modeResume, "", false
	l.Allow = []string{"Edit(//w/x.go)", "Read(//w/y.go)"}
	c, err := NewCarrier(l, testState, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"--permission-mode", "auto", "--strict-mcp-config",
		"--allowedTools=Read(~/.claude/plugins/cache/**)",
		"--allowedTools=Edit(//w/x.go),Read(//w/y.go)",
		"--append-system-prompt-file", testInstr,
		"--resume", testUUID,
		"do the thing",
	}
	if !reflect.DeepEqual(c.Args, want) {
		t.Errorf("args:\n got %q\nwant %q", c.Args, want)
	}
}

// An allow rule that is empty or holds a comma would widen or split the one rule the decision
// granted once joined: the carrier refuses it. Red when such a rule reaches the flag.
func TestNewCarrierAllowRefusesAWiderRule(t *testing.T) {
	for _, bad := range []string{"", "Edit(//w/a.go),Bash", "Edit(//w/a.go)\x00"} {
		l := baseSpec()
		l.Allow = []string{bad}
		if _, err := NewCarrier(l, testState, "", testNow); err == nil || !strings.Contains(err.Error(), "allow") {
			t.Errorf("Allow %q: err = %v, want a refusal", bad, err)
		}
	}
}

func TestNewCarrier_SetsClaudeCodeTmpdir(t *testing.T) {
	scratchDir := testpath.Abs("scratch")
	cases := []struct {
		name, dir, want string
	}{
		{"scratch dir", scratchDir, scratchDir},
		{"no scratch dir", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, err := NewCarrier(baseSpec(), testState, tc.dir, testNow)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := c.Env["CLAUDE_CODE_TMPDIR"]
			if tc.want == "" && ok || got != tc.want {
				t.Errorf("CLAUDE_CODE_TMPDIR = %q (set %v), want %q", got, ok, tc.want)
			}
		})
	}
}

func TestWriteCarrier_MakesPrivateScratchDir(t *testing.T) {
	state := t.TempDir()
	dir := filepath.Join(t.TempDir(), "a", "scratch")
	c, err := NewCarrier(baseSpec(), state, dir, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := WriteCarrier(state, "", "ws1", c); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(dir)
	if err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("scratch dir: %v, %v; want mode 0700", fi, err)
	}
}

const testTraceparent = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

var testSettings = testpath.Abs("abs", "s.json")

func TestNewCarrierOtelAbsent(t *testing.T) {
	c, err := NewCarrier(baseSpec(), testState, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range c.Args {
		if a == "--settings" {
			t.Errorf("args hold --settings without a SettingsFile: %q", c.Args)
		}
	}
	if _, ok := c.Env[traceparentKey]; ok {
		t.Errorf("env holds TRACEPARENT without a Traceparent: %v", c.Env)
	}
}

func TestNewCarrierOtelSettingsAndTraceparent(t *testing.T) {
	l := baseSpec()
	l.SettingsFile, l.Traceparent = testSettings, testTraceparent
	c, err := NewCarrier(l, testState, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	settings := slices.Index(c.Args, "--settings")
	instr := slices.Index(c.Args, "--append-system-prompt-file")
	if settings < 0 || c.Args[settings+1] != testSettings {
		t.Fatalf("args lack --settings %s: %q", testSettings, c.Args)
	}
	if settings > instr {
		t.Errorf("--settings (%d) must come before --append-system-prompt-file (%d)", settings, instr)
	}
	if c.Env[traceparentKey] != testTraceparent {
		t.Errorf("env TRACEPARENT = %q, want %q", c.Env[traceparentKey], testTraceparent)
	}
	if c.Version != CarrierVersion {
		t.Errorf("version = %d, want %d", c.Version, CarrierVersion)
	}
}

func TestNewCarrierOtelRejectsBadInput(t *testing.T) {
	cases := map[string]func(*LaunchSpec){
		"relative settings":   func(l *LaunchSpec) { l.SettingsFile = "s.json" },
		"bad traceparent":     func(l *LaunchSpec) { l.Traceparent = "x" },
		"uppercase trace id":  func(l *LaunchSpec) { l.Traceparent = strings.ToUpper(testTraceparent) },
		"unsupported flags":   func(l *LaunchSpec) { l.Traceparent = testTraceparent[:len(testTraceparent)-2] + "02" },
		"trailing characters": func(l *LaunchSpec) { l.Traceparent = testTraceparent + "\n" },
	}
	for name, mutate := range cases {
		l := baseSpec()
		mutate(&l)
		if _, err := NewCarrier(l, testState, "", testNow); err == nil {
			t.Errorf("%s: NewCarrier accepted it", name)
		}
	}
}

func TestCarrierHasNoTokenWithOtel(t *testing.T) {
	t.Setenv("GH_TOKEN", "ghp_secret")
	l := baseSpec()
	l.SettingsFile, l.Traceparent = testSettings, testTraceparent
	dir := t.TempDir()
	c, err := NewCarrier(l, dir, "", testNow)
	if err != nil {
		t.Fatal(err)
	}
	path, err := WriteCarrier(dir, "", "ws-1", c)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if bytes.Contains(raw, []byte("ghp_secret")) {
		t.Error("carrier contains the token")
	}
}
