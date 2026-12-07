package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/stubbin"
	"github.com/CorneeldH/lighthouse/internal/testpath"
	tri "github.com/CorneeldH/lighthouse/internal/triage"
)

// fakeClaude puts a claude on the PATH that writes its arguments (NUL-separated), its stdin and
// its cwd into dir, then runs body.
func fakeClaude(t *testing.T, body string) (dir string) {
	t.Helper()
	stubbin.RequirePOSIX(t, "for loop over \"$@\", stdin through cat and pwd")
	dir = t.TempDir()
	bin := t.TempDir()
	script := "for a in \"$@\"; do printf '%s\\0' \"$a\"; done > " + stubbin.Quote(filepath.Join(dir, "args")) + "\n" +
		"cat > " + stubbin.Quote(filepath.Join(dir, "stdin")) + "\n" +
		"pwd > " + stubbin.Quote(filepath.Join(dir, "cwd")) + "\n" +
		body + "\n"
	stubbin.MakeScript(t, bin, "claude", script)
	stubbin.Prepend(t, bin)
	return dir
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestExecJudgeFlags(t *testing.T) {
	rec := fakeClaude(t, `printf '{"is_error":false}'`)
	work := t.TempDir()

	settings := `{"disableAllHooks":true}`
	out, err := execJudge(context.Background(), work, "the prompt\n", judgeConfig{Settings: settings}, triageSpec)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"is_error":false}` {
		t.Errorf("stdout = %q", out)
	}
	args := strings.Split(strings.TrimSuffix(readFile(t, filepath.Join(rec, "args")), "\x00"), "\x00")
	want := []string{"-p", "--model", "opus", "--tools", "Read,Grep,Glob", "--strict-mcp-config",
		"--setting-sources", "", "--settings", settings, "--no-session-persistence", "--output-format", "json",
		"--json-schema", tri.Schema}
	if !slices.Equal(args, want) {
		t.Errorf("args:\n got %q\nwant %q", args, want)
	}
	if got := readFile(t, filepath.Join(rec, "stdin")); got != "the prompt\n" {
		t.Errorf("stdin = %q", got)
	}
	wantDir, err := filepath.EvalSymlinks(work)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(readFile(t, filepath.Join(rec, "cwd"))); got != wantDir {
		t.Errorf("cwd = %q, want %q", got, wantDir)
	}
}

func TestExecJudgeSpecArgs(t *testing.T) {
	rec := fakeClaude(t, `printf '{}'`)
	spec := judgeSpec{Model: "m", Tools: "", Schema: "{}", Timeout: time.Minute}
	if _, err := execJudge(context.Background(), t.TempDir(), "p", judgeConfig{Settings: "S"}, spec); err != nil {
		t.Fatal(err)
	}
	args := strings.Split(strings.TrimSuffix(readFile(t, filepath.Join(rec, "args")), "\x00"), "\x00")
	want := []string{"-p", "--model", "m", "--tools", "", "--strict-mcp-config", "--setting-sources", "",
		"--settings", "S", "--no-session-persistence", "--output-format", "json", "--json-schema", "{}"}
	if !slices.Equal(args, want) {
		t.Errorf("args:\n got %q\nwant %q", args, want)
	}
}

func TestExecJudgeSpecEnv(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), "env")
	fakeClaude(t, "env > "+stubbin.Quote(envFile)+`; printf '{}'`)
	t.Setenv("LH_SECRET", "x")
	spec := judgeSpec{Model: "m", Schema: "{}", Timeout: time.Minute, Env: func() []string { return []string{"PATH=" + os.Getenv("PATH")} }}
	if _, err := execJudge(context.Background(), t.TempDir(), "p", judgeConfig{Env: []string{"LH_T=1"}}, spec); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, envFile)
	if strings.Contains(got, "LH_SECRET") || !strings.Contains(got, "LH_T=1") {
		t.Errorf("env = %s", got)
	}
}

func TestExecJudgeEnv(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), "env")
	fakeClaude(t, "env > "+stubbin.Quote(envFile)+`; printf '{}'`)
	t.Setenv("LH_T", "0") // the settings env wins over the process env
	if _, err := execJudge(context.Background(), t.TempDir(), "p", judgeConfig{Env: []string{"LH_T=1"}}, triageSpec); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, envFile)
	if !strings.Contains(got, "\nLH_T=1\n") && !strings.HasPrefix(got, "LH_T=1\n") {
		t.Errorf("env lacks LH_T=1:\n%s", got)
	}
	if !strings.Contains(got, "PATH=") {
		t.Errorf("env lacks the inherited PATH:\n%s", got)
	}
}

func TestExecJudgeNonZero(t *testing.T) {
	fakeClaude(t, "printf 'not logged in%0300d' 0 >&2\nexit 1")
	_, err := execJudge(context.Background(), t.TempDir(), "p", judgeConfig{}, triageSpec)
	if err == nil {
		t.Fatal("err = nil, want the failed exit")
	}
	msg := err.Error()
	if !strings.Contains(msg, "exit status 1") || !strings.Contains(msg, "not logged in") {
		t.Errorf("err = %q, want the exit status and the start of stderr", msg)
	}
	if strings.Contains(msg, strings.Repeat("0", 200)) {
		t.Errorf("err carries more than 200 bytes of stderr: %q", msg)
	}
}

func TestExecJudgeTimeout(t *testing.T) {
	// The fake sleeps 120 s: a judge that waits for it takes that long, so a bound of
	// a quarter tells it apart from the 100 ms timeout on any runner (#338).
	fakeClaude(t, "exec sleep 120")
	old := judgeTimeout
	judgeTimeout = 100 * time.Millisecond
	t.Cleanup(func() { judgeTimeout = old })

	start := time.Now()
	_, err := execJudge(context.Background(), t.TempDir(), "p", judgeConfig{}, triageSpec)
	if err == nil {
		t.Fatal("err = nil, want a timeout")
	}
	if !strings.Contains(err.Error(), "deadline exceeded") {
		t.Errorf("err = %v, want the deadline", err)
	}
	if took := time.Since(start); took > 30*time.Second {
		t.Errorf("took %v, want far under the fake's 120 s", took)
	}
}

func TestLoadJudgeConfig(t *testing.T) {
	t.Run("env and modelSettings only", checkJudgeConfigEnvAndModelSettings)
	t.Run("missing file", checkJudgeConfigMissingFile)
	t.Run("null modelSettings is absent", func(t *testing.T) {
		cfg, err := loadJudgeConfig(writeJudgeSettings(t, `{"modelSettings":null}`))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Settings != `{"disableAllHooks":true}` {
			t.Errorf("Settings = %s", cfg.Settings)
		}
	})
	t.Run("unreadable is an error with the path", func(t *testing.T) {
		p := t.TempDir() // a directory: read fails, not ErrNotExist
		if _, err := loadJudgeConfig(p); err == nil || !strings.Contains(err.Error(), p) {
			t.Errorf("err = %v, want the path", err)
		}
	})
	for name, content := range map[string]string{"invalid json": "{", "env not strings": `{"env":{"A":1}}`, "env not object": `{"env":["A"]}`} {
		t.Run(name, func(t *testing.T) {
			p := writeJudgeSettings(t, content)
			if _, err := loadJudgeConfig(p); err == nil || !strings.Contains(err.Error(), p) {
				t.Errorf("err = %v, want an error with the path", err)
			}
		})
	}
}

func checkJudgeConfigEnvAndModelSettings(t *testing.T) {
	p := writeJudgeSettings(t, `{"env":{"B":"2","A":"1"},"modelSettings":{ "effort": "high" },"permissions":{"allow":["Read(/**)"]}}`)
	cfg, err := loadJudgeConfig(p)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"A=1", "B=2"}; !slices.Equal(cfg.Env, want) {
		t.Errorf("Env = %q, want %q", cfg.Env, want)
	}
	if want := `{"disableAllHooks":true,"modelSettings":{"effort":"high"}}`; cfg.Settings != want {
		t.Errorf("Settings = %s, want %s", cfg.Settings, want)
	}
	if strings.Contains(cfg.Settings, "permissions") || strings.Contains(strings.Join(cfg.Env, " "), "Read") {
		t.Errorf("permissions leaked: %+v", cfg)
	}
}

func checkJudgeConfigMissingFile(t *testing.T) {
	for _, p := range []string{filepath.Join(t.TempDir(), "none.json"), ""} {
		cfg, err := loadJudgeConfig(p)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Settings != `{"disableAllHooks":true}` || len(cfg.Env) != 0 {
			t.Errorf("cfg = %+v", cfg)
		}
	}
}

// writeJudgeSettings writes content to a settings.json in a new temp directory and returns its path.
func writeJudgeSettings(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestJudgeSettingsPath(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	c, h := testpath.Abs("c"), testpath.Abs("h")
	if got := judgeSettingsPath(env(map[string]string{"CLAUDE_CONFIG_DIR": c, "HOME": h})); got != filepath.Join(c, "settings.json") {
		t.Errorf("got %q", got)
	}
	if got := judgeSettingsPath(env(map[string]string{"HOME": h})); got != filepath.Join(h, ".claude", "settings.json") {
		t.Errorf("got %q", got)
	}
	if got := judgeSettingsPath(env(nil)); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}
