package dispatch

import (
	"encoding/json"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

const (
	jobBuild = "build"
	jobTest  = "test"
	head12   = "abc123"
)

// ciRerunAsks is the summary of the ci-rerun Question about job on PR #12 at abc123.
func ciRerunAsks(job string) string {
	return string(KindDecisionQuestion) + "::" + ciRerunArg(12, head12, job)
}

// humanCIRerun sets the effective decider of ci-rerun to human, as [decisions.ci-rerun] would.
func humanCIRerun(in *Input) {
	in.Repos[0].Deciders = map[string]decision.DeciderKind{decision.PointCIRerun: decision.KindHuman}
}

// failedJobs gives PR #12 the red Actions jobs names.
func failedJobs(names ...string) func(*Input) {
	return func(in *Input) {
		pr12(in).FailedJobs = names
		if pr12(in).JobDoneAt == nil {
			pr12(in).JobDoneAt = map[string]time.Time{}
		}
	}
}

// unreadJobs is PR #12 of which the tick could not read the jobs.
func unreadJobs(in *Input) { pr12(in).FailedJobs, pr12(in).JobDoneAt = nil, nil }

// spentJob gives the history a row that holds the ci-rerun key of job on PR #12 at abc123.
func spentJob(job string) func(*Input) {
	return func(in *Input) {
		addRows(in, runs.Row{ID: 90, Issue: 7, Outcome: runs.Done, Command: cmdDecision,
			TriggerKey: ciRerunKey(12, head12, job), Branch: "issue-7-bouw-de-keten"})
	}
}

// redSummary is Decide's summary of settle-green-pr-done with red checks after mutate.
func redSummary(t *testing.T, mutate func(*Input)) []string {
	t.Helper()
	in := loadInput(t, "settle-green-pr-done")
	all(red, mutate)(&in)
	return summary(Decide(in))
}

// Without [decisions.ci-rerun] the red own PR keeps the fix-pr route, failed jobs or not: three
// fix-pr starts, then the ceiling. Red when ciRerunRequest reads an absent decider as human.
func TestCIRerunDefaultKeepsFixPRRoute(t *testing.T) {
	t.Parallel()
	keys := []string{"fixpr:12:s1", "fixpr:12:s2", "fixpr:12:s3"}
	for n := 0; n <= len(keys); n++ {
		earlier := func(in *Input) { addRows(in, fixRows(keys[:n]...)...) }
		without := redSummary(t, earlier)
		with := redSummary(t, all(earlier, failedJobs(jobBuild)))
		if !reflect.DeepEqual(with, without) {
			t.Errorf("%d fix-pr runs: summary %q with failed jobs, %q without", n, with, without)
		}
		want := []string{fixClose12, "start:reason_pr_red:"}
		if n == len(keys) {
			want = []string{"return:reason_pr_red_ceiling:"}
		}
		if !reflect.DeepEqual(with, want) {
			t.Errorf("%d fix-pr runs: summary %q, want %q", n, with, want)
		}
	}
}

// With decider human a red own PR with a failed job closes the run on the ci-rerun Question about
// that job on its head, with the asked record and no fix-pr start. Red when fixPR starts fix-pr
// first, or the Question loses its point, object, job or session.
func TestCIRerunHumanAsksQuestion(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	all(red, humanCIRerun, failedJobs(jobBuild))(&in)
	got := Decide(in)
	if s := summary(got); !reflect.DeepEqual(s, []string{ciRerunAsks(jobBuild)}) {
		t.Fatalf("summary = %q, want only the ci-rerun Question", s)
	}
	a := got[len(got)-1]
	if a.RunID != 5 || a.PR != 12 || a.HeadSHA != head12 || a.Job != jobBuild || !a.End || a.Outcome != runs.Question {
		t.Errorf("question = %+v, want run 5 closed as question on job build of PR 12 at abc123", a)
	}
	want := decision.Decision{Point: decision.PointCIRerun, Object: decision.ObjectJobOf(12, head12, jobBuild),
		Decider: decision.KindHuman, Session: row5(&in).SessionID}
	if a.Decision == nil || *a.Decision != want {
		t.Errorf("Decision = %+v, want %+v", a.Decision, want)
	}
}

// Decider human without a failed job (a commit status only, or a failed read) keeps the fix-pr
// route. Red when ciRerunRequest asks about no job.
func TestCIRerunNoJobsFallsBackToRed(t *testing.T) {
	t.Parallel()
	if s := redSummary(t, humanCIRerun); !reflect.DeepEqual(s, []string{fixClose12, "start:reason_pr_red:"}) {
		t.Errorf("summary = %q, want the fix-pr start", s)
	}
}

// A job whose key is spent on this head is not asked again: the next red job is; with every job
// spent the fix-pr route takes over. Red when ciRerunRequest ignores the key or its head.
func TestCIRerunSkipsSpentJob(t *testing.T) {
	t.Parallel()
	two := all(humanCIRerun, failedJobs(jobBuild, jobTest))
	for _, tt := range []struct {
		name   string
		mutate func(*Input)
		want   []string
	}{
		{"first spent", all(two, spentJob(jobBuild)), []string{ciRerunAsks(jobTest)}},
		{"both spent", all(two, spentJob(jobBuild), spentJob(jobTest)), []string{fixClose12, "start:reason_pr_red:"}},
		{"spent on another head", all(two, func(in *Input) {
			addRows(in, runs.Row{ID: 91, Issue: 7, Outcome: runs.Done, Command: cmdDecision,
				TriggerKey: ciRerunKey(12, "old111", jobBuild)})
		}), []string{ciRerunAsks(jobBuild)}},
	} {
		if s := redSummary(t, tt.mutate); !reflect.DeepEqual(s, tt.want) {
			t.Errorf("%s: summary = %q, want %q", tt.name, s, tt.want)
		}
	}
}

// At maxRerunsPerHead ci-rerun decisions on this head a red job that is neither spent nor asked
// about goes to a human: the issue goes back with reason_ci_rerun_ceiling, no fix-pr start. With
// every red job spent the fix-pr route takes over; the same history on another head still asks.
// Red when ciRerunRequest skips the ceiling, or reads it as the red route.
func TestCIRerunCeilingReturnsIssue(t *testing.T) {
	t.Parallel()
	jobs := []string{"a", "b", "c", jobBuild}
	mutate := humanCIRerun
	for _, job := range jobs[:maxRerunsPerHead] {
		mutate = all(mutate, spentJob(job))
	}
	for _, tt := range []struct {
		name   string
		mutate func(*Input)
		want   []string
	}{
		{"fourth job", all(mutate, failedJobs(jobs...)), []string{"return:reason_ci_rerun_ceiling:"}},
		{"all spent", all(mutate, failedJobs(jobs[:maxRerunsPerHead]...)), []string{fixClose12, "start:reason_pr_red:"}},
		{"other head", all(mutate, failedJobs(jobs...), func(in *Input) { pr12(in).HeadSHA = headMoved }),
			[]string{string(KindDecisionQuestion) + "::" + ciRerunArg(12, headMoved, "a")}},
	} {
		if s := redSummary(t, tt.mutate); !reflect.DeepEqual(s, tt.want) {
			t.Errorf("%s: summary = %q, want %q", tt.name, s, tt.want)
		}
	}
}

// Only the run's own PR is asked about: a fork or a PR on another branch gets no Question. Red
// when ciRerunRequest runs outside ownOpenPR.
func TestCIRerunOnlyOwnPR(t *testing.T) {
	t.Parallel()
	base := all(humanCIRerun, failedJobs(jobBuild))
	for name, m := range map[string]func(*Input){
		"fork":         func(in *Input) { pr12(in).CrossRepo = true },
		"other branch": func(in *Input) { pr12(in).HeadRef = "other-branch" },
	} {
		s := redSummary(t, all(base, m))
		for _, line := range s {
			if line == ciRerunAsks(jobBuild) {
				t.Errorf("%s: summary = %q, want no ci-rerun Question", name, s)
			}
		}
	}
}

// A conflicting own PR whose checks are not red is not asked about, failed jobs or not. Red when
// ciRerunRequest ignores fixCause.
func TestCIRerunOnlyForRedCause(t *testing.T) {
	t.Parallel()
	in := loadInput(t, "settle-green-pr-done")
	all(conflict, humanCIRerun, failedJobs(jobBuild))(&in)
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{fixClose12, "start:reason_pr_conflict:"}) {
		t.Errorf("summary = %q, want the conflict fix-pr start", s)
	}
}

const (
	headMoved   = "def456"
	rerunBranch = "issue-7-bouw-de-keten"
	redReason   = "de job faalt echt"
	answerRed   = decision.AnswerRed + ", " + redReason
)

// askedRerun is the record of the ci-rerun Question about job on PR #12 at head, asked of the run
// of session5, with answer (by owner when set).
func askedRerun(head, job, answer string) decision.Decision {
	d := decision.Decision{Point: decision.PointCIRerun, Object: decision.ObjectJobOf(12, head, job),
		Answer: answer, Decider: decision.KindHuman, Session: session5}
	if answer != "" {
		d.By = "owner"
	}
	return d
}

// humanRerun is the Decision a human answer to the ci-rerun Question about build at head carries:
// the asked record plus the answer, by owner, with the Question's URL.
func humanRerun(head, answer string) *decision.Decision {
	d := askedRerun(head, jobBuild, answer)
	d.Request = decisionsQuestionURL
	return &d
}

// ciRerunQuestionInput is settle-green-pr-done with PR #12 red on head, build failing and decider
// human: run 5 closed on the ci-rerun Question about build of PR #12 on head (comment 80, as apply
// renders it), and the answers after it, by owner.
func ciRerunQuestionInput(t *testing.T, head string, answers ...string) Input {
	t.Helper()
	in := loadInput(t, "settle-green-pr-done")
	all(red, humanCIRerun, failedJobs(jobBuild))(&in)
	pr12(&in).HeadSHA = head
	asked := *row5(&in)
	asked.Open, asked.Outcome, asked.Reason, asked.EndedAt = false, runs.Question, ciRerunArg(12, head, jobBuild), onDay(11, 0)
	asked.Decision = askedRerun(head, jobBuild, "").JSON()
	in.Repos[0].History = []runs.Row{asked}
	in.Repos[0].Stands = nil
	d := askedRerun(head, jobBuild, "")
	q := Action{PR: 12, HeadSHA: head, Job: jobBuild, PRURL: "https://github.com/o/r/pull/12", Language: "nl", Decision: &d}
	item7(&in).Comments = append(item7(&in).Comments, Comment{ID: 80, Author: "lh-bot",
		CreatedAt: "2026-10-31T11:00:00Z", URL: decisionsQuestionURL, Body: renderCIRerunQuestion(q)})
	for i, body := range answers {
		item7(&in).Comments = append(item7(&in).Comments, Comment{ID: int64(81 + i), Author: "owner",
			CreatedAt: onDay(11, 30+i).Format(time.RFC3339), Body: body})
	}
	return in
}

// rerunRow is a decision row 6 of issue 7 under the ci-rerun key of build at head, closed with o
// and reason, carrying the flaky answer.
func rerunRow(head string, o runs.Outcome, reason string) runs.Row {
	return runs.Row{ID: 6, Issue: 7, Trigger: "handoff", TriggerKey: ciRerunKey(12, head, jobBuild), Command: cmdDecision,
		Branch: rerunBranch, StartedAt: onDay(11, 45), Outcome: o, Reason: reason,
		Decision: askedRerun(head, jobBuild, decision.AnswerFlaky).JSON()}
}

// A flaky answer on an unchanged head reruns that job once on the head of the decision: the
// rerun action under the ci-rerun key, carrying the flaky decision and the session of the run
// that asked. Red when answer() does not route the ci-rerun Question (reason_answer_no_session),
// when ParseAnswer instead of ParseChoice reads it, or the rerun takes another head or job.
func TestCIRerunFlakyPlansRerunOnDecisionHead(t *testing.T) {
	t.Parallel()
	a := only(t, Decide(ciRerunQuestionInput(t, head12, "Flaky.")))
	want := Action{Kind: KindRerunJob, Trigger: triggerDecision, TriggerKey: ciRerunKey(12, head12, jobBuild),
		Command: cmdDecision, Branch: rerunBranch, SessionID: session5, PR: 12, HeadSHA: head12, Job: jobBuild}
	view := Action{Kind: a.Kind, Trigger: a.Trigger, TriggerKey: a.TriggerKey, Command: a.Command, Branch: a.Branch,
		SessionID: a.SessionID, PR: a.PR, HeadSHA: a.HeadSHA, Job: a.Job}
	if !reflect.DeepEqual(view, want) {
		t.Errorf("got %+v, want the rerun of build on abc123", view)
	}
	if a.Decision == nil || *a.Decision != *humanRerun(head12, decision.AnswerFlaky) {
		t.Errorf("Decision %+v, want %+v", a.Decision, humanRerun(head12, decision.AnswerFlaky))
	}
}

// A flaky answer while the PR moved to another head reruns nothing and starts no fix-pr: it opens
// the decision row under the key of the asked head, which owns the PR; the next tick measures the
// new head and asks again about it. Red when answerCIRerun reruns on the moved head, or the row
// does not own the PR.
func TestCIRerunShiftedHeadGivesNoRerun(t *testing.T) {
	t.Parallel()
	in := ciRerunQuestionInput(t, head12, "flaky")
	pr12(&in).HeadSHA = headMoved
	a := only(t, Decide(in))
	if a.Kind != KindClaimDecision || a.TriggerKey != ciRerunKey(12, head12, jobBuild) || a.Branch != rerunBranch ||
		a.Decision == nil || a.Decision.Answer != decision.AnswerFlaky {
		t.Fatalf("got %+v, want the decision claim under the key of abc123 with the flaky answer", a)
	}
	row := rerunRow(head12, "", "")
	row.Open = true
	addRows(&in, row)
	want := []string{string(KindDecisionQuestion) + "::" + ciRerunArg(12, headMoved, jobBuild)}
	if s := summary(Decide(in)); !reflect.DeepEqual(s, want) {
		t.Errorf("next tick: summary %q, want %q", s, want)
	}
}

// A rerun that failed after its row was taken (403, 404, a moved head) gives the issue back on the
// next tick: the Question with its answer is still the last turn and the key is spent by a row
// closed as returned under rerunRefused. No start of decision follows and no silence; a returned
// row without that reason handled the answer. Red when answerCIRerun reads a spent key as handled
// whatever its close.
func TestCIRerunFailedRerunReturnsIssue(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		reason string
		want   []string
	}{
		{rerunRefused + "HTTP 403", []string{"return:reason_ci_rerun_failed:"}},
		{"timeout", []string{}},
	} {
		in := ciRerunQuestionInput(t, head12, decision.AnswerFlaky)
		item7(&in).Comments = append(item7(&in).Comments, Comment{ID: 90, Author: "lh-bot", CreatedAt: "2026-10-31T11:44:00Z",
			Body: decision.RenderComment(*humanRerun(head12, decision.AnswerFlaky), "", "", "nl")})
		addRows(&in, rerunRow(head12, runs.Returned, tt.reason))
		if s := summary(Decide(in)); !reflect.DeepEqual(s, tt.want) {
			t.Errorf("row closed with %q: summary %q, want %q", tt.reason, s, tt.want)
		}
	}
}

// A flaky answer whose key a row already holds, done, acts no more: a second flaky, or a later
// tick on the same answer, reruns nothing. Red when answerCIRerun ignores the spent key.
func TestCIRerunSecondFlakyOnSameJobIsSpent(t *testing.T) {
	t.Parallel()
	in := ciRerunQuestionInput(t, head12, decision.AnswerFlaky, decision.AnswerFlaky)
	addRows(&in, rerunRow(head12, runs.Done, ""))
	if got := Decide(in); len(got) != 0 {
		t.Errorf("got %+v, want nothing for a spent job", got)
	}
}

// At maxRerunsPerHead ci-rerun decisions on the head a fourth flaky gives the issue back with the
// decision carried; the same history on another head still reruns. Red when answerCIRerun skips
// the ceiling, or counts the decisions of every head.
func TestCIRerunCeilingPerHead(t *testing.T) {
	t.Parallel()
	ceiling := func(in *Input) {
		for _, job := range []string{"a", "b", jobTest} {
			spentJob(job)(in)
		}
	}
	in := ciRerunQuestionInput(t, head12, decision.AnswerFlaky)
	ceiling(&in)
	a := only(t, Decide(in))
	if a.Kind != KindReturn || a.Reason != "reason_ci_rerun_ceiling" || a.Decision == nil ||
		a.Decision.Answer != decision.AnswerFlaky {
		t.Errorf("got %+v, want the issue back with reason_ci_rerun_ceiling and the flaky decision", a)
	}
	in = ciRerunQuestionInput(t, headMoved, decision.AnswerFlaky)
	ceiling(&in)
	if a := only(t, Decide(in)); a.Kind != KindRerunJob || a.HeadSHA != headMoved {
		t.Errorf("other head: got %+v, want the rerun on def456", a)
	}
}

// A red answer is the fix-pr route of a human no: the fix-pr start on the asked head with
// reason_ci_rerun_red and the human reason, carrying the red decision and the session of the run
// that asked; at the fix-pr ceiling, or with the fix-pr key spent, the issue goes back with the
// ci-rerun reasons. Red when the red answer takes reason_decision_no or the plain red route.
func TestCIRerunRedStartsFixPR(t *testing.T) {
	t.Parallel()
	a := only(t, Decide(ciRerunQuestionInput(t, head12, answerRed)))
	if a.Kind != KindStart || a.TriggerKey != "fixpr:12:abc123" || a.Reason != "reason_ci_rerun_red" ||
		a.ReasonArg != redReason || a.SessionID != session5 {
		t.Errorf("got %+v, want the fix-pr start of PR 12 with reason_ci_rerun_red", a)
	}
	if a.Decision == nil || *a.Decision != *humanRerun(head12, decision.AnswerRed) {
		t.Errorf("Decision %+v, want %+v", a.Decision, humanRerun(head12, decision.AnswerRed))
	}
	for _, tt := range []struct {
		name string
		keys []string
		want string
	}{
		{"ceiling", []string{"fixpr:12:s1", "fixpr:12:s2", "fixpr:12:s3"}, "reason_ci_rerun_red_ceiling"},
		{"spent", []string{"fixpr:12:abc123"}, "reason_ci_rerun_red"},
	} {
		in := ciRerunQuestionInput(t, head12, answerRed)
		addRows(&in, fixRows(tt.keys...)...)
		if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"return:" + tt.want + ":" + redReason}) {
			t.Errorf("%s: summary %q, want the issue back with %s", tt.name, s, tt.want)
		}
	}
}

// Free text, and human (no answer at decider human), decide nothing: the Question stays open; a
// later flaky is the first readable answer. Red when answerCIRerun reads human or free text as an
// answer.
func TestCIRerunFreeTextKeepsQuestionOpen(t *testing.T) {
	t.Parallel()
	for _, answers := range [][]string{{"weet ik niet"}, {decision.AnswerHuman}, {"Human, kijk jij"}} {
		if got := Decide(ciRerunQuestionInput(t, head12, answers...)); len(got) != 0 {
			t.Errorf("%q: got %+v, want nothing", answers, got)
		}
	}
	got := only(t, Decide(ciRerunQuestionInput(t, head12, decision.AnswerHuman, decision.AnswerFlaky)))
	if got.Kind != KindRerunJob {
		t.Errorf("human then flaky: got %+v, want the rerun", got)
	}
}

// An answer to a ci-rerun Question no run of the issue asked about this PR and head binds to
// nothing: the issue goes back. Red when the ci-rerun asking row drops a check.
func TestCIRerunAnswerWithoutAskingRowReturns(t *testing.T) {
	t.Parallel()
	for name, mutate := range map[string]func(*runs.Row){
		"other head":     func(r *runs.Row) { r.Reason = ciRerunArg(12, headMoved, jobBuild) },
		"other object":   func(r *runs.Row) { r.Decision = askedRerun(headMoved, jobBuild, "").JSON() },
		"not a question": func(r *runs.Row) { r.Outcome = runs.Handoff },
	} {
		in := ciRerunQuestionInput(t, head12, decision.AnswerFlaky)
		mutate(&in.Repos[0].History[0])
		if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"return:reason_answer_no_object:"}) {
			t.Errorf("%s: summary %q, want the issue back", name, s)
		}
	}
}

// A job already asked about on this head is not asked again, whatever the answer was (a red
// answer leaves no row under its ci-rerun key): the next job is, or the fix-pr route. Red when
// ciRerunRequest skips only spent keys.
func TestCIRerunAskedJobNotAskedAgain(t *testing.T) {
	t.Parallel()
	asked := func(in *Input) {
		addRows(in, runs.Row{ID: 92, Issue: 7, Outcome: runs.Question, Command: cmdDecision,
			Reason: ciRerunArg(12, head12, jobBuild), Branch: rerunBranch})
	}
	for _, tt := range []struct {
		jobs []string
		want []string
	}{
		{[]string{jobBuild}, []string{fixClose12, "start:reason_pr_red:"}},
		{[]string{jobBuild, jobTest}, []string{ciRerunAsks(jobTest)}},
	} {
		if s := redSummary(t, all(humanCIRerun, failedJobs(tt.jobs...), asked)); !reflect.DeepEqual(s, tt.want) {
			t.Errorf("jobs %q: summary %q, want %q", tt.jobs, s, tt.want)
		}
	}
}

// Red when rerunsOnPR counts per head instead of over the PR, or counts another PR or issue.
func TestRerunsOnPRAcrossHeads(t *testing.T) {
	row := func(id int64, issue, pr int, head, job string) runs.Row {
		return runs.Row{ID: id, Issue: issue, Outcome: runs.Done, Command: cmdDecision, TriggerKey: ciRerunKey(pr, head, job)}
	}
	history := []runs.Row{
		row(1, 7, 12, "aaa111", jobBuild), row(2, 7, 12, "bbb222", jobBuild), row(3, 7, 12, "ccc333", jobTest),
		row(4, 7, 13, "aaa111", jobBuild), row(5, 8, 12, "aaa111", jobBuild),
	}
	if got := rerunsOnPR(history, 7, 12); got != 3 {
		t.Errorf("rerunsOnPR = %d, want 3", got)
	}
}

// agentCIRerun sets the effective decider of ci-rerun to agent.
func agentCIRerun(in *Input) {
	in.Repos[0].Deciders = map[string]decision.DeciderKind{decision.PointCIRerun: decision.KindAgent}
}

// agentJudges is the summary of the judge action about job on PR #12 at abc123.
func agentJudges(job string) string {
	return string(KindCIRerunJudge) + "::" + ciRerunArg(12, head12, job)
}

// fixPR12 is the summary of a fix-pr start on PR #12 at abc123 for reason.
func fixPR12(reason string) []string { return []string{fixClose12, "start:" + reason} }

// reruns gives the history a closed rerun of build per head.
func reruns(heads ...string) func(*Input) {
	return func(in *Input) {
		for i, head := range heads {
			addRows(in, runs.Row{ID: int64(70 + i), Issue: 7, Outcome: runs.Handoff, Command: cmdDecision,
				TriggerKey: ciRerunKey(12, head, jobBuild), Branch: rerunBranch})
		}
	}
}

// threeReruns are reruns of PR #12 on three earlier heads.
var threeReruns = reruns("h1", "h2", "h3")

// openRerun makes the open run of the issue the decision row 6 of a rerun of build at head, started
// at 11:45, in place of run 5.
func openRerun(head string) func(*Input) {
	return func(in *Input) {
		row := rerunRow(head, "", "")
		row.Open, row.SessionID = true, session5
		in.Repos[0].History = []runs.Row{row}
		in.Repos[0].Stands = nil
	}
}

// doneAt gives PR #12 the time at which job ended.
func doneAt(job string, h, m int) func(*Input) {
	return func(in *Input) {
		done := maps.Clone(pr12(in).JobDoneAt)
		if done == nil {
			done = map[string]time.Time{}
		}
		done[job] = onDay(h, m)
		pr12(in).JobDoneAt = done
	}
}

// judged records an agent verdict on build of PR #12 at abc123 on the open run.
func judged(answer string) func(*Input) {
	return func(in *Input) {
		d := askedRerun(head12, jobBuild, answer)
		d.Decider, d.By = decision.KindAgent, ""
		row5(in).Decision = d.JSON()
	}
}

// summaryCase is one mutation of the red base and the summary it must give.
type summaryCase struct {
	name   string
	mutate func(*Input)
	want   []string
}

// checkAgent compares the summary of each case, under decider agent with build red.
func checkAgent(t *testing.T, tests []summaryCase) {
	t.Helper()
	for _, tt := range tests {
		if s := redSummary(t, all(agentCIRerun, failedJobs(jobBuild), tt.mutate)); !reflect.DeepEqual(s, tt.want) {
			t.Errorf("%s: summary = %q, want %q", tt.name, s, tt.want)
		}
	}
}

// Under decider agent the reruns count per PR over its heads, next to the fix-pr runs: at one
// ceiling the other route goes on without the judge, at both a human is asked once about the job.
// Red when the reruns count per head, a ceiling asks the judge, or one ceiling closes both routes.
func TestAgentCeilings(t *testing.T) {
	asked := func(in *Input) {
		addRows(in, runs.Row{ID: 92, Issue: 7, Outcome: runs.Question, Reason: ciRerunArg(12, head12, jobBuild)})
	}
	checkAgent(t, []summaryCase{
		{"none", func(*Input) {}, []string{agentJudges(jobBuild)}},
		{"two reruns, two fixes", all(reruns("h1", "h2"), func(in *Input) { addRows(in, fixRows("fixpr:12:s1", "fixpr:12:s2")...) }),
			[]string{agentJudges(jobBuild)}},
		{"three reruns", threeReruns, fixPR12("reason_pr_red:")},
		{"three fixes", ceiling, []string{string(KindRerunJob) + "::"}},
		{"both", all(threeReruns, ceiling), []string{ciRerunAsks(jobBuild)}},
		{"both, asked before", all(threeReruns, ceiling, asked), []string{"return:reason_pr_red_ceiling:"}},
		{"no job", failedJobs(), fixPR12("reason_pr_red:")},
	})
}

// The rerun at the fix-pr ceiling replaces the run: it closes run 5 and carries a Decision of the
// rule with the ceiling as its reason; the Question at both ceilings names both. Red when the rerun
// leaves the run open, claims an agent judged, or posts without a reason.
func TestAgentCeilingActions(t *testing.T) {
	decide := func(m func(*Input)) Action {
		in := loadInput(t, "settle-green-pr-done")
		all(red, agentCIRerun, failedJobs(jobBuild), m)(&in)
		return only(t, withoutNoteDone(Decide(in)))
	}
	a := decide(ceiling)
	want := Action{Kind: KindRerunJob, RunID: 5, TriggerKey: ciRerunKey(12, head12, jobBuild), Command: cmdDecision,
		Branch: rerunBranch, SessionID: session5, PR: 12, HeadSHA: head12, Job: jobBuild, End: true}
	view := Action{Kind: a.Kind, RunID: a.RunID, TriggerKey: a.TriggerKey, Command: a.Command, Branch: a.Branch,
		SessionID: a.SessionID, PR: a.PR, HeadSHA: a.HeadSHA, Job: a.Job, End: a.End}
	if !reflect.DeepEqual(view, want) {
		t.Errorf("got %+v, want %+v", view, want)
	}
	if a.Decision == nil || a.Decision.Decider != decision.KindRule || a.Decision.Answer != decision.AnswerFlaky ||
		!strings.Contains(a.Note, protocol.Heading("reason_ci_rerun_fix_ceiling", "nl")) {
		t.Errorf("Decision %+v, note %q, want a flaky of the rule at the fix-pr ceiling", a.Decision, a.Note)
	}
	if q := decide(all(threeReruns, ceiling)); q.Note != protocol.Heading("reason_ci_rerun_ceilings", "nl") {
		t.Errorf("note %q, want both ceilings", q.Note)
	}
}

// While the rerun of its own row has no newer result on the same head, the row stays open and no
// rule fires: no fix-pr run for any cause, no judge, no timeout. A newer result of that job, of
// whatever colour, or another head ends the wait. Red when an old red or another job's result
// counts as the result of the rerun, or the hold lets a later rule through.
func TestAgentNoFixWhileRerunRuns(t *testing.T) {
	short := func(in *Input) { in.MaxRuntime = Duration(10 * time.Minute) }
	two := failedJobs(jobBuild, jobTest)
	pending := func(in *Input) { pr12(in).Checks = "PENDING" }
	green := func(in *Input) { pr12(in).Checks = "SUCCESS" }
	checkAgent(t, []summaryCase{
		{"old red", all(openRerun(head12), doneAt(jobBuild, 11, 30), short), []string{}},
		{"no time", openRerun(head12), []string{}},
		{"only another job ended", all(openRerun(head12), two, doneAt(jobTest, 11, 50)), []string{}},
		{"conflict while it runs", all(openRerun(head12), pending, conflict, failedJobs()), []string{}},
		{"red again", all(openRerun(head12), doneAt(jobBuild, 11, 50)), fixPR12("reason_pr_red:")},
		{"passed, another red", all(openRerun(head12), failedJobs(jobTest), doneAt(jobBuild, 11, 50)), []string{agentJudges(jobTest)}},
		{"passed before the row, another red", all(openRerun(head12), failedJobs(jobTest), doneAt(jobBuild, 11, 30)),
			[]string{agentJudges(jobTest)}},
		{"green with a review", all(openRerun(head12), green, roborev, failedJobs()), fixPR12("reason_pr_roborev:")},
		{"another head", openRerun("old111"), []string{agentJudges(jobBuild)}},
	})
}

// A rerun without a newer result after an hour goes to a human, on the row of the rerun, as a
// COULD NOT CHECK; at exactly an hour it still waits. Red when the wait never ends, ends early, or
// the Question reads as a judgment.
func TestAgentStaleRedTimesOut(t *testing.T) {
	in := loadInput(t, "settle-green-pr-done")
	all(red, agentCIRerun, failedJobs(jobBuild), openRerun(head12), doneAt(jobBuild, 11, 30))(&in)
	in.Now = onDay(12, 45)
	if got := Decide(in); len(got) != 0 {
		t.Fatalf("after 60 minutes: got %+v, want nothing", got)
	}
	in.Now = onDay(12, 46)
	a := only(t, Decide(in))
	if a.Kind != KindDecisionQuestion || a.RunID != 6 || a.Job != jobBuild || !strings.Contains(a.Note, "COULD NOT CHECK") {
		t.Errorf("got %+v, want the Question on row 6 about build with COULD NOT CHECK", a)
	}
}

// A rerun that hangs leaves the checks pending, so the PR has no fix-pr cause; it still waits an
// hour and then asks, and a newer result of the job ends the wait. Red when only a red PR is
// watched, so the hang ends in a timeout without COULD NOT CHECK.
func TestAgentPendingRerunTimesOut(t *testing.T) {
	in := loadInput(t, "settle-green-pr-done")
	all(agentCIRerun, openRerun(head12))(&in)
	pr12(&in).Checks = "PENDING"
	in.MaxRuntime = Duration(30 * time.Minute)
	in.Now = onDay(12, 45)
	if got := Decide(in); len(got) != 0 {
		t.Fatalf("after 60 minutes: got %+v, want nothing", got)
	}
	in.Now = onDay(12, 46)
	a := only(t, Decide(in))
	if a.Kind != KindDecisionQuestion || a.RunID != 6 || !strings.Contains(a.Note, "COULD NOT CHECK") {
		t.Errorf("got %+v, want the Question on row 6 with COULD NOT CHECK", a)
	}
	doneAt(jobBuild, 11, 50)(&in)
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"return:reason_timeout:"}) {
		t.Errorf("newer result: summary %q, want the plain timeout", s)
	}
}

// Jobs the tick could not read are no decision: a red PR waits, also with a recorded flaky, until
// the run's time limit; the limit still ends it. Red when a failed read starts fix-pr (a silent red).
func TestAgentUnreadJobsHold(t *testing.T) {
	checkAgent(t, []summaryCase{
		{"no verdict", unreadJobs, []string{}},
		{"recorded flaky", all(judged(decision.AnswerFlaky), unreadJobs), []string{}},
		{"time limit", all(unreadJobs, func(in *Input) { in.MaxRuntime = Duration(time.Hour) }), []string{"return:reason_timeout:"}},
		{"rule", all(unreadJobs, func(in *Input) { in.Repos[0].Deciders = nil }), fixPR12("reason_pr_red:")},
	})
}

// The ceiling per head is for decider human: under agent a human flaky still reruns with three
// reruns on the head. Red when answerCIRerun gives the issue back under agent.
func TestAgentHumanFlakyIgnoresHeadCeiling(t *testing.T) {
	in := ciRerunQuestionInput(t, head12, decision.AnswerFlaky)
	all(agentCIRerun, spentJob("a"), spentJob("b"), spentJob(jobTest))(&in)
	if a := only(t, Decide(in)); a.Kind != KindRerunJob || a.Job != jobBuild {
		t.Errorf("got %+v, want the rerun of build", a)
	}
}

// A human flaky on a job already rerun on this head, by the asking row itself (a stale rerun) or an
// earlier one (both ceilings), reruns it under a key of its own, which counts as a rerun of that
// job; once that key is spent the answer acts no more, and a refused rerun gives the issue back.
// Red when the spent key of the first rerun gives the issue back, or the new key escapes the count.
func TestAgentHumanFlakyRerunsSpentJob(t *testing.T) {
	for name, before := range map[string]func(*Input){
		"stale": func(in *Input) {
			row5(in).TriggerKey, row5(in).Command = ciRerunKey(12, head12, jobBuild), cmdDecision
		},
		"both ceilings": func(in *Input) {
			row := rerunRow(head12, runs.Handoff, "")
			row.StartedAt = onDay(9, 0)
			addRows(in, row)
		},
	} {
		in := ciRerunQuestionInput(t, head12, decision.AnswerFlaky)
		all(agentCIRerun, before)(&in)
		a := only(t, Decide(in))
		if a.Kind != KindRerunJob || a.Job != jobBuild || a.HeadSHA != head12 || a.TriggerKey == ciRerunKey(12, head12, jobBuild) {
			t.Fatalf("%s: got %+v, want the rerun of build under another key", name, a)
		}
		checkRerunAgain(t, name, in, a.TriggerKey)
	}
}

// checkRerunAgain checks what the closed row under key, a second rerun of build for the answer in
// in, means for the next tick.
func checkRerunAgain(t *testing.T, name string, in Input, key string) {
	t.Helper()
	again := rerunRow(head12, runs.Done, "")
	again.ID, again.TriggerKey = 7, key
	addRows(&in, again)
	h := in.Repos[0].History // addRows puts the newest first
	if perPR, perHead := rerunsOnPR(h, 7, 12), rerunsOnHead(h, 7, 12, head12); perPR != 2 || perHead != 2 {
		t.Errorf("%s: %d reruns on the PR, %d on the head, want 2 and 2", name, perPR, perHead)
	}
	if _, _, job, _ := rerunOf(h[0], 7); job != jobBuild {
		t.Errorf("%s: rerunOf job %q, want build", name, job)
	}
	if got := Decide(in); len(got) != 0 {
		t.Errorf("%s, rerun ran: got %+v, want nothing", name, got)
	}
	h[0].Outcome, h[0].Reason = runs.Returned, rerunRefused+"HTTP 403"
	if s := summary(Decide(in)); !reflect.DeepEqual(s, []string{"return:reason_ci_rerun_failed:"}) {
		t.Errorf("%s, rerun refused: summary %q, want the issue back", name, s)
	}
}

// Under agent a human flaky waits while a job on the head still runs or the jobs could not be read,
// as the forge refuses the rerun, but not for ever. A job that is no longer red is not rerun: the
// decision row takes the PR. Red when the answer meets a 403, waits without end, or gives back a
// PR whose job passed in the meantime.
func TestAgentHumanFlakyWaitsForJobs(t *testing.T) {
	running := func(in *Input) { pr12(in).JobsPending = true }
	late := func(in *Input) { in.Now = onDay(11, 30).Add(rerunAnswerWait + time.Minute) }
	for _, tt := range []struct {
		name   string
		mutate func(*Input)
		want   []string
	}{
		{"running job", running, []string{}},
		{"pending checks", func(in *Input) { pr12(in).Checks = "PENDING" }, []string{}},
		{"unread", unreadJobs, []string{}},
		{"running too long", all(running, late), []string{string(KindRerunJob) + "::"}},
		{"passed", all(failedJobs(), func(in *Input) { pr12(in).Checks = "SUCCESS" }), []string{string(KindClaimDecision) + "::"}},
		{"passed, another red", failedJobs(jobTest), []string{string(KindClaimDecision) + "::"}},
		{"human decider", all(running, humanCIRerun), []string{string(KindRerunJob) + "::"}},
	} {
		in := ciRerunQuestionInput(t, head12, decision.AnswerFlaky)
		in.Now = onDay(12, 0)
		all(agentCIRerun, tt.mutate)(&in)
		if s := summary(Decide(in)); !reflect.DeepEqual(s, tt.want) {
			t.Errorf("%s: summary %q, want %q", tt.name, s, tt.want)
		}
	}
}

// While another job on the head still runs, a red job is not judged, asked about or rerun, and a
// recorded flaky waits; the time limit of the run ends it. A recorded red needs no wait, nor does the fix-pr
// route at the rerun ceiling. Red when a rerun meets a running workflow, or the hold has no end.
func TestAgentPendingJobHolds(t *testing.T) {
	running := func(in *Input) { pr12(in).JobsPending = true }
	checkAgent(t, []summaryCase{
		{"no verdict", running, []string{}},
		{"recorded flaky", all(judged(decision.AnswerFlaky), running), []string{}},
		{"fix ceiling", all(ceiling, running), []string{}},
		{"both ceilings", all(threeReruns, ceiling, running), []string{}},
		{"time limit", all(running, func(in *Input) { in.MaxRuntime = Duration(time.Hour) }), []string{"return:reason_timeout:"}},
		{"recorded red", all(judged(decision.AnswerRed), running), fixPR12("reason_ci_rerun_red:" + jobBuild)},
		{"rerun ceiling", all(threeReruns, running), fixPR12("reason_pr_red:")},
	})
}

// After the rerun of its own row ended, a red PR without one red check is the old red, read before
// the result: the run waits a tick. An older result, or a red check that is no job (a commit
// status), is a real red. Red when a fix-pr run starts on a PR that is green, or a red status waits.
func TestAgentStaleRollupHolds(t *testing.T) {
	passed := all(openRerun(head12), failedJobs(), doneAt(jobBuild, 11, 50), func(in *Input) { pr12(in).NoRedCheck = true })
	now := func(h, m int) func(*Input) { return func(in *Input) { in.Now = onDay(h, m) } }
	checkAgent(t, []summaryCase{
		{"just passed", all(passed, now(11, 52)), []string{}},
		{"red status", all(passed, now(11, 52), func(in *Input) { pr12(in).NoRedCheck = false }), fixPR12("reason_pr_red:")},
		{"still red later", all(passed, now(12, 1)), fixPR12("reason_pr_red:")},
		{"no rerun", all(failedJobs(), doneAt(jobBuild, 11, 50), now(11, 52), func(in *Input) { pr12(in).NoRedCheck = true }),
			fixPR12("reason_pr_red:")},
	})
}

// At both ceilings the Question is about a job not yet rerun on this head when there is one. Red
// when it names the first red job whatever its reruns.
func TestAgentCeilingsPreferUnspentJob(t *testing.T) {
	checkAgent(t, []summaryCase{
		{"one unspent", all(ceiling, reruns("h1", "h2", head12), failedJobs(jobBuild, jobTest)), []string{ciRerunAsks(jobTest)}},
		{"all spent", all(ceiling, reruns("h1", "h2", head12)), []string{ciRerunAsks(jobBuild)}},
	})
}

// While [decisions] cannot be read, a run that carries a ci-rerun decision of the agent or the rule,
// and the row of a rerun a human asked for, wait until the time limit: the decider is unknown, not
// gone. Green checks and a run without such a decision keep their route. Red when an outage starts a
// fix-pr run during a rerun or drops a recorded flaky.
func TestDecisionsDownHoldsRerun(t *testing.T) {
	down := func(in *Input) { in.Repos[0].DecisionsErr, in.Repos[0].Deciders = "unreadable", nil }
	by := func(kind decision.DeciderKind) func(*Input) {
		return func(in *Input) {
			d := askedRerun(head12, jobBuild, decision.AnswerFlaky)
			d.Decider, d.By = kind, ""
			in.Repos[0].History[0].Decision = d.JSON()
		}
	}
	humanOnRun := func(in *Input) { row5(in).Decision = askedRerun(head12, jobBuild, decision.AnswerFlaky).JSON() }
	checkAgent(t, []summaryCase{
		{"recorded flaky", all(judged(decision.AnswerFlaky), down), []string{}},
		{"rerun of the agent", all(openRerun(head12), by(decision.KindAgent), down), []string{}},
		{"rerun of the rule", all(openRerun(head12), by(decision.KindRule), down), []string{}},
		{"rerun of a human", all(openRerun(head12), down), []string{}},
		{"time limit", all(openRerun(head12), down, func(in *Input) { in.MaxRuntime = Duration(5 * time.Minute) }),
			[]string{"return:reason_timeout:"}},
		{"human record, no rerun row", all(humanOnRun, down), fixPR12("reason_pr_red:")},
		{"green with a review", all(openRerun(head12), down, roborev, func(in *Input) { pr12(in).Checks = "SUCCESS" }),
			fixPR12("reason_pr_roborev:")},
		{"no record", down, fixPR12("reason_pr_red:")},
	})
}

// A job whose rerun came back red on the same head goes to fix-pr, not to the judge again; another
// red job is still judged. Red when the spent rerun key of a head is ignored.
func TestAgentSameJobRedTwiceNoSecondJudge(t *testing.T) {
	checkAgent(t, []summaryCase{
		{"same head", reruns(head12), fixPR12("reason_pr_red:")},
		{"other job", all(reruns(head12), failedJobs(jobBuild, jobTest)), []string{agentJudges(jobTest)}},
		{"other head", reruns("h1"), []string{agentJudges(jobBuild)}},
	})
}

// A verdict on the open run is carried out on the next tick, without the judge: flaky reruns the
// job, red starts fix-pr with the ci-rerun reason; one about another head, or a flaky whose rerun ran,
// is spent. Red when the judge runs twice on one verdict or a verdict outlives its head.
func TestAgentVerdictIsCarriedOut(t *testing.T) {
	checkAgent(t, []summaryCase{
		{"flaky", judged(decision.AnswerFlaky), []string{string(KindRerunJob) + "::"}},
		{"red", judged(decision.AnswerRed), fixPR12("reason_ci_rerun_red:" + jobBuild)},
		{"flaky, rerun ran", all(judged(decision.AnswerFlaky), reruns(head12)), fixPR12("reason_pr_red:")},
		{"other head", all(judged(decision.AnswerRed), func(in *Input) { pr12(in).HeadSHA = headMoved }),
			[]string{string(KindCIRerunJudge) + "::" + ciRerunArg(12, headMoved, jobBuild)}},
	})
	in := loadInput(t, "settle-green-pr-done")
	all(red, agentCIRerun, failedJobs(jobBuild), judged(decision.AnswerFlaky))(&in)
	a := only(t, withoutNoteDone(Decide(in)))
	if a.Decision != nil || a.RowDecision != row5(&in).Decision || a.RunID != 5 {
		t.Errorf("got %+v, want the rerun with the verdict as row record and no second Decision", a)
	}
}

// The rerun that replaces a run frees its slot and leaves the issue owned: nothing else starts in the
// tick. The judge frees nothing. Red when the rerun reads as a free issue or the slot stays taken.
func TestAgentRerunFreesSlot(t *testing.T) {
	for kind, m := range map[Kind]func(*Input){KindRerunJob: judged(decision.AnswerFlaky), KindCIRerunJudge: func(*Input) {}} {
		in := loadInput(t, "settle-green-pr-done")
		all(red, agentCIRerun, failedJobs(jobBuild), m)(&in)
		var got []planned
		for _, p := range decideIssue(in, in.Repos[0], *item7(&in)) {
			if p.Kind != KindNoteDone {
				got = append(got, p)
			}
		}
		if len(got) != 1 || got[0].Kind != kind || got[0].frees != (kind == KindRerunJob) {
			t.Errorf("%s: got %+v, want it alone, freeing the slot only for a rerun", kind, got)
		}
	}
}

// The judge action carries the log of its job and the earlier reruns and fixes of the PR. Red when
// apply would have to read them again or another job's log goes along.
func TestJudgeActionCarriesLogAndHistory(t *testing.T) {
	in := loadInput(t, "settle-green-pr-done")
	fix := fixRows("fixpr:12:s1")
	fix[0].Cause = "reason_pr_roborev"
	all(red, agentCIRerun, failedJobs(jobBuild, jobTest), reruns("h1", head12), func(in *Input) {
		addRows(in, fix...)
		pr12(in).FailedJobLogs = map[string]string{jobBuild: "other", jobTest: jobLog}
	})(&in)
	a := only(t, withoutNoteDone(Decide(in)))
	if a.Kind != KindCIRerunJudge || a.Job != jobTest || a.Log != jobLog || a.PR != 12 || a.HeadSHA != head12 || a.RunID != 5 {
		t.Errorf("got %+v, want the judge about test with its log", a)
	}
	if want := []string{"build red again", "build on an earlier head"}; !reflect.DeepEqual(a.Reruns, want) {
		t.Errorf("Reruns = %q, want %q", a.Reruns, want)
	}
	if want := []string{"reason_pr_roborev handoff"}; !reflect.DeepEqual(a.Fixes, want) {
		t.Errorf("Fixes = %q, want %q", a.Fixes, want)
	}
}

// The JSON of a judge action and of its PR holds no job log, which may carry a secret. Red when the
// log gets a JSON name and can land in a stored document.
func TestJobLogIsNotSerialized(t *testing.T) {
	for _, v := range []any{judgeAction(5), forge.PR{FailedJobLogs: map[string]string{jobBuild: jobLog}}} {
		if b, err := json.Marshal(v); err != nil || strings.Contains(string(b), jobLog) {
			t.Errorf("JSON %s, %v holds the log", b, err)
		}
	}
}

// Without a decider, under rule, or while [decisions] cannot be read, a red PR keeps the fix-pr
// route, also with an open rerun row. Red when the agent steps act without decider agent.
func TestNoConfigKeepsRuleBehaviour(t *testing.T) {
	none := func(in *Input) { in.Repos[0].Deciders = nil }
	rule := func(in *Input) {
		in.Repos[0].Deciders = map[string]decision.DeciderKind{decision.PointCIRerun: decision.KindRule}
	}
	down := func(in *Input) { in.Repos[0].DecisionsErr = "unreadable" }
	checkAgent(t, []summaryCase{
		{"absent", none, fixPR12("reason_pr_red:")},
		{"rule", rule, fixPR12("reason_pr_red:")},
		{"decisions down", down, fixPR12("reason_pr_red:")},
		{"absent, open rerun", all(none, openRerun(head12)), fixPR12("reason_pr_red:")},
		{"absent, both ceilings", all(none, threeReruns, ceiling), []string{"return:reason_pr_red_ceiling:"}},
	})
}

// The judge is a claude call, so a pause drops it and a closed usage brake defers it; the run stays
// open without a fix-pr start or a time-out, also past its time limit, and is judged once the brake
// opens. It starts no run, so full slots and low memory let it through. Red when the judge passes a
// closed brake, or another rule ends the held run.
func TestAgentJudgeIsHeldByBrake(t *testing.T) {
	t.Parallel()
	low := 2.0
	overdue := func(in *Input) { in.MaxRuntime = Duration(time.Minute) }
	unread := func(in *Input) { pr12(in).JobDoneAt = nil }
	running := func(in *Input) { pr12(in).JobsPending = true }
	judge := []string{agentJudges(jobBuild)}
	paused := func(b *Brake) { b.Paused = true }
	usage := func(b *Brake) { b.SessionPct = 90 }
	for _, tt := range []struct {
		name   string
		brake  func(*Brake)
		mutate func(*Input)
		want   []string
	}{
		{"open", func(*Brake) {}, overdue, judge},
		{"paused", paused, overdue, []string{}},
		{"usage closed", usage, overdue, []string{"defer:usage: session 90%, week 10%:"}},
		{"usage not measured", func(b *Brake) { b.UsageMeasured = false }, overdue, []string{"defer:usage: not measured:"}},
		{"full slots, low memory", func(b *Brake) { b.InUse, b.MemAvailableGiB = 4, &low }, overdue, judge},
		{"paused, jobs unread", paused, all(overdue, unread), []string{}},
		{"usage closed, job running", usage, all(overdue, running), []string{}},
		{"open, jobs unread", func(*Brake) {}, all(overdue, unread), []string{"return:reason_timeout:"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := redSummary(t, all(agentCIRerun, failedJobs(jobBuild), tt.mutate, func(in *Input) {
				in.Brake = openBrake()
				tt.brake(in.Brake)
			}))
			if !reflect.DeepEqual(s, tt.want) {
				t.Errorf("summary = %q, want %q", s, tt.want)
			}
		})
	}
}
