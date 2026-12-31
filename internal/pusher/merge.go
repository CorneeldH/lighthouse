package pusher

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// The steps of Merge besides those of Run.
const (
	StepAncestry = "ancestry" // the pushed SHA is an ancestor of the head, and the squash brings no unreviewed workflow in
	StepMerge    = "merge"    // the merge itself
)

// MergeKey is the trigger key of the merge pusher's row: one per PR and head. decide's
// mergeKey is the same.
func MergeKey(pr int, head string) string { return "merge:" + strconv.Itoa(pr) + ":" + head }

// Merge merges PR pr on head with the workflow token, for a PR the pusher pushed workflow
// changes to: GitHub refuses that merge to the run's token. It merges only when the SHA the
// pusher pushed last on the PR's branch is an ancestor of head and the squash of head onto the
// default branch brings nothing under .github/workflows/ that was not reviewed as it lands
// (workflowguard.Landing), so everything that reaches the default branch under
// .github/workflows/ went through the pusher's floor and review. A failure to check (fetch, lock,
// git) closes the row as start_failed for the tick's second attempt (fail). The pushed SHA comes from the
// pusher's own push rows (runs.SetPushed), never from a comment, which a run can post. Every
// refusal posts a 🤖 Returned and closes the row as returned; a merge posts a
// 🤖 Done for the PR and closes it as done. Once every check is green it decides workflow-merge
// (decideMerge): a human decider, or an agent whose reviewers do not all approve, gets the merge
// Question instead of a merge. Merge returns an error only when it cannot read its row or cannot
// post or close.
func Merge(ctx context.Context, deps Deps, req Request, pr int, head string) error {
	if deps.Now == nil {
		deps.Now = time.Now
	}
	row, err := openPushRow(ctx, deps.DB, req)
	if err != nil {
		return err
	}
	ctx, cancel, err := withWorkDeadline(ctx, deps, req, row)
	if err != nil {
		return err
	}
	defer cancel()
	req.Branch, req.Worktree, req.Permit = row.Branch, "", ""
	m := &merging{push: push{deps: deps, req: req, sha: noSHA}, pr: pr, head: head}
	if red := m.start(row); red != nil {
		return m.ask(ctx, *red)
	}
	url, stop, err := m.prepare(ctx)
	if stop {
		return err
	}
	token, err := deps.ReadToken(req.Config.TokenFileFor(req.Repo))
	if err != nil {
		return m.ask(ctx, Red{StepToken, err.Error()})
	}
	m.tokens = append(m.tokens, token)
	if red := m.merge(ctx, token); red != nil {
		return m.askOrFail(ctx, red)
	}
	return m.merged(ctx, url)
}

// merging is one Merge in progress: a push for its request and tokens, and the PR and head.
type merging struct {
	push
	pr   int
	head string
	// approved is a row tick claimed for a human yes to workflow-merge (decision key, --approved):
	// the decision is on the row already, and nothing is asked again.
	approved bool
}

// start checks what Merge can check without the forge: the row is the merge row of this PR and
// head, the route is on, and the branch is one git may see.
func (m *merging) start(row runs.Row) *Red {
	if m.pr <= 0 || !shaRe.MatchString(m.head) {
		return &Red{StepTrigger, fmt.Sprintf("PR %d or head %q is not usable", m.pr, m.head)}
	}
	if red := m.trigger(row.TriggerKey); red != nil {
		return red
	}
	switch {
	case m.req.Config == nil:
		return &Red{StepConfig, protocol.Heading("reason_pusher_off", m.req.Language)}
	case m.req.Off != "":
		return &Red{StepConfig, m.req.Off}
	case !branchName(m.req.Branch) || !branchName(m.req.Default) || m.req.Branch == m.req.Default:
		return &Red{StepBranch, fmt.Sprintf("branch %q of the row is not a PR branch", m.req.Branch)}
	}
	return nil
}

// trigger accepts the row's trigger key: the merge row of this PR and head, or the row tick claims
// for a human yes to workflow-merge on them, which needs --approved.
func (m *merging) trigger(key string) *Red {
	switch key {
	case MergeKey(m.pr, m.head):
		return nil
	case m.decisionKey():
		if !m.req.Approved {
			return &Red{StepTrigger, fmt.Sprintf("the row's trigger %q needs --approved", key)}
		}
		m.approved = true
		return nil
	}
	return &Red{StepTrigger, fmt.Sprintf("the row's trigger %q is not %s", key, MergeKey(m.pr, m.head))}
}

// decisionKey is the trigger key of the row tick claims for a human yes to the merge of this PR on
// head.
func (m *merging) decisionKey() string {
	return decision.Key(decision.PointWorkflowMerge, decision.ObjectPR(m.pr, m.head))
}

// check reads the PR from the forge and checks the head against the pusher's last push of the
// branch. A Red is a verdict; an error is a failure the pusher could not check through.
func (m *merging) check(ctx context.Context) (c checked, red *Red, err error) {
	c.url, red = m.openPR(ctx)
	if red != nil {
		red, err = storing(red)
		return c, red, err
	}
	pushed, err := lastPushed(ctx, m.deps.DB, m.req.Repo, m.req.Issue, m.req.Branch)
	switch {
	case err != nil:
		return c, nil, fmt.Errorf("the push rows: %w", err)
	case pushed == "":
		return c, &Red{StepAncestry, "no push of the pusher on " + m.req.Branch + " is recorded"}, nil
	}
	red, err = m.checkUnderLock(ctx, pushed, &c)
	if err != nil {
		return c, nil, err
	}
	red, err = storing(red)
	return c, red, err
}

// openPR reads the PR from the forge: open, of this repository, on the row's branch, aimed at the
// default branch, and still on head. It returns the PR's URL.
func (m *merging) openPR(ctx context.Context) (string, *Red) {
	prs, err := m.deps.Forge.BranchPRs(ctx, m.req.Branch)
	if err != nil {
		return "", &Red{StepRoute, "COULD NOT CHECK: the PRs of " + m.req.Branch + ": " + err.Error()}
	}
	for _, p := range prs {
		if p.Number != m.pr {
			continue
		}
		switch {
		case p.State != "OPEN" || p.CrossRepo || p.HeadRef != m.req.Branch:
			return "", &Red{StepRoute, fmt.Sprintf("PR #%d is not an open PR of this repository on %s", m.pr, m.req.Branch)}
		case p.BaseRef != m.req.Default:
			return "", &Red{StepRoute, fmt.Sprintf("PR #%d is aimed at %q, not at the default branch %s", m.pr, p.BaseRef, m.req.Default)}
		case p.HeadSHA != m.head:
			return "", &Red{StepRoute, fmt.Sprintf("the head of PR #%d moved from %s to %s", m.pr, m.head, p.HeadSHA)}
		}
		return p.URL, nil
	}
	return "", &Red{StepRoute, fmt.Sprintf("PR #%d is not an open PR of this repository on %s", m.pr, m.req.Branch)}
}

// lastPushed is the SHA of the newest push row of issue on branch that recorded a push: the last
// SHA the pusher pushed there. "" when it pushed nothing there.
func lastPushed(ctx context.Context, db *sql.DB, repo string, issue int, branch string) (string, error) {
	rows, err := runs.History(ctx, db, repo)
	if err != nil {
		return "", err
	}
	var best runs.Row
	for _, r := range rows {
		if r.Issue == issue && r.Command == Command && r.SessionID == "" && r.Branch == branch &&
			shaRe.MatchString(r.PushedSHA) && r.ID > best.ID {
			best = r
		}
	}
	return best.PushedSHA, nil
}

// checkUnderLock fetches the branch and the default branch from the forge into the clone, under
// the clone lock and the work deadline of Merge, and checks there that origin is still on head and
// that pushed is an ancestor of head. It then measures what the squash brings into the default
// branch (measure), runs the floor on a deviation and takes the diff M..T (afterMeasure), under the
// same lock. A failure is a Red that storing turns into an error.
func (m *merging) checkUnderLock(ctx context.Context, pushed string, c *checked) (*Red, error) {
	lockWait, _ := Budgets(m.req.Config.Timeout)
	lctx, cancel := context.WithTimeout(ctx, lockWait)
	lock, red := LockClone(lctx, m.req.CloneDir)
	cancel()
	if red != nil {
		return red, nil
	}
	defer lock.Unlock()
	defer m.dropRunRef(ctx)
	if red := m.fetchHead(ctx); red != nil {
		return red, nil
	}
	if red := m.ancestry(ctx, pushed); red != nil {
		return red, nil
	}
	ms, red, err := m.measure(ctx, pushed)
	if err != nil {
		return nil, err
	}
	if red != nil {
		return red, nil
	}
	c.res = ms.Result
	return m.afterMeasure(ctx, ms, c), nil
}

// ancestry checks, in the fetched clone, that pushed is known and an ancestor of head.
func (m *merging) ancestry(ctx context.Context, pushed string) *Red {
	clone := m.req.CloneDir
	if _, err := runGit(ctx, clone, nil, "rev-parse", "--verify", "-q", pushed+"^{commit}"); err != nil {
		return &Red{StepAncestry, fmt.Sprintf("the pushed SHA %s is not in the history of %s", pushed, m.req.Branch)}
	}
	in, err := isAncestor(ctx, clone, pushed, m.head)
	if err != nil {
		return &Red{StepAncestry, couldNotCheck + " " + err.Error()}
	}
	if !in {
		return &Red{StepAncestry, fmt.Sprintf("the pushed SHA %s is not an ancestor of the head %s", pushed, m.head)}
	}
	return nil
}

// fetchHead makes the bare clone when missing and fetches the PR's branch from the forge URL, with
// the forge token, into this run's ref, which must be head (fetchArgs).
func (m *merging) fetchHead(ctx context.Context) *Red {
	clone := m.req.CloneDir
	if m.req.URL == "" || strings.HasPrefix(m.req.URL, "-") {
		return &Red{StepClone, fmt.Sprintf("forge URL %q is not usable", m.req.URL)}
	}
	if _, err := os.Stat(filepath.Join(clone, "HEAD")); err != nil {
		if _, err := runGit(ctx, filepath.Dir(clone), nil, "init", "-q", "--bare", clone); err != nil {
			return &Red{StepClone, err.Error()}
		}
	}
	if _, err := runGit(ctx, clone, tokenEnv(m.req.ForgeToken), m.fetchArgs()...); err != nil {
		return &Red{StepClone, "fetch from the forge: " + err.Error()}
	}
	out, err := runGit(ctx, clone, nil, "rev-parse", "--verify", "-q", runRef(m.req))
	if err != nil {
		return &Red{StepClone, "COULD NOT CHECK: " + err.Error()}
	}
	if got := strings.TrimSpace(out); got != m.head {
		return &Red{StepRoute, fmt.Sprintf("%s on the forge moved from %s to %s", m.req.Branch, m.head, got)}
	}
	return nil
}

// fetchArgs are the git arguments of fetchHead: the PR's branch into this run's ref and the
// default branch in the same fetch, so what the squash brings in and the merge-base never come
// from a stale or missing ref.
func (m *merging) fetchArgs() []string {
	return []string{"-c", "transfer.fsckObjects=true", "fetch", "-q", "--no-tags", "--", m.req.URL,
		"+refs/heads/" + m.req.Branch + ":" + runRef(m.req),
		"+refs/heads/" + m.req.Default + ":refs/remotes/origin/" + m.req.Default}
}

// merge asks the forge, through a client of its own with the workflow token, to squash-merge the
// PR on head, a second time after a moved head or base when the PR is still on head. A refusal of the token for a workflow change is said in the pusher's own neutral
// words; GitHub's line, which advises on the token, is left out.
func (m *merging) merge(ctx context.Context, token string) *Red {
	if m.deps.Merger == nil {
		return &Red{StepMerge, "COULD NOT CHECK: no merge client"}
	}
	if m.handedBack(ctx) {
		return &Red{StepMerge, fmt.Sprintf("run %d was handed back before the merge: nothing merged", m.req.RunID)}
	}
	client := m.deps.Merger(token)
	err := client.MergePR(ctx, m.pr, m.head)
	if errors.Is(err, forge.ErrHeadMoved) {
		// GitHub says "Base branch was modified" when another merge landed first. While the PR is
		// still on head, that is no reason to ask: one more try, and only one.
		if _, red := m.openPR(ctx); red != nil {
			return red
		}
		err = client.MergePR(ctx, m.pr, m.head)
	}
	var refused *forge.MergeRefused
	switch {
	case err == nil:
		return nil
	case errors.Is(err, forge.ErrHeadMoved):
		return &Red{StepMerge, fmt.Sprintf("the forge says the head or base of PR #%d moved since %s", m.pr, m.head)}
	case errors.As(err, &refused):
		why, byToken := withoutRefusal(refused.Message)
		if byToken {
			why = strings.TrimSpace(protocol.Heading("question_push_token_refused", m.req.Language) + "\n" + why)
		}
		return &Red{StepMerge, fmt.Sprintf("the forge refused the merge of PR #%d: %s", m.pr, why)}
	}
	return &Red{StepMerge, fmt.Sprintf("the merge of PR #%d failed: %s", m.pr, err.Error())}
}

// merged posts the 🤖 Done of the merge and closes the row as done. A merge decided by rule has
// no 🤖 Decision of its own: the Done carries its decision.
func (m *merging) merged(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), postTimeout)
	defer cancel()
	body := protocol.RenderPusherDone(headerValue(url), protocol.Heading("note_merged", m.req.Language), m.req.Language, m.pushDecision()...)
	if _, err := m.deps.Forge.CreateComment(ctx, m.req.Issue, scrubText(body, scrubList(m.scrub()))); err != nil {
		return fmt.Errorf("pusher: post the Done of PR #%d on #%d: %w", m.pr, m.req.Issue, err)
	}
	return runs.Release(ctx, m.deps.DB, m.req.RunID, runs.Done, "", m.deps.Now())
}

// ask posts the merge pusher's 🤖 Returned for red and closes the row as returned: an answer push
// could start nothing here, so it is no question. It names the PR and head, never a push; the next
// tick gives the issue back with a label and To do (finishReturn).
func (m *merging) ask(ctx context.Context, red Red) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), postTimeout)
	defer cancel()
	if m.handedBack(ctx) {
		return fmt.Errorf("pusher: run %d was handed back: nothing posted for step %s", m.req.RunID, red.Step)
	}
	scrub := scrubList(m.scrub())
	red.Why = scrubText(red.Why, scrub)
	body := scrubText(renderMergeReturned(red, m.req.Branch, m.pr, m.head, m.req.Language), scrub)
	if _, err := m.deps.Forge.CreateComment(ctx, m.req.Issue, body); err != nil {
		return fmt.Errorf("pusher: post the outcome of step %s on #%d: %w", red.Step, m.req.Issue, err)
	}
	return runs.Release(ctx, m.deps.DB, m.req.RunID, runs.Returned, "merge: "+red.Step, m.deps.Now())
}

// renderMergeReturned is the merge pusher's 🤖 Returned: reason `workflow-pusher rood: <step>`,
// branch, pr, head and step in the header, the red step and why, and how to merge by hand. No
// session footer.
func renderMergeReturned(red Red, branch string, pr int, head, language string) string {
	h := func(key string) string { return protocol.Heading(key, language) }
	lines := []string{
		protocol.Robot + " " + h("kind_returned"),
		"reason: " + h("reason_pusher_red") + ": " + headerValue(red.Step),
		"branch: " + headerValue(branch),
		"pr: " + strconv.Itoa(pr),
		"head: " + headerValue(head),
		"step: " + headerValue(red.Step), "",
		"**" + h("question_push_step") + ":** " + prose(red.Step, maxProse),
	}
	lines = append(lines, fenced("text", noFooter(capRunes(strings.TrimSpace(red.Why), maxWhy)))...)
	lines = append(lines, "", h("question_merge_manual"), "", "**"+h("question_merge_command")+":**")
	lines = append(lines, fenced("bash", "gh pr merge "+strconv.Itoa(pr)+" --squash --match-head-commit "+shellWord(head))...)
	return strings.Join(lines, "\n")
}

// mergeDecider is who decides workflow-merge for this run: "" without --decider (the merge of
// before), an unknown decider human, never a machine.
func (m *merging) mergeDecider() decision.DeciderKind {
	switch m.req.Decider {
	case "", decision.KindRule, decision.KindAgent, decision.KindHuman:
		return m.req.Decider
	}
	return decision.KindHuman
}

// wantsDiff is a merge whose decision reads the workflow diff: an agent's review, or the human's
// Question.
func (m *merging) wantsDiff() bool {
	k := m.mergeDecider()
	return !m.approved && (k == decision.KindAgent || k == decision.KindHuman)
}

// deciderFor is who decides workflow-merge: kind, except that a deviation (a workflow lands
// otherwise than reviewed) never takes the merge of before. Unset or rule then become agent when
// the review is enforced and human otherwise, because rule covers only content that was reviewed.
func (m *merging) deciderFor(deviation bool) decision.DeciderKind {
	kind := m.mergeDecider()
	if deviation && (kind == "" || kind == decision.KindRule) {
		if m.req.Config.Review == hostconfig.ReviewEnforce {
			return decision.KindAgent
		}
		return decision.KindHuman
	}
	return kind
}

// decideMerge decides workflow-merge once every check is green. ask: the human gets the Question,
// with advice and verdict v (nil without reviewers). Not asked, d is the machine yes to note (and
// post) before the merge, or no decision at all: an approved row (the human's yes is on it), or
// no --decider without a deviation (the merge of before). diff is M..T, the diff of what lands.
//
// rule runs no reviewer. agent runs the reviewers on diff and merges on a unanimous approve;
// human always asks, with the reviewers' advice when there are reviewers. A deviation is decided
// by deciderFor.
func (m *merging) decideMerge(ctx context.Context, diff string, deviation bool) (d decision.Decision, ask bool, advice string, v *Verdict) {
	kind := m.deciderFor(deviation)
	switch {
	case m.approved || kind == "":
		return decision.Decision{}, false, "", nil
	case kind == decision.KindRule:
		return m.mergeYes(kind, ""), false, "", nil
	case len(m.req.Config.Reviewers) == 0:
		return decision.Decision{}, true, "", nil
	}
	r := Review(ctx, *m.req.Config, diff, m.scrub(), m.req.Guard)
	advice = adviceOf(r.Results)
	if kind == decision.KindAgent && r.Approve {
		return m.mergeYes(kind, topicsOf(r.Results)), false, advice, &r
	}
	return decision.Decision{}, true, advice, &r
}

// mergeYes is the yes of kind to the merge of the PR on head, by the reviewers of by.
func (m *merging) mergeYes(kind decision.DeciderKind, by string) decision.Decision {
	return decision.Decision{Point: decision.PointWorkflowMerge, Object: decision.ObjectPR(m.pr, m.head),
		Answer: decision.AnswerYes, Decider: kind, By: by}
}

// settle carries out decideMerge for c: the Question (with advice no on a red floor, and no
// reviewer), or the machine yes noted (and posted) before the merge. stop: Merge ends here with err.
func (m *merging) settle(ctx context.Context, c checked) (stop bool, err error) {
	if c.floorRed != nil {
		return true, m.askMerge(ctx, decision.AnswerNo, nil, c.diff)
	}
	deviation := c.reviewed()
	d, ask, advice, v := m.decideMerge(ctx, c.diff, deviation)
	switch {
	case ask:
		return true, m.askMerge(ctx, advice, v, c.diff)
	case d.Answer == "":
		return false, nil
	}
	if err := m.machineYes(ctx, d, v, m.mergeReturned, deviation); err != nil {
		return true, err
	}
	return false, nil
}

// mergeReturned is the merge pusher's 🤖 Returned for red.
func (m *merging) mergeReturned(red Red) string {
	return renderMergeReturned(red, m.req.Branch, m.pr, m.head, m.req.Language)
}

// askMerge posts the merge Question and closes the row as question. The row first records what an
// answer decides: workflow-merge for the PR on head, by a human, with the reviewers' advice. A row
// tick already handed back gets nothing.
func (m *merging) askMerge(ctx context.Context, advice string, v *Verdict, diff string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), postTimeout)
	defer cancel()
	if m.handedBack(ctx) {
		return fmt.Errorf("pusher: run %d was handed back: no merge Question posted", m.req.RunID)
	}
	d := decision.Decision{Point: decision.PointWorkflowMerge, Object: decision.ObjectPR(m.pr, m.head),
		Decider: decision.KindHuman, Advice: advice}
	if err := runs.SetDecision(ctx, m.deps.DB, m.req.RunID, d.JSON()); err != nil {
		return fmt.Errorf("pusher: note the merge Question of run %d: %w", m.req.RunID, err)
	}
	scrub := scrubList(m.scrub())
	body := fitMergeQuestion(func(diff string) string {
		return scrubText(renderMergeQuestion(m.pr, m.head, m.req.Branch, advice, v, diff, m.req.Language), scrub)
	}, scrubText(diff, scrub))
	if _, err := m.deps.Forge.CreateComment(ctx, m.req.Issue, body); err != nil {
		return fmt.Errorf("pusher: post the merge Question on #%d: %w", m.req.Issue, err)
	}
	return runs.Release(ctx, m.deps.DB, m.req.RunID, runs.Question, "merge: "+decision.PointWorkflowMerge, m.deps.Now())
}

// fitMergeQuestion is render(diff), with the diff cut at a line until the text stays under
// maxComment characters.
func fitMergeQuestion(render func(diff string) string, diff string) string {
	body := render(diff)
	n := len(diff)
	for over := utf8.RuneCountInString(body) - (maxComment - 1); over > 0; over = utf8.RuneCountInString(body) - (maxComment - 1) {
		if n <= 0 {
			// Only the diff can be long, but stay under the limit whatever happens.
			return string([]rune(body)[:maxComment-1])
		}
		// A rune is at least one byte, so cutting the overflow in bytes always shortens enough.
		n -= over
		body = render(cutAtLine(diff, n))
	}
	return body
}

// renderMergeQuestion renders the merge pusher's 🤖 Question about workflow-merge, a hands
// question (need: do): point, pr, head and branch in the header, no sha and no session footer.
// The fixed question of the point, the answer hint and the close line come first; the advice, the
// reviewers' verdict and the workflow diff after the close line.
func renderMergeQuestion(pr int, head, branch, advice string, v *Verdict, diff, language string) string {
	h := func(key string) string { return protocol.Heading(key, language) }
	lines := []string{
		protocol.Robot + " " + h("kind_question") + " · " + Command,
		"need: " + protocol.NeedDo,
		"point: " + decision.PointWorkflowMerge,
		"pr: " + strconv.Itoa(pr),
		"head: " + headerValue(head),
		"branch: " + headerValue(branch), "",
		decision.QuestionLine(decision.PointWorkflowMerge, language), "",
		h("decision_answer_hint"), "",
		h("question_close"),
	}
	if advice != "" {
		lines = append(lines, "", "**"+h("decision_advice")+":** "+advice)
	}
	if v != nil {
		lines = append(lines, "", "**"+h("question_push_verdict")+":**")
		lines = append(lines, verdictLines(*v)...)
	}
	if diff != "" {
		lines = append(lines, "", "**"+h("question_push_diff")+":**")
		lines = append(lines, fenced("diff", noFooter(diff))...)
	}
	return strings.Join(lines, "\n")
}
