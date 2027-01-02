package dispatch

import (
	"cmp"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// rerunResultWait is how long a rerun may go without a newer result before a human is asked.
const rerunResultWait = time.Hour

// rerunAnswerWait is how long a human flaky waits for the running jobs of the head before the rerun
// is tried all the same: the longest a GitHub job may run.
const rerunAnswerWait = 6 * time.Hour

// staleRedWait is how long after the newest job result a red PR without a red check may be the old
// red, read just before that result: a few ticks.
const staleRedWait = 10 * time.Minute

// ciRerunAgent is the ci-rerun step of fixPR for the run's own PR under decider agent: a verdict of
// the judge on this run is carried out, a running rerun holds the run while the checks are not green
// (holdForRerun), so do red checks whose jobs could not be read (holdJobs) and the old red of a
// rerun that ended (staleRed), and else ciRerunAgentStep decides on the next red job. ok false leaves
// pr to the plain fix-pr route. While [decisions] cannot be read only holdUndecided acts, whatever the
// deciders were.
func (c runCtx) ciRerunAgent(pr forge.PR) (Action, bool, *fixPRStart) {
	if c.decisionsDown {
		a, ok := c.holdUndecided(pr)
		return a, ok, nil
	}
	if c.deciders[decision.PointCIRerun] != decision.KindAgent {
		return Action{}, false, nil
	}
	reason, _, _ := c.fixCause(pr)
	if reason == reasonPRRed {
		if a, ok, fix := c.carryOutVerdict(pr); ok {
			return a, true, fix
		}
	}
	if pr.Checks != "SUCCESS" {
		if a, ok := c.holdForRerun(pr); ok {
			return a, true, nil
		}
	}
	if reason != reasonPRRed {
		return Action{}, false, nil
	}
	if pr.JobDoneAt == nil || c.staleRed(pr) {
		return c.holdJobs(), true, nil
	}
	a, ok := c.ciRerunAgentStep(pr)
	return a, ok, nil
}

// carryOutVerdict carries out the verdict of the judge on the run (ciRerunVerdict): a red is the fix-pr
// start, a flaky the rerun that replaces the run, once no job of the head runs. ok is false without one.
func (c runCtx) carryOutVerdict(pr forge.PR) (Action, bool, *fixPRStart) {
	job, answer := c.ciRerunVerdict(pr)
	switch answer {
	case decision.AnswerRed:
		return c.fixStart(pr, ciRerunRedReasons.no, plainLine(job))
	case decision.AnswerFlaky:
		if pr.JobsPending {
			return c.holdJobs(), true, nil
		}
		a := c.replaceByRerun(pr, job)
		a.RowDecision = c.row.Decision
		return a, true, nil
	}
	return Action{}, false, nil
}

// ownRerun is the job the run's row reran on the head of pr; ok is false for any other row.
func (c runCtx) ownRerun(pr forge.PR) (job string, ok bool) {
	number, head, job, ok := rerunOf(c.row, c.it.Issue)
	return job, ok && number == pr.Number && head == pr.HeadSHA
}

// holdJobs keeps the run open with the zero Action while the jobs of a red PR decide nothing yet:
// they could not be read, or one still runs and the forge refuses a rerun beside it. A recorded flaky
// may still hold, and a fix-pr run would be a red nobody gave. The next tick reads again
// (RepoInput.JobsUnsettled); the time limit of the run ends the wait, except while the brake holds the
// judge (holdsJudge): the run then waits for the brake, which may take longer than its time limit.
func (c runCtx) holdJobs() Action {
	if c.in.Brake.holdsJudge() {
		return Action{}
	}
	a, _ := c.timeout()
	return a
}

// holdUndecided holds the run, as holdJobs does, while [decisions] cannot be read, pr is not green and
// the run carries a ci-rerun decision to finish: it is the row of a rerun, whoever asked for it, or
// the judge or the rule recorded one on it. Which decider acts is unknown then, not absent.
func (c runCtx) holdUndecided(pr forge.PR) (Action, bool) {
	_, _, _, rerun := rerunOf(c.row, c.it.Issue)
	d, ok := decision.ParseRecord(c.row.Decision)
	recorded := ok && d.Point == decision.PointCIRerun && (d.Decider == decision.KindAgent || d.Decider == decision.KindRule)
	if pr.Checks == "SUCCESS" || !rerun && !recorded {
		return Action{}, false
	}
	return c.holdJobs(), true
}

// staleRed reports whether the red of pr is the old one of the rerun this row holds: that rerun has
// its result (holdForRerun let go), no check is red, and the newest result is at most staleRedWait
// old. Checks and the jobs are separate reads, so a result between them shows in the next tick. A red
// that stays after it is real: a workflow that could not start has no check.
func (c runCtx) staleRed(pr forge.PR) bool {
	if _, ok := c.ownRerun(pr); !ok || !pr.NoRedCheck {
		return false
	}
	var newest time.Time
	for _, done := range pr.JobDoneAt {
		if done.After(newest) {
			newest = done
		}
	}
	return c.in.Now.Sub(newest) <= staleRedWait
}

// ciRerunVerdict is the verdict of the judge on the open run (ciRerunJudge records it there) about
// a job that is still red on the head of pr; answer is "" without one. A flaky whose rerun key is
// spent was carried out: the row of a rerun carries the record of the flaky it ran for.
func (c runCtx) ciRerunVerdict(pr forge.PR) (job, answer string) {
	d, ok := decision.ParseRecord(c.row.Decision)
	if !ok || d.Point != decision.PointCIRerun || d.Decider != decision.KindAgent {
		return "", ""
	}
	for _, name := range pr.FailedJobs {
		if d.Object != decision.ObjectJobOf(pr.Number, pr.HeadSHA, name) {
			continue
		}
		if d.Answer == decision.AnswerFlaky && spentKey(c.history, ciRerunKey(pr.Number, pr.HeadSHA, name)) {
			return "", ""
		}
		return name, d.Answer
	}
	return "", ""
}

// holdForRerun holds the run while it is the row of a rerun on the head of pr and the forge shows no
// result of that job newer than the rerun, nor that the job is red no more (the row of a human flaky on
// a job that had passed reran nothing): no fix-pr run and no new decision may act on the old red.
// The zero Action keeps the run open (settleRow); past rerunResultWait it is the Question about the
// job. An issue has one open run, so no other row can hold a running rerun.
func (c runCtx) holdForRerun(pr forge.PR) (Action, bool) {
	job, ok := c.ownRerun(pr)
	done := pr.JobDoneAt[job]
	passed := !done.IsZero() && !pr.JobsPending && !redJob(pr, job)
	if !ok || passed || done.After(c.row.StartedAt) {
		return Action{}, false
	}
	if c.age() <= rerunResultWait {
		return Action{}, true
	}
	return c.askCIRerunNoted(pr, job, "reason_ci_rerun_stale"), true
}

// ciRerunAgentStep decides on the red jobs of pr, whose reruns and fix-pr runs count per PR, over
// all its heads. With the rerun ceiling reached the fix-pr route goes on (ok false). Else it takes the
// first job not rerun or asked about on this head; without one the fix-pr route goes on, and while
// another job runs the run waits (holdJobs). With the fix-pr ceiling reached the job is rerun without
// the judge, else the judge gets it. With both reached a human is asked, once per job and head, then
// also about a job already rerun on this head, which the answer can rerun again.
func (c runCtx) ciRerunAgentStep(pr forge.PR) (Action, bool) {
	noReruns := rerunsOnPR(c.history, c.it.Issue, pr.Number) >= maxRerunsPerPR
	noFixes := c.fixRunsOnPR(pr.Number) >= maxFixPRRuns
	if noReruns && !noFixes {
		return Action{}, false
	}
	job, ok := c.firstJob(pr, c.settledJob)
	if !ok && noReruns {
		job, ok = c.firstJob(pr, c.askedJob)
	}
	switch {
	case !ok:
		return Action{}, false
	case pr.JobsPending:
		return c.holdJobs(), true
	case noReruns:
		return c.askCIRerunNoted(pr, job, "reason_ci_rerun_ceilings"), true
	case noFixes:
		return c.rerunAtFixCeiling(pr, job), true
	}
	return c.judgeJob(pr, job), true
}

// rerunAtFixCeiling is the rerun of job without the judge: a flaky of the rule, which names the
// fix-pr ceiling.
func (c runCtx) rerunAtFixCeiling(pr forge.PR, job string) Action {
	a := c.replaceByRerun(pr, job)
	a.Decision = &decision.Decision{Point: decision.PointCIRerun, Object: decision.ObjectJobOf(pr.Number, pr.HeadSHA, job),
		Answer: decision.AnswerFlaky, Decider: decision.KindRule, Session: c.row.SessionID}
	a.Note = ciRerunReason(job, protocol.Heading("reason_ci_rerun_fix_ceiling", c.base.Language), c.base.Language)
	return a
}

// judgeJob is the KindCIRerunJudge about job of pr: the Question askCIRerun would post, which apply
// posts when the judge leaves the job to a human, with everything the judge reads.
func (c runCtx) judgeJob(pr forge.PR, job string) Action {
	a, _, _ := c.askCIRerun(pr, job)
	a.Kind, a.Log = KindCIRerunJudge, pr.FailedJobLogs[job]
	a.Reruns, a.Fixes = c.rerunLines(pr), c.fixLines(pr.Number)
	return a
}

// askCIRerunNoted is askCIRerun with the text of headings key note above the question.
func (c runCtx) askCIRerunNoted(pr forge.PR, job, note string) Action {
	a, _, _ := c.askCIRerun(pr, job)
	a.Note = protocol.Heading(note, c.base.Language)
	return a
}

// replaceByRerun is the KindRerunJob of job on the head of pr that closes the run: apply ends the run
// as a handoff and opens the decision row of the rerun, which then owns the PR.
func (c runCtx) replaceByRerun(pr forge.PR, job string) Action {
	a := decisionClaim(c.base, ciRerunKey(pr.Number, pr.HeadSHA, job), pr, c.row.SessionID)
	a.Kind, a.Job, a.RunID, a.End = KindRerunJob, job, c.row.ID, !processless(c.row)
	return a
}

// rerunLines are the earlier reruns on pr for the judge, oldest first: "<job> <outcome>".
func (c runCtx) rerunLines(pr forge.PR) []string {
	var out []string
	for _, row := range c.history {
		number, head, job, ok := rerunOf(row, c.it.Issue)
		if !ok || number != pr.Number {
			continue
		}
		outcome := "not red again"
		switch {
		case row.Outcome == runs.Returned:
			outcome = "gave no result"
		case head != pr.HeadSHA:
			outcome = "on an earlier head"
		case redJob(pr, job):
			outcome = "red again"
		}
		out = append(out, job+" "+outcome)
	}
	return out
}

// fixLines are the earlier fix-pr runs on PR pr for the judge, oldest first: "<cause> <outcome>".
func (c runCtx) fixLines(pr int) []string {
	var out []string
	for _, row := range c.history {
		if isFixPRRun(row, c.it.Issue, pr) {
			out = append(out, cmp.Or(row.Cause, "unknown cause")+" "+cmp.Or(string(row.Outcome), "ended"))
		}
	}
	return out
}
