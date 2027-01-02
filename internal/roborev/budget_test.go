package roborev

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/stubbin"
	"github.com/CorneeldH/lighthouse/internal/testpath"
	"github.com/CorneeldH/lighthouse/internal/usage"
)

func budgetEnv(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	toml := filepath.Join(dir, "lighthouse.toml")
	if err := os.WriteFile(toml, []byte("[project]\nlanguage = \"nl\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_TOML", toml)
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join(t.TempDir(), "no-host.toml"))
	t.Setenv("LIGHTHOUSE_STATE_DIR", "")
	testpath.SetHome(t, filepath.Join(dir, "home"))
	t.Setenv("CODEX_HOME", filepath.Join(dir, "codex-home"))
	t.Setenv("PATH", dir)
}

func TestDefaultBudgetUnreadableCodexIsNotMeasurable(t *testing.T) {
	budgetEnv(t)
	code, body := DefaultBudget()()
	var got struct{ Decision, Reason string }
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	if code != 0 || got.Decision != "not_measurable" {
		t.Errorf("code %d, decision %q; want 0, not_measurable", code, got.Decision)
	}
}

func TestDefaultBudgetFallbackIsExitSix(t *testing.T) {
	budgetEnv(t)
	read := func(context.Context, time.Duration) (usage.CodexState, error) {
		state := usage.CodexState{Source: "app-server"}
		state.Session = &usage.CodexWindow{Pct: 99, ResetAt: "2999-01-01T00:00:00Z"}
		return state, nil
	}
	code, body := budgetFrom(read)()
	var got struct{ Decision string }
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	if code != 6 || got.Decision != "fallback" {
		t.Errorf("code %d, decision %q; want 6, fallback", code, got.Decision)
	}
}

// A panic in the in-process check is an unreadable budget, as a crashing subprocess was.
func TestDefaultBudgetPanicIsUnreadable(t *testing.T) {
	budgetEnv(t)
	read := func(context.Context, time.Duration) (usage.CodexState, error) { panic(errors.New("boom")) }
	if code, body := budgetFrom(read)(); code != 1 || body != "" {
		t.Errorf("code %d, body %q; want 1 and empty", code, body)
	}
}

// With CODEX_HOME set (HOME pointing elsewhere), the gate reads the budget in that home.
func TestDefaultBudgetReadsCodexHome(t *testing.T) {
	budgetEnv(t)
	dir := os.Getenv("PATH")
	if err := os.MkdirAll(filepath.Join(dir, "codex-home"), 0o755); err != nil {
		t.Fatal(err)
	}
	result := `{"rateLimits":{"limitId":"codex","primary":{"usedPercent":10,"windowDurationMins":300,"resetsAt":4102444800},"secondary":{"usedPercent":1,"windowDurationMins":10080,"resetsAt":4102444800}},"rateLimitResetCredits":{"availableCount":0,"credits":[]}}`
	stubbin.RequirePOSIX(t, "the stub codex checks $CODEX_HOME and drains stdin with read -r")
	script := "[ \"$CODEX_HOME\" = \"" + dir + "/codex-home\" ] || exit 1\n" +
		"echo '{\"id\":1,\"result\":{}}'\n" +
		"echo '{\"id\":2,\"result\":" + result + "}'\n" +
		"while read -r l; do :; done\n"
	stubbin.MakeScript(t, dir, "codex", script)
	code, body := DefaultBudget()()
	var got struct{ Decision, Reason string }
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	if code != 0 || got.Decision != "codex" {
		t.Errorf("code %d, decision %q (%s); want 0, codex", code, got.Decision, got.Reason)
	}
}
