package coconut

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	reasonNoSkillDB       = "no database: no tokens per skill collected yet (lighthouse telemetry collect)"
	reasonSkillRead       = "skill usage not readable: "
	reasonSkillUnmigrated = "skill usage database is not migrated yet"
	reasonNoSlug          = "no [forge] repo in lighthouse.toml: skill usage is recorded per repository"
	reasonNoSplit         = "no split per skill recorded"
	reasonUnpriced        = "no price for a part of these tokens"
	// skillCostLimit is what the split per skill cannot see.
	skillCostLimit = "the fixed cost of skill text resent every turn is not apportioned to a skill"
)

const (
	costReported = "reported"
	costEstimate = "estimate"
)

// SkillCost is the tokens and cost of one skill in the period. Cost is nil when a part of it has
// no price.
type SkillCost struct {
	Tokens   int64
	Cost     *float64
	CostKind string
}

// SkillCostMeasure is the measured tokens and cost of a skill, or of a total over skills. Without
// a cost, Unmeasured says why.
type SkillCostMeasure struct {
	Tokens   int64    `json:"tokens"`
	CostUSD  *float64 `json:"cost_usd"`
	CostKind string   `json:"cost_kind"`
	// Unmeasured is why there is no cost.
	Unmeasured string `json:"unmeasured,omitempty"`
}

// SkillCostGaps says what the split per skill does not cover: the sessions that could not be
// split, and why. Without any split, Sessions is zero and Reason says why there is none.
type SkillCostGaps struct {
	Sessions int    `json:"sessions"`
	Reason   string `json:"reason"`
}

// add sums c into total, which may be nil: the sum is reported when both are, an estimate when
// both have a cost, and without cost otherwise.
func (c SkillCost) add(total *SkillCostMeasure) *SkillCostMeasure {
	if total == nil {
		return c.measure()
	}
	total.Tokens += c.Tokens
	if total.CostUSD == nil || c.Cost == nil {
		total.CostUSD, total.CostKind, total.Unmeasured = nil, "", reasonUnpriced
		return total
	}
	sum := *total.CostUSD + *c.Cost
	total.CostUSD = &sum
	if c.CostKind != costReported {
		total.CostKind = costEstimate
	}
	return total
}

func (c SkillCost) measure() *SkillCostMeasure {
	m := &SkillCostMeasure{Tokens: c.Tokens, CostUSD: c.Cost, CostKind: c.CostKind}
	if c.Cost == nil {
		m.Unmeasured = reasonUnpriced
	}
	return m
}

// assessSkillCost puts the measured cost of each skill on its part, and the cost outside the
// parts in the totals of the report: other skills (superpowers, skills without a part that is
// on) and no skill.
func assessSkillCost(rep *Report, in Inputs) {
	rep.SkillCostLimit = skillCostLimit
	rep.SkillCostGaps = SkillCostGaps{Sessions: in.SkillCostGaps, Reason: in.SkillCostGapReason}
	if in.SkillCostUnmeasured != "" {
		rep.SkillCostGaps.Reason = in.SkillCostUnmeasured
	}
	onPart := map[string]bool{"": true}
	for i := range rep.Parts {
		if name, ok := partSkill(rep.Parts[i]); ok {
			onPart[name] = true
			setSkillCost(&rep.Parts[i], name, in)
		}
	}
	for name, c := range in.SkillCost {
		if !onPart[name] {
			rep.OtherSkills = c.add(rep.OtherSkills)
		}
	}
	if rest, ok := in.SkillCost[""]; ok {
		rep.NoSkill = rest.measure()
	}
}

// partSkill is the transcript skill name of a skill part that is on.
func partSkill(p Part) (string, bool) {
	if p.Kind != KindSkill || p.Stand == string(levels.StandOff) {
		return "", false
	}
	return transcriptSkill(p.Name), true
}

// transcriptSkill is the name the transcripts give the skill of component name.
func transcriptSkill(name string) string {
	return "lighthouse-" + strings.TrimPrefix(name, skillPrefix)
}

func setSkillCost(p *Part, name string, in Inputs) {
	if in.SkillCostUnmeasured != "" {
		p.Cost = unmeasured(in.SkillCostUnmeasured)
		return
	}
	if c, ok := in.SkillCost[name]; ok {
		p.Cost, p.SkillCost = Measure{}, c.measure()
		// Recorded tokens show the skill ran, also when its transcripts are gone.
		if c.Tokens > 0 {
			p.Proposal = ""
		}
	}
}

// readSkillCost fills the skill cost of in from lighthouse.db, for the repo slug of the
// lighthouse.toml of root. Like testHistory it opens the database read-only, and what it cannot
// read is a reason, never an error of the audit.
func readSkillCost(ctx context.Context, root string, since time.Time, in *Inputs) {
	slug := repoconfig.LenientSlug(root)
	if slug == "" {
		in.SkillCostUnmeasured = reasonNoSlug
		return
	}
	sums, gaps, err := skillUsageSums(ctx, slug, since)
	if err != nil {
		in.SkillCostUnmeasured = skillReadReason(err)
		return
	}
	in.SkillCost = map[string]SkillCost{}
	for _, s := range sums {
		in.SkillCost[s.Skill] = SkillCost{Tokens: s.Tokens, Cost: s.CostUSD, CostKind: s.CostKind}
	}
	if gaps.Sessions > 0 {
		in.SkillCostGaps, in.SkillCostGapReason = gaps.Sessions, reasonNoSplit
	}
}

func skillUsageSums(ctx context.Context, slug string, since time.Time) ([]store.SkillUsageSum, store.SkillUsageGaps, error) {
	path, err := store.DefaultPath()
	if err != nil {
		return nil, store.SkillUsageGaps{}, err
	}
	s, err := store.OpenReadOnly(ctx, path)
	if err != nil {
		return nil, store.SkillUsageGaps{}, err
	}
	defer func() { _ = s.Close() }()
	return s.SkillUsageSums(ctx, slug, since)
}

// skillReadReason is why the skill usage could not be read.
func skillReadReason(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return reasonNoSkillDB
	case strings.Contains(err.Error(), "no such table"):
		return reasonSkillUnmigrated
	}
	return reasonSkillRead + err.Error()
}
