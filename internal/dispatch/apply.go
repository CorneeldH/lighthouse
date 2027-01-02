package dispatch

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/experiment"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// Env is what Apply needs from the outside, per repo where it differs.
type Env struct {
	DB *sql.DB
	// Forge is the forge of a repo: its comments, reactions, merges and board.
	Forge func(repo string) forge.Forge
	// Workplace is the workplace of a repo on a node ("" is self) for a profile.
	Workplace func(repo, node, profile string) workplace.Workplace
	MCPConfig func(profile string) string // the mcp_config of a profile; "" is none
	// PermissionMode is the permission_mode of a profile; "" is auto. nil is auto too.
	PermissionMode func(profile string) string
	// Model is the model and effort of a profile, for every kind of run on it; "" passes none. nil
	// passes none too.
	Model func(profile string) (model, effort string)
	// MemoryMaxGB is host.toml [dispatch] memory_max_gb, handed to the target in the carrier of a
	// run; 0 passes none.
	MemoryMaxGB int
	// OtelEndpoint is the OTLP/HTTP endpoint of the local collector a locally started run
	// exports to (#823); "" is off. The tick sets it only for the local workplace.
	OtelEndpoint string
	// UserClaudeSettings is the path of the user's Claude settings file, read for their own
	// OTEL_RESOURCE_ATTRIBUTES; "" is ~/.claude/settings.json.
	UserClaudeSettings string
	// ScheduledJob is the job of schedule in repo with the scheduled.Env it runs in (Dir
	// empty); a scheduled start needs it. Its Run runs git in the workplace.
	ScheduledJob func(repo, schedule string) (scheduled.Job, scheduled.Env, error)
	// Remote is where the branch of a scheduled run of repo goes: the forge by an explicit,
	// authenticated URL, never the workplace's origin. Finishing a scheduled run needs it.
	Remote     func(repo string) (scheduled.Remote, error)
	RoundLimit func(repo string) string // what a run does at an adversarial round limit
	// Labels are the [labels] names of a repo: a 🤖 Returned sets one of them (giveBack).
	Labels func(repo string) repoconfig.Labels
	// Experiments are the [[experiment]] declarations of every served repo; a start proposes an
	// assignment from them. nil is none.
	Experiments []experiment.Declared
	// Hash is the draw of a trajectory in [0,1); nil is experiment.Hash. A test fixes it.
	Hash      func(repo string, issue int) float64
	StateDir  string
	MarkerDir string // the resume markers; "" removes none
	// RemoveMarker removes the resume marker of session while its key is key, where the marker
	// came from (self or a node); nil is park.RemoveMarker in MarkerDir.
	RemoveMarker func(session, key string) error
	MaxWait      time.Duration
	Now          func() time.Time
	NewSession   func() string // runs.NewSessionID
	Log          io.Writer     // nil discards
	// Getenv is tick's environment, and TokenEnv the name of the forge token of a repo in it:
	// the pusher gets PATH, HOME, XDG_RUNTIME_DIR and that one token, nothing else.
	Getenv   func(string) string
	TokenEnv func(repo string) string
	// TokenEnvs are the token_env names of every repo the process knows, not only the run's own:
	// the agent of a scheduled run gets all of them unset. nil is none.
	TokenEnvs []string
	// StartPusher starts the workflow pusher detached and returns at once; it does not wait for it.
	StartPusher func(ctx context.Context, spec PusherSpec) error
	// LsRemote is the SHA of refs/heads/<branch> on origin as git sees it in worktree, "" when
	// origin has no such branch; env is the pusher's environment. nil runs git ls-remote.
	LsRemote func(ctx context.Context, worktree, branch string, env []string) (sha string, err error)
	// Fetch fetches sha from origin into worktree without touching a ref or FETCH_HEAD; env is the
	// pusher's environment. nil runs git fetch.
	Fetch func(ctx context.Context, worktree, sha string, env []string) error
	// Run runs git on this host: the measurement of an investigation run on self (Dirty and
	// Unpushed on the worktree path), where the workplace has no GitMeter that answers, and the git
	// stand of a Returned on self. nil is no measurement on self (the stand then uses
	// workplace.ExecRunner).
	Run workplace.Runner
	// RepoDir is the checkout of the controller of repo, where git ls-remote asks origin for the
	// sha of a branch at the start of an investigation run; nil or "" is no remote measurement.
	RepoDir func(repo string) string
	// IsAncestor says whether sha is an ancestor of tip in worktree; env is the pusher's
	// environment. nil runs git merge-base --is-ancestor.
	IsAncestor func(ctx context.Context, worktree, sha, tip string, env []string) (bool, error)
	// ClassifyAnswer reads a user's answer to a pusher question in plain language; nil is no classifier.
	ClassifyAnswer func(ctx context.Context, in AnswerInput) (AnswerVerdict, error)
	// JudgeQuestion judges whether the recommended options of a 🤖 Question may answer it
	// (KindQuestionDecide); nil, an error or another verdict is human.
	JudgeQuestion func(ctx context.Context, in QuestionInput) (QuestionVerdict, error)
	// JudgeResume judges whether the work on an issue may continue without a human after its own
	// 🤖 Investigated with needs_session (KindResumeDecide); nil, an error or another verdict is human.
	JudgeResume func(ctx context.Context, in ResumeInput) (ResumeVerdict, error)
	// JudgePermission judges whether a run may get the allow rule for the one tool and path of a
	// permission prompt (KindPermissionDecide); nil, an error or another verdict is human.
	JudgePermission func(ctx context.Context, in PermissionInput) (PermissionVerdict, error)
	// JudgeAdopt judges whether a candidate of a scheduled job's decision issue becomes an issue
	// (KindAdoptDecide); nil, an error or an unknown answer is human.
	JudgeAdopt func(ctx context.Context, in AdoptInput) (AdoptVerdict, error)
	// JudgeDesign judges whether a brainstorm run may work out an issue's design without a human;
	// nil, an error or an unknown answer is human.
	JudgeDesign func(ctx context.Context, in DesignInput) (DesignVerdict, error)
	// JudgeCIRerun judges a red CI job of a run's own PR (ci-rerun under decider agent); nil, an
	// error or an unknown answer is human.
	JudgeCIRerun JudgeCIRerun
	// WorkPaths are paths.specs and paths.plans of a repo: a start whose handoff names a file
	// under them puts it back from its chain in the issue (EnsureWorkFile). nil is no such check.
	WorkPaths func(repo string) WorkPaths
	// Trust is who may supply that chain in a repo ([dispatch] answer_permissions); nil trusts
	// nobody, so such a start fails.
	Trust func(repo string) *Trust
}

// CIRerunInput is what the ci-rerun judge reads: the red job, the end of its log ("" when it could
// not be read) and the earlier reruns and fixes of the same PR, each a line "<job> <outcome>". All
// of it is data, and the log may hold secrets: never log or store it.
type CIRerunInput struct {
	Job, Log      string
	Reruns, Fixes []string
}

// JudgeCIRerun judges one red job: answer is decision.AnswerFlaky, AnswerRed or AnswerHuman (a
// deliberate hand to a person), reason the model's free text.
type JudgeCIRerun func(ctx context.Context, in CIRerunInput) (answer, reason string, err error)

// modelOf is the model and effort of a profile; an Env without Model gives neither.
func (e Env) modelOf(profile string) (model, effort string) {
	if e.Model == nil {
		return "", ""
	}
	return e.Model(profile)
}

// AnswerInput is what the classifier reads: the pusher's step, the SHA and branch the question
// is about, and the user's answer.
type AnswerInput struct{ Step, SHA, Branch, Answer string }

// AnswerVerdict is what an answer means: "permit", "pushed", "no" or "other".
type AnswerVerdict string

const (
	VerdictPermit AnswerVerdict = "permit" // the user allows the push of the SHA
	VerdictPushed AnswerVerdict = "pushed" // the user says they pushed it themselves
	VerdictNo     AnswerVerdict = "no"     // the user clearly says not to push, with a reason what to change
	VerdictOther  AnswerVerdict = "other"  // anything else, in doubt too
)

// PusherSpec is what StartPusher starts: the push row RunID of issue Issue in Repo, for the
// run's Worktree. Permit is the SHA a user's answer allowed, "" for a handoff. Env is the whole
// environment of the pusher process.
type PusherSpec struct {
	Repo     string
	Issue    int
	Worktree string
	RunID    int64
	Permit   string
	Env      []string
	// Merge starts the merge pusher of PR on HeadSHA instead of a push; it has no Worktree.
	Merge   bool
	PR      int
	HeadSHA string
	// Decider is the effective decider of the decision point ("" when [decisions] does not name it:
	// the pusher's behaviour of before); Approved is a human yes already given to the merge.
	Decider  string
	Approved bool
}

// postpone records a deferral of a, for the log line and for the Queue.
func (r *Result) postpone(a Action, reason string) {
	r.Deferred = append(r.Deferred, deferral(a, reason))
	r.DeferredActions = append(r.DeferredActions, Action{Kind: KindDefer, Repo: a.Repo, Issue: a.Issue,
		Schedule: a.Schedule, Slot: a.Slot, Reason: reason})
}

// Result is what one Apply did.
type Result struct {
	Deferred []string // "<repo>#<n>: <reason>"
	// DeferredActions is every Deferred entry as a KindDefer action (Repo, Issue, Schedule,
	// Reason), so the tick can show a deferral that only apply found, such as a busy workplace.
	DeferredActions []Action
	Failed          map[string]error // per repo: the joined errors of its actions; absent = no error
	Started         int              // launches that were accepted or are uncertain
	// NotAccepted is "<repo>#<n>" per launch the workplace refused; its run is closed as
	// start_failed, its Started stays, and a Returned with the reason follows (a usage resume:
	// only after its second attempt).
	NotAccepted []string
	// Retry is per repo whether an action failed without an action error (a status_cleanup): the
	// tick keeps no fingerprint for it, so the next tick plans again.
	Retry map[string]bool
}

// retry marks repo for Result.Retry.
func (r *Result) retry(repo string) {
	if r.Retry == nil {
		r.Retry = map[string]bool{}
	}
	r.Retry[repo] = true
}

// runnerForge is the runner field of a 🤖 Started that apply posts.
const runnerForge = "forge"

// Apply runs every action in order. One failing action never stops the rest: the errors are
// joined, and kept per repo in Result.Failed.
func Apply(ctx context.Context, env Env, actions []Action) (Result, error) {
	ap := applier{env: env, log: env.Log}
	if ap.log == nil {
		ap.log = io.Discard
	}
	res := Result{Failed: map[string]error{}}
	var errs []error
	for _, a := range actions {
		err := ap.apply(ctx, a, &res)
		if err == nil {
			continue
		}
		err = fmt.Errorf("%s %s: %w", subject(a), a.Kind, err)
		res.Failed[a.Repo] = errors.Join(res.Failed[a.Repo], err)
		errs = append(errs, err)
	}
	return res, errors.Join(errs...)
}

type applier struct {
	env Env
	log io.Writer
}

func (ap applier) logf(format string, args ...any) {
	_, _ = fmt.Fprintf(ap.log, format+"\n", args...)
}

// logLine flattens s for a log line or a comment field.
func logLine(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), "\n", "; ")
}

func (ap applier) apply(ctx context.Context, a Action, res *Result) error {
	switch a.Kind {
	case KindStart, KindResume:
		return ap.start(ctx, a, res)
	case KindScheduledStart:
		return ap.startScheduled(ctx, a, res)
	case KindScheduledFinish:
		return ap.finishScheduled(ctx, a)
	case KindScheduledMerge:
		return ap.mergeScheduled(ctx, a, res)
	case KindScheduledClose:
		return ap.closeScheduled(ctx, a)
	case KindReturn:
		return ap.applyReturn(ctx, a, res)
	case KindHandsQuestion:
		return ap.applyHandsQuestion(ctx, a)
	case KindFinishReturn:
		return ap.giveBack(ctx, a, ReturnLabelKey(a.Reason, a.Blocked))
	case KindFinishInvestigated:
		return ap.applyFinishInvestigated(ctx, a)
	}
	return ap.applyOther(ctx, a, res)
}

// applyOther is the second half of apply's dispatch on a.Kind.
func (ap applier) applyOther(ctx context.Context, a Action, res *Result) error {
	switch a.Kind {
	case KindDone:
		return ap.applyDone(ctx, a)
	case KindRepost:
		// A stranded handoff or question: post the body again and leave the run open. A failed
		// post is a deferral, so the next tick gathers and reposts; it is no action error.
		if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, a.Body); err != nil {
			res.postpone(a, fmt.Sprintf("repost run %d: %s", a.RunID, logLine(err.Error())))
		}
		return nil
	case KindPush:
		return ap.push(ctx, a, res)
	case KindPushRecover:
		return ap.pushRecover(ctx, a, res)
	case KindMerge:
		return ap.merge(ctx, a, res)
	case KindClose:
		return ap.applyClose(ctx, a)
	case KindNoteDone:
		ap.noteDone(ctx, a)
		return nil
	case KindStatusCleanup:
		ap.cleanStatus(ctx, a, res)
		return nil
	case KindRocket:
		return ap.env.Forge(a.Repo).Acknowledge(ctx, a.Issue, a.CommentID)
	case KindDefer:
		res.postpone(a, a.Reason)
		return nil
	case KindPark:
		return ap.applyPark(ctx, a)
	case KindHold:
		return ap.hold(ctx, a)
	case KindUnpark:
		return ap.unpark(ctx, a)
	case KindToDo:
		return ap.setStatus(ctx, a, issuestate.ToDo)
	case KindDropMarker:
		ap.removeMarker(a)
		return nil
	}
	return ap.applyDecision(ctx, a, res)
}

// closeCheckOpen is the reason of a close run that ended without Handoff or Question: its
// criteria stayed open, as far as the gather could see.
const closeCheckOpen = "reason_closecheck_open"

// closedSinceGather reads the issue of a close-check return again, because the gather read it
// before the session ended: a close run that closed its own issue in between ended as done, not
// with open criteria (#1192). An issue the apply cannot read is not given back in this tick:
// the action is deferred and the run stays open for the next tick.
func (ap applier) closedSinceGather(ctx context.Context, a Action, res *Result) (closed, wait bool) {
	if a.Reason != closeCheckOpen {
		return false, false
	}
	is, err := ap.env.Forge(a.Repo).Issue(ctx, a.Issue)
	if err != nil {
		res.postpone(a, fmt.Sprintf("issue #%d not readable before the return of run %d: %s", a.Issue, a.RunID, logLine(err.Error())))
		return false, true
	}
	return strings.EqualFold(is.State, "closed"), false
}

func (ap applier) applyReturn(ctx context.Context, a Action, res *Result) error {
	if closed, wait := ap.closedSinceGather(ctx, a, res); wait {
		return nil
	} else if closed {
		// The issue is closed: no Returned on it, the run ends as done.
		if err := ap.release(ctx, a); err != nil {
			return err
		}
		return ap.closeRun(ctx, a.RunID, runs.Done, "")
	}
	// The Returned first, then the label and To do, then the run: a failed give-back leaves
	// the run open, settle closes it on its own Returned, and finishReturn finishes the rest.
	// A Returned that awaits its investigation (decide judged it) sets neither label nor
	// status: the issue stays in Controller until the investigation decides. A human Decision the
	// return stands for (a no that starts no fix-pr run) comes before it.
	if err := ap.postDecision(ctx, a, a.Decision); err != nil {
		return err
	}
	ap.shadowOf(ctx, a, a.Decision, 0)
	a, err := ap.postReturned(ctx, a)
	if err != nil {
		return fmt.Errorf("post: %w", err)
	}
	if !a.AwaitInvestigation {
		if err := ap.giveBack(ctx, a, ReturnLabelKey(a.Reason, a.Blocked)); err != nil {
			return err
		}
	}
	if a.RunID == 0 {
		return nil
	}
	if err := ap.release(ctx, a); err != nil {
		return err
	}
	return ap.closeRun(ctx, a.RunID, runs.Returned, reasonText(a))
}

// postReturned posts the 🤖 Returned of a, with its transcript URL exempt from the pattern check
// of the forge guard, and returns the action as posted. When the guard refuses it, it posts once
// more with only the fixed fields (reason, session, transcript) and without the detail, whose last
// text and last tool may hold a home path or a name. When that is refused too, it posts a third and
// last time with only the fixed reason reason_sensitive_refs and the session: no argument (a merge
// error, a post error) and no transcript link, which may each hold a name (the names are checked
// also on an exempt line). The run then closes on that reason instead of being planned again on
// every tick (#1170). A refusal of that last body, fixed words and a session id, is the error, and
// the run stays open: the check cannot run (the list is not readable), and the next tick that has
// the list again posts it.
func (ap applier) postReturned(ctx context.Context, a Action) (Action, error) {
	if a.TranscriptURL != "" {
		ctx = forge.WithGuardExempt(ctx, a.TranscriptURL)
	}
	detail := RenderDetail(a.Detail, ap.gitStand(ctx, a), a.RunReturn, a.Language)
	body := protocol.RenderReturned(reasonText(a), a.SessionID, a.TranscriptURL, detail, a.Language, a.TranscriptNone)
	poster := ap.env.Forge(a.Repo)
	_, err := poster.CreateComment(ctx, a.Issue, body)
	refused := refusal(err)
	if refused == nil {
		return a, err
	}
	if bare := renderBareReturned(a); bare != body {
		ap.logf("%s#%d: Returned refused by the sensitive-reference check (%s); one more attempt without its detail",
			a.Repo, a.Issue, oneLineDetail(refused))
		body = bare
		_, err = poster.CreateComment(ctx, a.Issue, bare)
		if refused = refusal(err); refused == nil {
			return a, err
		}
	}
	fixed := a
	fixed.Reason, fixed.ReasonArg, fixed.TranscriptURL, fixed.TranscriptNone = reasonSensitiveRefs, "", "", false
	last := renderBareReturned(fixed)
	if last == body {
		return a, err
	}
	ap.logf("%s#%d: Returned refused again (%s); last attempt with the fixed reason only", a.Repo, a.Issue, oneLineDetail(refused))
	_, err = poster.CreateComment(ctx, a.Issue, last)
	return fixed, err
}

// renderBareReturned is the 🤖 Returned of a with only its fixed fields: no detail.
func renderBareReturned(a Action) string {
	return protocol.RenderReturned(reasonText(a), a.SessionID, a.TranscriptURL, "", a.Language, a.TranscriptNone)
}

// refusal is the RefusedError in err, nil when err is none.
func refusal(err error) *forge.RefusedError {
	var refused *forge.RefusedError
	if errors.As(err, &refused) {
		return refused
	}
	return nil
}

// oneLineDetail is the field:line: kind lines of a refusal on one line.
func oneLineDetail(e *forge.RefusedError) string { return strings.ReplaceAll(e.Detail, "\n", "; ") }

func (ap applier) applyHandsQuestion(ctx context.Context, a Action) error {
	// The Question first, then the stop of the session, then the run: as for a Returned, a failed
	// stop leaves the run open. Settle closes it on the Question of its own session; a Question with
	// only a restart key and a RunID (mergeByPusher) has no session, so a failed stop there leaves
	// the run open until the push row or the answer settles it.
	if err := ap.postHandsQuestion(ctx, a); err != nil {
		return fmt.Errorf("post: %w", err)
	}
	if a.RunID == 0 {
		return nil
	}
	if err := ap.release(ctx, a); err != nil {
		return err
	}
	return ap.closeRun(ctx, a.RunID, runs.Question, reasonText(a))
}

func (ap applier) applyFinishInvestigated(ctx context.Context, a Action) error {
	// The label and To do first, then the run: a failed give-back leaves the run open and settle
	// reads its 🤖 Investigated again; once the run is closed, finishInvestigated finishes it.
	label := cmp.Or(a.Label, "needs_action")
	if err := ap.giveBack(ctx, a, label); err != nil {
		return err
	}
	if a.RunID == 0 {
		return nil
	}
	if err := ap.release(ctx, a); err != nil {
		return err
	}
	return ap.closeRun(ctx, a.RunID, runs.Returned, protocol.Heading("kind_investigated", a.Language)+": "+label)
}

func (ap applier) applyDone(ctx context.Context, a Action) error {
	note := protocol.Heading("note_done", a.Language)
	body := protocol.RenderDone(a.SessionID, a.PRURL, note, a.Language)
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, body); err != nil {
		return fmt.Errorf("post: %w", err)
	}
	if err := ap.release(ctx, a); err != nil {
		return err
	}
	return ap.closeRun(ctx, a.RunID, runs.Done, "")
}

func (ap applier) applyClose(ctx context.Context, a Action) error {
	if err := ap.release(ctx, a); err != nil {
		return err
	}
	if err := ap.closeAs(ctx, a); err != nil {
		return err
	}
	ap.recordQuestion(ctx, a)
	return nil
}

// closeAs closes run a.RunID with a.Outcome; the close of a permission stop or decision keeps its
// resume prompt, decision key and allow rule on the row for the next tick's permissionResume and
// permissionSpent. A run another process already closed is no error.
func (ap applier) closeAs(ctx context.Context, a Action) error {
	p := runs.PermissionClose{Prompt: a.PermissionPrompt, Decision: a.PermissionDecision, AllowRule: a.AllowRule}
	if p == (runs.PermissionClose{}) {
		return ap.closeRun(ctx, a.RunID, a.Outcome, closeReason(a))
	}
	err := runs.ReleasePermissionAs(ctx, ap.env.DB, a.RunID, a.Outcome, closeReason(a), p, ap.env.Now())
	if errors.Is(err, runs.ErrNotOpen) {
		ap.logf("run %d: already closed", a.RunID)
		return nil
	}
	return err
}

func (ap applier) applyPark(ctx context.Context, a Action) error {
	// The comment first: a failed label or board change leaves a Parked that the next tick
	// sees, and holds without posting a second one.
	body := protocol.RenderParked(a.Blockers, a.Language)
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, body); err != nil {
		return fmt.Errorf("post: %w", err)
	}
	return ap.hold(ctx, a)
}

// merge squash-merges PR a.PR on head a.HeadSHA, posts the 🤖 Done and ends the run as done; in
// label mode, for a PR that closes the issue (CleanStatus), it removes the status label of the
// issue before the run closes (cleanStatus).
// A head that moved since the measurement is deferred, so the next tick gathers and measures
// again. A merge GitHub refuses is noted on the open run, so decide plans a fix-pr for that
// head instead of merging again; the run stays open. Any other failure is an action error.
func (ap applier) merge(ctx context.Context, a Action, res *Result) error {
	err := ap.env.Forge(a.Repo).MergePR(ctx, a.PR, a.HeadSHA)
	var refused *forge.MergeRefused
	switch {
	case errors.Is(err, forge.ErrHeadMoved):
		res.postpone(a, fmt.Sprintf("merge of PR #%d skipped: head moved", a.PR))
		return nil
	case errors.As(err, &refused):
		if err := runs.NoteMergeFailed(ctx, ap.env.DB, a.RunID, a.HeadSHA, refused.Message); err != nil {
			return err
		}
		ap.logf("%s#%d: merge of PR #%d refused: %s", a.Repo, a.Issue, a.PR, logLine(refused.Message))
		return nil
	case err != nil:
		return fmt.Errorf("merge: %w", err)
	}
	note := protocol.Heading("note_merged", a.Language)
	body := protocol.RenderDone(a.SessionID, a.PRURL, note, a.Language)
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, body); err != nil {
		return fmt.Errorf("post: %w", err)
	}
	if err := ap.release(ctx, a); err != nil {
		return err
	}
	if a.CleanStatus {
		// Nothing removes the status label when the merge closes the issue (spec decision 3).
		ap.cleanStatus(ctx, a, res)
	}
	return ap.closeRun(ctx, a.RunID, runs.Done, "")
}

// setStatus moves the board item of a to status.
func (ap applier) setStatus(ctx context.Context, a Action, status string) error {
	item := forge.BoardItem{ItemID: a.ItemID, Repo: a.Repo, Issue: a.Issue}
	if err := ap.env.Forge(a.Repo).SetStatus(ctx, item, status); err != nil {
		return fmt.Errorf("board: %w", err)
	}
	return nil
}

// hold parks issue a.Issue after its 🤖 Parked: the blocked_issue label, nothing else. The board
// status stays as it is (Controller), so the item keeps its place; the run and its workplace
// stay too, and the tick unparks the issue once no blocker is active.
func (ap applier) hold(ctx context.Context, a Action) error {
	if _, err := issuestate.Apply(ctx, ap.env.Forge(a.Repo), a.Issue, "blocked_issue", ap.env.Labels(a.Repo)); err != nil {
		return fmt.Errorf("label: %w", err)
	}
	return nil
}

// unpark takes the blocked_issue label off issue a.Issue when it is there (the unblock lane may
// have taken it off already), puts back the needs_action a block saved (issuestate.Restore),
// then moves the item to Controller, where the next tick resumes its last Handoff; a Kept item
// stands on Controller already and keeps its status. When the restore put needs_action back the
// item goes to To do instead: the human acts first. The label
// goes first: a failed board change leaves a To do item without the label, which the tick
// unparks again. A failed restore is a log line, never a failed unpark.
func (ap applier) unpark(ctx context.Context, a Action) error {
	f := ap.env.Forge(a.Repo)
	l := ap.env.Labels(a.Repo)
	if err := removeLabel(ctx, f, a.Issue, l.BlockedIssue); err != nil {
		return fmt.Errorf("label: %w", err)
	}
	restored, err := issuestate.Restore(ctx, f, a.Issue, l)
	if err != nil {
		ap.logf("unpark: #%d: needs_action not restored: %s", a.Issue, logLine(err.Error()))
	}
	if restored {
		return ap.setStatus(ctx, a, issuestate.ToDo)
	}
	if a.Kept {
		return nil
	}
	return ap.setStatus(ctx, a, statusController)
}

// removeLabel takes label name off issue nr when it is there; an empty name does nothing.
func removeLabel(ctx context.Context, f forge.Forge, nr int, name string) error {
	if name == "" {
		return nil
	}
	is, err := f.Issue(ctx, nr)
	if err != nil || !slices.Contains(is.Labels, name) {
		return err
	}
	_, err = f.EditIssue(ctx, nr, forge.IssueEdit{RemoveLabels: []string{name}})
	return err
}

// giveBack gives issue a.Issue back to a human after its 🤖 Returned: the blocking label of key
// and the board status To do, with the Priority as it is (issuestate.Return). A closed issue
// gets neither: the forge already moved it to Done.
func (ap applier) giveBack(ctx context.Context, a Action, key string) error {
	f := ap.env.Forge(a.Repo)
	is, err := f.Issue(ctx, a.Issue)
	if err != nil {
		return fmt.Errorf("give back: %w", err)
	}
	if is.State == "closed" {
		return nil
	}
	if _, err := issuestate.Return(ctx, f, a.Issue, key, ap.env.Labels(a.Repo), true); err != nil {
		return fmt.Errorf("give back: %w", err)
	}
	return nil
}

// restartKey is what a hands question may carry as restart: a trigger key (`handoff:63`,
// `merge:12:abc123`), never a command. What begins again is built from the run or comment the key
// names, and a command goes through Judge again.
var restartKey = regexp.MustCompile(`^[a-z]+(?::[0-9A-Za-z_-]+)+$`)

// postHandsQuestion posts the 🤖 Question with need: do for a: the reason and its argument, one
// question (handsText) with the options "done" (recommended) and "give back", the session of a in
// the footer or else its Restart key in the header. It touches no label and no board status.
func (ap applier) postHandsQuestion(ctx context.Context, a Action) error {
	if a.Restart != "" && !restartKey.MatchString(a.Restart) {
		return fmt.Errorf("hands question: restart %q is not a trigger key", a.Restart)
	}
	f := ap.env.Forge(a.Repo)
	is, err := f.Issue(ctx, a.Issue)
	if err != nil {
		return fmt.Errorf("hands question: %w", err)
	}
	h := func(key string) string { return protocol.Heading(key, a.Language) }
	meta := protocol.QuestionMeta{
		Issue: a.Issue, Title: is.Title, IssueURL: is.URL, Session: a.SessionID,
		Need: protocol.NeedDo, Reason: a.Reason, Restart: a.Restart,
	}
	fields := protocol.QuestionFields{
		Where: fmt.Sprintf("%s#%d", a.Repo, a.Issue),
		What:  reasonText(a),
		Questions: []protocol.Question{{
			Question: handsText(a),
			Options:  []protocol.Option{{Text: h("choice_done"), Recommended: true}, {Text: h("choice_give_back")}},
		}},
	}
	_, err = f.CreateComment(ctx, a.Issue, protocol.RenderQuestion(meta, fields, a.Language))
	return err
}

// handsText is the question of a hands question: the heading a.Hands, by default
// hands_<reason without reason_>, followed by the run's worktree as candidate when a names one.
func handsText(a Action) string {
	key := a.Hands
	if key == "" {
		key = "hands_" + strings.TrimPrefix(a.Reason, "reason_")
	}
	text := protocol.Heading(key, a.Language)
	if a.Worktree != "" {
		text += " " + protocol.Heading("hands_permission_candidate", a.Language) + ": `" + a.Worktree + "`."
	}
	return text
}

// reasonText is the heading of a.Reason in a.Language, followed by ": <argument>" when the
// reason has one.
func reasonText(a Action) string {
	text := protocol.Heading(a.Reason, a.Language)
	if a.ReasonArg != "" {
		text += ": " + a.ReasonArg
	}
	return text
}

func deferral(a Action, reason string) string {
	return fmt.Sprintf("%s: %s", subject(a), reason)
}

// subject names what an action is about in a log line or error: "<repo>#<issue>", or for a
// scheduled run, which has no issue, "<repo> scheduled:<schedule>:<slot>"; for an automatic PR,
// which has neither, "<repo> PR #<n>".
func subject(a Action) string {
	switch {
	case a.Schedule != "":
		return a.Repo + " " + scheduled.TriggerKey(a.Schedule, a.Slot)
	case a.Issue == 0 && a.PR != 0:
		return fmt.Sprintf("%s PR #%d", a.Repo, a.PR)
	}
	return fmt.Sprintf("%s#%d", a.Repo, a.Issue)
}

// closeReason is the reason a KindClose records: the heading text when the action names a
// reason, else the literal cause (a start_failed).
func closeReason(a Action) string {
	if a.Reason != "" {
		return reasonText(a)
	}
	return a.ReasonArg
}

// release stops the session of run a.RunID (a.Stop), ends only its claude (a.End) or forgets its
// workspace (a.Discard), in the workplace of the run's node and profile. Stop and End take the claude session id, which the workplace finds the
// process by, never the forge key; a run the workplace never adopted (no forge key) has nothing
// to stop, a run without a session id nothing to stop or end. A row without a workspace has
// nothing to forget. None of these is an error. A run no longer open has no row to read, and
// nothing is stopped.
func (ap applier) release(ctx context.Context, a Action) error {
	if !a.Stop && !a.End && !a.Discard {
		return nil
	}
	open, err := runs.Open(ctx, ap.env.DB, a.Repo)
	if err != nil {
		return err
	}
	for _, r := range open {
		if r.ID != a.RunID {
			continue
		}
		w := ap.env.Workplace(a.Repo, r.Node, r.Profile)
		switch {
		case a.Stop && r.WorkplaceSession != "" && r.SessionID != "":
			if err := w.Stop(ctx, r.WorkspaceID, []string{r.SessionID}); err != nil {
				return fmt.Errorf("stop run %d: %w", r.ID, err)
			}
		case a.End && r.SessionID != "":
			if err := w.Kill(ctx, r.WorkspaceID, []string{r.SessionID}); err != nil {
				return fmt.Errorf("end claude of run %d: %w", r.ID, err)
			}
		case a.Discard && r.WorkspaceID != "":
			if err := w.Discard(ctx, r.WorkspaceID); err != nil {
				return fmt.Errorf("discard run %d: %w", r.ID, err)
			}
		}
		return nil
	}
	return nil
}

// gitStand is the git stand of the open run of a, for the detail of a Returned. nil when the
// return is no run outcome, the workspace is gone, the run has no workspace, or git could not be
// asked (one log line; a failed read never stops the post). A run on a node asks the GitMeter of
// its workplace; a run on self reads the workspace path with Env.Run.
func (ap applier) gitStand(ctx context.Context, a Action) *workplace.GitStand {
	if !a.RunReturn || a.Detail.Gone || a.RunID == 0 {
		return nil
	}
	fail := func(err error) *workplace.GitStand {
		ap.logf("%s#%d: git stand of run %d: %s", a.Repo, a.Issue, a.RunID, logLine(err.Error()))
		return nil
	}
	open, err := runs.Open(ctx, ap.env.DB, a.Repo)
	if err != nil {
		return fail(err)
	}
	i := slices.IndexFunc(open, func(r runs.OpenRun) bool { return r.ID == a.RunID })
	if i < 0 || open[i].WorkspaceID == "" {
		return nil
	}
	r := open[i]
	w := ap.env.Workplace(a.Repo, r.Node, r.Profile)
	var st workplace.GitStand
	if r.Node != "" {
		g, ok := w.(workplace.GitMeter)
		if !ok {
			return nil
		}
		st, err = g.Stand(ctx, r.WorkspaceID)
	} else {
		var ws workplace.Workspace
		if ws, err = w.Lookup(ctx, r.WorkspaceID); err == nil {
			run := ap.env.Run
			if run == nil {
				run = workplace.ExecRunner()
			}
			st, err = workplace.ReadGitStand(ctx, run, ws.Path)
		}
	}
	if err != nil {
		return fail(err)
	}
	return &st
}

// propose is the assignment proposed for the trajectory of a start: the merged experiment of all
// served repos (standard for a repo that does not declare it), the variants it has used so far, and the draw of the trajectory. A note (a
// conflict between declarations) is logged. Take decides: a trajectory keeps its assignment
// once it has a run.
func (ap applier) propose(ctx context.Context, a Action, now time.Time) (assignment, experimentID string, err error) {
	env := ap.env
	exp, repos, note := experiment.Merge(env.Experiments)
	if !repos[a.Repo] {
		exp = nil // a repo that does not declare the experiment does not take part
	}
	count := 0
	if exp != nil {
		if count, err = experiment.VariantCount(ctx, env.DB, exp.ID, exp.Component, exp.Start); err != nil {
			return "", "", err
		}
	}
	hash := env.Hash
	if hash == nil {
		hash = experiment.Hash
	}
	d := experiment.DecideWith(hash, exp, note, a.Repo, a.Issue, count, now)
	if d.Note != "" {
		ap.logf("%s#%d: %s", a.Repo, a.Issue, d.Note)
	}
	return d.Assignment, d.ExperimentID, nil
}

// closeRun closes the run; a run another process already closed is no error.
func (ap applier) closeRun(ctx context.Context, runID int64, o runs.Outcome, reason string) error {
	err := runs.Release(ctx, ap.env.DB, runID, o, reason, ap.env.Now())
	if errors.Is(err, runs.ErrNotOpen) {
		ap.logf("run %d: already closed", runID)
		return nil
	}
	return err
}

// start runs a start or resume in the decided order: prepare and the busy check, the claim,
// the instructions, the 🤖 Started or Resumed, the 🚀, and last the launch. A failure between
// the claim and the launch closes the run as start_failed, so no open run is left without a
// workplace. A first fix-pr start that stops before the claim hands the issue back
// (returnFixPR).
func (ap applier) start(ctx context.Context, a Action, res *Result) error {
	now := ap.env.Now()
	// A start for a human Decision (a no to a merge Question) posts it first: before the
	// Returned returnFixPR posts when prepare or the busy check turns a first fix-pr start away,
	// and before the claim. A post that fails claims nothing, so the next tick plans it again.
	if err := ap.postDecision(ctx, a, a.Decision); err != nil {
		return err
	}
	p, done, err := ap.prepareStart(ctx, a, res, now)
	if done {
		return err
	}
	return ap.claimAndLaunch(ctx, a, res, p, now)
}

// claimAndLaunch is the rest of start after prepareStart: the claim, what follows it and the
// launch. The judge of a Question (questionDecide) prepares first and posts its Decision just
// before this, so a busy workplace posts no Decision.
func (ap applier) claimAndLaunch(ctx context.Context, a Action, res *Result, p startPrep, now time.Time) error {
	c, done, err := ap.claimStart(ctx, &a, p, now)
	if done {
		return err
	}
	ap.shadowOf(ctx, a, a.Decision, c.run.ID)
	if done, err := ap.afterClaim(ctx, a, p, c); done {
		return err
	}
	return ap.launchStart(ctx, a, res, p, c, now)
}

// startPrep is what start settles before the claim: the workplace and workspace, the own work
// found in it, a Prepare failure kept for an investigation, and the claudes to end.
type startPrep struct {
	w           workplace.Workplace
	ws          workplace.Workspace
	own         *workplace.OwnWorkError
	prepareErr  error
	earlier     []string
	investigate bool
}

// startClaim is what start settles at the claim: the run and its session, and a failed
// relocation of the handoff path that the claim then closes as start_failed.
type startClaim struct {
	run      runs.Run
	session  string
	relocErr error
}

// prepareStart prepares the workspace and runs the busy check. done means start ends with err.
func (ap applier) prepareStart(ctx context.Context, a Action, res *Result, now time.Time) (p startPrep, done bool, err error) {
	p.w = ap.env.Workplace(a.Repo, a.Node, a.Profile)
	p.ws, err = p.w.Prepare(ctx, a.Branch)
	// A workspace with own work goes through the busy check and the claim like any other, so
	// the hand-back spends the trigger key and no later tick starts it again.
	p.investigate = a.Trigger == triggerInvestigate
	if errors.As(err, &p.own) {
		p.ws, err = p.own.Workspace, nil
		// A resume continues the session that made this work in this workspace: it is never
		// handed back for it, whatever origin did meanwhile (#356). An investigation looks at
		// that work, so it takes the workspace as it is (#546).
		if keepsOwnWork(a, p.investigate) {
			p.own = nil
		}
	}
	// A Prepare that fails for an investigation still claims the run (in claimStart) and closes it as
	// start_failed (afterClaim): its key is then spent and the retry rule sees the failure, where a return
	// before the claim would plan the same start again every tick.
	if err != nil && p.investigate {
		p.prepareErr, err = fmt.Errorf("prepare: %w", err), nil
	}
	if err != nil {
		return p, true, ap.returnFixPR(ctx, a, fmt.Errorf("prepare: %w", err))
	}
	if p.prepareErr != nil {
		return p, false, nil
	}
	var busy string
	busy, p.earlier, err = ap.busy(ctx, p.w, p.ws, a, now)
	if err != nil {
		return p, true, ap.returnFixPR(ctx, a, err)
	}
	if busy != "" {
		err := ap.returnFixPR(ctx, a, nil)
		res.postpone(a, busy)
		return p, true, err
	}
	return p, false, nil
}

// keepsOwnWork reports whether a start takes the own work in its workspace as it is: a resume
// continues the session that made it, an investigation looks at it, and the start of a resume
// decision (trigger resume) continues the work of the run that gave the issue back.
func keepsOwnWork(a Action, investigate bool) bool {
	return a.Kind == KindResume || investigate || a.Trigger == triggerResume
}

// claimStart picks the session, relocates the handoff path and claims the run. done means start
// ends with err. It may change a.Command and a.Prompt.
func (ap applier) claimStart(ctx context.Context, a *Action, p startPrep, now time.Time) (c startClaim, done bool, err error) {
	c.session = a.SessionID
	if a.Kind == KindStart {
		c.session = ap.env.NewSession()
	}
	if a.Kind == KindStart && p.prepareErr == nil {
		var command string
		if command, c.relocErr = ap.relocate(ctx, p.w, p.ws, *a); c.relocErr == nil && command != a.Command {
			a.Prompt = strings.Replace(a.Prompt, a.Command, command, 1)
			a.Command = command
		}
	}
	claim := runs.Claim{
		Repo: a.Repo, Issue: a.Issue, SessionID: c.session, Mode: a.Mode, Trigger: rowTrigger(a.Trigger),
		TriggerKey: a.TriggerKey, Command: a.Command, Prompt: a.Prompt, Profile: a.Profile,
		Node: a.Node, Branch: a.Branch, Cause: a.Cause, Now: now, Decision: rowJSON(a.Decision),
	}
	// Only the start of an issue proposes an assignment; Take keeps the assignment of a trajectory that has a run.
	// An investigation is no phase of the trajectory an experiment compares: it takes no arm.
	if a.Kind == KindStart && !p.investigate {
		if claim.Assignment, claim.ExperimentID, err = ap.propose(ctx, *a, now); err != nil {
			return c, true, err
		}
	}
	c.run, err = runs.Take(ctx, ap.env.DB, claim)
	if errors.Is(err, runs.ErrClaimed) || errors.Is(err, runs.ErrTriggerSpent) {
		ap.logf("%s#%d: %s not claimed: %v", a.Repo, a.Issue, a.TriggerKey, err)
		if errors.Is(err, runs.ErrClaimed) {
			return c, true, ap.returnFixPR(ctx, *a, nil)
		}
		return c, true, nil
	}
	return c, err != nil, err
}

// rowTrigger is the trigger the runs row of a start or resume takes. runs knows no trigger repair or
// permission (0020_runs_investigate.sql): such a row takes answer, and its key repair:<id> or
// permission:<id> tells it.
func rowTrigger(trigger string) string {
	if trigger == triggerRepair || trigger == triggerPermission {
		return triggerAnswer
	}
	return trigger
}

// afterClaim closes the claimed run as start_failed or hands back own work, and ends the claudes
// of earlier runs. done means start ends with err.
func (ap applier) afterClaim(ctx context.Context, a Action, p startPrep, c startClaim) (done bool, err error) {
	ap.recordAnswer(ctx, a, c.run.ID)
	ap.recordQuestionScores(ctx, a)
	if p.prepareErr != nil {
		return true, ap.startFailed(ctx, c.run.ID, "prepare", errors.Unwrap(p.prepareErr))
	}
	// After the claim, so the retry rule sees a start_failed run with the path in its reason.
	if c.relocErr != nil {
		return true, ap.relocFailed(ctx, a, c)
	}
	if p.own != nil {
		return true, ap.returnOwnWork(ctx, a, c.run.ID, c.session, p.own)
	}
	// While a claude of an earlier run of the issue still lives in the workspace, forge refuses
	// the handoff: a resume reuses its session (#206), and a run handed back while waiting on a
	// permission keeps its session alive, which the new handoff replaces (#263). Only after the
	// claim, so a process that lost it kills nothing.
	earlier := p.earlier
	if a.Kind == KindResume && !slices.Contains(earlier, c.session) {
		earlier = append(earlier, c.session)
	}
	if len(earlier) > 0 {
		if err := p.w.Kill(ctx, p.ws.ID, earlier); err != nil {
			return true, ap.startFailed(ctx, c.run.ID, "end earlier claude", err)
		}
	}
	return false, nil
}

// launchStart writes the instructions, announces the run and launches the agent.
func (ap applier) launchStart(ctx context.Context, a Action, res *Result, p startPrep, c startClaim, now time.Time) error {
	env, run, session := ap.env, c.run, c.session
	// An investigation run has the instructions of the binary and no write tools. The generic
	// rules of run.md that still hold for a run that posts one comment and ends (no
	// AskUserQuestion, no background work, the Go TLS exception) are in investigate.md; the
	// rest (handoff to a next phase, lighthouse ask, PR, native lane) does not apply to it.
	var file string
	var err error
	switch {
	case p.investigate:
		file, err = WriteInstructionsContent(env.StateDir, session, []byte(InvestigateInstructions(a.Language)))
	case a.Brainstorm:
		// A brainstorm run without a human: run.md plus the appendix that lifts its brainstorm ban.
		file, err = WriteBrainstormInstructions(env.StateDir, session)
	default:
		file, err = WriteInstructions(env.StateDir, session, env.RoundLimit(a.Repo))
	}
	if err != nil {
		return ap.startFailed(ctx, run.ID, "instructions", err)
	}
	if a.Trigger != triggerUsage {
		if err := ap.announce(ctx, a, run.ID, session, p.ws, now); err != nil {
			return err
		}
	}

	// The line comes from the run, which holds what Take settled, never from the claim.
	prompt := a.Prompt
	if run.Assignment != "" && run.Assignment != "standard" {
		prompt += "\nassignment: " + run.Assignment
	}
	spec := workplace.LaunchSpec{
		Repo: a.Repo, Issue: a.Issue, SessionID: session, Mode: a.Mode, Profile: a.Profile,
		Prompt: prompt, Native: a.Native, InstructionsFile: file, MCPConfig: env.MCPConfig(a.Profile),
		MemoryMaxGB: env.MemoryMaxGB,
		// The start of a resume decision continues on the own work of the run that gave back.
		AcceptOwnWork: a.Trigger == triggerResume,
		Allow:         a.Allow,
	}
	spec.Model, spec.Effort = env.modelOf(a.Profile)
	if env.PermissionMode != nil {
		spec.PermissionMode = env.PermissionMode(a.Profile)
	}
	if p.investigate {
		spec.Tools, spec.Deny, spec.AcceptOwnWork = investigateTools, investigateDeny, true
		// --disallowedTools under bypassPermissions is not proven: the deny list keeps auto.
		spec.PermissionMode = ""
		ap.measureInvestigation(ctx, a, p.w, p.ws, run.ID)
	}
	spec.SettingsFile, spec.Traceparent = ap.otelLaunch(ctx, otelRun{RunID: run.ID, Session: session, Repo: a.Repo,
		Issue: a.Issue, Prompt: prompt, Node: a.Node, Native: a.Native})
	outcome, reason, err := workplace.Launch(ctx, env.DB, p.w, run.ID, a.Branch, spec, now)
	switch outcome {
	case workplace.Accepted:
		// An error is a session key the run could not record: SessionKeys then misses the agent.
		res.Started++
		ap.resumedMarker(a)
		return err
	case workplace.Uncertain:
		// The error is diagnostic only; AdoptSessions finds its session and Decide settles the open run.
		res.Started++
		ap.resumedMarker(a)
		if err != nil {
			ap.logf("%s#%d: launch of run %d uncertain: %s", a.Repo, a.Issue, run.ID, logLine(err.Error()))
		}
	case workplace.NotAccepted:
		// An error means the run could not be closed: an open run without an agent.
		if err != nil {
			return err
		}
		ap.logf("%s#%d: launch of run %d not accepted: %s", a.Repo, a.Issue, run.ID, logLine(reason))
		// The second attempt of a usage resume posts no header: a Returned now would outlast its agent.
		res.NotAccepted = append(res.NotAccepted, fmt.Sprintf("%s#%d", a.Repo, a.Issue))
		if a.Trigger != triggerUsage || a.Attempt > 1 {
			return ap.returnStartFailed(ctx, a, run.ID, session, reason)
		}
	}
	return nil
}

// pusherEnv is the environment of the pusher: PATH, HOME, XDG_RUNTIME_DIR and the forge token
// under its own name, each only when tick has it and each once (a token_env may name one of the
// others). The workflow token and every other variable of tick stay behind.
func (ap applier) pusherEnv(repo string) []string {
	return ap.scrubbedEnv(repo, true)
}

// scrubbedEnv is pusherEnv with the forge token only when token is set.
func (ap applier) scrubbedEnv(repo string, token bool) []string {
	var tokenEnv string
	if token && ap.env.TokenEnv != nil {
		tokenEnv = ap.env.TokenEnv(repo)
	}
	return ScrubbedEnv(ap.env.Getenv, tokenEnv)
}

// ScrubbedEnv is PATH, HOME, XDG_RUNTIME_DIR and the variable tokenEnv ("" is none) as getenv
// has them, each only when set and each once; nil getenv is none. The pusher runs in it, and so
// does the ls-remote of the measure of an investigation run.
func ScrubbedEnv(getenv func(string) string, tokenEnv string) []string {
	if getenv == nil {
		return nil
	}
	names := []string{"PATH", "HOME", "XDG_RUNTIME_DIR"}
	if !slices.Contains(names, tokenEnv) {
		names = append(names, tokenEnv)
	}
	var out []string
	for _, k := range names {
		if v := getenv(k); k != "" && v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

// push claims the push row of a KindPush, puts the 🚀 on the comment that asked and starts the pusher. The
// row has no session and carries the branch, so the PR of that branch settles it. A start that
// fails closes the row start_failed; a trigger key another run spent starts nothing. The merge
// pusher (trigger merge, or decision after a human yes) is started the same way, with the PR and
// head instead of a worktree; runs knows no trigger merge or decision, so its row takes handoff,
// and its key merge:<pr>:<head> or decision:workflow-merge:pr:<n>@<head> tells it.
// A push by hand (trigger pushed) claims its row as answer, with the 🚀 on the Vraag. A push with
// a human Decision posts it first and records it on the claimed row; a post that fails claims and
// starts nothing, so the next tick plans the answer again. A retry records the decision of the row
// it retries (RowDecision) without posting it again.
func (ap applier) push(ctx context.Context, a Action, res *Result) error {
	env := ap.env
	if err := ap.postDecision(ctx, a, a.Decision); err != nil {
		return err
	}
	trigger := "handoff"
	if a.Trigger == triggerPushAnswer || a.Trigger == triggerPushed {
		// runs knows no trigger pushed: the key pushed:<id> tells it from an answer.
		trigger = "answer"
	}
	run, err := runs.Take(ctx, env.DB, runs.Claim{
		Repo: a.Repo, Issue: a.Issue, Mode: "start", Trigger: trigger, TriggerKey: a.TriggerKey,
		Command: cmdPush, Branch: a.Branch, Now: env.Now(), Decision: cmp.Or(rowJSON(a.Decision), a.RowDecision),
	})
	if errors.Is(err, runs.ErrClaimed) || errors.Is(err, runs.ErrTriggerSpent) {
		ap.logf("%s#%d: %s not claimed: %v", a.Repo, a.Issue, a.TriggerKey, err)
		return nil
	}
	if err != nil {
		return err
	}
	ap.recordAnswer(ctx, a, run.ID)
	ap.shadowOf(ctx, a, a.Decision, run.ID)
	if a.CommentID > 0 {
		if err := env.Forge(a.Repo).Acknowledge(ctx, a.Issue, a.CommentID); err != nil {
			ap.logf("%s#%d: rocket on comment %d: %v", a.Repo, a.Issue, a.CommentID, err)
		}
	}
	return ap.startPusher(ctx, a, run, res)
}

// postDecision posts d as the 🤖 Decision of a's issue, with a.Note as its prose; nil d posts nothing.
func (ap applier) postDecision(ctx context.Context, a Action, d *decision.Decision) error {
	if d == nil {
		return nil
	}
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, decision.RenderComment(*d, a.Note, "", a.Language)); err != nil {
		return fmt.Errorf("%s#%d: post decision: %w", a.Repo, a.Issue, err)
	}
	return nil
}

// rowJSON is d as runs.decision holds it, without the request, the question and the taken options
// (the comment's only); "" for nil.
func rowJSON(d *decision.Decision) string {
	if d == nil {
		return ""
	}
	r := *d
	r.Request, r.Question, r.Option = "", "", ""
	return r.JSON()
}

// startPusher starts the pusher on the claimed push row run, with a.PermitSHA as its permit. A
// start that fails closes the row start_failed.
func (ap applier) startPusher(ctx context.Context, a Action, run runs.Run, res *Result) error {
	env := ap.env
	if env.StartPusher == nil {
		return ap.startFailed(ctx, run.ID, "start pusher", errors.New("no way to start the pusher"))
	}
	spec := PusherSpec{
		Repo: a.Repo, Issue: a.Issue, Worktree: a.Worktree, RunID: run.ID, Permit: a.PermitSHA,
		Env: ap.pusherEnv(a.Repo), Decider: a.Decider,
	}
	if pr, head, approved, ok := mergeRowKey(a.TriggerKey); ok {
		// The key is what the pusher checks its row against: PR and head come from it, and only
		// its decision form carries the human yes, whatever the action says.
		spec.Merge, spec.PR, spec.HeadSHA, spec.Approved = true, pr, head, approved && a.Approved
	}
	if err := env.StartPusher(ctx, spec); err != nil {
		return ap.startFailed(ctx, run.ID, "start pusher", err)
	}
	res.Started++
	return nil
}

// pushRecover handles a user's answer other than `push` to a pusher 🤖 Vraag. It asks origin
// first (originContains); under a closed brake an answer origin does not satisfy is postponed
// without a claim. Then it takes the trigger key, like push. When origin has the Vraag's SHA the
// push has happened already, so it posts the 🤖 Handoff with the Vraag's after: command and closes
// the row as handoff at once: no pusher starts, and an open row would block handoff() and read as
// a silent pusher. Without an after: command it returns the issue. Any other state goes to
// classifyFlow. A failed post closes the row as returned (recoverPostFailed).
func (ap applier) pushRecover(ctx context.Context, a Action, res *Result) error {
	env := ap.env
	state, gitErr := ap.originContains(ctx, a)
	if a.Braked != "" && state != onOrigin {
		// A closed brake keeps the answer for a later tick: no claim, no post, no classifier.
		res.postpone(a, fmt.Sprintf("push answer waits on the brake: %s", a.Braked))
		return nil
	}
	run, err := runs.Take(ctx, env.DB, runs.Claim{
		Repo: a.Repo, Issue: a.Issue, Mode: "start", Trigger: "answer", TriggerKey: a.TriggerKey,
		Command: cmdPush, Branch: a.Branch, Now: env.Now(),
	})
	if errors.Is(err, runs.ErrClaimed) || errors.Is(err, runs.ErrTriggerSpent) {
		ap.logf("%s#%d: %s not claimed: %v", a.Repo, a.Issue, a.TriggerKey, err)
		return nil
	}
	if err != nil {
		return err
	}
	ap.recordAnswer(ctx, a, run.ID)
	if a.CommentID > 0 {
		if err := env.Forge(a.Repo).Acknowledge(ctx, a.Issue, a.CommentID); err != nil {
			ap.logf("%s#%d: rocket on comment %d: %v", a.Repo, a.Issue, a.CommentID, err)
		}
	}
	if state != onOrigin {
		return ap.classifyFlow(ctx, a, run, gitErr, res)
	}
	if a.After == "" {
		return ap.recoverReturn(ctx, a, run.ID, "reason_pusher_no_after", pushCommand(a.Worktree))
	}
	body := protocol.RenderPushed(a.Issue, a.Worktree, a.Branch, "", "", a.After, a.Lane, a.Language)
	if _, err := env.Forge(a.Repo).CreateComment(ctx, a.Issue, body); err != nil {
		return ap.recoverPostFailed(ctx, run.ID, "post handoff", err)
	}
	return ap.closeRun(ctx, run.ID, runs.Handoff, "")
}

// originState says whether origin has the SHA of a pusher question.
type originState int

const (
	notOnOrigin originState = iota // origin lacks the SHA, or git could not tell
	onOrigin                       // origin has Branch on the SHA, or a branch that contains it
)

// originContains asks whether origin has a.PermitSHA on a.Branch: ls-remote equal to it, or a
// tip that contains it (fetched without touching a ref or FETCH_HEAD, then merge-base). An error
// is returned with notOnOrigin.
func (ap applier) originContains(ctx context.Context, a Action) (originState, error) {
	env := ap.env
	lsRemote := env.LsRemote
	if lsRemote == nil {
		lsRemote = gitLsRemote
	}
	fetch := env.Fetch
	if fetch == nil {
		fetch = gitFetch
	}
	isAncestor := env.IsAncestor
	if isAncestor == nil {
		isAncestor = gitIsAncestor
	}
	// No prompt: git asks for credentials on the terminal, and the tick has none to answer.
	gitEnv := append(ap.scrubbedEnv(a.Repo, false), "GIT_TERMINAL_PROMPT=0")
	tip, err := lsRemote(ctx, a.Worktree, a.Branch, gitEnv)
	switch {
	case err != nil:
		return notOnOrigin, err
	case tip == "":
		return notOnOrigin, nil
	case tip == a.PermitSHA:
		return onOrigin, nil
	}
	if err := fetch(ctx, a.Worktree, tip, gitEnv); err != nil {
		return notOnOrigin, err
	}
	ok, err := isAncestor(ctx, a.Worktree, a.PermitSHA, tip, gitEnv)
	if err != nil || !ok {
		return notOnOrigin, err
	}
	return onOrigin, nil
}

// classifyFlow reads the answer to a pusher question that origin does not satisfy: a decision
// answer (`yes`, `no <reason>`, a bare `no`) by its words (answerVerdict), any other in plain
// language by the classifier; gitErr is the git failure of originContains, nil when origin simply
// lacks the SHA. A permit starts the pusher (permitFlow), a no becomes a Herstel (refuseFlow). Any
// other verdict, a failing or missing classifier included, posts one reply that says what works
// (replyFlow).
func (ap applier) classifyFlow(ctx context.Context, a Action, run runs.Run, gitErr error, res *Result) error {
	if gitErr != nil {
		ap.logf("%s#%d: %s: git could not tell whether origin has %s: %v", a.Repo, a.Issue, a.TriggerKey, a.PermitSHA, gitErr)
	}
	verdict, readable, known := answerVerdict(a.AnswerText)
	if !known {
		verdict, readable = ap.classify(ctx, a)
	}
	switch verdict {
	case VerdictPermit:
		return ap.permitFlow(ctx, a, run, res)
	case VerdictNo:
		return ap.refuseFlow(ctx, a, run)
	}
	return ap.replyFlow(ctx, a, run, gitErr, verdict, readable)
}

// classify is the classifier's verdict on a's answer, and whether it read one: a missing or
// failing classifier, or an unknown verdict, is other and unreadable.
func (ap applier) classify(ctx context.Context, a Action) (AnswerVerdict, bool) {
	classify := ap.env.ClassifyAnswer
	if classify == nil {
		return VerdictOther, false
	}
	v, err := classify(ctx, AnswerInput{Step: a.Step, SHA: a.PermitSHA, Branch: a.Branch, Answer: a.AnswerText})
	switch {
	case err != nil:
		ap.logf("%s#%d: %s: classifier: %v", a.Repo, a.Issue, a.TriggerKey, err)
	case !slices.Contains([]AnswerVerdict{VerdictPermit, VerdictPushed, VerdictNo, VerdictOther}, v):
		ap.logf("%s#%d: %s: classifier: unknown verdict %q", a.Repo, a.Issue, a.TriggerKey, v)
	default:
		return v, true
	}
	return VerdictOther, false
}

// questionRecord is the record of the answered Question a carries (decide's Asked), or, without
// one, workflow-push on the permitted SHA by a human.
func questionRecord(a Action) decision.Decision {
	if a.Asked != nil {
		return *a.Asked
	}
	return decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(a.PermitSHA), Decider: decision.KindHuman}
}

// permitFlow is a permit of the classifier: it notes the permit and the human yes on the claimed
// row (pushTargetOf reads the permit on a retry), posts the yes as a 🤖 Decision and starts the
// pusher for exactly the Vraag's SHA. A note that does not write starts nothing (start_failed); a
// Decision the forge refuses starts nothing either and closes the row as returned.
func (ap applier) permitFlow(ctx context.Context, a Action, run runs.Run, res *Result) error {
	yes := withAnswer(questionRecord(a), decision.AnswerYes)
	if err := runs.SetVerdict(ctx, ap.env.DB, run.ID, permitVerdict); err != nil {
		return ap.startFailed(ctx, run.ID, "note permit", err)
	}
	if err := runs.SetDecision(ctx, ap.env.DB, run.ID, rowJSON(yes)); err != nil {
		return ap.startFailed(ctx, run.ID, "note decision", err)
	}
	if err := ap.postDecision(ctx, a, yes); err != nil {
		return ap.recoverPostFailed(ctx, run.ID, "post decision", err)
	}
	ap.shadowOf(ctx, a, yes, run.ID)
	return ap.startPusher(ctx, a, run, res)
}

// refuseFlow is a no of the classifier: the claimed row records the human no, the no is posted as
// a 🤖 Decision and noted on the row that asked, and tick posts its own 🤖 Herstel with the
// Vraag's fields and the human's reason, which the next tick resumes the handoff run on
// (repairResume). The row closes as handoff; a write or post that fails closes it as returned,
// and without the Decision no Herstel follows.
func (ap applier) refuseFlow(ctx context.Context, a Action, run runs.Run) error {
	no := withAnswer(questionRecord(a), decision.AnswerNo)
	if err := runs.SetDecision(ctx, ap.env.DB, run.ID, rowJSON(no)); err != nil {
		return ap.recoverPostFailed(ctx, run.ID, "note decision", err)
	}
	if err := ap.postDecision(ctx, a, no); err != nil {
		return ap.recoverPostFailed(ctx, run.ID, "post decision", err)
	}
	if a.AskingRunID > 0 {
		if err := runs.SetDecisionClosed(ctx, ap.env.DB, a.AskingRunID, rowJSON(no)); err != nil {
			ap.logf("%s#%d: %s: note the no on run %d: %v", a.Repo, a.Issue, a.TriggerKey, a.AskingRunID, err)
		}
	}
	ap.shadowOf(ctx, a, no, 0)
	body := protocol.RenderPushRepair(protocol.PushReply{Worktree: a.Worktree, Branch: a.Branch, After: a.After,
		Lane: a.Lane, Step: a.Step, Question: a.QuestionURL}, humanReasonOf(a.AnswerText), a.Language)
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, body); err != nil {
		return ap.recoverPostFailed(ctx, run.ID, "post repair", err)
	}
	return ap.closeRun(ctx, run.ID, runs.Handoff, "")
}

// replyFlow posts the reply to an answer that is no permit and no no, and closes the row as
// question: the reply is the open Vraag for the next answer. Its row records what an answer to it
// decides, before the post.
func (ap applier) replyFlow(ctx context.Context, a Action, run runs.Run, gitErr error, verdict AnswerVerdict, readable bool) error {
	h := func(key string) string { return protocol.Heading(key, a.Language) }
	var line []string
	switch {
	case !readable:
		line = append(line, h("reply_push_unreadable"))
	case verdict == VerdictOther:
		line = append(line, h("reply_push_not_permit"))
	case gitErr == nil: // pushed, and origin lacks the SHA
		line = append(line, strings.NewReplacer("{sha}", a.PermitSHA, "{branch}", a.Branch).Replace(h("reply_push_not_on_origin")))
	}
	if gitErr != nil {
		line = append(line, h("reply_push_could_not_check"))
	}
	body := protocol.RenderPushReply(protocol.PushReply{
		SHA: a.PermitSHA, Worktree: a.Worktree, Branch: a.Branch, After: a.After, Lane: a.Lane, Step: a.Step,
		Question: a.QuestionURL, Line: strings.Join(line, " "), Command: pushCommand(a.Worktree),
	}, a.Language)
	asked := decision.Decision{Point: decision.PointWorkflowPush, Object: decision.ObjectSHAOf(a.PermitSHA), Decider: decision.KindHuman}
	if err := runs.SetDecision(ctx, ap.env.DB, run.ID, asked.JSON()); err != nil {
		return ap.recoverPostFailed(ctx, run.ID, "note decision", err)
	}
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, body); err != nil {
		return ap.recoverPostFailed(ctx, run.ID, "post reply", err)
	}
	return ap.closeRun(ctx, run.ID, runs.Question, "")
}

// recoverReturn posts the 🤖 Returned of a push recovery that could not hand on, gives the issue
// back and closes the claimed row as returned.
func (ap applier) recoverReturn(ctx context.Context, a Action, runID int64, reason, arg string) error {
	ra := a
	ra.Reason, ra.ReasonArg = reason, arg
	text := reasonText(ra)
	body := protocol.RenderReturned(text, "", "", "", a.Language, false)
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, body); err != nil {
		return ap.recoverPostFailed(ctx, runID, "post returned", err)
	}
	if err := ap.giveBack(ctx, ra, ReturnLabelKey(reason, false)); err != nil {
		return errors.Join(err, ap.closeRun(ctx, runID, runs.Returned, text))
	}
	return ap.closeRun(ctx, runID, runs.Returned, text)
}

// recoverPostFailed closes the row of a push recovery whose post failed as returned, never as
// start_failed: retry reads a start_failed push row as a push to try again, and this answer
// permitted no push. The trigger key stays spent; the idle net picks the silent issue up.
func (ap applier) recoverPostFailed(ctx context.Context, runID int64, step string, cause error) error {
	return ap.failedAs(ctx, runID, runs.Returned, step, cause)
}

// lsRemoteTimeout bounds one git ls-remote: a remote that hangs must not hold the tick.
const lsRemoteTimeout = 30 * time.Second

// gitLsRemote is Env.LsRemote in production: git ls-remote origin refs/heads/<branch> in worktree,
// within lsRemoteTimeout.
func gitLsRemote(ctx context.Context, worktree, branch string, env []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, lsRemoteTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", worktree, "ls-remote", "origin", "refs/heads/"+branch)
	cmd.Env = env
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", fmt.Errorf("git ls-remote: %w: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("git ls-remote: %w", err)
	}
	sha, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\t")
	return sha, nil
}

// gitFetch is Env.Fetch in production: git fetch --no-write-fetch-head origin <sha>, within
// lsRemoteTimeout.
func gitFetch(ctx context.Context, worktree, sha string, env []string) error {
	ctx, cancel := context.WithTimeout(ctx, lsRemoteTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", worktree, "fetch", "--no-write-fetch-head", "origin", sha)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git fetch: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// gitIsAncestor is Env.IsAncestor in production: git merge-base --is-ancestor <sha> <tip>, where
// exit code 1 is a plain no and any other failure an error.
func gitIsAncestor(ctx context.Context, worktree, sha, tip string, env []string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, lsRemoteTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", worktree, "merge-base", "--is-ancestor", sha, tip)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err == nil {
		return true, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("git merge-base: %w: %s", err, strings.TrimSpace(string(out)))
}

// relocate finds the path of the start command in the worktree of ws. On self it looks on this
// host; on a node the node looks in its own worktree (workplace.Relocator, #327). A workplace on a
// node without one keeps the command as decided. Every kenn-forge adapter is a Relocator, but on
// self it cannot answer, so the node decides, not the type. Before that it puts back the work
// file the handoff names (ensureWorkFile, #622).
func (ap applier) relocate(ctx context.Context, w workplace.Workplace, ws workplace.Workspace, a Action) (string, error) {
	file, err := ap.ensureWorkFile(ctx, a, ws)
	if err != nil {
		return "", err
	}
	if a.Node == "" {
		return Relocate(a.Command, ws.Path)
	}
	if r, ok := w.(workplace.Relocator); ok {
		return r.Relocate(ctx, ws.ID, a.Command, file)
	}
	return a.Command, nil
}

// ensureWorkFile is EnsureWorkFile for the handoff path of a start (#622): on self into the
// worktree of ws, on a node only the file, which goes with the relocate request. A repo without
// WorkPaths, or a command without a path, has none.
func (ap applier) ensureWorkFile(ctx context.Context, a Action, ws workplace.Workspace) (*workplace.File, error) {
	handoff := HandoffPath(a.Command)
	if ap.env.WorkPaths == nil || handoff == "" {
		return nil, nil
	}
	var trust *Trust
	if ap.env.Trust != nil {
		trust = ap.env.Trust(a.Repo)
	}
	worktree := ws.Path
	if a.Node != "" {
		worktree = ""
	}
	return EnsureWorkFile(ctx, ap.env.Forge(a.Repo), trust, a.Issue, handoff, worktree, ap.env.WorkPaths(a.Repo))
}

// returnFixPR posts a 🤖 Returned without a run for a first fix-pr start that stops before its
// claim, and returns cause, joined with a failed post. The reason is the one decide gave the
// start (a.Reason with a.ReasonArg), "PR red" when it gave none. The run that found the PR
// already closed as a handoff, so without it the issue would sit silent on that PR. A
// trigger key another run already spent needs nothing; a second attempt comes from retry, which
// plans it every tick and hands the issue back itself; any other start posts nothing.
func (ap applier) returnFixPR(ctx context.Context, a Action, cause error) error {
	if a.Trigger != triggerFixPR || a.Attempt != 1 {
		return cause
	}
	ra := a
	ra.Reason = cmp.Or(a.Reason, "reason_pr_red")
	body := protocol.RenderReturned(reasonText(ra), "", "", "", a.Language, false)
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, body); err != nil {
		return errors.Join(cause, fmt.Errorf("post returned: %w", err))
	}
	// No retry follows this Returned: the issue goes to To do.
	return errors.Join(cause, ap.giveBack(ctx, ra, ReturnLabelKey(ra.Reason, false)))
}

// returnOwnWork stops a claimed run whose workspace holds own work origin lacks (#269): a start
// there would run silently on an old HEAD. A human pushes or cleans up the work, so the issue gets
// a hands Question that names the workspace and the number of own commits and restarts by the
// trigger key of the claimed action; the run closes as a question, so its trigger is spent. A
// failed post closes it as start_failed instead, and retry tries once more. Only a claim without a
// usable trigger key still hands the issue back with a Returned.
func (ap applier) returnOwnWork(ctx context.Context, a Action, runID int64, session string, own *workplace.OwnWorkError) error {
	ra := a
	ra.Reason, ra.ReasonArg = "reason_own_work", own.Error()
	reason := reasonText(ra)
	if restartKey.MatchString(a.TriggerKey) {
		// One human action (push or clean up the own work) cures it, and then the claimed action
		// begins again: a Question for hands, no Returned and no label.
		ra.Restart, ra.SessionID = a.TriggerKey, ""
		if err := ap.postHandsQuestion(ctx, ra); err != nil {
			return ap.startFailed(ctx, runID, "post", err)
		}
		ap.logf("%s#%d: run %d asks for hands: %s", a.Repo, a.Issue, runID, reason)
		return ap.closeRun(ctx, runID, runs.Question, "")
	}
	body := protocol.RenderReturned(reason, session, "", "", a.Language, false)
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, body); err != nil {
		return ap.startFailed(ctx, runID, "post", err)
	}
	ap.logf("%s#%d: run %d returned: %s", a.Repo, a.Issue, runID, reason)
	// The run closes also when the give-back fails: it has no agent, and settle would discard
	// the workspace that holds the own work. finishReturn finishes the give-back.
	return errors.Join(ap.giveBack(ctx, ra, ReturnLabelKey(ra.Reason, false)),
		ap.closeRun(ctx, runID, runs.Returned, reason))
}

// relocFailed closes the claimed run of a start whose handoff path could not be relocated: a path
// outside the worktree gives the issue back (returnOutsideHandoff), any other failure is
// start_failed.
func (ap applier) relocFailed(ctx context.Context, a Action, c startClaim) error {
	var outside *OutsideWorktreeError
	if errors.As(c.relocErr, &outside) {
		return ap.returnOutsideHandoff(ctx, a, c.run.ID, c.session, outside)
	}
	return ap.startFailed(ctx, c.run.ID, "handoff path", c.relocErr)
}

// returnOutsideHandoff gives the issue back once when the handoff path of a start is outside the
// worktree of the run and no tail of it is a file there (#898). The run cannot go on without that
// file and a retry finds the same, so the Returned names the path and the worktree and what the
// human does, the run closes as returned (its trigger is spent, so no next tick starts it again)
// and the tick ends without an error. A failed post closes the run as start_failed, and retry
// tries once more.
func (ap applier) returnOutsideHandoff(ctx context.Context, a Action, runID int64, session string, e *OutsideWorktreeError) error {
	ra := a
	ra.Reason, ra.ReasonArg = "reason_handoff_outside", fmt.Sprintf("%s (worktree %s)", e.Path, e.Worktree)
	reason := reasonText(ra)
	body := protocol.RenderReturned(reason, session, "", "", a.Language, false)
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, body); err != nil {
		return ap.startFailed(ctx, runID, "post", err)
	}
	ap.logf("%s#%d: run %d returned: %s", a.Repo, a.Issue, runID, reason)
	return errors.Join(ap.giveBack(ctx, ra, ReturnLabelKey(ra.Reason, false)),
		ap.closeRun(ctx, runID, runs.Returned, reason))
}

// returnStartFailed posts the 🤖 Returned of a refused launch under its Started, with the
// session of the run, so decide sees it and posts none after a second refusal. A failed post
// logs one line and is no action error: the run is closed, and decide posts the Returned of a
// second refusal itself.
//
// Only after the second attempt (a.Attempt > 1) does the issue go to To do with its label: after
// the first, retry plans the second attempt, which runs only under Controller, so the issue
// stays there without a label. A failed give-back is the action's error; finishReturn finishes it.
func (ap applier) returnStartFailed(ctx context.Context, a Action, runID int64, session, reason string) error {
	ra := a
	ra.Reason, ra.ReasonArg = "reason_start_failed", reason
	body := protocol.RenderReturned(reasonText(ra), session, "", "", a.Language, false)
	if _, err := ap.env.Forge(a.Repo).CreateComment(ctx, a.Issue, body); err != nil {
		ap.logf("%s#%d: post Returned of run %d: %v", a.Repo, a.Issue, runID, err)
		return nil
	}
	if a.Attempt <= 1 {
		return nil
	}
	return ap.giveBack(ctx, ra, ReturnLabelKey(ra.Reason, false))
}

// announce posts the 🤖 Started or Resumed and the 🚀; a failed post closes the run as
// start_failed.
func (ap applier) announce(ctx context.Context, a Action, runID int64, session string, ws workplace.Workspace, now time.Time) error {
	poster := ap.env.Forge(a.Repo)
	if _, err := poster.CreateComment(forge.WithGuardExempt(ctx, startExempt(a, ws)...), a.Issue, startBody(a, session, ws, now)); err != nil {
		var refused *forge.RefusedError
		if errors.As(err, &refused) {
			err = errors.New("the Started was refused by the sensitive-reference check: " + oneLineDetail(refused))
		}
		return ap.startFailed(ctx, runID, "post", err)
	}
	if a.CommentID > 0 {
		if err := poster.Acknowledge(ctx, a.Issue, a.CommentID); err != nil {
			ap.logf("%s#%d: rocket on comment %d: %v", a.Repo, a.Issue, a.CommentID, err)
		}
	}
	return nil
}

// startExempt is what a Started holds that the tick rendered itself, exempt from the pattern
// check of the guard (never from the names): the worktree path, and the command when its handoff
// path lies inside that worktree, where Relocate put it. A command a node relocated elsewhere,
// or one whose path only starts like the worktree, is checked.
func startExempt(a Action, ws workplace.Workspace) []string {
	out := []string{ws.Path}
	p := HandoffPath(a.Command)
	if p != "" && ws.Path != "" && strings.HasPrefix(filepath.Clean(p), filepath.Clean(ws.Path)+string(filepath.Separator)) {
		out = append(out, a.Command)
	}
	return out
}

// resumedMarker removes the marker a usage resume answered, once the launch is accepted or
// uncertain; any other start leaves markers alone.
func (ap applier) resumedMarker(a Action) {
	if a.Trigger == triggerUsage {
		ap.removeMarker(a)
	}
}

// removeMarker removes the marker of a.SessionID while its key is a.TriggerKey: through
// Env.RemoveMarker, which knows the node the marker came from, else in MarkerDir. A failure logs
// one line and is no action error: the next tick drops the marker again.
func (ap applier) removeMarker(a Action) {
	remove := ap.env.RemoveMarker
	if remove == nil {
		if ap.env.MarkerDir == "" {
			return
		}
		remove = func(session, key string) error { return park.RemoveMarker(ap.env.MarkerDir, session, key) }
	}
	if err := remove(a.SessionID, a.TriggerKey); err != nil {
		ap.logf("%s#%d: remove marker of session %s: %v", a.Repo, a.Issue, a.SessionID, err)
	}
}

// busy returns why the workplace cannot take the run, or "" when it can, and the session ids of
// the claudes of the issue's closed runs in the workspace (workplace.Earlier). A node is like
// self: Kill ends an earlier claude there through serve (#327).
func (ap applier) busy(ctx context.Context, w workplace.Workplace, ws workplace.Workspace, a Action, now time.Time) (string, []string, error) {
	sessions, err := w.Sessions(ctx, ws.ID)
	if err != nil {
		return "", nil, fmt.Errorf("sessions: %w", err)
	}
	keys, err := runs.SessionKeys(ctx, ap.env.DB, a.Repo, a.Issue)
	if err != nil {
		return "", nil, err
	}
	open, err := runs.Open(ctx, ap.env.DB, a.Repo)
	if err != nil {
		return "", nil, err
	}
	openSessions := map[string]bool{}
	for _, r := range open {
		if r.Issue == a.Issue && r.SessionID != "" {
			openSessions[r.SessionID] = true
		}
	}
	own := workplace.Own(keys)
	s, busy := workplace.Busy(sessions, own, openSessions, nil, now, ap.env.MaxWait)
	if !busy {
		return "", workplace.Earlier(sessions, own, openSessions), nil
	}
	return workplace.BusyReason(s), nil, nil
}

// startFailed closes a claimed run as start_failed with reason "<step>: <cause>". The release
// ignores a cancelled ctx: the cancel may be what made the step fail.
func (ap applier) startFailed(ctx context.Context, runID int64, step string, cause error) error {
	return ap.failedAs(ctx, runID, runs.StartFailed, step, cause)
}

// failedAs closes runID with outcome o and the failed step as its reason, and returns that
// failure, joined with a failed release. The release ignores a cancelled ctx.
func (ap applier) failedAs(ctx context.Context, runID int64, o runs.Outcome, step string, cause error) error {
	err := fmt.Errorf("%s: %w", step, cause)
	if rerr := runs.Release(context.WithoutCancel(ctx), ap.env.DB, runID, o, err.Error(), ap.env.Now()); rerr != nil {
		return errors.Join(err, fmt.Errorf("release run %d: %w", runID, rerr))
	}
	return err
}

// startBody is the 🤖 Started of a start, or the 🤖 Resumed of a resume.
func startBody(a Action, session string, ws workplace.Workspace, now time.Time) string {
	if a.Kind == KindResume {
		return protocol.RenderResumed(session, a.CommentID, a.Language)
	}
	skip := ""
	if a.Skip != "" {
		skip = protocol.Heading(a.Skip, a.Language)
	}
	return protocol.RenderStarted(protocol.Started{
		Session: session, Worktree: ws.Path, Command: a.Command, Start: now.UTC().Format(time.RFC3339),
		Branch: a.Branch, Skip: skip, Runner: runnerForge, Workspace: ws.ID,
	}, a.Language)
}

// measureInvestigation records at the start of an investigation run what its workspace looked
// like (MeasureWorkspace, spec §B3, AC2). The settle of the run compares it with the measure the
// gather takes after the run. A part that does not answer is no measure at all: the columns stay
// NULL, which settle reads as unknown.
func (ap applier) measureInvestigation(ctx context.Context, a Action, w workplace.Workplace, ws workplace.Workspace, runID int64) {
	m := MeasureEnv{Run: ap.env.Run, LsRemote: ap.env.LsRemote, Env: ap.pusherEnv(a.Repo)}
	if ap.env.RepoDir != nil {
		m.RepoDir = ap.env.RepoDir(a.Repo)
	}
	got, err := MeasureWorkspace(ctx, w, a.Node, ws, a.Branch, m)
	if err != nil {
		ap.logf("%s#%d: investigation of run %d is not measured: %v", a.Repo, a.Issue, runID, err)
		return
	}
	if err := runs.SetMeasure(ctx, ap.env.DB, runID, got.Dirty, got.Unpushed, got.RemoteSHA); err != nil {
		ap.logf("%s#%d: investigation of run %d: record measure: %v", a.Repo, a.Issue, runID, err)
	}
}

// MeasureEnv is what the measure of the workspace of an investigation run needs besides its
// workplace (MeasureWorkspace).
type MeasureEnv struct {
	// Run runs git on this host, on the worktree path of a run on self; nil: a run on self is not
	// measurable.
	Run workplace.Runner
	// LsRemote is the sha of refs/heads/<branch> on origin as git sees it in dir; nil runs git
	// ls-remote.
	LsRemote func(ctx context.Context, dir, branch string, env []string) (string, error)
	// RepoDir is the controller's checkout of the repo, where ls-remote asks origin; "" is not
	// measurable.
	RepoDir string
	// Env is the environment of ls-remote: the pusher's (ScrubbedEnv with the forge token).
	Env []string
}

// MeasureWorkspace measures the workspace ws of an investigation run on node ("" is self) in w
// (spec §B3, AC2): whether it is dirty and whether it has commits origin has not, on a node through
// the GitMeter of w and on self with git on ws.Path, and the sha of origin/<branch> by ls-remote in
// the controller's checkout ("" when origin has no such branch). The start (apply) and the gather
// after the run (tick) measure through it alike. A part that does not answer is an error, and the
// Measure is then not OK.
func MeasureWorkspace(ctx context.Context, w workplace.Workplace, node string, ws workplace.Workspace, branch string,
	m MeasureEnv) (Measure, error) {
	var git workplace.GitMeter
	if g, ok := w.(workplace.GitMeter); ok && node != "" {
		git = g
	} else if node == "" && m.Run != nil && filepath.IsAbs(ws.Path) {
		// git -C "" or a relative path would measure the working directory instead.
		git = pathGit{run: m.Run, path: ws.Path}
	}
	if git == nil {
		return Measure{}, errors.New("no git meter")
	}
	dirty, err := git.Dirty(ctx, ws.ID)
	if err != nil {
		return Measure{}, fmt.Errorf("dirty: %w", err)
	}
	unpushed, err := git.Unpushed(ctx, ws.ID, "")
	if err != nil {
		return Measure{}, fmt.Errorf("unpushed: %w", err)
	}
	if m.RepoDir == "" {
		return Measure{}, errors.New("no checkout of the controller")
	}
	lsRemote := m.LsRemote
	if lsRemote == nil {
		lsRemote = gitLsRemote
	}
	sha, err := lsRemote(ctx, m.RepoDir, branch, m.Env)
	if err != nil {
		return Measure{}, fmt.Errorf("ls-remote: %w", err)
	}
	return Measure{Dirty: dirty, Unpushed: unpushed, RemoteSHA: sha, OK: true}, nil
}

// pathGit is the GitMeter of a run on self: git on this host, on the worktree path. The GitMeter
// of the workplace answers ErrNotMeasurable there.
type pathGit struct {
	run  workplace.Runner
	path string
}

func (g pathGit) Dirty(ctx context.Context, _ string) (bool, error) {
	return workplace.Dirty(ctx, g.run, g.path)
}

func (g pathGit) Unpushed(ctx context.Context, _, mergedHead string) (bool, error) {
	return workplace.Unpushed(ctx, g.run, g.path, mergedHead)
}

func (g pathGit) Stand(ctx context.Context, _ string) (workplace.GitStand, error) {
	return workplace.ReadGitStand(ctx, g.run, g.path)
}
