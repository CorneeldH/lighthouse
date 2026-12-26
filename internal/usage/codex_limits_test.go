package usage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeLimits(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "limits.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadCodexLimitsTable(t *testing.T) {
	cases := []struct {
		name, body  string
		session, wk *int
		present     bool
	}{
		{"both", "[codex_usage]\nreview_pct_session = 0\nreview_pct_week = 80\n", intp(0), intp(80), true},
		{"only week", "[codex_usage]\nreview_pct_week = 50\n", nil, intp(50), true},
		{"no table", "[usage]\nhalt_pct_session = 90\n", nil, nil, false},
		{"empty table", "[codex_usage]\n", nil, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, present, err := LoadCodexLimits(writeLimits(t, tc.body))
			if err != nil {
				t.Fatal(err)
			}
			if present != tc.present || !eqPtr(got.Session, tc.session) || !eqPtr(got.Week, tc.wk) {
				t.Errorf("got %+v present=%v", got, present)
			}
		})
	}
	if _, present, err := LoadCodexLimits(filepath.Join(t.TempDir(), "gone.toml")); present || err != nil {
		t.Errorf("missing file: present=%v err=%v", present, err)
	}
	if _, present, err := LoadCodexLimits(""); present || err != nil {
		t.Errorf("empty path: present=%v err=%v", present, err)
	}
}

func eqPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func TestLoadCodexLimitsRejects(t *testing.T) {
	for name, body := range map[string]string{
		"typo key":  "[codex_usage]\nreview_pct_sesion = 10\n",
		"negative":  "[codex_usage]\nreview_pct_week = -1\n",
		"over 100":  "[codex_usage]\nreview_pct_session = 101\n",
		"bad toml":  "[codex_usage\n",
		"wrong typ": "[codex_usage]\nreview_pct_week = \"x\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := LoadCodexLimits(writeLimits(t, body)); err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestResolveHostLimitsPrefersHostToml(t *testing.T) {
	host := writeLimits(t, "[codex_usage]\nreview_pct_session = 10\n")
	state := t.TempDir()
	if err := os.WriteFile(filepath.Join(state, CodexLimitsFile), []byte("[codex_usage]\nreview_pct_session = 99\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, present, err := ResolveHostLimits(host, state)
	if err != nil || !present || !eqPtr(got.Session, intp(10)) {
		t.Errorf("got %+v present=%v err=%v", got, present, err)
	}
}

func TestResolveHostLimitsStateFallback(t *testing.T) {
	state := t.TempDir()
	if err := os.WriteFile(filepath.Join(state, CodexLimitsFile), []byte(string(RenderCodexLimits(CodexLimits{Week: intp(30)}))), 0o600); err != nil {
		t.Fatal(err)
	}
	got, present, err := ResolveHostLimits(filepath.Join(t.TempDir(), "gone.toml"), state)
	if err != nil || !present || !eqPtr(got.Week, intp(30)) || got.Session != nil {
		t.Errorf("got %+v present=%v err=%v", got, present, err)
	}
}

func TestResolveHostLimitsStateMarkerIsError(t *testing.T) {
	state := t.TempDir()
	if err := os.WriteFile(filepath.Join(state, CodexLimitsFile), []byte("unreadable = \"x\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ResolveHostLimits(filepath.Join(t.TempDir(), "gone.toml"), state); err == nil {
		t.Error("want an error for the unreadable marker")
	}
}

func TestResolveHostLimitsNothing(t *testing.T) {
	for _, state := range []string{"", t.TempDir()} {
		got, present, err := ResolveHostLimits(filepath.Join(t.TempDir(), "gone.toml"), state)
		if present || err != nil || got.Session != nil || got.Week != nil {
			t.Errorf("state %q: got %+v present=%v err=%v", state, got, present, err)
		}
	}
}

func TestRenderCodexLimits(t *testing.T) {
	if got := RenderCodexLimits(CodexLimits{}); got != nil {
		t.Errorf("empty = %q, want nil", got)
	}
	got := string(RenderCodexLimits(CodexLimits{Session: intp(0), Week: intp(7)}))
	if want := "[codex_usage]\nreview_pct_session = 0\nreview_pct_week = 7\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if !strings.HasSuffix(got, "\n") {
		t.Error("no trailing newline")
	}
}
