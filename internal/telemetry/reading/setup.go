package reading

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"time"
)

// SkillLoad is one skill loaded into the session: its name, a hash of its
// normalised text and the superpowers version in its base directory. The text
// itself is never kept.
type SkillLoad struct {
	Name               string
	Hash               string
	SuperpowersVersion string
}

// Setup is the working set-up of a session or a window of it; nil is unknown.
type Setup struct {
	Model, Effort, Harness, HarnessVersion, SuperpowersVersion, SkillsHash, Lane *string
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// SetupBetween derives the set-up of the window [from, to): model, effort and
// harness version from the lines inside it; lane, skills hash and superpowers
// version from everything up to `to`. A zero bound is open.
func (r Reading) SetupBetween(from, to time.Time) Setup {
	var s Setup
	var effort, version, sp string
	inWindow := false
	skills := map[string]string{}
	lane := ""
	for _, e := range chronological(r.Entries) {
		if !to.IsZero() && !e.At.IsZero() && !e.At.Before(to) {
			continue
		}
		if e.Skill != nil {
			skills[e.Skill.Name] = e.Skill.Hash
			if e.Skill.SuperpowersVersion != "" {
				sp = e.Skill.SuperpowersVersion
			}
			lane = laneOfSkill(e.Skill.Name, lane)
		}
		if !from.IsZero() && e.At.Before(from) {
			continue
		}
		inWindow = true
		if e.Version != "" {
			version = e.Version
		}
		if e.Effort != "" && !e.Sidechain {
			effort = e.Effort
		}
	}
	if inWindow {
		s.Harness = ptr(r.Harness)
	}
	s.HarnessVersion, s.Effort = ptr(version), ptr(effort)
	s.SuperpowersVersion, s.Lane = ptr(sp), ptr(lane)
	s.Model = ptr(r.topModel(from, to))
	if len(skills) > 0 {
		s.SkillsHash = ptr(skillsHash(skills))
	}
	return s
}

// laneOfSkill returns the lane a skill name selects, or current when the
// skill selects none.
func laneOfSkill(name, current string) string {
	switch name {
	case "superpowers:subagent-driven-development":
		return "sdd"
	case "superpowers:executing-plans":
		return "native"
	}
	return current
}

// skillsHash hashes the skill hashes per name, in name order.
func skillsHash(skills map[string]string) string {
	names := make([]string, 0, len(skills))
	for n := range skills {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		inner := sha256.Sum256([]byte(skills[n]))
		h.Write([]byte(n))
		h.Write([]byte{0})
		h.Write(inner[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// topModel is the model with the most output tokens on non-sidechain messages
// of the window; ties go to the lexically smaller name.
func (r Reading) topModel(from, to time.Time) string {
	sums := map[string]int64{}
	for _, m := range r.Messages {
		if m.Sidechain || (!from.IsZero() && m.At.Before(from)) || (!to.IsZero() && !m.At.Before(to)) {
			continue
		}
		sums[m.Model] += m.Tokens.Output
	}
	best, top := "", int64(-1)
	for name, n := range sums {
		if n > top || (n == top && name < best) {
			best, top = name, n
		}
	}
	return best
}

// chronological returns the entries ordered by timestamp. Entries are kept per
// file (main transcript first, then the subagent files), so "the last one wins"
// would otherwise let an older line of a later file override a newer line of
// the main transcript. The sort is stable and an entry without a timestamp sorts
// first, so ties and missing times keep their file order.
func chronological(entries []Entry) []Entry {
	sorted := append([]Entry(nil), entries...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].At.Before(sorted[j].At) })
	return sorted
}
