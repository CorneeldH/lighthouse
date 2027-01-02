package reading

import (
	"math"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

func skillMsg(at time.Time, model, skill, agent string, in int64, cost *float64) Message {
	return Message{At: at, Model: model, Skill: skill, Agent: agent, Cost: cost, Tokens: telemetry.Tokens{Input: in, Output: in / 2}}
}

func sumSkillUsage(got map[SkillKey]ModelUsage) (tok telemetry.Tokens, cost float64) {
	for _, u := range got {
		tok.Input += u.Tokens.Input
		tok.Output += u.Tokens.Output
		if u.Cost != nil {
			cost += *u.Cost
		}
	}
	return tok, cost
}

func TestSkillUsageSumsToSession(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	const reported, estimated = "claude-sonnet-5-5", "claude-opus-5-5"
	r := Reading{Messages: []Message{
		skillMsg(at, reported, "a", "", 1000, fptr(0.25)),
		skillMsg(at, reported, "b", "", 2000, fptr(0.5)),
		skillMsg(at, reported, "c", "", 3000, fptr(1)),
		skillMsg(at, reported, "", "", 4000, fptr(2)),
		skillMsg(at, estimated, "a", "", 5000, nil),
		skillMsg(at, estimated, "b", "", 6000, nil),
		skillMsg(at, estimated, "", "", 7000, nil),
	}}
	session := r.UsageBetween(time.Time{}, time.Time{})
	got := r.SkillUsageBetween(time.Time{}, time.Time{})

	var wantTok telemetry.Tokens
	var wantCost float64
	for _, u := range session {
		wantTok.Input += u.Tokens.Input
		wantTok.Output += u.Tokens.Output
		wantCost += *u.Cost
	}
	gotTok, gotCost := sumSkillUsage(got)
	if gotTok != wantTok {
		t.Errorf("tokens = %+v, want %+v", gotTok, wantTok)
	}
	if math.Abs(gotCost-wantCost) > 1e-9 {
		t.Errorf("cost = %v, want %v", gotCost, wantCost)
	}
	for k, u := range got {
		if want := session[k.Model].CostKind; u.CostKind != want {
			t.Errorf("%+v kind = %q, want %q", k, u.CostKind, want)
		}
	}
	if len(got) != 7 {
		t.Errorf("keys = %d, want 7", len(got))
	}
}

func TestSkillUsageOverlapAndSubagent(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	const model = "claude-sonnet-5-5"
	r := Reading{Messages: []Message{
		skillMsg(at, model, "a", "", 100, fptr(1)),
		skillMsg(at, model, "b", "", 200, fptr(2)), // a starts b: what follows counts for b
		skillMsg(at, model, "a", "agent-x", 400, fptr(4)),
	}}
	got := r.SkillUsageBetween(time.Time{}, time.Time{})
	if a := got[SkillKey{model, "a"}]; a.Tokens.Input != 500 || a.Cost == nil || *a.Cost != 5 {
		t.Errorf("a = %+v, want 500 input (own + subagent) and cost 5", a)
	}
	if b := got[SkillKey{model, "b"}]; b.Tokens.Input != 200 {
		t.Errorf("b input = %d, want 200", b.Tokens.Input)
	}
	tok, cost := sumSkillUsage(got)
	if tok.Input != 700 || cost != 7 {
		t.Errorf("sum = %d / %v, want 700 / 7", tok.Input, cost)
	}
}
