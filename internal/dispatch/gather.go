package dispatch

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// dispatchStatuses are the board statuses whose items the dispatcher always looks at:
// Controller, and On hold as a read-only remnant. The tick no longer sets On hold, but still
// unparks an issue that stands there. A To do item counts only with an own 🤖 Parked
// (Pre.ToDo).
var dispatchStatuses = map[string]bool{statusController: true, statusOnHold: true}

// InController reports per issue whether the controller holds it in pre: a dispatch status, or
// To do with the tick's own 🤖 Parked as last protocol comment (Pre.ToDo). An issue without a
// status is not in the controller.
func InController(pre Pre) func(issue int) bool {
	return func(issue int) bool {
		status := pre.Statuses[issue]
		return dispatchStatuses[status] || status == statusToDo && pre.ToDo[issue].OwnParked
	}
}

// ToDoMark is what the precheck knows of one open To do item without a needs_* or
// blocked_external label: whether its last protocol comment (Rebased does not count) is a
// 🤖 Parked of the token login, read from its comments when the issue had IssueUpdatedAt.
type ToDoMark struct {
	IssueUpdatedAt time.Time `json:"issue_updated_at"`
	OwnParked      bool      `json:"own_parked"`
}

// ToDoProbe is what Prepare needs to find the To do items the tick parked itself. Known are the
// marks of the previous precheck (TickState.ToDo): an item whose IssueUpdatedAt still equals
// its mark is not read again, since a new comment moves IssueUpdatedAt. TokenLogin is called
// only when an item must be read, Trust only for a protocol comment of another author. Trust
// also filters the comments of an item with a push row closed on a question (pushedQuestion),
// and Log takes the line of a forge error there; nil discards it.
type ToDoProbe struct {
	Known      map[int]ToDoMark
	TokenLogin func() (string, error)
	Trust      *Trust
	Log        io.Writer
}

// SameToDo reports whether two sets of marks are equal, comparing times as instants.
func SameToDo(a, b map[int]ToDoMark) bool {
	return maps.EqualFunc(a, b, func(x, y ToDoMark) bool {
		return x.OwnParked == y.OwnParked && x.IssueUpdatedAt.Equal(y.IssueUpdatedAt)
	})
}

// MergedHead is the head SHA of the merged PR of prs with the latest MergedAt, leaving out a
// PR from another repository; "" when none is merged.
func MergedHead(prs []forge.PR) string {
	var last forge.PR
	for _, p := range prs {
		if p.State == "MERGED" && !p.CrossRepo && (last.HeadSHA == "" || p.MergedAt.After(last.MergedAt)) {
			last = p
		}
	}
	return last.HeadSHA
}

// Pre is the first half of a gather: the board fields and PRs of the items, without comments.
type Pre struct {
	Repo  repoconfig.Repo
	Items []Item // board fields and PRs; no comments
	// Statuses is the Status name of every board item of the repo, in any status; an issue
	// without an item is missing. The fingerprint does not read it.
	Statuses map[int]string
	OpenRuns []runs.OpenRun
	// ScheduledPRs are the PRs of the branch of each open scheduled run, by branch.
	ScheduledPRs map[string][]forge.PR
	// AutoPRs are the open PRs no run made (CollectAutoPRs), by number: the candidates of
	// merge-auto. The caller sets them, only when merge-auto can touch a PR; the fingerprint reads
	// them.
	AutoPRs []forge.PR
	Stands  map[int64]workplace.Stand // per open run id, set by the caller; missing = not measurable
	Runs    map[int64]RunState        // per open run id, set by the caller; missing = not measured
	// Markers are the controller markers whose session's last run is in this repo; the
	// fingerprint and the boundaries of the precheck read them.
	Markers []park.Marker
	// Unreadable are the sessions with a marker file that does not read (#513).
	Unreadable []string
	// MarkersIncomplete is whether a node's markers could not be read this tick.
	MarkersIncomplete bool
	// PauseUntil is the end of the active pause flag; zero is no pause. It is in the fingerprint,
	// so a pause that ends makes the next tick gather.
	PauseUntil time.Time
	// ToDo is the mark of every open To do item of the repo without a needs_* or
	// blocked_external label (toDoCandidate); the caller saves it for the next precheck.
	ToDo map[int]ToDoMark
	// Blockers is the blocker graph of the prio weight (BlockerGraph of the whole board of the
	// repo, not only the items). Complete reads the weights with it; the fingerprint does not.
	Blockers map[int][]int
	// External is the issues of the repo that carry blocked_external (ExternalIssues), the stuck
	// work of the prio weight. Complete reads it with Blockers; the fingerprint does not.
	External map[int]bool
	// PushedIncomplete is whether a forge error left an item's PushedQuestion unread: no start of
	// a push by hand in this tick, and the caller does not save the fingerprint, so the next tick
	// reads it again.
	PushedIncomplete bool
	// Closed are the closed issues of a repo in label mode that still carry a status label
	// (closedLabelled), only read: the tick's status_cleanup removes the label. The fingerprint
	// reads them, so a repo where only such an issue changes is due.
	Closed []ClosedItem
}

// Prepare reads the board of repo and keeps the issues of repo.Slug whose Status is
// Controller or On hold, that are To do with the tick's own 🤖 Parked as last protocol comment,
// or that have an open run in open, sorted by issue. The To do items are found through probe
// (markToDo): only an item that changed since probe.Known costs a read of its comments.
// branches is per issue the branch of its last run (IssueBranches),
// open or closed: such an item also gets the PRs of that branch, merged with its closing PRs,
// so a merged PR that does not close the issue stays visible after its run closed. Each open
// scheduled run with a branch gets the PRs of that branch in ScheduledPRs: it has no board item.
// pushRows names the issues whose last run is a push row closed on a question
// (PushQuestionRows): such an item in Controller gets its PushedQuestion (pushedQuestion), at two
// forge calls. A forge error there fails nothing: the item keeps 0, the error goes to probe.Log
// and Pre.PushedIncomplete is set.
func Prepare(ctx context.Context, f forge.Forge, repo repoconfig.Repo, open []runs.OpenRun, branches map[int]string,
	pushRows map[int]bool, probe ToDoProbe) (Pre, error) {
	if repo.Board == nil && !repo.LabelStatus() {
		return Pre{}, fmt.Errorf("dispatch: %s: missing [forge.board]", repo.Slug)
	}
	board, err := f.BoardItems(ctx)
	if err != nil {
		return Pre{}, err
	}
	board, err = addRunItems(ctx, f, repo, open, board)
	if err != nil {
		return Pre{}, err
	}
	boardStatus, statuses := boardStatuses(board, repo.Slug)
	// An issue with an open run stays in, whatever its status: only settle closes that run,
	// and close-issue moves the item to Done before the tick sees the run end.
	hasRun := make(map[int]bool, len(open))
	for _, r := range open {
		if r.Schedule == "" { // a scheduled run has no issue
			hasRun[r.Issue] = true
		}
	}
	toDo, err := markToDo(ctx, f, repo, board, probe)
	if err != nil {
		return Pre{}, err
	}
	var items []Item
	pushedIncomplete := false
	for _, bi := range board {
		status := known(bi.Status)
		held := dispatchStatuses[status] || hasRun[bi.Issue] || status == statusToDo && toDo[bi.Issue].OwnParked
		if bi.Repo != repo.Slug || bi.Issue <= 0 || !held {
			continue
		}
		it, incomplete, err := prepareItem(ctx, f, repo, bi, status, branches, boardStatus, pushRows, probe)
		if err != nil {
			return Pre{}, err
		}
		pushedIncomplete = pushedIncomplete || incomplete
		items = append(items, it)
	}
	slices.SortFunc(items, func(x, y Item) int { return x.Issue - y.Issue })
	scheduledPRs, err := scheduledBranchPRs(ctx, f, open)
	if err != nil {
		return Pre{}, err
	}
	return Pre{Repo: repo, Items: items, Statuses: statuses, OpenRuns: open, ScheduledPRs: scheduledPRs, ToDo: toDo,
		Blockers: BlockerGraph(board, repo.Slug), External: ExternalIssues(board, repo.Slug, repo.Labels), PushedIncomplete: pushedIncomplete, Closed: closedLabelled(board, repo)}, nil
}

// addRunItems adds to board the issue of each open run that is not on it.
func addRunItems(ctx context.Context, f forge.Forge, repo repoconfig.Repo, open []runs.OpenRun, board []forge.BoardItem) ([]forge.BoardItem, error) {
	// An open run is closed only through its board item. A forge whose BoardItems lists a window
	// (GitLab: open issues and recently closed ones) can leave out the issue of an open run, so
	// that issue is read on its own: one IssueItem call per open run outside the list, none on
	// GitHub, where every issue of a run is on the board. An issue that does not exist, or
	// whose item is archived, stays out.
	onBoard := make(map[int]bool, len(board))
	for _, bi := range board {
		if bi.Repo == repo.Slug {
			onBoard[bi.Issue] = true
		}
	}
	for _, r := range open {
		if r.Issue <= 0 || onBoard[r.Issue] {
			continue
		}
		bi, ok, err := f.IssueItem(ctx, r.Issue)
		if errors.Is(err, forge.ErrIssueNotFound) {
			continue // a deleted issue: its run stays as it was, the tick goes on
		}
		if err != nil {
			return nil, err
		}
		if ok && !bi.Archived { // BoardItems lists no archived item, so neither does this
			board = append(board, bi)
			onBoard[r.Issue] = true
		}
	}
	return board, nil
}

// boardRef names an issue by repo and number.
type boardRef struct {
	repo  string
	issue int
}

// boardStatuses is the status of every board item by ref, and of the items of slug by issue.
func boardStatuses(board []forge.BoardItem, slug string) (map[boardRef]string, map[int]string) {
	// The status of every board item, before the dispatch filter: a blocker is usually not a
	// dispatch item.
	boardStatus := make(map[boardRef]string, len(board))
	statuses := map[int]string{}
	for _, bi := range board {
		if bi.Repo != "" && bi.Issue > 0 {
			status := known(bi.Status)
			boardStatus[boardRef{bi.Repo, bi.Issue}] = status
			if bi.Repo == slug {
				statuses[bi.Issue] = status
			}
		}
	}
	return boardStatus, statuses
}

// prepareItem is the Item of board item bi: its PRs (closing and of its last branch) and, in
// Controller after a push row, its PushedQuestion. incomplete is whether a forge error left
// that question unread.
func prepareItem(ctx context.Context, f forge.Forge, repo repoconfig.Repo, bi forge.BoardItem, status string,
	branches map[int]string, boardStatus map[boardRef]string, pushRows map[int]bool, probe ToDoProbe) (it Item, incomplete bool, err error) {
	it = Item{
		Issue: bi.Issue, Title: bi.Title, State: bi.IssueState, ItemID: bi.ItemID,
		Status: status, Priority: bi.Priority,
		ItemUpdatedAt: bi.ItemUpdatedAt, IssueUpdatedAt: bi.IssueUpdatedAt,
		Labels:    bi.Labels,
		BlockedBy: withStatus(bi.BlockedBy, func(bl forge.Blocker) string { return boardStatus[boardRef{bl.Repo, bl.Issue}] }),
		PRs:       bi.ClosingPRs,
	}
	if br := branches[bi.Issue]; br != "" {
		onBranch, err := f.BranchPRs(ctx, br)
		if err != nil {
			return it, false, err
		}
		it.PRs = mergePRs(bi.ClosingPRs, onBranch)
	}
	slices.SortFunc(it.PRs, func(x, y forge.PR) int { return x.Number - y.Number })
	if it.Body, err = readRepairBody(ctx, f, bi, probe.TokenLogin); err != nil {
		return it, false, err
	}
	if status == statusController && pushRows[it.Issue] {
		id, err := pushedQuestion(ctx, f, it.Issue, probe.Trust)
		if err != nil {
			incomplete = true
			log := cmp.Or[io.Writer](probe.Log, io.Discard)
			_, _ = fmt.Fprintf(log, "lighthouse: %s#%d: push by hand not checked: %s\n", repo.Slug, it.Issue,
				strings.ReplaceAll(err.Error(), "\n", "; "))
		}
		it.PushedQuestion = id
	}
	return it, incomplete, nil
}

// readRepairBody is the body of bi when it carries the dependabot-repair label and the token login
// wrote it, "" otherwise: only such an issue needs its marker, and the snapshot stays small. The
// job trusts only issues of the token login (scheduled.FindDecisionIssue); the tick trusts the
// same ones, so an issue by another author falls through to newIssue.
func readRepairBody(ctx context.Context, f forge.Forge, bi forge.BoardItem, tokenLogin func() (string, error)) (string, error) {
	if !repairLabeled(bi.Labels) {
		return "", nil
	}
	if tokenLogin == nil {
		return "", fmt.Errorf("dispatch: #%d: no token login to read a dependabot-repair issue", bi.Issue)
	}
	login, err := tokenLogin()
	if err != nil {
		return "", err
	}
	is, err := f.Issue(ctx, bi.Issue)
	if err != nil || is.Author != login {
		return "", err
	}
	return is.Body, nil
}

// PushQuestionRows is the set of issues whose last run in history (oldest first) is a push row
// that closed on a question: the issues whose pusher Vraag may wait on a push by hand.
func PushQuestionRows(history []runs.Row) map[int]bool {
	last := map[int]runs.Row{}
	for _, r := range history {
		last[r.Issue] = r
	}
	out := map[int]bool{}
	for issue, r := range last {
		if isPush(r) && !r.Open && r.Outcome == runs.Question {
			out[issue] = true
		}
	}
	return out
}

// pushedQuestion is the id of the open pusher Vraag of issue whose SHA origin holds, 0 when there
// is none. It reads the comments with the trust filter of Complete, takes the last turn as decide
// does, and asks the forge only when that is a pusher Vraag nobody answered (answerTo) that names
// a SHA, a worktree and a safe branch (validQuestionTarget). Every comment after the Vraag that
// can answer counts, 🚀 or not: an answer here only holds the start back, which is the safe side.
func pushedQuestion(ctx context.Context, f forge.Forge, issue int, trust *Trust) (int64, error) {
	if trust == nil {
		return 0, errors.New("no trust to read the comments")
	}
	all, err := f.Comments(ctx, issue)
	if err != nil {
		return 0, err
	}
	kept, err := trustedOnly(ctx, all, trust)
	if err != nil {
		return 0, err
	}
	c := issueCtx{it: Item{Issue: issue, Comments: kept}}
	q := lastTurn(headers(c.it))
	if q == nil || !pusherQuestion(q.Header) || !validQuestionTarget(q.Header) {
		return 0, nil
	}
	if _, answered := c.answerTo(q.Comment.ID); answered {
		return 0, nil
	}
	has, err := f.BranchContains(ctx, q.Header.Fields["branch"], q.Header.Fields["sha"])
	if err != nil || !has {
		return 0, err
	}
	return q.Comment.ID, nil
}

// trustedOnly is all without the comments of an author trust does not trust, oldest first; no
// comment carries a Rocket.
func trustedOnly(ctx context.Context, all []protocol.Comment, trust *Trust) ([]Comment, error) {
	var kept []Comment
	for _, pc := range all {
		ok, err := trust.Trusted(ctx, pc.Author)
		if err != nil {
			return nil, err
		}
		if ok {
			kept = append(kept, Comment{ID: pc.ID, Author: pc.Author, Body: pc.Body, CreatedAt: pc.CreatedAt, URL: pc.URL})
		}
	}
	return kept, nil
}

// prioWeights is the PrioWeight per issue of pre. The blocker graph is pre.Blockers, the BlockedBy
// of every board item of the repo, not only the items kept: a blocker of another repo, or one that
// is not an open issue, counts for nothing. Only Complete reads it, so a tick that is not due
// reads no weights. Without items it reads nothing; a failing PrioInputs is the error of
// Complete, never a weight of 0.
func prioWeights(ctx context.Context, f forge.Forge, pre Pre) (prioRead, error) {
	if len(pre.Items) == 0 {
		return prioRead{weights: map[int]float64{}}, nil
	}
	in, err := f.PrioInputs(ctx)
	if err != nil {
		return prioRead{}, err
	}
	repoHas, open := MilestoneFacts(in)
	return prioRead{weights: Weights(in, pre.Blockers, pre.External), repoMilestones: repoHas, openMilestone: open}, nil
}

// prioRead is what one PrioInputs read gives: the weights and the milestone facts of the issues.
type prioRead struct {
	weights        map[int]float64
	repoMilestones bool
	openMilestone  map[int]bool
}

// toDoCandidate reports whether bi is an open To do item of repo that the tick may have parked:
// one without a needs_* or blocked_external label, which a human holds (heldByHuman).
func toDoCandidate(bi forge.BoardItem, repo repoconfig.Repo) bool {
	return bi.Repo == repo.Slug && bi.Issue > 0 && known(bi.Status) == statusToDo && bi.IssueState == "OPEN" &&
		!heldByHuman(bi.Labels, repo.Labels)
}

// markToDo is the mark of every toDoCandidate on board. A mark of probe.Known with the same
// IssueUpdatedAt stands without a request; any other candidate costs one Comments call, so an
// unchanged board costs none. A zero IssueUpdatedAt is always read: it proves nothing.
func markToDo(ctx context.Context, f forge.Forge, repo repoconfig.Repo, board []forge.BoardItem, probe ToDoProbe) (map[int]ToDoMark, error) {
	out := map[int]ToDoMark{}
	login := ""
	for _, bi := range board {
		if !toDoCandidate(bi, repo) {
			continue
		}
		if m, ok := probe.Known[bi.Issue]; ok && !bi.IssueUpdatedAt.IsZero() && m.IssueUpdatedAt.Equal(bi.IssueUpdatedAt) {
			out[bi.Issue] = m
			continue
		}
		if login == "" {
			if probe.TokenLogin == nil || probe.Trust == nil {
				return nil, fmt.Errorf("dispatch: %s#%d: no token login or trust to read a To do item", repo.Slug, bi.Issue)
			}
			var err error
			if login, err = probe.TokenLogin(); err != nil {
				return nil, err
			}
		}
		own, err := readOwnParked(ctx, f, bi.Issue, login, probe.Trust)
		if err != nil {
			return nil, err
		}
		out[bi.Issue] = ToDoMark{IssueUpdatedAt: bi.IssueUpdatedAt.UTC(), OwnParked: own}
	}
	return out, nil
}

// readOwnParked reads the comments of issue and reports whether its last protocol comment is a
// legacy 🤖 Parked of login (no `stays: controller`), as decide would see it (ownLegacyParkedBy):
// a protocol comment of an untrusted author drops out, as in Complete. Only a protocol comment of
// another author costs a trust check.
func readOwnParked(ctx context.Context, f forge.Forge, issue int, login string, trust *Trust) (bool, error) {
	return ownParkedFrom(ctx, f, issue, login, trust.Trusted, ownLegacyParkedBy)
}

// OwnParked reports whether the last protocol comment of issue is any 🤖 Parked of login, also
// one that stays on Controller (the contradiction check asks for exactly that). It is for a caller
// that holds a trust check as a function (the server's overview.Trusted) and not a *Trust.
func OwnParked(ctx context.Context, f forge.Forge, issue int, login string, trusted func(ctx context.Context, login string) (bool, error)) (bool, error) {
	return ownParkedFrom(ctx, f, issue, login, trusted, ownParkedBy)
}

// ownParkedFrom reads the trusted protocol comments of issue and applies match to them.
func ownParkedFrom(ctx context.Context, f forge.Forge, issue int, login string, trusted func(ctx context.Context, login string) (bool, error), match func([]parsed, string) bool) (bool, error) {
	all, err := f.Comments(ctx, issue)
	if err != nil {
		return false, err
	}
	var kept []Comment
	for _, pc := range all {
		if _, ok := protocol.ParseHeader(pc.Body); !ok {
			continue
		}
		if pc.Author != login {
			ok, err := trusted(ctx, pc.Author)
			if err != nil {
				return false, err
			}
			if !ok {
				continue
			}
		}
		kept = append(kept, Comment{ID: pc.ID, Author: pc.Author, Body: pc.Body, CreatedAt: pc.CreatedAt})
	}
	return match(headers(Item{Comments: kept}), login), nil
}

// known is status, or "" for a status option that [forge.board] status_options does not list:
// the dispatcher knows no such status, and its option ID is no text for a comment.
func known(status string) string {
	if strings.HasPrefix(status, forge.UnknownStatusPrefix) {
		return ""
	}
	return status
}

// withStatus returns a copy of blockers with Status set by status; the input stays untouched.
// The fingerprint ignores Status: it is text for the comment only.
func withStatus(blockers []forge.Blocker, status func(forge.Blocker) string) []forge.Blocker {
	if blockers == nil {
		return nil
	}
	out := slices.Clone(blockers)
	for i := range out {
		out[i].Status = status(out[i])
	}
	return out
}

// mergePRs joins the closing PRs and the PRs of a branch, one per number. A PR in both keeps
// the closing version, so Closes stays true.
func mergePRs(closing, onBranch []forge.PR) []forge.PR {
	out := slices.Clone(closing)
	for _, p := range onBranch {
		if !slices.ContainsFunc(out, func(q forge.PR) bool { return q.Number == p.Number }) {
			out = append(out, p)
		}
	}
	return out
}

// setRoborev gives each merge-ready PR in prs its roborev state, read from the PR's comments.
func setRoborev(ctx context.Context, f forge.Forge, prs []forge.PR, trust *Trust) error {
	for i, pr := range prs {
		// On GitHub a PR is an issue too, so its comments are those of its number. On
		// GitLab a merge request has its own numbering, and the number would read the
		// notes of another issue: the roborev state stays zero there.
		if !MergeCandidate(pr) || f.Kind() != "github" {
			continue
		}
		prc, err := f.Comments(ctx, pr.Number)
		if err != nil {
			return err
		}
		if prs[i].Roborev, err = roborevState(ctx, prc, trust); err != nil {
			return err
		}
		rounds, readable := roborevRounds(prc)
		prs[i].RoborevRounds, prs[i].RoborevUnreadable = rounds, !readable
	}
	return nil
}

// trustedComments reads the comments of issue and keeps those of a trusted author, with their
// Rocket; a dropped 🤖-comment gets one line in log. The result is non-nil.
func trustedComments(ctx context.Context, f forge.Forge, slug string, issue int, trust *Trust, tokenLogin string, log io.Writer) ([]Comment, error) {
	all, err := f.Comments(ctx, issue)
	if err != nil {
		return nil, err
	}
	out := []Comment{}
	for _, pc := range all {
		ok, err := trust.Trusted(ctx, pc.Author)
		if err != nil {
			return nil, err
		}
		if !ok {
			if strings.HasPrefix(strings.TrimSpace(pc.Body), protocol.Robot) {
				_, _ = fmt.Fprintf(log, "lighthouse: %s#%d: ignored 🤖-comment %s by %s: role not in answer_permissions\n",
					slug, issue, pc.URL, pc.Author)
			}
			continue
		}
		rocket, err := tokenRocket(ctx, f, issue, pc, tokenLogin)
		if err != nil {
			return nil, err
		}
		out = append(out, Comment{ID: pc.ID, Author: pc.Author, Body: pc.Body,
			CreatedAt: pc.CreatedAt, URL: pc.URL, Rocket: rocket})
	}
	return out, nil
}

// Complete reads the comments of every prepared item and returns the snapshot. Comments of an
// untrusted author drop out; a dropped 🤖-comment gets one line in log. A comment's Rocket is
// set only when tokenLogin put a 🚀 on it. Any failed request fails the whole gather. Every
// list in the snapshot is non-nil, so its JSON has [] where a list is empty, never null.
// For an item with an open run, every merge-ready PR gets its roborev state from the PR's
// comments, on GitHub only; the PRs of Pre stay untouched. Every item gets its PrioWeight here
// (prioWeights), not in Prepare: a tick that is not due never reads the weights.
func Complete(ctx context.Context, f forge.Forge, pre Pre, trust *Trust, tokenLogin string, log io.Writer, now time.Time) (Snapshot, error) {
	prio, err := prioWeights(ctx, f, pre)
	if err != nil {
		return Snapshot{}, err
	}
	items := make([]Item, 0, len(pre.Items))
	hasRun := make(map[int]bool, len(pre.OpenRuns))
	for _, r := range pre.OpenRuns {
		if r.Schedule == "" { // a scheduled run has no issue
			hasRun[r.Issue] = true
		}
	}
	for _, it := range pre.Items {
		it.PrioWeight = prio.weights[it.Issue]
		it.OpenMilestone, it.RepoMilestones = prio.openMilestone[it.Issue], prio.repoMilestones
		if hasRun[it.Issue] {
			it.PRs = slices.Clone(it.PRs)
			if err := setRoborev(ctx, f, it.PRs, trust); err != nil {
				return Snapshot{}, err
			}
		}
		it.BlockedBy = nonNil(it.BlockedBy)
		it.PRs = nonNil(it.PRs)
		if it.Comments, err = trustedComments(ctx, f, pre.Repo.Slug, it.Issue, trust, tokenLogin, log); err != nil {
			return Snapshot{}, err
		}
		it.PRs = withPushedSHA(it.PRs, it.Comments)
		items = append(items, it)
	}
	scheduledPRs, err := withRoborev(ctx, f, pre.ScheduledPRs, trust)
	if err != nil {
		return Snapshot{}, err
	}
	autoComments, err := autoPRComments(ctx, f, pre, trust)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{
		AutoPRs:        slices.Clone(pre.AutoPRs),
		AutoPRComments: autoComments,
		Version:        SnapshotVersion,
		Repo:           pre.Repo.Slug,
		TokenLogin:     tokenLogin,
		GatheredAt:     now.UTC(),
		Items:          items,
		OpenRuns:       nonNil(pre.OpenRuns),
		ScheduledPRs:   scheduledPRs,
	}, nil
}

// withPushedSHA returns a copy of prs where each PR carries the SHA of the newest pusher comment
// in comments (trusted ones only) whose branch is that PR's head ref. A push of another branch
// never counts: it says nothing about this PR's workflows. The SHA only routes the merge to the
// pusher; the pusher's merge takes the SHA it checks from its own push rows, never from a comment.
func withPushedSHA(prs []forge.PR, comments []Comment) []forge.PR {
	latest := map[string]string{}
	for _, c := range comments {
		if p, ok := protocol.ParsePushed(c.Body); ok {
			latest[p.Branch] = p.SHA
		}
	}
	out := slices.Clone(prs)
	for i := range out {
		out[i].PushedSHA = latest[out[i].HeadRef]
	}
	return out
}

// nonNil returns s, or an empty slice when s is nil.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// tokenRocket reports whether tokenLogin put a 🚀 on comment pc of issue. A comment without any
// 🚀 costs no request.
func tokenRocket(ctx context.Context, f forge.Forge, issue int, pc protocol.Comment, tokenLogin string) (bool, error) {
	if pc.Rockets == 0 {
		return false, nil
	}
	logins, err := f.Acknowledgers(ctx, issue, pc.ID)
	if err != nil {
		return false, err
	}
	return slices.Contains(logins, tokenLogin), nil
}
