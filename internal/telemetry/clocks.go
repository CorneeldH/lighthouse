package telemetry

// This file computes the clocks of one trajectory. The clocks are separate
// measurements and are never added together: there is no total.
// Clocks is pure; it reads nothing from the database.

import "time"

// ClockName names one clock. The values match the clock column of the
// trajectory_clocks table.
type ClockName string

const (
	ClockDevShape          ClockName = "dev_shape"
	ClockDevInterventions  ClockName = "dev_interventions"
	ClockDevVerification   ClockName = "dev_verification"
	ClockAgentActive       ClockName = "agent_active"
	ClockAgentCost         ClockName = "agent_cost"
	ClockLeadFromCreated   ClockName = "lead_from_created"
	ClockLeadFromNeedsMind ClockName = "lead_from_needs_mind"
	ClockLeadFromTodo      ClockName = "lead_from_todo"
)

// ClockState says what a clock's value is.
type ClockState string

const (
	ClockMeasured      ClockState = "measured"
	ClockRunning       ClockState = "running"
	ClockNotMeasurable ClockState = "not_measurable"
	ClockNotApplicable ClockState = "not_applicable"
)

// Clock is one measurement. Value is in seconds, except dev_interventions
// (a count) and agent_cost (dollars). Reason is set for not_measurable and
// not_applicable.
type Clock struct {
	Name   ClockName
	State  ClockState
	Value  float64
	Reason string
}

// ClockInput is everything of one trajectory the clocks are computed from. A
// zero time is unknown. Timeline holds runs and sessions, RunTimeline the
// same calculation over the runs only, Sessions only the sessions linked to
// this issue. FirstRunAt is the start of the first run (zero: no run).
// ClosedAt zero means the issue is open; a reopened issue carries its last close.
type ClockInput struct {
	Timeline         TrajectoryTimeline
	RunTimeline      TrajectoryTimeline
	Sessions         []TimelineSession
	FirstRunAt       time.Time
	CreatedAt        time.Time
	NeedsMindAt      time.Time
	TodoPickupAt     time.Time
	ClosedAt         time.Time
	LabelEventsKnown bool
	Cost             *float64
}

// Clocks returns exactly eight clocks, always in the same order.
func Clocks(in ClockInput, now time.Time) []Clock {
	return []Clock{
		devShape(in, now),
		devInterventions(in),
		{Name: ClockDevVerification, State: ClockNotMeasurable, Reason: "no_source"},
		agentActive(in),
		agentCost(in),
		leadClock(ClockLeadFromCreated, in.CreatedAt, "no_created_time", in, now),
		leadFromNeedsMind(in, now),
		leadClock(ClockLeadFromTodo, in.TodoPickupAt, "no_todo_pickup_time", in, now),
	}
}

func notMeasurable(name ClockName, reason string) Clock {
	return Clock{Name: name, State: ClockNotMeasurable, Reason: reason}
}

// devShape is the open-session time before the first run: an upper bound of
// real work, since an open session does not prove anyone works.
func devShape(in ClockInput, now time.Time) Clock {
	if in.FirstRunAt.IsZero() {
		return notMeasurable(ClockDevShape, "no_run")
	}
	if len(in.Sessions) == 0 {
		return notMeasurable(ClockDevShape, "no_linked_session")
	}
	var total time.Duration
	for _, s := range in.Sessions {
		end := now
		if s.EndedAt != nil {
			end = *s.EndedAt
		}
		if end.After(in.FirstRunAt) {
			end = in.FirstRunAt
		}
		if end.After(s.StartedAt) {
			total += end.Sub(s.StartedAt)
		}
	}
	return Clock{Name: ClockDevShape, State: ClockMeasured, Value: total.Seconds()}
}

func devInterventions(in ClockInput) Clock {
	if in.FirstRunAt.IsZero() && len(in.Sessions) == 0 {
		return notMeasurable(ClockDevInterventions, "no_run")
	}
	n := len(in.Timeline.Questions) + len(in.Timeline.Takeovers)
	return Clock{Name: ClockDevInterventions, State: ClockMeasured, Value: float64(n)}
}

// agentActive counts run time only: an interactive session is active in the
// full timeline too, but it is not agent time.
func agentActive(in ClockInput) Clock {
	if in.FirstRunAt.IsZero() {
		return notMeasurable(ClockAgentActive, "no_run")
	}
	total := in.RunTimeline.ByCause[CauseActive]
	state := ClockMeasured
	if total.Running {
		state = ClockRunning
	}
	return Clock{Name: ClockAgentActive, State: state, Value: total.Duration.Seconds()}
}

func agentCost(in ClockInput) Clock {
	if in.Cost == nil {
		return notMeasurable(ClockAgentCost, "no_usage")
	}
	return Clock{Name: ClockAgentCost, State: ClockMeasured, Value: *in.Cost}
}

func leadFromNeedsMind(in ClockInput, now time.Time) Clock {
	if !in.LabelEventsKnown {
		return notMeasurable(ClockLeadFromNeedsMind, "no_label_events")
	}
	if in.NeedsMindAt.IsZero() {
		return Clock{Name: ClockLeadFromNeedsMind, State: ClockNotApplicable, Reason: "never_needs_mind"}
	}
	return leadClock(ClockLeadFromNeedsMind, in.NeedsMindAt, "no_needs_mind_time", in, now)
}

// leadClock is the time from start to the close, or to now while the issue is open.
func leadClock(name ClockName, start time.Time, missing string, in ClockInput, now time.Time) Clock {
	if start.IsZero() {
		return notMeasurable(name, missing)
	}
	state, end := ClockMeasured, in.ClosedAt
	if end.IsZero() {
		state, end = ClockRunning, now
	}
	d := end.Sub(start)
	if d < 0 {
		d = 0
	}
	return Clock{Name: name, State: state, Value: d.Seconds()}
}
