// Package inbox is the landing view of what waits on the human: the issues in the state
// needs_action and needs_session, one list each, and a third group of open milestones without an
// open issue. The split is issuestate.Of, nothing else; the open questions and the returned
// issues come from the overview, the labels, blockers and priority weights from the planning.
// Each list holds only what can be done now (see place): a blocked issue is counted under its
// list instead. A Filter on milestone and priority narrows both lists and their counts.
package inbox

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/contradiction"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

// InboxItem is one issue in a stack. Question, Need, AnswerURL, QuestionID and Options are set
// for an open question, Confirm only when an answer to it grants rights; Returned for an issue
// that was handed back. BlockedBy and Options are never nil.
type InboxItem struct {
	Repo      string `json:"repo"`
	Number    int    `json:"number"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Question  string `json:"question"`
	Need      string `json:"need"`
	AnswerURL string `json:"answer_url"`
	Returned  string `json:"returned"`
	Blocked   bool   `json:"blocked"`
	// HasMilestone is true when the planning puts the issue in a milestone.
	HasMilestone bool                 `json:"has_milestone"`
	BlockedBy    []priorities.Blocker `json:"blocked_by"`
	PrioWeight   float64              `json:"prio_weight"`
	// QuestionID is the comment id of the open question, which an answer names; 0 without one.
	QuestionID int64 `json:"question_id"`
	// Options are the option texts per sub-question (index = choice); empty for a free answer.
	Options [][]string `json:"options"`
	// Confirm asks a second click before the answer goes: it grants rights on SHA and PR.
	Confirm *InboxConfirm `json:"confirm,omitempty"`
}

// InboxConfirm is what an answer that grants rights grants them on: a commit and a PR (0 when
// the question names none).
type InboxConfirm struct {
	SHA string `json:"sha"`
	PR  int    `json:"pr"`
}

// InboxRole is whether the token of serve may answer a question: OK with its Login, or the Dutch
// Reason why not.
type InboxRole struct {
	OK     bool   `json:"ok"`
	Login  string `json:"login"`
	Reason string `json:"reason"`
}

// InboxMilestone is an open milestone with no open issue and at least one done. DoD holds the
// points under its Definition of Done heading; never nil.
type InboxMilestone struct {
	Repo   string   `json:"repo"`
	Number int      `json:"number"`
	Title  string   `json:"title"`
	URL    string   `json:"url"`
	DoD    []string `json:"dod"`
}

// InboxBody holds the two stacks "Needs action now" and "Needs session now", per stack the
// number of issues a blockade keeps off it (after the filter), the milestones without an open
// issue and the stack "Contradictions" (the contradictions, and the rules that could not be
// measured); no list is ever nil.
type InboxBody struct {
	NeedsAction         []InboxItem      `json:"needs_action"`
	NeedsSession        []InboxItem      `json:"needs_session"`
	NeedsActionBlocked  int              `json:"needs_action_blocked"`
	NeedsSessionBlocked int              `json:"needs_session_blocked"`
	EmptyMilestones     []InboxMilestone `json:"empty_milestones"`
	// Sources is the state of every configured repo (see priorities.Assemble).
	Sources []priorities.SourceStatus `json:"sources"`
	// AnswerRole is whether this server may answer questions; set by the endpoint of a server
	// with the answer actions, absent elsewhere (the CLI, a server without them: answering off).
	AnswerRole *InboxRole `json:"answer_role,omitempty"`
	// Contradictions are the open issues that contradict themselves; the caller fills them.
	Contradictions          []contradiction.Finding   `json:"contradictions"`
	ContradictionsUnchecked []contradiction.Unchecked `json:"contradictions_unchecked"`
}

// ref is the key of an issue across the overview and the planning.
type ref struct {
	repo string
	nr   int
}

// Tri is a yes/no/any filter value.
type Tri int

// The values of a Tri; the zero value filters nothing.
const (
	Any Tri = iota
	Yes
	No
)

// ParseTri reads a filter value: "yes", "no", or "" for Any; anything else is an error.
func ParseTri(s string) (Tri, error) {
	switch s {
	case "":
		return Any, nil
	case "yes":
		return Yes, nil
	case "no":
		return No, nil
	}
	return Any, fmt.Errorf("inbox: filter value %q: want yes or no", s)
}

// keeps reports whether a value v passes t.
func (t Tri) keeps(v bool) bool {
	return t == Any || (t == Yes) == v
}

// Filter narrows both stacks: Milestone on whether the issue is in a milestone, Priority on
// whether its priority weight is above 0. A filtered issue is neither listed nor counted.
type Filter struct{ Milestone, Priority Tri }

// keeps reports whether an item passes the filter.
func (f Filter) keeps(it InboxItem) bool {
	return f.Milestone.keeps(it.HasMilestone) && f.Priority.keeps(it.PrioWeight > 0)
}

// Options are what Of needs besides the data: Today (YYYY-MM-DD), the date a check_on wait date
// is compared with, and the Filter.
type Options struct {
	Today  string
	Filter Filter
}

// builder holds what Of looks up per issue.
type builder struct {
	labels    map[string]repoconfig.Labels
	questions map[ref]overview.Question
	returned  map[ref]overview.Returned
	opt       Options
	body      InboxBody
}

// entry is one issue as place receives it: from the planning, or from the overview alone.
type entry struct {
	repo, title, url string
	nr               int
	blockedBy        []priorities.Blocker
	weight           float64
	names            []string
	hasMilestone     bool
	wait             *priorities.Wait
}

// Of builds the groups. labels are the blocking label names per repo slug. An open question
// counts only when the overview holds it; a returned issue counts through the needs key of the
// overview, also when the planning does not know the label yet. An issue the planning does not
// know is built from the overview alone, without blockers or milestone. Both stacks are sorted
// alike (see compareItems).
func Of(repos []priorities.Repo, ov overview.Overview, labels map[string]repoconfig.Labels, opt Options) InboxBody {
	b := &builder{
		labels:    labels,
		questions: make(map[ref]overview.Question, len(ov.Questions)),
		returned:  make(map[ref]overview.Returned, len(ov.Returned)),
		opt:       opt,
		body: InboxBody{NeedsAction: []InboxItem{}, NeedsSession: []InboxItem{},
			EmptyMilestones: []InboxMilestone{}, Sources: []priorities.SourceStatus{},
			Contradictions: []contradiction.Finding{}, ContradictionsUnchecked: []contradiction.Unchecked{}},
	}
	for _, q := range ov.Questions {
		b.questions[ref{q.Repo, q.Number}] = q
	}
	for _, r := range ov.Returned {
		b.returned[ref{r.Repo, r.Number}] = r
	}
	seen := b.planned(repos)
	b.orphans(ov, seen)
	b.milestones(repos)
	slices.SortStableFunc(b.body.NeedsAction, compareItems)
	slices.SortStableFunc(b.body.NeedsSession, compareItems)
	return b.body
}

// planned places every planning issue and returns the refs it saw.
func (b *builder) planned(repos []priorities.Repo) map[ref]bool {
	seen := make(map[ref]bool)
	for _, repo := range repos {
		l := b.labels[repo.Slug]
		for _, is := range repo.Issues {
			seen[ref{repo.Slug, is.Number}] = true
			var names []string
			for _, key := range is.Labels {
				if name, ok := issuestate.Name(key, l); ok {
					names = append(names, name)
				}
			}
			b.place(entry{repo: repo.Slug, nr: is.Number, title: is.Title, url: is.URL, blockedBy: is.BlockedBy,
				weight: is.PrioWeight, names: names, hasMilestone: is.Milestone != nil, wait: is.Wait})
		}
	}
	return seen
}

// orphans places the issues only the overview knows, questions first, then returned.
func (b *builder) orphans(ov overview.Overview, seen map[ref]bool) {
	var extra []ref
	for _, q := range ov.Questions {
		extra = append(extra, ref{q.Repo, q.Number})
	}
	for _, r := range ov.Returned {
		extra = append(extra, ref{r.Repo, r.Number})
	}
	for _, k := range extra {
		if !seen[k] {
			seen[k] = true
			// The planning does not know the issue: no milestone, weight 0.
			b.place(entry{repo: k.repo, nr: k.nr})
		}
	}
}

// place joins one issue with what the overview knows of it and puts it on its stack, if any,
// when the filter keeps it. A needs_session issue shows when it is not blocked (block label or
// open blocker) or reached its check_on date; a needs_action issue when it is not blocked
// (block label only), has an open question, or reached its check_on date. Otherwise it counts
// under its stack.
func (b *builder) place(e entry) {
	l := b.labels[e.repo]
	it := InboxItem{Repo: e.repo, Number: e.nr, Title: e.title, URL: e.url, BlockedBy: []priorities.Blocker{},
		PrioWeight: e.weight, HasMilestone: e.hasMilestone, Options: [][]string{}}
	it.BlockedBy = append(it.BlockedBy, e.blockedBy...)
	in := issuestate.Input{Labels: e.names}
	for _, bl := range e.blockedBy {
		in.Blockers = append(in.Blockers, forge.Blocker{Repo: bl.Repo, Issue: bl.Issue, State: "OPEN"})
	}
	b.joinQuestion(&it, &in)
	b.joinReturned(&it, &in, l)
	res := issuestate.Of(in, l)
	it.Blocked = res.Blocked
	if !b.opt.Filter.keeps(it) {
		return
	}
	switch res.State {
	case issuestate.NeedsAction:
		now := !res.Blocked || in.OpenQuestion || checkOnReached(e.wait, b.opt.Today)
		b.body.NeedsAction = add(b.body.NeedsAction, &b.body.NeedsActionBlocked, it, now)
	case issuestate.NeedsSession:
		now := !res.Blocked || checkOnReached(e.wait, b.opt.Today)
		b.body.NeedsSession = add(b.body.NeedsSession, &b.body.NeedsSessionBlocked, it, now)
	}
}

// add appends it to stack when now, and counts it in blocked otherwise.
func add(stack []InboxItem, blocked *int, it InboxItem, now bool) []InboxItem {
	if !now {
		*blocked++
		return stack
	}
	return append(stack, it)
}

// checkOnReached reports whether w is a check_on wait date on or before today; the until form
// never counts as now. Both stacks read it: a reached check_on date breaks the block and shows
// the issue, in needs_action and in needs_session alike.
func checkOnReached(w *priorities.Wait, today string) bool {
	return w != nil && w.Form == string(waitdate.FormCheckOn) && w.Date != "" && w.Date <= today
}

// joinQuestion copies the open question of the overview onto the item and the input.
func (b *builder) joinQuestion(it *InboxItem, in *issuestate.Input) {
	q, ok := b.questions[ref{it.Repo, it.Number}]
	if !ok {
		return
	}
	in.OpenQuestion = true
	it.Question, it.Need, it.AnswerURL, it.QuestionID = q.Question, q.Need, q.AnswerURL, q.ID
	if q.Options != nil {
		it.Options = q.Options
	}
	if q.Rights != nil {
		it.Confirm = &InboxConfirm{SHA: q.Rights.SHA, PR: q.Rights.PR}
	}
	if it.Title == "" {
		it.Title, it.URL = q.Title, q.URL
	}
}

// joinReturned copies the give-back reason onto the item and adds the label of its needs key.
func (b *builder) joinReturned(it *InboxItem, in *issuestate.Input, l repoconfig.Labels) {
	r, ok := b.returned[ref{it.Repo, it.Number}]
	if !ok {
		return
	}
	it.Returned = r.Reason
	if name, ok := issuestate.Name(r.Needs, l); ok {
		in.Labels = append(in.Labels, name)
	}
	if it.Title == "" {
		it.Title, it.URL = r.Title, r.URL
	}
}

// compareItems orders by priority weight descending, then repo and number.
func compareItems(a, b InboxItem) int {
	return cmp.Or(
		cmp.Compare(b.PrioWeight, a.PrioWeight),
		cmp.Compare(a.Repo, b.Repo),
		cmp.Compare(a.Number, b.Number),
	)
}

// Load reads the overview, then the planning for that overview, and builds the stacks with opt. Either
// read failing fails the whole load: half of the data would show an empty stack as if all were
// well.
func Load(ctx context.Context, labels map[string]repoconfig.Labels, opt Options,
	readOverview func(context.Context) (overview.Overview, error),
	readPriorities func(context.Context, overview.Overview) ([]priorities.Repo, error),
) (InboxBody, error) {
	ov, err := readOverview(ctx)
	if err != nil {
		return InboxBody{}, fmt.Errorf("inbox: overview: %w", err)
	}
	repos, err := readPriorities(ctx, ov)
	if err != nil {
		return InboxBody{}, fmt.Errorf("inbox: planning: %w", err)
	}
	return Of(repos, ov, labels, opt), nil
}
