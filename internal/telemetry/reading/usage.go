package reading

import (
	"sort"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// ModelUsage is the token sum and estimated cost of one model.
type ModelUsage struct {
	Tokens telemetry.Tokens
	Cost   *float64 // nil: model unknown in the price table
}

// UsageBetween sums messages with from <= At < to per model; a zero bound is
// open. Cost is the sum of per-message estimates at each message's own
// timestamp; one unpriced message makes Cost nil for that model. A message with
// a zero At (unparseable timestamp) falls outside any window with a non-zero from.
func (r Reading) UsageBetween(from, to time.Time) map[string]ModelUsage {
	out := map[string]ModelUsage{}
	unknown := map[string]bool{}
	sums := map[string]float64{}
	for _, m := range r.Messages {
		if !from.IsZero() && m.At.Before(from) {
			continue
		}
		if !to.IsZero() && !m.At.Before(to) {
			continue
		}
		u := out[m.Model]
		u.Tokens.Input += m.Tokens.Input
		u.Tokens.Output += m.Tokens.Output
		u.Tokens.CacheRead += m.Tokens.CacheRead
		u.Tokens.CacheWrite5m += m.Tokens.CacheWrite5m
		u.Tokens.CacheWrite1h += m.Tokens.CacheWrite1h
		out[m.Model] = u
		if c, ok := Estimate(m.Model, m.At, m.Tokens); ok {
			sums[m.Model] += c
		} else {
			unknown[m.Model] = true
		}
	}
	models := make([]string, 0, len(out))
	for k := range out {
		models = append(models, k)
	}
	sort.Strings(models)
	for _, k := range models {
		u := out[k]
		if !unknown[k] {
			c := sums[k]
			u.Cost = &c
		}
		out[k] = u
	}
	return out
}
