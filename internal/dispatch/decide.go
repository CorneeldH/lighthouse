package dispatch

import (
	"cmp"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// Input is everything one tick decides on.
type Input struct {
	Now   time.Time   `json:"now"`
	Night string      `json:"night"`
	Repos []RepoInput `json:"repos"`
	// MaxWait and MaxRuntime are host.toml [dispatch] max_wait and max_runtime; zero turns
	// the time rules that use them off.
	MaxWait    Duration `json:"max_wait,omitempty"`
	MaxRuntime Duration `json:"max_runtime,omitempty"`
	Brake      *Brake   `json:"brake,omitempty"` // nil: no brake
	// ProfileNodes maps a profile to the node_id its host.toml [dispatch.nodes] entry names;
	// a profile without an entry runs on this host.
	ProfileNodes map[string]string `json:"profile_nodes,omitempty"`
	// TranscriptURL is host.toml [dispatch] transcript_url: a template with {session} for the
	// transcript link of a return; "" is off.
	TranscriptURL string `json:"transcript_url,omitempty"`
	// NodeTranscriptURLs maps a node_id to the transcript_url template its info reported; a node
	// without an entry has no transcript link.
	NodeTranscriptURLs map[string]string `json:"node_transcript_urls,omitempty"`
}

// RepoInput is what Decide knows about one repo.
type RepoInput struct {
	Snapshot      Snapshot              `json:"snapshot"`
	Controller    repoconfig.Controller `json:"controller"`
	Language      string                `json:"language"`
	DefaultBranch string                `json:"default_branch"`
	// LocationPrefix is [labels] location_prefix; "" turns the location label off.
	LocationPrefix string `json:"location_prefix,omitempty"`
	// Labels are the [labels] names of the repo: which labels block it (needs_*, blocked_*).
	Labels    repoconfig.Labels         `json:"labels"`
	Installed map[string]bool           `json:"installed"`
	History   []runs.Row                `json:"history"`
	Stands    map[int64]workplace.Stand `json:"stands"`         // per open run id; missing = not measurable
	Runs      map[int64]RunState        `json:"runs,omitempty"` // per open run id; missing = not measured
	// Markers are the controller markers whose session's last run is in this repo, resumable
	// or not.
	Markers []park.Marker `json:"markers"`
	// Unreadable are the sessions with a marker file the controller cannot read: parked, but not
	// until when (#513).
	Unreadable []string `json:"unreadable,omitempty"`
	// MarkersIncomplete is whether a node's markers could not be read this tick: a marker that
	// is not in Markers may then still exist on that node.
	MarkersIncomplete bool `json:"markers_incomplete,omitempty"`
	// WorkflowPush is whether host.toml has [dispatch.workflow_push]; without it a push handoff
	// goes back as a 🤖 Teruggegeven. PushTimeout is its timeout.
	WorkflowPush bool          `json:"workflow_push,omitempty"`
	PushTimeout  time.Duration `json:"push_timeout,omitempty"`
	// Schedules are the schedules whose slot is up and whose gate let it through (the tick
	// plans and gates them); Decide starts each under the brake.
	Schedules []ScheduledDue `json:"schedules,omitempty"`
	// IdleTicks is per issue how many evaluations in a row before this one found it in
	// Controller without a next step (LoadIdle); a missing issue has none.
	IdleTicks map[int]int `json:"idle_ticks,omitempty"`
	// LabelStatus is whether the repo keeps its status in labels (forge.status = "labels"), per
	// repo: a status_cleanup is planned only there. Closed are its closed issues that still carry
	// a status label (Pre.Closed).
	LabelStatus bool         `json:"label_status,omitempty"`
	Closed      []ClosedItem `json:"closed,omitempty"`
	// Deciders is the effective decider of each point [decisions] names, read by the tick from
	// origin/<default>; a point without an entry is the behaviour of before the decision points.
	Deciders map[string]decision.DeciderKind `json:"deciders,omitempty"`
	// AutoDeciders is the decider of merge-auto per PR kind ([decisions.merge-auto.<kind>]); a kind
	// without an entry is human.
	AutoDeciders map[decision.PRKind]decision.DeciderKind `json:"auto_deciders,omitempty"`
	// PRDecisions are the stored decisions (pr_decisions) on the automatic PRs of the snapshot at
	// their current head, read by the tick; Decide only reads them.
	PRDecisions map[PRKey]store.PRDecision `json:"pr_decisions,omitempty"`
	// Bots are the forge logins ClassifyPR compares a PR author with: the CI bot login of the repo
	// and the token login of the tick.
	Bots decision.BotIdentities `json:"bots,omitzero"`
	// DecisionsErr is why [decisions] could not be read this tick: no decision point of the repo
	// acts then (the pusher is not started, the run stays open).
	DecisionsErr string `json:"decisions_err,omitempty"`
	// orderClaim is set by Decide: the one merge of a PR that touches [merge] ordered_paths of this
	// tick (see runCtx.orderClaim).
	orderClaim *int
	// AdoptKinds are the scheduled jobs whose candidates the adopt point may decide (decision
	// Settings.AdoptKinds), read by the tick with Deciders; none plans no adopt_decide.
	AdoptKinds []string `json:"adopt_kinds,omitempty"`
	// SensitiveRefs is the state of the sensitive-refs component of the repo (#1170): "" off,
	// SensitiveRefsOn on with a copy of the name list in the state directory, SensitiveRefsMissing
	// on without one. On, a run on a node and every run while the list is missing are deferred.
	SensitiveRefs string `json:"sensitive_refs,omitempty"`
}

// PRKey names one PR at one head commit: a decision on a PR holds for that head only. In JSON it
// is the decision object pr:<n>@<head>.
type PRKey struct {
	PR   int
	Head string
}

// MarshalText is k as its decision object.
func (k PRKey) MarshalText() ([]byte, error) { return []byte(decision.ObjectPR(k.PR, k.Head)), nil }

// UnmarshalText reads k from its decision object.
func (k *PRKey) UnmarshalText(b []byte) error {
	pr, head, ok := decision.ParseObjectPR(string(b))
	if !ok {
		return fmt.Errorf("dispatch: PR key %q is not pr:<n>@<head>", b)
	}
	k.PR, k.Head = pr, head
	return nil
}

// Kind is what an action does.
type Kind string

const (
	KindStart  Kind = "start"
	KindResume Kind = "resume"
	KindReturn Kind = "return"
	// KindHandsQuestion posts a 🤖 Question with need: do in place of a 🤖 Returned, for a reason
	// that one human action cures (handsQuestion): the issue stays in Controller without a label. An
	// action with RunID closes that run as a question; Stop ends its session first. SessionID is
	// the session to resume after the answer, or "" with Restart, the trigger key of what begins
	// again. Restart never carries a command: a command goes through Judge again.
	KindHandsQuestion Kind = "hands_question"
	KindDone          Kind = "done"
	KindClose         Kind = "close"
	KindRocket        Kind = "rocket"
	KindDefer         Kind = "defer"
	KindPark          Kind = "park"
	KindHold          Kind = "hold"
	// KindMerge squash-merges PR on HeadSHA and ends the run RunID as done.
	KindMerge  Kind = "merge"
	KindUnpark Kind = "unpark"
	// KindPush starts the workflow pusher for Worktree and Branch, which runs no session.
	// A push after a user's answer carries PermitSHA, the one SHA the user allowed.
	KindPush Kind = "push"
	// KindPushRecover answers a pusher 🤖 Vraag with something other than `push`: apply checks
	// whether Branch stands on PermitSHA on origin and then hands on to After, or hands the issue
	// back. AnswerText is the answer. It is group 0 (planned.group): it passes a paused brake, as
	// it only posts a 🤖 Handoff or Returned and starts nothing; the start that Handoff triggers is
	// still braked.
	KindPushRecover Kind = "push_recover"
	// KindDropMarker removes the resume marker of SessionID while its key is TriggerKey.
	KindDropMarker Kind = "drop_marker"
	// KindRepost posts Body on Issue for the open run RunID, which stays open: the run's own post
	// of that Handoff or Question failed (rule 14a).
	KindRepost Kind = "repost"
	// KindScheduledStart claims and starts the run of Schedule for Slot; it has no issue.
	KindScheduledStart Kind = "scheduled_start"
	// KindScheduledFinish ends the agent of scheduled run RunID, checks and commits its result,
	// pushes Branch and opens its PR (or takes PR, already open).
	KindScheduledFinish Kind = "scheduled_finish"
	// KindScheduledMerge squash-merges PR of scheduled run RunID on HeadSHA, deletes Branch and
	// ends the run as done.
	KindScheduledMerge Kind = "scheduled_merge"
	// KindFinishReturn finishes the hand-back of an issue whose own 🤖 Returned stands without
	// its label and board status (a failed label or board write): issuestate.Return with the
	// label ReturnLabelKey gives Reason, which decide read back from the Returned.
	KindFinishReturn Kind = "finish_return"
	// KindFinishInvestigated gives the issue to a human after its own 🤖 Investigated: the label
	// Label (needs_action or needs_session) and the board status To do. With RunID it also closes that
	// investigation run as returned, after the label; without, it finishes an Investigated whose
	// label or board write failed (finishInvestigated).
	KindFinishInvestigated Kind = "finish_investigated"
	// KindToDo moves a Controller issue that carries a needs_* label to To do (the label stays,
	// no comment, no run or workplace is touched): a human owns it until the label is gone.
	KindToDo Kind = "todo"
	// KindScheduledClose closes scheduled run RunID with Outcome and the literal ReasonArg, after
	// forgetting its launch (Discard), ending its agent (End), closing PR and deleting Branch.
	KindScheduledClose Kind = "scheduled_close"
	// KindIdle has no effect: it only marks that the issue had no next step in this evaluation,
	// so the tick counts it (SaveIdle) and takes it out of the actions before Apply.
	KindIdle Kind = "idle"
	// KindNoteDone notes that the session of open agent run RunID measured Done, whether or not the
	// run closes in this tick: apply stores the done event once per run. It closes nothing and
	// starts nothing, so it is group 0 and passes a paused brake.
	KindNoteDone Kind = "note_done"
	// KindStatusCleanup removes every status label of a closed issue in label mode (SetStatus
	// Done): a reopened issue must not come back in its old status. A failure is logged and planned
	// again by the next tick; it is no action error.
	KindStatusCleanup Kind = "status_cleanup"
)

// Action is one thing apply does. Reason and Skip are heading keys, never posted text; only a
// KindDefer carries a literal Reason (night), which apply reports without a lookup. A park,
// hold or unpark carries the board ItemID; a park also the Blockers its 🤖 Parked names.
type Action struct {
	Kind       Kind         `json:"kind"`
	Repo       string       `json:"repo"`
	Issue      int          `json:"issue"`
	RunID      int64        `json:"run_id,omitempty"`
	Outcome    runs.Outcome `json:"outcome,omitempty"`
	Trigger    string       `json:"trigger,omitempty"`
	TriggerKey string       `json:"trigger_key,omitempty"`
	Attempt    int          `json:"attempt,omitempty"`
	Mode       string       `json:"mode,omitempty"`
	Profile    string       `json:"profile,omitempty"`    // start, resume: the profile the run takes
	Node       string       `json:"node,omitempty"`       // start, resume: the node_id it runs on; "" is self
	SessionID  string       `json:"session_id,omitempty"` // resume: the session; start: "" (apply makes one)
	Command    string       `json:"command,omitempty"`
	Prompt     string       `json:"prompt,omitempty"`
	Branch     string       `json:"branch,omitempty"`
	Native     bool         `json:"native,omitempty"`
	Skip       string       `json:"skip,omitempty"`       // a headings key
	CommentID  int64        `json:"comment_id,omitempty"` // 🚀 target; for resume also the answer id of 🤖 Resumed
	Reason     string       `json:"reason,omitempty"`     // a headings key; for KindDefer literal
	Restart    string       `json:"restart,omitempty"`    // hands_question: the trigger key that begins again after "done"; "" when SessionID resumes
	Hands      string       `json:"hands,omitempty"`      // hands_question: the headings key of the question; "" is hands_<reason without reason_>
	ReasonArg  string       `json:"reason_arg,omitempty"` // the argument of Reason, literal
	PRURL      string       `json:"pr_url,omitempty"`
	PR         int          `json:"pr,omitempty"`       // merge: the PR number
	HeadSHA    string       `json:"head_sha,omitempty"` // merge: the head the merge is for
	Job        string       `json:"job,omitempty"`      // ci-rerun: the name of the red job
	Language   string       `json:"language,omitempty"`
	Stop       bool         `json:"stop,omitempty"`       // stop the session of run RunID
	End        bool         `json:"end,omitempty"`        // end only the claude of run RunID
	Discard    bool         `json:"discard,omitempty"`    // forget the launch of run RunID
	ItemID     string       `json:"item_id,omitempty"`    // park, hold, unpark, resume_decide: the board item
	Kept       bool         `json:"kept,omitempty"`       // unpark: the item stands on Controller already
	Blockers   []string     `json:"blockers,omitempty"`   // park: "<repo>#<n> (<status>)" per active blocker
	Worktree   string       `json:"worktree,omitempty"`   // push: the worktree of the run that asked for the push; hands_question: the run's worktree, candidate for a missing path
	PermitSHA  string       `json:"permit_sha,omitempty"` // push: the SHA a user's answer allowed
	Decider    string       `json:"decider,omitempty"`    // push: the effective decider of the point, "" when [decisions] does not name it
	Approved   bool         `json:"approved,omitempty"`   // merge push: a human already said yes
	// QuestionID and Fields are of a question_decide: the comment id of the 🤖 Vraag the judge
	// decides on, and its parsed fields.
	QuestionID int64                   `json:"question_id,omitempty"`
	Fields     protocol.QuestionFields `json:"fields,omitzero"`
	// InvestigatedID is of a resume_decide: the comment id of the own 🤖 Investigated (label
	// needs_session) the judge decides on; Prompt is then the prompt of the session it may start.
	InvestigatedID int64 `json:"investigated_id,omitempty"`
	// AdoptKinds is of an adopt_decide: the scheduled jobs whose candidates the judge decides on.
	AdoptKinds []string `json:"adopt_kinds,omitempty"`
	// Decision is a human decision apply posts as a 🤖 Decision before the kind's own work (and
	// records on the claimed row); a failed post executes nothing. A push on the answer `push`.
	Decision *decision.Decision `json:"decision,omitempty"`
	// RowDecision is of a push retry (attempt 2): the runs.decision of the row it retries, which
	// the claimed row records as is. Nothing is posted for it: the first attempt did that.
	RowDecision string `json:"row_decision,omitempty"`
	// Asked is of a push_recover: the record of the answered Question without its answer (point,
	// object, advice, by and request), which classifyFlow completes with yes or no as the verdict
	// says. AskingRunID is the row that asked it, which a human no is noted on.
	Asked       *decision.Decision `json:"asked,omitempty"`
	AskingRunID int64              `json:"asking_run_id,omitempty"`
	Body        string             `json:"body,omitempty"` // repost: the comment, literal
	// AnswerText and After are of a push_recover: the user's answer, and the after: command of the Vraag.
	AnswerText string `json:"answer_text,omitempty"`
	After      string `json:"after,omitempty"`
	Lane       string `json:"lane,omitempty"` // push_recover: the lane field of the Vraag
	// Step is the red step of the pusher's Vraag, QuestionURL the Vraag the answer belongs to,
	// Braked the defer word of the brake that is closed ("pause" or the usage text), "" when open.
	Step        string `json:"step,omitempty"`
	QuestionURL string `json:"question_url,omitempty"`
	Braked      string `json:"braked,omitempty"`
	// Blocked marks the return of rule 13 while a blocker is active (settleUnstartedFixPR): its
	// label is blocked_issue, whatever Reason says (ReturnLabelKey).
	Blocked bool `json:"blocked,omitempty"`
	// Schedule and Slot (YYYYMMDDTHHMM) name the scheduled run of a scheduled start, or of its
	// defer; Issue is 0 then. Tools, Instructions and Verdict (scheduled.Record JSON) are its
	// launch.
	Schedule     string   `json:"schedule,omitempty"`
	Slot         string   `json:"slot,omitempty"`
	Tools        []string `json:"tools,omitempty"`
	Instructions string   `json:"instructions,omitempty"`
	Verdict      string   `json:"verdict,omitempty"`
	// EventRef and EventAt are the human question a question close or an answer stands for: the
	// comment id of the 🤖 Vraag, and the created_at of the Vraag (close) or of the answer (a start,
	// resume, push or push_recover on an answer: or pushanswer: key, whose CommentID is the answer).
	// apply stores them as a trajectory event; empty on every other action.
	EventRef string `json:"event_ref,omitzero"`
	// Scores is of a resume on a human answer (#877): the kind the 🤖 Vraag's header names and the
	// labels of each sub-question the answer names, which apply writes as question scores after
	// the claim. nil when the header names no single kind or the answer names no sub-question.
	Scores  *AnswerScores `json:"scores,omitempty"`
	EventAt time.Time     `json:"event_at,omitzero"`
	// Detail, RunReturn and TranscriptURL are of a return from the run outcomes
	// (runCtx.returned): the parts of the detail block (apply renders them with the git stand),
	// whether it is the return of a run with a session, and the link to its transcript with the
	// session filled in.
	Detail        Detail `json:"detail,omitzero"`
	RunReturn     bool   `json:"run_return,omitempty"`
	TranscriptURL string `json:"transcript_url,omitempty"`
	// TranscriptNone marks a return of a run on a node that has no transcript template.
	TranscriptNone bool `json:"transcript_none,omitempty"`
	// Cause is of a fix-pr start (and its resume): what made the PR red, as a headings key or
	// "<key>: <argument>"; apply stores it on the run.
	Cause string `json:"cause,omitempty"`
	// AwaitInvestigation marks a return whose 🤖 Returned meets spec §B1 (issueCtx.investigable):
	// apply posts it and closes the run, but sets no label and no board status. The investigation
	// run the next tick starts (investigate) decides who gets the issue.
	AwaitInvestigation bool `json:"await_investigation,omitempty"`
	// Label is the blocking label key a finish_investigated sets: needs_action or needs_session.
	Label string `json:"label,omitempty"`
	// PermissionPrompt is of the close of a run stopped on its first permission prompt for a missing
	// path (permissionStop): the resume prompt apply keeps on the closed row (runs.ReleasePermission),
	// from which the next tick resumes the session (permissionResume).
	PermissionPrompt string `json:"permission_prompt,omitempty"`
	// PermissionTool and PermissionPath are of a permission_decide: the tool and the path (as the
	// tool named it) of the prompt the judge decides on.
	PermissionTool string `json:"permission_tool,omitempty"`
	PermissionPath string `json:"permission_path,omitempty"`
	// PermissionDecision and AllowRule are of the close apply makes of a permission_decide: the
	// decision key it spent and, for allow, the rule the next tick resumes the session with. Both
	// ride on the closed row (runs.ReleasePermissionAs); apply sets them, never Decide.
	PermissionDecision string `json:"permission_decision,omitempty"`
	AllowRule          string `json:"allow_rule,omitempty"`
	// Allow are the allow rules of a launch (workplace.LaunchSpec.Allow): the one rule of a resume
	// after an allow decision (permissionResume), nil for every other launch.
	Allow []string `json:"allow,omitempty"`
	// CleanStatus marks a merge in label mode of a PR that closes the issue: apply removes the
	// status label after the merge. A PR that does not close it (Refs #N) leaves the label, so the
	// open issue stays in Controller for its close-issue run.
	CleanStatus bool `json:"clean_status,omitempty"`
	// Brainstorm marks a start or resume of a brainstorm run without a human (design point): its
	// instructions are run.md followed by brainstorm_headless.md (WriteBrainstormInstructions).
	Brainstorm bool `json:"brainstorm,omitempty"`
	// AutoKind is the kind of the automatic PR a merge_auto or auto_pr_question is about
	// (decision.ClassifyPR); apply stores it with the decision in pr_decisions.
	AutoKind decision.PRKind `json:"auto_kind,omitempty"`
	// Log, Reruns and Fixes are of a ci_rerun_judge: what the judge reads (CIRerunInput). The log may
	// hold secrets, so it is never written out.
	Log    string   `json:"-"`
	Reruns []string `json:"reruns,omitempty"`
	Fixes  []string `json:"fixes,omitempty"`
	// Note is of a ci-rerun Question or 🤖 Decision: the prose it shows, literal; "" shows none.
	Note string `json:"note,omitempty"`
}

// Decide is the pure decision of one tick: per repo, per item, first the orphan rule, then
// the settlement of the item's open runs, then the 🚀 repair, then at most one start,
// resume, park or hold (a fix-pr start, else next), or for an item in On hold at most one
// unpark; per repo also the markers that will never resume. After the brake, a run closed for
// a fix-pr start whose start the brake deferred or dropped stays open, so the start waits like
// any other; one for which no start was planned (an active blocker) is handed back with the
// cause of its fix-pr start (PR red, a merge conflict, a failed merge or an open roborev
// review). The result is ordered: the actions without a start or resume (park, hold, unpark
// and merge among them) by repo and issue, then the defers, then the starts and resumes by
// Priority band (PriorityBand), prio weight high to low, trigger time, repo and issue.
func Decide(in Input) []Action {
	var ps []planned
	for _, repo := range in.Repos {
		repo.orderClaim = claimOpenMerge(repo)
		for _, it := range repo.Snapshot.Items {
			ps = append(ps, decideIssue(in, repo, it)...)
		}
		for _, a := range dropMarkers(repo) {
			ps = append(ps, planned{Action: a})
		}
		ps = append(ps, decideScheduled(in, repo)...)
		ps = append(ps, decideAutoPRs(in, repo)...)
		ps = append(ps, decideStatusCleanup(repo)...)
		ps = append(ps, decideAdopt(in, repo)...)
	}
	slices.SortStableFunc(ps, comparePlanned)
	wanted := fixPRStarts(ps)
	for _, p := range ps {
		if p.fixDeferred {
			wanted[issueKey{p.Repo, p.Issue}] = true
		}
	}
	ps = holdSensitiveRefs(in.Repos, ps)
	if in.Brake != nil {
		ps = in.Brake.apply(ps)
	}
	ps = settleUnstartedFixPR(ps, wanted)
	slices.SortStableFunc(ps, comparePlanned)
	out := make([]Action, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.Action)
	}
	return out
}

// issueKey names one issue of one repo.
type issueKey struct {
	repo  string
	issue int
}

// fixPRStarts is the set of issues ps holds a start for that replaces a run settle closed: a
// fix-pr start, or the merge pusher of a PR with a pushed SHA.
func fixPRStarts(ps []planned) map[issueKey]bool {
	started := map[issueKey]bool{}
	for _, p := range ps {
		if p.Kind == KindStart && p.Trigger == triggerFixPR || p.Kind == KindPush && p.Trigger == triggerMerge {
			started[issueKey{p.Repo, p.Issue}] = true
		}
	}
	return started
}

// handsOver reports whether the close in p is a handoff to a start in the same tick: a fix-pr
// start (fixpr: key) or the merge pusher (merge: key).
func handsOver(p planned) bool {
	return p.Kind == KindClose && p.Outcome == runs.Handoff &&
		(strings.HasPrefix(p.ReasonArg, triggerFixPR+":") || strings.HasPrefix(p.ReasonArg, triggerMerge+":"))
}

// HandsToPusher reports whether a is the close of a run that hands its PR to the merge pusher
// planned in the same decide (mergeByPusher): without that KindPush the close must not apply.
func HandsToPusher(a Action) bool {
	return a.Kind == KindClose && a.Outcome == runs.Handoff && strings.HasPrefix(a.ReasonArg, triggerMerge+":")
}

// settleUnstartedFixPR decides every run settle closed for a fix-pr start (a handoff close whose
// ReasonArg is the fixpr: key) when ps holds no fix-pr start for its issue after the brake.
// wanted is the set of issues decideIssue planned a start for, before the brake. When the brake
// deferred or dropped that start, the close is dropped: the run stays open and the next tick
// finds the PR's cause again, as a start of any other trigger waits as a defer. When decideIssue
// planned none (an active blocker), the run closes as Returned with its own session and the
// cause of the fix-pr start (fixReason; "PR red" for a close that carries none): a handoff
// without a start would leave the issue silent on a PR that needs work. The gates that stay
// (ceiling, spent SHA, foreign PR) are Returned by settle itself and not handled here.
func settleUnstartedFixPR(ps []planned, wanted map[issueKey]bool) []planned {
	started := fixPRStarts(ps)
	out := ps[:0:0]
	for _, p := range ps {
		key := issueKey{p.Repo, p.Issue}
		if !handsOver(p) || started[key] {
			out = append(out, p)
			continue
		}
		if wanted[key] {
			continue
		}
		a := p.Action
		a.Kind, a.Reason, a.Outcome, a.ReasonArg = KindReturn, cmp.Or(p.fixReason, "reason_pr_red"), "", p.fixReasonArg
		a.Blocked = p.fixBlocked
		out = append(out, planned{Action: a})
	}
	return out
}

// ReturnLabelKey is the blocking label key a 🤖 Returned with reason (a headings key) sets on
// the issue it gives back: blocked_issue for the return of rule 13 while a blocker is active
// (blocked), needs_session for a handoff that wants a brainstorm or an interactive skill, and needs_action for every other reason, a passing one included.
func ReturnLabelKey(reason string, blocked bool) string {
	switch {
	case blocked:
		return "blocked_issue"
	case reason == "reason_needs_brainstorm", reason == "reason_interactive":
		return "needs_session"
	}
	return "needs_action"
}

// planned is an action with what orders it; band, weight and at count for a start or resume.
type planned struct {
	Action
	// band is the PriorityBand of the item; weight its prio weight, the higher the earlier.
	band   int
	weight float64
	at     time.Time
	// software: the run's profile is "software"; of a start or resume the run that comes, of a
	// close the run that closes.
	software bool
	// node is the node_id of the run; "" is self. Of a start or resume the node the run goes to,
	// of a close the node of the run that closes.
	node string
	// frees: the close frees the slot of its run in this tick (Brake.freed).
	frees bool
	// fixDeferred marks the defer of a fix-pr start whose placement deferred it: the start was
	// wanted, so the close of its run stays open.
	fixDeferred bool
	// holdsSlot: the run it continues already holds its slot, counted in the brake's InUse. A
	// usage resume of a parked run, or a fix-pr start on the node and profile of the run settle
	// closes in this tick.
	holdsSlot bool
	// reserve: the start must leave one slot free for milestone work (Brake.closed).
	reserve bool
	// fixReason and fixReasonArg are the cause of the fix-pr start a fix-pr close stands for.
	fixReason    string
	fixReasonArg string
	// fixBlocked: a blocker of the item is active, so a fix-pr close without a start goes back
	// as blocked (Action.Blocked).
	fixBlocked bool
}

// group places an action in the output: 0 without a start or resume (a park, hold or unpark
// too), 1 a defer, 2 a start, resume or scheduled start, and the judge of a Vraag, of the resume
// point or of the design point, which may start or resume a run.
func (p planned) group() int {
	switch p.Kind {
	case KindStart, KindResume, KindPush, KindScheduledStart, KindQuestionDecide, KindResumeDecide:
		return 2
	case KindDesignDecide:
		// The ceiling's human Decision only gives back; every other design_decide may start a run.
		if p.Decision != nil && p.Decision.Answer == decision.AnswerHuman {
			return 0
		}
		return 2
	case KindDefer:
		return 1
	}
	return 0
}

func comparePlanned(a, b planned) int {
	if c := cmp.Compare(a.group(), b.group()); c != 0 {
		return c
	}
	if a.group() == 2 {
		// A scheduled start goes before the issue starts and resumes (spec §2): it comes at most
		// once a period, and a full queue would otherwise hold it back for good.
		if c := -cmpBool(a.Kind == KindScheduledStart, b.Kind == KindScheduledStart); c != 0 {
			return c
		}
		if c := cmp.Compare(a.band, b.band); c != 0 {
			return c
		}
		if c := -cmp.Compare(a.weight, b.weight); c != 0 {
			return c
		}
		if c := a.at.Compare(b.at); c != 0 {
			return c
		}
	}
	// The adopt judge comes last of its repo, after every scheduled finish.
	return cmp.Or(strings.Compare(a.Repo, b.Repo), cmpBool(a.Kind == KindAdoptDecide, b.Kind == KindAdoptDecide), cmp.Compare(a.Issue, b.Issue), strings.Compare(a.Schedule, b.Schedule))
}

// cmpBool orders false before true.
func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	}
	return 1
}

// freesSlot reports whether a close frees the slot of its run in this tick: whether the next tick
// no longer counts the run (spec "Welke sluiting"). A parked run stays counted until its usage
// resume, a merge GitHub refuses leaves the run open, and a return without a run closes none.
// The fix-pr close of rule 13 frees nothing either; decideIssue leaves that out. A todo is no
// close and frees nothing.
func freesSlot(a Action) bool {
	switch a.Kind {
	case KindClose:
		return a.Outcome != runs.Parked
	case KindReturn, KindHandsQuestion, KindFinishInvestigated, KindDecisionQuestion, KindRerunJob:
		return a.RunID != 0
	case KindDone, KindPermissionDecide:
		// A permission_decide closes its run whatever the verdict: as returned for allow, as the
		// question for human.
		return true
	}
	return false
}

// decideIssue gives the actions of one item. The start rules run only for an open issue in
// Controller whose open runs all close in this tick, and not when the orphan rule hands the
// issue back: a start next to that Returned would contradict it. The same holds for the
// unpark rule of an open issue in On hold. A To do item without an open run gets only the unpark
// rule: a human who picked it up and put it back owns it, so neither orphan nor repair touches
// it. A To do item with an open run gets the run rules only; its unpark waits for the tick after
// the run closed. When settle closed a run for a fix-pr start and no
// blocker is active, that start is the item's one start in this tick and next does not run;
// with an active blocker Decide hands the run back (settleUnstartedFixPR).
func decideIssue(in Input, repo RepoInput, it Item) []planned {
	hs := headers(it)
	base := Action{Repo: repo.Snapshot.Repo, Issue: it.Issue, Language: repo.Language}
	c := issueCtx{repo: repo, it: it, hs: hs, base: base, now: in.Now, night: in.Night, profileNodes: in.ProfileNodes, weekReset: in.Brake.weekReset()}
	return c.markBrainstorm(c.awaitInvestigation(c.rules(in)))
}

// rules gives the actions of one item before awaitInvestigation marks its returns (decideIssue).
func (c issueCtx) rules(in Input) []planned {
	repo, it, hs, base := c.repo, c.it, c.hs, c.base
	if it.Status == statusToDo && !hasOpenRun(repo.History, it.Issue) {
		return c.toDoRule()
	}
	var out []planned
	a, orphaned := orphan(repo.History, hs, base)
	if orphaned && (it.Status != statusController || !c.hasExternal()) {
		// On Controller blocked_external holds this return too (waitRule): it would move the issue
		// to To do and replace the label. The next evaluation without the label gives it.
		out = append(out, planned{Action: a})
	}
	free := !orphaned
	out, closedAll, fix, fixRow := c.settleOpenRuns(in, out)
	free = free && closedAll
	for _, a := range repair(repo.History, it, base) {
		out = append(out, planned{Action: a})
	}
	if !free || it.State != "OPEN" {
		return out
	}
	switch it.Status {
	case statusController:
		out = c.controllerRule(out, fix, fixRow)
	case statusOnHold:
		// The remnant of the old parking: unparked as before, never set again.
		if c.ownLegacyParked() && !c.active() {
			out = append(out, planned{Action: c.board(KindUnpark)})
		}
	}
	return out
}

// settleOpenRuns settles every open run row of the item and appends its actions to out. It
// reports whether all of them close, and the fix-pr start with the row it replaces.
func (c issueCtx) settleOpenRuns(in Input, out []planned) (_ []planned, closedAll bool, fix *fixPRStart, fixRow runs.Row) {
	closedAll = true
	for _, row := range c.repo.History {
		if !row.Open || row.Issue != c.it.Issue {
			continue
		}
		var closes bool
		var f *fixPRStart
		out, closes, f = c.settleRow(in, row, out)
		if closes && f != nil {
			fix, fixRow = f, row
		}
		closedAll = closedAll && closes
	}
	return out, closedAll, fix, fixRow
}

// settleRow settles one open run row (rule 14a repost, the done note, the close) and appends its
// actions to out. It reports whether the row closes and the fix-pr start the close stands for.
func (c issueCtx) settleRow(in Input, row runs.Row, out []planned) ([]planned, bool, *fixPRStart) {
	repo, it, hs, base := c.repo, c.it, c.hs, c.base
	a, closes, f := settle(in, repo, it, row, hs, base)
	switch a.Kind {
	case KindRepost, KindCIRerunJudge:
		// The run stays open, so the repost of rule 14a and the judge free nothing and the item
		// starts nothing.
		out = append(out, planned{Action: a})
		closes = false
	case "":
		closes = false // a hold, or no rule that holds
	}
	if !processless(row) && newRunCtx(in, repo, it, row, base).done() {
		// The session is Done: apply stores the done event, once per run. Also on the tick
		// that closes the run, the first that may see Done, and before the close, so the
		// event never lies after the run's end; a close the brake withdraws keeps it. A
		// push or decision row runs no session.
		nd := base
		nd.Kind, nd.RunID = KindNoteDone, row.ID
		out = append(out, planned{Action: nd})
	}
	if closes {
		// The close carries its run's node and profile, and frees its slot unless it is the
		// fix-pr close of rule 13, whose start inherits that slot (holdsSlot), or the close
		// of a push or decision row, which CountRun never counted.
		p := planned{Action: a, node: row.Node, software: row.Profile == ProfileSoftware}
		p.frees = f == nil && !processless(row) && freesSlot(a)
		if f != nil {
			p.fixReason, p.fixReasonArg = f.reason, f.arg
			p.fixBlocked = len(activeBlockers(it)) > 0
		}
		out = append(out, p)
	}
	// A rerun closes the run but opens the decision row that owns the issue next: no start comes
	// beside it.
	return out, closes && a.Kind != KindRerunJob, f
}

// controllerRule appends the start, merge or move of a free Controller item whose runs all close.
func (c issueCtx) controllerRule(out []planned, fix *fixPRStart, fixRow runs.Row) []planned {
	if fix != nil && fix.merge {
		// mergeReady already held the merge back for an active blocker.
		return append(out, c.mergePush(fix.pr, 1, c.now))
	}
	if c.needsHuman() {
		// A human owns the issue: no run starts, also no fix-pr start (settleUnstartedFixPR
		// then hands the closing run back). Without that return the issue only moves to To
		// do; its label stays. An open run never gets here: free is false for it.
		if fix == nil {
			out = append(out, planned{Action: c.board(KindToDo)})
		}
		return out
	}
	if out, done := c.waitRule(out, fix); done {
		return out
	}
	if fix != nil && !c.active() {
		return append(out, c.fixPRStartPlanned(fix, fixRow))
	}
	if slices.ContainsFunc(out, settlesTurn) {
		// A close of this tick gives the issue back already (a closed PR, rule 11, an
		// investigation's verdict) or asks a human (the decisions-change Question): next would
		// read the same turn again, and one PR must not give two Returneds in one tick.
		return out
	}
	if p, ok := c.next(); ok {
		out = append(out, p)
	}
	return out
}

// settlesTurn reports whether p gives the issue back or asks a human: a Returned, a hands or
// decisions-change Question, an investigation's verdict. A permission_decide is deliberately not
// one: only apply knows its verdict, and its allow keeps the issue in Controller, like the close of
// permissionStop. Its run row is still open in the history next reads, so no rule of next acts on
// the issue in this tick either way.
func settlesTurn(p planned) bool {
	switch p.Kind {
	case KindReturn, KindHandsQuestion, KindFinishInvestigated, KindDecisionQuestion:
		return true
	}
	return false
}

// fixPRStartPlanned is the fix-pr start that replaces fixRow, which closes in this tick.
func (c issueCtx) fixPRStartPlanned(fix *fixPRStart, fixRow runs.Row) planned {
	a := c.fresh(triggerFixPR, fix.key, cmdFixPR+" "+strconv.Itoa(fix.pr.Number), fix.pr.HeadRef)
	a.Reason, a.ReasonArg = fix.reason, fix.arg
	a.Cause = causeOf(fix.reason, fix.arg)
	// A fix-pr start whose run row is still open in history (fixRow) shows there as the
	// handoff that closes in this tick; a fixRow of another command drops out of the filter.
	a.Prompt = c.fixPRPrompt(a.Command, a.Cause, earlierFixPRRuns(c.repo.History, c.it.Issue, fix.pr.Number))
	p := c.planned(a, c.now)
	// The start replaces fixRow, which closes in this tick and still counts in the
	// brake: on its node and its profile the start takes no new slot. A push or decision
	// row counts for no slot, so its fix-pr start takes a new one.
	p.holdsSlot = p.Kind == KindStart && !processless(fixRow) && p.node == fixRow.Node &&
		p.software == (fixRow.Profile == ProfileSoftware)
	return p
}

// toDoRule is the one action of a To do item without an open run: the judge of the resume point
// after an investigation that asked for needs_session (resumeDecide), else the unpark of an item
// the tick parked (unparkToDo). A needs_session item reaches no other rule: controllerRule only
// moves a labelled Controller item to To do, and next never runs for it.
func (c issueCtx) toDoRule() []planned {
	if p, ok := c.resumeDecide(); ok {
		return []planned{p}
	}
	if p, ok := c.unparkToDo(); ok {
		return []planned{p}
	}
	return nil
}

// unparkToDo is the unpark of an open To do item a legacy tick parked (its last protocol
// comment is its own 🤖 Parked without `stays: controller`) once no blocker is active, with or without the blocked_issue
// label (the unblock lane may have taken it off already). An item with a needs_* or
// blocked_external label stays: a human holds it, and an unpark would flip it back and forth
// with the todo of a labelled Controller item.
func (c issueCtx) unparkToDo() (planned, bool) {
	if c.it.State != "OPEN" || heldByHuman(c.it.Labels, c.repo.Labels) || !c.ownLegacyParked() || c.active() {
		return planned{}, false
	}
	return planned{Action: c.board(KindUnpark)}, true
}

// hasOpenRun reports whether history has an open run of issue.
func hasOpenRun(history []runs.Row, issue int) bool {
	return slices.ContainsFunc(history, func(row runs.Row) bool { return row.Open && row.Issue == issue })
}

// heldByHuman reports whether labels hold a needs_* or the blocked_external label of l: a human
// owns such an issue, so the tick neither unparks it nor reads it as parked.
func heldByHuman(labels []string, l repoconfig.Labels) bool {
	for _, name := range []string{l.NeedsSession, l.NeedsAction, l.BlockedExternal} {
		if name != "" && slices.Contains(labels, name) {
			return true
		}
	}
	return false
}

// needsHuman reports whether the item carries one of the needs_* labels of the repo.
func (c issueCtx) needsHuman() bool {
	return c.repo.Labels.NeedsName(c.it.Labels) != ""
}

// parsed is a protocol comment with its header and its time.
type parsed struct {
	Comment Comment
	Header  protocol.Header
	Time    time.Time
}

// headers returns the protocol comments of it, oldest first as the snapshot keeps them. An
// unreadable CreatedAt is the zero time.
func headers(it Item) []parsed {
	var out []parsed
	for _, c := range it.Comments {
		h, ok := protocol.ParseHeader(c.Body)
		if !ok {
			continue
		}
		out = append(out, parsed{Comment: c, Header: h, Time: parseTime(c.CreatedAt)})
	}
	return out
}

// parseTime reads an RFC 3339 time; an unreadable one is the zero time.
func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// orphan returns a return with reason_state_lost when the last protocol comment (Rebased
// does not count) is a Started or Resumed whose session no run in the history has: the
// database lost the run. A row without a session makes no session known.
func orphan(history []runs.Row, hs []parsed, base Action) (Action, bool) {
	var last *parsed
	for i := range hs {
		if hs[i].Header.Kind != protocol.KindRebased {
			last = &hs[i]
		}
	}
	if last == nil || (last.Header.Kind != protocol.KindStarted && last.Header.Kind != protocol.KindResumed) {
		return Action{}, false
	}
	for _, row := range history {
		if row.SessionID != "" && row.SessionID == last.Header.Session {
			return Action{}, false
		}
	}
	a := base
	a.Kind, a.Reason, a.SessionID = KindReturn, "reason_state_lost", last.Header.Session
	return a, true
}

// settle decides whether the open run row ends in this tick: the first rule of the run-outcome
// table that holds wins. Only comments from row's start on count; a Done, Question or Returned
// also needs row's session, a Handoff carries none. A push row has no session: the pusher's Vraag
// (pusherQuestion) is its Question, and a Returned without a session its Returned, which closes the
// row without touching a workplace (finishReturn gives the issue back). A Done closes, then a
// Handoff that does not end the chain, then a Question, then the push row's Returned, then the
// run's own Returned (posted by an earlier tick whose stop failed); after those the measurement rules of runCtx.outcome. Every action it
// returns closes row, except a KindRepost (rule 14a), a KindCIRerunJudge and the zero Action, which
// holds the row open without an action (holdForRerun): settleRow keeps the row open for those.
// The third result, only from fixPR, is the fix-pr start the close stands
// for; settle starts nothing itself. An investigation run (trigger investigate) skips all of that
// but its own Returned: it closes by investigateOutcome.
func settle(in Input, repo RepoInput, it Item, row runs.Row, hs []parsed, base Action) (Action, bool, *fixPRStart) {
	sc := scanRun(repo, row, hs)
	c := newRunCtx(in, repo, it, row, base)
	c.handoff = sc.handoff != nil
	if row.Trigger == triggerInvestigate {
		// An investigation run has its own close (spec §B3): before the Handoff rule below, which
		// would close it without the measure.
		if sc.returned {
			return c.closedReturned(), true, nil
		}
		c.investigated = sc.investigated
		a, ok := c.investigateOutcome()
		return a, ok, nil
	}
	switch {
	case sc.done:
		return c.closed(runs.Done), true, nil
	case sc.handoff != nil && !endsChain(repo, it.Issue, sc.handoff.Header):
		return c.closed(runs.Handoff), true, nil
	case sc.question:
		a := c.closed(runs.Question)
		a.EventRef, a.EventAt = strconv.FormatInt(sc.asked.Comment.ID, 10), sc.asked.Time
		return a, true, nil
	case sc.repaired:
		return c.closed(runs.Handoff), true, nil
	case sc.pushReturned:
		return c.closed(runs.Returned), true, nil
	case sc.returned:
		return c.closedReturned(), true, nil
	}
	return c.outcome()
}

// runScan is what the protocol comments from the start of one run row say (settle).
type runScan struct {
	done, question, returned, pushReturned, repaired bool
	handoff, asked, investigated                     *parsed
}

// scanRun reads the protocol comments hs from the start of row on.
func scanRun(repo RepoInput, row runs.Row, hs []parsed) runScan {
	var sc runScan
	for i, p := range hs {
		if p.Time.Before(row.StartedAt) {
			continue
		}
		ofRun := p.Header.Session != "" && p.Header.Session == row.SessionID
		switch p.Header.Kind {
		case protocol.KindDone:
			sc.done = sc.done || ofRun
		case protocol.KindQuestion:
			sc.noteQuestion(row, p, ofRun, &hs[i])
		case protocol.KindReturned:
			sc.returned = sc.returned || ofRun
			// A push row has no session; the pusher's own Returned carries none either.
			sc.pushReturned = sc.pushReturned || isPush(row) && p.Header.Session == ""
		case protocol.KindRepair:
			// The pusher's own Herstel: no session, and only the token's own login counts.
			sc.repaired = sc.repaired || isPush(row) && pusherRepair(p.Header) && p.Comment.Author == repo.Snapshot.TokenLogin
		case protocol.KindHandoff:
			sc.handoff = &hs[i]
		case protocol.KindInvestigated:
			if ofRun && sc.investigated == nil {
				sc.investigated = &hs[i]
			}
		}
	}
	return sc
}

// noteQuestion records a Question comment p (at) of row.
func (sc *runScan) noteQuestion(row runs.Row, p parsed, ofRun bool, at *parsed) {
	// A push row has no session; the pusher's own Vraag carries none and a sha.
	if ofRun || isPush(row) && pusherQuestion(p.Header) {
		sc.question = true
		if sc.asked == nil {
			sc.asked = at
		}
	}
}

// closedReturned closes a run on its own Returned, which an earlier tick posted when its stop or
// close failed: a run the workplace never adopted is forgotten, any other stopped.
func (c runCtx) closedReturned() Action {
	a := c.closed(runs.Returned)
	if c.open.WorkplaceSession == "" {
		a.Discard = true
	} else {
		// A gone workspace has no session to stop: Stop would fail every tick.
		a.Stop = !c.done() && !c.state.Gone
	}
	return a
}

// fixPRStart is the fix-pr start settle hands to decideIssue: the own PR, its trigger key, and
// the cause as a headings key with its literal argument.
type fixPRStart struct {
	pr               forge.PR
	key, reason, arg string
	// merge marks the start of the merge pusher for pr instead of a fix-pr start.
	merge bool
}

// runCtx is what the measurement rules of one open run read.
type runCtx struct {
	in       Input
	it       Item
	row      runs.Row
	base     Action
	open     runs.OpenRun // the snapshot's open run of row; zero when it has none
	state    RunState
	measured bool // the run is in RepoInput.Runs
	stand    workplace.Stand
	hasStand bool
	handoff  bool // a Handoff stands from row's start on
	// investigated is the first 🤖 Investigated of row's session from its start on, nil when none:
	// only settle sets it, for an investigation run.
	investigated *parsed
	markers      []park.Marker // the repo's resume markers
	unreadable   []string      // sessions with a marker file that does not read
	history      []runs.Row    // the repo's runs, open and closed
	trunk        string        // the repo's default branch
	// pushTimeout is RepoInput.PushTimeout: how long a push row may stay open before it pushed.
	pushTimeout time.Duration
	// workflowPush is RepoInput.WorkflowPush: the pusher, also the merge pusher, is configured.
	workflowPush bool
	// decisionsDown is RepoInput.DecisionsErr set: [decisions] could not be read this tick.
	decisionsDown bool
	// labelStatus is RepoInput.LabelStatus: the status of the repo is a label.
	labelStatus bool
	// deciders is RepoInput.Deciders: a point it does not name keeps its rule.
	deciders map[string]decision.DeciderKind
	// orderClaim is the PR that claimed this tick's one merge of a PR that touches [merge]
	// ordered_paths (0 when none did); shared by every run of the repo in one Decide.
	orderClaim *int
}

func newRunCtx(in Input, repo RepoInput, it Item, row runs.Row, base Action) runCtx {
	c := runCtx{in: in, it: it, row: row, base: base, markers: repo.Markers, unreadable: repo.Unreadable, history: repo.History,
		trunk: repo.DefaultBranch, pushTimeout: repo.PushTimeout, workflowPush: repo.WorkflowPush, labelStatus: repo.LabelStatus,
		decisionsDown: repo.DecisionsErr != "", deciders: repo.Deciders, orderClaim: repo.orderClaim}
	for _, o := range repo.Snapshot.OpenRuns {
		if o.ID == row.ID {
			c.open = o
		}
	}
	c.state, c.measured = repo.Runs[row.ID]
	c.stand, c.hasStand = repo.Stands[row.ID]
	return c
}

// outcome returns the action of the first measurement rule that holds, in the order of the
// run-outcome table, with the fix-pr start of fixPR. A Done run with a green own PR merges it
// (mergeReady) before green, which only settles a run without an open own PR; an own PR that
// mergeReady holds back stays open, or reaches fixPR when it has a cause.
func (c runCtx) outcome() (Action, bool, *fixPRStart) {
	if isPush(c.row) {
		return c.pushOutcome()
	}
	if isDecisionRow(c.row) {
		return c.decisionOutcome()
	}
	rules := []func() (Action, bool, *fixPRStart){
		noStart(c.parked), noStart(c.merged), noStart(c.closedIssue), c.mergeReady, noStart(c.green),
		noStart(c.gone), noStart(c.unknownCommand), noStart(c.didNothing), noStart(c.prClosed), noStart(c.prDraft),
		c.fixPR, noStart(c.endNoPR), noStart(c.sensitiveRefs), noStart(c.postFailed), noStart(c.markerUnreadable), noStart(c.noHandoff), noStart(c.uncertain),
		noStart(c.unitGone), noStart(c.permission), noStart(c.silent), noStart(c.silentForge), noStart(c.timeout),
	}
	for _, rule := range rules {
		if a, ok, fix := rule(); ok {
			return a, true, fix
		}
	}
	return Action{}, false, nil
}

// pushOutcome is outcome for a push row, which runs no session and has no workplace or
// transcript: none of the rules that measure those hold for it. Before the pusher marked its push
// (PushedSHA), only the push timeout holds: the row goes back as "pusher did not respond". After
// it, the row owns the PR of its branch and only rules 6, 7 and 13 hold (merged, mergeReady,
// green, fixPR), plus pushedAlone for a pushed row without any PR. No action touches a session.
//
// Deliberate deviation from spec §2 (only rules 6, 7 and 13), by controller ruling in
// tasks 5 and 9: an issue closed by hand (closedIssue) and a PR closed unmerged (prClosed) also
// close the pushed row, as for any run, and a pushed row without any PR of its branch goes back at
// the push timeout (pushedAlone). Without them nothing ever closes it, and an issue with an open
// run is never dispatched again.
func (c runCtx) pushOutcome() (Action, bool, *fixPRStart) {
	if c.row.PushedSHA == "" {
		if _, _, _, ok := mergeRowKey(c.row.TriggerKey); ok {
			// The merge pusher's row: a PR merged from its start on is its merge, also when the
			// pusher died before it closed the row.
			if a, ok := c.merged(); ok {
				return a, true, nil
			}
		}
		// PushTimeout already fills in the default for tick; a RepoInput built by hand (a test, a
		// fixture) can still carry zero.
		if c.age() < cmp.Or(c.pushTimeout, hostconfig.DefaultPushTimeout) {
			return Action{}, false, nil
		}
		return c.returned("reason_pusher_silent", ""), true, nil
	}
	for _, rule := range []func() (Action, bool, *fixPRStart){
		noStart(c.merged), noStart(c.closedIssue), c.mergeReady, noStart(c.green), noStart(c.prClosed), c.fixPR,
		noStart(c.pushedAlone),
	} {
		if a, ok, fix := rule(); ok {
			a.Stop, a.End = false, false
			return a, true, fix
		}
	}
	return Action{}, false, nil
}

// pushedAlone hands back a push row that pushed but has no PR of its branch in any state at the
// push timeout: on the build route the pusher records the push before it posts the handoff, so
// this row is a handoff that never came (a failed post, a killed pusher). Without the rule it
// would stay open forever. On the fix-pr route the PR exists, so the rule never holds there.
func (c runCtx) pushedAlone() (Action, bool) {
	if slices.ContainsFunc(c.it.PRs, c.ownPR) {
		return Action{}, false
	}
	return c.returned("reason_pusher_no_handoff", c.row.PushedSHA),
		c.age() >= cmp.Or(c.pushTimeout, hostconfig.DefaultPushTimeout)
}

// isPush reports whether row is a push row: the workflow pusher, without a session.
func isPush(row runs.Row) bool { return row.Command == cmdPush }

// pusherQuestion reports whether h is a 🤖 Vraag of the pusher: without a session, with a sha.
func pusherQuestion(h protocol.Header) bool {
	return h.Kind == protocol.KindQuestion && h.Session == "" && h.Fields["sha"] != ""
}

// pusherRepair reports whether h is a 🤖 Herstel of the pusher: without a session.
func pusherRepair(h protocol.Header) bool {
	return h.Kind == protocol.KindRepair && h.Session == ""
}

// noStart lifts a measurement rule that never starts fix-pr into outcome's rule shape.
func noStart(rule func() (Action, bool)) func() (Action, bool, *fixPRStart) {
	return func() (Action, bool, *fixPRStart) {
		a, ok := rule()
		return a, ok, nil
	}
}

// done reports whether the run's session measured Done. A forge stand done is not Done while
// the transcript shows work after the Stop that set it: background work still running, for
// which claude ended its turn, or a turn claude took on the notification of such work (#270).
// The silence and runtime rules still hold for such a run.
func (c runCtx) done() bool {
	if processless(c.row) {
		// A push or decision row runs no session; pushOutcome reaches the rules that ask only
		// after the pusher pushed, when the row is done, and a decision row is done from its
		// claim on.
		return true
	}
	return c.hasStand && c.stand == workplace.Done && !workAfterStop(c.state.Transcript, c.state.TranscriptUnmeasurable)
}

// workAfterStop reports whether t shows work after the Stop that made forge report done:
// background work still running, or a turn on its notification. A nil t that the workplace could
// not measure (unmeasurable) counts as work after the Stop: it proves no end, so the run stays
// open until the silence or runtime rules decide (#514). A nil t without that flag (no
// transcripts at all, none yet) shows none. RunViews uses it too, so the page and the tick agree
// on done (#309).
func workAfterStop(t *workplace.Transcript, unmeasurable bool) bool {
	if t == nil {
		return unmeasurable
	}
	return t.Background > 0 || t.TurnOpen
}

// closed closes row with o. A run that ends as done, handoff or question is over, but its
// claude lives on in the workplace, also with a forge stand done: closed ends it, or a resume
// of its session fails at forge. A push or decision row has no claude to end.
func (c runCtx) closed(o runs.Outcome) Action {
	a := c.base
	a.Kind, a.RunID, a.Outcome = KindClose, c.row.ID, o
	a.End = !processless(c.row) && (o == runs.Done || o == runs.Handoff || o == runs.Question)
	return a
}

// returned hands the issue back and closes row; the session footer is row's, so a later tick
// recognises the Returned as the run's own. A row with a session is a RunReturn and gets its
// Detail parts from detailParts (last text, last tool and permission count only from row's start
// on: a resumed run shares its session and transcript with an earlier run). A read transcript adds
// its link as TranscriptURL: for a run on this host with the hub's template, for a run on a node
// with the template that node reported (an agentsview indexes only the volume of its own host).
func (c runCtx) returned(reason, arg string) Action {
	a := c.base
	a.Kind, a.RunID, a.SessionID, a.Reason, a.ReasonArg = KindReturn, c.row.ID, c.row.SessionID, reason, arg
	a.RunReturn = c.row.SessionID != ""
	if a.RunReturn {
		a.Detail = c.detailParts()
	}
	if c.state.Transcript != nil {
		a.TranscriptURL, a.TranscriptNone = c.transcriptLink()
	}
	return a
}

// transcriptLink is the link of a read transcript: of a run on this host the template of the
// hub, of a run on a node the template that node reported; none is true for a node run without
// one. An unsafe session gives no link.
func (c runCtx) transcriptLink() (link string, none bool) {
	tmpl := c.in.TranscriptURL
	if c.row.Node != "" {
		tmpl = c.in.NodeTranscriptURLs[c.row.Node]
		none = tmpl == ""
	}
	if tmpl == "" || !workplace.SafeSession.MatchString(c.row.SessionID) {
		return "", none
	}
	return strings.ReplaceAll(tmpl, "{session}", c.row.SessionID), false
}

// detailParts is the structured detail of a return of a run with a session: the last text and
// last tool of this run (not of an earlier run that shares the transcript), the permission prompt
// it waits on, and what could not be read. Every part is flattened and capped per field.
func (c runCtx) detailParts() Detail {
	d := Detail{Gone: c.state.Gone}
	t := c.state.Transcript
	if t == nil || c.state.TranscriptUnmeasurable {
		d.TextUnreadable = true
	} else {
		if t.LastText != "" && !t.LastTextAt.Before(c.row.StartedAt) {
			d.LastText = lastTextDetail(t.LastText)
		}
		if t.LastTool != "" && !t.LastToolAt.Before(c.row.StartedAt) {
			d.LastTool = oneLine(t.LastTool, detailFieldRunes)
		}
	}
	if p := c.state.Permission; p != nil && !p.At.Before(c.row.StartedAt) {
		d.Permission = oneLine(p.Tool+" — "+p.Path, detailFieldRunes)
	}
	return d
}

// handsQuestion asks a human for one action instead of handing the issue back: the open run (if
// any) closes as a question. With restart "" the session of the run is resumable and stands in
// the Question; else restart is the trigger key that begins again, and the Question carries no
// session.
func (c runCtx) handsQuestion(reason, arg, restart string) Action {
	a := c.base
	a.Kind, a.RunID, a.Reason, a.ReasonArg, a.Restart = KindHandsQuestion, c.row.ID, reason, arg, restart
	if restart == "" {
		a.SessionID = c.row.SessionID
	}
	return a
}

func (c runCtx) parked() (Action, bool) {
	return c.closed(runs.Parked), parkedRun(c.markers, c.row)
}

// parkedRun reports whether the usage guard parked row: a marker of row's session written
// at or after row's start. An older marker belongs to an earlier parking: a resume reuses the
// session, and its row must not close on the marker the resume answered.
func parkedRun(markers []park.Marker, row runs.Row) bool {
	for _, m := range markers {
		created, _ := m.Created()
		if row.SessionID != "" && m.SessionID == row.SessionID && !created.Before(row.StartedAt) {
			return true
		}
	}
	return false
}

// endedInRun reports whether pr merged or closed from the run's start on: a PR of an earlier
// run does not count.
func (c runCtx) endedInRun(pr forge.PR) bool {
	switch pr.State {
	case "MERGED":
		return !pr.MergedAt.Before(c.row.StartedAt)
	case "CLOSED":
		return !pr.ClosedAt.Before(c.row.StartedAt)
	}
	return false
}

// anyPR reports whether a PR that counts for the run satisfies f: an open one, or one that
// ended in the run.
func (c runCtx) anyPR(f func(forge.PR) bool) bool {
	for _, pr := range c.it.PRs {
		if (pr.State == "OPEN" || c.endedInRun(pr)) && f(pr) {
			return true
		}
	}
	return false
}

func (c runCtx) merged() (Action, bool) {
	return c.closed(runs.Done), c.anyPR(func(pr forge.PR) bool { return pr.State == "MERGED" })
}

// closedIssue closes a run whose session is Done on an issue that is closed: a close-check run
// that closed the issue leaves no Handoff, Question or PR of its own.
func (c runCtx) closedIssue() (Action, bool) {
	return c.closed(runs.Done), c.done() && c.it.State == "CLOSED"
}

// mergeReady merges the run's own open PR when it is ready: the run is Done; the PR is no
// draft, mergeable, green, without an open roborev review, and not refused before on this
// head; the item is in Controller, the brake is not paused, and no blocker is active. The merge
// ends the run as done; apply does the merge. A PR the workflow pusher pushed to (PushedSHA of
// the PR, or of the push row that owns it) merges through the merge pusher instead
// (mergeByPusher), whichever run owns it. A PR that widens [decisions] merges by neither route
// until a human said yes to it on its head (decisionsWait); one whose widening the tick could not
// measure waits a tick, with the run open (wideningGate).
func (c runCtx) mergeReady() (Action, bool, *fixPRStart) {
	pr, ok := c.ownOpenPR()
	if !ok || !c.mergeable(pr) {
		return Action{}, false, nil
	}
	switch c.wideningGate(pr) {
	case gateHold:
		return Action{}, false, nil
	case gateAsk:
		return c.decisionsWait(pr)
	}
	if a, ok, fix, stop := c.mergeDecided(pr); stop {
		return a, ok, fix
	}
	// A push row that recorded its push routes there too when its push note never reached the
	// issue: the comment is then missing, the row's PushedSHA is not.
	if pr.PushedSHA != "" || isPush(c.row) && c.row.PushedSHA != "" {
		return c.mergeByPusherUnlessDown(pr)
	}
	a := c.base
	a.Kind, a.RunID, a.SessionID, a.PR, a.HeadSHA, a.PRURL, a.End =
		KindMerge, c.row.ID, c.row.SessionID, pr.Number, pr.HeadSHA, pr.URL, true
	a.CleanStatus = c.labelStatus && pr.Closes
	return a, true, nil
}

// mergeDecided is the last gate of mergeReady: the order claim, then the decision point merge. stop
// is true when mergeReady returns a, ok, fix as they are: nothing, or the Question a human decider
// is asked (mergeDeciderGate).
func (c runCtx) mergeDecided(pr forge.PR) (a Action, ok bool, fix *fixPRStart, stop bool) {
	if !c.orderClaimed(pr) {
		return Action{}, false, nil, true
	}
	switch c.mergeDeciderGate(pr) {
	case gateHold:
		return Action{}, false, nil, true
	case gateAsk:
		a, ok, fix = c.askPoint(decision.PointMerge, pr)
		return a, ok, fix, true
	}
	return Action{}, false, nil, false
}

// orderClaimed reports whether pr may merge in this tick as far as [merge] ordered_paths goes
// (orderGate), for the run.
func (c runCtx) orderClaimed(pr forge.PR) bool { return orderGate(c.orderClaim, pr) }

// orderGate reports whether pr may merge in this tick as far as [merge] ordered_paths goes: a PR
// the tick could not measure, or one that is behind on those paths (fixCause starts a fix-pr run
// for it), does not; of the PRs that touch them, one merges per tick: claim holds its number,
// primed with a merge pusher that is still open (claimOpenMerge). Every route that merges asks it:
// the plain merge, the merge pusher, the merge after a human yes or a restart, a scheduled merge.
func orderGate(claim *int, pr forge.PR) bool {
	switch {
	case pr.OrderUnknown || len(pr.OrderBehind) > 0:
		return false
	case !pr.OrderTouch || claim == nil:
		return true
	case *claim != 0 && *claim != pr.Number:
		return false
	}
	*claim = pr.Number
	return true
}

// claimOpenMerge is the claim of a repo at the start of Decide: the PR of a merge pusher row that
// is still open, when that PR touches [merge] ordered_paths. The pusher runs as a process of its
// own, so its merge may land after this tick; until then no other such PR may merge.
func claimOpenMerge(repo RepoInput) *int {
	claim := new(int)
	for _, row := range repo.History {
		if n, ok := openMergePR(row); ok && touchesOrdered(repo.Snapshot.Items, n) {
			*claim = n
		}
	}
	return claim
}

// openMergePR is the PR of row when row is a merge pusher row that is still open.
func openMergePR(row runs.Row) (int, bool) {
	if !row.Open || !isPush(row) {
		return 0, false
	}
	n, _, _, ok := mergeRowKey(row.TriggerKey)
	return n, ok
}

// touchesOrdered reports whether PR n is open in items and touches [merge] ordered_paths.
func touchesOrdered(items []Item, n int) bool {
	return slices.ContainsFunc(items, func(it Item) bool {
		return slices.ContainsFunc(it.PRs, func(pr forge.PR) bool { return pr.Number == n && prOpen(pr) && pr.OrderTouch })
	})
}

// mergeable reports whether the run may merge its own open pr now: the run is Done; the PR is no
// draft, mergeable, green, without an open roborev review, and not refused before on this head;
// the item is in Controller and no merge is held (mergeHeld).
func (c runCtx) mergeable(pr forge.PR) bool {
	return c.done() && !pr.Draft && pr.Mergeable == "MERGEABLE" && pr.Checks == "SUCCESS" &&
		pr.Roborev != forge.RoborevOpen && c.row.MergeSHA != pr.HeadSHA && c.it.Status == statusController && !c.mergeHeld()
}

// mergeHeld reports whether the tick holds every merge of the run back: the brake is paused, a
// blocker is active, or the item is a dependabot-repair issue (noMerge).
func (c runCtx) mergeHeld() bool {
	return c.in.Brake != nil && c.in.Brake.Paused || len(activeBlockers(c.it)) > 0 || c.noMerge()
}

// mergeByPusher hands the merge of pr to the merge pusher, which merges with the workflow token
// after its own checks; tick never reads that token, and decide looks at no file or ancestry. The
// run closes as a handoff to the merge key, as for a fix-pr start: the pusher's row then owns the
// PR. A merge key a run already spent (the pusher refused this head) hands the issue back, and so
// does a pusher that is off: the run token cannot merge a workflow change.
func (c runCtx) mergeByPusher(pr forge.PR) (Action, bool, *fixPRStart) {
	key := mergeKey(pr.Number, pr.HeadSHA)
	switch {
	case !c.workflowPush:
		return c.handsQuestion("reason_pusher_off", "", key), true, nil
	case spentKey(c.history, key):
		return c.returned("reason_merge_failed", key), true, nil
	}
	a := c.closed(runs.Handoff)
	a.ReasonArg, a.SessionID = key, c.row.SessionID
	return a, true, &fixPRStart{pr: pr, key: key, merge: true}
}

// mergeByPusherUnlessDown is mergeByPusher, or no merge at all while [decisions] cannot be read:
// the run stays open and the next tick asks again. The gate sits before the handoff close, which
// without its KindPush would be turned into reason_pr_red (settleUnstartedFixPR).
func (c runCtx) mergeByPusherUnlessDown(pr forge.PR) (Action, bool, *fixPRStart) {
	if c.decisionsDown {
		return Action{}, false, nil
	}
	return c.mergeByPusher(pr)
}

// mergeKey is the trigger key of the merge pusher: one per PR and head, so a head the pusher
// refused never starts it twice. pusher.MergeKey is the same.
func mergeKey(pr int, head string) string {
	return triggerMerge + ":" + strconv.Itoa(pr) + ":" + head
}

// ownOpenPR returns the first open PR, by number, that is the run's own (ownPR).
func (c runCtx) ownOpenPR() (forge.PR, bool) {
	i := slices.IndexFunc(c.it.PRs, func(pr forge.PR) bool { return prOpen(pr) && c.ownPR(pr) })
	if i < 0 {
		return forge.PR{}, false
	}
	return c.it.PRs[i], true
}

// green settles a Done run with a green PR that is not its own: the controller merges only its
// own PR (mergeReady), so a run with an open own PR never ends here. The own PR of an issue the
// tick merges nothing of (noMerge) counts as not its own: the run ends done and a human merges.
func (c runCtx) green() (Action, bool) {
	pr, green := greenPR(c.it.PRs)
	if _, own := c.ownOpenPR(); own && !c.noMerge() || !green || !c.done() {
		return Action{}, false
	}
	a := c.base
	a.Kind, a.RunID, a.SessionID, a.PRURL, a.End = KindDone, c.row.ID, c.row.SessionID, pr.URL, true
	return a, true
}

func (c runCtx) gone() (Action, bool) {
	return c.returned("reason_workplace_gone", ""), c.state.Gone
}

// unknownCommand closes a run whose session failed to start on its command; the retry rule
// starts it again or hands the issue back with the cause.
func (c runCtx) unknownCommand() (Action, bool) {
	t := c.state.Transcript
	if t == nil || t.UnknownCommand == "" {
		return Action{}, false
	}
	a := c.closed(runs.StartFailed)
	a.ReasonArg, a.Stop = "unknown command `"+t.UnknownCommand+"`", !c.done()
	return a, true
}

// didNothing closes a run whose session is Done without one assistant turn.
func (c runCtx) didNothing() (Action, bool) {
	t := c.state.Transcript
	if !c.done() || t == nil || t.AssistantTurn {
		return Action{}, false
	}
	a := c.closed(runs.StartFailed)
	a.ReasonArg = "session did nothing"
	return a, true
}

// prClosed hands back a run whose PR closed unmerged. A run that also has an open PR replaced
// the closed one and works on.
func (c runCtx) prClosed() (Action, bool) {
	a := c.returned("reason_pr_closed", "")
	a.Stop = !c.done()
	closed := c.anyPR(func(pr forge.PR) bool { return pr.State == "CLOSED" })
	open := c.anyPR(func(pr forge.PR) bool { return pr.State == "OPEN" })
	return a, closed && !open
}

func (c runCtx) prDraft() (Action, bool) {
	var draft int
	found := c.anyPR(func(pr forge.PR) bool {
		if pr.State == "OPEN" && pr.Draft {
			draft = pr.Number
			return true
		}
		return false
	})
	a := c.handsQuestion("reason_pr_draft", "#"+strconv.Itoa(draft), "")
	a.Stop = !c.done()
	return a, found
}

// fixPR settles a Done run whose own open PR (ownOpenPR) has a cause for a fix-pr run. A red job
// the ci-rerun decider human is to judge (ciRerunRequest) goes first: the run closes on the
// ci-rerun Question about it (askCIRerun); under decider agent ciRerunAgent goes first. Else the
// first cause wins: red checks, a merge conflict, a merge refused on this head (with GitHub's
// message as argument), or an open roborev review on a mergeable, green PR. Only the own PR gets
// a fix-pr start: anyone can link a PR to a public issue with "Closes #N", and a fix-pr session
// reads the PR's text and logs. At the ceiling of maxFixPRRuns fix-pr runs it hands the issue
// back with the cause's ceiling reason; on a head SHA a fix-pr run already had, with the cause;
// the ceiling wins when both hold. Else it closes the run as a handoff carrying the fix-pr key
// and the run's session, and returns the fix-pr start for decideIssue. Without such a cause, an
// open red PR hands the issue back with "PR red", else an open conflicting PR with "PR has a
// merge conflict".
func (c runCtx) fixPR() (Action, bool, *fixPRStart) {
	if !c.done() {
		return Action{}, false, nil
	}
	if pr, ok := c.ownOpenPR(); ok {
		if a, ok := c.ciRerun(pr); ok {
			return a, true, nil
		}
		if a, ok, fix := c.ciRerunAgent(pr); ok {
			return a, true, fix
		}
		if reason, arg, ok := c.fixCause(pr); ok {
			return c.fixStart(pr, reason, arg)
		}
	}
	open := func(f func(forge.PR) bool) bool {
		return slices.ContainsFunc(c.it.PRs, func(pr forge.PR) bool { return pr.State == "OPEN" && f(pr) })
	}
	switch {
	case open(redChecks):
		return c.returned("reason_pr_red", ""), true, nil
	case open(func(pr forge.PR) bool { return pr.Mergeable == "CONFLICTING" }):
		return c.returned("reason_pr_conflict", ""), true, nil
	}
	return Action{}, false, nil
}

// fixStart closes the run for the cause reason of pr: at the ceiling of maxFixPRRuns (never for the
// order cause, which is no round) or on a head SHA a fix-pr run already had it hands the issue back,
// else it closes the run as a handoff carrying the fix-pr key and returns the fix-pr start.
func (c runCtx) fixStart(pr forge.PR, reason, arg string) (Action, bool, *fixPRStart) {
	key := fixPRKey(pr.Number, pr.HeadSHA)
	if reason == reasonPROrder {
		key += orderKeySuffix
	}
	switch {
	case reason != reasonPROrder && fixPRRuns(c.history, c.it.Issue, pr.Number) >= maxFixPRRuns:
		return c.withRoborev(c.returned(reason+"_ceiling", ""), reason, pr), true, nil
	case spentKey(c.history, key):
		return c.returned(reason, arg), true, nil
	}
	a := c.closed(runs.Handoff)
	a.ReasonArg, a.SessionID = key, c.row.SessionID
	return a, true, &fixPRStart{pr: pr, key: key, reason: reason, arg: arg}
}

// withRoborev adds the recurring roborev findings of pr to a, for the ceiling of the roborev
// cause only; a push row (no session, no RunReturn) gets nothing else. A PR whose review comment
// is not recognised, or rounds that cannot be read, give Detail.RoborevUnreadable.
func (c runCtx) withRoborev(a Action, reason string, pr forge.PR) Action {
	if reason != "reason_pr_roborev" {
		return a
	}
	lines, unreadable := repeatedFindings(pr.RoborevRounds, c.base.Language)
	a.Detail.RoborevUnreadable = unreadable || pr.RoborevUnreadable
	if !a.Detail.RoborevUnreadable {
		a.Detail.Roborev = lines
	}
	return a
}

// fixCause is the cause of a fix-pr run on pr as a headings key with its argument; the key plus
// "_ceiling" is its ceiling reason. false when pr needs none.
func (c runCtx) fixCause(pr forge.PR) (string, string, bool) {
	switch {
	case redChecks(pr):
		return reasonPRRed, "", true
	case pr.Mergeable == "CONFLICTING":
		return "reason_pr_conflict", "", true
	case c.row.MergeSHA != "" && c.row.MergeSHA == pr.HeadSHA:
		return "reason_merge_failed", c.row.MergeError, true
	}
	return greenCause(pr)
}

// greenCause is the fix-pr cause of a mergeable PR with green checks: an open roborev review, or a
// file on an ordered path the default branch gained. false when pr needs none.
func greenCause(pr forge.PR) (string, string, bool) {
	if pr.Mergeable != "MERGEABLE" || pr.Checks != "SUCCESS" {
		return "", "", false
	}
	switch {
	case pr.Roborev == forge.RoborevOpen:
		return "reason_pr_roborev", "", true
	case len(pr.OrderBehind) > 0:
		return reasonPROrder, strings.Join(pr.OrderBehind, ", "), true
	}
	return "", "", false
}

// prOpen reports whether pr is open.
func prOpen(pr forge.PR) bool { return pr.State == "OPEN" }

// redChecks reports whether the checks of pr failed.
func redChecks(pr forge.PR) bool { return pr.Checks == "FAILURE" || pr.Checks == "ERROR" }

// ownPR reports whether pr is the run's own PR, the one a fix-pr run may work on: its head is
// the run's branch, a name safe to pass to git, not the default branch, in this repository and
// not in a fork.
func (c runCtx) ownPR(pr forge.PR) bool {
	return pr.HeadRef == c.row.Branch && validBranch(pr.HeadRef) && pr.HeadRef != c.trunk && !pr.CrossRepo
}

// fixPRKey is the trigger key of a fix-pr start: one per PR and head SHA, so a red state on
// the same SHA never starts twice.
func fixPRKey(pr int, sha string) string {
	return triggerFixPR + ":" + strconv.Itoa(pr) + ":" + sha
}

// fixPRRuns counts the runs of issue that ran /lighthouse-fix-pr on pr, an open one included,
// a failed start not: when the third fix-pr run closes, the count is already 3. A run for the
// order cause (orderKeySuffix) is no round: the branch only needed the default branch merged in.
func fixPRRuns(history []runs.Row, issue, pr int) int {
	n := 0
	for _, row := range history {
		if isFixPRRun(row, issue, pr) {
			n++
		}
	}
	return n
}

// isFixPRRun reports whether row is a round of fixPRRuns.
func isFixPRRun(row runs.Row, issue, pr int) bool {
	return row.Issue == issue && row.Command == cmdFixPR+" "+strconv.Itoa(pr) && row.Outcome != runs.StartFailed &&
		!strings.HasSuffix(row.TriggerKey, orderKeySuffix)
}

// noHandoff hands back a session that is Done without a PR, Handoff or Question: the Question
// and a Handoff that does not end the chain closed the run before this rule.
func (c runCtx) noHandoff() (Action, bool) {
	anyPR := c.anyPR(func(forge.PR) bool { return true })
	reason := "reason_no_handoff"
	if f := strings.Fields(c.row.Command); len(f) > 0 && rewrite(f[0]) == cmdClose {
		// A close run that ends with neither Handoff nor Question left criteria open.
		reason = "reason_closecheck_open"
	}
	return c.returned(reason, ""), c.done() && !c.handoff && !anyPR
}

// markerUnreadable hands back a session that is Done without a PR, Handoff or Question while a
// marker file of its session exists that the controller cannot read: the usage guard parked it,
// but "no handoff or question" would be a wrong reason (#513).
func (c runCtx) markerUnreadable() (Action, bool) {
	anyPR := c.anyPR(func(forge.PR) bool { return true })
	return c.returned("reason_park_marker_unreadable", ""),
		c.done() && !c.handoff && !anyPR && c.row.SessionID != "" && slices.Contains(c.unreadable, c.row.SessionID)
}

// postFailed is rule 14a: a session Done without a PR, Handoff or Question whose own post of
// that Handoff or Question failed, with a note from the run's start on. An unreadable note is
// dated by its file's modification time; one without a time (from an old node) counts. While the
// run is younger than max_runtime (or max_runtime is 0) and the note is for the run's own issue, the controller
// posts the note's body itself and the run stays open: the next tick sees the post and closes the run by the Handoff or Question rule,
// after which this rule no longer holds. Otherwise the run goes back with the note's error.
func (c runCtx) postFailed() (Action, bool) {
	n := c.state.PostFailed
	anyPR := c.anyPR(func(forge.PR) bool { return true })
	if !c.done() || c.handoff || anyPR || n == nil || !n.At.IsZero() && n.At.Before(c.row.StartedAt) {
		return Action{}, false
	}
	if n.Unreadable {
		return c.returned("reason_post_failed_unreadable", ""), true
	}
	limit := time.Duration(c.in.MaxRuntime)
	if n.Issue == c.it.Issue && repostable(n.Body, c.it.Issue, c.row.SessionID) && (limit <= 0 || c.age() < limit) {
		a := c.base
		a.Kind, a.RunID, a.Body = KindRepost, c.row.ID, n.Body
		return a, true
	}
	return c.returned("reason_post_failed", n.Error), true
}

// repostable reports whether body reads as a Handoff for issue, or as a Question on issue from
// session: only such a post counts for the run once it stands.
func repostable(body string, issue int, session string) bool {
	h, ok := protocol.ParseHeader(body)
	if !ok {
		return false
	}
	switch h.Kind {
	case protocol.KindHandoff:
		hf, err := protocol.ParseHandoff(h)
		return err == nil && hf.Issue == issue
	case protocol.KindQuestion:
		if _, ok := protocol.ParseQuestion(body); !ok || h.Session != session {
			return false
		}
		first, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
		return strings.Contains(first, fmt.Sprintf(" · #%d ", issue))
	}
	return false
}

// endNoPR closes a run that is Done with a Handoff that ends the chain but without any PR that
// counts for the run: no PR comes to wait for, so the run is over. Without it the run stayed
// open until max_runtime. The handoff start rule then starts the end command itself.
func (c runCtx) endNoPR() (Action, bool) {
	anyPR := c.anyPR(func(forge.PR) bool { return true })
	return c.closed(runs.Handoff), c.done() && c.handoff && !anyPR
}

// The time rules. Each is off while its limit is zero.

func (c runCtx) maxWait() time.Duration { return time.Duration(c.in.MaxWait) }

func (c runCtx) age() time.Duration { return c.in.Now.Sub(c.row.StartedAt) }

// uncertain forgets a launch for which no session was found within max_wait. Only a measured
// run counts: a run nothing could be measured of (a forge outage) may still be running.
func (c runCtx) uncertain() (Action, bool) {
	if c.maxWait() <= 0 || !c.measured || c.open.WorkplaceSession != "" || c.age() < c.maxWait() {
		return Action{}, false
	}
	a := c.returned("reason_start_uncertain", "")
	a.Discard = true
	return a, true
}

// unitGraceAge is how old a run must be before an inactive unit counts: systemd may not have
// started the unit yet right after the spawn.
const unitGraceAge = time.Minute

// unitGone returns a run whose agent is provably gone: its process unit was measured and is not
// running, while the forge still has no Done for the session (#1159). It does not wait for
// max_wait: the slot is free after this tick. A run that is only slow, or waits on a human or on a
// permission prompt, has a running unit and never counts; an unmeasured unit (nil: another node,
// a failed read) says nothing. When the unit stopped on the memory limit (Result oom-kill) the
// reason names it and the limit.
//
// A software run (a shared unit, #1207) counts only when the forge, read in the same tick, also
// names no running session of the workspace: neither read proves it alone. Such a run that already
// has a Handoff, which here always ends the chain (settle closes any other one), closes as handoff
// and that Handoff starts; the other profiles never reach this with a Handoff, as before.
func (c runCtx) unitGone() (Action, bool) {
	if !c.unitStoppedForRun() {
		return Action{}, false
	}
	if c.handoff {
		return c.closed(runs.Handoff), c.state.Unit.Shared
	}
	u := c.state.Unit
	reason, arg := unitReason(*u)
	a := c.returned(reason, arg)
	a.Stop = true
	return a, true
}

// unitStoppedForRun reports whether the unit of the run says its agent is gone and the run may be
// judged on it: the unit stopped (RunState.UnitStopped), no Done, a workspace that still exists, a
// session, and an age past the grace.
func (c runCtx) unitStoppedForRun() bool {
	return c.state.UnitStopped() && !c.done() && !c.state.Gone && c.open.WorkplaceSession != "" && c.age() >= unitGraceAge
}

// unitReason is the reason of the return of a run whose unit stopped, with its argument: the
// Result of systemd, and for an OOM kill the memory limit of the unit.
func unitReason(u workplace.UnitState) (string, string) {
	arg := ""
	if u.Result != "" && u.Result != "success" {
		arg = "result " + u.Result
	}
	if u.Result != "oom-kill" {
		return "reason_unit_gone", arg
	}
	if u.MemoryMax > 0 {
		return "reason_unit_oom", "MemoryMax=" + formatBytes(u.MemoryMax)
	}
	return "reason_unit_oom", ""
}

// formatBytes writes n in the largest whole GiB or MiB unit systemd uses for MemoryMax.
func formatBytes(n int64) string {
	const mib, gib = int64(1) << 20, int64(1) << 30
	if n%gib == 0 {
		return fmt.Sprintf("%dG", n/gib)
	}
	return fmt.Sprintf("%dM", n/mib)
}

// permission asks a human for an allow rule for the prompt that has waited max_wait; the session
// stops, so no second process runs on it. For a path that does not exist an allow rule does not
// help. The first such prompt of a run asks no one: permissionStop stops the session and the next
// tick resumes it with the path, or the candidates, gather found (#942). Only a run that is itself
// that resume asks the human for the right path in the answer, and names the run's worktree when
// the path lies beside it (#759). An existing path the agent of the permission point may judge
// (permissionDecide) goes to that judge instead of the human (#1082).
func (c runCtx) permission() (Action, bool) {
	p := c.pendingPermission()
	if c.maxWait() <= 0 || p == nil || c.in.Now.Sub(p.At) < c.maxWait() {
		return Action{}, false
	}
	if p.Missing && !c.permissionResumed() {
		return c.permissionStop(p), true
	}
	if a, ok := c.permissionDecide(p); ok {
		return a, true
	}
	// The human sets an allow rule and answers: the session must not wait at its prompt meanwhile.
	a := c.handsQuestion(reasonPermission, permissionArg(p), "")
	a.Stop = true
	if p.Missing {
		a.Hands = "hands_permission_missing"
		if besideWorktree(p.Path, p.Worktree) {
			a.Worktree = p.Worktree
		}
	}
	return a, true
}

// reasonPermission is the reason of every close on a permission prompt.
const reasonPermission = "reason_permission"

// permissionArg is the argument of reasonPermission: the tool and the path of prompt p.
func permissionArg(p *Permission) string {
	return "`" + p.Tool + "` `" + p.Path + "`"
}

// permissionResumed reports whether the run is itself the resume of a permission stop: its key is
// permission:<id>. Its row keeps trigger answer (runs knows no trigger permission), so the key tells.
func (c runCtx) permissionResumed() bool {
	return strings.HasPrefix(c.row.TriggerKey, triggerPermission+":")
}

// permissionStop stops the session of a run on its first permission prompt for a missing path and
// closes the run as returned, without a comment or label: the issue stays in Controller. The resume
// cannot come in this tick: it is a new run on the same session, the history this tick decides on
// still holds this run open (permissionResume, like every resume rule, waits while the issue has an
// open run), and the stop must end the waiting session before the resume launches it again. Nor
// can the next tick read the prompt from the run state: gather measures only open runs, so the
// note and its Candidates are gone then. The ready resume prompt therefore rides on the closed row.
func (c runCtx) permissionStop(p *Permission) Action {
	a := c.closed(runs.Returned)
	a.Stop = true
	a.Reason, a.ReasonArg = reasonPermission, permissionArg(p)
	a.PermissionPrompt = permissionPrompt(p, c.base.Language)
	return a
}

// permissionPrompt is the order of a permission resume, chosen on the measured Candidates: one
// candidate is the path to go on with (prompt_permission_found), several are listed to choose from
// (prompt_permission_several), and none gives the asked path with the order to search the worktree
// (prompt_permission_none). None is also a run whose worktree gather could not search (a node run):
// the prompt then says only that the asked path does not exist, never that no file matches.
func permissionPrompt(p *Permission, language string) string {
	key, paths := "prompt_permission_none", []string{p.Path}
	switch {
	case len(p.Candidates) == 1:
		key, paths = "prompt_permission_found", p.Candidates
	case len(p.Candidates) > 1:
		key, paths = "prompt_permission_several", p.Candidates
	}
	lines := make([]string, len(paths))
	for i, path := range paths {
		lines[i] = "- `" + path + "`"
	}
	return protocol.Heading(key, language) + "\n\n" + strings.Join(lines, "\n")
}

// besideWorktree reports whether path lies in the directory that holds worktree, but not in
// worktree itself: a sibling with another name, as a typo in the worktree's name makes one.
func besideWorktree(path, worktree string) bool {
	if worktree == "" {
		return false
	}
	worktree = filepath.Clean(worktree)
	parent := filepath.Dir(worktree)
	if parent == worktree {
		return false
	}
	path = filepath.Clean(path)
	inside := func(p, dir string) bool {
		return strings.HasPrefix(p, strings.TrimSuffix(dir, string(filepath.Separator))+string(filepath.Separator))
	}
	return inside(path, parent) && path != worktree && !inside(path, worktree)
}

// pendingPermission is the run's permission prompt while it waits for an answer, else nil:
// only activity of the prompt's own thread that is newer than the prompt means it was answered.
// A session waiting on a prompt writes nothing, so while one is pending the silence rules hold
// off and the permission rule decides at max_wait. A note from before the run's start is one of
// an earlier run on the same session (a resume): it does not count.
func (c runCtx) pendingPermission() *Permission {
	p := c.state.Permission
	if p == nil || !p.OfRun(c.row.StartedAt) || c.threadActivity(p.Thread).After(p.At) {
		return nil
	}
	return p
}

// threadActivity is the newest event of thread; the transcript's newest event when the
// thread has none, and the forge time of the session without a transcript.
func (c runCtx) threadActivity(thread string) time.Time {
	t := c.state.Transcript
	if t == nil {
		return c.state.SessionAt
	}
	if at, ok := t.Threads[thread]; ok {
		return at
	}
	return t.LastEvent
}

// silent stops a session whose transcripts, subagents included, had no event in max_wait, unless
// it waits on a permission prompt. Silence counts from the run's start at the earliest: a resume
// reuses the session, and its transcript, of an earlier run.
func (c runCtx) silent() (Action, bool) {
	t := c.state.Transcript
	if c.maxWait() <= 0 || c.done() || t == nil || c.pendingPermission() != nil {
		return Action{}, false
	}
	if c.in.Now.Sub(latest(t.LastEvent, c.row.StartedAt)) < c.maxWait() {
		return Action{}, false
	}
	a := c.returned("reason_silent", "")
	a.Stop = true
	return a, true
}

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// silentForge falls back on the forge state when the transcript is not measurable: a waiting
// session whose forge time is max_wait old. Without a forge time nothing says how long it waits.
// Like silent, it counts from the run's start at the earliest: a resume reuses the session, and
// its forge time, of an earlier run.
func (c runCtx) silentForge() (Action, bool) {
	if c.maxWait() <= 0 || c.state.Transcript != nil || !c.hasStand || c.stand != workplace.Waiting || c.pendingPermission() != nil {
		return Action{}, false
	}
	if c.state.SessionAt.IsZero() {
		return Action{}, false
	}
	if c.in.Now.Sub(latest(c.state.SessionAt, c.row.StartedAt)) < c.maxWait() {
		return Action{}, false
	}
	a := c.returned("reason_silent_forge", "")
	a.Stop = true
	return a, true
}

func (c runCtx) timeout() (Action, bool) {
	limit := time.Duration(c.in.MaxRuntime)
	if limit <= 0 || c.age() < limit {
		return Action{}, false
	}
	a := c.returned("reason_timeout", "")
	a.Stop = true
	return a, true
}

// lastOfSession returns the last row of the history with session, on any issue: the run
// state says to which issue a marker belongs.
func lastOfSession(history []runs.Row, session string) (runs.Row, bool) {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].SessionID == session {
			return history[i], true
		}
	}
	return runs.Row{}, false
}

// dropMarkers gives a drop_marker for every marker of repo that will never resume: its last
// run is closed and not resumable, or parked under a key a run already spent (usageResume never
// fires for it), or its issue left the snapshot or is closed. An open last run, or none, gives
// nothing; On hold keeps the marker for when the issue comes back.
func dropMarkers(repo RepoInput) []Action {
	var out []Action
	for _, m := range repo.Markers {
		last, ok := lastOfSession(repo.History, m.SessionID)
		if !ok || last.Open {
			continue
		}
		i := slices.IndexFunc(repo.Snapshot.Items, func(it Item) bool { return it.Issue == last.Issue })
		gone := i < 0 || repo.Snapshot.Items[i].State == "CLOSED"
		stuck := last.Outcome == runs.Parked && spentKey(repo.History, m.Key())
		if !gone && !stuck && runs.Resumable(last, m.Key()) {
			continue
		}
		out = append(out, Action{
			Kind: KindDropMarker, Repo: repo.Snapshot.Repo, Issue: last.Issue, SessionID: m.SessionID,
			TriggerKey: m.Key(), Language: repo.Language,
		})
	}
	return out
}

// endsChain reports whether a handoff names the end command for issue: the run then waits
// for green and the handoff does not close it. An unreadable handoff, or one for another
// issue, does not end the chain.
func endsChain(repo RepoInput, issue int, h protocol.Header) bool {
	ho, err := protocol.ParseHandoff(h)
	if err != nil || ho.Issue != issue {
		return false
	}
	j, _ := judgeHandoff(repo, issue, ho)
	return j.Verdict == VerdictEnd
}

// judgeHandoff skips a review the config turned off, then judges the next command of ho.
// The second result is the skip key, "" when nothing is skipped.
func judgeHandoff(repo RepoInput, issue int, ho protocol.Handoff) (Judgement, string) {
	command, skip := ReviewSkip(ho.Next, repo.Controller)
	return Judge(command, issue, ho.Lane, ho.After, repo.Installed), skip
}

// greenPR returns the first PR that is open, not a draft, mergeable and with green checks.
func greenPR(prs []forge.PR) (forge.PR, bool) {
	for _, pr := range prs {
		if pr.State == "OPEN" && !pr.Draft && pr.Mergeable == "MERGEABLE" && pr.Checks == "SUCCESS" {
			return pr, true
		}
	}
	return forge.PR{}, false
}

// repair puts back the 🚀 on the comment of a spent handoff, answer, push, pushanswer, pushed or
// repair trigger: one rocket
// per comment that is in the snapshot without one.
func repair(history []runs.Row, it Item, base Action) []Action {
	rocket := make(map[int64]bool, len(it.Comments))
	for _, c := range it.Comments {
		rocket[c.ID] = c.Rocket
	}
	var out []Action
	emitted := map[int64]bool{}
	for _, row := range history {
		id, ok := triggerComment(row.TriggerKey)
		if !ok || emitted[id] {
			continue
		}
		if has, present := rocket[id]; !present || has {
			continue
		}
		emitted[id] = true
		a := base
		a.Kind, a.CommentID = KindRocket, id
		out = append(out, a)
	}
	return out
}

// triggerComment returns the comment id of a handoff:<id>, answer:<id>, repair:<id>, push:<id>,
// pushanswer:<id>, pushed:<id> or investigate:<id> trigger key.
func triggerComment(key string) (int64, bool) {
	for _, prefix := range []string{"handoff:", "answer:", triggerRepair + ":", triggerPush + ":", triggerPushAnswer + ":",
		triggerPushed + ":", triggerInvestigate + ":"} {
		if rest, ok := strings.CutPrefix(key, prefix); ok {
			id, err := strconv.ParseInt(rest, 10, 64)
			return id, err == nil
		}
	}
	return 0, false
}

const (
	statusController = "Controller"
	// statusOnHold is read only: an issue still there is unparked, but no code sets it.
	statusOnHold      = "On hold"
	statusToDo        = issuestate.ToDo
	cmdStartIssue     = "/lighthouse-start-issue"
	modeStart         = "start"
	modeResume        = "resume"
	triggerHandoff    = "handoff"
	triggerAnswer     = "answer"
	triggerRepair     = "repair"
	triggerPush       = "push"
	triggerPushAnswer = "pushanswer"
	// triggerPushed starts the pusher on an open pusher Vraag whose SHA origin already holds (a
	// push by hand, Item.PushedQuestion); its key is pushed:<vraag-id> and it never permits.
	triggerPushed = "pushed"
	// triggerMerge is the merge pusher of a PR with a pushed SHA; its row's key is merge:<pr>:<head>.
	triggerMerge = "merge"
	// triggerDecision is the merge pusher after a human yes to its merge Question; its row's key
	// is decision:workflow-merge:pr:<n>@<head> and the pusher merges without asking again.
	triggerDecision = "decision"
	triggerClose    = "closecheck"
	triggerFixPR    = "fixpr"
	cmdFixPR        = "/lighthouse-fix-pr"
	maxFixPRRuns    = 3
	// reasonPROrder is the cause of a fix-pr run on a PR that touches [merge] ordered_paths while the
	// default branch gained one it lacks; orderKeySuffix ends its trigger key, so it is no round.
	reasonPROrder  = "reason_pr_order"
	orderKeySuffix = ":order"
	// maxRepairRuns caps the repair runs one red push step may cost before the issue goes back.
	maxRepairRuns = 2
	// triggerPermission resumes a run stopped on its first permission prompt for a missing path
	// (permissionResume); its key is permission:<id of the stopped run>, its row takes answer.
	triggerPermission = "permission"
)

// issueCtx is what the start rules of one item read.
type issueCtx struct {
	repo  RepoInput
	it    Item
	hs    []parsed
	base  Action
	now   time.Time
	night string
	// profileNodes is Input.ProfileNodes.
	profileNodes map[string]string
	// weekReset is the measured reset of the week window (Brake.weekReset), zero when unknown.
	weekReset time.Time
	// closes are the runs an action of this tick closes; only awaitInvestigation sets it, to judge
	// the Returned it is about to post as the next tick will read it.
	closes map[int64]bool
}

// next returns the one start, resume, return, finish, defer, park or hold the item gets in this
// tick: the first rule that gives an action wins. investigate comes right after retry: the first
// refused launch of a trigger posts a Returned but waits for its second attempt, and an
// investigation decides a Returned that meets §B1 before finishReturn could give it back.
// pushedByHand comes right before answer and leaves an answered Vraag to it. permissionResume and
// repair come right after answer: a permission stop and a pusher's Herstel are each a turn, like a
// Question. dependabotStart comes right before newIssue: a dependabot-repair issue with a readable
// marker starts fix-pr on the Dependabot branch, not start-issue. idle comes last: it marks or gives
// back an issue no other rule moves.
func (c issueCtx) next() (planned, bool) {
	for _, rule := range []func() (planned, bool){c.retry, c.investigate, c.finishReturn, c.finishInvestigated, c.usageResume, c.parkMarkerGone, c.pushedByHand,
		c.answer, c.questionDecide, c.permissionResume, c.repairResume, c.closeCheck, c.dependabotStart, c.newIssue, c.handoff, c.idle} {
		if p, ok := rule(); ok {
			return p, true
		}
	}
	return planned{}, false
}

// retry is the second attempt of a trigger key of the issue whose runs all failed to start,
// whatever 🚀 or Started the issue shows. After one failure the trigger starts again from
// its row (a push row starts the pusher again, pushAgain); after two the issue goes back, once
// per session of the second row, or for a push row once from its start on.
func (c issueCtx) retry() (planned, bool) {
	var keys []string
	byKey := map[string][]runs.Row{}
	for _, row := range c.repo.History {
		if row.Issue != c.it.Issue {
			continue
		}
		if _, seen := byKey[row.TriggerKey]; !seen {
			keys = append(keys, row.TriggerKey)
		}
		byKey[row.TriggerKey] = append(byKey[row.TriggerKey], row)
	}
	for _, key := range keys {
		rows := byKey[key]
		if !allStartFailed(rows) {
			continue
		}
		if len(rows) == 1 && isPush(rows[0]) {
			if p, ok := c.pushAgain(rows[0]); ok {
				return p, true
			}
			continue
		}
		if len(rows) == 1 {
			return c.secondAttempt(rows[0]), true
		}
		if a, ok := c.startFailed(rows[1]); ok {
			return planned{Action: a}, true
		}
	}
	return planned{}, false
}

// finishReturn finishes a hand-back that stopped after its 🤖 Returned: the label or board
// write failed, or the Returned came from a path that wrote neither. It holds when the last
// protocol comment (Rebased does not count) is a Returned of the token login, the issue has no
// open run (settle closes the run of its own Returned first) and no blocking label but
// blocked_issue (a rule-13 Returned stuck on Controller; the label stays and the reason adds none), and retry
// planned nothing before it in next: the first refused launch of a trigger keeps its Returned
// without a label until retry starts the second attempt. The label comes from the reason the
// Returned names (protocol.ReasonKey); an unreadable one gives needs_action, and blocked_issue on the issue gives no human label.
func (c issueCtx) finishReturn() (planned, bool) {
	last := lastProtocol(c.hs)
	if last == nil || last.Header.Kind != protocol.KindReturned || last.Comment.Author != c.repo.Snapshot.TokenLogin {
		return planned{}, false
	}
	if hasOpenRun(c.repo.History, c.it.Issue) || c.investigable(last) {
		// A Returned that meets §B1 waits for its investigation (investigate), not for a label.
		return planned{}, false
	}
	// blocked_issue alone is the label of a rule-13 Returned whose board write failed: it
	// stays and the reason adds no label to it. Any other blocking label is a
	// finished give-back or a human's.
	for _, name := range c.repo.Labels.Blocking() {
		if name != "" && name != c.repo.Labels.BlockedIssue && slices.Contains(c.it.Labels, name) {
			return planned{}, false
		}
	}
	a := c.base
	a.Kind = KindFinishReturn
	a.Reason, _ = protocol.ReasonKey(last.Header.Fields["reason"])
	// blocked_issue on the issue makes this the finish of a blocked Returned: the label stays and
	// no human label comes next to it.
	a.Blocked = c.repo.Labels.BlockedIssue != "" && slices.Contains(c.it.Labels, c.repo.Labels.BlockedIssue)
	return planned{Action: a}, true
}

func allStartFailed(rows []runs.Row) bool {
	for _, row := range rows {
		if row.Outcome != runs.StartFailed {
			return false
		}
	}
	return true
}

// secondAttempt starts row's trigger again with what the row keeps. The comment id comes
// from the trigger key. A handoff trigger is native when its command is the interactive one
// (Judge starts that only on the native lane), even when the comment is gone; the skip key
// comes from judging the comment again.
func (c issueCtx) secondAttempt(row runs.Row) planned {
	a := c.base
	a.Kind, a.Mode = KindStart, row.Mode
	if row.Mode == modeResume {
		a.Kind, a.SessionID = KindResume, row.SessionID
	}
	a.Trigger, a.TriggerKey, a.Attempt = row.Trigger, row.TriggerKey, 2
	a.Command, a.Prompt, a.Branch, a.Cause = row.Command, row.Prompt, row.Branch, row.Cause
	handoff := row.Trigger == triggerHandoff
	if handoff {
		fields := strings.Fields(row.Command)
		a.Native = len(fields) > 0 && fields[0] == cmdInteractive
	}
	at := c.it.ItemUpdatedAt
	if id, ok := c.triggerHandoffComment(row); ok {
		a.CommentID = id
		if com, found := c.comment(id); found {
			at = parseTime(com.CreatedAt)
			if handoff {
				a.Skip = c.handoffSkip(com)
			}
		}
	}
	return c.planned(a, at)
}

// triggerHandoffComment is the comment a row's trigger names. A start of the answer to a hands
// Question has the answer's key: the Handoff is then the restart of the Question before it.
func (c issueCtx) triggerHandoffComment(row runs.Row) (int64, bool) {
	id, ok := triggerComment(row.TriggerKey)
	if !ok || row.Trigger != triggerHandoff || !strings.HasPrefix(row.TriggerKey, triggerAnswer+":") {
		return id, ok
	}
	var restart string
	for _, p := range c.hs {
		if p.Comment.ID < id && p.Header.Kind == protocol.KindQuestion && p.Header.Fields["restart"] != "" {
			restart = p.Header.Fields["restart"]
		}
	}
	if !strings.HasPrefix(restart, "handoff:") {
		return id, ok
	}
	return triggerComment(restart)
}

// handoffSkip judges the handoff in com again for its skip key, "" when it does not read.
func (c issueCtx) handoffSkip(com Comment) string {
	h, _ := protocol.ParseHeader(com.Body)
	ho, err := protocol.ParseHandoff(h)
	if err != nil {
		return ""
	}
	_, skip := judgeHandoff(c.repo, c.it.Issue, ho)
	return skip
}

// startFailed hands the issue back after the second failed start, unless a Returned of that
// run's session already stands.
func (c issueCtx) startFailed(row runs.Row) (Action, bool) {
	if isPush(row) {
		return c.pushStartFailed(row)
	}
	for _, p := range c.hs {
		if p.Header.Kind == protocol.KindReturned && p.Header.Session == row.SessionID {
			return Action{}, false
		}
	}
	a := c.base
	a.Kind, a.Reason, a.ReasonArg, a.SessionID = KindReturn, "reason_start_failed", row.Reason, row.SessionID
	return a, true
}

// pushTarget is what a push trigger names: the worktree and branch to push, the SHA a user's
// answer permitted, the trigger comment and its time.
type pushTarget struct {
	trigger, worktree, branch, permit string
	comment                           int64
	at                                time.Time
}

// pushTargetOf reads the target of a push trigger key from its comment: for push:<id> the
// handoff, for pushanswer:<id> the last pusher Vraag before the answer, as the answer itself
// carries none of it, for pushed:<id> the pusher Vraag itself, without a permit. false when the
// comment is gone or does not read, and for a pushanswer key whose answer is not `push`.
func (c issueCtx) pushTargetOf(key string) (pushTarget, bool) {
	id, ok := triggerComment(key)
	if !ok {
		return pushTarget{}, false
	}
	com, ok := c.comment(id)
	if !ok {
		return pushTarget{}, false
	}
	t := pushTarget{comment: id, at: parseTime(com.CreatedAt)}
	if strings.HasPrefix(key, triggerPush+":") {
		h, _ := protocol.ParseHeader(com.Body)
		ho, err := protocol.ParseHandoff(h)
		if err != nil || !validBranch(ho.Branch) || ho.Branch == c.repo.DefaultBranch || ho.Worktree == "" {
			return pushTarget{}, false
		}
		t.trigger, t.worktree, t.branch = triggerPush, ho.Worktree, ho.Branch
		return t, true
	}
	if strings.HasPrefix(key, triggerPushed+":") {
		// A push by hand: nobody answered, so nothing permits the Vraag's SHA.
		h, ok := protocol.ParseHeader(com.Body)
		if !ok || !pusherQuestion(h) || !validQuestionTarget(h) {
			return pushTarget{}, false
		}
		t.trigger, t.worktree, t.branch = triggerPushed, h.Fields["worktree"], h.Fields["branch"]
		return t, true
	}
	// Only the answer `push` or `yes` (permitsPush), or a row of this key the classifier noted as
	// a permit, permits a SHA: a pushanswer row of any other answer is a recovery
	// (KindPushRecover), whose row must never turn into a push.
	if !permitsPush(com.Body) && !c.permitNoted(key) {
		return pushTarget{}, false
	}
	// The answer has no protocol header, so it is not in c.hs: the walk goes over the thread and
	// stops at the answer. A pusher Vraag after it is not the one the user answered, and its SHA
	// must never get the permit.
	q, ok := c.questionBefore(id)
	if !ok || !validQuestionTarget(q.Header) {
		return pushTarget{}, false
	}
	// The permit is the asking row's object, as for the first attempt (pushAnswer).
	if t.permit, ok = c.permitSHA(q.Header, q.Time); !ok {
		return pushTarget{}, false
	}
	t.trigger, t.worktree, t.branch = triggerPushAnswer, q.Header.Fields["worktree"], q.Header.Fields["branch"]
	return t, true
}

// questionBefore is the last pusher Vraag in the thread before the comment with id, with its time.
func (c issueCtx) questionBefore(id int64) (parsed, bool) {
	var q parsed
	found := false
	for _, com := range c.it.Comments {
		if com.ID == id {
			break
		}
		if h, ok := protocol.ParseHeader(com.Body); ok && pusherQuestion(h) {
			q, found = parsed{Comment: com, Header: h, Time: parseTime(com.CreatedAt)}, true
		}
	}
	return q, found
}

// permitVerdict is the note apply writes on a pushanswer row whose answer the classifier read as
// a permit (runs.Row.Verdict).
const permitVerdict = `{"answer":"permit"}`

// permitNoted reports whether a row of trigger key carries the classifier's permit: the first
// row does, a second attempt claims a row of its own.
func (c issueCtx) permitNoted(key string) bool {
	return slices.ContainsFunc(c.repo.History, func(r runs.Row) bool {
		return r.Issue == c.it.Issue && r.TriggerKey == key && r.Verdict == permitVerdict
	})
}

// pushAgain is the second attempt of a push row that failed to start: a KindPush on the target
// of its trigger. Without the pusher configured, or with a target that no longer reads, the issue
// goes back instead, once from the row's start on (pushReturned).
func (c issueCtx) pushAgainNow(row runs.Row) (planned, bool) {
	if pr, head, approved, ok := mergeRowKey(row.TriggerKey); ok {
		return c.mergeAgain(row, forge.PR{Number: pr, HeadSHA: head, HeadRef: row.Branch}, approved)
	}
	t, ok := c.pushTargetOf(row.TriggerKey)
	switch {
	case ok && c.repo.WorkflowPush:
		a := c.base
		a.Kind, a.Trigger, a.TriggerKey, a.Attempt = KindPush, t.trigger, row.TriggerKey, 2
		a.Command, a.Worktree, a.Branch, a.CommentID, a.PermitSHA = cmdPush, t.worktree, t.branch, t.comment, t.permit
		a.Decider, a.RowDecision = c.deciderOf(decision.PointWorkflowPush), row.Decision
		return c.ordered(a, t.at), true
	case c.pushReturned(row):
		return planned{}, false
	case ok:
		return c.handsQuestion("reason_pusher_off", pushCommand(t.worktree), row.TriggerKey), true
	}
	return c.returned("reason_start_failed", row.Reason), true
}

// mergeAgain is pushAgain for a merge-pusher row of pr: the second start under the same key. With
// the pusher off, a merge: key asks the hands Question; an approved (decision) key gives the issue
// back instead, as a hands Question cannot carry its key as restart (restartKey knows no @).
func (c issueCtx) mergeAgain(row runs.Row, pr forge.PR, approved bool) (planned, bool) {
	switch {
	case !orderGate(c.repo.orderClaim, pr):
		return planned{}, false
	case c.repo.WorkflowPush && validBranch(row.Branch):
		p := c.mergeRowPush(pr, approved, 2, row.StartedAt)
		p.RowDecision = row.Decision
		return p, true
	case c.pushReturned(row):
		return planned{}, false
	case !c.repo.WorkflowPush && approved:
		return c.returned("reason_pusher_off", ""), true
	case !c.repo.WorkflowPush:
		return c.handsQuestion("reason_pusher_off", "", row.TriggerKey), true
	}
	return c.returned("reason_start_failed", row.Reason), true
}

// parseMergeKey reads the PR and head of a merge:<pr>:<head> key.
func parseMergeKey(key string) (int, string, bool) {
	rest, ok := strings.CutPrefix(key, triggerMerge+":")
	if !ok {
		return 0, "", false
	}
	n, head, ok := strings.Cut(rest, ":")
	pr, err := strconv.Atoi(n)
	if !ok || err != nil || pr <= 0 || head == "" {
		return 0, "", false
	}
	return pr, head, true
}

// mergeRowKey reads the PR and head of a merge-pusher row: merge:<pr>:<head> or
// decision:workflow-merge:pr:<n>@<head>. approved is true for the second form, the row tick opens
// after a human yes to the merge Question. Only a row with Command cmdPush is a merge-pusher row.
func mergeRowKey(key string) (pr int, head string, approved bool, ok bool) {
	if pr, head, ok = parseMergeKey(key); ok {
		return pr, head, false, true
	}
	point, object, found := decision.ParseKey(key)
	if !found || point != decision.PointWorkflowMerge {
		return 0, "", false, false
	}
	if pr, head, ok = decision.ParseObjectPR(object); !ok {
		return 0, "", false, false
	}
	return pr, head, true, true
}

// pushStartFailed hands the issue back after the second failed start of a push row, with the
// command that pushes by hand, unless a Returned stands from that row's start on.
func (c issueCtx) pushStartFailed(row runs.Row) (Action, bool) {
	if c.pushReturned(row) {
		return Action{}, false
	}
	arg := row.Reason
	if t, ok := c.pushTargetOf(row.TriggerKey); ok {
		arg = strings.TrimPrefix(arg+"; "+pushCommand(t.worktree), "; ")
	}
	a := c.base
	a.Kind, a.Reason, a.ReasonArg = KindReturn, "reason_start_failed", arg
	return a, true
}

// pushReturned reports whether a Returned, or a hands Question of the controller (reason field),
// without a session stands from row's start on: a push row has no session to tell its own by.
func (c issueCtx) pushReturned(row runs.Row) bool {
	return slices.ContainsFunc(c.hs, func(p parsed) bool {
		if p.Header.Session != "" || p.Time.Before(row.StartedAt) {
			return false
		}
		return p.Header.Kind == protocol.KindReturned ||
			p.Header.Kind == protocol.KindQuestion && p.Header.Fields["reason"] != ""
	})
}

// usageResume resumes a run the usage guard parked, once per parking: a marker whose
// session's last run is on this issue and closed as parked, whose key no run has, and whose
// reset has passed. A pause marker does not wait for its reset: while the pause holds, the
// brake drops the resume. The second attempt after a failed start is retry's.
func (c issueCtx) usageResume() (planned, bool) {
	for _, m := range c.repo.Markers {
		run, ok := lastOfSession(c.repo.History, m.SessionID)
		// Resumable also holds for a first resume that failed to start; that one is retry's,
		// so only a run closed as parked resumes here.
		if !ok || run.Issue != c.it.Issue || !runs.Resumable(run, m.Key()) || run.Outcome != runs.Parked ||
			c.spent(m.Key()) {
			continue
		}
		at, _ := m.Reset()
		if m.Pause {
			at = c.now
		} else if at.After(c.now) {
			continue
		}
		a := c.base
		a.Kind, a.Mode, a.Trigger, a.TriggerKey, a.Attempt = KindResume, modeResume, triggerUsage, m.Key(), 1
		a.SessionID, a.Command, a.Branch, a.Cause = m.SessionID, run.Command, run.Branch, run.Cause
		a.Prompt = protocol.Heading("prompt_usage_resume", c.repo.Language)
		return c.planned(a, at), true
	}
	return planned{}, false
}

// parkMarkerGone hands the issue back when its last run closed as parked but no marker of that
// session is left: nothing will resume it. A marker (usageResume's), an unreadable marker file
// or a node whose markers were not read this tick is not a gone marker, so those wait.
func (c issueCtx) parkMarkerGone() (planned, bool) {
	var last runs.Row
	for _, r := range c.repo.History {
		if r.Issue == c.it.Issue {
			last = r
		}
	}
	if last.ID == 0 || last.Open || last.Outcome != runs.Parked || last.SessionID == "" || c.repo.MarkersIncomplete ||
		slices.Contains(c.repo.Unreadable, last.SessionID) ||
		slices.ContainsFunc(c.repo.Markers, func(m park.Marker) bool { return m.SessionID == last.SessionID }) {
		return planned{}, false
	}
	return c.returned("reason_park_marker_gone", last.SessionID), true
}

// pushedByHand starts the pusher once on the last turn when that is a pusher Vraag whose SHA
// origin already holds (Item.PushedQuestion, read by Prepare): someone pushed by hand. It holds
// only without an answer to the Vraag (that is answer's), without an open run, with the pusher
// configured and while pushed:<vraag-id> is unspent: one start per Vraag, so no loop. The action
// has no PermitSHA: a tick without an answer never gives the permission of the answer `push`.
func (c issueCtx) pushedByHandNow() (planned, bool) {
	q := lastTurn(c.hs)
	if q == nil || !pusherQuestion(q.Header) || c.it.PushedQuestion == 0 || c.it.PushedQuestion != q.Comment.ID {
		return planned{}, false
	}
	key := triggerPushed + ":" + strconv.FormatInt(q.Comment.ID, 10)
	if c.spent(key) || hasOpenRun(c.repo.History, c.it.Issue) || !c.repo.WorkflowPush || !validQuestionTarget(q.Header) {
		return planned{}, false
	}
	if _, answered := c.answerTo(q.Comment.ID); answered {
		return planned{}, false
	}
	a := c.base
	a.Kind, a.Trigger, a.TriggerKey, a.Attempt = KindPush, triggerPushed, key, 1
	a.Command, a.Worktree, a.Branch, a.CommentID = cmdPush, q.Header.Fields["worktree"], q.Header.Fields["branch"], q.Comment.ID
	a.Decider = c.deciderOf(decision.PointWorkflowPush)
	return c.ordered(a, q.Time), true
}

// validQuestionTarget reports whether the pusher Vraag h names a target git may see: a SHA, a
// worktree and a safe branch.
func validQuestionTarget(h protocol.Header) bool {
	return shaField.MatchString(h.Fields["sha"]) && h.Fields["worktree"] != "" && validBranch(h.Fields["branch"])
}

// answer resumes the session of the last turn when that is a Question with a session and an
// answer follows it. A session no run of this issue has resumes nothing: a Question carrying
// another issue's session never resumes that run, and neither does a Question without a session
// that is not the pusher's: both go back once. A Question on workflow-merge, decisions-change or
// ci-rerun goes to answerDecision first, whatever its fields: it never resumes a session.
func (c issueCtx) answer() (planned, bool) {
	q := lastTurn(c.hs)
	if q == nil || q.Header.Kind != protocol.KindQuestion {
		return planned{}, false
	}
	ans, ok := c.answerTo(q.Comment.ID)
	if !ok {
		return planned{}, false
	}
	if mergeQuestion(q.Header) || decisionsQuestion(q.Header) || ciRerunQuestion(q.Header) {
		return c.answerDecision(q)
	}
	if reason := q.Header.Fields["reason"]; reason != "" {
		// A Vraag of the controller (a hands Question). "geef terug" ends it with the original
		// reason, by a human's own choice: no investigation follows. Any other answer is "done".
		if isGiveBack(ans.Body, protocol.Heading("choice_give_back", c.repo.Language)) {
			return c.returned(reason, ""), true
		}
		if q.Header.Session == "" {
			return c.answerToController(q, ans)
		}
	}
	if q.Header.Session == "" {
		// A Vraag without a session that carries a sha is the pusher's. It reads the last answer,
		// not the first: a `push` after an answer that settled nothing still counts.
		if !pusherQuestion(q.Header) {
			return c.returned("reason_answer_no_session", ""), true
		}
		all := c.answersTo(q.Comment.ID)
		return c.pushAnswer(q, all[len(all)-1])
	}
	return c.resumeAnswer(q, ans)
}

// resumeAnswer resumes the session of Question q with answer ans, once per answer; a session no
// run of this issue has gives the issue back with reason_answer_no_run.
func (c issueCtx) resumeAnswer(q *parsed, ans Comment) (planned, bool) {
	key := triggerAnswer + ":" + strconv.FormatInt(ans.ID, 10)
	if c.spent(key) {
		return planned{}, false
	}
	run, ok := lastRunOf(c.repo.History, c.it.Issue, q.Header.Session)
	if !ok {
		// The Returned that follows is the last turn, so this goes back once.
		return c.returned("reason_answer_no_run", q.Header.Session), true
	}
	a := c.base
	a.Kind, a.Mode, a.Trigger, a.TriggerKey, a.Attempt = KindResume, modeResume, triggerAnswer, key, 1
	a.SessionID, a.CommentID = q.Header.Session, ans.ID
	a.Command, a.Branch = run.Command, run.Branch
	a.EventRef, a.EventAt = strconv.FormatInt(q.Comment.ID, 10), parseTime(ans.CreatedAt)
	ref := ans.URL
	if ref == "" {
		ref = strconv.FormatInt(ans.ID, 10)
	}
	a.Prompt = protocol.AnswerPrompt(q.Comment.Body, ans.Body, ref)
	a.Scores = answerScores(q, ans)
	return c.planned(a, parseTime(ans.CreatedAt)), true
}

// isGiveBack reports whether answer chooses option b of a hands Question: the letter b or the
// text of the option (optionB), whatever the case or the whitespace.
func isGiveBack(answer, optionB string) bool {
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	a := norm(answer)
	return a == "b" || a != "" && a == norm(optionB)
}

// answerToController acts on the answer "done" to a hands Question of the controller without a
// session: the action its restart key names begins again, rebuilt from the comment, the PR or the
// run row of that key. A start runs under answer:<answer id>; a push keeps the key of its target
// (the pusher reads the target from it), as attempt 1 when no row claimed it yet and as the next
// attempt after a row that failed. Restart never carries a command: a command goes through Judge
// again. A restart that is no trigger key gives reason_answer_no_session; one whose comment, PR or
// row is gone gives reason_answer_no_run, both once.
func (c issueCtx) answerToController(q *parsed, ans Comment) (planned, bool) {
	restart := q.Header.Fields["restart"]
	key := triggerAnswer + ":" + strconv.FormatInt(ans.ID, 10)
	if c.spent(key) {
		return planned{}, false
	}
	gone := c.returned("reason_answer_no_run", restart)
	if !restartKey.MatchString(restart) {
		return c.returned("reason_answer_no_session", ""), true
	}
	at := parseTime(ans.CreatedAt)
	kind, _, _ := strings.Cut(restart, ":")
	switch kind {
	case "handoff":
		return c.answerHandoff(restart, key, gone)
	case triggerPushAnswer:
		return c.answerPushAnswer(restart, ans, gone)
	case triggerMerge:
		return c.answerMerge(restart, at, gone)
	case triggerPush, triggerPushed:
		return c.pushRestart(restart, ans, gone)
	}
	return c.answerRow(restart, key, at, gone)
}

// answerHandoff restarts the Handoff of the restart key: judged again, under start key key.
func (c issueCtx) answerHandoff(restart, key string, gone planned) (planned, bool) {
	id, ok := triggerComment(restart)
	i := slices.IndexFunc(c.hs, func(p parsed) bool { return p.Comment.ID == id && p.Header.Kind == protocol.KindHandoff })
	if !ok || i < 0 {
		return gone, true
	}
	// A push of the Handoff keeps its own key: the pusher reads its target from push:<id>.
	pushKey := triggerPush + ":" + strconv.FormatInt(id, 10)
	if c.spent(pushKey) {
		return planned{}, false
	}
	return c.judgeHandoff(&c.hs[i], restart, key, pushKey)
}

// answerPushAnswer restarts a pushanswer key: the push again, or the pusher's Vraag answered again.
func (c issueCtx) answerPushAnswer(restart string, ans Comment, gone planned) (planned, bool) {
	if c.decisionsDown() {
		return planned{}, false // not "gone": the run stays open until [decisions] reads
	}
	id, ok := triggerComment(restart)
	first, found := c.comment(id)
	if !ok || !found {
		return gone, true
	}
	if c.spent(restart) {
		// A pushanswer row failed to start: the push of that key again.
		return c.pushRestart(restart, ans, gone)
	}
	var pq *parsed
	for i := range c.hs {
		if c.hs[i].Comment.ID < id && pusherQuestion(c.hs[i].Header) {
			pq = &c.hs[i]
		}
	}
	if pq == nil {
		return gone, true
	}
	p, ok := c.pushAnswer(pq, first)
	if !ok {
		return gone, true
	}
	return p, true
}

// answerMerge restarts the merge pusher of a merge key, at most twice. The restart key is always
// merge:<pr>:<head> (restartKey refuses the @ of a decision key), so the restart is never approved.
func (c issueCtx) answerMergeNow(restart string, at time.Time, gone planned) (planned, bool) {
	pr, head, _, ok := mergeRowKey(restart)
	i := slices.IndexFunc(c.it.PRs, func(p forge.PR) bool { return ok && p.Number == pr && p.HeadSHA == head })
	if i < 0 || !validBranch(c.it.PRs[i].HeadRef) {
		return gone, true
	}
	if !c.repo.WorkflowPush {
		return c.handsQuestion("reason_pusher_off", "", restart), true
	}
	n := c.attemptsOf(restart)
	if n >= 2 || c.startedSince(restart, at) || !orderGate(c.repo.orderClaim, c.it.PRs[i]) {
		return planned{}, false
	}
	return c.mergePush(c.it.PRs[i], n+1, at), true
}

// answerRow restarts the claimed action of a run row (own work): the same command, judged again.
func (c issueCtx) answerRow(restart, key string, at time.Time, gone planned) (planned, bool) {
	row, found := c.rowOf(restart)
	if !found {
		return gone, true
	}
	if j := Judge(row.Command, c.it.Issue, "", "", c.repo.Installed); j.Verdict != VerdictStart {
		return c.returned("reason_not_allowed", row.Command), true
	}
	a := c.base
	a.Kind, a.Mode, a.Trigger, a.TriggerKey, a.Attempt = KindStart, modeStart, row.Trigger, key, 1
	a.Command, a.Branch, a.Prompt = row.Command, row.Branch, row.Prompt
	if row.Mode == modeResume && row.SessionID != "" {
		a.Kind, a.Mode, a.SessionID = KindResume, modeResume, row.SessionID
	}
	return c.planned(a, at), true
}

// pushRestart plans the push of the trigger key restart again after the answer ans: attempt 1
// when no row claimed the key, the next attempt after a row that failed to start, and nothing
// once a row of the key started from the answer on (or both attempts are used).
func (c issueCtx) pushRestartNow(restart string, ans Comment, gone planned) (planned, bool) {
	t, ok := c.pushTargetOf(restart)
	if !ok {
		return gone, true
	}
	if !c.repo.WorkflowPush {
		return c.handsQuestion("reason_pusher_off", pushCommand(t.worktree), restart), true
	}
	n := c.attemptsOf(restart)
	if n >= 2 || c.startedSince(restart, parseTime(ans.CreatedAt)) {
		return planned{}, false
	}
	a := c.base
	a.Kind, a.Trigger, a.TriggerKey, a.Attempt = KindPush, t.trigger, restart, n+1
	a.Command, a.Worktree, a.Branch, a.CommentID, a.PermitSHA = cmdPush, t.worktree, t.branch, t.comment, t.permit
	a.Decider = c.deciderOf(decision.PointWorkflowPush)
	return c.ordered(a, t.at), true
}

// attemptsOf is the number of run rows of this issue with trigger key key.
func (c issueCtx) attemptsOf(key string) int {
	n := 0
	for _, r := range c.repo.History {
		if r.Issue == c.it.Issue && r.TriggerKey == key {
			n++
		}
	}
	return n
}

// startedSince reports whether a run row of key started at or after t: the answer already acted.
func (c issueCtx) startedSince(key string, t time.Time) bool {
	return slices.ContainsFunc(c.repo.History, func(r runs.Row) bool {
		return r.Issue == c.it.Issue && r.TriggerKey == key && !r.StartedAt.Before(t)
	})
}

// rowOf is the last run row of this issue with trigger key key.
func (c issueCtx) rowOf(key string) (runs.Row, bool) {
	for i := len(c.repo.History) - 1; i >= 0; i-- {
		if r := c.repo.History[i]; r.Issue == c.it.Issue && r.TriggerKey == key {
			return r, true
		}
	}
	return runs.Row{}, false
}

// answerTo returns the first comment after the one with id that can answer it: no 🚀, no
// protocol header, no artefact (protocol.IsAnswer).
func (c issueCtx) answerTo(id int64) (Comment, bool) {
	all := c.answersTo(id)
	if len(all) == 0 {
		return Comment{}, false
	}
	return all[0], true
}

// answersTo returns every comment after the one with id that can answer it (see answerTo),
// oldest first.
func (c issueCtx) answersTo(id int64) []Comment {
	var out []Comment
	after := false
	for _, com := range c.it.Comments {
		if after && !com.Rocket && protocol.IsAnswer(com.Body) {
			out = append(out, com)
		}
		after = after || com.ID == id
	}
	return out
}

// permissionResume resumes, once, the session of the issue's last run when permissionStop closed it:
// with the prompt that close kept on the row, under permission:<run id>. Only a closed row carries a
// prompt, and only a run with a session waits on a permission. The resume row is then the issue's
// last, so the rule does not fire again; a resume that failed to start is retry's.
func (c issueCtx) permissionResume() (planned, bool) {
	last, ok := lastIssueRow(c.repo.History, c.it.Issue)
	if !ok || last.PermissionPrompt == "" {
		return planned{}, false
	}
	a := c.base
	a.Kind, a.Mode, a.Trigger, a.Attempt = KindResume, modeResume, triggerPermission, 1
	a.TriggerKey = triggerPermission + ":" + strconv.FormatInt(last.ID, 10)
	a.SessionID, a.Command, a.Branch, a.Cause = last.SessionID, last.Command, last.Branch, last.Cause
	a.Prompt = last.PermissionPrompt
	if last.AllowRule != "" {
		// The rule of an allow decision rides on this one launch only (#1082).
		a.Allow = []string{last.AllowRule}
	}
	return c.planned(a, last.EndedAt), true
}

// lastIssueRow returns the last row of the history on issue.
func lastIssueRow(history []runs.Row, issue int) (runs.Row, bool) {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Issue == issue {
			return history[i], true
		}
	}
	return runs.Row{}, false
}

// repairResume resumes the run that wrote the push handoff when the last turn is the pusher's 🤖 Herstel
// of the token login (a red policy or lint step of the branch), once per Herstel under
// repair:<id>. It waits while the issue has an open run: settle closes the push row on the
// Herstel in the same tick, and next still sees it open. Past maxRepairRuns rounds without green
// (repairRounds, the current Herstel counted) the issue goes back with reason_pusher_red_ceiling;
// without the handoff run or its session with reason_pusher_red. Both carry the push command of
// the Herstel's worktree; the step and the reason stand in the Herstel above it.
func (c issueCtx) repairResume() (planned, bool) {
	h := lastTurn(c.hs)
	if h == nil || !pusherRepair(h.Header) || h.Comment.Author != c.repo.Snapshot.TokenLogin {
		return planned{}, false
	}
	key := triggerRepair + ":" + strconv.FormatInt(h.Comment.ID, 10)
	if c.spent(key) || hasOpenRun(c.repo.History, c.it.Issue) {
		return planned{}, false
	}
	worktree := h.Header.Fields["worktree"]
	if c.repairRounds() > maxRepairRuns {
		return c.returned("reason_pusher_red_ceiling", pushCommand(worktree)), true
	}
	run, ok := c.handoffRunBefore(h.Time)
	if !ok || run.SessionID == "" {
		return c.returned("reason_pusher_red", pushCommand(worktree)), true
	}
	a := c.base
	a.Kind, a.Mode, a.Trigger, a.TriggerKey, a.Attempt = KindResume, modeResume, triggerRepair, key, 1
	a.SessionID, a.CommentID = run.SessionID, h.Comment.ID
	a.Command, a.Branch = run.Command, run.Branch
	a.Prompt = repairPrompt(h, c.repo.Language)
	return c.planned(a, h.Time), true
}

// repairPrompt is the order of a repair resume: the prompt_pusher_repair heading, the red step,
// the after and lane fields of the Herstel to carry over, the fenced reason of the Herstel and its URL. The diff stays in the comment and the worktree.
func repairPrompt(h *parsed, language string) string {
	parts := []string{protocol.Heading("prompt_pusher_repair", language)}
	// A red roborev step is mended by a review, not by a commit (pusher.StepRoborev).
	if h.Header.Fields["step"] == "roborev" {
		parts = append(parts, protocol.Heading("prompt_pusher_repair_roborev", language))
	}
	// after and lane of the Herstel belong in the new handoff: without after the pusher has
	// nothing to continue with on the build route, where no PR exists yet.
	var carry []string
	for _, f := range []string{"after", "lane"} {
		if v := h.Header.Fields[f]; v != "" {
			carry = append(carry, "`"+f+": "+v+"`")
		}
	}
	if len(carry) > 0 {
		parts = append(parts, protocol.Heading("prompt_pusher_repair_carry", language)+" "+strings.Join(carry, ", "))
	}
	parts = append(parts, "**"+protocol.Heading("question_push_step", language)+":** "+h.Header.Fields["step"])
	if why := fencedReason(h.Comment.Body); why != "" {
		parts = append(parts, why)
	}
	return strings.Join(append(parts, h.Comment.URL), "\n\n")
}

// fencedReason returns the first ```text block of body, fences included: the reason the pusher
// wrote under the red step (redLines). "" when body has none.
func fencedReason(body string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	for i, line := range lines {
		fence, ok := strings.CutSuffix(line, "text")
		if !ok || len(fence) < 3 || strings.Trim(fence, "`") != "" {
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			if lines[j] == fence {
				return strings.Join(lines[i:j+1], "\n")
			}
		}
		return ""
	}
	return ""
}

// repairRounds counts the Herstel rounds of the issue without green in between: the push rows
// (key push:<id> or pushed:<id>, no merge pusher) from new to old, skipping a failed start and the open row,
// counting each that closed as handoff without a pushed SHA (it ended in a Herstel) and each that
// closed as question on which a human said no (tick's Herstel followed; repairRound). It stops at
// the first row that ended otherwise (pushed, a question without a no, returned), and at a row
// that started before the last Returned of the token login: after a hand-back the count starts again.
func (c issueCtx) repairRounds() int {
	var handBack time.Time
	for _, p := range c.hs {
		if p.Header.Kind == protocol.KindReturned && p.Comment.Author == c.repo.Snapshot.TokenLogin && p.Time.After(handBack) {
			handBack = p.Time
		}
	}
	n := 0
	until := endOfTime
	for i := len(c.repo.History) - 1; i >= 0; i-- {
		row := c.repo.History[i]
		if row.Issue != c.it.Issue || !isPush(row) || !pushTriggered(row.TriggerKey) ||
			row.Open || row.Outcome == runs.StartFailed {
			continue
		}
		if row.StartedAt.Before(handBack) || !c.repairRound(row, until) {
			break
		}
		n, until = n+1, row.StartedAt
	}
	return n
}

// handoffRunBefore returns the run that wrote the push handoff a Herstel at t answers: the last
// push row of the issue that started before t names its Handoff comment (push:<id>), or the
// pusher Vraag after it (pushed:<id>), and the run
// is the last of this issue on this host (Node "") that closed as handoff, is no push row and
// started before that comment, the rule by which the pusher finds the worktree
// (runs.LastHandoffWorkspace). A Handoff carries no session footer, so the history is the only
// way to the session.
func (c issueCtx) handoffRunBefore(t time.Time) (runs.Row, bool) {
	var com Comment
	found := false
	for i := len(c.repo.History) - 1; i >= 0 && !found; i-- {
		row := c.repo.History[i]
		if row.Issue != c.it.Issue || !isPush(row) || !pushTriggered(row.TriggerKey) || !row.StartedAt.Before(t) {
			continue
		}
		id, ok := triggerComment(row.TriggerKey)
		if !ok {
			return runs.Row{}, false
		}
		if com, found = c.comment(id); !found {
			return runs.Row{}, false
		}
	}
	if !found {
		return runs.Row{}, false
	}
	handoffAt := parseTime(com.CreatedAt)
	for i := len(c.repo.History) - 1; i >= 0; i-- {
		row := c.repo.History[i]
		if row.Issue == c.it.Issue && row.Node == "" && row.Outcome == runs.Handoff && !isPush(row) && row.StartedAt.Before(handoffAt) {
			return row, true
		}
	}
	return runs.Row{}, false
}

// pushTriggered reports whether key is the key of a push row of a handoff (push:<id>) or of a push
// by hand (pushed:<id>): the rows a Herstel can follow.
func pushTriggered(key string) bool {
	return strings.HasPrefix(key, triggerPush+":") || strings.HasPrefix(key, triggerPushed+":")
}

// lastRunOf returns the last row of the history on issue with session that ran it: a processless
// row (a decision row shares the session of the run that asked) has no profile, node or workplace.
func lastRunOf(history []runs.Row, issue int, session string) (runs.Row, bool) {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Issue == issue && history[i].SessionID == session && !processless(history[i]) {
			return history[i], true
		}
	}
	return runs.Row{}, false
}

// closeCheck starts the end command after a PR merged that does not close the issue, once
// per PR, when the issue was under the controller (a Started) before the merge. A
// dependabot-repair issue gets none: the job's Run closes it.
func (c issueCtx) closeCheck() (planned, bool) {
	if c.noMerge() {
		return planned{}, false
	}
	for _, pr := range c.it.PRs {
		if pr.Closes || pr.State != "MERGED" || !c.startedBefore(pr.MergedAt) {
			continue
		}
		key := triggerClose + ":" + strconv.Itoa(pr.Number)
		if c.spent(key) {
			continue
		}
		a := c.fresh(triggerClose, key, cmdClose+" "+strconv.Itoa(c.it.Issue), closeBranch(c.it.Issue, pr.Number))
		return c.planned(a, c.it.ItemUpdatedAt), true
	}
	return planned{}, false
}

// closeBranchPrefix starts the branch of a close check (closeBranch).
const closeBranchPrefix = triggerClose + "/"

// closeBranch is the branch of the close check after PR pr of issue: closecheck/issue-<N>-pr-<pr>.
// No one pushes it, so the workplace makes it new from origin/<default branch>, and the check
// reads the skills of the default branch, not those of the issue branch, which lacks a skill fix
// merged after it and stays on its last commit once origin deleted it (#416). One per PR: a
// worktree of an earlier check never holds a later one.
func closeBranch(issue, pr int) string {
	return closeBranchPrefix + "issue-" + strconv.Itoa(issue) + "-pr-" + strconv.Itoa(pr)
}

// IssueBranches is per issue the branch of its last run in history (ordered by id), whose PRs
// gather reads. A scheduled run has no issue, and a close check leaves the branch of the run
// before it: its own branch has no PR, and the PRs of the issue stay on the issue branch.
func IssueBranches(history []runs.Row) map[int]string {
	out := map[int]string{}
	for _, r := range history {
		if r.Schedule != "" || strings.HasPrefix(r.Branch, closeBranchPrefix) {
			continue
		}
		out[r.Issue] = r.Branch
	}
	return out
}

func (c issueCtx) startedBefore(t time.Time) bool {
	for _, p := range c.hs {
		if p.Header.Kind == protocol.KindStarted && p.Time.Before(t) {
			return true
		}
	}
	return false
}

// newIssue starts an issue without any protocol comment on its own branch; a Parked or Rebased
// is a status note and does not count, so an issue the tick parked starts once it is unparked.
// An active blocker parks the issue instead, or only holds it when its own Parked already
// stands. A dependabot-repair issue with a marker dependabotStart can read is that rule's, also
// once its key is spent.
func (c issueCtx) newIssue() (planned, bool) {
	key := "start:" + strconv.Itoa(c.it.Issue)
	if _, claimed := c.repairMarker(); claimed || !onlyStatusNotes(c.hs) || c.spent(key) {
		return planned{}, false
	}
	if c.active() {
		return c.parkOrHold(), true
	}
	a := c.fresh(triggerHandoff, key, cmdStartIssue+" "+strconv.Itoa(c.it.Issue), c.issueBranch())
	return c.planned(a, c.it.ItemUpdatedAt), true
}

// handoff acts on the last turn when that is a Handoff without 🚀 whose trigger has no run:
// it goes back when it does not read, names another issue, is not for a headless run or
// names a branch git must not see; waits for the night; parks an executing command with an
// active blocker, or only holds it when its own Parked already stands; else starts.
func (c issueCtx) handoff() (planned, bool) {
	p := lastTurn(c.hs)
	if p == nil || p.Header.Kind != protocol.KindHandoff || p.Comment.Rocket {
		return planned{}, false
	}
	key := triggerHandoff + ":" + strconv.FormatInt(p.Comment.ID, 10)
	pushKey := triggerPush + ":" + strconv.FormatInt(p.Comment.ID, 10)
	if c.spent(key) || c.spent(pushKey) {
		return planned{}, false
	}
	return c.judgeHandoff(p, key, key, pushKey)
}

// judgeHandoff judges the Handoff p and acts on it. restart is the handoff key a hands Question
// of it carries; startKey and pushKey are the trigger keys of the start and of the push it plans:
// the handoff's own keys on the first look, answer:<id> when the human answered a hands Question.
func (c issueCtx) judgeHandoff(p *parsed, restart, startKey, pushKey string) (planned, bool) {
	ho, err := protocol.ParseHandoff(p.Header)
	if err != nil {
		return c.returned("reason_bad_handoff", strings.TrimPrefix(err.Error(), protocol.ErrHandoff.Error()+": ")), true
	}
	if ho.Issue != c.it.Issue {
		return c.returned("reason_not_allowed", ho.Next), true
	}
	j, skip := judgeHandoff(c.repo, c.it.Issue, ho)
	if pl, ok, done := c.handoffVerdict(p, ho, &j, restart); done {
		return pl, ok
	}
	if pl, ok, done := c.handoffGuards(p, ho, j); done {
		return pl, ok
	}
	if j.Verdict == VerdictPush {
		return c.pushOrWait(p, ho, pushKey)
	}
	branch := ho.Branch
	if branch == c.repo.DefaultBranch {
		branch = c.issueBranch()
	}
	a := c.fresh(triggerHandoff, startKey, j.Command, branch)
	a.CommentID, a.Native, a.Skip = p.Comment.ID, j.Native, skip
	if j.Verdict == VerdictBrainstorm {
		return c.designDecide(a, p)
	}
	return c.planned(a, p.Time), true
}

// handoffVerdict acts on the verdict of the judged Handoff p; done is false when the handoff
// goes on to the guards (j.Command may then be set).
func (c issueCtx) handoffVerdict(p *parsed, ho protocol.Handoff, j *Judgement, restart string) (_ planned, ok, done bool) {
	switch j.Verdict {
	case VerdictEnd:
		if c.awaitsPR(p.Time) {
			return planned{}, false, true
		}
		if pr, ok := c.closedUnmerged(p.Time); ok {
			return c.returned("reason_pr_closed_unmerged", strconv.Itoa(pr.Number)), true, true
		}
		// The end command closes this issue; its argument never comes from the comment.
		j.Command = cmdClose + " " + strconv.Itoa(c.it.Issue)
	case VerdictBrainstorm:
		// The agent's design point goes on to the guards; designDecide comes after them.
		if c.designByAgent() {
			return planned{}, false, false
		}
		return c.returned("reason_needs_brainstorm", ""), true, true
	case VerdictInteractive:
		return c.returned("reason_interactive", ""), true, true
	case VerdictRejected:
		if fields := strings.Fields(ho.Next); len(fields) > 0 && fields[0] == cmdPush {
			return c.returned("reason_bad_handoff", j.Arg), true, true
		}
		return c.returned("reason_not_allowed", j.Arg), true, true
	case VerdictSkillMissing:
		return c.handsQuestion("reason_skill_missing", j.Arg, restart), true, true
	case VerdictPush:
		if reason := c.pushRefused(p.Header.Session); reason != "" {
			if reason == "reason_pusher_off" {
				return c.handsQuestion(reason, pushCommand(ho.Worktree), restart), true, true
			}
			return c.returned(reason, pushCommand(ho.Worktree)), true, true
		}
	}
	return planned{}, false, false
}

// handoffGuards holds back or sends back a Handoff whose verdict let it start: a bad branch, the
// night, an active blocker, a repeated handoff. done is false when none applies.
func (c issueCtx) handoffGuards(p *parsed, ho protocol.Handoff, j Judgement) (_ planned, ok, done bool) {
	if !validBranch(ho.Branch) {
		return c.returned("reason_bad_handoff", "branch "+ho.Branch), true, true
	}
	if j.Verdict == VerdictPush && ho.Branch == c.repo.DefaultBranch {
		// The pusher pushes the branch of the work, never the default branch.
		return c.returned("reason_bad_handoff", "branch "+ho.Branch), true, true
	}
	if ho.When == "night" && !InNight(c.night, c.now) {
		return c.deferred("night"), true, true
	}
	if !SpecPhase(j.Command) && c.active() {
		return c.parkOrHold(), true, true
	}
	if Executing(j.Command) && c.repeatsHandoff(p) {
		return c.returned("reason_repeat_handoff", ""), true, true
	}
	return planned{}, false, false
}

// repeatsHandoff reports whether the handoff p is the previous Handoff again, word for word,
// while that one's run has already ended: a run that waits for something the tick cannot see
// (a PR of another issue, without a blocked_by relation) writes the same handoff and, started
// again, writes it once more. A run that made progress writes another State or Context, so the
// text differs.
func (c issueCtx) repeatsHandoff(p *parsed) bool {
	var prev *parsed
	for i := range c.hs {
		if c.hs[i].Comment.ID == p.Comment.ID {
			break
		}
		if c.hs[i].Header.Kind == protocol.KindHandoff {
			prev = &c.hs[i]
		}
	}
	if prev == nil || prev.Comment.Body != p.Comment.Body {
		return false
	}
	return c.spent(triggerHandoff + ":" + strconv.FormatInt(prev.Comment.ID, 10))
}

// awaitsPR reports whether an end-of-chain handoff posted at t leaves the end to a PR: an open
// PR waits for green and its merge, and a PR that merged from t on already went to the
// close-check. A PR closed without a merge does not wait: closedUnmerged sends the handoff
// back. Without either, nothing would ever start the end command, so the handoff starts it.
func (c issueCtx) awaitsPR(t time.Time) bool {
	return slices.ContainsFunc(c.it.PRs, func(pr forge.PR) bool {
		return pr.State == "OPEN" || !pr.MergedAt.IsZero() && !pr.MergedAt.Before(t)
	})
}

// closedUnmerged returns a PR that closed without a merge from t on: the end handoff has no
// merge to wait for, and nothing else would ever act on it.
func (c issueCtx) closedUnmerged(t time.Time) (forge.PR, bool) {
	i := slices.IndexFunc(c.it.PRs, func(pr forge.PR) bool {
		return pr.State == "CLOSED" && pr.MergedAt.IsZero() && !pr.ClosedAt.IsZero() && !pr.ClosedAt.Before(t)
	})
	if i < 0 {
		return forge.PR{}, false
	}
	return c.it.PRs[i], true
}

// pushCommand is what a user runs to push the worktree by hand: the Teruggegeven of a refused
// push carries it where the pusher's own 🤖 Vraag would.
func pushCommand(worktree string) string {
	return "cd " + shellWord(worktree) + " && git push -u origin HEAD"
}

var plainShellWord = regexp.MustCompile(`^[A-Za-z0-9_./@%+=:,-]+$`)

// shellWord is s as one word for a POSIX shell: a plain path stays as it is, any other is
// single-quoted.
func shellWord(s string) string {
	if plainShellWord.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// pushRefused is the heading key of the reason the pusher cannot take the push the handoff of
// session asks for, "" when it can: [dispatch.workflow_push] is not configured, or the run
// that wrote the handoff ran on another node, whose worktree this host cannot push. A session
// without a run of this issue is taken as this host's.
func (c issueCtx) pushRefused(session string) string {
	if !c.repo.WorkflowPush {
		return "reason_pusher_off"
	}
	if run, ok := lastRunOf(c.repo.History, c.it.Issue, session); ok && run.Node != "" {
		return "reason_pusher_node"
	}
	return ""
}

// push is the KindPush of the handoff in p. It starts no session and takes no slot; the brake
// still holds it back for a pause or a closed usage brake.
func (c issueCtx) push(p *parsed, ho protocol.Handoff, key string) planned {
	a := c.base
	a.Kind, a.Trigger, a.TriggerKey, a.Attempt = KindPush, triggerPush, key, 1
	a.Command, a.Worktree, a.Branch, a.CommentID = cmdPush, ho.Worktree, ho.Branch, p.Comment.ID
	a.Decider = c.deciderOf(decision.PointWorkflowPush)
	return c.ordered(a, p.Time)
}

// mergePush is the KindPush of the merge pusher for pr on its head: no worktree, no permit, the
// PR's branch as the row's branch so the row owns the PR. The brake treats it as a push.
func (c issueCtx) mergePush(pr forge.PR, attempt int, at time.Time) planned {
	a := c.base
	a.Kind, a.Trigger, a.TriggerKey, a.Attempt = KindPush, triggerMerge, mergeKey(pr.Number, pr.HeadSHA), attempt
	a.Command, a.Branch, a.PR, a.HeadSHA, a.PRURL = cmdPush, pr.HeadRef, pr.Number, pr.HeadSHA, pr.URL
	a.Decider = c.deciderOf(decision.PointWorkflowMerge)
	return c.ordered(a, at)
}

// mergeRowPush is mergePush, or with approved the merge pusher after a human yes: trigger
// decision, the decision key of workflow-merge for pr on its head, Approved, so the pusher
// merges without asking again, and a human as decider, whose answer the key stands for.
func (c issueCtx) mergeRowPush(pr forge.PR, approved bool, attempt int, at time.Time) planned {
	p := c.mergePush(pr, attempt, at)
	if approved {
		p.Trigger, p.Approved, p.Decider = triggerDecision, true, string(decision.KindHuman)
		p.TriggerKey = decision.Key(decision.PointWorkflowMerge, decision.ObjectPR(pr.Number, pr.HeadSHA))
	}
	return p
}

// pushAnswer is the KindPush for the answer `push` or `yes` (permitsPush) to a pusher 🤖 Vraag: a Vraag without a
// session whose fields name the SHA, the worktree and the branch of the red push. Any other
// answer resumes nothing, as there is no session: it is always a KindPushRecover (apply checks
// whether the branch already stands on the SHA and answers in plain language). A SHA that is none, or a branch git must not see, gives no action.
//
// The SHA is the object of the row that asked the Vraag (permitSHA), not its sha field; a Vraag
// whose asking row recorded none gives the issue back with reason_answer_no_object. The push of
// `push` carries the human yes as its Decision; a push_recover the record without its answer.
func (c issueCtx) pushAnswerNow(q *parsed, ans Comment) (planned, bool) {
	worktree, branch := q.Header.Fields["worktree"], q.Header.Fields["branch"]
	key := triggerPushAnswer + ":" + strconv.FormatInt(ans.ID, 10)
	if c.spent(key) || !validQuestionTarget(q.Header) {
		return planned{}, false
	}
	row, asked := c.askingPushRow(q.Time)
	sha, ok := rowPermit(row, q.Header)
	if !asked || !ok {
		return c.returned("reason_answer_no_object", ""), true
	}
	if !c.repo.WorkflowPush {
		return c.handsQuestion("reason_pusher_off", pushCommand(worktree), key), true
	}
	a := c.base
	a.Trigger, a.TriggerKey, a.Attempt = triggerPushAnswer, key, 1
	a.Command, a.Worktree, a.Branch, a.CommentID, a.PermitSHA = cmdPush, worktree, branch, ans.ID, sha
	a.Decider = c.deciderOf(decision.PointWorkflowPush)
	a.EventRef, a.EventAt = strconv.FormatInt(q.Comment.ID, 10), parseTime(ans.CreatedAt)
	record := askedOf(row, sha, q, ans)
	if permitsPush(ans.Body) {
		a.Kind, a.Decision = KindPush, withAnswer(*record, decision.AnswerYes)
		return c.ordered(a, parseTime(ans.CreatedAt)), true
	}
	a.After, a.Asked, a.AskingRunID = q.Header.Fields["after"], record, row.ID
	a.Kind, a.AnswerText, a.Lane = KindPushRecover, strings.TrimSpace(ans.Body), q.Header.Fields["lane"]
	a.Step, a.QuestionURL = q.Header.Fields["step"], cmp.Or(q.Header.Fields["vraag"], q.Comment.URL)
	return c.ordered(a, parseTime(ans.CreatedAt)), true
}

// shaField is a git object name as the pusher's Vraag carries it.
var shaField = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// permitAnswer reports whether body is the answer `push`, in any case and with a closing
// full stop or exclamation mark.
func permitAnswer(body string) bool {
	return strings.EqualFold(strings.TrimRight(strings.TrimSpace(body), ".!"), "push")
}

// branchName is the shape of a handoff branch: the branch reaches git as an argument.
var branchName = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

// ValidBranch is validBranch for the cli layer, which measures the PRs of such branches.
func ValidBranch(branch string) bool { return validBranch(branch) }

// validBranch reports whether branch is safe to pass to git: a plain ref name that does not
// start with - (an option) and holds no .. (a range).
func validBranch(branch string) bool {
	return branchName.MatchString(branch) && !strings.HasPrefix(branch, "-") && !strings.Contains(branch, "..")
}

// active reports whether a blocker of the item is still active: open and without a merged
// PR. A blocker closed without a merge has lapsed.
func (c issueCtx) active() bool {
	return len(c.activeBlockers()) > 0
}

func (c issueCtx) activeBlockers() []string { return activeBlockers(c.it) }

// activeBlockers names the active blockers of it in BlockedBy order, as
// "<repo>#<n> (<status>)", or "<repo>#<n>" for a blocker that is not on the board.
func activeBlockers(it Item) []string {
	var out []string
	for _, b := range issuestate.ActiveBlockers(it.BlockedBy) {
		name := b.Repo + "#" + strconv.Itoa(b.Issue)
		if b.Status != "" {
			name += " (" + b.Status + ")"
		}
		out = append(out, name)
	}
	return out
}

// ownParked reports whether the last protocol comment (Rebased does not count) is a Parked
// by the token login: the tick parked the item itself.
func (c issueCtx) ownParked() bool { return ownParkedBy(c.hs, c.repo.Snapshot.TokenLogin) }

// ownParkedBy reports whether the last protocol comment of hs (Rebased does not count) is a
// Parked by login, legacy or not. The precheck (readOwnParked) uses ownLegacyParkedBy.
func ownParkedBy(hs []parsed, login string) bool {
	p := lastProtocol(hs)
	return p != nil && p.Header.Kind == protocol.KindParked && p.Comment.Author == login
}

// waitRule handles a Controller item that waits. With blocked_external it waits for something
// outside the repo: nothing starts, goes back or moves, and idle does not count it, until the
// label is off (waitsweep takes it off after an until date). A run that closes for a fix-pr start
// is work under way and goes on. A parked item whose blocker is done is unparked in place. done
// is false for any other item.
func (c issueCtx) waitRule(out []planned, fix *fixPRStart) (_ []planned, done bool) {
	if fix == nil && c.hasExternal() {
		return out, true
	}
	if p, ok := c.keptUnpark(fix); ok {
		return append(out, p), true
	}
	return out, false
}

// keptUnpark takes the blocked_issue label off an item the tick parked on Controller once its
// blocker is done. The Handoff starts in the tick after, when the label is gone and the change
// has moved the fingerprint.
func (c issueCtx) keptUnpark(fix *fixPRStart) (planned, bool) {
	if fix != nil || c.active() || !c.parkedOnController() {
		return planned{}, false
	}
	a := c.board(KindUnpark)
	a.Kept = true
	return planned{Action: a}, true
}

// parkedOnController reports whether the tick parked this item and left it on Controller: the
// blocked_issue label stands on a Controller item with its own Parked. waitRule holds an item
// with blocked_external before it gets here.
func (c issueCtx) parkedOnController() bool {
	l := c.repo.Labels
	return c.it.Status == statusController && l.BlockedIssue != "" &&
		slices.Contains(c.it.Labels, l.BlockedIssue) && c.ownParked()
}

// hasExternal reports whether the blocked_external label stands on the item. Case does not count,
// as in waitsweep.
func (c issueCtx) hasExternal() bool {
	_, ok := repoconfig.FoldIndex(c.it.Labels, c.repo.Labels.BlockedExternal)
	return ok
}

// ownLegacyParked is ownParked for a Parked without `stays: controller`: the old parking, which
// moved the item to To do. A Parked that stays on Controller is no reason to unpark.
func (c issueCtx) ownLegacyParked() bool {
	return ownLegacyParkedBy(c.hs, c.repo.Snapshot.TokenLogin)
}

// ownLegacyParkedBy reports whether the last protocol comment of hs is a Parked by login that
// lacks `stays: controller`.
func ownLegacyParkedBy(hs []parsed, login string) bool {
	return ownParkedBy(hs, login) && !protocol.ParkedStaysOnController(lastProtocol(hs).Header)
}

// lastProtocol returns the last protocol comment that is no Rebased and no Decision, nil when
// there is none.
func lastProtocol(hs []parsed) *parsed {
	for i := len(hs) - 1; i >= 0; i-- {
		if k := hs[i].Header.Kind; k != protocol.KindRebased && k != protocol.KindDecision {
			return &hs[i]
		}
	}
	return nil
}

// onlyStatusNotes reports whether hs holds no protocol comment besides a Parked or a Rebased.
func onlyStatusNotes(hs []parsed) bool {
	return !slices.ContainsFunc(hs, func(p parsed) bool {
		return p.Header.Kind != protocol.KindParked && p.Header.Kind != protocol.KindRebased
	})
}

// parkOrHold parks the item for its active blockers, or only holds it when its own Parked
// already stands.
func (c issueCtx) parkOrHold() planned {
	if c.ownParked() {
		return planned{Action: c.board(KindHold)}
	}
	a := c.board(KindPark)
	a.Blockers = c.activeBlockers()
	return planned{Action: a}
}

// lastTurn returns the last protocol comment that is a turn: a Rebased, a Parked or a Decision
// is a status note and does not hide a Handoff or Question.
func lastTurn(hs []parsed) *parsed {
	for i := len(hs) - 1; i >= 0; i-- {
		if k := hs[i].Header.Kind; k != protocol.KindRebased && k != protocol.KindParked && k != protocol.KindDecision {
			return &hs[i]
		}
	}
	return nil
}

// spent reports whether a run of the repo already has this trigger key.
func (c issueCtx) spent(key string) bool { return spentKey(c.repo.History, key) }

func spentKey(history []runs.Row, key string) bool {
	return slices.ContainsFunc(history, func(row runs.Row) bool { return row.TriggerKey == key })
}

func (c issueCtx) comment(id int64) (Comment, bool) {
	for _, com := range c.it.Comments {
		if com.ID == id {
			return com, true
		}
	}
	return Comment{}, false
}

// fresh is a first start of command on branch, with the controller-run prompt.
func (c issueCtx) fresh(trigger, key, command, branch string) Action {
	a := c.base
	a.Kind, a.Mode, a.Trigger, a.TriggerKey, a.Attempt = KindStart, modeStart, trigger, key, 1
	a.Command, a.Branch = command, branch
	a.Prompt = command + " (issue #" + strconv.Itoa(c.it.Issue) + ", controller-run)"
	return a
}

// issueBranch is issue-<N>-<slug of the title>, or issue-<N> when the title gives no slug.
func (c issueCtx) issueBranch() string {
	branch := "issue-" + strconv.Itoa(c.it.Issue)
	if slug := Slug(c.it.Title); slug != "" {
		branch += "-" + slug
	}
	return branch
}

// handsQuestion is a 🤖 Question with need: do in place of a Returned, for an issue without an
// open run: restart is the trigger key that begins again after the human's answer.
func (c issueCtx) handsQuestion(reason, arg, restart string) planned {
	a := c.base
	a.Kind, a.Reason, a.ReasonArg, a.Restart = KindHandsQuestion, reason, arg, restart
	return planned{Action: a}
}

func (c issueCtx) returned(reason, arg string) planned {
	a := c.base
	a.Kind, a.Reason, a.ReasonArg = KindReturn, reason, arg
	return planned{Action: a}
}

// board is a park, hold or unpark of the item's board item.
func (c issueCtx) board(kind Kind) Action {
	a := c.base
	a.Kind, a.ItemID = kind, c.it.ItemID
	return a
}

func (c issueCtx) deferred(reason string) planned {
	a := c.base
	a.Kind, a.Reason = KindDefer, reason
	return planned{Action: a}
}

// planned orders a start or resume by the item's Priority band, prio weight and the time of its trigger.
// It places the run first: a placement that cannot be made defers the start instead, and so does
// the choice to wait for the end of the usage week (afterWeek).
func (c issueCtx) planned(a Action, at time.Time) planned {
	profile, node, reason := c.placement(a)
	if wait := c.afterWeek(); wait != "" {
		reason = wait
	}
	if reason != "" {
		d := c.deferred(reason)
		d.fixDeferred = a.Trigger == triggerFixPR
		return d
	}
	a.Profile, a.Node = profile, node
	p := c.ordered(a, at)
	p.software, p.node, p.holdsSlot = a.Profile == ProfileSoftware, a.Node, a.Trigger == triggerUsage
	p.reserve = c.reservesSlot(a, p.holdsSlot)
	return p
}

// reservesSlot reports whether the start a must leave one slot free for milestone work: a start
// of an item that is no milestone work, no P0 and has no prio weight, in a repo with milestones.
// A fix-pr start and a start that already holds its slot never reserve.
func (c issueCtx) reservesSlot(a Action, holdsSlot bool) bool {
	return a.Kind == KindStart && a.Trigger != triggerFixPR && !holdsSlot &&
		c.it.RepoMilestones && !c.it.OpenMilestone && c.it.PrioWeight <= 0 && PriorityBand(c.it.Priority) != 0
}

// ordered is a with what orders it among the starts: the band of the item's Priority, its prio
// weight and at. A push orders by it too, so it does not fall behind weighted starts.
func (c issueCtx) ordered(a Action, at time.Time) planned {
	return planned{Action: a, band: PriorityBand(c.it.Priority), weight: c.it.PrioWeight, at: at}
}

// deciderOf is the effective decider of point as the pusher flag spells it; "" when [decisions]
// does not name the point, so the pusher behaves as before the decision points.
func (c issueCtx) deciderOf(point string) string {
	return string(c.repo.Deciders[point])
}

// decisionsDown reports whether [decisions] could not be read this tick: no decision point acts.
func (c issueCtx) decisionsDown() bool {
	return c.repo.DecisionsErr != ""
}

// pushOrWait is the KindPush of a handoff, or nothing while [decisions] cannot be read.
func (c issueCtx) pushOrWait(p *parsed, ho protocol.Handoff, key string) (planned, bool) {
	if c.decisionsDown() {
		return planned{}, false
	}
	return c.push(p, ho, key), true
}

// pushAgain is pushAgainNow, or nothing while [decisions] cannot be read.
func (c issueCtx) pushAgain(row runs.Row) (planned, bool) {
	if c.decisionsDown() {
		return planned{}, false
	}
	return c.pushAgainNow(row)
}

// pushRestart is pushRestartNow, or nothing while [decisions] cannot be read.
func (c issueCtx) pushRestart(restart string, ans Comment, gone planned) (planned, bool) {
	if c.decisionsDown() {
		return planned{}, false
	}
	return c.pushRestartNow(restart, ans, gone)
}

// pushAnswer is pushAnswerNow, or nothing while [decisions] cannot be read.
func (c issueCtx) pushAnswer(q *parsed, ans Comment) (planned, bool) {
	if c.decisionsDown() {
		return planned{}, false
	}
	return c.pushAnswerNow(q, ans)
}

// answerMerge is answerMergeNow, or nothing while [decisions] cannot be read.
func (c issueCtx) answerMerge(restart string, at time.Time, gone planned) (planned, bool) {
	if c.decisionsDown() {
		return planned{}, false
	}
	return c.answerMergeNow(restart, at, gone)
}

// pushedByHand is pushedByHandNow, or nothing while [decisions] cannot be read.
func (c issueCtx) pushedByHand() (planned, bool) {
	if c.decisionsDown() {
		return planned{}, false
	}
	return c.pushedByHandNow()
}
