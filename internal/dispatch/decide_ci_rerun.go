package dispatch

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// maxRerunsPerHead is how many ci-rerun decisions one head SHA of a PR may carry, over all its
// jobs; a job itself gets at most one (its key is spent).
const maxRerunsPerHead = 3

// maxRerunsPerPR is how many ci-rerun decisions one PR may carry over all its heads and jobs,
// under decider agent.
const maxRerunsPerPR = 3

// KindCIRerunJudge asks the judge of ci-rerun about the red job Job of PR on HeadSHA (Log, Reruns
// and Fixes are all it reads). Run RunID stays open, unless the judge leaves the job to a human,
// and also while the pause or the usage brake holds the judge back (Brake.apply).
const KindCIRerunJudge Kind = "ci_rerun_judge"

// rerunRefused starts the close reason of a decision row whose rerun the forge refused; the error
// follows it.
const rerunRefused = "rerun refused: "

// headerJob is the header field of the ci-rerun Question that names the red job.
const headerJob = "job"

// reasonPRRed is the fix-pr cause of red checks.
const reasonPRRed = "reason_pr_red"

// ciRerunArg is the close reason of a run that asked the ci-rerun Question about job on PR pr at
// head: the answer finds the asking row by it.
func ciRerunArg(pr int, head, job string) string {
	return decision.PointCIRerun + ":" + decision.ObjectJobOf(pr, head, job)
}

// ciRerunKey is the decision key of ci-rerun about job on PR pr at head.
func ciRerunKey(pr int, head, job string) string {
	return decision.Key(decision.PointCIRerun, decision.ObjectJobOf(pr, head, job))
}

// rerunAgainMark separates the head in a ciRerunAgainKey from its asking row; no SHA holds it.
const rerunAgainMark = "~"

// ciRerunAgainKey is the key of one more rerun of job on PR pr at head, for the human flaky on the
// Question that row asking asked after the key of the first rerun was spent. rerunOf reads it as
// any rerun of job on head.
func ciRerunAgainKey(pr int, head, job string, asking int64) string {
	return ciRerunKey(pr, head+rerunAgainMark+strconv.FormatInt(asking, 10), job)
}

// rerunsOnHead counts the decision rows of issue that hold a ci-rerun key of PR pr at head, any
// job.
func rerunsOnHead(history []runs.Row, issue, pr int, head string) int {
	n := 0
	for _, row := range history {
		if p, h, _, ok := rerunOf(row, issue); ok && p == pr && h == head {
			n++
		}
	}
	return n
}

// ciRerunRequest is the red job of the run's own PR pr to ask the ci-rerun Question about: the
// first of pr.FailedJobs whose key is not spent on its head and that no run asked about on it. ok only while the effective decider
// of ci-rerun is human (an absent one is rule: the fix-pr route) and the cause of pr is red
// checks. ceiling is true when the head already carries maxRerunsPerHead decisions: the job then
// goes to a human, not to a rerun or the fix-pr route. Without such a job the fix-pr route takes
// over, so no job is asked about twice on one head, whatever the answer was: a red or a free text
// leaves no row under the key.
func (c runCtx) ciRerunRequest(pr forge.PR) (job string, ceiling, ok bool) {
	if c.deciders[decision.PointCIRerun] != decision.KindHuman {
		return "", false, false
	}
	if reason, _, _ := c.fixCause(pr); reason != reasonPRRed {
		return "", false, false
	}
	job, ok = c.firstJob(pr, c.settledJob)
	return job, ok && rerunsOnHead(c.history, c.it.Issue, pr.Number, pr.HeadSHA) >= maxRerunsPerHead, ok
}

// firstJob is the first red job of pr that skip does not skip.
func (c runCtx) firstJob(pr forge.PR, skip func(pr forge.PR, job string) bool) (string, bool) {
	for _, name := range pr.FailedJobs {
		if !skip(pr, name) {
			return name, true
		}
	}
	return "", false
}

// askedJob reports whether a run asked the ci-rerun Question about job on the head of pr.
func (c runCtx) askedJob(pr forge.PR, job string) bool {
	return askedJobBefore(c.history, c.it.Issue, ciRerunArg(pr.Number, pr.HeadSHA, job))
}

// settledJob reports whether job needs no new decision on the head of pr: its key is spent or a run
// asked about it.
func (c runCtx) settledJob(pr forge.PR, job string) bool {
	return spentKey(c.history, ciRerunKey(pr.Number, pr.HeadSHA, job)) || c.askedJob(pr, job)
}

// redJob reports whether job is one of the red jobs of pr.
func redJob(pr forge.PR, job string) bool { return slices.Contains(pr.FailedJobs, job) }

// ciRerun is the ci-rerun step of fixPR for pr: the Question about the job of ciRerunRequest, or
// at its ceiling the issue back with reason_ci_rerun_ceiling. ok is false without such a job.
func (c runCtx) ciRerun(pr forge.PR) (Action, bool) {
	job, ceiling, ok := c.ciRerunRequest(pr)
	switch {
	case !ok:
		return Action{}, false
	case ceiling:
		return c.returned("reason_ci_rerun_ceiling", ""), true
	}
	a, _, _ := c.askCIRerun(pr, job)
	return a, true
}

// askCIRerun closes the run on the ci-rerun Question about job on pr at its head, which carries no
// session (an answer never resumes one). The row's record keeps the session of the run.
func (c runCtx) askCIRerun(pr forge.PR, job string) (Action, bool, *fixPRStart) {
	a := c.closed(runs.Question)
	a.Kind, a.ReasonArg = KindDecisionQuestion, ciRerunArg(pr.Number, pr.HeadSHA, job)
	a.PR, a.HeadSHA, a.PRURL, a.Job = pr.Number, pr.HeadSHA, pr.URL, job
	a.Decision = &decision.Decision{Point: decision.PointCIRerun, Object: decision.ObjectJobOf(pr.Number, pr.HeadSHA, job),
		Decider: decision.KindHuman, Session: c.row.SessionID}
	return a, true, nil
}

// renderCIRerunQuestion is the 🤖 Question about ci-rerun for job a.Job of PR a.PR on a.HeadSHA, a
// hands question (need: do): point, pr, head and job in the header, no sha and no session footer,
// so an answer resumes no session. The job in the header is for the reader only: the answer takes
// the object from the asking row. a.Note when set, the fixed question of the point and its answer
// hint follow, then the PR's link.
func renderCIRerunQuestion(a Action) string {
	lines := []string{
		protocol.Robot + " " + protocol.Heading("kind_question", a.Language),
		"need: " + protocol.NeedDo,
		"point: " + decision.PointCIRerun,
		"pr: " + strconv.Itoa(a.PR),
		"head: " + strings.Join(strings.Fields(a.HeadSHA), ""),
		headerJob + ": " + strings.Join(strings.Fields(a.Job), " "), "",
	}
	if a.Note != "" {
		lines = append(lines, a.Note, "")
	}
	lines = append(lines,
		decision.QuestionLine(decision.PointCIRerun, a.Language), "",
		protocol.Heading("decision_answer_hint_ci_rerun", a.Language))
	if a.PRURL != "" {
		lines = append(lines, "", a.PRURL)
	}
	return strings.Join(lines, "\n")
}

// RerunCandidate reports whether the tick reads the failed jobs of pr for ci-rerun: an open PR
// with red checks of this repository, on a branch git may see that is not trunk. Which run owns
// it is decide's to tell (ownOpenPR).
func RerunCandidate(pr forge.PR, trunk string) bool {
	return pr.State == "OPEN" && redChecks(pr) && !pr.CrossRepo && ValidBranch(pr.HeadRef) && pr.HeadRef != trunk
}

// RerunRunning reports whether an open run of history is the rerun of a job on the head of pr, whose
// result decide waits for under decider agent (holdForRerun), also while the checks are pending.
func RerunRunning(history []runs.Row, pr forge.PR) bool {
	return pr.State == "OPEN" && slices.ContainsFunc(history, func(r runs.Row) bool {
		number, head, _, ok := rerunOf(r, r.Issue)
		return ok && r.Open && number == pr.Number && head == pr.HeadSHA
	})
}

// JobsUnsettled reports whether decide may hold a red PR of an item for decider agent on its jobs: the
// tick could not read them, one still runs (holdJobs), or the PR of a rerun shows no red check
// (staleRed). The PR may stay red when that ends, so only a new gather sees it. The tick never
// reads the jobs of the other PRs (scheduled, automatic), so those do not count.
func (r RepoInput) JobsUnsettled() bool {
	return r.Deciders[decision.PointCIRerun] == decision.KindAgent && slices.ContainsFunc(r.Snapshot.Items, func(it Item) bool {
		return slices.ContainsFunc(it.PRs, func(pr forge.PR) bool {
			return RerunCandidate(pr, r.DefaultBranch) &&
				(pr.JobDoneAt == nil || pr.JobsPending || pr.NoRedCheck && RerunRunning(r.History, pr))
		})
	})
}

// askedJobBefore reports whether a run of issue closed on the ci-rerun Question with close reason
// arg (ciRerunArg).
func askedJobBefore(history []runs.Row, issue int, arg string) bool {
	return slices.ContainsFunc(history, func(r runs.Row) bool {
		return r.Issue == issue && !r.Open && r.Outcome == runs.Question && r.Reason == arg
	})
}

// ciRerunQuestion reports whether h is the 🤖 Vraag on ci-rerun: point, PR, head and job.
func ciRerunQuestion(h protocol.Header) bool {
	return pointQuestion(h, decision.PointCIRerun) && h.Fields[headerJob] != ""
}

// readAnswer is how an answer to Question h reads: an answer id of ci-rerun other than human (at
// decider human, human is no answer: the Question stays open), else a yes or a no.
func readAnswer(h protocol.Header) func(string) (string, string, bool) {
	if !ciRerunQuestion(h) {
		return decision.ParseAnswer
	}
	point, _ := decision.Lookup(decision.PointCIRerun)
	return func(body string) (string, string, bool) {
		answer, reason, ok := decision.ParseChoice(point, body)
		return answer, reason, ok && answer != decision.AnswerHuman
	}
}

// askedJob is the job of the ci-rerun Question about PR pr on head that row r asked: its record
// names point ci-rerun and object job:<pr>@<head>:<job>, and its close reason is ciRerunArg of
// that job. The job comes from the row, never from the comment.
func askedJob(r runs.Row, pr int, head string) (string, bool) {
	d, ok := decision.ParseRecord(r.Decision)
	if !ok || d.Point != decision.PointCIRerun {
		return "", false
	}
	p, h, job, ok := decision.ParseObjectJob(d.Object)
	if !ok || p != pr || h != head || r.Reason != ciRerunArg(pr, head, job) {
		return "", false
	}
	return job, true
}

// asksCIRerun reports whether r is a run of this issue that closed on the ci-rerun Question about
// a job of PR pr on head (askedJob). Any command can ask it: an agent run, a push row, a decision
// row.
func (c issueCtx) asksCIRerun(r runs.Row, pr int, head string) bool {
	if r.Issue != c.it.Issue || r.Outcome != runs.Question {
		return false
	}
	_, ok := askedJob(r, pr, head)
	return ok
}

// answerCIRerun is the plan of the human answer d with reason, given at, to the ci-rerun Question
// about job of PR pr on head, which the row asked put. A red is the fix-pr route of a no, under the
// ci-rerun reasons. A flaky reruns the job once on the head of the decision (planRerun), while the PR
// stands open on that head and the head carries fewer than maxRerunsPerHead decisions; at the
// ceiling the issue goes back with d. A job rerun before the Question reruns under a key of its own
// (flakyKey). A spent key acts no more, unless its rerun failed (rerunFailed). Decider agent has no
// ceiling per head, as there the human was asked because of its own ceilings, and waits for the jobs of
// the head (rerunSettled). A PR on another head reruns nothing: the flaky opens the decision row
// under the key of the asked head (claimDecision), which owns the PR and asks again about the new head.
func (c issueCtx) answerCIRerun(pr int, head, job, reason string, d decision.Decision, asked runs.Row, at time.Time) (planned, bool) {
	if d.Answer == decision.AnswerRed {
		return c.decisionNo(pr, head, d.Session, reason, d, ciRerunRedReasons)
	}
	key := c.flakyKey(pr, head, job, asked)
	open, ok := c.openPR(pr)
	switch {
	case c.spent(key):
		return c.rerunFailed(key)
	case !ok:
		return planned{}, false
	case open.HeadSHA != head:
		return c.claimDecision(key, open, "", d), true
	case c.repo.Deciders[decision.PointCIRerun] == decision.KindAgent:
		return c.rerunSettled(key, open, job, d, at)
	case rerunsOnHead(c.repo.History, c.it.Issue, pr, head) >= maxRerunsPerHead:
		p := c.returned("reason_ci_rerun_ceiling", "")
		p.Decision = &d
		return p, true
	}
	return c.planRerun(key, open, job, d), true
}

// rerunSettled is the rerun for the human flaky d under decider agent: nothing while a job of the head
// runs (jobsBusy), at most rerunAnswerWait after the answer. A job that is red no more is not rerun:
// the decision row alone (claimDecision) owns the PR, and the next tick judges what it shows.
func (c issueCtx) rerunSettled(key string, pr forge.PR, job string, d decision.Decision, at time.Time) (planned, bool) {
	switch {
	case jobsBusy(pr) && c.now.Sub(at) <= rerunAnswerWait:
		return planned{}, false
	case jobPassed(pr, job):
		return c.claimDecision(key, pr, d.Session, d), true
	}
	return c.planRerun(key, pr, job, d), true
}

// flakyKey is the key of the rerun for a human flaky on the Question row asked put about job on PR
// pr at head: ciRerunKey, or ciRerunAgainKey when the job was rerun on that head before the
// Question, by asked itself or an earlier row. A rerun after the Question is the answer carried out.
func (c issueCtx) flakyKey(pr int, head, job string, asked runs.Row) string {
	if slices.ContainsFunc(c.repo.History, func(r runs.Row) bool {
		p, h, j, ok := rerunOf(r, c.it.Issue)
		same := ok && ciRerunKey(p, h, j) == ciRerunKey(pr, head, job)
		return same && (r.ID == asked.ID || r.StartedAt.Before(asked.EndedAt))
	}) {
		return ciRerunAgainKey(pr, head, job, asked.ID)
	}
	return ciRerunKey(pr, head, job)
}

// jobsBusy reports whether a rerun on the head of pr would meet a running workflow, which the forge
// refuses, or may: the checks are pending, a job runs, or the jobs of a red PR could not be read.
func jobsBusy(pr forge.PR) bool {
	return pr.Checks == "PENDING" || pr.JobsPending || redChecks(pr) && pr.JobDoneAt == nil
}

// jobPassed reports whether job, red when a human was asked, is red no more on the head of pr.
func jobPassed(pr forge.PR, job string) bool {
	return pr.Checks == "SUCCESS" || pr.JobDoneAt != nil && !redJob(pr, job)
}

// rerunFailed gives the issue back when the row that holds key closed as returned under
// rerunRefused: the forge refused the rerun of its job, the answered Question stays the last turn
// and no row owns the PR. Any other row under key handled the answer: nothing.
func (c issueCtx) rerunFailed(key string) (planned, bool) {
	if slices.ContainsFunc(c.repo.History, func(r runs.Row) bool {
		return r.TriggerKey == key && !r.Open && r.Outcome == runs.Returned && strings.HasPrefix(r.Reason, rerunRefused)
	}) {
		return c.returned("reason_ci_rerun_failed", ""), true
	}
	return planned{}, false
}

// planRerun is the KindRerunJob of the flaky d about job on pr at its head under key: the decision
// row of claimDecision, with the session of the run that asked, plus the rerun of job on that head.
func (c issueCtx) planRerun(key string, pr forge.PR, job string, d decision.Decision) planned {
	p := c.claimDecision(key, pr, d.Session, d)
	p.Kind, p.Job = KindRerunJob, job
	return p
}

// rerunsOnPR counts the decision rows of issue that hold a ci-rerun key of PR pr, any head and
// any job.
func rerunsOnPR(history []runs.Row, issue, pr int) int {
	n := 0
	for _, row := range history {
		if p, _, _, ok := rerunOf(row, issue); ok && p == pr {
			n++
		}
	}
	return n
}

// rerunOf is the PR, head and job of row when it is the decision row of a ci-rerun key of issue, a
// ciRerunAgainKey included.
func rerunOf(row runs.Row, issue int) (pr int, head, job string, ok bool) {
	if row.Issue != issue || !isDecisionRow(row) {
		return 0, "", "", false
	}
	point, object, ok := decision.ParseKey(row.TriggerKey)
	if !ok || point != decision.PointCIRerun {
		return 0, "", "", false
	}
	pr, head, job, ok = decision.ParseObjectJob(object)
	head, _, _ = strings.Cut(head, rerunAgainMark)
	return pr, head, job, ok
}

// fixRunsOnPR counts the fix-pr runs of this issue on pr (fixPRRuns).
func (c runCtx) fixRunsOnPR(pr int) int { return fixPRRuns(c.history, c.it.Issue, pr) }
