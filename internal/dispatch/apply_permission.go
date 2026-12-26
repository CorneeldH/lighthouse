package dispatch

// This file applies KindPermissionDecide: the judge of the permission point says whether a run may
// get the allow rule for one tool on one path. Only allow or human. The 🤖 Decision is posted
// before the session stops (fail closed), and the verdict rides on the closed row: the open row
// holds the issue, so the resume with the rule comes in the next tick (permissionResume).

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// PermissionInput is what the judge of the permission point reads: the tool and the (resolved)
// path of the prompt, the run's worktree, the issue body, and the newest complete trusted spec and
// plan chain of the issue ("" when it has none).
type PermissionInput struct {
	Repo                                        string
	Issue                                       int
	Tool, Path, Worktree, IssueBody, Spec, Plan string
}

// PermissionVerdict is the judge's verdict on the permission point: the run gets the allow rule,
// or the human answers the prompt.
type PermissionVerdict string

const (
	VerdictAllow           PermissionVerdict = "allow"
	VerdictPermissionHuman PermissionVerdict = "human"
)

const (
	// permissionJudgeUnavailable is the prose of a human Decision when the permission judge could
	// not judge. The fault itself goes only to the log.
	permissionJudgeUnavailable = "COULD NOT CHECK: permission judge unavailable; the prompt goes to the human."
	// permissionNoRule is the prose of a human Decision for a prompt no narrow allow rule carries.
	permissionNoRule = "No allow rule covers exactly this tool and path; the prompt goes to the human."
)

// permissionDecide applies a KindPermissionDecide. A prompt without a narrow allow rule (allowRule)
// goes to the human unjudged. Otherwise the judge decides: allow posts the agent's Decision, then
// stops the session and closes the run as returned with the decision key, the rule and the continue
// prompt on its row, from which the next tick resumes the session with the rule. Any other verdict
// is permissionHuman. A failed Decision stops and closes nothing.
func (ap applier) permissionDecide(ctx context.Context, a Action) error {
	rule := allowRule(a.PermissionTool, a.PermissionPath)
	if rule == "" {
		return ap.permissionHuman(ctx, a, permissionNoRule)
	}
	in, err := ap.permissionInput(ctx, a)
	if err != nil {
		return err
	}
	if verdict, reason := ap.judgePermission(ctx, in); verdict != VerdictAllow {
		return ap.permissionHuman(ctx, a, reason)
	}
	if err := ap.postPermissionDecision(ctx, a, decision.AnswerAllow, ""); err != nil {
		return err
	}
	c := a
	c.Kind, c.PermissionPrompt = KindClose, protocol.Heading("prompt_usage_resume", a.Language)
	c.PermissionDecision, c.AllowRule = a.TriggerKey, rule
	return ap.applyClose(ctx, c)
}

// permissionHuman posts the agent's human Decision with reason, then the human question rule 16
// asks without the point, stops the session and closes the run as question with the decision key
// on its row: the session spent its judgment on this tool and path (permissionSpent). The worktree
// is dropped: on a hands question it names a candidate for a missing path.
func (ap applier) permissionHuman(ctx context.Context, a Action, reason string) error {
	if err := ap.postPermissionDecision(ctx, a, decision.AnswerHuman, reason); err != nil {
		return err
	}
	h := a
	h.Kind, h.Worktree = KindHandsQuestion, ""
	if err := ap.postHandsQuestion(ctx, h); err != nil {
		return fmt.Errorf("post: %w", err)
	}
	if err := ap.release(ctx, h); err != nil {
		return err
	}
	h.Outcome, h.PermissionDecision = runs.Question, a.TriggerKey
	return ap.closeAs(ctx, h)
}

// postPermissionDecision posts the agent's Decision with answer on the prompt of a, reason as its
// prose, then writes the decision key on the still open row at once: a stop, question or close
// that fails afterwards leaves the key in the history, so the next tick asks the human through
// rule 16 (permissionSpent) instead of judging again. The object comes from a.TriggerKey, so the
// comment, the key on the row and the rule name the same session, tool and resolved path.
func (ap applier) postPermissionDecision(ctx context.Context, a Action, answer, reason string) error {
	_, object, _ := decision.ParseKey(a.TriggerKey)
	d := decision.Decision{Point: decision.PointPermission, Object: object, Answer: answer, Decider: decision.KindAgent}
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, decision.RenderComment(d, reason, "", a.Language)); err != nil {
		return fmt.Errorf("%s#%d: post decision: %w", a.Repo, a.Issue, err)
	}
	err := runs.SetPermissionDecision(ctx, ap.env.DB, a.RunID, a.TriggerKey)
	if errors.Is(err, runs.ErrNotOpen) {
		ap.logf("run %d: already closed", a.RunID)
		return nil
	}
	return err
}

// permissionInput gathers what the judge reads about the prompt of a: tool, path and worktree of
// the action, the issue body and the newest trusted chains.
func (ap applier) permissionInput(ctx context.Context, a Action) (PermissionInput, error) {
	ic, err := ap.issueContext(ctx, a)
	if err != nil {
		return PermissionInput{}, err
	}
	return PermissionInput{Repo: a.Repo, Issue: a.Issue, Tool: a.PermissionTool, Path: a.PermissionPath,
		Worktree: a.Worktree, IssueBody: ic.body, Spec: ic.spec, Plan: ic.plan}, nil
}

// judgePermission is the verdict of Env.JudgePermission on in. A missing judge, an error or another
// verdict is human, with the fault in the log line and permissionJudgeUnavailable as reason; a
// deliberate human has no reason.
func (ap applier) judgePermission(ctx context.Context, in PermissionInput) (PermissionVerdict, string) {
	var verdict PermissionVerdict
	err := errors.New("no judge")
	if ap.env.JudgePermission != nil {
		verdict, err = ap.env.JudgePermission(ctx, in)
	}
	if err == nil && verdict != VerdictAllow && verdict != VerdictPermissionHuman {
		err = fmt.Errorf("unknown verdict %q", verdict)
	}
	if err != nil {
		ap.logf("%s#%d: COULD NOT CHECK: permission judge: %s", in.Repo, in.Issue, logLine(err.Error()))
		return VerdictPermissionHuman, permissionJudgeUnavailable
	}
	return verdict, ""
}

// paddedSegment reports whether a segment of file starts or ends with white space: a matcher of
// gitignore style strips trailing spaces, so the rule would name another file. An inner space is
// kept.
func paddedSegment(file string) bool {
	return slices.ContainsFunc(strings.Split(file, "/"), func(seg string) bool { return seg != strings.TrimSpace(seg) })
}

// allowRuleTools maps a tool of a prompt to the tool of its allow rule: an Edit rule covers the
// Write tool too, and a Write rule does not work (both proven for #1082).
var allowRuleTools = map[string]string{"Edit": "Edit", "Write": "Edit", "Read": "Read"}

// allowRule is the permission rule for tool on exactly file: Edit(//abs/path) or Read(//abs/path),
// the double slash the CLI takes for an absolute path. Any other tool, and a file that is not
// absolute and clean (a trailing slash, a "..") or holds a character a rule reads as a pattern, an
// escape or a list separator, or has a segment padded with white space, gives "": no rule, the
// prompt goes to the human.
// The rule is a slash path on every OS: the session runs on Linux.
func allowRule(tool, file string) string {
	name, ok := allowRuleTools[tool]
	if !ok || !strings.HasPrefix(file, "/") || path.Clean(file) != file || strings.ContainsAny(file, "*?[]{},()\\\x00\n\r") ||
		paddedSegment(file) {
		return ""
	}
	return name + "(/" + file + ")"
}
