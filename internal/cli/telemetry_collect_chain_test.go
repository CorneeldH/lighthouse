package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
	telemetryreport "github.com/CorneeldH/lighthouse/internal/telemetry/report"
)

// interactiveSessionKey is the session of the interactive OTLP fixture: no lighthouse.run_id and
// no lighthouse.chain_part, so only the windows of the session-chain hook place its events.
const interactiveSessionKey = "sess-interactive-1"

// apiRequest is one Claude Code api_request log record of the interactive session at.
func apiRequest(at time.Time, seq int, cost float64) string {
	return fmt.Sprintf(`{"timeUnixNano":"%d","body":{"stringValue":"claude_code.api_request"},"attributes":[`+
		`{"key":"event.name","value":{"stringValue":"api_request"}},`+
		`{"key":"session.id","value":{"stringValue":"%s"}},`+
		`{"key":"event.sequence","value":{"intValue":"%d"}},`+
		`{"key":"model","value":{"stringValue":"claude-sonnet-5-5"}},`+
		`{"key":"cost_usd","value":{"doubleValue":%g}},`+
		`{"key":"input_tokens","value":{"intValue":"100"}},`+
		`{"key":"output_tokens","value":{"intValue":"10"}}]}`, at.UnixNano(), interactiveSessionKey, seq, cost)
}

// interactiveOtlp is one OTLP/JSON line of an interactive Claude Code session on issue 7 of the
// rig's repo with the given records.
func interactiveOtlp(records ...string) string {
	body := ""
	for i, r := range records {
		if i > 0 {
			body += ","
		}
		body += r
	}
	return `{"resourceLogs":[{"resource":{"attributes":[` +
		`{"key":"service.name","value":{"stringValue":"claude-code"}},` +
		`{"key":"lighthouse.issue","value":{"stringValue":"7"}},` +
		`{"key":"lighthouse.repo","value":{"stringValue":"` + otelRigRepo + `"}}]},` +
		`"scopeLogs":[{"scope":{"name":"com.anthropic.claude_code.events"},"logRecords":[` + body + `]}]}]}` + "\n"
}

// windows writes ws as the windows of the interactive session.
func (r *otelRig) windows(ws ...collect.Window) {
	r.t.Helper()
	for _, w := range ws {
		if err := collect.AppendWindow(r.state, interactiveSessionKey, w); err != nil {
			r.t.Fatal(err)
		}
	}
}

// TestComponentsCountsInteractiveSpecReview runs the chain end to end: the windows the
// session-chain hook wrote, an OTLP file of an interactive session, collect, and Components. The
// event after the lighthouse-review-spec window lands in the block spec_review, on the side with
// and as its review cost; the event after executing-plans does not, and the trajectory cost holds
// both events once.
func TestComponentsCountsInteractiveSpecReview(t *testing.T) {
	r := newOtelRig(t)
	r.windows(
		collect.Window{At: otelEventTime.Add(-time.Minute), Event: "skill", Skill: "lighthouse-review-spec"},
		collect.Window{At: otelEventTime.Add(time.Minute), Event: "skill", Skill: "superpowers:executing-plans"})
	r.write(filepath.Join(r.dir, otelClaudeFile), interactiveOtlp(
		apiRequest(otelEventTime, 1, 0.25), apiRequest(otelEventTime.Add(2*time.Minute), 2, 1)))
	r.collect()
	if got := r.query(`SELECT chain_part || ' ' || cost FROM usage ORDER BY chain_part`); len(got) != 2 ||
		got[0] != "lane 1.0" || got[1] != "spec_review 0.25" {
		t.Fatalf("usage = %v, want [lane 1.0 spec_review 0.25]", got)
	}
	db := openStore(t, r.db)
	if _, err := db.Exec(`UPDATE trajectories SET plan_tasks = 3 WHERE issue = 7`); err != nil {
		t.Fatal(err)
	}
	d, err := telemetryreport.Load(context.Background(), db, otelEventTime.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Trajectories) != 1 || d.Trajectories[0].Cost == nil || *d.Trajectories[0].Cost != 1.25 {
		t.Fatalf("trajectories = %+v, want one with cost 1.25", d.Trajectories)
	}
	assertSpecReviewWith(t, telemetryreport.Components(d, telemetryreport.Filter{}))
}

// assertSpecReviewWith checks that the spec_review block has the trajectory on the side with,
// with the cost of its spec_review part as review cost, and no reason left.
func assertSpecReviewWith(t *testing.T, r telemetryreport.ComponentsReport) {
	t.Helper()
	for _, b := range r.Blocks {
		if b.Name != "spec_review" {
			continue
		}
		with := b.Groups[0]
		if with.Name != telemetryreport.PlaceWith || with.Trajectories != 1 {
			t.Errorf("spec_review first group = %s with %d trajectories, want with 1", with.Name, with.Trajectories)
		}
		if v := with.ReviewCost.Value; v == nil || *v != 0.25 {
			t.Errorf("spec_review review cost = %v, want 0.25", v)
		}
		if b.Reason != "" {
			t.Errorf("spec_review reason = %q, want none", b.Reason)
		}
		return
	}
	t.Fatal("no spec_review block")
}
