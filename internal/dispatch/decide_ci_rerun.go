package dispatch

import (
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// maxRerunsPerHead is how many ci-rerun decisions one head SHA of a PR may carry, over all its
// jobs; a job itself gets at most one (its key is spent).
const maxRerunsPerHead = 3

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

// rerunsOnHead counts the decision rows of issue that hold a ci-rerun key of PR pr at head, any
// job.
func rerunsOnHead(history []runs.Row, issue, pr int, head string) int {
	prefix := decision.Key(decision.PointCIRerun, decision.ObjectJobOf(pr, head, ""))
	n := 0
	for _, row := range history {
		if row.Issue == issue && isDecisionRow(row) && strings.HasPrefix(row.TriggerKey, prefix) {
			n++
		}
	}
	return n
}

// ciRerunRequest is the red job of the run's own PR pr to ask the ci-rerun Question about: the
// first of pr.FailedJobs whose key is not spent on its head. ok only while the effective decider
// of ci-rerun is human (an absent one is rule: the fix-pr route), the cause of pr is red checks,
// and the head carries fewer than maxRerunsPerHead decisions. Without such a job the fix-pr route
// takes over, so no job is asked about twice on one head.
func (c runCtx) ciRerunRequest(pr forge.PR) (job string, ok bool) {
	if c.deciders[decision.PointCIRerun] != decision.KindHuman {
		return "", false
	}
	if reason, _, _ := c.fixCause(pr); reason != reasonPRRed {
		return "", false
	}
	if rerunsOnHead(c.history, c.it.Issue, pr.Number, pr.HeadSHA) >= maxRerunsPerHead {
		return "", false
	}
	for _, name := range pr.FailedJobs {
		if !spentKey(c.history, ciRerunKey(pr.Number, pr.HeadSHA, name)) {
			return name, true
		}
	}
	return "", false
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
// the object from the asking row. The fixed question of the point and its answer hint follow, then
// the PR's link.
func renderCIRerunQuestion(a Action) string {
	lines := []string{
		protocol.Robot + " " + protocol.Heading("kind_question", a.Language),
		"need: " + protocol.NeedDo,
		"point: " + decision.PointCIRerun,
		"pr: " + strconv.Itoa(a.PR),
		"head: " + strings.Join(strings.Fields(a.HeadSHA), ""),
		headerJob + ": " + strings.Join(strings.Fields(a.Job), " "), "",
		decision.QuestionLine(decision.PointCIRerun, a.Language), "",
		protocol.Heading("decision_answer_hint_ci_rerun", a.Language),
	}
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
