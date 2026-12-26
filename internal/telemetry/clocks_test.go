package telemetry

import (
	"testing"
	"time"
)

func clockByName(t *testing.T, cs []Clock, n ClockName) Clock {
	t.Helper()
	for _, c := range cs {
		if c.Name == n {
			return c
		}
	}
	t.Fatalf("clock %s missing", n)
	return Clock{}
}

func TestClocks(t *testing.T) {
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	at := func(h int) time.Time { return base.Add(time.Duration(h) * time.Hour) }
	endAt := func(h int) *time.Time { v := at(h); return &v }
	cost := 1.5
	runTL := TrajectoryTimeline{ByCause: map[Cause]CauseTotal{CauseActive: {Duration: 2 * time.Hour}}}
	fullTL := TrajectoryTimeline{
		Takeovers: []Moment{{At: at(3)}},
		Questions: []Moment{{At: at(2)}, {At: at(4)}},
		ByCause:   map[Cause]CauseTotal{CauseActive: {Duration: 5 * time.Hour}},
	}
	now := at(100)

	type want struct {
		state  ClockState
		value  float64
		reason string
	}
	cases := []struct {
		name string
		in   ClockInput
		now  time.Time
		want map[ClockName]want
	}{
		{
			name: "empty trajectory",
			in:   ClockInput{},
			want: map[ClockName]want{
				ClockDevShape:          {ClockNotMeasurable, 0, "no_run"},
				ClockDevInterventions:  {ClockNotMeasurable, 0, "no_run"},
				ClockDevVerification:   {ClockNotMeasurable, 0, "no_source"},
				ClockAgentActive:       {ClockNotMeasurable, 0, "no_run"},
				ClockAgentCost:         {ClockNotMeasurable, 0, "no_usage"},
				ClockLeadFromCreated:   {ClockRunning, 0, ""},
				ClockLeadFromNeedsMind: {ClockNotMeasurable, 0, "no_label_events"},
				ClockLeadFromTodo:      {ClockNotMeasurable, 0, "no_todo_pickup_time"},
			},
		},
		{
			name: "closed with run and session",
			in: ClockInput{
				Timeline: fullTL, RunTimeline: runTL,
				Sessions:   []TimelineSession{{StartedAt: at(-2), EndedAt: endAt(-1)}},
				FirstRunAt: at(0), CreatedAt: at(-10), NeedsMindAt: at(-5), TodoPickupAt: at(-1),
				ClosedAt: at(10), LabelEventsKnown: true, Cost: &cost,
			},
			want: map[ClockName]want{
				ClockDevShape:          {ClockMeasured, 3600, ""},
				ClockDevInterventions:  {ClockMeasured, 3, ""},
				ClockDevVerification:   {ClockNotMeasurable, 0, "no_source"},
				ClockAgentActive:       {ClockMeasured, 7200, ""},
				ClockAgentCost:         {ClockMeasured, 1.5, ""},
				ClockLeadFromCreated:   {ClockMeasured, 20 * 3600, ""},
				ClockLeadFromNeedsMind: {ClockMeasured, 15 * 3600, ""},
				ClockLeadFromTodo:      {ClockMeasured, 11 * 3600, ""},
			},
		},
		{
			name: "open issue runs to now",
			in: ClockInput{
				RunTimeline: TrajectoryTimeline{ByCause: map[Cause]CauseTotal{CauseActive: {Duration: time.Hour, Running: true}}},
				Timeline:    fullTL, FirstRunAt: at(0), CreatedAt: at(0), TodoPickupAt: at(50), LabelEventsKnown: true,
			},
			want: map[ClockName]want{
				ClockAgentActive:       {ClockRunning, 3600, ""},
				ClockLeadFromCreated:   {ClockRunning, 100 * 3600, ""},
				ClockLeadFromNeedsMind: {ClockNotApplicable, 0, "never_needs_mind"},
				ClockLeadFromTodo:      {ClockRunning, 50 * 3600, ""},
			},
		},
		{
			name: "reopened issue uses last close",
			in:   ClockInput{CreatedAt: at(0), ClosedAt: at(48)},
			want: map[ClockName]want{ClockLeadFromCreated: {ClockMeasured, 48 * 3600, ""}},
		},
		{
			name: "needs-mind never set",
			in:   ClockInput{CreatedAt: at(0), ClosedAt: at(5), LabelEventsKnown: true},
			want: map[ClockName]want{ClockLeadFromNeedsMind: {ClockNotApplicable, 0, "never_needs_mind"}},
		},
		{
			name: "label events unknown",
			in:   ClockInput{CreatedAt: at(0), ClosedAt: at(5), NeedsMindAt: at(1)},
			want: map[ClockName]want{ClockLeadFromNeedsMind: {ClockNotMeasurable, 0, "no_label_events"}},
		},
		{
			name: "sessions without run",
			in: ClockInput{
				Sessions: []TimelineSession{{StartedAt: at(0), EndedAt: endAt(1)}},
				Timeline: TrajectoryTimeline{ByCause: map[Cause]CauseTotal{CauseActive: {Duration: time.Hour}}},
			},
			want: map[ClockName]want{
				ClockAgentActive:      {ClockNotMeasurable, 0, "no_run"},
				ClockDevShape:         {ClockNotMeasurable, 0, "no_run"},
				ClockDevInterventions: {ClockMeasured, 0, ""},
			},
		},
		{
			name: "run without linked session",
			in:   ClockInput{FirstRunAt: at(0), RunTimeline: runTL, Timeline: runTL},
			want: map[ClockName]want{
				ClockDevShape: {ClockNotMeasurable, 0, "no_linked_session"},
			},
		},
		{
			name: "session across first run is truncated, later one dropped, open one runs to first run",
			in: ClockInput{
				FirstRunAt: at(2),
				Sessions: []TimelineSession{
					{StartedAt: at(0), EndedAt: endAt(5)},
					{StartedAt: at(3), EndedAt: endAt(4)},
					{StartedAt: at(1), EndedAt: nil},
				},
			},
			want: map[ClockName]want{ClockDevShape: {ClockMeasured, 3 * 3600, ""}},
		},
		{
			name: "open session before run",
			in: ClockInput{
				FirstRunAt: at(100),
				Sessions:   []TimelineSession{{StartedAt: at(99)}},
			},
			want: map[ClockName]want{ClockDevShape: {ClockMeasured, 3600, ""}},
		},
		{
			name: "created unknown",
			in:   ClockInput{ClosedAt: at(1)},
			want: map[ClockName]want{ClockLeadFromCreated: {ClockNotMeasurable, 0, "no_created_time"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Clocks(tc.in, now)
			if len(got) != 8 {
				t.Fatalf("want 8 clocks, got %d", len(got))
			}
			for name, w := range tc.want {
				c := clockByName(t, got, name)
				if name == ClockLeadFromCreated && tc.name == "empty trajectory" {
					if c.State != ClockNotMeasurable || c.Reason != "no_created_time" {
						t.Errorf("%s: got %+v", name, c)
					}
					continue
				}
				if c.State != w.state || c.Value != w.value || c.Reason != w.reason {
					t.Errorf("%s: got %+v, want %+v", name, c, w)
				}
			}
			if tc.name == "empty trajectory" {
				for _, c := range got {
					if c.State != ClockNotMeasurable || c.Reason == "" {
						t.Errorf("empty: %s = %+v", c.Name, c)
					}
				}
			}
		})
	}
}

func TestClocksNeverSum(t *testing.T) {
	want := []ClockName{ClockDevShape, ClockDevInterventions, ClockDevVerification, ClockAgentActive,
		ClockAgentCost, ClockLeadFromCreated, ClockLeadFromNeedsMind, ClockLeadFromTodo}
	got := Clocks(ClockInput{}, time.Now())
	if len(got) != len(want) {
		t.Fatalf("want %d clocks, got %d", len(want), len(got))
	}
	for i, c := range got {
		if c.Name != want[i] {
			t.Errorf("position %d: %s, want %s", i, c.Name, want[i])
		}
		if c.Name == "total" || c.Name == "sum" {
			t.Errorf("summing clock %s", c.Name)
		}
	}
}
