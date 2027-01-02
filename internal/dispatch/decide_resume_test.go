package dispatch

import (
	"context"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// resumeKey65 is the decision key of the resume point about the 🤖 Onderzocht 65.
var resumeKey65 = decision.Key(decision.PointResume, decision.ObjectInvestigatedOf(65))

// resumeInput is the state applyFinishInvestigated leaves behind (resume-decide-agent): run 5
// returned (Teruggegeven 63, after Handoff 61), investigation run 6 closed with its own Onderzocht
// 65 (label needs_session), the item on To do with the label needs_session, the resume point
// decided by agent.
func resumeInput(t *testing.T) Input {
	t.Helper()
	return loadInput(t, "resume-decide-agent")
}

// investigated65 is the 🤖 Onderzocht comment of resumeInput.
func investigated65(in *Input) *Comment { return &item7(in).Comments[4] }

func resumeDecides(got []Action) (Action, bool) {
	for _, a := range got {
		if a.Kind == KindResumeDecide {
			return a, true
		}
	}
	return Action{}, false
}

// resumeRow is a closed row of issue 7 whose Decision is a resume by agent on Onderzocht id.
func resumeRow(id int64) runs.Row {
	obj := decision.ObjectInvestigatedOf(id)
	return runs.Row{ID: id, Issue: 7, SessionID: "33333333-2222-4333-8444-555555555555", Mode: modeStart,
		Trigger: triggerResume, TriggerKey: decision.Key(decision.PointResume, obj), StartedAt: onDay(7, 0),
		Outcome: runs.Handoff, Decision: decision.Decision{Point: decision.PointResume, Object: obj,
			Answer: decision.AnswerResume, Decider: decision.KindAgent}.JSON()}
}

// humanAnswerRow is the row of a resume on the human answer id.
func humanAnswerRow(id int64) runs.Row {
	return runs.Row{ID: id, Issue: 7, SessionID: session5, Mode: modeResume, Trigger: triggerAnswer,
		TriggerKey: "answer:" + strconv.FormatInt(id, 10), Command: "/lighthouse-start-issue 7", StartedAt: onDay(7, 0),
		Outcome: runs.Handoff}
}

// mergedRow is the closed row of the merge pusher that merged PR 12.
func mergedRow(id int64) runs.Row {
	return runs.Row{ID: id, Issue: 7, Mode: modeStart, Trigger: triggerHandoff, TriggerKey: "merge:12:abc123",
		Command: cmdPush, StartedAt: onDay(7, 0), Outcome: runs.Done}
}

// The agent as decider of resume, its own Onderzocht with needs_session last, no open run and the
// ceiling not reached plan one resume_decide under the resume key of that Onderzocht, placed on
// the run that gave back, with the return, the cause and the last Handoff in its prompt. Red when
// the rule is missing from the To do block of rules, or takes another key or comment.
func TestResumeDecideAgentPlansDecision(t *testing.T) {
	t.Parallel()
	in := resumeInput(t)
	a := only(t, Decide(in))
	if a.Kind != KindResumeDecide || a.TriggerKey != resumeKey65 || a.Decider != string(decision.KindAgent) ||
		a.InvestigatedID != 65 || a.SessionID != session5 || a.Branch != "issue-7-bouw-de-keten" {
		t.Fatalf("got %+v, want resume_decide on Onderzocht 65 under %s", a, resumeKey65)
	}
	for _, want := range []string{"reason: geen handoff of vraag", "cause: de tests hingen op een race",
		"Eerste stap: /lighthouse-start-issue 7", "#issuecomment-63"} {
		if !strings.Contains(a.Prompt, want) {
			t.Errorf("Prompt %q lacks %q", a.Prompt, want)
		}
	}
}

// Without the agent as decider nothing changes (AC1): on To do with needs_session the issue gets
// no action, and before the finish (Controller, no label) the finish_investigated sets the label.
// Red when resumeDecide plans without the agent, or preempts finishInvestigated.
func TestResumeDecideDefaultHuman(t *testing.T) {
	t.Parallel()
	for name, deciders := range map[string]map[string]decision.DeciderKind{
		"none":  nil,
		"human": {decision.PointResume: decision.KindHuman},
		"other": {decision.PointQuestion: decision.KindAgent},
	} {
		in := resumeInput(t)
		in.Repos[0].Deciders = deciders
		if got := Decide(in); len(got) != 0 {
			t.Errorf("%s on To do: got %+v, want nothing", name, got)
		}
	}
	for name, deciders := range map[string]map[string]decision.DeciderKind{
		"none":  nil,
		"agent": {decision.PointResume: decision.KindAgent},
	} {
		in := resumeInput(t)
		in.Repos[0].Deciders = deciders
		item7(&in).Status, item7(&in).Labels = statusController, nil
		a := only(t, Decide(in))
		if a.Kind != KindFinishInvestigated || a.Label != "needs_session" {
			t.Errorf("%s on Controller: got %+v, want finish_investigated needs_session", name, a)
		}
	}
}

// An Onderzocht with label needs_action (or any label but needs_session) never reaches the
// decider, also while the item still carries needs_session. Red when the rule drops the label
// guard on the Onderzocht.
func TestResumeDecideNeedsActionNeverReaches(t *testing.T) {
	t.Parallel()
	for _, label := range []string{"needs_action", "bogus", ""} {
		in := resumeInput(t)
		c := investigated65(&in)
		c.Body = strings.Replace(c.Body, "label: needs_session", "label: "+label, 1)
		if a, ok := resumeDecides(Decide(in)); ok {
			t.Errorf("label %q: got %+v, want no resume_decide", label, a)
		}
	}
}

// A Teruggegeven without investigation as the last protocol comment never reaches the decider
// (AC3), whatever its reason. Red when the rule reads any Returned instead of the own Onderzocht.
func TestResumeDecideReturnedWithoutInvestigationNeverReaches(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"reason_pr_red_ceiling", "reason_pusher_red_ceiling", "reason_repeat_handoff",
		"reason_investigate_wrote", "reason_not_allowed", "reason_bad_handoff", "reason_pr_closed_unmerged"} {
		in := resumeInput(t)
		investigated65(&in).Body = "🤖 Teruggegeven\nreason: " + protocol.Heading(key, "nl") +
			"\nsession: " + session5
		if a, ok := resumeDecides(Decide(in)); ok {
			t.Errorf("%s: got %+v, want no resume_decide", key, a)
		}
	}
}

// Two agent resumes since the last human answer or merge send the case to the human (AC4); a
// human answer or a merge after them lets the next one through. Red when the rule skips the
// ceiling, or resets it on another row.
func TestResumeDecideCeiling(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		rows []runs.Row
		want bool
	}{
		"one":                   {rows: []runs.Row{resumeRow(40)}, want: true},
		"two":                   {rows: []runs.Row{resumeRow(40), resumeRow(41)}, want: false},
		"two, human":            {rows: []runs.Row{resumeRow(40), resumeRow(41), humanAnswerRow(50)}, want: true},
		"two, merge":            {rows: []runs.Row{resumeRow(40), resumeRow(41), mergedRow(51)}, want: true},
		"human between":         {rows: []runs.Row{resumeRow(40), humanAnswerRow(50), resumeRow(41)}, want: true},
		"two after a human":     {rows: []runs.Row{humanAnswerRow(50), resumeRow(40), resumeRow(41)}, want: false},
		"two, repair answer":    {rows: []runs.Row{resumeRow(40), resumeRow(41), keyedAnswerRow(52, "repair:9")}, want: false},
		"two, permission":       {rows: []runs.Row{resumeRow(40), resumeRow(41), keyedAnswerRow(53, "permission:4")}, want: false},
		"two, pushed by hand":   {rows: []runs.Row{resumeRow(40), resumeRow(41), keyedAnswerRow(54, "pushed:70")}, want: false},
		"two, merge not merged": {rows: []runs.Row{resumeRow(40), resumeRow(41), unmergedRow(55)}, want: false},
	} {
		in := resumeInput(t)
		addRows(&in, tc.rows...)
		addPR(&in, merged12[0])
		if _, ok := resumeDecides(Decide(in)); ok != tc.want {
			t.Errorf("%s: resume_decide planned %v, want %v", name, ok, tc.want)
		}
	}
}

// keyedAnswerRow is a closed answer row under key, as rowTrigger writes a repair, permission or
// pushed row.
func keyedAnswerRow(id int64, key string) runs.Row {
	r := humanAnswerRow(id)
	r.TriggerKey = key
	return r
}

// unmergedRow is a merge pusher row that went back instead of merging.
func unmergedRow(id int64) runs.Row {
	r := mergedRow(id)
	r.Outcome = runs.Returned
	return r
}

// A row under the resume key of this Onderzocht (the verdict human, or a resume run) spends it:
// no second decision. Red when the rule drops the spent check.
func TestResumeDecideSpentKey(t *testing.T) {
	t.Parallel()
	in := resumeInput(t)
	addRows(&in, runs.Row{ID: 7, Issue: 7, SessionID: session5, Mode: modeStart, Trigger: triggerHandoff,
		TriggerKey: resumeKey65, Command: cmdDecision, StartedAt: onDay(11, 30), Outcome: runs.Question,
		Decision: decision.Decision{Point: decision.PointResume, Object: decision.ObjectInvestigatedOf(65),
			Answer: decision.AnswerHuman, Decider: decision.KindAgent}.JSON()})
	if got := Decide(in); len(got) != 0 {
		t.Errorf("got %+v, want nothing under a spent key", got)
	}
}

// With [decisions] unreadable no decision point acts: the issue stays with the human. Red when
// the rule drops the decisionsDown guard.
func TestResumeDecideDecisionsDown(t *testing.T) {
	t.Parallel()
	in := resumeInput(t)
	in.Repos[0].DecisionsErr = "bad toml"
	if got := Decide(in); len(got) != 0 {
		t.Errorf("got %+v, want nothing with [decisions] down", got)
	}
}

// Every other state of the item keeps the decider away. Red when the rule drops the guard the case
// names.
func TestResumeDecideNotPlanned(t *testing.T) {
	t.Parallel()
	for name, mutate := range map[string]func(*Input){
		"open run":       func(in *Input) { in.Repos[0].History[1].Open = true },
		"closed issue":   func(in *Input) { item7(in).State = "CLOSED" },
		"label removed":  func(in *Input) { item7(in).Labels = nil },
		"foreign author": func(in *Input) { investigated65(in).Author = "owner" },
		"no returned":    func(in *Input) { item7(in).Comments[2].Body = "Gewoon een comment." },
		"foreign return": func(in *Input) { item7(in).Comments[2].Author = "owner" },
		"default branch": func(in *Input) { in.Repos[0].History[0].Branch = "main"; in.Repos[0].History[1].Branch = "main" },
		"no runs at all": func(in *Input) { in.Repos[0].History = nil },
		"comment after": func(in *Input) {
			item7(in).Comments[4], item7(in).Comments[2] = item7(in).Comments[2], item7(in).Comments[4]
		},
		"status Done":     func(in *Input) { item7(in).Status = "Done" },
		"status On hold":  func(in *Input) { item7(in).Status = statusOnHold },
		"needs_action on": func(in *Input) { item7(in).Labels = append(item7(in).Labels, "needs_action") },
	} {
		in := resumeInput(t)
		mutate(&in)
		if a, ok := resumeDecides(Decide(in)); ok {
			t.Errorf("%s: got %+v, want no resume_decide", name, a)
		}
	}
}

// The rule is reached from the state the investigation leaves: the tick that closes it plans
// finish_investigated (needs_session), and once apply has set that label and To do, the next tick
// plans the resume_decide. Red when the rule sits where a To do item never comes (next).
func TestResumeDecideReachedFromPostFinishState(t *testing.T) {
	t.Parallel()
	in := resumeInput(t)
	item7(&in).Status, item7(&in).Labels = statusController, nil
	a := only(t, Decide(in))
	if a.Kind != KindFinishInvestigated || a.Label != "needs_session" {
		t.Fatalf("first tick: got %+v, want finish_investigated needs_session", a)
	}
	item7(&in).Status, item7(&in).Labels = statusToDo, []string{in.Repos[0].Labels.NeedsSession}
	if a := only(t, Decide(in)); a.Kind != KindResumeDecide {
		t.Fatalf("second tick: got %+v, want resume_decide", a)
	}
}

// merged12 is PR 12 merged on head abc123, the merge of mergedRow.
var merged12 = []forge.PR{{Number: 12, State: "MERGED", HeadSHA: "abc123"}}

// resumeEvents gives one event per row of the issue, in history order: the decision as recorded,
// Human only for an answer row on a human comment, Merge only for a merge pusher row that merged.
// Red when a repair, permission, pushed or agent answer counts as Human, or another issue leaks in.
func TestResumeEvents(t *testing.T) {
	t.Parallel()
	agentAnswer := humanAnswerRow(60)
	agentAnswer.Decision = decision.Decision{Point: decision.PointQuestion, Object: "question:60",
		Answer: decision.AnswerRecommended, Decider: decision.KindAgent}.JSON()
	approved := mergedRow(61)
	approved.TriggerKey = "decision:workflow-merge:pr:12@abc123"
	other := humanAnswerRow(62)
	other.Issue = 8
	open := mergedRow(63)
	open.Open, open.Outcome = true, ""
	for name, tc := range map[string]struct {
		row  runs.Row
		want []decision.Event
	}{
		"resume":         {row: resumeRow(40), want: []decision.Event{{Decision: resumeRow(40).Decision}}},
		"human answer":   {row: humanAnswerRow(50), want: []decision.Event{{Human: true}}},
		"agent answer":   {row: agentAnswer, want: []decision.Event{{Decision: agentAnswer.Decision}}},
		"repair":         {row: keyedAnswerRow(52, "repair:9"), want: []decision.Event{{}}},
		"permission":     {row: keyedAnswerRow(53, "permission:4"), want: []decision.Event{{}}},
		"pushed":         {row: keyedAnswerRow(54, "pushed:70"), want: []decision.Event{{}}},
		"push answer":    {row: keyedAnswerRow(56, "pushanswer:70"), want: []decision.Event{{}}},
		"merge":          {row: mergedRow(51), want: []decision.Event{{Merge: true}}},
		"approved merge": {row: approved, want: []decision.Event{{Merge: true}}},
		"merge returned": {row: unmergedRow(55), want: []decision.Event{{}}},
		"merge open":     {row: open, want: []decision.Event{{}}},
		"other issue":    {row: other, want: nil},
	} {
		if got := resumeEvents([]runs.Row{tc.row}, 7, merged12); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: resumeEvents = %+v, want %+v", name, got, tc.want)
		}
	}
}

// A merge-keyed row that closed done is a merge only when the forge shows its PR merged on the
// row's head, and only for a merge pusher row (command push): a row can close done without a
// merge (closedIssue, green on a noMerge issue). Red when mergedByPusher trusts the outcome alone.
func TestResumeEventsMergeNeedsMergedPR(t *testing.T) {
	t.Parallel()
	asDecision := mergedRow(64)
	asDecision.Command = cmdDecision
	for name, tc := range map[string]struct {
		row  runs.Row
		prs  []forge.PR
		want bool
	}{
		"merged":       {row: mergedRow(51), prs: merged12, want: true},
		"no PR":        {row: mergedRow(51)},
		"PR open":      {row: mergedRow(51), prs: []forge.PR{{Number: 12, State: "OPEN", HeadSHA: "abc123"}}},
		"PR closed":    {row: mergedRow(51), prs: []forge.PR{{Number: 12, State: "CLOSED", HeadSHA: "abc123"}}},
		"other head":   {row: mergedRow(51), prs: []forge.PR{{Number: 12, State: "MERGED", HeadSHA: "def456"}}},
		"other PR":     {row: mergedRow(51), prs: []forge.PR{{Number: 13, State: "MERGED", HeadSHA: "abc123"}}},
		"not a pusher": {row: asDecision, prs: merged12},
	} {
		got := resumeEvents([]runs.Row{tc.row}, 7, tc.prs)
		if len(got) != 1 || got[0].Merge != tc.want {
			t.Errorf("%s: resumeEvents = %+v, want Merge %v", name, got, tc.want)
		}
	}
}

// A start_failed resume row and its second attempt are one decision: the resume verdict writes
// its row with the Decision, the start fails, and the retry secondAttempt plans writes a second
// row without it, so the ceiling counts one. Red when a retry inherits the decision.
func TestResumeEventsStartFailedCountsOnce(t *testing.T) {
	t.Parallel()
	h, _ := resumeHarness(t, VerdictResume, nil)
	ctx := context.Background()
	if _, err := Apply(ctx, h.env, []Action{resumeDecideAction()}); err != nil {
		t.Fatalf("Apply resume_decide: %v", err)
	}
	failed := h.history(t)[0]
	if err := runs.Release(ctx, h.db, failed.ID, runs.StartFailed, "spawn", applyNow); err != nil {
		t.Fatal(err)
	}
	failed.Open, failed.Outcome = false, runs.StartFailed
	c := issueCtx{base: Action{Repo: applyRepo, Issue: 7, Language: "nl", Profile: "writing"}}
	if res, err := Apply(ctx, h.env, []Action{c.secondAttempt(failed).Action}); err != nil || res.Started != 1 {
		t.Fatalf("Apply retry = %+v, %v; want one start", res, err)
	}
	rows := h.history(t)
	if len(rows) != 2 || rows[1].Attempt != 2 || rows[1].TriggerKey != resumeKey65 {
		t.Fatalf("rows %+v, want the resume row and its second attempt under %s", rows, resumeKey65)
	}
	if n := decision.ResumesSinceReset(resumeEvents(rows, 7, nil)); n != 1 {
		t.Errorf("ResumesSinceReset = %d over rows %+v, want 1", n, rows)
	}
}

// The decision may start a run, so it takes a slot like a resume: a paused brake drops it, full
// slots or a closed usage brake defer it. Red when resume_decide is not group 2.
func TestResumeDecideBrake(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		brake  func(*Brake)
		prefix string
	}{
		"paused": {brake: func(b *Brake) { b.Paused = true }},
		"slots":  {brake: func(b *Brake) { b.InUse = b.Slots }, prefix: "slots:"},
		"usage":  {brake: func(b *Brake) { b.SessionPct = 99 }, prefix: "usage:"},
		"memory": {brake: func(b *Brake) { gib := 1.0; b.MemAvailableGiB = &gib }, prefix: "memory:"},
	} {
		in := resumeInput(t)
		in.Brake = openBrake()
		tc.brake(in.Brake)
		got := Decide(in)
		if _, ok := resumeDecides(got); ok {
			t.Errorf("%s: got %+v, want no resume_decide", name, got)
			continue
		}
		if tc.prefix == "" {
			if len(got) != 0 {
				t.Errorf("%s: got %+v, want nothing", name, got)
			}
			continue
		}
		if a := only(t, got); a.Kind != KindDefer || !strings.HasPrefix(a.Reason, tc.prefix) {
			t.Errorf("%s: got %+v, want a %s defer", name, a, tc.prefix)
		}
	}
	in := resumeInput(t)
	in.Brake = openBrake()
	if _, ok := resumeDecides(Decide(in)); !ok {
		t.Error("no resume_decide with an open brake")
	}
}

// The decision is placed where the run that gave the issue back ran (its profile and node), as
// the run it may start. Red when placement drops resume_decide from the session rule.
func TestResumeDecidePlacedLikeReturningRun(t *testing.T) {
	t.Parallel()
	in := resumeInput(t)
	in.Repos[0].History[0].Profile, in.Repos[0].History[0].Node = "writing", "node-mac"
	if a := only(t, Decide(in)); a.Kind != KindResumeDecide || a.Profile != "writing" || a.Node != "node-mac" {
		t.Fatalf("got %+v, want resume_decide on profile writing, node node-mac", a)
	}
}

// machineAnswerRow is a closed answer row of issue 7 whose Decision is a recommended answer by
// agent on the question point: what the question ceiling (machineAnswers) counts.
func machineAnswerRow(id int64) runs.Row {
	r := humanAnswerRow(id)
	r.Decision = decision.Decision{Point: decision.PointQuestion, Object: "question:" + strconv.FormatInt(id, 10),
		Answer: decision.AnswerRecommended, Decider: decision.KindAgent}.JSON()
	return r
}

// A resume row counts for nothing but the resume ceiling: the question ceiling counts the same
// machine answers before and after it, wherever it stands. Red when machineAnswers counts a resume
// decision or one resets it.
func TestResumeRowLeavesMachineAnswers(t *testing.T) {
	t.Parallel()
	history := []runs.Row{machineAnswerRow(30), humanAnswerRow(31), machineAnswerRow(32)}
	for name, rows := range map[string][]runs.Row{
		"before":  {resumeRow(40), history[0], history[1], history[2]},
		"between": {history[0], resumeRow(40), history[1], history[2]},
		"after":   {history[0], history[1], history[2], resumeRow(40)},
	} {
		if got, want := machineAnswers(rows, 7), machineAnswers(history, 7); got != want || want != 2 {
			t.Errorf("%s: machineAnswers = %d, want %d (2)", name, got, want)
		}
	}
}

// The loop guard of reason_repeat_handoff (repeatsHandoff) reads only the row under the key of
// the previous Handoff: a resume row, under its own decision key, neither makes a handoff a repeat
// nor clears one, before the runs or as the last row (on the branch of the work, as apply writes
// it). Red when a trigger resume row counts or resets in the guard.
func TestResumeRowLeavesRepeatGuard(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		mutate func(*Input)
		repeat bool
	}{
		"repeat":    {mutate: func(*Input) {}, repeat: true},
		"no repeat": {mutate: func(in *Input) { in.Repos[0].History = in.Repos[0].History[:1] }},
	} {
		in := loadInput(t, "handoff-repeat-returns")
		tc.mutate(&in)
		before := Decide(in)
		if got := returnsRepeat(before); got != tc.repeat {
			t.Fatalf("%s: reason_repeat_handoff %v, want %v (%+v)", name, got, tc.repeat, before)
		}
		row := resumeRow(40)
		row.Branch = in.Repos[0].History[0].Branch
		for _, at := range []int{0, len(in.Repos[0].History)} {
			after := withRowAt(in, row, at)
			if got := Decide(after); !reflect.DeepEqual(got, before) {
				t.Errorf("%s, resume row at %d: got %+v, want %+v", name, at, got, before)
			}
		}
	}
}

// returnsRepeat reports whether got returns the issue with reason_repeat_handoff.
func returnsRepeat(got []Action) bool {
	return slices.ContainsFunc(got, func(a Action) bool { return a.Kind == KindReturn && a.Reason == "reason_repeat_handoff" })
}

// withRowAt is in with row inserted into its history at index at, the rest of in shared.
func withRowAt(in Input, row runs.Row, at int) Input {
	repos := slices.Clone(in.Repos)
	repos[0].History = slices.Insert(slices.Clone(repos[0].History), at, row)
	in.Repos = repos
	return in
}

// A needs_action next to a block label (#1298) is still held by a human: the tick plans nothing
// for the issue, and heldForSession stays false with needs_action present. Red when the
// controller picks the item up because the block label sits beside needs_action.
func TestNeedsActionWithBlockIsNotPickedUp(t *testing.T) {
	for _, block := range []string{"blocked_issue", "blocked_external"} {
		in := resumeInput(t)
		it := item7(&in)
		it.Labels = append(it.Labels, "needs_action", block)
		if got := Decide(in); len(got) != 0 {
			t.Errorf("%s: got %+v, want no action", block, got)
		}
	}
}
