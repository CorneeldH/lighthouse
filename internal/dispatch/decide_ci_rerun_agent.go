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

// ciRerunAgent is the ci-rerun step of fixPR for the run's own PR under decider agent: a verdict of
// the judge on this run is carried out, a running rerun holds the run while the checks are not green
// (holdForRerun), red checks whose jobs could not be read hold it until its time limit (holdUnread),
// and else ciRerunAgentStep decides on the next red job. ok false leaves pr to the plain fix-pr route.
func (c runCtx) ciRerunAgent(pr forge.PR) (Action, bool, *fixPRStart) {
	if c.deciders[decision.PointCIRerun] != decision.KindAgent || c.decisionsDown {
		return Action{}, false, nil
	}
	reason, _, _ := c.fixCause(pr)
	if reason == reasonPRRed {
		switch job, answer := c.ciRerunVerdict(pr); answer {
		case decision.AnswerRed:
			return c.fixStart(pr, ciRerunRedReasons.no, plainLine(job))
		case decision.AnswerFlaky:
			a := c.replaceByRerun(pr, job)
			a.RowDecision = c.row.Decision
			return a, true, nil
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
	if pr.JobDoneAt == nil {
		return c.holdUnread(), true, nil
	}
	a, ok := c.ciRerunAgentStep(pr)
	return a, ok, nil
}

// holdUnread keeps the run open with the zero Action, as red checks without their jobs decide
// nothing: a recorded flaky may still hold, and a fix-pr run would be a red nobody gave. The next
// tick reads again (RepoInput.JobsUnread); the time limit of the run ends the wait.
func (c runCtx) holdUnread() Action {
	a, _ := c.timeout()
	return a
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
// result of that job newer than the rerun: no fix-pr run and no new decision may act on the old red.
// The zero Action keeps the run open (settleRow); past rerunResultWait it is the Question about the
// job. An issue has one open run, so no other row can hold a running rerun.
func (c runCtx) holdForRerun(pr forge.PR) (Action, bool) {
	number, head, job, ok := rerunOf(c.row, c.it.Issue)
	if !ok || number != pr.Number || head != pr.HeadSHA || pr.JobDoneAt[job].After(c.row.StartedAt) {
		return Action{}, false
	}
	if c.age() <= rerunResultWait {
		return Action{}, true
	}
	return c.askCIRerunNoted(pr, job, "reason_ci_rerun_stale"), true
}

// ciRerunAgentStep decides on the red jobs of pr, whose reruns and fix-pr runs count per PR, over
// all its heads. With both ceilings reached a human is asked, once per job and head; with the rerun
// ceiling reached the fix-pr route goes on (ok false); with the fix-pr ceiling reached the job is
// rerun without the judge. Else the judge gets the first job not rerun or asked about on this head;
// without one the fix-pr route goes on.
func (c runCtx) ciRerunAgentStep(pr forge.PR) (Action, bool) {
	noReruns := rerunsOnPR(c.history, c.it.Issue, pr.Number) >= maxRerunsPerPR
	noFixes := c.fixRunsOnPR(pr.Number) >= maxFixPRRuns
	if noReruns && noFixes {
		job, ok := c.firstJob(pr, c.askedJob)
		if !ok {
			return Action{}, false
		}
		return c.askCIRerunNoted(pr, job, "reason_ci_rerun_ceilings"), true
	}
	job, ok := c.firstJob(pr, c.settledJob)
	if noReruns || !ok {
		return Action{}, false
	}
	if noFixes {
		a := c.replaceByRerun(pr, job)
		a.Decision = &decision.Decision{Point: decision.PointCIRerun, Object: decision.ObjectJobOf(pr.Number, pr.HeadSHA, job),
			Answer: decision.AnswerFlaky, Decider: decision.KindRule, Session: c.row.SessionID}
		a.Note = ciRerunReason(job, protocol.Heading("reason_ci_rerun_fix_ceiling", c.base.Language), c.base.Language)
		return a, true
	}
	return c.judgeJob(pr, job), true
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
