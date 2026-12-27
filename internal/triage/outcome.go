package triage

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Row is the row of the spec ("Toepassen") that decides what a round writes for an issue.
type Row int

// The rows of the spec, in order; the first that fits wins.
const (
	RowInvariant   Row = iota + 1 // the labels break the invariant
	RowRedundant                  // duplicate or done
	RowStop                       // gate 0 or 1
	RowDesign                     // gate 4c
	RowBlocked                    // gate 1 to 4 judged, an open blocker keeps it off Controller
	RowInteractive                // headless no
	RowUntrusted                  // the author is not in answer_permissions
	RowForward                    // 2, 4a or 4b
)

// Outcome is what a round writes for one issue.
type Outcome struct {
	Row     Row
	Marker  protocol.TriageMarker
	Comment string // starts with the marker line
	Handoff string // "" unless Row is RowForward with wait_for_night or an open blocker, or a headless RowDesign
	Label   string // key of the label to set ("needs_session" for RowDesign); "" is none
	// Decision is the agent's 🤖 Decision comment on point design, posted before everything
	// else; "" unless RowDesign hands off a brainstorm run without a human.
	Decision string
}

// Target is where a forwarded issue is started from.
type Target struct {
	Language, Worktree, DefaultBranch string // the main checkout and its default branch, for the handoff
	WaitForNight                      bool
	Repo                              string       // owner/name of this repo, to tell its blockers from those elsewhere
	OpenRunIssues                     map[int]bool // issues of this repo with an open run
	Parked                            map[int]bool // issues of this repo on Controller with blocked_issue: parked by a tick, not active
	// Design is the decision on point design for gate 4c, nil when the agent was not asked (the
	// decider is human). AnswerHeadless hands off a brainstorm run without a human when
	// DesignHeadlessOK holds; any other answer keeps today's RowDesign with DesignReason as advice.
	Design       *decision.Decision
	DesignReason string // the judge's reason, or why it could not judge
}

// Choose picks the first row that fits; j is nil only when devs is not empty.
func Choose(f Facts, devs []Deviation, g0 *Gate0, j *Judgment, l repoconfig.Labels, t Target) Outcome {
	language := t.Language
	h := func(key string) string { return protocol.Heading(key, language) }
	o, route, body := chooseRow(RowOf(f, devs, g0, j, l, t), f, devs, g0, j, l, t, h)
	if j != nil && len(j.Estimate) > 0 {
		body = append(body, estimateLine(j.Estimate, h))
	}
	if o.Marker.Stop && o.Row != RowInvariant {
		body = append(body, h("triage_stop_expires"))
	}

	fix := h("triage_fix_other")
	switch {
	case ToController(o) && o.Handoff != "":
		fix = h("triage_fix_forwarded")
	case o.Row == RowForward:
		fix = h("triage_fix_forwarded_now") // no handoff to delete
	}
	parts := []string{protocol.RenderTriageMarker(o.Marker), "**" + h("triage_title") + "** · " + route}
	o.Comment = strings.Join(parts, "\n") + "\n\n" + strings.Join(body, "\n\n") + "\n\n<sub>" + fix + "</sub>"
	return o
}

// estimateLine renders the estimate as one paragraph: a size per clock (XS..XL stay untranslated),
// the model's reason in brackets for an unknown clock, and the source of the estimate.
func estimateLine(e Estimate, h func(string) string) string {
	parts := []string{"**" + h("triage_estimate") + "**"}
	for _, ce := range e {
		size := string(ce.Size)
		if ce.Size == SizeUnknown {
			size = h("triage_estimate_unknown") + unknownReason(ce.Reason, h)
		}
		parts = append(parts, h("triage_estimate_"+string(ce.Clock))+": "+size)
	}
	return strings.Join(parts, " · ") + fmt.Sprintf(" — %s: triage %s v%d", h("triage_estimate_source"), Model, Version)
}

// unknownReason is the bracketed reason after an unknown size: the fixed invalid-estimate reason is
// stored in English and shown in the comment language, any other reason is model text.
func unknownReason(reason string, h func(string) string) string {
	switch reason {
	case "":
		return ""
	case invalidEstimateReason:
		return " (" + h("triage_estimate_invalid") + ")"
	}
	return " (" + modelText(reason) + ")"
}

// chooseRow is the row-specific part of Choose: the outcome with its row, marker (and label or
// handoff), the route line and the paragraphs between the head line and the fix line.
func chooseRow(row Row, f Facts, devs []Deviation, g0 *Gate0, j *Judgment, l repoconfig.Labels, t Target, h func(string) string) (Outcome, string, []string) {
	var o Outcome
	var body []string // paragraphs between the head line and the fix line
	var route, text string

	switch row {
	case RowInvariant:
		o.Row = RowInvariant
		o.Marker = protocol.TriageMarker{Gate: "invariant", Stop: true}
		route = fmt.Sprintf("#%d %s", f.Number, h("triage_invariant"))
		body = append(body, invariantLines(devs, h), h("triage_invariant_note"))
	case RowRedundant:
		o.Row = RowRedundant
		o.Marker = protocol.TriageMarker{Gate: gateOf(j, g0)}
		route = routeLine(j, g0)
		text := h("triage_done")
		if j.Redundancy == "duplicate" {
			text = h("triage_duplicate") + " #" + strconv.Itoa(j.RedundancyIssue)
		}
		body = append(body, text+": "+modelText(j.RedundancyEvidence), h("triage_redundant_note"))
	case RowStop:
		o.Row = RowStop
		o.Marker = protocol.TriageMarker{Gate: gateOf(j, g0)}
		if g0 != nil {
			o.Marker = protocol.TriageMarker{Gate: "0", Blockers: g0.Blockers, Label: g0.Label, Stop: true}
		}
		route = routeLine(j, g0)
		body = append(body, h("triage_stop_note"))
	case RowDesign:
		o, body = designRow(f, j, l, t, h)
		route = routeLine(j, g0)
	case RowBlocked:
		o.Row = RowBlocked
		o.Marker = protocol.TriageMarker{Gate: gateOf(j, g0), Blockers: activeNumbers(f.Blockers), Stop: true}
		route = routeLine(j, g0)
		body = append(body, h("triage_blocked_note"))
	case RowInteractive:
		o.Row = RowInteractive
		o.Marker = protocol.TriageMarker{Gate: gateOf(j, g0)}
		route = routeLine(j, g0)
		if name := l.NeedsName(f.Labels); j.Headless && name != "" {
			body = append(body, h("triage_needs_label")+" "+name)
		} else {
			body = append(body, h("triage_interactive")+" "+modelText(j.HeadlessReason))
		}
	case RowUntrusted:
		o.Row = RowUntrusted
		o.Marker = protocol.TriageMarker{Gate: gateOf(j, g0)}
		route = routeLine(j, g0)
		body = append(body, h("triage_untrusted"))
	default: // RowForward
		o.Row = RowForward
		o.Marker = protocol.TriageMarker{Gate: gateOf(j, g0)}
		route = routeLine(j, g0)
		o.Handoff, text = forwardText(f, t, h)
		body = append(body, text)
	}
	return o, route, body
}

// designRow is the outcome and paragraphs of gate 4c: a brainstorm run without a human when the
// agent decided headless and DesignHeadlessOK holds, else the needs_session stop of today, with
// the advice of an answer that was not headless (the caller asks no agent unless DesignHeadlessOK).
func designRow(f Facts, j *Judgment, l repoconfig.Labels, t Target, h func(string) string) (Outcome, []string) {
	questions := questionLines(j.Questions, h("triage_design_questions"), h("question_recommended"))
	if t.Design != nil && t.Design.Answer == decision.AnswerHeadless && DesignHeadlessOK(f, l, t) {
		o := Outcome{Row: RowDesign, Marker: protocol.TriageMarker{Gate: "4c"}}
		o.Handoff = renderHandoff(f.Number, t.Worktree, t.DefaultBranch, cmdBrainstorm, t.WaitForNight, true) + "\n\n" + questions
		o.Decision = decision.RenderComment(*t.Design, modelText(t.DesignReason), "", t.Language)
		return o, []string{h("triage_design_headless"), questions}
	}
	body := []string{h("triage_stop_note"), questions}
	if t.Design != nil && t.Design.Answer != decision.AnswerHeadless && t.DesignReason != "" {
		body = append(body, h("triage_design_advice")+" "+modelText(t.DesignReason))
	}
	return designStop(f, l), body
}

// designStop is the outcome of a gate 4c that waits for a session: label needs_session, and a
// marker that keeps it (never the blocked label) as its stop, so it still holds when the blockers
// close while the issue waits.
func designStop(f Facts, l repoconfig.Labels) Outcome {
	o := Outcome{Row: RowDesign, Marker: protocol.TriageMarker{Gate: "4c"}, Label: "needs_session"}
	open := activeNumbers(f.Blockers)
	if name := l.NeedsSession; name != "" && (len(open) > 0 || slices.Contains(f.Labels, name)) {
		o.Marker.Label, o.Marker.Stop = name, true
	}
	if len(open) > 0 {
		o.Marker.Blockers, o.Marker.Stop = open, true
	}
	return o
}

// DesignHeadlessOK reports whether gate 4c may hand f to a brainstorm run without a human: its
// author is trusted, it carries no needs_* label (a human owns it) and the status gate lets it
// activate (issuestate.MayActivate with the exception of #1004). Only then is the agent asked.
func DesignHeadlessOK(f Facts, l repoconfig.Labels, t Target) bool {
	return f.AuthorTrusted && l.NeedsName(f.Labels) == "" && activeSoleBlocker(f.Blockers, t)
}

// ToController reports whether outcome o moves the issue to Controller: a forward, or a gate 4c
// that hands off a brainstorm run without a human.
func ToController(o Outcome) bool {
	return o.Row == RowForward || (o.Row == RowDesign && o.Handoff != "")
}

// RowOf is the row Choose picks for the same arguments, so a caller can ask a decision for
// RowDesign before Choose.
func RowOf(f Facts, devs []Deviation, g0 *Gate0, j *Judgment, l repoconfig.Labels, t Target) Row {
	if len(devs) > 0 {
		return RowInvariant
	}
	return forwardedRow(j, g0, f, l, t)
}

// forwardText is the handoff (when there is one) and the paragraph of a forwarded issue.
func forwardText(f Facts, t Target, h func(string) string) (handoff, text string) {
	blocked := len(issuestate.ActiveBlockers(f.Blockers)) > 0
	if t.WaitForNight || blocked {
		handoff = RenderHandoff(f.Number, t.Worktree, t.DefaultBranch, t.WaitForNight)
	}
	switch {
	case blocked:
		return handoff, h("triage_forwarded_blocked")
	case t.WaitForNight:
		return handoff, h("triage_forwarded_night")
	}
	return handoff, h("triage_forwarded_now")
}

// judgedRow is the row of a valid judgment, never RowInvariant: the first that fits wins.
// An active blocker keeps an issue off Controller as RowBlocked, after RowDesign (gate 4c keeps
// its questions) and before the headless and author checks. An issue that carries a needs_*
// label is never forwarded: a human owns it, so it ends as RowInteractive, before the author check.
func judgedRow(j *Judgment, g0 *Gate0, f Facts, l repoconfig.Labels) Row {
	switch {
	case j.Redundancy == "duplicate" || j.Redundancy == "done":
		return RowRedundant
	case isStop(j, g0):
		return RowStop
	case j.Gate == 4 && j.Sub == "c":
		return RowDesign
	case len(issuestate.ActiveBlockers(f.Blockers)) > 0:
		return RowBlocked
	case needsHuman(j, f, l):
		return RowInteractive
	case !f.AuthorTrusted:
		return RowUntrusted
	}
	return RowForward
}

// blockedForwardOK is true when an issue that RowBlocked holds back may go to Controller anyway:
// it is headless, trusted, without a needs_* label, at gate 2, 4a or 4b with a priority, and its
// only open blocker is already active (on Controller, or with an open run in this repo).
func blockedForwardOK(j *Judgment, f Facts, l repoconfig.Labels, t Target) bool {
	if !j.Headless || !f.AuthorTrusted || l.NeedsName(f.Labels) != "" || f.PrioWeight <= 0 {
		return false
	}
	return forwardableGate(j) && activeSoleBlocker(f.Blockers, t)
}

// forwardableGate is true for gate 2, 4a and 4b.
func forwardableGate(j *Judgment) bool {
	return j.Gate == 2 || (j.Gate == 4 && (j.Sub == "a" || j.Sub == "b"))
}

// activeSoleBlocker is true when the status gate lets the issue activate: no active blocker, or
// exactly one that is on Controller or has an open run in this repo (the exception of #1004).
func activeSoleBlocker(bs []forge.Blocker, t Target) bool {
	ok, _ := issuestate.MayActivate(bs, t.SoleActive)
	return ok
}

// SoleActive is the exception of #1004 for issuestate.MayActivate: a lone active blocker is on
// Controller or has an open run in this repo. A blocker of this repo that a tick parked on Controller
// (blocked_issue, in Parked) is not active: nothing runs on it.
func (t Target) SoleActive(b forge.Blocker) bool {
	if b.Repo == t.Repo && t.Parked[b.Issue] {
		return false
	}
	return issuestate.SoleActiveIn(t.Repo, t.OpenRunIssues)(b)
}

// activeNumbers are the issue numbers of the active blockers in bs, nil when there are none.
func activeNumbers(bs []forge.Blocker) []int {
	var out []int
	for _, b := range issuestate.ActiveBlockers(bs) {
		out = append(out, b.Issue)
	}
	return out
}

// forwardedRow is judgedRow, except that a blocked issue whose only blocker is already active goes on.
func forwardedRow(j *Judgment, g0 *Gate0, f Facts, l repoconfig.Labels, t Target) Row {
	row := judgedRow(j, g0, f, l)
	if row == RowBlocked && blockedForwardOK(j, f, l, t) {
		return RowForward
	}
	return row
}

// isStop is true for the fixed gate 0 stop and for a judged gate 0 or 1.
func isStop(j *Judgment, g0 *Gate0) bool {
	return g0 != nil || j.Gate == 0 || j.Gate == 1
}

// needsHuman is true when the issue is not headless or carries a needs_* label.
func needsHuman(j *Judgment, f Facts, l repoconfig.Labels) bool {
	return !j.Headless || l.NeedsName(f.Labels) != ""
}

// cmdStartIssue and cmdBrainstorm are the next commands of the handoffs triage writes.
const (
	cmdStartIssue = "/lighthouse-start-issue"
	cmdBrainstorm = "/superpowers:brainstorming"
)

// RenderHandoff writes the handoff comment that /lighthouse-start-issue starts from; "when: night"
// only when night is set.
func RenderHandoff(issue int, worktree, branch string, night bool) string {
	return renderHandoff(issue, worktree, branch, cmdStartIssue+" "+strconv.Itoa(issue), night, false)
}

// renderHandoff writes a handoff with next; "when: night" when night is set, and "when: now"
// otherwise only with when (ParseHandoff needs a when field).
func renderHandoff(issue int, worktree, branch, next string, night, when bool) string {
	lines := []string{
		protocol.Robot + " " + protocol.Heading("kind_handoff", "en"),
		"issue: #" + strconv.Itoa(issue),
		"worktree: " + worktree,
		"branch: " + branch,
		"next: " + next,
	}
	switch {
	case night:
		lines = append(lines, "when: night")
	case when:
		lines = append(lines, "when: now")
	}
	return strings.Join(lines, "\n")
}

// gateOf is the marker gate: "0" for a fixed stop, else the gate of the judgment.
func gateOf(j *Judgment, g0 *Gate0) string {
	switch {
	case g0 != nil:
		return "0"
	case j.Gate == 4:
		return "4" + j.Sub
	}
	return strconv.Itoa(j.Gate)
}

func invariantLines(devs []Deviation, h func(string) string) string {
	var lines []string
	for _, d := range devs {
		switch d.Kind {
		case "missing":
			lines = append(lines, fmt.Sprintf("- %s `%s`", h("triage_invariant_missing"), oneLine(d.Prefix)))
		case "many":
			lines = append(lines, fmt.Sprintf("- %s `%s`: %s", h("triage_invariant_many"), oneLine(d.Prefix), oneLine(strings.Join(d.Found, ", "))))
		default:
			lines = append(lines, fmt.Sprintf("- %s: %s", h("triage_invariant_blocking"), oneLine(strings.Join(d.Found, ", "))))
		}
	}
	return strings.Join(lines, "\n")
}

func questionLines(qs []Question, title, recommended string) string {
	lines := []string{"**" + title + "**", ""}
	for i, q := range qs {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, modelText(q.Text)))
		for k, opt := range q.Options {
			line := fmt.Sprintf("   %c) %s", 'a'+k, modelText(opt))
			if k == q.Recommended {
				line += " " + recommended
			}
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

var escapeModelText = strings.NewReplacer(
	"```", "'''", "~~~", "'''",
	"<!--", "&lt;!--", "<sub", "&lt;sub", "</sub", "&lt;/sub",
	"\r\n", " ", "\n", " ", "\r", " ",
)

// oneLine puts free model text on one line, without a code fence, a <sub> or a comment opener,
// as _regel does in paia.
func oneLine(s string) string {
	return strings.TrimSpace(escapeModelText.Replace(s))
}

// modelRefs matches the start of what GitHub turns into a mention or an issue reference:
// @name, #N and owner/repo#N.
var modelRefs = regexp.MustCompile(`@[0-9A-Za-z]|#[0-9]`)

// modelText is oneLine with a zero-width joiner after the @ or # of every mention or issue
// reference, so free model text notifies no one and makes no cross-reference.
func modelText(s string) string {
	return modelRefs.ReplaceAllStringFunc(oneLine(s), func(m string) string { return m[:1] + "\u200d" + m[1:] })
}

// routeLine keeps the parts Go wrote: the whole gate-0 line, or the checked "#<nr> <gate> <n>:"
// prefix of the model's line, whose #<nr> is the issue itself.
func routeLine(j *Judgment, g0 *Gate0) string {
	if g0 != nil {
		return oneLine(j.RouteLine)
	}
	head, tail, ok := strings.Cut(j.RouteLine, ": ")
	if !ok {
		return modelText(j.RouteLine)
	}
	return oneLine(head) + ": " + modelText(tail)
}
