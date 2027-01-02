package dispatch

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// triggerInvestigate is the trigger of an investigation run (spec §B3): one read-only run per
// tick-posted 🤖 Returned, under the key investigate:<comment id of that Returned>.
const triggerInvestigate = runs.TriggerInvestigate

// investigateKey is the trigger key of the investigation of the Returned with comment id id.
func investigateKey(id int64) string {
	return triggerInvestigate + ":" + strconv.FormatInt(id, 10)
}

// notInvestigated are the reasons whose Returned never gets an investigation: a brainstorm and an
// interactive skill are a conversation (spec Niet-doelen), and the others are the returns apply
// posts and gives back itself (§B1): own work outside a hands Question (returnOwnWork), a launch
// refused twice (returnStartFailed, and its decide twin startFailed), and a push recovery that
// cannot hand on (recoverReturn). A human no on a decision point goes back to that human as they
// decided it (reason_decision_no and its ceiling, and the red of ci-rerun and its ceiling). A
// write the sensitive-reference check refused (reason_sensitive_refs) would be refused to an
// investigation run as well.
var notInvestigated = []string{
	"reason_needs_brainstorm", "reason_interactive",
	"reason_own_work", "reason_handoff_outside", "reason_start_failed", "reason_pusher_no_after",
	"reason_decision_no", "reason_decision_no_ceiling", "reason_ci_rerun_red", "reason_ci_rerun_red_ceiling",
	reasonSensitiveRefs,
}

// investigation is where the investigation of a Returned runs: the run row that gave it back, or
// for a Returned without a row of its session the last run row of the issue (hasRow), else the
// issue's own branch.
type investigation struct {
	row    runs.Row
	hasRow bool
	branch string
}

// investigable reports whether last, a 🤖 Returned, waits for an investigation run (spec §B1 and
// §B4, in this one place): the tick posted it (tickReturned), the issue is open in Controller
// without a blocking label or an active blocker (which covers the return of rule 13), no run of
// it is open but those closing in this tick (closes), investigate:<id> is unspent, and no loop
// guard of §B4 holds: the last run of the issue is no investigation run, the protocol comment
// before last is no own 🤖 Onderzocht and no hands Question a human gave back, and the last
// Handoff before last is not one an investigation run posted. Last, the investigation needs a
// usable branch (investigationOf). A pending Returned (comment id 0, decide is about to post it)
// counts from the comments as they stand.
func (c issueCtx) investigable(last *parsed) bool {
	if last == nil || last.Header.Kind != protocol.KindReturned || !c.tickReturned(last) {
		return false
	}
	if !c.investigableItem() {
		return false
	}
	if last.Comment.ID != 0 && c.spent(investigateKey(last.Comment.ID)) {
		return false
	}
	if row, ok := c.lastRow(); ok && row.Trigger == triggerInvestigate {
		return false
	}
	if prev := c.protocolBefore(last); prev != nil && (c.ownInvestigatedComment(prev) || c.givenBack(prev)) {
		return false
	}
	if h := c.handoffBefore(last); h != nil && c.byInvestigation(h.Time) {
		return false
	}
	_, ok := c.investigationOf(last)
	return ok
}

// investigableItem reports whether the item itself allows an investigation: open in Controller,
// no active blocker or blocking label, no open run but those closing in this tick.
func (c issueCtx) investigableItem() bool {
	if c.it.State != "OPEN" || c.it.Status != statusController || c.active() ||
		slices.ContainsFunc(c.repo.Labels.Blocking(), func(name string) bool { return name != "" && slices.Contains(c.it.Labels, name) }) {
		return false
	}
	return !slices.ContainsFunc(c.repo.History, func(r runs.Row) bool { return r.Open && r.Issue == c.it.Issue && !c.closes[r.ID] })
}

// tickReturned reports whether last is a Returned the tick posted (decide or settle) with a reason
// that an investigation may take: of the token login, without the step field of the pusher's own
// Returned, with a reason that reads back and is not in notInvestigated, and not the Returned of
// a first fix-pr start apply refused before its claim (returnFixPR): that one has no session, and
// the last run of the issue closed as a handoff to a fix-pr key no run claimed.
func (c issueCtx) tickReturned(last *parsed) bool {
	if last.Comment.Author != c.repo.Snapshot.TokenLogin || last.Header.Fields["step"] != "" {
		return false
	}
	reason, ok := protocol.ReasonKey(last.Header.Fields["reason"])
	if !ok || slices.Contains(notInvestigated, reason) {
		return false
	}
	if row, ok := c.lastRow(); ok && last.Header.Session == "" && !row.Open && row.Outcome == runs.Handoff &&
		strings.HasPrefix(row.Reason, triggerFixPR+":") && !c.spent(row.Reason) {
		return false
	}
	return true
}

// lastRow is the last run row of the issue, by id.
func (c issueCtx) lastRow() (runs.Row, bool) {
	for i := len(c.repo.History) - 1; i >= 0; i-- {
		if r := c.repo.History[i]; r.Issue == c.it.Issue {
			return r, true
		}
	}
	return runs.Row{}, false
}

// protocolBefore is the last protocol comment before last that is no Rebased; for a pending
// Returned (id 0) the last one there is.
func (c issueCtx) protocolBefore(last *parsed) *parsed {
	var prev *parsed
	for i := range c.hs {
		if last.Comment.ID != 0 && c.hs[i].Comment.ID == last.Comment.ID {
			break
		}
		if c.hs[i].Header.Kind != protocol.KindRebased {
			prev = &c.hs[i]
		}
	}
	return prev
}

// handoffBefore is the last Handoff before last; for a pending Returned (id 0) the last there is.
func (c issueCtx) handoffBefore(last *parsed) *parsed {
	var h *parsed
	for i := range c.hs {
		if last.Comment.ID != 0 && c.hs[i].Comment.ID == last.Comment.ID {
			break
		}
		if c.hs[i].Header.Kind == protocol.KindHandoff {
			h = &c.hs[i]
		}
	}
	return h
}

// ownInvestigatedComment reports whether p is a 🤖 Onderzocht of the token login.
func (c issueCtx) ownInvestigatedComment(p *parsed) bool {
	return p.Header.Kind == protocol.KindInvestigated && p.Comment.Author == c.repo.Snapshot.TokenLogin
}

// givenBack reports whether p is a hands Question of the controller (reason field) whose answer
// chose "give back": the Returned after it is the human's choice (§A3), not a dead end.
func (c issueCtx) givenBack(p *parsed) bool {
	if p.Header.Kind != protocol.KindQuestion || p.Header.Fields["reason"] == "" {
		return false
	}
	ans, ok := c.answerTo(p.Comment.ID)
	return ok && isGiveBack(ans.Body, protocol.Heading("choice_give_back", c.repo.Language))
}

// byInvestigation reports whether a Handoff posted at t is one an investigation run of the issue
// posted: t lies between the start and the end of a run row with trigger investigate, both
// included. Handoffs carry no session footer, so the time is the only way to their run. A row
// still open, or closed without an end time, counts up to now.
func (c issueCtx) byInvestigation(t time.Time) bool {
	return slices.ContainsFunc(c.repo.History, func(r runs.Row) bool {
		return r.Issue == c.it.Issue && r.Trigger == triggerInvestigate && !t.Before(r.StartedAt) &&
			(r.Open || r.EndedAt.IsZero() || !t.After(r.EndedAt))
	})
}

// investigationOf is where the investigation of last runs: the row of its session on this issue;
// for a Returned without one (a bad handoff, a lost state, a gone park marker) the last run row of
// the issue that is no processless row (push or decision); without any row the issue's own
// branch. false when that branch is not usable (empty, unsafe or the default branch): an
// investigation never starts on it.
func (c issueCtx) investigationOf(last *parsed) (investigation, bool) {
	var inv investigation
	if s := last.Header.Session; s != "" {
		inv.row, inv.hasRow = lastRunOf(c.repo.History, c.it.Issue, s)
	}
	for i := len(c.repo.History) - 1; i >= 0 && !inv.hasRow; i-- {
		if r := c.repo.History[i]; r.Issue == c.it.Issue && !processless(r) {
			inv.row, inv.hasRow = r, true
		}
	}
	inv.branch = c.issueBranch()
	if inv.hasRow {
		inv.branch = inv.row.Branch
	}
	return inv, validBranch(inv.branch) && inv.branch != c.repo.DefaultBranch
}

// investigate starts the investigation run of the last protocol comment when that is a Returned
// that meets §B1 (investigable): a fresh session without a command (the binary carries its
// instructions, Task 8) on the branch, profile and node of the run that gave the issue back, as a
// resume keeps its place, and with the return and its transcript in the prompt. The brake may
// defer it, and so may the end of the usage week (afterWeek); the issue then waits on Controller
// without a label (§B2).
func (c issueCtx) investigate() (planned, bool) {
	last := lastProtocol(c.hs)
	if !c.investigable(last) {
		return planned{}, false
	}
	if wait := c.afterWeek(); wait != "" {
		return c.deferred(wait), true
	}
	inv, _ := c.investigationOf(last)
	a := c.base
	a.Kind, a.Mode, a.Trigger, a.TriggerKey, a.Attempt = KindStart, modeStart, triggerInvestigate, investigateKey(last.Comment.ID), 1
	a.Branch, a.CommentID = inv.branch, last.Comment.ID
	a.Prompt = investigatePrompt(c.it.Issue, last)
	if !inv.hasRow {
		return c.planned(a, last.Time), true
	}
	a.Profile, a.Node, _ = c.rowPlacement(inv.row)
	p := c.ordered(a, last.Time)
	p.software, p.node = a.Profile == ProfileSoftware, a.Node
	return p, true
}

// investigatePrompt is the prompt of the investigation of the Returned r on issue: the Returned,
// its reason, and the session and transcript of the run that gave the issue back.
func investigatePrompt(issue int, r *parsed) string {
	lines := []string{
		"investigate the return of issue #" + strconv.Itoa(issue) + " (controller-run)",
		"returned: " + cmp.Or(r.Comment.URL, strconv.FormatInt(r.Comment.ID, 10)),
		"reason: " + r.Header.Fields["reason"],
	}
	if s := r.Header.Session; s != "" {
		lines = append(lines, "session: "+s)
	}
	if t := r.Header.Fields["transcript"]; t != "" && !slices.Contains(protocol.Variants("transcript_none"), t) {
		lines = append(lines, "transcript: "+t)
	}
	return strings.Join(lines, "\n")
}

// awaitInvestigation marks each return in out whose 🤖 Returned meets §B1 once posted: apply then
// sets no label and no status, and the next tick investigates it. A run that closes in this tick
// does not count as open. A blocked return (rule 13) never waits.
func (c issueCtx) awaitInvestigation(out []planned) []planned {
	c.closes = map[int64]bool{}
	for _, p := range out {
		if p.RunID != 0 && p.Kind != KindNoteDone && p.Kind != KindRepost && p.Kind != KindCIRerunJudge {
			c.closes[p.RunID] = true
		}
	}
	for i := range out {
		if out[i].Kind == KindReturn && !out[i].Blocked {
			out[i].AwaitInvestigation = c.investigable(c.pendingReturned(out[i].Action))
		}
	}
	return out
}

// pendingReturned is the 🤖 Returned apply posts for the return a, as the next tick reads it:
// the token login's, with a's reason text and session, posted now, no comment id yet.
func (c issueCtx) pendingReturned(a Action) *parsed {
	return &parsed{
		Comment: Comment{Author: c.repo.Snapshot.TokenLogin},
		Header: protocol.Header{Kind: protocol.KindReturned, Session: a.SessionID,
			Fields: map[string]string{"reason": reasonText(a)}},
		Time: c.now,
	}
}

// investigateOutcome settles an open investigation run (spec §B3, AC2, AC7). None of the rules of
// outcome hold for it, whatever the PRs of the issue: it merges nothing, starts no fix-pr run and
// no draft PR stops it. It closes on its own 🤖 Investigated (the issue goes to a human with that
// label; an Investigated wins over a Handoff), on a Handoff (the tick starts the next phase from
// it with the rules every Handoff takes), or otherwise (Done without either, silence, a time
// rule) with a Returned reason_no_handoff, also with a PR. Whichever it is, the measure of this
// tick must equal the measure of the start (unchanged): if not, or if one of them is unknown, the
// run goes back as reason_investigate_wrote and its outcome does not count.
func (c runCtx) investigateOutcome() (Action, bool) {
	var a Action
	switch {
	case c.investigated != nil:
		a = c.closed(runs.Returned)
		a.Kind, a.Label, a.End = KindFinishInvestigated, investigatedLabel(c.investigated.Header.Fields["label"]), !c.state.Gone
	case c.handoff:
		a = c.closed(runs.Handoff)
	default:
		end, ok := c.investigationEnd()
		if !ok {
			return Action{}, false
		}
		a = end
	}
	if c.unchanged() {
		return a, true
	}
	wrote := c.returned("reason_investigate_wrote", "")
	wrote.Discard = a.Discard
	wrote.Stop = !wrote.Discard && !c.done() && !c.state.Gone
	wrote.End = !wrote.Stop && !wrote.Discard && !c.state.Gone
	return wrote, true
}

// investigationEnd is the end of an investigation run without a verdict: Done, or one of the rules
// that end a run that is not (a gone workspace, an uncertain start, a permission prompt, silence,
// max_runtime). Each gives the Returned reason_no_handoff, with the stop or discard of its rule;
// a Done run with a note of the forge guard gives reason_sensitive_refs instead. A
// session that is not stopped is ended: an investigation has nothing to resume.
func (c runCtx) investigationEnd() (Action, bool) {
	a := c.returned("reason_no_handoff", "")
	if c.done() && c.state.SensitiveRefs.OfRun(c.row.StartedAt) {
		a = c.returned(reasonSensitiveRefs, "")
	}
	if !c.done() {
		var r Action
		ok := false
		for _, rule := range []func() (Action, bool){c.gone, c.uncertain, c.permission, c.silent, c.silentForge, c.timeout} {
			if r, ok = rule(); ok {
				break
			}
		}
		if !ok {
			return Action{}, false
		}
		a.Stop, a.Discard = r.Stop, r.Discard
	}
	a.End = !a.Stop && !a.Discard && !c.state.Gone
	return a, true
}

// unchanged reports whether the measure of this tick equals the measure the start recorded: the
// three start columns are known, this tick measured all of it (After.OK), and dirty, unpushed and
// the sha of origin/<branch> are the same. An empty sha on both sides is the same: a branch origin
// did not have and still has not. A run without a measure of this tick (After nil) is not unchanged.
func (c runCtx) unchanged() bool {
	r, m := c.row, c.state.After
	return r.MeasureDirty != nil && r.MeasureUnpushed != nil && m != nil && m.OK &&
		*r.MeasureDirty == m.Dirty && *r.MeasureUnpushed == m.Unpushed && r.MeasureRemoteSHA == m.RemoteSHA
}

// investigatedLabel is the label key the label field of a 🤖 Investigated asks for: needs_session for
// needs_session and the old needs_mind (an Onderzocht on the forge keeps its meaning), else
// needs_action, also for anything the protocol does not know (a human has to act).
func investigatedLabel(field string) string {
	if field == "needs_session" || field == "needs_mind" {
		return "needs_session"
	}
	return "needs_action"
}

// finishInvestigated finishes the hand-over of an issue whose own 🤖 Investigated stands without
// its label and board status (a failed label or board write after the run closed): the last
// protocol comment is the token's Investigated, the issue has no open run and no blocking label.
// An issue that has its needs_* label already only moves to To do (the todo of decideIssue).
func (c issueCtx) finishInvestigated() (planned, bool) {
	last := lastProtocol(c.hs)
	if last == nil || !c.ownInvestigatedComment(last) || hasOpenRun(c.repo.History, c.it.Issue) ||
		slices.ContainsFunc(c.repo.Labels.Blocking(), func(name string) bool { return name != "" && slices.Contains(c.it.Labels, name) }) {
		return planned{}, false
	}
	a := c.base
	a.Kind, a.Label = KindFinishInvestigated, investigatedLabel(last.Header.Fields["label"])
	return planned{Action: a}, true
}
