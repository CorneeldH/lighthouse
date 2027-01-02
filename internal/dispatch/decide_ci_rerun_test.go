package dispatch

import (
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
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
	return func(in *Input) { pr12(in).FailedJobs = names }
}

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
	if s := redSummary(t, humanCIRerun); !reflect.DeepEqual(s, []string{fixClose12, "start:reason_pr_red:"}) {
		t.Errorf("summary = %q, want the fix-pr start", s)
	}
}

// A job whose key is spent on this head is not asked again: the next red job is; with every job
// spent the fix-pr route takes over. Red when ciRerunRequest ignores the key or its head.
func TestCIRerunSkipsSpentJob(t *testing.T) {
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
