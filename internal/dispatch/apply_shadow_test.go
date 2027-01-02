package dispatch

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// shadowRow is one decision.shadow score as the database holds it.
type shadowRow struct {
	Subject, Label, Dimension, Source, SourceID, Annotator, Kind string
}

// shadowScores is every decision.shadow score in h.
func shadowScores(t *testing.T, h *harness) []shadowRow {
	t.Helper()
	rs, err := h.db.Query(`SELECT subject_id, label, dimension, source, source_id, annotator_kind, subject_kind
		FROM scores WHERE name = 'decision.shadow' ORDER BY id`)
	if err != nil {
		t.Fatalf("query scores: %v", err)
	}
	defer func() { _ = rs.Close() }()
	var out []shadowRow
	for rs.Next() {
		var r shadowRow
		if err := rs.Scan(&r.Subject, &r.Label, &r.Dimension, &r.Source, &r.SourceID, &r.Annotator, &r.Kind); err != nil {
			t.Fatalf("scan: %v", err)
		}
		out = append(out, r)
	}
	return out
}

// mergeYesPush is the merge pusher's start after a human yes to the merge Question, whose asking
// record held the advice.
func mergeYesPush(advice string) Action {
	a := pushAction()
	a.Trigger, a.TriggerKey, a.Branch = triggerDecision, "decision:workflow-merge:pr:12@abc123", "issue-7-x"
	a.Decision = humanMerge(decision.AnswerYes)
	a.Decision.Advice = advice
	return a
}

// A human yes that opens the executing row writes one score on that row: the advice of the asking
// row as label, the point as dimension, the fixed source and the key of the subject and point.
// Red when push writes no shadow score, one on another subject, or another label, dimension,
// source, source_id, annotator or subject kind.
func TestShadowRecordOnExecutingRow(t *testing.T) {
	t.Parallel()
	h, _ := pushHarness(t)
	if _, err := Apply(context.Background(), h.env, []Action{mergeYesPush(decision.AnswerNo)}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	rows := h.history(t)
	if len(rows) != 1 {
		t.Fatalf("rows %+v, want the one executing row", rows)
	}
	id := strconv.FormatInt(rows[0].ID, 10)
	want := shadowRow{Subject: id, Label: "no", Dimension: "workflow-merge", Source: "lighthouse",
		SourceID: applyRepo + ":" + id + ":decision.shadow:workflow-merge", Annotator: "AGENT", Kind: "run"}
	if got := shadowScores(t, h); len(got) != 1 || got[0] != want {
		t.Errorf("scores %+v, want [%+v]", got, want)
	}
}

// A human no that opens no executing row (the classifier's no on a push Question, answered by a
// Herstel) writes its score on the asking row. Red when refuseFlow writes none, or on the
// pushanswer row instead of the asking one.
func TestShadowRecordOnAskingRowForNo(t *testing.T) {
	t.Parallel()
	h, _ := pushHarness(t)
	asking := h.seed(t, 7, "", "push:50", runs.Question)
	originLacks(h)
	var read []AnswerInput
	h.env.ClassifyAnswer = classifierFake(VerdictNo, nil, &read)
	a := pushRecoverAction()
	a.AnswerText, a.Asked, a.QuestionURL, a.AskingRunID = "nee, de pin klopt niet", humanAsked(), questionURL, asking
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	got := shadowScores(t, h)
	if len(got) != 1 || got[0].Subject != strconv.FormatInt(asking, 10) || got[0].Label != "no" || got[0].Dimension != "workflow-push" {
		t.Errorf("scores %+v, want one no on asking row %d, dimension workflow-push", got, asking)
	}
}

// An advice of "" (the machine said nothing) writes no score, however the human decided. Red when
// recordShadow writes a score for an empty advice.
func TestNoShadowRecordWithoutAdvice(t *testing.T) {
	t.Parallel()
	h, _ := pushHarness(t)
	if _, err := Apply(context.Background(), h.env, []Action{mergeYesPush("")}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := shadowScores(t, h); len(got) != 0 || strings.Contains(h.out.String(), "not recorded") {
		t.Errorf("scores %+v, log %q, want none and no failed write", got, h.out.String())
	}
}

// A decision of a machine (not a human) has no shadow verdict: the machine decided itself. Red
// when shadowOf drops its check of the decider.
func TestNoShadowRecordForMachineDecision(t *testing.T) {
	t.Parallel()
	h, _ := pushHarness(t)
	a := mergeYesPush(decision.AnswerNo)
	a.Decision.Decider = decision.KindRule
	if _, err := Apply(context.Background(), h.env, []Action{a}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if got := shadowScores(t, h); len(got) != 0 {
		t.Errorf("scores %+v, want none", got)
	}
}

// A score the database refuses (an advice outside the registered labels) is one log line: the
// action is done, its row open and the pusher started. Red when apply returns or logs nothing of
// the failure, or recordShadow stops the claim.
func TestShadowRecordErrorBlocksNothing(t *testing.T) {
	t.Parallel()
	h, specs := pushHarness(t)
	if _, err := Apply(context.Background(), h.env, []Action{mergeYesPush("maybe")}); err != nil {
		t.Fatalf("Apply: %v, want the action done", err)
	}
	if rows := h.history(t); len(rows) != 1 || !rows[0].Open || len(*specs) != 1 {
		t.Errorf("rows %+v, specs %d; want one open row and the pusher started", rows, len(*specs))
	}
	if got := shadowScores(t, h); len(got) != 0 {
		t.Errorf("scores %+v, want none", got)
	}
	if out := h.out.String(); !strings.Contains(out, "decision.shadow not recorded") {
		t.Errorf("log %q, want a decision.shadow not recorded line", out)
	}
}

// A human no on the merge Question carries the id of the row that asked (row 6 of the fixture),
// whatever it plans: a fix-pr start and a Returned alike. Red when answerDecision drops the id.
func TestMergeQuestionNoCarriesAskingRow(t *testing.T) {
	t.Parallel()
	if a := only(t, Decide(mergeQuestionInput(t, mergeNoAnswer))); a.AskingRunID != 6 {
		t.Errorf("fix-pr start: AskingRunID = %d, want 6", a.AskingRunID)
	}
	in := mergeQuestionInput(t, mergeNoAnswer)
	addRows(&in, fixRows("fixpr:12:abc123")...)
	if a := only(t, Decide(in)); a.Kind != KindReturn || a.AskingRunID != 6 {
		t.Errorf("return: %s AskingRunID = %d, want a return carrying 6", a.Kind, a.AskingRunID)
	}
}

// The other sites that execute a human decision write their score too: the fix-pr start of a no
// (on the new row), the decision row of a decisions-change yes (on the new row) and the Returned
// of a no that starts nothing (on the asking row). Red when start, claimDecision or applyReturn
// drops the call, or a subject is another row.
func TestShadowRecordOnOtherSites(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	asking := h.seed(t, 7, "", "push:50", runs.Question)
	ret := Action{Kind: KindReturn, Repo: applyRepo, Issue: 7, Reason: "reason_decision_no", ReasonArg: mergeNoReason,
		Language: "nl", Decision: humanMerge(decision.AnswerNo), AskingRunID: asking}
	claim := claimAction()
	claim.Decision.Advice = decision.AnswerNo
	if _, err := Apply(ctx, h.env, []Action{ret, claim}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	got := shadowScores(t, h)
	if len(got) != 2 || got[0].Subject != strconv.FormatInt(asking, 10) || got[0].Dimension != "workflow-merge" ||
		got[1].Dimension != "decisions-change" || got[1].Subject == got[0].Subject {
		t.Errorf("scores %+v, want the Returned on asking row %d and the claim on its own row", got, asking)
	}
	h2 := newHarness(t)
	if _, err := Apply(ctx, h2.env, []Action{noFixAction()}); err != nil {
		t.Fatalf("Apply fix-pr start: %v", err)
	}
	rows := h2.history(t)
	if got := shadowScores(t, h2); len(rows) != 1 || len(got) != 1 || got[0].Subject != strconv.FormatInt(rows[0].ID, 10) {
		t.Errorf("scores %+v on rows %+v, want one on the fix-pr row", got, rows)
	}
}

// A permit the classifier reads writes the score on the pusher's row. Red when permitFlow drops
// the call.
func TestShadowRecordOnClassifierPermit(t *testing.T) {
	t.Parallel()
	h, _ := pushHarness(t)
	if _, err := Apply(context.Background(), h.env, []Action{permitRecover(h)}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	rows, got := h.history(t), shadowScores(t, h)
	if len(rows) != 1 || len(got) != 1 || got[0].Subject != strconv.FormatInt(rows[0].ID, 10) || got[0].Label != "no" {
		t.Errorf("scores %+v on rows %+v, want one no on the pusher row", got, rows)
	}
}
