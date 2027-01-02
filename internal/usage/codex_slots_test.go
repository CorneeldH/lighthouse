package usage

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Class: pure-logic. At risk: which window of the answer counts as the session and which as the week.

func TestParseAppServerWindowsByDuration(t *testing.T) {
	win := func(pct int, mins string) string {
		if mins != "" {
			mins = `,"windowDurationMins":` + mins
		}
		return fmt.Sprintf(`{"usedPercent":%d,"resetsAt":1790600000%s}`, pct, mins)
	}
	cases := []struct {
		name               string
		primary, secondary string
		wantSession        string // "" is an absent session
		wantWeek           string
		wantErr            string
	}{
		{"only a week", win(7, "10080"), "null", "", "7", ""},
		{"only a week, in secondary", "null", win(7, "10080"), "", "7", ""},
		{"week at zero", win(0, "10080"), "null", "", "0", ""},
		{"session and week", win(1, "300"), win(2, "10080"), "1", "2", ""},
		{"swapped", win(2, "10080"), win(1, "300"), "1", "2", ""},
		{"no durations: position", win(1, ""), win(2, ""), "1", "2", ""},
		{"null durations: position", win(1, "null"), win(2, "null"), "1", "2", ""},
		{"only a session", win(1, "300"), "null", "", "", "window secondary missing"},
		{"one window without duration", win(1, ""), "null", "", "", "window secondary missing"},
		{"secondary alone without duration", "null", win(2, ""), "", "", "window primary missing"},
		{"none", "null", "null", "", "", "window primary missing"},
		{"two weeks", win(1, "10080"), win(2, "10080"), "", "", "both the week"},
		{"monthly window", win(1, "43200"), "null", "", "", "unknown duration of 43200 minutes"},
		{"zero duration", win(1, "0"), win(2, "10080"), "", "", "unknown duration of 0 minutes"},
		{"present but unreadable session", `{"windowDurationMins":300}`, win(2, "10080"), "", "", "window primary unreadable"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _, err := parseAppServer([]byte(`{"rateLimits":{"primary":`+c.primary+`,"secondary":`+c.secondary+`}}`), codexFixedNow)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			session := ""
			if got.Session != nil {
				session = fmt.Sprint(got.Session.Pct)
			}
			if week := fmt.Sprint(got.Week.Pct); session != c.wantSession || week != c.wantWeek {
				t.Errorf("session/week = %q/%q, want %q/%q", session, week, c.wantSession, c.wantWeek)
			}
		})
	}
}

func TestCodexStateAbsentSessionIsNull(t *testing.T) {
	data, err := json.Marshal(CodexState{Week: CodexWindow{Pct: 7, ResetAt: resetW}})
	if err != nil || !strings.Contains(string(data), `"session":null`) {
		t.Errorf("json = %s (%v), want session null", data, err)
	}
}

// A newer line with only a week wins over an older line with both windows.
func TestReadRolloutNewerWeekOnlyLineWins(t *testing.T) {
	home := t.TempDir()
	writeRollout(t, home, "rollout-x.jsonl",
		`{"timestamp":"2026-09-28T21:25:00Z","payload":{"rate_limits":{"primary":{"used_percent":98,"window_minutes":300,"resets_at":1790637809},"secondary":{"used_percent":64,"window_minutes":10080,"resets_at":1791047879}}}}`+"\n"+
			`{"timestamp":"2026-09-28T21:30:00Z","payload":{"rate_limits":{"primary":{"used_percent":3,"window_minutes":10080,"resets_at":1791047879},"secondary":null}}}`+"\n")
	got, err := readRollout([]string{home}, codexFixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if got.Session != nil || got.Week.Pct != 3 {
		t.Errorf("got session %+v, week %+v, want no session and week 3", got.Session, got.Week)
	}
}

func weekOnly(week int, lowerBound bool, resetWeek string) *CodexState {
	r := budgetReading(0, week, lowerBound, resetS, resetW)
	r.Session = nil
	r.Week.ResetAt = resetWeek
	return r
}

func TestBudgetWithoutSessionWindow(t *testing.T) {
	cases := []struct {
		name           string
		r              *CodexState
		limit5h        int
		decision       string
		reason, window string
	}{
		{"below", weekOnly(0, false, resetW), 90, "codex", "ok: week 0%", ""},
		{"week full", weekOnly(95, false, resetW), 90, "fallback", "week 95% ≥ 95%", "codex-week"},
		{"log below", weekOnly(10, true, resetW), 90, "not_measurable", "not measurable: log reading below the thresholds is no proof", ""},
		{"log expired", weekOnly(99, true, "2020-01-01T00:00:00Z"), 90, "not_measurable", "not measurable: log reading expired", ""},
		{"session limit 0 keeps Codex off", weekOnly(0, false, resetW), 0, "fallback", "5h limit 0, no 5h window: week 0% ≥ 0%", "codex-5h"},
		{"session limit 0, reset available", withCredits(weekOnly(0, false, resetW), `{"available":1,"expires":[]}`), 0, "fallback", "5h limit 0, no 5h window: week 0% ≥ 0%; reset available (1)", "codex-5h"},
		{"session limit 0, week reset passed", weekOnly(0, false, "2020-01-01T00:00:00Z"), 0, "not_measurable", "not measurable: window still rolling (reset 2020-01-01T00:00:00Z has passed)", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := DecideBudget(c.r, c.limit5h, 95, budgetNow)
			window := ""
			if got.Window != nil {
				window = *got.Window
			}
			if got.Decision != c.decision || got.Reason != c.reason || window != c.window {
				t.Errorf("got %s %q window %q, want %s %q window %q", got.Decision, got.Reason, window, c.decision, c.reason, c.window)
			}
			if got.SessionPct != nil || got.WeekPct == nil {
				t.Errorf("session_pct = %v, week_pct = %v, want null and a number", got.SessionPct, got.WeekPct)
			}
		})
	}
}

func TestReportCodexAbsentSession(t *testing.T) {
	r := &Reporter{Now: func() time.Time { return reportNow }, ReadCodex: func(context.Context) (CodexState, error) {
		return CodexState{Source: "app-server", GeneratedAt: reportNow.Format(timeLayout), Week: CodexWindow{Pct: 7, ResetAt: resetW}}, nil
	}}
	got := r.Report(context.Background()).Codex
	if got.Session.State != "absent" || got.Session.Pct != nil || got.Session.AgeS != nil || got.Session.ResetAt != "" || got.Session.Reason == "" {
		t.Errorf("session = %+v, want absent without numbers and with a reason", got.Session)
	}
	if got.Week.State != StateOK || got.Week.Pct == nil || *got.Week.Pct != 7 {
		t.Errorf("week = %+v, want ok 7%%", got.Week)
	}
}
