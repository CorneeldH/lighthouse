package designmetrics

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	lhconfig "github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/designmetrics"
	"github.com/CorneeldH/lighthouse/internal/designmetrics/designmetricstest"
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
	if h.count("design.hotspots.top10") != 1 || h.count(nameRoundTree) != 1 {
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
				t.Errorf(fmtWantNothing, h.creates(), h.decision(2))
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
		t.Fatalf(fmtCreatedOne, h.creates())
	}
	mustContain(t, h.issueBody(), "hotspots", "change_amp", "2000", "1000", "+1000", month11, "internal/a.go 900",
		"onderzoeken", "aanvaarden als nieuwe stand", textRatchet)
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
		t.Errorf(fmtCreatedOne, h.creates())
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
		t.Fatalf(fmtCreatedAfterFour, h.creates())
	}
	marker := `<!-- lighthouse: {"ratchet_proposed":"hotspots"} -->`
	mustContain(t, h.issueBody(), marker, textRatchet)
	h.mustRound()
	if h.creates() != 1 || h.decision(5) != designmetrics.DecisionNothing {
		t.Errorf("round 5: creates %d, decision %q; want no new proposal", h.creates(), h.decision(5))
	}
	noProposalAfterClose(t, h)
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
	if h.count(nameRoundTree) != 0 {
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
	if got := stableSpan((designmetrics.Hotspots{}).Name(), 4); got != textFourRounds {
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
		t.Fatalf(fmtCreatedOne, h.creates())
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
		t.Fatalf(fmtCreatedAfterFour, h.creates())
	}
	if n := strings.Count(h.issueBody(), marker); n != 1 {
		t.Errorf("duplication ratchet lines = %d, want 1", n)
	}
	mustContain(t, h.issueBody(), "## duplication: stabiel", textFourRounds)
	h.mustRound()
	if h.creates() != 1 {
		t.Errorf("round 5 created %d issues, want 1", h.creates())
	}
	noProposalAfterClose(t, h)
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

const (
	importsMarker       = `<!-- lighthouse: {"ratchet_proposed":"imports"} -->`
	importsHeading      = "## imports"
	importsSection      = importsHeading + "\n"
	textRatchet         = "ratel maken"
	textFourRounds      = "4 ronden"
	nameViolations      = "design.imports.violations"
	nameRoundTree       = "design.round.tree"
	fmtWantNothing      = "creates %d, decision %q; want none and niets"
	fmtCreatedOne       = "created %d issues, want 1"
	fmtCreatedAfterFour = "created %d issues after four stable rounds, want 1"
	importsMinDelta2    = "\n[design_metrics.min_delta]\nimports = 2\n"
)

// Classification: forge write over the real imports axis. Fails if a jump of at least min_delta
// in either direction gives no issue or two, if a base of 0 is held to the relative threshold, or
// if the body lacks the counts, the difference or the violation lines.
func TestImportsJumpMakesOneIssue(t *testing.T) {
	for name, tt := range map[string]struct {
		base, cur, of int
		diff          string
	}{
		"up from zero": {0, 2, 2, "- Verschil: +2\n"},
		"down":         {5, 2, 5, "- Verschil: -3\n"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, designmetricstest.ContractToml+importsMinDelta2)
			h.withImports()
			h.violations(tt.base, tt.of)
			h.mustRound()
			h.violations(tt.cur, tt.of)
			h.mustRound()
			if h.creates() != 1 || h.decision(2) != designmetrics.DecisionPublished {
				t.Fatalf("creates %d, decision %q; want one published issue", h.creates(), h.decision(2))
			}
			mustContain(t, h.issueBody(), importsSection, fmt.Sprintf("- Kopwaarde: %d\n- Basis: %d\n%s", tt.cur, tt.base, tt.diff),
				designmetricstest.StoreForgeContract+": "+itoa(tt.cur),
				"internal/store/s0.go:3 → internal/forge", "onderzoeken")
		})
	}
}

// Classification: threshold over the real imports axis. Fails if a change of fewer violations
// than min_delta.imports stands out, also when the relative shift is large or the base is 0.
func TestImportsBelowMinDeltaNoIssue(t *testing.T) {
	for name, tt := range map[string]struct{ base, cur int }{
		"one extra":                       {3, 4},
		"one from zero":                   {0, 1},
		"over min_delta, under threshold": {20, 23},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, designmetricstest.ContractToml+importsMinDelta2)
			h.withImports()
			h.violations(tt.base, 23)
			h.mustRound()
			h.violations(tt.cur, 23)
			h.mustRound()
			if h.creates() != 0 || h.decision(2) != designmetrics.DecisionNothing {
				t.Errorf(fmtWantNothing, h.creates(), h.decision(2))
			}
			if h.count(nameViolations) != 2 {
				t.Errorf("violations records = %d, want one per round", h.count(nameViolations))
			}
		})
	}
}

// Classification: no contracts. Fails if a repo without contracts stores a count of 0, gets an
// issue or a ratchet proposal for imports, or the report shows a number instead of geen contracten.
func TestImportsNoContractsNoIssueNoZeroRecord(t *testing.T) {
	h := newHarness(t, "")
	h.withImports()
	h.violations(3, 3)
	h.mustRound()
	h.mustRound()
	if h.creates() != 0 || h.decision(2) != designmetrics.DecisionNothing {
		t.Errorf(fmtWantNothing, h.creates(), h.decision(2))
	}
	if n := h.count(nameViolations); n != 0 {
		t.Errorf("violations records = %d, want 0", n)
	}
	var n int
	if err := h.db.QueryRow(`SELECT count(*) FROM scores WHERE name = 'design.axis.status' AND dimension = 'imports' AND label = ?`,
		string(designmetrics.StatusNoContracts)).Scan(&n); err != nil || n != 2 {
		t.Errorf("geen contracten status records = %d (%v), want 2", n, err)
	}
	hist, err := designmetrics.ReadHistory(context.Background(), h.db, slug, 20)
	if err != nil {
		t.Fatal(err)
	}
	if got := designmetrics.FormatReportAxis(hist, nil, designmetrics.Config{}, "imports"); !strings.HasSuffix(got, "importlagen       geen contracten\n") {
		t.Errorf("report = %q, want importlagen geen contracten", got)
	}
	h.mustRound()
	h.mustRound()
	if strings.Contains(h.issueBody(), importsMarker) {
		t.Errorf("an axis without contracts got a ratchet proposal: %q", h.issueBody())
	}
}

// Classification: forge write. Fails if four axes standing out in one round give more than one
// issue, or the issue loses one of their headings (AC 5).
func TestAllFourAxesOneIssue(t *testing.T) {
	h := newHarness(t, designmetricstest.ContractToml)
	h.withAllAxes()
	h.violations(0, 3)
	h.dup.head = 0.05
	twoJumpsWith(h, func() {
		h.violations(3, 3)
		h.dup.head = 0.09
	})
	if h.creates() != 1 {
		t.Fatalf(fmtCreatedOne, h.creates())
	}
	mustContain(t, h.issueBody(), "## duplication\n", importsSection, "## change_amp ("+month11+")\n", "## hotspots\n")
}

// twoJumpsWith runs twoJumps with between the two rounds also change.
func twoJumpsWith(h *harness, change func()) {
	h.hot.head = 1000
	h.amp.months = map[string]float64{month10: 10, month09: 10}
	h.mustRound()
	change()
	h.hot.head = 2000
	h.amp.months = map[string]float64{month11: 30, month10: 10}
	h.mustRound()
}

// Classification: config. Fails if a broken contract does not fail the run, writes records, or
// breaks the repo and config load that the tick shares with other jobs.
func TestImportsContractConfigErrorFailsOnlyThisRun(t *testing.T) {
	for name, tt := range map[string]struct{ toml, key string }{
		"unknown kind":   {"\n[[design_metrics.contracts]]\nname = \"x\"\nkind = \"layered\"\nlayers = [\"a\"]\n", "contracts[0].kind"},
		"duplicate name": {designmetricstest.ContractToml + designmetricstest.ContractToml, "contracts[1].name"},
		"empty list":     {"\n[[design_metrics.contracts]]\nname = \"x\"\nkind = \"forbidden\"\nfrom = []\nto = [\"b\"]\n", "contracts[0].from"},
		"unknown key":    {"\n[[design_metrics.contracts]]\nname = \"x\"\nkind = \"layers\"\nlayers = [\"a\"]\nlagen = [\"b\"]\n", "lagen"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, tt.toml)
			h.withImports()
			if _, err := repoconfig.Load(h.repo.Dir); err != nil {
				t.Errorf("repoconfig.Load = %v, want it to ignore [design_metrics]", err)
			}
			if _, err := lhconfig.Load(filepath.Join(h.repo.Dir, "lighthouse.toml")); err != nil {
				t.Errorf("config.Load = %v, want it to ignore [design_metrics]", err)
			}
			err := h.round()
			if err == nil || !strings.Contains(err.Error(), tt.key) {
				t.Fatalf("Run = %v, want an error naming %s", err, tt.key)
			}
			if h.count(nameRoundTree) != 0 || h.creates() != 0 {
				t.Error("a round with a broken contract wrote records or an issue")
			}
		})
	}
}

// Classification: forge write over the real imports axis. Fails if a stable violation count gets
// no ratchet proposal, gets it twice, or gets it again after the issue closed.
func TestImportsStableRatchetOnce(t *testing.T) {
	h := newHarness(t, designmetricstest.ContractToml)
	h.withImports()
	h.violations(2, 2)
	for range 4 {
		h.mustRound()
	}
	if h.creates() != 1 {
		t.Fatalf(fmtCreatedAfterFour, h.creates())
	}
	if n := strings.Count(h.issueBody(), importsMarker); n != 1 {
		t.Errorf("imports ratchet lines = %d, want 1", n)
	}
	mustContain(t, h.issueBody(), importsHeading+": stabiel", textFourRounds, textRatchet)
	h.mustRound()
	if n := strings.Count(h.issueBody(), importsMarker); h.creates() != 1 || n != 1 {
		t.Errorf("round 5: creates %d, ratchet lines %d; want no new proposal", h.creates(), n)
	}
	noProposalAfterClose(t, h)
}

// noProposalAfterClose closes every issue on the fake forge and runs round 6, which must propose
// nothing again.
func noProposalAfterClose(t *testing.T, h *harness) {
	t.Helper()
	for _, it := range h.srv.Issues {
		it["state"], it["closed_at"] = "closed", "2027-01-05T05:00:00Z"
	}
	h.mustRound()
	if h.creates() != 1 || h.decision(6) != designmetrics.DecisionNothing {
		t.Errorf("round 6: creates %d, decision %q; want no proposal after the issue closed", h.creates(), h.decision(6))
	}
}
