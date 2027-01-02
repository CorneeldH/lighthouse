package coconut_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/store"
)

var now = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

func ago(days int) string { return now.AddDate(0, 0, -days).Format(time.RFC3339) }

func intp(n int) *int { return &n }

// level is an installed report whose install and count start lie days ago.
func level(days int, prevents map[string]string, comps ...levelreport.Component) levelreport.LevelReport {
	return levelreport.LevelReport{
		Installed: true, Since: ago(days), CountedSince: ago(days),
		Components: comps, Prevents: prevents,
	}
}

func part(t *testing.T, r coconut.Report, name string) coconut.Part {
	t.Helper()
	for _, p := range r.Parts {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no part %q in %+v", name, r.Parts)
	return coconut.Part{}
}

func value(t *testing.T, m coconut.Measure) int {
	t.Helper()
	if m.Value == nil {
		t.Fatalf("measure unmeasured (%q), want a value", m.Unmeasured)
	}
	if m.Unmeasured != "" {
		t.Fatalf("measure has value and unmeasured %q", m.Unmeasured)
	}
	return *m.Value
}

func unmeasured(t *testing.T, m coconut.Measure) string {
	t.Helper()
	if m.Value != nil {
		t.Fatalf("measure has value %d, want unmeasured", *m.Value)
	}
	if m.Unmeasured == "" {
		t.Fatal("measure has neither value nor reason")
	}
	return m.Unmeasured
}

func TestAssessLogGateCountsCaught(t *testing.T) {
	in := coconut.Inputs{Level: level(40, nil,
		levelreport.Component{Name: "test-weakening-check", Stand: levels.StandLog, Count: intp(3)})}
	p := part(t, coconut.Assess(in, time.Time{}, now), "test-weakening-check")
	if p.Kind != "gate" || p.Stand != "log" {
		t.Errorf("kind/stand = %q/%q, want gate/log", p.Kind, p.Stand)
	}
	if got := value(t, p.Caught); got != 3 {
		t.Errorf("caught = %d, want 3", got)
	}
	unmeasured(t, p.Ran)
	unmeasured(t, p.Cost)
	if p.Proposal != "" {
		t.Errorf("proposal = %q, want none for a gate that caught 3", p.Proposal)
	}
}

func TestAssessOnGateCaughtUnmeasured(t *testing.T) {
	in := coconut.Inputs{Level: level(40, nil,
		levelreport.Component{Name: "main-commit-gate", Stand: levels.StandOn})}
	p := part(t, coconut.Assess(in, time.Time{}, now), "main-commit-gate")
	want := "a block or notice of a hook on stand on does not reach the log: only stand log is counted (see blocked and notices)"
	if got := unmeasured(t, p.Caught); got != want {
		t.Errorf("caught reason = %q, want %q", got, want)
	}
	unmeasured(t, p.Ran)
	unmeasured(t, p.Cost)
	if p.Proposal != "" {
		t.Errorf("proposal = %q, want none for an unmeasured gate", p.Proposal)
	}
}

func TestAssessOffComponent(t *testing.T) {
	in := coconut.Inputs{
		Level: level(40, nil,
			levelreport.Component{Name: "md-link-check", Stand: levels.StandOff},
			levelreport.Component{Name: "skill:write-pr", Stand: levels.StandOff}),
		SkillLoads: map[string]int{},
	}
	r := coconut.Assess(in, time.Time{}, now)
	for _, name := range []string{"md-link-check", "skill:write-pr"} {
		p := part(t, r, name)
		for label, m := range map[string]coconut.Measure{"ran": p.Ran, "caught": p.Caught, "cost": p.Cost} {
			if got := unmeasured(t, m); got != "off" {
				t.Errorf("%s %s = %q, want off", name, label, got)
			}
		}
		if p.Proposal != "" {
			t.Errorf("%s proposal = %q, want none for stand off", name, p.Proposal)
		}
	}
}

func TestAssessCandidateOffNeedsMeasuredPeriod(t *testing.T) {
	prevents := map[string]string{"bash-write-check": "writes that bypass Edit"}
	comp := levelreport.Component{Name: "bash-write-check", Stand: levels.StandLog, Count: intp(0)}
	cases := []struct {
		name         string
		since        time.Time
		installed    int
		countedSince int
		wantDays     int
		wantProposal string
	}{
		{"40 days", time.Time{}, 40, 40, 40, "candidate_off; preventive: writes that bypass Edit"},
		{"exactly 28 days", time.Time{}, 28, 28, 28, "candidate_off; preventive: writes that bypass Edit"},
		{"10 days", time.Time{}, 10, 10, 10, ""},
		{"27 days", time.Time{}, 27, 27, 27, ""},
		{"since 60 days back, installed 10 days ago", now.AddDate(0, 0, -60), 10, 60, 10, ""},
		{"since 10 days back, installed 60 days ago", now.AddDate(0, 0, -10), 60, 10, 10, ""},
		{"counted since 15 days back, installed 60 days ago", time.Time{}, 60, 15, 15, ""},
		{"since 15 days back, counted since and install 60 days ago", now.AddDate(0, 0, -15), 60, 60, 15, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lr := level(tc.installed, prevents, comp)
			lr.CountedSince = ago(tc.countedSince)
			r := coconut.Assess(coconut.Inputs{Level: lr}, tc.since, now)
			if r.MeasuredDays != tc.wantDays {
				t.Errorf("measured days = %d, want %d", r.MeasuredDays, tc.wantDays)
			}
			if got := part(t, r, "bash-write-check").Proposal; got != tc.wantProposal {
				t.Errorf("proposal = %q, want %q", got, tc.wantProposal)
			}
		})
	}
}

func TestAssessProposalWithoutPrevents(t *testing.T) {
	in := coconut.Inputs{Level: level(40, nil,
		levelreport.Component{Name: "bash-write-check", Stand: levels.StandLog, Count: intp(0)})}
	got := part(t, coconut.Assess(in, time.Time{}, now), "bash-write-check").Proposal
	if want := "candidate_off; preventive: (no description)"; got != want {
		t.Errorf("proposal = %q, want %q", got, want)
	}
}

func TestAssessBaseNeverCandidate(t *testing.T) {
	in := coconut.Inputs{
		Level: level(60, nil,
			levelreport.Component{Name: "no-verify-check", Stand: levels.StandLog, Base: true, Count: intp(0)},
			levelreport.Component{Name: "skill:close-issue", Stand: levels.StandOn, Base: true}),
		SkillLoads: map[string]int{},
	}
	r := coconut.Assess(in, time.Time{}, now)
	for _, name := range []string{"no-verify-check", "skill:close-issue"} {
		if got := part(t, r, name).Proposal; got != "" {
			t.Errorf("%s proposal = %q, want none for a base component", name, got)
		}
	}
}

func TestAssessSkills(t *testing.T) {
	comp := levelreport.Component{Name: "skill:start-issue", Stand: levels.StandOn}
	cases := []struct {
		name         string
		loads        map[string]int
		reason       string
		days         int
		wantRan      *int
		wantReason   string
		wantProposal string
	}{
		{"loaded", map[string]int{"lighthouse-start-issue": 4}, "", 40, intp(4), "", ""},
		{"never loaded, 40 days", map[string]int{"lighthouse-other": 2}, "", 40, intp(0), "", "candidate_off; preventive: (no description)"},
		{"never loaded, 10 days", map[string]int{}, "", 10, intp(0), "", ""},
		{"transcripts unreadable", nil, "no transcript dir", 40, nil, "no transcript dir", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := coconut.Inputs{Level: level(tc.days, nil, comp), SkillLoads: tc.loads, SkillsUnmeasured: tc.reason}
			p := part(t, coconut.Assess(in, time.Time{}, now), "skill:start-issue")
			if p.Kind != "skill" {
				t.Errorf("kind = %q, want skill", p.Kind)
			}
			if tc.wantRan != nil {
				if got := value(t, p.Ran); got != *tc.wantRan {
					t.Errorf("ran = %d, want %d", got, *tc.wantRan)
				}
			} else if got := unmeasured(t, p.Ran); got != tc.wantReason {
				t.Errorf("ran reason = %q, want %q", got, tc.wantReason)
			}
			unmeasured(t, p.Caught)
			unmeasured(t, p.Cost)
			if p.Proposal != tc.wantProposal {
				t.Errorf("proposal = %q, want %q", p.Proposal, tc.wantProposal)
			}
		})
	}
}

func TestAssessFixedPartsAndOrder(t *testing.T) {
	in := coconut.Inputs{
		Level: level(40, nil,
			levelreport.Component{Name: "skill:write-pr", Stand: levels.StandOn},
			levelreport.Component{Name: "worktree-check", Stand: levels.StandOn},
			levelreport.Component{Name: "bash-write-check", Stand: levels.StandOn}),
		SkillLoads: map[string]int{"lighthouse-write-pr": 1},
	}
	r := coconut.Assess(in, time.Time{}, now)
	var got []string
	for _, p := range r.Parts {
		got = append(got, p.Kind+":"+p.Name)
	}
	want := []string{
		"gate:bash-write-check", "gate:worktree-check", "skill:skill:write-pr",
		"section:changelog-fragment", "section:evidence", "section:no-issue", "test:tests",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("parts = %v, want %v", got, want)
	}
	for _, name := range []string{evidenceName, "no-issue", "changelog-fragment", "tests"} {
		p := part(t, r, name)
		if got := unmeasured(t, p.Cost); !strings.Contains(got, "no tokens per part") {
			t.Errorf("%s cost = %q, want the no-tokens reason", name, got)
		}
		if p.Proposal != "" {
			t.Errorf("%s proposal = %q, want none", name, p.Proposal)
		}
	}
}

func TestAssessSectionMeasured(t *testing.T) {
	in := coconut.Inputs{
		Level: level(40, nil, levelreport.Component{Name: "worktree-check", Stand: levels.StandOn}),
		Sections: map[string]coconut.SectionSample{
			evidenceName: {Judged: 5, FormOnly: []coconut.Candidate{{PR: 7, Reason: "tautology"}}},
		},
	}
	p := part(t, coconut.Assess(in, time.Time{}, now), evidenceName)
	if got := value(t, p.Ran); got != 5 {
		t.Errorf("ran = %d, want 5", got)
	}
	if got := value(t, p.Caught); got != 1 {
		t.Errorf("caught = %d, want 1", got)
	}
	if len(p.Candidates) != 1 || p.Candidates[0].PR != 7 || p.Candidates[0].Reason != "tautology" {
		t.Errorf("candidates = %#v, want PR 7 tautology", p.Candidates)
	}
	if p.Proposal != "" {
		t.Errorf("proposal = %q, want none", p.Proposal)
	}
}

func TestAssessSectionUnmeasured(t *testing.T) {
	in := coconut.Inputs{Level: level(40, nil, levelreport.Component{Name: "worktree-check", Stand: levels.StandOn})}
	p := part(t, coconut.Assess(in, time.Time{}, now), "no-issue")
	for _, m := range []coconut.Measure{p.Ran, p.Caught} {
		if got := unmeasured(t, m); !strings.HasPrefix(got, "not sampled:") {
			t.Errorf("reason = %q, want prefix \"not sampled:\"", got)
		}
	}
}

func TestAssessTestsMeasured(t *testing.T) {
	in := coconut.Inputs{
		Level: level(40, nil, levelreport.Component{Name: "worktree-check", Stand: levels.StandOn}),
		Tests: coconut.TestHistory{Runs: 40, Red: 3},
	}
	p := part(t, coconut.Assess(in, time.Time{}, now), "tests")
	if got := value(t, p.Ran); got != 40 {
		t.Errorf("ran = %d, want 40", got)
	}
	if got := value(t, p.Caught); got != 3 {
		t.Errorf("caught = %d, want 3", got)
	}
}

func TestAssessTestsUnmeasured(t *testing.T) {
	in := coconut.Inputs{
		Level: level(40, nil, levelreport.Component{Name: "worktree-check", Stand: levels.StandOn}),
		Tests: coconut.TestHistory{Unmeasured: "no gate history"},
	}
	p := part(t, coconut.Assess(in, time.Time{}, now), "tests")
	for _, m := range []coconut.Measure{p.Ran, p.Caught} {
		got := unmeasured(t, m)
		if !strings.Contains(got, "no gate history") || !strings.Contains(got, "mutants wait for #1264") {
			t.Errorf("reason = %q, want the history reason and the mutants line", got)
		}
		if strings.Contains(got, "#620") {
			t.Errorf("reason = %q, #620 is merged", got)
		}
	}
}

func TestAssessNotInstalled(t *testing.T) {
	r := coconut.Assess(coconut.Inputs{Level: levelreport.LevelReport{}}, time.Time{}, now)
	if r.Unmeasured == "" {
		t.Error("unmeasured empty, want a reason for a repo without install")
	}
	if r.Parts == nil || len(r.Parts) != 0 {
		t.Errorf("parts = %#v, want empty but not nil", r.Parts)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"parts":[]`) {
		t.Errorf("json = %s, want \"parts\":[]", b)
	}
}

func TestReportJSONKeys(t *testing.T) {
	in := coconut.Inputs{Level: level(40, map[string]string{"x": "stops y"},
		levelreport.Component{Name: "x", Stand: levels.StandLog, Count: intp(2)})}
	b, err := json.Marshal(coconut.Assess(in, now.AddDate(0, 0, -30), now))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		`"since":"2026-11-26T12:00:00Z"`, `"counted_since":"2026-11-16T12:00:00Z"`, `"measured_days":30`,
		`{"kind":"gate","name":"x","stand":"log","ran":{"unmeasured":`, `"caught":{"value":2}`,
		`"prevents":"stops y","proposal":""}`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("json %s lacks %s", s, want)
		}
	}
}

// Class: pure logic. At risk: a zero-value history (no runs, no reason) reported as a measured
// zero, which would turn "nothing recorded" into "the tests never fail".
func TestAssessTestsNoRuns(t *testing.T) {
	in := coconut.Inputs{Level: level(40, nil, levelreport.Component{Name: "worktree-check", Stand: levels.StandOn})}
	p := part(t, coconut.Assess(in, time.Time{}, now), "tests")
	for _, m := range []coconut.Measure{p.Ran, p.Caught} {
		if got := unmeasured(t, m); !strings.Contains(got, "no test runs") {
			t.Errorf("reason = %q, want the no-runs reason", got)
		}
	}
}

// Class: pure logic. At risk: a producer that leaves Judged 0 with no reason reading as a measured zero.
func TestAssessSectionNothingJudgedIsUnmeasured(t *testing.T) {
	in := coconut.Inputs{
		Level:    level(40, nil, levelreport.Component{Name: "worktree-check", Stand: levels.StandOn}),
		Sections: map[string]coconut.SectionSample{evidenceName: {}},
	}
	p := part(t, coconut.Assess(in, time.Time{}, now), evidenceName)
	if p.Ran.Value != nil || p.Ran.Unmeasured == "" || p.Caught.Value != nil {
		t.Errorf("ran = %+v, caught = %+v, want both unmeasured with a reason", p.Ran, p.Caught)
	}
}

// Class: pure logic. At risk: a sample where some PRs were skipped looking fully measured.
func TestAssessSectionPartialSampleNote(t *testing.T) {
	in := coconut.Inputs{
		Level:    level(40, nil, levelreport.Component{Name: "worktree-check", Stand: levels.StandOn}),
		Sections: map[string]coconut.SectionSample{evidenceName: {Judged: 3, Skipped: 2}, "no-issue": {Judged: 3}},
	}
	rep := coconut.Assess(in, time.Time{}, now)
	if got := part(t, rep, evidenceName).Note; !strings.Contains(got, "2 skipped") {
		t.Errorf("note = %q, want it to count the 2 skipped PRs", got)
	}
	if got := part(t, rep, "no-issue").Note; got != "" {
		t.Errorf("note = %q, want none for a full sample", got)
	}
}

// Class: pure logic. At risk: the tests part hiding that controller-run commits are not recorded.
func TestAssessTestsNoteSaysInteractiveOnly(t *testing.T) {
	in := coconut.Inputs{
		Level: level(40, nil, levelreport.Component{Name: "worktree-check", Stand: levels.StandOn}),
		Tests: coconut.TestHistory{Runs: 4, Red: 1},
	}
	if got := part(t, coconut.Assess(in, time.Time{}, now), "tests").Note; !strings.Contains(got, "interactive sessions only") {
		t.Errorf("note = %q, want interactive sessions only", got)
	}
}

const (
	runGate  = "memory-gate"
	ciGate   = "glossary"
	mRan     = "ran"
	mBlocked = "blocked"
	mCost    = "cost"
)

// runInputs has the gate memory-gate measured by the hook runtime, with the given totals.
func runInputs(stand levels.Stand, totals map[string]store.GateRunTotal, why string) coconut.Inputs {
	return coconut.Inputs{
		Level:              level(40, nil, levelreport.Component{Name: runGate, Stand: stand}),
		Recorded:           map[string]bool{runGate: true},
		GateRuns:           totals,
		EverRan:            map[string]bool{runGate: true},
		GateRunsUnmeasured: why,
	}
}

// runMeasures are the measures of a gate that come from its runs, by their JSON name.
func runMeasures(p coconut.Part) map[string]coconut.Measure {
	return map[string]coconut.Measure{mRan: p.Ran, mBlocked: p.Blocked, "notices": p.Notices, mCost: p.Cost}
}

func wantReason(t *testing.T, p coconut.Part, reason string) {
	t.Helper()
	for name, m := range runMeasures(p) {
		if got := unmeasured(t, m); got != reason {
			t.Errorf("%s %s reason = %q, want %q", p.Name, name, got, reason)
		}
	}
	if p.CostUnit != "" {
		t.Errorf("%s cost unit = %q without a cost", p.Name, p.CostUnit)
	}
}

func wantRunValues(t *testing.T, p coconut.Part, want map[string]int) {
	t.Helper()
	for name, m := range runMeasures(p) {
		if got := value(t, m); got != want[name] {
			t.Errorf("%s = %d, want %d", name, got, want[name])
		}
	}
}

// Classification: an output change; the surface is the JSON of a gate. It fails when a total of
// the runs is dropped, crossed or not serialised.
func TestAssessGateWithRunsShowsRunsBlockedNoticesDuration(t *testing.T) {
	in := runInputs(levels.StandOn, map[string]store.GateRunTotal{
		runGate: {Runs: 9, Passed: 4, Notices: 2, Blocked: 3, DurationUS: 119_001},
	}, "")
	p := part(t, coconut.Assess(in, time.Time{}, now), runGate)
	wantRunValues(t, p, map[string]int{mRan: 9, mBlocked: 3, "notices": 2, mCost: 120})
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"ran":{"value":9}`, `"blocked":{"value":3}`, `"notices":{"value":2}`, `"cost":{"value":120}`, `"cost_unit":"ms"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("no %s in %s", want, b)
		}
	}
}

// Classification: pure logic. It fails when the total is cut to whole milliseconds, so that short
// runs add up to no time, or when a total of zero is rounded up.
func TestAssessRoundsTotalDurationUpToMilliseconds(t *testing.T) {
	for us, want := range map[int64]int{0: 0, 1: 1, 999: 1, 1000: 1, 1001: 2} {
		in := runInputs(levels.StandOn, map[string]store.GateRunTotal{runGate: {Runs: 1, DurationUS: us}}, "")
		if got := value(t, part(t, coconut.Assess(in, time.Time{}, now), runGate).Cost); got != want {
			t.Errorf("cost of %d us = %d ms, want %d", us, got, want)
		}
	}
}

// At risk: a gate without a run in the period shown as unmeasured while runs are recorded.
func TestAssessGateWithoutRunInPeriodIsMeasuredZero(t *testing.T) {
	p := part(t, coconut.Assess(runInputs(levels.StandOn, nil, ""), time.Time{}, now), runGate)
	wantRunValues(t, p, map[string]int{})
}

const neverRan = "no run of this gate recorded yet: it never fired, or cannot record on this setup"

// At risk: a gate that cannot record on this setup shown with a measured zero, because another
// gate of the repo has runs.
func TestAssessGateThatNeverRecordedHasReasonNotZero(t *testing.T) {
	in := runInputs(levels.StandOn, map[string]store.GateRunTotal{ciGate: {Runs: 3}}, "")
	in.EverRan = map[string]bool{ciGate: true}
	wantReason(t, part(t, coconut.Assess(in, time.Time{}, now), runGate), neverRan)
}

// At risk: a pre-push gate that does nothing on stand log shown with the runs from when it was on,
// or the one that does run on log losing its runs.
func TestAssessScanGateOnStandLog(t *testing.T) {
	for name, reason := range map[string]string{
		scanGate:         "does nothing on stand log: not recorded",
		"sensitive-refs": "does nothing on stand log: not recorded",
		otherScanGate:    "",
	} {
		in := coconut.Inputs{
			Level:    level(40, nil, levelreport.Component{Name: name, Stand: levels.StandLog}),
			Recorded: map[string]bool{name: true},
			EverRan:  map[string]bool{name: true},
			GateRuns: map[string]store.GateRunTotal{name: {Runs: 2, Blocked: 1}},
		}
		p := part(t, coconut.Assess(in, time.Time{}, now), name)
		if reason != "" {
			wantReason(t, p, reason)
			continue
		}
		wantRunValues(t, p, map[string]int{mRan: 2, mBlocked: 1})
	}
}

// At risk: no history at all read as a gate that never ran.
func TestAssessGateWithoutHistoryHasReason(t *testing.T) {
	const why = "no gate runs recorded yet: the hook records from this version on"
	p := part(t, coconut.Assess(runInputs(levels.StandOn, nil, why), time.Time{}, now), runGate)
	wantReason(t, p, why)
}

// At risk: a part that never reaches the hook runtime shown with a zero.
func TestAssessCIGateHasNotRecordedReasonNotZero(t *testing.T) {
	for _, name := range []string{ciGate, "run.sh", "blocking"} {
		in := runInputs(levels.StandOn, map[string]store.GateRunTotal{}, "")
		in.Level = level(40, nil, levelreport.Component{Name: name, Stand: levels.StandOn})
		p := part(t, coconut.Assess(in, time.Time{}, now), name)
		wantReason(t, p, "runs outside the hook runtime: not recorded")
	}
}

// At risk: a gate that is off reporting another reason, or old runs of it.
func TestAssessGateOffKeepsReasonOff(t *testing.T) {
	in := runInputs(levels.StandOff, map[string]store.GateRunTotal{runGate: {Runs: 1}}, "")
	wantReason(t, part(t, coconut.Assess(in, time.Time{}, now), runGate), "off")
}

// At risk: a skill, section or test serialised with an empty blocked or notices.
func TestAssessEveryPartHasBlockedAndNotices(t *testing.T) {
	in := coconut.Inputs{Level: level(40, nil, levelreport.Component{Name: "skill:start-issue", Stand: levels.StandOn})}
	for _, p := range coconut.Assess(in, time.Time{}, now).Parts {
		unmeasured(t, p.Blocked)
		unmeasured(t, p.Notices)
	}
}

// At risk: counts of a part of the window read as counts of all of it, or a date shown without
// history.
func TestAssessReportsSinceWhenRunsAreRecorded(t *testing.T) {
	in := runInputs(levels.StandOn, nil, "")
	in.RunsRecordedSince = now.AddDate(0, 0, -3)
	if got, want := coconut.Assess(in, time.Time{}, now).RunsRecordedSince, ago(3); got != want {
		t.Errorf("runs recorded since = %q, want %q", got, want)
	}
	b, err := json.Marshal(coconut.Assess(runInputs(levels.StandOn, nil, "why"), time.Time{}, now))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "runs_recorded_since") {
		t.Errorf("unknown date serialised: %s", b)
	}
}
