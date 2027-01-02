package report

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
)

func coverage(t *testing.T, db *sql.DB, repo string) CoverageReport {
	t.Helper()
	r, err := Coverage(context.Background(), load(t, db), db, repo)
	if err != nil {
		t.Fatalf("Coverage: %v", err)
	}
	return r
}

func lineOf(t *testing.T, r CoverageReport, key string) CoverageLine {
	t.Helper()
	for _, l := range r.Lines {
		if l.Key == key {
			return l
		}
	}
	t.Fatalf("no coverage line %q", key)
	return CoverageLine{}
}

func wantCount(t *testing.T, r CoverageReport, key string, n int) {
	t.Helper()
	l := lineOf(t, r, key)
	if l.Count == nil || *l.Count != n {
		got := "nil"
		if l.Count != nil {
			got = fmt.Sprint(*l.Count)
		}
		t.Errorf("%s count = %s; want %d", key, got, n)
	}
	if l.Reason == "" {
		t.Errorf("%s has no reason", key)
	}
}

// addUnlinkedSession inserts an ended session of repo without a trajectory.
func (f *fixture) addUnlinkedSession(repo, reason string) int64 {
	f.t.Helper()
	return f.exec(`INSERT INTO sessions (source, source_id, recorded_at, repo, harness, session_key,
		transcript_path, unlinked_reason, started_at, ended_at)
		VALUES ('transcript', ?, ?, ?, 'claude-code', ?, '/t.jsonl', ?, ?, ?)`,
		f.sourceID(), stampOf(t0), repo, f.sourceID(), reason, stampOf(t0), stampOf(at(5)))
}

// addOpenSession inserts a linked session of tid that has not ended.
func (f *fixture) addOpenSession(tid int64) {
	f.t.Helper()
	id := f.addSession(tid, "claude-code", "standard", t0, at(5))
	f.exec(`UPDATE sessions SET ended_at = NULL WHERE id = ?`, id)
}

func TestCoverageCountsUnlinkedSessionsPerReason(t *testing.T) {
	db, f := newFixture(t)
	f.addUnlinkedSession("o/a", "main_only")
	f.addUnlinkedSession("o/a", "main_only")
	f.addUnlinkedSession("o/a", "no_issue_number")
	f.addUnlinkedSession("o/b", "no_issue_branch")
	tid := f.addTrajectory("o/a", 1)
	f.addSession(tid, "claude-code", "standard", t0, at(5))

	all := coverage(t, db, "")
	wantCount(t, all, "sessions_unlinked_main_only", 2)
	wantCount(t, all, "sessions_unlinked_no_issue_branch", 1)
	wantCount(t, all, "sessions_unlinked_no_issue_number", 1)

	a := coverage(t, db, "o/a")
	wantCount(t, a, "sessions_unlinked_no_issue_branch", 0)
	wantCount(t, a, "sessions_unlinked_main_only", 2)
}

// addUnlinkedReviewWhy inserts an unlinked review run with the given reason.
func (f *fixture) addUnlinkedReviewWhy(component, reason string) {
	f.t.Helper()
	f.addUnlinkedReview(component, t0)
	f.exec(`UPDATE review_runs SET unlinked_reason = ? WHERE id = (SELECT max(id) FROM review_runs)`, reason)
}

func TestCoverageUnlinkedReviewRunsPerReason(t *testing.T) {
	db, f := newFixture(t)
	f.addUnlinkedReviewWhy("plan_review", "no_trajectory")
	f.addUnlinkedReviewWhy("spec_review", "no_trajectory")
	f.addUnlinkedReviewWhy("plan_review", "no_issue")
	f.addUnlinkedReviewWhy("plan_review", "issue_conflict")
	f.addUnlinkedReviewWhy("plan_review", "no_repo")
	tid := f.addTrajectory("o/a", 1, withPlan(3))
	f.addReview(tid, "plan_review", t0, 0)

	r := coverage(t, db, "")
	wantCount(t, r, "review_runs_unlinked_no_trajectory", 2)
	wantCount(t, r, "review_runs_unlinked_no_issue", 1)
	wantCount(t, r, "review_runs_unlinked_issue_conflict", 1)
	wantCount(t, r, "review_runs_unlinked_no_repo", 1)
	wantCount(t, r, "review_runs_unlinked_no_repos", 0)
	for _, l := range r.Lines {
		if l.Key == "review_runs_unlinked" {
			t.Error("the old key review_runs_unlinked still exists")
		}
	}
	// review_runs stores no repo: a repo filter cannot narrow the lines, and
	// every note warns about the group without; under a filter it also says so.
	a := coverage(t, db, "o/a")
	for _, rs := range reviewRunUnlinkedReasons {
		key := "review_runs_unlinked_" + rs.value
		l := lineOf(t, a, key)
		if !strings.Contains(l.Note, noteReviewRunsNoRepo) || !strings.Contains(l.Note, noteReviewRunsPollute) {
			t.Errorf("%s note under a repo filter = %q", key, l.Note)
		}
	}
	wantCount(t, a, "review_runs_unlinked_no_trajectory", 2)
	for _, l := range r.Lines {
		if !strings.HasPrefix(l.Key, "review_runs_unlinked_") {
			continue
		}
		if l.Note != noteReviewRunsPollute {
			t.Errorf("%s note without a repo filter = %q, want %q", l.Key, l.Note, noteReviewRunsPollute)
		}
	}
	wantReason := "review records not re-derived since the migration (run lighthouse review-index)"
	if got := lineOf(t, r, "review_runs_unlinked_no_trajectory").Reason; !strings.Contains(got, wantReason) {
		t.Errorf("no_trajectory reason = %q, want it to contain %q", got, wantReason)
	}
}

func TestCoverageListsEveryReviewRunReasonEvenAtZero(t *testing.T) {
	db, _ := newFixture(t)
	r := coverage(t, db, "")
	for _, want := range []string{"no_trajectory", "no_repos", "no_repo", "no_issue", "issue_conflict"} {
		wantCount(t, r, "review_runs_unlinked_"+want, 0)
	}
}

func TestCoverageBeforeCohortPerComponent(t *testing.T) {
	db, f := newFixture(t)
	reviewed := f.addTrajectory("o/a", 1, withPlan(3), createdAt(at(100)))
	f.addReview(reviewed, "plan_review", at(100), 0)
	f.addTrajectory("o/a", 2, withPlan(3), createdAt(at(10)))  // before both cohorts
	f.addTrajectory("o/a", 3, withPlan(3), createdAt(at(200))) // without plan review; spec has no cohort
	f.addTrajectory("o/a", 4, createdAt(at(10)))               // no plan: outside the population

	r := coverage(t, db, "")
	wantCount(t, r, "before_cohort_plan_review", 1)
	wantCount(t, r, "before_cohort_spec_review", 3)

	c := Components(load(t, db), Filter{})
	for _, comp := range []string{"plan_review", "spec_review"} {
		want := blockOf(t, c, comp).Outside.BeforeCohort
		if got := *lineOf(t, r, "before_cohort_"+comp).Count; got != want {
			t.Errorf("before_cohort_%s = %d; Components says %d", comp, got, want)
		}
	}
}

func TestCoverageUnpricedAndNoUsage(t *testing.T) {
	db, f := newFixture(t)
	cost := 1.5
	priced := f.addTrajectory("o/a", 1)
	run := f.addRun(priced, "standard", t0, at(5))
	f.addSetup(ofRun(run), "sdd", "m", "claude-code")
	f.addUsage(ofRun(run), "m", 10, &cost, "estimate")

	unpriced := f.addTrajectory("o/a", 2)
	run2 := f.addRun(unpriced, "standard", t0, at(5))
	f.addUsage(ofRun(run2), "m", 10, &cost, "estimate")
	f.addUsage(ofRun(run2), "other", 10, nil, "")

	f.addTrajectory("o/a", 3) // nothing at all

	r := coverage(t, db, "")
	wantCount(t, r, "no_setup", 2)
	wantCount(t, r, "no_usage", 1)
	wantCount(t, r, "unpriced_usage", 1)
}

func TestCoverageMissingTraitsPerKind(t *testing.T) {
	db, f := newFixture(t)
	big, small := 900, 10
	full := f.addTrajectory("o/a", 1, withRoute("2"), withArea("ui"))
	f.addRecovery(full, 10, "none", t0, &small)
	noArea := f.addTrajectory("o/a", 2, withRoute("1"))
	f.addRecovery(noArea, 11, "none", t0, nil)
	f.addRecovery(noArea, 12, "none", t0, &small) // one unmeasured PR: size unknown
	noRoute := f.addTrajectory("o/a", 3, withArea("ui"))
	f.addRecovery(noRoute, 13, "none", t0, nil)
	f.addRecovery(noRoute, 14, "none", t0, &big) // above the threshold: size known
	f.addTrajectory("o/b", 4)

	r := coverage(t, db, "")
	wantCount(t, r, "no_route", 2)
	wantCount(t, r, "no_area", 2)
	wantCount(t, r, "no_pr_size", 2)

	a := coverage(t, db, "o/a")
	wantCount(t, a, "no_route", 1)
	wantCount(t, a, "no_pr_size", 1)
}

func TestCoverageOutsideOutcomeReasons(t *testing.T) {
	db, f := newFixture(t)
	closed := f.addTrajectory("o/a", 1)
	f.addRecovery(closed, 10, "none", t0, nil)
	running := f.addTrajectory("o/a", 2)
	f.addRecovery(running, 11, "none", t0, nil)
	f.addRecovery(running, 12, "open", at(10), nil)
	f.addTrajectory("o/a", 3) // no recovery measurement

	sdd := f.addTrajectory("o/a", 4)
	r1 := f.addRun(sdd, "standard", t0, at(5))
	f.addSetup(ofRun(r1), "sdd", "m", "claude-code")
	mixed := f.addTrajectory("o/a", 5)
	r2 := f.addRun(mixed, "standard", t0, at(5))
	r3 := f.addRun(mixed, "standard", t0, at(5))
	f.addSetup(ofRun(r2), "sdd", "m", "claude-code")
	f.addSetup(ofRun(r3), "native", "m", "claude-code")

	r := coverage(t, db, "")
	wantCount(t, r, "running", 1)
	wantCount(t, r, "no_recovery_measurement", 3)
	wantCount(t, r, "no_lane", 3)
	wantCount(t, r, "mixed_lane", 1)

	lane := blockOf(t, Components(load(t, db), Filter{}), "lane").Outside
	if *lineOf(t, r, "no_lane").Count != lane.NoLane || *lineOf(t, r, "mixed_lane").Count != lane.MixedLane {
		t.Errorf("lane lines differ from the lane block outside %+v", lane)
	}
}

func TestCoverageQuestionsUnlinkedOrOpen(t *testing.T) {
	db, f := newFixture(t)
	tid := f.addTrajectory("o/a", 1)
	f.addSession(tid, "claude-code", "standard", t0, at(5)) // closed and linked: collected
	f.addOpenSession(tid)
	f.addUnlinkedSession("o/a", "main_only")
	f.addUnlinkedSession("o/b", "main_only")

	wantCount(t, coverage(t, db, ""), "questions_unlinked_or_open", 3)
	wantCount(t, coverage(t, db, "o/a"), "questions_unlinked_or_open", 2)
}

func TestCoverageUnmeasuredLinesHaveNoCount(t *testing.T) {
	db, f := newFixture(t)
	f.addTrajectory("o/a", 1)
	r := coverage(t, db, "")
	for _, key := range []string{"task_review", "final_review", "test_gate",
		"review_costs", "harness_codex", "harness_opencode"} {
		l := lineOf(t, r, key)
		if l.Count != nil {
			t.Errorf("%s count = %d; want nil (not measured)", key, *l.Count)
		}
		if l.Note == "" || l.Reason == "" {
			t.Errorf("%s = %+v; want a reason and a note", key, l)
		}
	}
}

func TestCoveragePrReviewHasSource(t *testing.T) {
	db, f := newFixture(t)
	a := f.addTrajectory("o/a", 1)
	b := f.addTrajectory("o/b", 1)
	f.addFinding(a, prReviewName, "f1", sevHigh, decAdopted, prPath)
	f.addFinding(a, prReviewName, "f2", sevHigh, "", prPath)
	f.addFinding(b, prReviewName, "f1", sevHigh, decAdopted, prPath)
	f.addFinding(a, "plan_review", "k1", sevHigh, "", "/r.json")

	l := lineOf(t, coverage(t, db, ""), prReviewName)
	if l.Count == nil || *l.Count != 3 || strings.Contains(l.Reason, ReasonNoSource) {
		t.Errorf("pr_review = %+v; want a count of 3 and no no-source reason", l)
	}
	wantCount(t, coverage(t, db, "o/a"), prReviewName, 2)
}

func TestCoverageNotMigrated(t *testing.T) {
	db, f := newFixture(t)
	f.addUnlinkedSession("o/a", "main_only")
	if _, err := db.Exec(`DROP TABLE review_runs`); err != nil {
		t.Fatalf("drop: %v", err)
	}
	r := coverage(t, db, "")
	if !r.NotMigrated || len(r.Lines) != 1 {
		t.Fatalf("report = %+v; want NotMigrated with one line", r)
	}
	if l := r.Lines[0]; l.Key != "not_migrated" || l.Reason != "database not migrated" || l.Count != nil {
		t.Errorf("line = %+v; want not_migrated, database not migrated, no count", l)
	}
}

func TestCoverageTaskReviewShowsIndexedLedgerCount(t *testing.T) {
	db, f := newFixture(t)
	a := f.addTrajectory("o/a", 1)
	b := f.addTrajectory("o/b", 2)
	f.addFinding(a, "task_review", "k1", "minor", "", "/ledger.json")
	f.addFinding(a, "task_review", "k2", "major", "", "/ledger.json")
	f.addFinding(b, "task_review", "k3", "minor", "", "/ledger.json")
	f.addFinding(a, "plan_review", "k4", "minor", "", "/r.json")

	l := lineOf(t, coverage(t, db, ""), "task_review")
	if l.Count != nil || !strings.Contains(l.Note, "3 indexed ledger findings") {
		t.Errorf("task_review = %+v; want no count and 3 indexed ledger findings in the note", l)
	}
	l = lineOf(t, coverage(t, db, "o/a"), "task_review")
	if !strings.Contains(l.Note, "2 indexed ledger findings") {
		t.Errorf("task_review under o/a note = %q; want 2 indexed ledger findings", l.Note)
	}
}

func TestCoverageUngroupedModelAndHarness(t *testing.T) {
	db, f := newFixture(t)
	one := f.addTrajectory("o/a", 1)
	r1 := f.addRun(one, "standard", t0, at(5))
	f.addSetup(ofRun(r1), "", "m", "claude-code")
	two := f.addTrajectory("o/a", 2)
	f.addSession(two, "claude-code", "standard", t0, at(5))
	f.addSession(two, "codex", "standard", t0, at(5))
	f.addTrajectory("o/a", 3)

	r := coverage(t, db, "")
	wantCount(t, r, "no_model", 2)
	wantCount(t, r, "no_harness", 1)
	wantCount(t, r, "harness_mixed", 1)
}

// Red when an ended run without a setups row (its transcript never reached collect) is not
// counted, when an open run is, or when the repo filter does not narrow the line.
func TestCoverageRunsWithoutSetup(t *testing.T) {
	db, f := newFixture(t)
	a := f.addTrajectory("o/a", 1)
	withSetup := f.addRun(a, "standard", t0, at(5))
	f.addSetup(ofRun(withSetup), "sdd", "m", "claude-code")
	f.addRun(a, "standard", t0, at(5))
	open := f.addRun(a, "standard", t0, at(5))
	f.exec(`UPDATE runs SET ended_at = NULL, outcome = NULL WHERE id = ?`, open)
	f.addRun(f.addTrajectory("o/b", 2), "standard", t0, at(5))

	wantCount(t, coverage(t, db, ""), "runs_no_setup", 2)
	wantCount(t, coverage(t, db, "o/a"), "runs_no_setup", 1)
}

// Red when unpriced_usage does not say which models lack a price, or counts another repo's rows.
func TestCoverageUnpricedUsageNamesModels(t *testing.T) {
	db, f := newFixture(t)
	cost := 1.5
	run := f.addRun(f.addTrajectory("o/a", 1), "standard", t0, at(5))
	f.addUsage(ofRun(run), "m", 10, &cost, "estimate")
	f.addUsage(ofRun(run), "zeta", 10, nil, "")
	f.addUsage(ofRun(run), "alpha", 10, nil, "")
	run2 := f.addRun(f.addTrajectory("o/a", 2), "standard", t0, at(5))
	f.addUsage(ofRun(run2), "zeta", 10, nil, "")
	runB := f.addRun(f.addTrajectory("o/b", 3), "standard", t0, at(5))
	f.addUsage(ofRun(runB), "beta", 10, nil, "")

	if got := lineOf(t, coverage(t, db, "o/a"), "unpriced_usage").Note; got != "models without a price: alpha (1), zeta (2)" {
		t.Errorf("note = %q", got)
	}
	if got := lineOf(t, coverage(t, db, ""), "unpriced_usage").Note; got != "models without a price: alpha (1), beta (1), zeta (2)" {
		t.Errorf("note without filter = %q", got)
	}
}

// addAgentsviewSession inserts a session of harness read through agentsview: no trajectory.
func (f *fixture) addAgentsviewSession(repo, harness string) {
	f.t.Helper()
	f.exec(`INSERT INTO sessions (source, source_id, recorded_at, repo, harness, session_key,
		transcript_path, unlinked_reason, started_at, ended_at)
		VALUES ('agentsview', ?, ?, ?, ?, ?, '', 'harness_not_linked', ?, ?)`,
		f.sourceID(), stampOf(t0), repo, harness, f.sourceID(), stampOf(t0), stampOf(at(5)))
}

func (f *fixture) setStatus(repo, state string) {
	f.t.Helper()
	f.exec(`INSERT INTO source_status (repo, source, state, checked_at, detail) VALUES (?, 'agentsview', ?, ?, '')`,
		repo, state, stampOf(t0))
}

func wantNotMeasured(t *testing.T, r CoverageReport, key, reason string) {
	t.Helper()
	l := lineOf(t, r, key)
	if l.Count != nil {
		t.Errorf("%s count = %d; want nil (never 0)", key, *l.Count)
	}
	if !strings.Contains(l.Reason, reason) {
		t.Errorf("%s reason = %q; want it to contain %q", key, l.Reason, reason)
	}
}

func TestCoverageCodexFromStatusOK(t *testing.T) {
	db, f := newFixture(t)
	f.setStatus("o/a", "ok")
	f.addAgentsviewSession("o/a", "codex")
	f.addAgentsviewSession("o/a", "codex")
	f.addAgentsviewSession("o/a", "opencode")
	f.addAgentsviewSession("o/b", "codex")
	wantCount(t, coverage(t, db, "o/a"), "harness_codex", 2)
}

func TestCoverageCodexNotConfigured(t *testing.T) {
	db, f := newFixture(t)
	f.setStatus("o/a", "not_configured")
	wantNotMeasured(t, coverage(t, db, "o/a"), "harness_codex", "agentsview niet ingesteld")
}

func TestCoverageCodexNoStatusRow(t *testing.T) {
	db, f := newFixture(t)
	f.addAgentsviewSession("o/a", "codex")
	wantNotMeasured(t, coverage(t, db, "o/a"), "harness_codex", "onbekend")
	wantNotMeasured(t, coverage(t, db, ""), "harness_codex", "onbekend")
}

func TestCoverageCodexNoCodexSource(t *testing.T) {
	db, f := newFixture(t)
	f.setStatus("o/a", "no_codex_source")
	r := coverage(t, db, "o/a")
	wantNotMeasured(t, r, "harness_codex", "agentsview leest geen Codex")
	// agentsview itself answered: OpenCode is counted.
	f.addAgentsviewSession("o/a", "opencode")
	wantCount(t, coverage(t, db, "o/a"), "harness_opencode", 1)
}

func TestCoverageOpenCodeMirrors(t *testing.T) {
	db, f := newFixture(t)
	f.setStatus("o/a", "ok")
	f.addAgentsviewSession("o/a", "opencode")
	f.addAgentsviewSession("o/a", "codex")
	wantCount(t, coverage(t, db, "o/a"), "harness_opencode", 1)

	_, f2 := newFixture(t)
	f2.setStatus("o/a", "disabled")
	wantNotMeasured(t, coverage(t, f2.db, "o/a"), "harness_opencode", "agentsview staat uit")
}

func TestCoverageNoSourceStatusTable(t *testing.T) {
	db, f := newFixture(t)
	f.addAgentsviewSession("o/a", "codex")
	if _, err := db.Exec(`DROP TABLE source_status`); err != nil {
		t.Fatalf("drop: %v", err)
	}
	r := coverage(t, db, "")
	if r.NotMigrated {
		t.Fatal("a missing source_status table must not be NotMigrated")
	}
	wantNotMeasured(t, r, "harness_codex", "onbekend")
	wantNotMeasured(t, r, "harness_opencode", "onbekend")
}

func TestCoverageAllReposStatusRule(t *testing.T) {
	db, f := newFixture(t)
	f.setStatus("o/a", "ok")
	f.setStatus("o/b", "unreachable")
	f.addAgentsviewSession("o/a", "codex")
	f.addAgentsviewSession("o/b", "codex")
	r := coverage(t, db, "")
	wantNotMeasured(t, r, "harness_codex", "agentsview niet bereikbaar")
	wantCount(t, coverage(t, db, "o/a"), "harness_codex", 1)

	// A repo with sessions and no row makes the whole unknown.
	_, f2 := newFixture(t)
	f2.setStatus("o/a", "ok")
	f2.addAgentsviewSession("o/a", "codex")
	f2.addAgentsviewSession("o/c", "codex")
	wantNotMeasured(t, coverage(t, f2.db, ""), "harness_codex", "onbekend")

	_, f3 := newFixture(t)
	f3.setStatus("o/a", "ok")
	f3.setStatus("o/b", "ok")
	f3.addAgentsviewSession("o/a", "codex")
	f3.addAgentsviewSession("o/b", "codex")
	wantCount(t, coverage(t, f3.db, ""), "harness_codex", 2)
}

func TestCoverageUnlinkedHarnessReasonListed(t *testing.T) {
	db, f := newFixture(t)
	f.addAgentsviewSession("o/a", "codex")
	f.addAgentsviewSession("o/a", "opencode")
	f.addAgentsviewSession("o/b", "codex")
	wantCount(t, coverage(t, db, ""), "sessions_unlinked_harness_not_linked", 3)
	wantCount(t, coverage(t, db, "o/a"), "sessions_unlinked_harness_not_linked", 2)
}

// TestCoverageSessionWithoutChainSkill counts the OTel sessions on a trajectory without usage in
// any chain part; a session with a part, a transcript session and an unlinked one do not count.
func TestCoverageSessionWithoutChainSkill(t *testing.T) {
	db, f := newFixture(t)
	tid := f.addTrajectory("o/a", 1)
	plain := f.addSession(tid, "claude-code", "standard", t0, at(5))
	f.addPartUsage(ofSession(plain), "opus", "", 5, fp(0.1))
	parted := f.addSession(tid, "claude-code", "standard", t0, at(5))
	f.addPartUsage(ofSession(parted), "opus", "", 5, fp(0.1))
	f.addPartUsage(ofSession(parted), "opus", "spec_review", 5, fp(0.1))
	transcript := f.addSession(tid, "claude-code", "standard", t0, at(5))
	f.addUsage(ofSession(transcript), "opus", 5, fp(0.1), "estimate")
	other := f.addSession(f.addTrajectory("o/b", 2), "claude-code", "standard", t0, at(5))
	f.addPartUsage(ofSession(other), "opus", "", 5, fp(0.1))
	f.addPartUsage(ofSession(f.addUnlinkedSession("o/a", "no_issue_number")), "opus", "", 5, fp(0.1))

	all := coverage(t, db, "")
	wantCount(t, all, "sessions_no_chain_skill", 2)
	if got := lineOf(t, all, "sessions_no_chain_skill").Reason; got != "sessions counted at their trajectory without a chain part: no chain skill recorded in the session" {
		t.Errorf("reason = %q", got)
	}
	wantCount(t, coverage(t, db, "o/a"), "sessions_no_chain_skill", 1)
}

func TestCoverageReviewCostsMeasuredWithReviewUsage(t *testing.T) {
	db, f := newFixture(t)
	tid := f.addTrajectory("o/a", 1)
	codex := f.addSession(tid, "codex", "standard", t0, at(5))
	f.addPartUsage(ofSession(codex), "gpt-6.3-astra", "plan_review", 5, fp(0.1))
	f.addPartUsage(ofSession(codex), "gpt-6.3-astra", "spec_review", 5, fp(0.1))

	for _, repo := range []string{"", "o/a"} {
		l := lineOf(t, coverage(t, db, repo), "review_costs")
		if l.Count == nil || *l.Count != 2 || l.Note == NoteNotMeasured {
			t.Errorf("repo %q: review_costs = %+v; want a count of 2 and no not-measured note", repo, l)
		}
	}
	if l := lineOf(t, coverage(t, db, "o/b"), "review_costs"); l.Count != nil || l.Note != NoteNotMeasured {
		t.Errorf("other repo: review_costs = %+v; want not measured", l)
	}
}

func TestCoverageReviewCostsClaudeReviewRowStaysNotMeasured(t *testing.T) {
	db, f := newFixture(t)
	claude := f.addSession(f.addTrajectory("o/a", 1), "claude-code", "standard", t0, at(5))
	f.addPartUsage(ofSession(claude), "opus", "plan_review", 5, fp(0.1))
	wantNotMeasured(t, coverage(t, db, ""), "review_costs", "review costs: not recorded")
}

func TestCoverageReviewCostsNotMeasuredWithoutUsage(t *testing.T) {
	db, _ := newFixture(t)
	wantNotMeasured(t, coverage(t, db, ""), "review_costs", "review costs: not recorded")
}

func TestCoverageReviewCostsUnpricedRowStaysNotMeasured(t *testing.T) {
	db, f := newFixture(t)
	codex := f.addSession(f.addTrajectory("o/a", 1), "codex", "standard", t0, at(5))
	f.addPartUsage(ofSession(codex), "gpt-6.3-astra", "plan_review", 5, nil)
	wantNotMeasured(t, coverage(t, db, ""), "review_costs", "review costs: not recorded")
}
