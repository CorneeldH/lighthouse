package dispatch

import (
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// permWorktree and permPath are the worktree of run 5 in permission-decide-agent and the file in
// it the session asks to edit.
const (
	permWorktree = "/home/u/r/.claude/worktrees/issue-7-bouw-de-keten"
	permPath     = permWorktree + "/x.go"
)

// permissionAgentInput is permission-decide-agent: run 5 of issue 7 waits max_wait on a prompt for
// Edit on permPath inside its worktree, the permission point decided by agent, every slot taken.
func permissionAgentInput(t *testing.T) Input {
	t.Helper()
	return loadInput(t, "permission-decide-agent")
}

// permissionNote is the permission note of run 5.
func permissionNote(in Input) *Permission { return in.Repos[0].Runs[5].Permission }

// permissionKey is the decision key of the permission point for tool and path on session.
func permissionKey(session, tool, path string) string {
	return decision.Key(decision.PointPermission, decision.ObjectPermissionOf(session, tool, path))
}

// humanPermission fails unless got is the one human question for the prompt that stops the
// session: the rule 16 action from before the permission point.
func humanPermission(t *testing.T, got []Action) {
	t.Helper()
	a := only(t, got)
	if a.Kind != KindHandsQuestion || !a.Stop || a.RunID != 5 || a.Reason != "reason_permission" || a.SessionID != session5 {
		t.Fatalf("got %+v, want the stopping hands_question of run 5", a)
	}
}

// permissionDecideOf fails unless got is one permission_decide that closes run 5 under key.
func permissionDecideOf(t *testing.T, got []Action, key string) Action {
	t.Helper()
	a := only(t, got)
	if a.Kind != KindPermissionDecide || a.TriggerKey != key || a.Decider != string(decision.KindAgent) {
		t.Fatalf("got %+v, want permission_decide under %s", a, key)
	}
	return a
}

// (b) The agent deciding permission, a prompt for Edit on a file in the worktree after max_wait:
// one permission_decide that closes and stops run 5 under the key of session, tool and path, with
// the tool and path for the judge. The slots are full, yet the brake does not defer it and no
// start or move of issue 7 comes in the same tick. Red without the rule in permission().
func TestPermissionDecideAgentPlansClose(t *testing.T) {
	t.Parallel()
	a := permissionDecideOf(t, Decide(permissionAgentInput(t)), permissionKey(session5, "Edit", permPath))
	if a.RunID != 5 || a.Outcome != runs.Returned || !a.Stop || a.PermissionPrompt != "" {
		t.Errorf("got %+v, want the stopping returned close of run 5 without a prompt", a)
	}
	if a.PermissionTool != "Edit" || a.PermissionPath != permPath || a.Worktree != permWorktree || a.SessionID != session5 {
		t.Errorf("got tool %q path %q worktree %q session %q", a.PermissionTool, a.PermissionPath, a.Worktree, a.SessionID)
	}
}

// (a) Without [decisions.permission] rule 16 stays the human question. Red when the planner
// takes the point without its decider.
func TestPermissionDecideHumanByDefault(t *testing.T) {
	t.Parallel()
	in := permissionAgentInput(t)
	in.Repos[0].Deciders = nil
	humanPermission(t, Decide(in))
	in.Repos[0].Deciders = map[string]decision.DeciderKind{decision.PointPermission: decision.KindHuman}
	humanPermission(t, Decide(in))
}

// (f) [decisions] unreadable: rule 16 as before. Red when decisionsDown is not checked.
func TestPermissionDecideDecisionsDown(t *testing.T) {
	t.Parallel()
	in := permissionAgentInput(t)
	in.Repos[0].DecisionsErr = "bad toml"
	humanPermission(t, Decide(in))
}

// A run on a node: rule 16 as before, no judge. A node launch carries no allow rule, so an allow
// would be untrue. Red without the Node check in permissionJudged.
func TestPermissionDecideNodeRunAsksHuman(t *testing.T) {
	t.Parallel()
	in := permissionAgentInput(t)
	in.Repos[0].History[0].Node = "pi"
	humanPermission(t, Decide(in))
}

// (c) A missing path never reaches the judge: the first prompt stops for the resume with the path
// (permissionStop), the prompt of that resume asks the human with hands_permission_missing.
func TestPermissionDecideMissingNeverJudged(t *testing.T) {
	t.Parallel()
	in := permissionAgentInput(t)
	permissionNote(in).Missing = true
	a := only(t, Decide(in))
	if a.Kind != KindClose || a.PermissionPrompt == "" {
		t.Fatalf("first prompt: got %+v, want the permissionStop close", a)
	}
	in.Repos[0].History[0].TriggerKey = triggerPermission + ":4"
	a = only(t, Decide(in))
	if a.Kind != KindHandsQuestion || a.Hands != "hands_permission_missing" {
		t.Fatalf("resumed prompt: got %+v, want hands_permission_missing", a)
	}
}

// (d) The floor sends the prompt to the human, never the judge: a path outside the worktree, one
// under .git, the tool Bash, and a note without a resolved path.
func TestPermissionDecideFloorAsksHuman(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]func(p *Permission){
		"outside":    func(p *Permission) { p.Path, p.ResolvedPath = "/home/u/other/x.go", "/home/u/other/x.go" },
		"dot git":    func(p *Permission) { p.Path, p.ResolvedPath = permWorktree+"/.git/config", permWorktree+"/.git/config" },
		"bash":       func(p *Permission) { p.Tool = "Bash" },
		"unresolved": func(p *Permission) { p.ResolvedPath = "" },
		"resolved outside": func(p *Permission) {
			p.ResolvedPath = "/home/u/elsewhere/x.go"
		},
	} {
		t.Run(name, func(t *testing.T) {
			in := permissionAgentInput(t)
			edit(permissionNote(in))
			humanPermission(t, Decide(in))
		})
	}
}

// The floor compares the resolved path with the resolved worktree: a worktree reached through a
// symlink is judged on its resolved root, not on the spelling of the note. The action carries the
// resolved path too, so the Decision, the key and the allow rule name one file.
func TestPermissionDecideComparesResolvedWorktree(t *testing.T) {
	t.Parallel()
	in := permissionAgentInput(t)
	p := permissionNote(in)
	p.Worktree, p.ResolvedPath, p.ResolvedWorktree = "/link/wt", "/real/wt/x.go", "/real/wt"
	a := permissionDecideOf(t, Decide(in), permissionKey(session5, "Edit", "/real/wt/x.go"))
	if a.PermissionPath != "/real/wt/x.go" {
		t.Errorf("PermissionPath %q, want the resolved path of the key, not %q", a.PermissionPath, p.Path)
	}
	p.ResolvedWorktree = ""
	humanPermission(t, Decide(in))
}

// A Write prompt is keyed on Edit, the tool of its allow rule, while the judge still reads Write;
// after an Edit decision on the same path in the session it goes to the human. Red when the key
// takes the prompt tool.
func TestPermissionDecideWriteSharesEditCeiling(t *testing.T) {
	t.Parallel()
	key := permissionKey(session5, "Edit", permPath)
	in := permissionAgentInput(t)
	permissionNote(in).Tool = "Write"
	if a := permissionDecideOf(t, Decide(in), key); a.PermissionTool != "Write" {
		t.Errorf("PermissionTool %q, want the prompt tool Write", a.PermissionTool)
	}
	spentRows(in, session5, key)
	humanPermission(t, Decide(in))
}

// spentRows puts before run 5 the closed run 4 whose prompt the agent judged under key, and makes
// run 5 the resume of it on session.
func spentRows(in Input, session, key string) {
	repo := &in.Repos[0]
	prev := repo.History[0]
	prev.ID, prev.Open, prev.Outcome, prev.EndedAt = 4, false, runs.Returned, prev.StartedAt
	prev.SessionID, prev.PermissionDecision, prev.AllowRule = session, key, "Edit(//x)"
	repo.History[0].TriggerKey, repo.History[0].Trigger = triggerPermission+":4", triggerAnswer
	repo.History = append([]runs.Row{prev}, repo.History...)
}

// (e) One allow per tool and path per session: after the allow row and its resume on the same
// session, the same prompt goes to the human. Red when the ceiling is not checked.
func TestPermissionDecideSpentAsksHuman(t *testing.T) {
	t.Parallel()
	in := permissionAgentInput(t)
	spentRows(in, session5, permissionKey(session5, "Edit", permPath))
	humanPermission(t, Decide(in))
}

// (e) The ceiling is per session, tool and path: an earlier decision on another session or for
// another path leaves this prompt to the judge. Red when the ceiling matches too wide.
func TestPermissionDecideSpentOtherKey(t *testing.T) {
	t.Parallel()
	key := permissionKey(session5, "Edit", permPath)
	for name, spent := range map[string]string{
		"other session": permissionKey("99999999-2222-4333-8444-555555555555", "Edit", permPath),
		"other path":    permissionKey(session5, "Edit", permWorktree+"/y.go"),
		"other tool":    permissionKey(session5, "Read", permPath),
	} {
		t.Run(name, func(t *testing.T) {
			in := permissionAgentInput(t)
			spentRows(in, session5, spent)
			permissionDecideOf(t, Decide(in), key)
		})
	}
}
