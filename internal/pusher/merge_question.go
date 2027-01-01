package pusher

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workflowguard"
)

// mergeQuestionInput is what the merge Question shows. Red is the red step and its reason on a red
// floor; Landing and Deviating are what the squash brings into the default branch under
// .github/workflows/; Diff is M..T, cut when Truncated, in which case Attachment holds all of it.
// TokenLogin is the login of the lighthouse token, "" when the forge did not say.
type mergeQuestionInput struct {
	PR                   int
	Head, Branch, Advice string
	Verdict              *Verdict
	Red                  *Red
	Landing              []string
	Deviating            []workflowguard.Deviation
	Diff, Attachment     string
	Truncated            bool
	TokenLogin           string
}

// askMerge posts the merge Question and closes the row as question. The row first records what an
// answer decides: workflow-merge for the PR on head, by a human, with the reviewers' advice and M
// as the Question showed it. A row tick already handed back gets nothing. A Question that cannot
// show everything (the diff cannot be saved, or the text does not fit without it) is a failure
// (fail), never a Question cut in silence.
func (m *merging) askMerge(ctx context.Context, c checked, advice string, v *Verdict) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), postTimeout)
	defer cancel()
	if m.handedBack(ctx) {
		return fmt.Errorf("pusher: run %d was handed back: no merge Question posted", m.req.RunID)
	}
	body, err := m.mergeQuestionBody(ctx, c, advice, v)
	if err != nil {
		return m.fail(ctx, "the merge Question cannot show everything: "+err.Error())
	}
	d := decision.Decision{Point: decision.PointWorkflowMerge, Object: decision.ObjectPR(m.pr, m.head),
		Decider: decision.KindHuman, Advice: advice, Base: c.base}
	if err := runs.SetDecision(ctx, m.deps.DB, m.req.RunID, d.JSON()); err != nil {
		return fmt.Errorf("pusher: note the merge Question of run %d: %w", m.req.RunID, err)
	}
	if _, err := m.deps.Forge.CreateComment(ctx, m.req.Issue, body); err != nil {
		return fmt.Errorf("pusher: post the merge Question on #%d: %w", m.req.Issue, err)
	}
	return runs.Release(ctx, m.deps.DB, m.req.RunID, runs.Question, "merge: "+decision.PointWorkflowMerge, m.deps.Now())
}

// mergeQuestionBody is the scrubbed text of the Question. A text under maxComment goes out whole.
// A longer one keeps the full diff as an attachment (key T) and gets a diff cut at a line; an
// attachment that cannot be written, or a text that is too long even without the diff, is an error.
func (m *merging) mergeQuestionBody(ctx context.Context, c checked, advice string, v *Verdict) (string, error) {
	scrub := scrubList(m.scrub())
	in := mergeQuestionInput{PR: m.pr, Head: m.head, Branch: m.req.Branch, Advice: advice, Verdict: v,
		Landing: c.res.Landing, Deviating: c.res.Deviating}
	if c.floorRed != nil {
		red := *c.floorRed
		red.Why = scrubText(red.Why, scrub)
		in.Red = &red
	}
	if login, err := m.deps.Forge.Login(ctx); err == nil {
		in.TokenLogin = login
	}
	diff := scrubText(c.diff, scrub)
	render := func(diff string) string {
		in.Diff = diff
		return scrubText(renderMergeQuestion(in, m.req.Language), scrub)
	}
	if body := render(diff); utf8.RuneCountInString(body) < maxComment {
		return body, nil
	}
	// Without the diff the text must fit with the note that says where the rest is: check that
	// before a file is written.
	in.Truncated, in.Attachment = true, strings.Repeat("x", len(m.req.StateDir)+200)
	if _, ok := fitMergeQuestion(render, ""); !ok {
		return "", fmt.Errorf("the text does not fit in a comment even without the diff")
	}
	path, err := m.attach(c.tree, diff)
	if err != nil {
		return "", fmt.Errorf("the full diff cannot be saved: %w", err)
	}
	in.Attachment, in.Truncated = path, true
	body, ok := fitMergeQuestion(render, diff)
	if !ok {
		return "", fmt.Errorf("the text does not fit in a comment even without the diff")
	}
	return body, nil
}

// fitMergeQuestion is render(diff), with the diff cut at a line until the text stays under
// maxComment characters. ok is false when it does not, even without a diff.
func fitMergeQuestion(render func(diff string) string, diff string) (body string, ok bool) {
	body = render(diff)
	n := len(diff)
	for over := utf8.RuneCountInString(body) - (maxComment - 1); over > 0; over = utf8.RuneCountInString(body) - (maxComment - 1) {
		if n <= 0 {
			return "", false
		}
		// A rune is at least one byte, so cutting the overflow in bytes always shortens enough.
		n -= over
		body = render(cutAtLine(diff, n))
	}
	return body, true
}

// renderMergeQuestion renders the merge pusher's 🤖 Question about workflow-merge, a hands
// question (need: do): point, pr, head and branch in the header, no sha and no session footer.
// The fixed question of the point, the answer hint and the close line come first; then the red
// step, the advice and the reviewers' verdict, the paths that land with the deviating ones and
// their reasons, the way to merge by hand and the login line, and the workflow diff last.
func renderMergeQuestion(in mergeQuestionInput, language string) string {
	h := func(key string) string { return protocol.Heading(key, language) }
	lines := []string{
		protocol.Robot + " " + h("kind_question") + " · " + Command,
		"need: " + protocol.NeedDo,
		"point: " + decision.PointWorkflowMerge,
		"pr: " + strconv.Itoa(in.PR),
		"head: " + headerValue(in.Head),
		"branch: " + headerValue(in.Branch), "",
		decision.QuestionLine(decision.PointWorkflowMerge, language), "",
		h("decision_answer_hint"), "",
		h("question_close"),
	}
	lines = append(lines, mergeRedLines(in.Red, language)...)
	if in.Advice != "" {
		lines = append(lines, "", "**"+h("decision_advice")+":** "+in.Advice)
	}
	if in.Verdict != nil {
		lines = append(lines, "", "**"+h("question_push_verdict")+":**")
		lines = append(lines, verdictLines(*in.Verdict)...)
	}
	lines = append(lines, landingLines(in, language)...)
	lines = append(lines, "", "**"+h("question_merge_command")+":**")
	lines = append(lines, fenced("bash", "gh pr merge "+strconv.Itoa(in.PR)+" --squash --match-head-commit "+shellWord(in.Head))...)
	lines = append(lines, "", tokenLoginLine(in.TokenLogin, language))
	if in.Diff != "" || in.Truncated {
		lines = append(lines, "", "**"+h("question_push_diff")+":**")
	}
	if in.Truncated {
		lines = append(lines, h("question_merge_diff_cut")+" `"+in.Attachment+"`.")
	}
	if in.Diff != "" {
		lines = append(lines, fenced("diff", noFooter(in.Diff))...)
	}
	return strings.Join(lines, "\n")
}

// mergeRedLines is the red step of the floor, its reason, and the line that a yes merges nothing while
// it is red. Nothing on a green floor.
func mergeRedLines(red *Red, language string) []string {
	if red == nil {
		return nil
	}
	lines := []string{"", "**" + protocol.Heading("question_push_step", language) + ":** " + prose(red.Step, maxProse)}
	lines = append(lines, fenced("text", noFooter(capRunes(strings.TrimSpace(red.Why), maxWhy)))...)
	return append(lines, "", protocol.Heading("question_merge_red_yes_blocked", language))
}

// landingLines names every path that lands under .github/workflows/, and then the deviating paths
// with their reason, one per line in a code block so a file name never breaks the text.
func landingLines(in mergeQuestionInput, language string) []string {
	h := func(key string) string { return protocol.Heading(key, language) }
	var lines []string
	if len(in.Landing) > 0 {
		lines = append(lines, "", "**"+h("question_merge_landing")+":**")
		lines = append(lines, fenced("text", noFooter(strings.Join(quoted(in.Landing), "\n")))...)
	}
	if len(in.Deviating) > 0 {
		reasons := make([]string, len(in.Deviating))
		for i, d := range in.Deviating {
			reasons[i] = headerValue(d.Path) + " (" + deviationReason(d.Reason, language) + ")"
		}
		lines = append(lines, "", "**"+h("question_merge_deviating")+":**")
		lines = append(lines, fenced("text", noFooter(strings.Join(reasons, "\n")))...)
	}
	return lines
}

// deviationReason is the words for why a path lands otherwise than reviewed.
func deviationReason(reason, language string) string {
	switch reason {
	case workflowguard.ReasonNotReviewed:
		return protocol.Heading("question_merge_reason_not_reviewed", language)
	case workflowguard.ReasonMainMoved:
		return protocol.Heading("question_merge_reason_main_moved", language)
	}
	return prose(reason, maxProse)
}

// tokenLoginLine says an answer of the lighthouse token's own login does not count, with the login
// when the forge gave it.
func tokenLoginLine(login, language string) string {
	line := protocol.Heading("question_merge_token_login", language)
	if login = prose(strings.ReplaceAll(login, "`", "'"), maxProse); login != "" {
		line += " (`" + login + "`)"
	}
	return line + "."
}

// quoted is paths as header values: a path with a control character is quoted and stays on one line.
func quoted(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = headerValue(p)
	}
	return out
}
