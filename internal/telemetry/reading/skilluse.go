package reading

import "time"

// SkillKey is the key of a per-skill usage sum: the model and the skill window the messages
// ran in; Skill "" is the rest, outside any skill.
type SkillKey struct {
	Model, Skill string
}

// SkillUsageBetween is UsageBetween per (model, skill): the cost rules hold per key, so the
// tokens and costs over all keys add up to those of UsageBetween. The parser already gives
// subagent messages the skill of their start.
func (r Reading) SkillUsageBetween(from, to time.Time) map[SkillKey]ModelUsage {
	return sumUsage(r.Messages, from, to, func(m Message) SkillKey { return SkillKey{Model: m.Model, Skill: m.Skill} })
}
