package designmetrics

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	lhconfig "github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/designmetrics"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Classification: wiring. Fails if the job is not registered, is no Direct job, or gets an agent.
func TestJobIsRegisteredDirect(t *testing.T) {
	j, ok := scheduled.Lookup(Name)
	if !ok || Name != "design-metrics" {
		t.Fatal("job design-metrics is not registered")
	}
	if _, direct := j.(scheduled.Direct); !direct {
		t.Fatalf("%T is no scheduled.Direct", j)
	}
	if _, conf := j.(scheduled.Configurable); conf {
		t.Error("design-metrics has no params and must not be Configurable")
	}
	v, err := j.Gate(context.Background(), scheduled.Env{})
	if err != nil || v != (scheduled.Verdict{}) {
		t.Errorf("Gate = %+v, %v; want an empty verdict", v, err)
	}
	if j.Allowed("x") {
		t.Error("Allowed = true, want false")
	}
	if _, err := scheduled.Bind(j, repoconfig.Schedule{Name: "dm", Job: Name}); err != nil {
		t.Errorf("Bind = %v, want valid without params", err)
	}
}

// Classification: io (git, SQLite). Fails if the first round publishes, or does not write its
// records and a decision.
func TestFirstRoundPublishesNothing(t *testing.T) {
	h := newHarness(t, "")
	h.mustRound()
	if h.creates() != 0 {
		t.Error("the first round created an issue")
	}
	if got := h.decision(1); got != designmetrics.DecisionNothing {
		t.Errorf("decision = %q, want niets", got)
	}
	if h.count("design.hotspots.top10") != 1 || h.count("design.round.tree") != 1 {
		t.Error("the round records are missing")
	}
}

// Classification: threshold. Fails if a shift under the relative threshold or under min_delta
// opens an issue.
func TestSmallShiftsPublishNothing(t *testing.T) {
	for name, tt := range map[string]struct{ base, cur float64 }{
		"under threshold": {1000, 1100},
		"under min_delta": {100, 140},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, "")
			h.hot.head = tt.base
			h.mustRound()
			h.hot.head = tt.cur
			h.mustRound()
			if h.creates() != 0 || h.decision(2) != designmetrics.DecisionNothing {
				t.Errorf("creates %d, decision %q; want none and niets", h.creates(), h.decision(2))
			}
		})
	}
}

func twoJumps(h *harness) {
	h.hot.head = 1000
	h.amp.months = map[string]float64{month10: 10, month09: 10}
	h.hot.detail = []string{"internal/a.go 900"}
	h.mustRound()
	h.hot.head = 2000
	h.amp.months = map[string]float64{month11: 30, month10: 10}
	h.mustRound()
}

// Classification: forge write. Fails if two notable axes give two issues, or the body lacks the
// head value, base, difference, detail lines or the question.
func TestTwoNotableAxesOneIssue(t *testing.T) {
	h := newHarness(t, "")
	twoJumps(h)
	if h.creates() != 1 {
		t.Fatalf("created %d issues, want 1", h.creates())
	}
	mustContain(t, h.issueBody(), "hotspots", "change_amp", "2000", "1000", "+1000", month11, "internal/a.go 900",
		"onderzoeken", "aanvaarden als nieuwe stand", "ratel maken")
	if got := h.decision(2); got != designmetrics.DecisionPublished {
		t.Errorf("decision = %q, want gepubliceerd", got)
	}
	if h.count("design.change_amp.covered") != 2 {
		t.Errorf("covered records = %d, want 2 (one per round)", h.count("design.change_amp.covered"))
	}
}

// Classification: forge write. Fails if a later round opens a second issue instead of updating
// the open one with a comment and a new body.
func TestSecondRoundUpdatesOpenIssue(t *testing.T) {
	h := newHarness(t, "")
	twoJumps(h)
	h.hot.head = 4000
	h.mustRound()
	if h.creates() != 1 {
		t.Errorf("created %d issues, want 1", h.creates())
	}
	if len(h.srv.Issues) != 1 {
		t.Fatalf("%d issues, want 1", len(h.srv.Issues))
	}
	for n := range h.srv.Issues {
		if c := h.posts("POST", "/repos/"+slug+"/issues/"+itoa(n)+"/comments"); c != 1 {
			t.Errorf("comments = %d, want 1", c)
		}
	}
	mustContain(t, h.issueBody(), "4000")
}

// Classification: forge write. Fails if a stable axis gets no ratchet proposal, gets it twice
// while the issue is open, or again after the issue closed.
func TestRatchetProposedOnce(t *testing.T) {
	h := newHarness(t, "")
	for range 4 {
		h.mustRound()
	}
	if h.creates() != 1 {
		t.Fatalf("created %d issues after four stable rounds, want 1", h.creates())
	}
	marker := `<!-- lighthouse: {"ratchet_proposed":"hotspots"} -->`
	mustContain(t, h.issueBody(), marker, "ratel maken")
	h.mustRound()
	if h.creates() != 1 || h.decision(5) != designmetrics.DecisionNothing {
		t.Errorf("round 5: creates %d, decision %q; want no new proposal", h.creates(), h.decision(5))
	}
	for _, it := range h.srv.Issues {
		it["state"], it["closed_at"] = "closed", "2027-01-05T05:00:00Z"
	}
	h.mustRound()
	if h.creates() != 1 || h.decision(6) != designmetrics.DecisionNothing {
		t.Errorf("round 6: creates %d, decision %q; want no proposal after the issue closed", h.creates(), h.decision(6))
	}
}

// Classification: forge absent. Fails if a nil forge panics, fails the run, or hides the jump:
// the records stay, the decision is open and the next round sees the jump again.
func TestNoForgeKeepsRecordsAndSeesJumpAgain(t *testing.T) {
	h := newHarness(t, "")
	h.mustRound()
	h.fg = nil
	h.hot.head = 2000
	h.mustRound()
	if got := h.decision(2); got != designmetrics.DecisionOpen {
		t.Errorf("decision = %q, want open", got)
	}
	if h.count("design.hotspots.top10") != 2 {
		t.Error("records of the round without forge are missing")
	}
	h.fg = forgeOf(h)
	h.mustRound()
	if h.creates() != 1 || h.decision(3) != designmetrics.DecisionPublished {
		t.Errorf("round 3: creates %d, decision %q; want the jump published", h.creates(), h.decision(3))
	}
}

// Classification: forge failure. Fails if a failed publication is silent or loses the records.
func TestFailedPublicationFailsRun(t *testing.T) {
	h := newHarness(t, "")
	h.mustRound()
	h.srv.Fail = map[string]int{"POST /repos/" + slug + "/issues": 500}
	h.hot.head = 2000
	if err := h.round(); err == nil {
		t.Fatal("Run = nil, want the publication error")
	}
	if got := h.decision(2); got != designmetrics.DecisionOpen {
		t.Errorf("decision = %q, want open", got)
	}
	if h.count("design.hotspots.top10") != 2 {
		t.Error("the records of the failed round are missing")
	}
}

// Classification: stale tree. Fails if a stale round writes month records or covered, or counts
// towards stable.
func TestStaleTreeWritesNoMonthsAndIsNotStable(t *testing.T) {
	h := newHarness(t, "")
	h.amp.months = map[string]float64{month10: 10, month09: 10}
	for range 3 {
		h.mustRound()
	}
	months, covered := h.count("design.change_amp.n"), h.count("design.change_amp.covered")
	h.rig.BreakOrigin()
	h.amp.months = map[string]float64{month11: 10, month10: 10}
	h.mustRound()
	if h.count("design.change_amp.n") != months || h.count("design.change_amp.covered") != covered {
		t.Error("a stale round wrote month or covered records")
	}
	if h.creates() != 0 || h.decision(4) != designmetrics.DecisionNothing {
		t.Errorf("creates %d, decision %q; a stale round must not count as the fourth stable round", h.creates(), h.decision(4))
	}
}

// Classification: basis. Fails if a manual (CLI) round becomes the basis of the next scheduled round.
func TestManualRoundDoesNotChangeScheduledOutcome(t *testing.T) {
	h := newHarness(t, "")
	h.mustRound()
	rr := designmetrics.RoundResult{Tree: designmetrics.Tree{Ref: "origin/main", SHA: "m", Fresh: true}}
	h2 := 9000.0
	rr.Results = []designmetrics.Result{{Axis: "hotspots", Status: designmetrics.StatusMeasured, Head: &h2,
		Scores: []designmetrics.Score{{Name: "design.hotspots.top10", Value: &h2}}}}
	sub := designmetrics.ManualSubject(slug, t0.AddDate(0, 0, 8))
	if err := designmetrics.WriteRound(context.Background(), h.db, slug, sub, t0.AddDate(0, 0, 8), rr, true); err != nil {
		t.Fatal(err)
	}
	h.mustRound()
	if h.creates() != 0 || h.decision(2) != designmetrics.DecisionNothing {
		t.Errorf("creates %d, decision %q; the manual round must not be the basis", h.creates(), h.decision(2))
	}
}

// Classification: failing axis. Fails if one failing axis fails the run or is recorded as measured.
func TestFailingAxisIsNotMeasuredAndRunStaysGreen(t *testing.T) {
	h := newHarness(t, "")
	h.amp.err = errBoom
	h.mustRound()
	var label string
	if err := h.db.QueryRow(`SELECT label FROM scores WHERE name = 'design.axis.status' AND dimension = 'change_amp'`).Scan(&label); err != nil {
		t.Fatal(err)
	}
	if label != string(designmetrics.StatusNotMeasured) {
		t.Errorf("status = %q, want niet gemeten", label)
	}
}

// Classification: config. Fails if a typo in [design_metrics] does not fail the run, or fails the
// repo load that other jobs share.
func TestConfigTypoFailsRun(t *testing.T) {
	h := newHarness(t, "\n[design_metrics]\nthreshhold = 0.3\n")
	if _, err := repoconfig.Load(h.repo.Dir); err != nil {
		t.Errorf("repoconfig.Load = %v, want it to ignore [design_metrics]", err)
	}
	if _, err := lhconfig.Load(filepath.Join(h.repo.Dir, "lighthouse.toml")); err != nil {
		t.Errorf("config.Load = %v, want it to ignore [design_metrics]", err)
	}
	err := h.round()
	if err == nil || !strings.Contains(err.Error(), "threshhold") {
		t.Fatalf("Run = %v, want an error naming threshhold", err)
	}
	if h.count("design.round.tree") != 0 {
		t.Error("a round with a bad config wrote records")
	}
}

// Classification: forge write. Fails if an update of the open issue drops the ratchet line of an
// earlier proposal, which would propose the ratchet again.
func TestUpdateKeepsRatchetLine(t *testing.T) {
	h := newHarness(t, "")
	for range 4 {
		h.mustRound()
	}
	h.hot.head = 3000
	h.mustRound()
	mustContain(t, h.issueBody(), `<!-- lighthouse: {"ratchet_proposed":"hotspots"} -->`, "3000")
}

func TestStableSpanCountsMonthsForChangeAmp(t *testing.T) {
	if got := stableSpan((designmetrics.ChangeAmp{}).Name(), 4); got != "4 maanden" {
		t.Errorf("change_amp: %q, want 4 maanden", got)
	}
	if got := stableSpan((designmetrics.Hotspots{}).Name(), 4); got != "4 ronden" {
		t.Errorf("hotspots: %q, want 4 ronden", got)
	}
}

// Classification: forge write. Fails if a ratio jump is printed without decimals (0,041 as 0), or
// if duplication and hotspots jumping in one round give two issues or lose a heading.
func TestDuplicationJumpMakesOneIssueWithOtherAxis(t *testing.T) {
	h := newHarness(t, "")
	h.withDuplication()
	h.dup.head = 0.05
	h.mustRound()
	h.dup.head = 0.091
	h.hot.head = 2000
	h.mustRound()
	if h.creates() != 1 {
		t.Fatalf("created %d issues, want 1", h.creates())
	}
	body := h.issueBody()
	mustContain(t, body, "## duplication", "## hotspots", "- Kopwaarde: 0,091", "- Basis: 0,05", "- Verschil: +0,041")
	if strings.Contains(body, "- Verschil: 0\n") || strings.Contains(body, "- Verschil: +0\n") {
		t.Errorf("a ratio difference lost its decimals: %q", body)
	}
}

// Classification: forge write. Fails if a stable duplication axis gets no ratchet line, gets it
// twice, or gets it again after the issue closed; or if it counts months instead of rounds.
func TestDuplicationStableGetsRatchetProposalOnce(t *testing.T) {
	h := newHarness(t, "")
	h.withDuplication()
	for range 4 {
		h.mustRound()
	}
	marker := `<!-- lighthouse: {"ratchet_proposed":"duplication"} -->`
	if h.creates() != 1 {
		t.Fatalf("created %d issues after four stable rounds, want 1", h.creates())
	}
	if n := strings.Count(h.issueBody(), marker); n != 1 {
		t.Errorf("duplication ratchet lines = %d, want 1", n)
	}
	mustContain(t, h.issueBody(), "## duplication: stabiel", "4 ronden")
	h.mustRound()
	if h.creates() != 1 {
		t.Errorf("round 5 created %d issues, want 1", h.creates())
	}
	for _, it := range h.srv.Issues {
		it["state"], it["closed_at"] = "closed", "2027-01-05T05:00:00Z"
	}
	h.mustRound()
	if h.creates() != 1 || h.decision(6) != designmetrics.DecisionNothing {
		t.Errorf("round 6: creates %d, decision %q; want no proposal after the issue closed", h.creates(), h.decision(6))
	}
}

// Classification: failing axis. Fails if a failing duplication axis fails the run, is recorded as
// measured, or takes the other axes down with it.
func TestDuplicationFailureIsNotMeasured(t *testing.T) {
	h := newHarness(t, "")
	h.withDuplication()
	h.dup.err = errBoom
	h.mustRound()
	status := func(axis string) string {
		var label string
		if err := h.db.QueryRow(`SELECT label FROM scores WHERE name = 'design.axis.status' AND dimension = ?`, axis).Scan(&label); err != nil {
			t.Fatal(err)
		}
		return label
	}
	if got := status("duplication"); got != string(designmetrics.StatusNotMeasured) {
		t.Errorf("duplication status = %q, want niet gemeten", got)
	}
	if got := status("hotspots"); got != string(designmetrics.StatusMeasured) {
		t.Errorf("hotspots status = %q, want gemeten", got)
	}
	if h.count("design.duplication.ratio") != 0 || h.count("design.hotspots.top10") != 1 {
		t.Error("records of the failing or the other axis are wrong")
	}
}

// Classification: storage. Fails if a job round does not store the duplication ratio under a
// scheduled subject with a date.
func TestDuplicationRoundStoredWithDate(t *testing.T) {
	h := newHarness(t, "")
	h.withDuplication()
	h.mustRound()
	var kind, at string
	if err := h.db.QueryRow(`SELECT subject_kind, recorded_at FROM scores WHERE name = 'design.duplication.ratio'`).Scan(&kind, &at); err != nil {
		t.Fatal(err)
	}
	if kind == "cli_run" || at == "" {
		t.Errorf("kind %q, recorded_at %q; want a scheduled subject with a date", kind, at)
	}
}
