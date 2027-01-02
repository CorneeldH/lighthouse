// Package coconut assesses the gates, hooks and skills of a repo for the coconut audit: per part
// what it ran, caught and cost over a period, a reason where that is not measurable, and a
// proposal to turn it off only when the measurement is long enough. It only reads and proposes.
package coconut

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// MinMeasuredDays is the shortest period a part is measured over before it can be a candidate.
const MinMeasuredDays = 28

// MinMeasuredRuns is the fewest measured runs a test needs before it can be a candidate.
const MinMeasuredRuns = 20

// Measure is either a value or the reason it is not measured.
type Measure struct {
	Value      *int   `json:"value,omitempty"`
	Unmeasured string `json:"unmeasured,omitempty"`
}

// Candidate is one merged PR whose section or test a sample found form-only.
type Candidate struct {
	PR     int    `json:"pr"`
	Reason string `json:"reason"`
}

// Part is one assessed gate, skill, section or test.
type Part struct {
	Kind   string  `json:"kind"`
	Name   string  `json:"name"`
	Stand  string  `json:"stand"`
	Ran    Measure `json:"ran"`
	Caught Measure `json:"caught"`
	Cost   Measure `json:"cost"`
	// Blocked and Notices are how many of the runs of a gate blocked or reported.
	Blocked Measure `json:"blocked"`
	Notices Measure `json:"notices"`
	// CostUnit is the unit of a measured Cost.
	CostUnit string `json:"cost_unit,omitempty"`
	Prevents string `json:"prevents"`
	Proposal string `json:"proposal"`
	// Candidates are the PRs a sample flagged; a sample is no proposal to turn the part off.
	Candidates []Candidate `json:"candidates,omitempty"`
	// Note qualifies a measurement that is measured but not whole: a partial sample, or a test
	// history of interactive sessions only.
	Note string `json:"note,omitempty"`
	// SkillCost is the tokens and cost of a measured skill; Cost is then empty, and holds the
	// reason otherwise.
	SkillCost *SkillCostMeasure `json:"skill_cost,omitempty"`
}

// SectionSample is the sample of one required PR section: how many PRs were judged and which
// of them filled the section with form only. Unmeasured non-empty: the sample could not be taken.
type SectionSample struct {
	Judged     int
	FormOnly   []Candidate
	Skipped    int // PRs left out because they could not be read or judged; also in Unmeasured when none was judged
	Unmeasured string
}

// TestHistory is the failure history of the tests: gate runs and red runs in the period.
// Unmeasured non-empty: the history could not be read.
type TestHistory struct {
	Runs, Red  int
	Unmeasured string
}

// Report is the coconut audit of one repo.
type Report struct {
	Since        string `json:"since"`
	CountedSince string `json:"counted_since"`
	MeasuredDays int    `json:"measured_days"`
	Unmeasured   string `json:"unmeasured,omitempty"`
	// RunsRecordedSince is the first recorded gate run of the repo: the run counts cover no time
	// before it. Empty without a history.
	RunsRecordedSince string `json:"runs_recorded_since,omitempty"`
	Parts             []Part `json:"parts"` // never nil
	// OtherSkills and NoSkill are the cost outside the skill parts; nil when none is recorded.
	OtherSkills    *SkillCostMeasure `json:"other_skills"`
	NoSkill        *SkillCostMeasure `json:"no_skill"`
	SkillCostGaps  SkillCostGaps     `json:"skill_cost_gaps"`
	SkillCostLimit string            `json:"skill_cost_limit"`
}

// Inputs is what Assess reads.
type Inputs struct {
	Level            levelreport.LevelReport
	SkillLoads       map[string]int           // transcript skill name -> loads in the period
	SkillsUnmeasured string                   // non-empty: the transcripts could not be read, the reason
	Sections         map[string]SectionSample // section name -> sample; a missing entry is not sampled
	Tests            TestHistory
	// Recorded are the components that record a run; any other one is unmeasured.
	Recorded map[string]bool
	// GateRuns are the totals per gate of the runs in the period; a gate in EverRan without an entry
	// ran zero times.
	GateRuns map[string]store.GateRunTotal
	// EverRan are the gates with a recorded run at any time. Any other gate is unmeasured: a gate
	// that never fired and one that cannot record on this setup look the same.
	EverRan            map[string]bool
	GateRunsUnmeasured string // non-empty: no run history, the reason
	RunsRecordedSince  time.Time
	SkillCost          map[string]SkillCost // transcript skill name, "" for no skill -> cost in the period
	// SkillCostUnmeasured non-empty: the skill usage could not be read, the reason.
	SkillCostUnmeasured string
	SkillCostGaps       int // sessions that could not be split per skill
	SkillCostGapReason  string
}

// Options are the settings of one audit run.
type Options struct {
	Since         time.Time
	TranscriptDir string
	// Forge is where the PRs of the period are read for the section samples; nil: the sections
	// are unmeasured, "no forge access".
	Forge forge.Forge
	// ForgeErr is why Forge is nil, when opening it failed; it stays in the reason.
	ForgeErr error
	// Ctx bounds the forge and Codex calls; nil is context.Background().
	Ctx context.Context
}

// The kinds of a part, in the order the report lists them.
const (
	KindGate    = "gate"
	KindSkill   = "skill"
	KindSection = "section"
	KindTest    = "test"
)

const skillPrefix = "skill:"

// Reasons a measure is not measured.
const (
	reasonNotInstalled = "lighthouse is not installed in this repo: no components to assess"
	reasonOff          = "off"
	reasonOnCaught     = "a block or notice of a hook on stand on does not reach the log: only stand log is counted (see blocked and notices)"
	reasonNoCount      = "no count in the log report"
	reasonSkillCaught  = "a skill has no catch of its own"
	reasonSkillCost    = "no usage of this skill recorded in the period"
	reasonNoneJudged   = "no PR judged in the sample"
	reasonNotSampled   = "not sampled: no sample of this section in the period"
	reasonPartCost     = "no tokens per part are recorded"
	reasonMutants      = "mutants wait for #1264"
)

var kindOrder = map[string]int{KindGate: 0, KindSkill: 1, KindSection: 2, KindTest: 3}

// Assess assesses every part of in over the period from since to now. A zero since counts from
// the install. Assess is pure: it reads nothing but its arguments.
func Assess(in Inputs, since time.Time, now time.Time) Report {
	lr := in.Level
	rep := Report{Since: formatSince(since, lr.Since), CountedSince: lr.CountedSince, Parts: []Part{}}
	if !lr.Installed {
		rep.Unmeasured = reasonNotInstalled
		return rep
	}
	if !in.RunsRecordedSince.IsZero() {
		rep.RunsRecordedSince = formatSince(in.RunsRecordedSince, "")
	}
	rep.MeasuredDays = measuredDays(now, since, parseTime(lr.Since), parseTime(lr.CountedSince))
	for _, c := range lr.Components {
		rep.Parts = append(rep.Parts, assessComponent(c, in, lr.Prevents[c.Name], rep.MeasuredDays))
	}
	rep.Parts = append(rep.Parts, assessSections(in)...)
	rep.Parts = append(rep.Parts, assessTests(in))
	sortParts(rep.Parts)
	assessSkillCost(&rep, in)
	return rep
}

// formatSince is the asked since in RFC3339, or the install time when none was asked.
func formatSince(since time.Time, installed string) string {
	if since.IsZero() {
		return installed
	}
	return since.UTC().Format(time.RFC3339)
}

// parseTime parses an RFC3339 time; an empty or malformed one is the zero time.
func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// measuredDays is the whole days between the latest of starts and now; never negative.
func measuredDays(now time.Time, starts ...time.Time) int {
	var latest time.Time
	for _, s := range starts {
		if s.After(latest) {
			latest = s
		}
	}
	if latest.IsZero() || !now.After(latest) {
		return 0
	}
	return int(now.Sub(latest) / (24 * time.Hour))
}

// assessComponent assesses one component of the level report.
func assessComponent(c levelreport.Component, in Inputs, prevents string, days int) Part {
	p := Part{Kind: KindGate, Name: c.Name, Stand: string(c.Stand), Prevents: prevents}
	if strings.HasPrefix(c.Name, skillPrefix) {
		p.Kind = KindSkill
	}
	if c.Stand == levels.StandOff {
		p.Ran, p.Caught, p.Cost = unmeasured(reasonOff), unmeasured(reasonOff), unmeasured(reasonOff)
		p.Blocked, p.Notices = unmeasured(reasonOff), unmeasured(reasonOff)
		return p
	}
	if p.Kind == KindSkill {
		p.Ran = skillRan(c.Name, in)
		p.Caught, p.Cost = unmeasured(reasonSkillCaught), unmeasured(reasonSkillCost)
		p.Blocked, p.Notices = unmeasured(reasonNoBlocks), unmeasured(reasonNoBlocks)
		p.Proposal = proposal(c, p.Ran, prevents, days)
		return p
	}
	assessRuns(&p, in)
	p.Caught = gateCaught(c)
	p.Proposal = proposal(c, p.Caught, prevents, days)
	return p
}

// skillRan is how often the skill of component name loaded, from the transcripts.
func skillRan(name string, in Inputs) Measure {
	if in.SkillsUnmeasured != "" {
		return unmeasured(in.SkillsUnmeasured)
	}
	return measured(in.SkillLoads[transcriptSkill(name)])
}

// gateCaught is what a gate caught: the log count on stand log, else unmeasured.
func gateCaught(c levelreport.Component) Measure {
	if c.Stand != levels.StandLog {
		return unmeasured(reasonOnCaught)
	}
	if c.Count == nil {
		return unmeasured(reasonNoCount)
	}
	return measured(*c.Count)
}

// proposal is candidate_off when the deciding measure m is a measured zero over a long enough
// period on a component that is neither base nor off; else empty.
func proposal(c levelreport.Component, m Measure, prevents string, days int) string {
	if c.Base || c.Stand == levels.StandOff || days < MinMeasuredDays {
		return ""
	}
	if m.Value == nil || *m.Value != 0 {
		return ""
	}
	if prevents == "" {
		prevents = "(no description)"
	}
	return "candidate_off; preventive: " + prevents
}

// sectionNames are the required PR sections, in the order the report lists them.
var sectionNames = []string{"evidence", "no-issue", "changelog-fragment"}

// assessSections assesses the required sections from their samples: ran is the PRs judged,
// caught the PRs found form-only. A section without a sample is unmeasured, never zero.
func assessSections(in Inputs) []Part {
	parts := []Part{}
	for _, name := range sectionNames {
		p := Part{Kind: KindSection, Name: name, Cost: unmeasured(reasonPartCost),
			Blocked: unmeasured(reasonNoBlocks), Notices: unmeasured(reasonNoBlocks)}
		s, ok := in.Sections[name]
		switch {
		case !ok:
			p.Ran, p.Caught = unmeasured(reasonNotSampled), unmeasured(reasonNotSampled)
		case s.Unmeasured != "" || s.Judged == 0:
			reason := cmp.Or(s.Unmeasured, reasonNoneJudged)
			p.Ran, p.Caught = unmeasured(reason), unmeasured(reason)
		default:
			p.Ran, p.Caught, p.Candidates = measured(s.Judged), measured(len(s.FormOnly)), s.FormOnly
			if s.Skipped > 0 {
				p.Note = fmt.Sprintf(notePartialSampleFmt, s.Skipped)
			}
		}
		parts = append(parts, p)
	}
	return parts
}

// assessTests assesses the tests from the gate history: ran is the gate runs, caught the red ones.
// No runs is unmeasured, never a measured zero.
func assessTests(in Inputs) Part {
	p := Part{Kind: KindTest, Name: "tests", Cost: unmeasured(reasonPartCost), Note: noteInteractiveOnly,
		Blocked: unmeasured(reasonNoBlocks), Notices: unmeasured(reasonNoBlocks)}
	if in.Tests.Unmeasured != "" || in.Tests.Runs == 0 {
		reason := in.Tests.Unmeasured
		if reason == "" {
			reason = "no test runs in the period"
		}
		reason += "; " + reasonMutants
		p.Ran, p.Caught = unmeasured(reason), unmeasured(reason)
		return p
	}
	p.Ran, p.Caught = measured(in.Tests.Runs), measured(in.Tests.Red)
	return p
}

// sortParts orders parts by kind (gate, skill, section, test), then by name.
func sortParts(parts []Part) {
	slices.SortStableFunc(parts, func(a, b Part) int {
		if d := kindOrder[a.Kind] - kindOrder[b.Kind]; d != 0 {
			return d
		}
		return strings.Compare(a.Name, b.Name)
	})
}

func measured(n int) Measure { return Measure{Value: &n} }

func unmeasured(reason string) Measure { return Measure{Unmeasured: reason} }
