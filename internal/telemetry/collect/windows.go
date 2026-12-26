package collect

import (
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/chainparts"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

// windowSkillEvent is the Event of a Window that marks an invoked skill.
const windowSkillEvent = "skill"

// ChainPartAt is the chain part of the last skill window that starts at or before at and whose
// skill is a chain skill; "" without such a window. A session_start window and a skill that is
// no chain skill set nothing. ws is sorted by time, as ReadWindows returns it.
func ChainPartAt(ws []Window, at time.Time) string {
	part := ""
	for _, w := range ws {
		if w.At.After(at) {
			break
		}
		if p, ok := windowPart(w); ok {
			part = p
		}
	}
	return part
}

// windowPart is the chain part a window opens, if it opens one.
func windowPart(w Window) (string, bool) {
	if w.Event != windowSkillEvent {
		return "", false
	}
	return chainparts.ForSkill(w.Skill)
}

// AssignChainParts gives every message without a chain part one: attrPart, the
// lighthouse.chain_part attribute of the session, when it is set, else the part of the window
// the message falls in (ChainPartAt). The assignment happens on reading, never on storing: a
// window that becomes readable later still counts in a later pass.
func AssignChainParts(rd *reading.Reading, ws []Window, attrPart string) {
	for i := range rd.Messages {
		m := &rd.Messages[i]
		switch {
		case m.ChainPart != "":
		case attrPart != "":
			m.ChainPart = attrPart
		default:
			m.ChainPart = ChainPartAt(ws, m.At)
		}
	}
}

// LinkByFirstWindow gives every entry without a branch the branch of the first window when that
// branch names an issue by the rules of telemetry.Link (the default branch names none), so the
// session links to that issue. It says whether it did.
func LinkByFirstWindow(rd *reading.Reading, ws []Window, defaultBranch string) bool {
	if issueFromWindows(defaultBranch, ws) == 0 {
		return false
	}
	for i := range rd.Entries {
		if rd.Entries[i].Branch == "" {
			rd.Entries[i].Branch = ws[0].Branch
		}
	}
	return true
}

// issueFromWindows is the issue the branch of the first window names; 0 for none.
func issueFromWindows(defaultBranch string, ws []Window) int {
	if len(ws) == 0 {
		return 0
	}
	return telemetry.Link(defaultBranch, []telemetry.Line{{Branch: ws[0].Branch}}).Issue
}
