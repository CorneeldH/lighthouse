package dispatch

import (
	"strings"
	"testing"
	"time"
)

// The #906 scenario: a session asks permission for a skill file under its home directory that does
// not exist, while the same file lies in its worktree.
const (
	missingSkillPath = "/home/vscode/.claude/skills/lighthouse-review-plan/reviewer-prompt.md"
	worktreeSkill    = "/home/u/r/.claude/worktrees/issue-7-bouw-de-keten/.claude/skills/lighthouse-review-plan/reviewer-prompt.md"
)

// missingPathTick is the first tick of the scenario: run 5 is open and its note asks for
// missingSkillPath, missing, with the given Candidates.
func missingPathTick(t *testing.T, candidates []string) Input {
	t.Helper()
	in := loadInput(t, "permission-missing-no-hit")
	p := in.Repos[0].Runs[5].Permission
	p.Path, p.Candidates = missingSkillPath, candidates
	return in
}

// noHandsQuestion fails when an action is the human question for a missing path.
func noHandsQuestion(t *testing.T, tick string, got []Action) {
	t.Helper()
	for _, a := range got {
		if a.Hands == "hands_permission_missing" {
			t.Errorf("%s: asked the human for a missing path: %+v", tick, a)
		}
	}
}

// closedByStop returns the single close action of tick 1 and checks it stops the session.
func closedByStop(t *testing.T, got []Action) Action {
	t.Helper()
	if len(got) != 1 || got[0].Kind != KindClose || !got[0].Stop || got[0].PermissionPrompt == "" {
		t.Fatalf("tick 1: want one stopping close with a permission_prompt, got %+v", got)
	}
	return got[0]
}

// secondTick is the next tick after the close of tick 1: the run row is closed and holds the
// prompt, nothing is open and no run state is measured any more.
func secondTick(in Input, closed Action) Input {
	repo := &in.Repos[0]
	row := &repo.History[0]
	row.Open, row.Outcome, row.Reason = false, closed.Outcome, "wacht op permissie"
	row.EndedAt = in.Now
	row.PermissionPrompt = closed.PermissionPrompt
	repo.Snapshot.OpenRuns = nil
	repo.Runs, repo.Stands = nil, nil
	in.Now = in.Now.Add(5 * time.Minute)
	return in
}

func TestPermissionMissingSkillFileResumesWithWorktreePath(t *testing.T) {
	t.Parallel()
	in := missingPathTick(t, []string{worktreeSkill})
	got := Decide(in)
	noHandsQuestion(t, "tick 1", got)
	closed := closedByStop(t, got)
	if !strings.Contains(closed.PermissionPrompt, worktreeSkill) {
		t.Errorf("tick 1 prompt lacks the worktree path:\n%s", closed.PermissionPrompt)
	}

	got = Decide(secondTick(in, closed))
	noHandsQuestion(t, "tick 2", got)
	if len(got) != 1 || got[0].Kind != KindResume || got[0].TriggerKey != "permission:5" {
		t.Fatalf("tick 2: want one resume of permission:5, got %+v", got)
	}
	if !strings.Contains(got[0].Prompt, worktreeSkill) {
		t.Errorf("tick 2 resume prompt lacks the worktree path:\n%s", got[0].Prompt)
	}
}

func TestPermissionMissingNoHitResumesThenAsksHuman(t *testing.T) {
	t.Parallel()
	in := missingPathTick(t, nil)
	closed := closedByStop(t, Decide(in))
	if !strings.Contains(closed.PermissionPrompt, missingSkillPath) {
		t.Errorf("tick 1 prompt lacks the asked path:\n%s", closed.PermissionPrompt)
	}
	got := Decide(secondTick(in, closed))
	if len(got) != 1 || got[0].Kind != KindResume || got[0].Prompt != closed.PermissionPrompt {
		t.Fatalf("tick 2: want one resume with the none prompt, got %+v", got)
	}

	// The resumed run asks again, still for a missing path: now the human is asked.
	again := missingPathTick(t, nil)
	again.Repos[0].History[0].TriggerKey = "permission:5"
	again.Repos[0].Snapshot.OpenRuns[0].TriggerKey = "permission:5"
	got = Decide(again)
	if len(got) != 1 || got[0].Kind != KindHandsQuestion || got[0].Hands != "hands_permission_missing" {
		t.Fatalf("second prompt: want hands_question hands_permission_missing, got %+v", got)
	}
}
