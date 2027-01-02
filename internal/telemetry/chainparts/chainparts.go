// Package chainparts is the one place that links a skill to the chain part
// (ketenonderdeel) it runs.
package chainparts

import "strings"

// Chain part names, as the telemetry code spells them.
const (
	SpecReview = "spec_review"
	PlanReview = "plan_review"
	Lane       = "lane"
)

var bySkill = map[string]string{
	"lighthouse-review-spec":      SpecReview,
	"lighthouse-review-plan":      PlanReview,
	"subagent-driven-development": Lane,
	"executing-plans":             Lane,
}

// ForSkill returns the chain part of a skill, with or without plugin prefix
// (superpowers:executing-plans and executing-plans give the same part).
func ForSkill(skill string) (part string, ok bool) {
	if i := strings.LastIndex(skill, ":"); i >= 0 {
		skill = skill[i+1:]
	}
	part, ok = bySkill[skill]
	return part, ok
}
