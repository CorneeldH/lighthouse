package dispatch

import (
	"reflect"
	"strconv"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// otherSHA and decoySHA are SHAs no pusher Vraag of the fixtures carries.
const (
	otherSHA = "9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b3a2f1e0d"
	decoySHA = "1111111111111111111111111111111111111111"
)

// withAsking replaces the record of the asking row 6 of pushQuestion.
func withAsking(in *Input, record string) {
	h := in.Repos[0].History
	h[len(h)-1].Decision = record
}

// The SHA a `push` permits is the object of the row that asked, not the Vraag's field: a sha
// field that differs from the row permits nothing outside the row. Fails when pushAnswer takes
// PermitSHA from q.Fields["sha"] again.
func TestPushAnswerPermitsRowObjectNotQuestionSHA(t *testing.T) {
	t.Parallel()
	in := pushQuestion(t, "push")
	withAsking(&in, askedRecord(otherSHA))
	a := onePush(t, in)
	if a.PermitSHA != otherSHA {
		t.Errorf("PermitSHA = %q, want the row's object %q", a.PermitSHA, otherSHA)
	}
}

// A row from before migration 0033 carries no record ("-"): the Vraag's sha field is the permit,
// so a Vraag that stood open at the upgrade still permits with `push`. Fails when permitSHA has
// no fallback for runs.LegacyDecision.
func TestPushAnswerPreMigrationRowUsesQuestionSHA(t *testing.T) {
	t.Parallel()
	in := pushQuestion(t, "push")
	withAsking(&in, runs.LegacyDecision)
	if a := onePush(t, in); a.PermitSHA != pushSHA {
		t.Errorf("PermitSHA = %q, want the Vraag's %q", a.PermitSHA, pushSHA)
	}
}

// A row after the migration that recorded no object permits nothing, for `push` and for any
// other answer alike: the issue goes back with reason_answer_no_object, never silence. Without
// any asking row the same holds. Fails when permitSHA falls back on the Vraag's sha for a row
// without an object, or pushAnswer stays silent on it.
func TestPushAnswerPostMigrationRowWithoutObjectPermitsNothing(t *testing.T) {
	t.Parallel()
	want := []string{"return:reason_answer_no_object:"}
	tests := []struct {
		name, answer string
		mutate       func(*Input)
	}{
		{"push, empty record", "push", func(in *Input) { withAsking(in, "") }},
		{"other answer, empty record", "gepusht", func(in *Input) { withAsking(in, "") }},
		{"push, record without object", "push", func(in *Input) {
			withAsking(in, decision.Decision{Point: decision.PointWorkflowPush, Decider: decision.KindHuman}.JSON())
		}},
		{"push, no asking row", "push", func(in *Input) {
			h := in.Repos[0].History
			in.Repos[0].History = h[:len(h)-1]
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := pushQuestion(t, tt.answer)
			tt.mutate(&in)
			if s := summary(Decide(in)); !reflect.DeepEqual(s, want) {
				t.Errorf("summary = %q, want %q", s, want)
			}
		})
	}
}

// The asking row is the newest push row that started before the Vraag, whenever it ended: the
// pusher posts its Question first and closes its row after it. Fails when askingPushRow orders
// or filters on EndedAt.
func TestAskingPushRowIgnoresEndedAt(t *testing.T) {
	t.Parallel()
	in := pushQuestion(t, "push")
	h := in.Repos[0].History
	newer := &h[len(h)-1]
	newer.Decision, newer.EndedAt = askedRecord(otherSHA), onDay(11, 20) // after the Vraag at 11:10
	in.Repos[0].History = append(h[:len(h)-1], askingRow(4, onDay(10, 50), askedRecord(pushSHA)), *newer)
	if a := onePush(t, in); a.PermitSHA != otherSHA {
		t.Errorf("PermitSHA = %q, want %q of the row that started last before the Vraag", a.PermitSHA, otherSHA)
	}
}

// Only a push row that closed as question on a workflow-push Question asks: a merge-pusher row
// (also closed as question, a legacy one too), a row that closed otherwise with a yes on it (a
// Decision post that failed), a row of another point and a row that started after the Vraag are
// passed over. Row 6 names otherSHA; a decoy chosen gives decoySHA, or the Vraag's own sha for a
// legacy one. Fails when askingPushRow drops one of these filters.
func TestAskingPushRowSkipsOtherRows(t *testing.T) {
	t.Parallel()
	yes := decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(decoySHA),
		Answer: decision.AnswerYes, Decider: decision.KindAgent}.JSON()
	merge := askingRow(20, onDay(11, 6), decision.Decision{Point: decision.PointWorkflowMerge,
		Object: decision.ObjectPR(12, decoySHA), Decider: decision.KindHuman}.JSON())
	merge.TriggerKey = "merge:12:" + decoySHA
	mergeLegacy := askingRow(21, onDay(11, 6), runs.LegacyDecision)
	mergeLegacy.TriggerKey = "merge:12:" + decoySHA
	returned := askingRow(22, onDay(11, 6), yes)
	returned.Outcome = runs.Returned
	tests := []struct {
		name string
		row  runs.Row
	}{
		{"merge row", merge},
		{"legacy merge row", mergeLegacy},
		{"returned row with a yes", returned},
		{"row after the Vraag", askingRow(23, onDay(11, 15), askedRecord(decoySHA))},
		{"row of another point", askingRow(24, onDay(11, 6), decision.Decision{Point: decision.PointDecisionsChange,
			Object: decision.ObjectSHAOf(decoySHA), Decider: decision.KindHuman}.JSON())},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := pushQuestion(t, "push")
			withAsking(&in, askedRecord(otherSHA))
			in.Repos[0].History = append(in.Repos[0].History, tt.row)
			if a := onePush(t, in); a.PermitSHA != otherSHA {
				t.Errorf("PermitSHA = %q, want %q of row 6", a.PermitSHA, otherSHA)
			}
		})
	}
}

// The answer `push` carries the human yes apply posts before the pusher starts: workflow-push on
// the row's object, by the answer's author, with the Vraag as request. Fails when pushAnswer
// plans the push without the Decision or with another object or author.
func TestPushAnswerCarriesHumanYes(t *testing.T) {
	t.Parallel()
	in := pushQuestion(t, "push")
	item7(&in).Comments[1].URL = "https://example.test/c/70"
	withAsking(&in, askedRecord(otherSHA))
	a := onePush(t, in)
	want := decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(otherSHA),
		Answer: decision.AnswerYes, Decider: decision.KindHuman, By: "owner", Request: "https://example.test/c/70"}
	if a.Decision == nil || *a.Decision != want {
		t.Errorf("Decision = %+v, want %+v", a.Decision, want)
	}
}

// Any other answer carries the record of the asking row (its advice too) without an answer, and
// the row's id: apply completes it with the classifier's yes or no. Fails when pushAnswer leaves
// Asked or AskingRunID out of a push_recover.
func TestPushRecoverCarriesAskedRecord(t *testing.T) {
	t.Parallel()
	in := pushQuestion(t, "nee, eerst de pin")
	item7(&in).Comments[1].URL = "https://example.test/c/70"
	withAsking(&in, decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(pushSHA),
		Decider: decision.KindHuman, Advice: decision.AnswerNo}.JSON())
	got := Decide(in)
	if len(got) != 1 || got[0].Kind != KindPushRecover {
		t.Fatalf("actions %+v, want one push_recover", got)
	}
	want := decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(pushSHA),
		Decider: decision.KindHuman, By: "owner", Request: "https://example.test/c/70", Advice: decision.AnswerNo}
	if a := got[0]; a.Asked == nil || *a.Asked != want || a.AskingRunID != 6 || a.Decision != nil {
		t.Errorf("Asked %+v, AskingRunID %d, Decision %+v; want %+v, 6 and no Decision", a.Asked, a.AskingRunID, a.Decision, want)
	}
}

// A retry of a pushanswer row takes the permit from the asking row too. Fails when pushTargetOf
// reads q.Fields["sha"] for a pushanswer key.
func TestPushTargetOfPermitFromRow(t *testing.T) {
	t.Parallel()
	in := pushQuestion(t, "push")
	item7(&in).Comments[2].Rocket = true
	withAsking(&in, askedRecord(otherSHA))
	addRows(&in, runs.Row{ID: 9, Issue: 7, TriggerKey: "pushanswer:71", Command: cmdPush, Outcome: runs.StartFailed,
		StartedAt: onDay(11, 31)})
	h := in.Repos[0].History
	in.Repos[0].History = append(h[1:], h[0]) // the retry row is the newest
	if a := onePush(t, in); a.PermitSHA != otherSHA || a.Attempt != 2 || a.Decision != nil {
		t.Errorf("action %+v, want attempt 2 with the row's SHA and no second Decision", a)
	}
}

// humanNoRow is push row id for the handoff in comment handoff, closed as question at at, with
// the asking row's record turned into a human no (runs.SetDecisionClosed).
func humanNoRow(id int64, handoff int, at string) runs.Row {
	r := closedPushRow(id, handoff, parseTime(at), runs.Question, "")
	r.Decision = decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(pushSHA),
		Answer: decision.AnswerNo, Decider: decision.KindHuman}.JSON()
	return r
}

// answerRow is the pushanswer row id at at with answer recorded ("" for none), closed as outcome.
func answerRow(id int64, at string, answer string, outcome runs.Outcome, pushed string) runs.Row {
	r := runs.Row{ID: id, Issue: 7, Trigger: triggerAnswer, TriggerKey: "pushanswer:" + strconv.FormatInt(100+id, 10),
		Attempt: 1, Command: cmdPush, Branch: "issue-7-bouw-de-keten", StartedAt: parseTime(at), Outcome: outcome, PushedSHA: pushed}
	if answer != "" {
		r.Decision = decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(pushSHA),
			Answer: answer, Decider: decision.KindHuman}.JSON()
	}
	return r
}

// withCurrentNo makes the current round of repairInput a human no: push row 6 closed as question
// with the no on it, the Herstel after it tick's.
func withCurrentNo(in *Input) {
	h := in.Repos[0].History
	h[len(h)-1] = humanNoRow(6, 63, "2026-10-31T11:01:00Z")
}

// A push row that closed as question and was answered no by a human is a round, counted like a
// Herstel of a red step: no, repair, no, repair, no makes the third Herstel go back with
// reason_pusher_red_ceiling. The no stands on the asking row or on the pushanswer row after it.
// Fails when repairRounds stops at a question row with a human no, or counts none.
func TestRepairCeilingCountsHumanNo(t *testing.T) {
	t.Parallel()
	ceiling := []string{"return:reason_pusher_red_ceiling:" + pushCommand(pushWorktree)}
	tests := []struct {
		name string
		rows []runs.Row
		want []string
	}{
		{"one no before", []runs.Row{humanNoRow(1, 50, "2026-10-31T10:10:00Z")}, []string{"resume::"}},
		{"two noes before, on the row", []runs.Row{humanNoRow(1, 50, "2026-10-31T10:10:00Z"),
			humanNoRow(2, 51, "2026-10-31T10:30:00Z")}, ceiling},
		{"two noes before, on the pushanswer row", []runs.Row{
			askingRow(1, onDay(10, 10), askedRecord(pushSHA)),
			answerRow(11, "2026-10-31T10:15:00Z", "", runs.Question, ""), // a reply first
			answerRow(12, "2026-10-31T10:20:00Z", decision.AnswerNo, runs.Handoff, ""),
			askingRow(2, onDay(10, 30), askedRecord(pushSHA)),
			answerRow(13, "2026-10-31T10:35:00Z", decision.AnswerNo, runs.Handoff, "")}, ceiling},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := repairInput(t)
			withCurrentNo(&in)
			addRows(&in, tt.rows...)
			if s := summary(startsOrReturns(Decide(in))); !reflect.DeepEqual(s, tt.want) {
				t.Errorf("summary = %q, want %q", s, tt.want)
			}
		})
	}
}

// A red policy, a human no and a red lint count together: the third Herstel reaches the ceiling.
// Fails when a human no resets the count of red steps, or the other way round.
func TestRepairCeilingMixedWithRedPolicy(t *testing.T) {
	t.Parallel()
	in := repairInput(t) // row 6: the red lint of now, closed as handoff
	addRows(&in, closedPushRow(1, 50, onDay(10, 10), runs.Handoff, ""), humanNoRow(2, 51, "2026-10-31T10:30:00Z"))
	want := []string{"return:reason_pusher_red_ceiling:" + pushCommand(pushWorktree)}
	if s := summary(startsOrReturns(Decide(in))); !reflect.DeepEqual(s, want) {
		t.Errorf("summary = %q, want %q", s, want)
	}
}

// A yes between the noes starts the count again, as does a question row nobody answered no:
// no, repair, yes (pushed), no counts one. Fails when repairRounds counts a question row whose
// last answer is a yes, or any question row.
func TestRepairCeilingResetsOnYes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		rows []runs.Row
	}{
		{"yes on the pushanswer row", []runs.Row{
			humanNoRow(1, 50, "2026-10-31T10:10:00Z"),
			askingRow(2, onDay(10, 30), askedRecord(pushSHA)),
			answerRow(12, "2026-10-31T10:35:00Z", decision.AnswerYes, runs.Handoff, pushSHA)}},
		{"no then yes on the pushanswer rows", []runs.Row{
			humanNoRow(1, 50, "2026-10-31T10:10:00Z"),
			askingRow(2, onDay(10, 30), askedRecord(pushSHA)),
			answerRow(12, "2026-10-31T10:35:00Z", decision.AnswerNo, runs.Question, ""),
			answerRow(13, "2026-10-31T10:40:00Z", decision.AnswerYes, runs.Handoff, pushSHA)}},
		{"no then a legacy pushanswer row that pushed", []runs.Row{
			humanNoRow(1, 50, "2026-10-31T10:10:00Z"),
			askingRow(2, onDay(10, 30), runs.LegacyDecision),
			answerRow(12, "2026-10-31T10:35:00Z", decision.AnswerNo, runs.Question, ""),
			answerRow(13, "2026-10-31T10:40:00Z", "", runs.Handoff, pushSHA)}},
		{"unanswered question row", []runs.Row{
			humanNoRow(1, 50, "2026-10-31T10:10:00Z"),
			askingRow(2, onDay(10, 30), askedRecord(pushSHA))}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := repairInput(t)
			withCurrentNo(&in)
			addRows(&in, tt.rows...)
			if n := issueCtxOf(in).repairRounds(); n != 1 {
				t.Errorf("repairRounds = %d, want 1", n)
			}
		})
	}
}

// The answers to a push row are those between its start and the start of the next push row: a
// no to a later or an earlier Question is not this row's. Here row 2 was answered no, row 1 not
// at all, so the count stops at row 1. Fails when repairRounds does not narrow the window to the
// next push row, or humanNo reads pushanswer rows from before the row.
func TestRepairRoundsAnswerWindow(t *testing.T) {
	t.Parallel()
	in := repairInput(t)
	withCurrentNo(&in)
	addRows(&in,
		answerRow(10, "2026-10-31T10:05:00Z", decision.AnswerNo, runs.Handoff, ""), // before row 1
		askingRow(1, onDay(10, 10), askedRecord(pushSHA)),
		askingRow(2, onDay(10, 30), askedRecord(pushSHA)),
		answerRow(12, "2026-10-31T10:35:00Z", decision.AnswerNo, runs.Handoff, ""))
	if n := issueCtxOf(in).repairRounds(); n != 2 {
		t.Errorf("repairRounds = %d, want 2 (row 6 and row 2)", n)
	}
}
