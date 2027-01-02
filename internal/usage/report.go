package usage

import (
	"context"
	"sync"
	"time"
)

// StaleAfter is the age beyond which a measurement counts as stale.
const StaleAfter = 900 * time.Second

const (
	codexReuseOK   = 300 * time.Second // how long a successful Codex reading is reused
	codexReuseFail = 60 * time.Second  // how long a failed one is reused
)

// States of a window in GET /api/usage.
const (
	StateOK            = "ok"
	StateStale         = "stale"
	StateNotMeasurable = "not_measurable"
	StateAbsent        = "absent" // the plan has no such window
)

// WindowReport is one window of one source.
type WindowReport struct {
	State      string `json:"state" enum:"ok,stale,not_measurable,absent"`
	Pct        *int   `json:"pct"`      // null when not_measurable or absent
	ResetAt    string `json:"reset_at"` // "" without a reset
	AgeS       *int   `json:"age_s"`    // null when not_measurable or absent
	LowerBound bool   `json:"lower_bound"`
	Reason     string `json:"reason,omitempty"`
}

// SourceReport holds the two windows of one source.
type SourceReport struct {
	Session WindowReport `json:"session"`
	Week    WindowReport `json:"week"`
}

// CodexReport is the Codex source: the two windows plus the reset credits.
type CodexReport struct {
	Session WindowReport `json:"session"`
	Week    WindowReport `json:"week"`
	// ResetCredits is null when unknown (rollout-log, unreadable, not measurable).
	ResetCredits *ResetCredits `json:"reset_credits"`
}

// Report is the body of GET /api/usage.
type Report struct {
	Claude SourceReport `json:"claude"`
	Codex  CodexReport  `json:"codex"`
}

// DefaultReporter builds the Reporter for the real machine: the Claude cache and failure
// files from DefaultPaths (empty when DefaultPaths fails), the real Codex reader and the
// real clock. The server and the CLI both call it, so they report the same thing.
func DefaultReporter() *Reporter {
	r := &Reporter{ReadCodex: ReadCodex, Now: time.Now}
	if paths, err := DefaultPaths(); err == nil {
		r.Cache = paths.Cache()
		r.Failure = paths.Failure()
	}
	return r
}

// Reporter combines the Claude cache and the Codex measurement. It writes nothing.
type Reporter struct {
	Cache     string         // Claude cache path; "" counts as no cache
	Failure   string         // failure file path; "" counts as no failure
	Loc       *time.Location // zone of the clock times in a reason; nil is time.Local
	ReadCodex func(context.Context) (CodexState, error)
	Now       func() time.Time

	mu      sync.Mutex // held during a Codex measurement: one app-server at a time
	have    bool
	codex   CodexState
	codexEr error
	codexAt time.Time // end of the measurement
}

// Report builds the report at Now().
func (r *Reporter) Report(ctx context.Context) Report {
	return Report{Claude: r.claude(), Codex: r.codexReport(ctx)}
}

func (r *Reporter) claude() SourceReport {
	s, at, ok := ReadState(r.Cache)
	if r.Cache == "" || !ok {
		reason := "no Claude usage cache"
		if d, has := r.failureReason(); has {
			reason += " (" + d + ")"
		}
		return notMeasurable(reason)
	}
	age := ageSince(r.Now(), at)
	rep := SourceReport{
		Session: windowReport(s.Session.Pct, s.Session.ResetAt, age, false),
		Week:    windowReport(s.Week.Pct, s.Week.ResetAt, age, false),
	}
	if rep.Session.State == StateStale {
		if d, has := r.failureReason(); has {
			rep.Session.Reason, rep.Week.Reason = d, d
		}
	}
	return rep
}

// failureReason describes the recorded failure, if there is one.
func (r *Reporter) failureReason() (string, bool) {
	if r.Failure == "" {
		return "", false
	}
	f, ok := ReadFailure(r.Failure)
	if !ok {
		return "", false
	}
	loc := r.Loc
	if loc == nil {
		loc = time.Local
	}
	return f.Describe(r.Now(), loc), true
}

func (r *Reporter) codexReport(ctx context.Context) CodexReport {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.have || r.Now().Sub(r.codexAt) > r.reuse() {
		// The measurement outlives a cancelled request, so the remembered
		// reading is never a half-measured one.
		r.codex, r.codexEr = r.ReadCodex(context.WithoutCancel(ctx))
		r.codexAt = r.Now()
		r.have = true
	}
	if r.codexEr != nil {
		return codexOf(notMeasurable(r.codexEr.Error()), nil)
	}
	at, err := time.Parse(timeLayout, r.codex.GeneratedAt)
	if err != nil {
		return codexOf(notMeasurable("unreadable Codex timestamp: "+err.Error()), nil)
	}
	measured := at.Add(-time.Duration(r.codex.AgeS) * time.Second)
	age := ageSince(r.Now(), measured)
	session := WindowReport{State: StateAbsent, Reason: "this Codex plan has no session window"}
	if s := r.codex.Session; s != nil {
		session = windowReport(s.Pct, s.ResetAt, age, r.codex.LowerBound)
	}
	return codexOf(SourceReport{
		Session: session,
		Week:    windowReport(r.codex.Week.Pct, r.codex.Week.ResetAt, age, r.codex.LowerBound),
	}, r.codex.Credits())
}

// codexOf adds the reset credits to the shared windows.
func codexOf(w SourceReport, c *ResetCredits) CodexReport {
	return CodexReport{Session: w.Session, Week: w.Week, ResetCredits: c}
}

// reuse is how long the remembered Codex outcome stays valid.
func (r *Reporter) reuse() time.Duration {
	if r.codexEr != nil {
		return codexReuseFail
	}
	return codexReuseOK
}

// ageSince is the age in whole seconds; a measurement from the future (clock
// skew) is 0 seconds old.
func ageSince(now, measured time.Time) int {
	d := now.Sub(measured)
	if d < 0 {
		return 0
	}
	return int(d / time.Second)
}

func windowReport(pct int, resetAt string, age int, lowerBound bool) WindowReport {
	state := StateOK
	if time.Duration(age)*time.Second > StaleAfter {
		state = StateStale
	}
	return WindowReport{State: state, Pct: &pct, ResetAt: resetAt, AgeS: &age, LowerBound: lowerBound}
}

func notMeasurable(reason string) SourceReport {
	w := WindowReport{State: StateNotMeasurable, Reason: reason}
	return SourceReport{Session: w, Week: w}
}
