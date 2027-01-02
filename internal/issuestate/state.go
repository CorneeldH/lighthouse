// Package issuestate holds the deterministic rules of the issue status model: the state of an
// issue, the rank rule for its blocking label and giving an issue back to `To do`. The rules come
// from the status model spec of issue 433 (its state table, the give-back by the controller and
// the one place for the rules); the rank is the one in the developer label taxonomy.
//
// tests/pack/fixtures/issue-state/cases.json holds the test cases of Of. The web UI (issueState())
// reads the same file, so both carry one rule.
package issuestate

import (
	"slices"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// State is the state of an issue.
type State string

// The states of an issue. Blocked is not a state: it is the flag Result.Blocked.
const (
	Done         State = "done"
	NeedsSession State = "needs_session"
	NeedsAction  State = "needs_action"
	Active       State = "active"
	Ready        State = "ready"
)

// Board statuses that make an issue active.
const (
	statusInProgress = "In progress"
	statusController = "Controller"
)

// Input is what the state of an issue follows from.
type Input struct {
	Closed       bool
	Labels       []string // label names on the issue
	Status       string   // board Status name; "" without one
	Run          string   // "open", "parked" or "" (dispatch.RunView.State)
	Blockers     []forge.Blocker
	OpenQuestion bool // protocol.Classify(...).State == protocol.StateQuestion
	// QuestionNeed is the kind of the open question, protocol.NeedDecide or protocol.NeedDo;
	// "" without an open question. Of does not read it.
	QuestionNeed string
	// OpenPR is true when the issue has an open pull request.
	OpenPR bool
	// Waiting is true when the issue is in the `waiting` list of the tick (parked behind another
	// issue or a pull request).
	Waiting bool
}

// Result is the state of an issue and whether a blockade lies on it.
type Result struct {
	State   State
	Blocked bool
	// Controller is true for a ready or active issue that lies with the controller: board Status
	// Controller, an open or parked run, or a place in the tick's waiting list.
	Controller bool
}

// Of is the state of an issue: the first row that fits.
//
//  1. closed: done.
//  2. an open question of any kind (also with a blockade): needs_action, Blocked only for a
//     blocked_* label. Input.QuestionNeed plays no part.
//  3. the needs_session label (also with a blockade): needs_session.
//  4. the needs_action label (also with a blockade): needs_action, Blocked only for a blocked_*
//     label.
//  5. an open or parked run: active.
//  6. board Status Controller with an open pull request and without a blockade: active.
//  7. Status In progress without a blockade: active.
//  8. else ready; so is Controller that waits on a place, the night, the tick or another issue.
//
// A blockade is a blocked_issue or blocked_external label or an open blocker. Blocked is true
// for a blockade, except on a closed issue. On needs_action (open question or label) only the
// label counts: an open blocker alone does not set Blocked there, because the human can answer
// or act while the blocker is open; a blocked_* label says the issue cannot move now, so the
// inbox can leave it out. A blockade does not change
// the state of needs_session or of a run; it keeps Controller (row 6) and In progress (row 7)
// without a run from being active.
//
// Controller is true for ready and active when the issue lies with the controller: Status
// Controller, an open or parked run, or Input.Waiting. It is never set on the other states.
func Of(in Input, l repoconfig.Labels) Result {
	has := func(names ...string) bool {
		for _, n := range names {
			if n != "" && slices.Contains(in.Labels, n) {
				return true
			}
		}
		return false
	}
	if in.Closed {
		return Result{State: Done}
	}
	blockLabel := has(l.BlockedIssue, l.BlockedExternal)
	blocked := blockLabel || len(OpenBlockers(in.Blockers)) > 0
	run := in.Run == "open" || in.Run == "parked"
	controller := run || in.Status == statusController || in.Waiting
	switch {
	case in.OpenQuestion:
		return Result{State: NeedsAction, Blocked: blockLabel}
	case has(l.NeedsSession):
		return Result{State: NeedsSession, Blocked: blocked}
	case has(l.NeedsAction):
		return Result{State: NeedsAction, Blocked: blockLabel}
	case run,
		in.Status == statusController && in.OpenPR && !blocked,
		in.Status == statusInProgress && !blocked:
		return Result{State: Active, Blocked: blocked, Controller: controller}
	}
	return Result{State: Ready, Blocked: blocked, Controller: controller}
}

// Stop is the route-issue gate 0 stop: a fixed stop, a blocked_external label or a blocked_issue
// without an open relation. An open blocker alone is no stop; it only keeps the issue off
// Controller.
type Stop struct {
	Label    string // labels.blocked_issue or labels.blocked_external
	Blockers []int  // open blocked_by numbers (only with blocked_external)
}

// GateZero reports the fixed gate 0 stop, the first rule that fits wins: needs_session never
// stops (it routes on to the shaping gate); blocked_issue without an open blocker stops (the
// relation lapsed or was never linked); blocked_external stops with its open blockers, also next
// to a blocked_issue that still has an open blocker; blocked_issue with an open blocker does not
// stop; anything else, an open blocker without a label too, does not stop.
func GateZero(labels []string, blockers []forge.Blocker, l repoconfig.Labels) (Stop, bool) {
	has := func(name string) bool { return name != "" && slices.Contains(labels, name) }
	open := OpenBlockers(blockers)
	switch {
	case has(l.NeedsSession):
		return Stop{}, false
	case has(l.BlockedIssue) && len(open) == 0:
		return Stop{Label: l.BlockedIssue}, true
	case has(l.BlockedExternal):
		return Stop{Label: l.BlockedExternal, Blockers: open}, true
	}
	return Stop{}, false
}

// OpenBlockers is the issue numbers of the blockers with state OPEN, in input order; nil for
// none. A merged PR of a blocker does not make it closed.
func OpenBlockers(bs []forge.Blocker) []int {
	var out []int
	for _, b := range bs {
		if b.State == "OPEN" {
			out = append(out, b.Issue)
		}
	}
	return out
}

// OnIssueBranch reports whether a PR head branch belongs to issue nr: issue-<nr> or
// issue-<nr>-…. Only the branch name counts; the repo of the head is not known.
func OnIssueBranch(nr int, headRef string) bool {
	branch := "issue-" + strconv.Itoa(nr)
	return headRef == branch || strings.HasPrefix(headRef, branch+"-")
}
