package usage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
)

// BudgetThresholds are the review thresholds in percent, as `budget` printed them.
type BudgetThresholds struct {
	Session int `json:"session"`
	Week    int `json:"week"`
}

// BudgetOutcome is the decision of `codex-usage budget`. The field order is the key order of
// the JSON, and nil is null. Window and ResetAt are only filled for "fallback".
type BudgetOutcome struct {
	Decision   string            `json:"decision"` // "codex", "fallback" or "not_measurable"
	Reason     string            `json:"reason"`
	Window     *string           `json:"window"`
	ResetAt    *string           `json:"reset_at"`
	SessionPct *int              `json:"session_pct"`
	WeekPct    *int              `json:"week_pct"`
	Source     *string           `json:"source"`
	LowerBound *bool             `json:"lower_bound"`
	Thresholds *BudgetThresholds `json:"thresholds"`
	// ResetCredits is last so the key order of the other fields stays; nil (null) when the
	// credits are unknown (no reading, rollout-log, unreadable).
	ResetCredits *ResetCredits `json:"reset_credits"`
}

// DecideBudget decides before a review round whether Codex still fits. First hit wins.
//
// The week goes before the 5-hour window. A rollout-log reading is a lower bound: above a
// threshold it counts, below it proves nothing, and an expired reset makes it unusable. A
// reset_at in the past in the window that hits its threshold is an outdated reading: not
// measurable, no fallback. A nil reading is not measurable. Without a session window the week
// decides alone, except that a 5-hour limit of 0 still keeps Codex off.
func DecideBudget(r *CodexState, review5h, reviewWeek int, now time.Time) BudgetOutcome {
	thresholds := &BudgetThresholds{Session: review5h, Week: reviewWeek}
	if r == nil {
		return BudgetOutcome{Decision: "not_measurable", Reason: "not measurable", Thresholds: thresholds}
	}
	credits := r.Credits()
	outcome := func(decision, reason string) BudgetOutcome {
		week, source, lowerBound := r.Week.Pct, r.Source, r.LowerBound
		return BudgetOutcome{
			Decision: decision, Reason: reason,
			SessionPct: r.sessionPct(), WeekPct: &week, Source: &source, LowerBound: &lowerBound,
			Thresholds: thresholds, ResetCredits: credits,
		}
	}
	windows := r.judged(review5h, reviewWeek)
	if r.LowerBound && slices.ContainsFunc(windows, func(w judgedWindow) bool { return passed(w.window.ResetAt, now) }) {
		return outcome("not_measurable", "not measurable: log reading expired")
	}
	for _, w := range windows {
		if w.window.Pct < w.threshold {
			continue
		}
		if passed(w.window.ResetAt, now) {
			return outcome("not_measurable",
				fmt.Sprintf("not measurable: window still rolling (reset %s has passed)", w.window.ResetAt))
		}
		reason := fmt.Sprintf("%s %d%% ≥ %d%%", w.label, w.window.Pct, w.threshold) + credits.note()
		out := outcome("fallback", reason)
		out.Window, out.ResetAt = &w.name, &w.window.ResetAt
		return out
	}
	if r.LowerBound {
		return outcome("not_measurable", "not measurable: log reading below the thresholds is no proof")
	}
	return outcome("codex", r.fits())
}

// judgedWindow is a window of a reading with the threshold it is held against.
type judgedWindow struct {
	window    CodexWindow
	name      string
	label     string
	threshold int
}

// judged is the windows the reading has, in the order they decide. A 5-hour limit of 0 means no
// Codex at all, so without a session window the week is held against it.
func (s *CodexState) judged(review5h, reviewWeek int) []judgedWindow {
	windows := []judgedWindow{{s.Week, "codex-week", "week", reviewWeek}}
	switch {
	case s.Session != nil:
		windows = append(windows, judgedWindow{*s.Session, "codex-5h", "5h", review5h})
	case review5h == 0:
		windows = append(windows, judgedWindow{s.Week, "codex-5h", "5h limit 0, no 5h window: week", review5h})
	}
	return windows
}

// fits is the reason of a reading below every threshold.
func (s *CodexState) fits() string {
	if s.Session == nil {
		return fmt.Sprintf("ok: week %d%%", s.Week.Pct)
	}
	return fmt.Sprintf("ok: 5h %d%%, week %d%%", s.Session.Pct, s.Week.Pct)
}

// sessionPct is the percentage of the session window, nil without one.
func (s *CodexState) sessionPct() *int {
	if s.Session == nil {
		return nil
	}
	pct := s.Session.Pct
	return &pct
}

// passed reports whether the reset time has come. An unreadable time counts as passed: the
// reading is then not usable.
func passed(resetAt string, now time.Time) bool {
	t, err := time.Parse(timeLayout, resetAt)
	return err != nil || !t.After(now)
}

// BudgetConfig holds the [codex_usage] keys that `codex-usage` uses.
type BudgetConfig struct {
	Timeout       time.Duration // app_server_timeout_seconds, per home
	ReviewSession int           // review_pct_session
	ReviewWeek    int           // review_pct_week
	// SessionSource and WeekSource say where the limit came from: "host" or "repo".
	SessionSource, WeekSource string
}

// HostLimitError is a host limit source that is present but unreadable or invalid. The
// BudgetConfig returned with it holds the repo values.
type HostLimitError struct{ Err error }

func (e *HostLimitError) Error() string { return "host limit: " + e.Err.Error() }
func (e *HostLimitError) Unwrap() error { return e.Err }

// LoadBudgetConfig reads [codex_usage] from lighthouse.toml, with the defaults of the config
// reader. The error says what is wrong with the file or a key.
func LoadBudgetConfig() (BudgetConfig, error) {
	path, err := config.Path()
	if err != nil {
		return BudgetConfig{}, err
	}
	c, err := config.Load(path)
	if err != nil {
		return BudgetConfig{}, err
	}
	var n [3]int
	keys := [3]string{"codex_usage.app_server_timeout_seconds", "codex_usage.review_pct_session", "codex_usage.review_pct_week"}
	for i, key := range keys {
		v, err := config.Lookup(c, key)
		if err != nil {
			return BudgetConfig{}, err
		}
		got, ok := v.(int64)
		if !ok {
			return BudgetConfig{}, fmt.Errorf("%s: not an integer", key)
		}
		n[i] = int(got)
	}
	cfg := BudgetConfig{
		Timeout: time.Duration(n[0]) * time.Second, ReviewSession: n[1], ReviewWeek: n[2],
		SessionSource: "repo", WeekSource: "repo",
	}
	return cfg.withHostLimits()
}

// withHostLimits lowers the limits to the host's where those are strictly lower. A host source
// that is present but invalid gives the config unchanged and a *HostLimitError.
func (c BudgetConfig) withHostLimits() (BudgetConfig, error) {
	host, present, err := ResolveHostLimits(hostconfig.Path(), os.Getenv("LIGHTHOUSE_STATE_DIR"))
	if err != nil {
		return c, &HostLimitError{Err: err}
	}
	if !present {
		return c, nil
	}
	if host.Session != nil && *host.Session < c.ReviewSession {
		c.ReviewSession, c.SessionSource = *host.Session, "host"
	}
	if host.Week != nil && *host.Week < c.ReviewWeek {
		c.ReviewWeek, c.WeekSource = *host.Week, "host"
	}
	return c, nil
}

// ReadBudget reads the config and the reading, and decides. read gets the time per home. The
// exit code is 6 for "fallback", else 0; stderr is a line for the caller to print ("" for none).
// A broken config gives not_measurable, a stderr line and no read.
func ReadBudget(ctx context.Context, read func(context.Context, time.Duration) (CodexState, error)) (outcome BudgetOutcome, code int, stderr string) {
	cfg, err := LoadBudgetConfig()
	var hostErr *HostLimitError
	if errors.As(err, &hostErr) {
		return hostFallback(cfg, hostErr), 6, fmt.Sprintf("codex-usage: %v\n", hostErr)
	}
	if err != nil {
		// The 0/6 contract stays, but a broken config must not be only in the JSON.
		return BudgetOutcome{Decision: "not_measurable", Reason: fmt.Sprintf("not measurable: config: %v", err)},
			0, fmt.Sprintf("codex-usage: config: %v\n", err)
	}
	now := time.Now()
	var reading *CodexState
	reason := ""
	if state, err := read(ctx, cfg.Timeout); err != nil {
		reason = "not measurable: " + err.Error()
	} else {
		reading = &state
	}
	outcome = DecideBudget(reading, cfg.ReviewSession, cfg.ReviewWeek, now)
	if reason != "" {
		outcome.Reason = reason
	}
	if outcome.Decision == "fallback" {
		code = 6
		outcome.Reason += " (limit from " + limitSource(cfg, outcome.Window) + ")"
	}
	return outcome, code, ""
}

// hostFallback is the outcome for a host limit that cannot be read: the repo limits stand
// in the thresholds, and the reading is not taken.
func hostFallback(cfg BudgetConfig, err *HostLimitError) BudgetOutcome {
	return BudgetOutcome{
		Decision:   "fallback",
		Reason:     "host limit unreadable: " + err.Err.Error(),
		Thresholds: &BudgetThresholds{Session: cfg.ReviewSession, Week: cfg.ReviewWeek},
	}
}

// limitSource names where the limit of the window that decided came from.
func limitSource(cfg BudgetConfig, window *string) string {
	if window != nil && *window == "codex-week" {
		return cfg.WeekSource
	}
	return cfg.SessionSource
}
