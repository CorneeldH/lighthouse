package dispatch

import (
	"cmp"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// KindPermissionDecide asks the judge of the permission point whether the run may get the allow
// rule for one tool on one path (PermissionTool, PermissionPath) after a permission prompt that
// waited max_wait. It is the close of run RunID as returned with Stop, like permissionStop: the
// open row holds the issue, so the resume can only come in the next tick. Apply judges, posts the
// 🤖 Decision under TriggerKey, and writes the verdict on the closed row; human, an error or an
// unknown verdict gives the human question of rule 16 without an allow.
const KindPermissionDecide Kind = "permission_decide"

// permissionDecide plans the judge of the permission point for prompt p of the run: only with the
// agent deciding the point and [decisions] readable, for a run on this host (a node launch carries
// no allow rule, so an allow there would be untrue), when the floor lets the prompt pass on the
// path the hook resolved (compared with the resolved worktree), and when the session got no
// decision on this rule tool and path before (permissionSpent; Write shares the Edit rule). Otherwise ok is false and rule 16 asks
// the human as before.
func (c runCtx) permissionDecide(p *Permission) (Action, bool) {
	if !c.permissionJudged() {
		return Action{}, false
	}
	prompt := decision.PermissionPrompt{Tool: p.Tool, Path: p.ResolvedPath, Missing: p.Missing, Resolved: p.ResolvedPath != ""}
	if ok, _ := decision.PermissionFloor(prompt, cmp.Or(p.ResolvedWorktree, p.Worktree)); !ok {
		return Action{}, false
	}
	// Keyed on the tool of the allow rule: Edit and Write share one rule, so one ceiling.
	key := decision.Key(decision.PointPermission, decision.ObjectPermissionOf(c.row.SessionID, allowRuleTools[p.Tool], p.ResolvedPath))
	if permissionSpent(c.history, key) {
		return Action{}, false
	}
	a := c.closed(runs.Returned)
	a.Kind, a.Stop, a.TriggerKey, a.Decider = KindPermissionDecide, true, key, string(decision.KindAgent)
	a.Reason, a.ReasonArg = reasonPermission, permissionArg(p)
	// The resolved worktree, as the path: the judge reads both on the same root.
	a.SessionID, a.Worktree = c.row.SessionID, cmp.Or(p.ResolvedWorktree, p.Worktree)
	// The resolved path, as in the key: the 🤖 Decision, the key and the allow rule name one file.
	a.PermissionTool, a.PermissionPath = p.Tool, p.ResolvedPath
	return a, true
}

// permissionJudged reports whether the permission point may go to its judge for this run: the
// agent decides it, [decisions] is readable, and the run is on self. nodeapi.LaunchRequest has no
// allow rule, so the resume of a node run would come without the rule the 🤖 Decision promised.
func (c runCtx) permissionJudged() bool {
	return c.deciders[decision.PointPermission] == decision.KindAgent && !c.decisionsDown && c.row.Node == ""
}

// permissionSpent reports whether a run row already carries the permission decision key: the
// ceiling of one decision per tool and path per session. The key names the session, so the chain
// of runs on one session (a resume is a new row on it) shares it. trigger_key cannot carry it: a
// close does not rewrite that key, and the resume row takes permission:<id>.
func permissionSpent(history []runs.Row, key string) bool {
	return slices.ContainsFunc(history, func(row runs.Row) bool { return row.PermissionDecision == key })
}
