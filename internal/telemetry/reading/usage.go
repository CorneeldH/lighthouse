package reading

import (
	"sort"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// Cost kinds of ModelUsage.
const (
	CostReported = "reported" // the harness reported a cost on every message of the model
	CostEstimate = "estimate" // priced from the price table
)

// ModelUsage is the token sum and cost of one model.
type ModelUsage struct {
	Tokens   telemetry.Tokens
	Cost     *float64 // nil: no reported cost and model unknown in the price table
	CostKind string   // CostReported, CostEstimate, or "" when Cost is nil
}

// costSum accumulates the cost of one model: the estimates and the reported costs apart.
type costSum struct {
	estimate, reported      float64
	unpriced                bool
	messages, reportedCount int
}

func (c *costSum) add(m Message) {
	c.messages++
	if m.Cost != nil {
		c.reported += *m.Cost
		c.reportedCount++
	}
	if v, ok := Estimate(m.Model, m.At, m.Tokens); ok {
		c.estimate += v
	} else {
		c.unpriced = true
	}
}

// apply sets Cost and CostKind: reported when every message reports a cost, else the
// estimate, nil when a message is unpriced.
func (c *costSum) apply(u *ModelUsage) {
	switch {
	case c.reportedCount == c.messages:
		v := c.reported
		u.Cost, u.CostKind = &v, CostReported
	case !c.unpriced:
		v := c.estimate
		u.Cost, u.CostKind = &v, CostEstimate
	}
}

// UsageBetween sums messages with from <= At < to per model; a zero bound is
// open. Cost is the sum of the costs the harness reported when every message of the
// model has one; otherwise the sum of per-message estimates at each message's own
// timestamp, where one unpriced message makes Cost nil for that model. A message with
// a zero At (unparseable timestamp) falls outside any window with a non-zero from.
func (r Reading) UsageBetween(from, to time.Time) map[string]ModelUsage {
	out := map[string]ModelUsage{}
	sums := map[string]*costSum{}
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
		if sums[m.Model] == nil {
			sums[m.Model] = &costSum{}
		}
		sums[m.Model].add(m)
	}
	models := make([]string, 0, len(out))
	for k := range out {
		models = append(models, k)
	}
	sort.Strings(models)
	for _, k := range models {
		u := out[k]
		sums[k].apply(&u)
		out[k] = u
	}
	return out
}
