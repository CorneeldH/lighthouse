package usage

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/testpath"
)

const fakeAppServerEnv = "LIGHTHOUSE_FAKE_APP_SERVER"

var codexFixedNow = time.Date(2026, 9, 28, 22, 0, 0, 0, time.UTC)

// TestFakeAppServer is the fake codex app-server: the test binary runs itself
// as the child process. Without the env variable it is skipped.
func TestFakeAppServer(t *testing.T) {
	if os.Getenv(fakeAppServerEnv) == "" {
		t.Skip("only runs as the child of a fake reader")
	}
	// Every mode ignores SIGTERM and drains stdin to EOF, so a method written
	// before the client closed the pipe is always logged.
	signal.Ignore(syscall.SIGTERM)
	mode := os.Getenv("FAKE_MODE")
	logf, err := os.OpenFile(os.Getenv("FAKE_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		os.Exit(4)
	}
	logLine := func(s string) { _, _ = logf.WriteString(s + "\n") }
	logLine("home=" + os.Getenv("CODEX_HOME"))
	if mode == "stubborn" {
		logLine("pid=" + strconv.Itoa(os.Getpid()))
	}
	out := func(s string) { _, _ = os.Stdout.WriteString(s + "\n") }

	in := bufio.NewReader(os.Stdin)
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			os.Exit(0)
		}
		var msg struct {
			ID     *int   `json:"id"`
			Method string `json:"method"`
		}
		if json.Unmarshal(line, &msg) != nil {
			continue
		}
		logLine(msg.Method)
		if msg.Method == "account/rateLimitResetCredit/consume" {
			os.Exit(3)
		}
		if msg.ID == nil {
			continue
		}
		switch *msg.ID {
		case 1:
			out(`{"id":1,"result":{}}`)
			switch mode {
			case "eof":
				os.Exit(0)
			case "stubborn":
				time.Sleep(time.Hour)
			}
		case 2:
			fakeAnswer(t, mode, out)
		}
	}
}

func fakeAnswer(t *testing.T, mode string, out func(string)) {
	t.Helper()
	answer := func(mutate func(map[string]any)) {
		out(`{"id":2,"result":` + fakeFixture(t, mutate) + `}`)
	}
	switch mode {
	case "ok":
		answer(nil)
	case "noise":
		out("niet-json")
		out(`{"id":7,"result":{}}`)
		answer(nil)
	case "flat":
		answer(func(r map[string]any) { delete(r, "rateLimitsByLimitId") })
	case "float":
		answer(func(r map[string]any) {
			everyLimit(r, func(l map[string]any) { l["primary"].(map[string]any)["usedPercent"] = 54.6 })
		})
	case "nowindow":
		answer(func(r map[string]any) { everyLimit(r, func(l map[string]any) { delete(l, "secondary") }) })
	case "nullreset":
		answer(func(r map[string]any) {
			everyLimit(r, func(l map[string]any) { l["primary"].(map[string]any)["resetsAt"] = nil })
		})
	case "badcredits":
		answer(func(r map[string]any) { delete(r["rateLimitResetCredits"].(map[string]any), "availableCount") })
	case "error":
		out(`{"id":2,"error":{"message":"x"}}`)
	case "noresult":
		out(`{"id":2}`)
	}
}

// everyLimit applies f to both places the fixture carries the codex limits.
func everyLimit(r map[string]any, f func(map[string]any)) {
	if l, ok := r["rateLimits"].(map[string]any); ok {
		f(l)
	}
	if per, ok := r["rateLimitsByLimitId"].(map[string]any); ok {
		f(per["codex"].(map[string]any))
	}
}

// fakeFixture returns the fixture as one compact line, after mutate.
func fakeFixture(t *testing.T, mutate func(map[string]any)) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "codex", "app_server_response.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if mutate != nil {
		mutate(m)
	}
	out, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// fakeReaderModes builds a reader whose command is this test binary; modes
// maps a home to its fake mode.
func fakeReaderModes(t *testing.T, modes map[string]string, homes ...string) (CodexReader, string) {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "fake.log")
	return CodexReader{
		Homes:   homes,
		Timeout: 5 * time.Second,
		Now:     func() time.Time { return codexFixedNow },
		Command: func(ctx context.Context, home string) *exec.Cmd {
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestFakeAppServer$")
			cmd.Env = append(os.Environ(),
				fakeAppServerEnv+"=1",
				"FAKE_MODE="+modes[home],
				"FAKE_LOG="+logPath,
				"CODEX_HOME="+home,
			)
			return cmd
		},
	}, logPath
}

func fakeReader(t *testing.T, mode string, homes ...string) (CodexReader, string) {
	t.Helper()
	modes := map[string]string{}
	for _, h := range homes {
		modes[h] = mode
	}
	return fakeReaderModes(t, modes, homes...)
}

func wantFixtureState() CodexState {
	return CodexState{
		Source:       "app-server",
		GeneratedAt:  "2026-09-28T22:00:00Z",
		Session:      &CodexWindow{Pct: 55, ResetAt: "2026-09-28T23:23:29Z"},
		Week:         CodexWindow{Pct: 66, ResetAt: "2026-10-03T17:17:59Z"},
		ResetCredits: json.RawMessage(`{"available":2,"expires":["2026-10-04T23:53:00Z","2026-10-22T20:18:18Z"]}`),
	}
}

func TestCodexAppServerReadsFixture(t *testing.T) {
	// ok: plain answer; noise: non-JSON and a foreign id first; flat: only
	// the top-level rateLimits.
	for _, mode := range []string{"ok", "noise", "flat"} {
		t.Run(mode, func(t *testing.T) {
			r, _ := fakeReader(t, mode, "h")
			got, err := r.Read(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, wantFixtureState()) {
				t.Errorf("got %+v, want %+v", got, wantFixtureState())
			}
		})
	}
}

func TestCodexAppServerMethods(t *testing.T) {
	r, logPath := fakeReader(t, "ok", "h")
	if _, err := r.Read(context.Background()); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	want := "home=h\ninitialize\ninitialized\naccount/rateLimits/read\n"
	if string(raw) != want {
		t.Errorf("methods = %q, want %q", raw, want)
	}
}

func TestCodexAppServerFloatPct(t *testing.T) {
	r, _ := fakeReader(t, "float", "h")
	got, err := r.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Session.Pct != 54 {
		t.Errorf("Session.Pct = %d, want 54", got.Session.Pct)
	}
}

func TestCodexAppServerRejects(t *testing.T) {
	for _, mode := range []string{"error", "noresult", "eof", "nowindow", "nullreset", "hang"} {
		t.Run(mode, func(t *testing.T) {
			r, _ := fakeReader(t, mode, "h")
			// A bad answer is rejected on what the reader read, never by its timeout: the
			// error says which. hang has nothing to read: its 300 ms timeout plus the 2 s
			// WaitDelay must win from the 20 s default (#338).
			r.Timeout = time.Minute
			if mode == "hang" {
				r.Timeout = 300 * time.Millisecond
			}
			start := time.Now()
			got, err := r.Read(context.Background())
			if err == nil {
				t.Fatalf("want an error, got %+v", got)
			}
			if !reflect.DeepEqual(got, CodexState{}) {
				t.Errorf("state = %+v, want zero", got)
			}
			timedOut := strings.Contains(err.Error(), "no answer within the timeout")
			if timedOut != (mode == "hang") {
				t.Errorf("error = %q: a timeout for mode %s", err, mode)
			}
			if mode == "hang" && time.Since(start) > 10*time.Second {
				t.Errorf("took %v, want far under the 20 s default", time.Since(start))
			}
		})
	}
}

func TestCodexAppServerStubborn(t *testing.T) {
	r, logPath := fakeReader(t, "stubborn", "h")
	r.Timeout = 300 * time.Millisecond
	start := time.Now()
	_, err := r.Read(context.Background())
	if err == nil {
		t.Fatal("want an error")
	}
	// The fake sleeps an hour; the right outcome is the timeout plus the WaitDelay.
	// 20 s of room keeps a slow runner green and an hour-long wait red (#338).
	if took := time.Since(start); took > r.Timeout+codexWaitDelay+20*time.Second {
		t.Errorf("took %v, want within timeout + WaitDelay + 20s", took)
	}
	if !strings.Contains(err.Error(), "no answer within the timeout") {
		t.Errorf("error = %q, want the timeout reason", err)
	}
	raw, rerr := os.ReadFile(logPath)
	if rerr != nil {
		t.Fatal(rerr)
	}
	var pid int
	for _, l := range strings.Split(string(raw), "\n") {
		if v, ok := strings.CutPrefix(l, "pid="); ok {
			pid, _ = strconv.Atoi(v)
		}
	}
	if pid == 0 {
		t.Fatalf("no pid in log %q", raw)
	}
	requireProcessGone(t, pid)
}

func TestCodexReaderFirstHomeWins(t *testing.T) {
	r, logPath := fakeReader(t, "ok", "a", "b")
	if _, err := r.Read(context.Background()); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(logPath)
	if strings.Contains(string(raw), "home=b") || !strings.Contains(string(raw), "home=a") {
		t.Errorf("log = %q, want only home=a", raw)
	}
}

func TestCodexReaderSecondHome(t *testing.T) {
	r, _ := fakeReaderModes(t, map[string]string{"a": "eof", "b": "ok"}, "a", "b")
	got, err := r.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, wantFixtureState()) {
		t.Errorf("got %+v, want %+v", got, wantFixtureState())
	}
}

func TestCodexReaderAllHomesFail(t *testing.T) {
	r, _ := fakeReader(t, "noresult", "a", "b")
	_, err := r.Read(context.Background())
	if err == nil {
		t.Fatal("want an error")
	}
	want := "app-server: a: app-server returned an answer without result; b: app-server returned an answer without result; rollout-log: no usable rate_limits line in the session logs"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
}

func TestNewCodexReaderNoHome(t *testing.T) {
	testpath.SetHome(t, "")
	t.Setenv("CODEX_HOME", "")
	if _, err := NewCodexReader(); err == nil {
		t.Error("want an error without HOME")
	}
}

func TestNewCodexReaderHomes(t *testing.T) {
	h := testpath.Abs("h")
	testpath.SetHome(t, h)
	t.Setenv("CODEX_HOME", "")
	r, err := NewCodexReader()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Homes) != 2 || r.Homes[0] != filepath.Join(h, ".codex") || r.Homes[1] != filepath.Join(h, ".codex-specreview") {
		t.Errorf("Homes = %v", r.Homes)
	}
	if r.Timeout != 20*time.Second {
		t.Errorf("Timeout = %v, want 20s", r.Timeout)
	}
}

func TestNewCodexReaderCodexHome(t *testing.T) {
	codex := testpath.Abs("run", "codex")
	testpath.SetHome(t, testpath.Abs("h"))
	t.Setenv("CODEX_HOME", codex)
	r, err := NewCodexReader()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Homes, []string{codex}) {
		t.Errorf("Homes = %v", r.Homes)
	}
	if r.Timeout != 20*time.Second {
		t.Errorf("Timeout = %v, want 20s", r.Timeout)
	}
}

func TestNewCodexReaderCodexHomeWithoutHome(t *testing.T) {
	codex := testpath.Abs("run", "codex")
	testpath.SetHome(t, "")
	t.Setenv("CODEX_HOME", codex)
	r, err := NewCodexReader()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Homes, []string{codex}) {
		t.Errorf("Homes = %v", r.Homes)
	}
}

func TestCodexHome(t *testing.T) {
	h, codex := testpath.Abs("h"), testpath.Abs("run", "codex")
	cases := []struct {
		home, codexHome, want string
		wantErr               bool
	}{
		{h, "", filepath.Join(h, ".codex"), false},
		{h, codex, codex, false},
		{"", codex, codex, false},
		{"", "", "", true},
	}
	for _, c := range cases {
		t.Run(c.home+"|"+c.codexHome, func(t *testing.T) {
			testpath.SetHome(t, c.home)
			t.Setenv("CODEX_HOME", c.codexHome)
			got, err := CodexHome()
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
			if got != c.want {
				t.Errorf("CodexHome = %q, want %q", got, c.want)
			}
		})
	}
}

// This is a pure-logic change; the likely regression surface is which limits
// block parseAppServer reads, and whether one odd entry fails the reading.
func TestParseAppServerLimitSelection(t *testing.T) {
	limits := func(session, week int) string {
		return fmt.Sprintf(`{"primary":{"usedPercent":%d,"resetsAt":1790000000},"secondary":{"usedPercent":%d,"resetsAt":1790600000}}`, session, week)
	}
	cases := []struct {
		name        string
		result      string
		wantSession int
		wantWeek    int
	}{
		{"odd extra id is ignored", `{"rateLimitsByLimitId":{"other":"odd","codex":` + limits(11, 22) + `}}`, 11, 22},
		{"null codex falls back to rateLimits", `{"rateLimits":` + limits(33, 44) + `,"rateLimitsByLimitId":{"codex":null}}`, 33, 44},
		{"codex wins over rateLimits", `{"rateLimits":` + limits(1, 2) + `,"rateLimitsByLimitId":{"codex":` + limits(55, 66) + `}}`, 55, 66},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := parseAppServer([]byte(tc.result), codexFixedNow)
			if err != nil {
				t.Fatal(err)
			}
			if got.Session.Pct != tc.wantSession || got.Week.Pct != tc.wantWeek {
				t.Errorf("pct = %d/%d, want %d/%d", got.Session.Pct, got.Week.Pct, tc.wantSession, tc.wantWeek)
			}
		})
	}
}

func TestCodexStateCredits(t *testing.T) {
	tests := []struct {
		name string
		raw  json.RawMessage
		want *ResetCredits
	}{
		{"nil", nil, nil},
		{"null", json.RawMessage("null"), nil},
		{"zero", json.RawMessage(`{"available":0,"expires":[]}`), &ResetCredits{Available: 0, Expires: []string{}}},
		{"two", json.RawMessage(`{"available":2,"expires":["2026-12-01T10:00:00Z","2026-12-09T10:00:00Z"]}`),
			&ResetCredits{Available: 2, Expires: []string{"2026-12-01T10:00:00Z", "2026-12-09T10:00:00Z"}}},
		{"unreadable", json.RawMessage(`{"available":"x"}`), nil},
		{"no expires key", json.RawMessage(`{"available":1}`), &ResetCredits{Available: 1, Expires: []string{}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CodexState{ResetCredits: tc.raw}.Credits()
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Credits() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
