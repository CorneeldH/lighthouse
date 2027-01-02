package dispatch

import (
	"strconv"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
)

// AutoPRAnswer is the human answer to the tick's merge-auto Question on automatic PR pr, read from
// the PR's trusted comments in snap (Snapshot.AutoPRComments), with the reason after it; ok false
// without one. A PR has no run to bind the answer to, so the Question must be the tick's own (by
// the token login) and the newest merge-auto Question on pr; the answer is the first after it that
// reads as yes or no and is no comment of the token login, as answerDecision counts one. The
// decision names the head the Question asked about: the caller compares it with the head now.
func AutoPRAnswer(snap Snapshot, pr forge.PR) (d decision.Decision, reason string, ok bool) {
	comments := snap.AutoPRComments[pr.Number]
	q, found := autoPRQuestion(comments, snap.TokenLogin, pr.Number)
	if !found {
		return decision.Decision{}, "", false
	}
	c := issueCtx{it: Item{Comments: comments}, repo: RepoInput{Snapshot: snap}}
	ans, answer, reason, ok := c.firstReadable(q.Comment.ID, decision.ParseAnswer)
	if !ok {
		return decision.Decision{}, "", false
	}
	d = decision.Decision{Point: decision.PointMergeAuto, Object: decision.ObjectPR(pr.Number, q.Header.Fields["head"]),
		Answer: answer, Decider: decision.KindHuman, By: ans.Author, Request: q.Comment.URL}
	return d, reason, true
}

// autoPRQuestion is the newest merge-auto Question on PR number that login posted.
func autoPRQuestion(comments []Comment, login string, number int) (parsed, bool) {
	hs := headers(Item{Comments: comments})
	for i := len(hs) - 1; i >= 0; i-- {
		h := hs[i]
		if h.Comment.Author == login && pointQuestion(h.Header, decision.PointMergeAuto) &&
			h.Header.Fields["pr"] == strconv.Itoa(number) {
			return h, true
		}
	}
	return parsed{}, false
}
