// Package inbox is the landing view of what waits on the human: the issues in the state
// needs_action and needs_session, one list each, and a third group of open milestones without an
// open issue. The split is issuestate.Of, nothing else; the open questions and the returned
// issues come from the overview, the labels, blockers and priority weights from the planning.
// The needs_session list keeps only the issues in the milestone focus of their repo (see focus);
// the rest is counted per repo, not listed.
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
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// InboxItem is one issue in a stack. Question, Need, AnswerURL, QuestionID and Options are set
// for an open question, Confirm only when an answer to it grants rights; Returned for an issue
// that was handed back. BlockedBy and Options are never nil.
type InboxItem struct {
	Repo       string               `json:"repo"`
	Number     int                  `json:"number"`
	Title      string               `json:"title"`
	URL        string               `json:"url"`
	Question   string               `json:"question"`
	Need       string               `json:"need"`
	AnswerURL  string               `json:"answer_url"`
	Returned   string               `json:"returned"`
	Blocked    bool                 `json:"blocked"`
	BlockedBy  []priorities.Blocker `json:"blocked_by"`
	PrioWeight float64              `json:"prio_weight"`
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

// HiddenCount is how many needs_session issues of one repo fall outside its milestone focus.
type HiddenCount struct {
	Repo  string `json:"repo"`
	Count int    `json:"count"`
}

// InboxBody holds the two stacks, the needs_session issues the focus left out per repo (sorted
// by repo, only repos with a count above 0), the milestones without an open issue and the stack
// "Contradictions" (the contradictions, and the rules that could not be measured); no list is ever nil.
type InboxBody struct {
	NeedsAction        []InboxItem      `json:"needs_action"`
	NeedsSession       []InboxItem      `json:"needs_session"`
	NeedsSessionHidden []HiddenCount    `json:"needs_session_hidden"`
	EmptyMilestones    []InboxMilestone `json:"empty_milestones"`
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

// builder holds what Of looks up per issue.
type builder struct {
	labels    map[string]repoconfig.Labels
	questions map[ref]overview.Question
	returned  map[ref]overview.Returned
	hidden    map[string]int
	body      InboxBody
}

// focus is the set of milestones whose needs_session issues a repo shows. With ranked open
// milestones (a Priority line) only those; with open milestones but none ranked, every open
// milestone; without open milestones, nil: every issue, as before milestones existed.
func focus(r priorities.Repo) map[int]bool {
	if len(r.Milestones) == 0 {
		return nil
	}
	all := make(map[int]bool, len(r.Milestones))
	ranked := make(map[int]bool)
	for _, m := range r.Milestones {
		all[m.Number] = true
		if _, ok := priorities.ParseRank(m.Description); ok {
			ranked[m.Number] = true
		}
	}
	if len(ranked) > 0 {
		return ranked
	}
	return all
}

// inFocus reports whether an issue of a repo with focus f shows on the needs_session stack.
func inFocus(f map[int]bool, is priorities.Issue) bool {
	return f == nil || (is.Milestone != nil && f[is.Milestone.Number])
}

// Of builds the groups. labels are the blocking label names per repo slug. An open question
// counts only when the overview holds it; a returned issue counts through the needs key of the
// overview, also when the planning does not know the label yet. An issue the planning does not
// know is built from the overview alone, without blockers.
func Of(repos []priorities.Repo, ov overview.Overview, labels map[string]repoconfig.Labels) InboxBody {
	b := &builder{
		labels:    labels,
		questions: make(map[ref]overview.Question, len(ov.Questions)),
		returned:  make(map[ref]overview.Returned, len(ov.Returned)),
		hidden:    make(map[string]int),
		body: InboxBody{NeedsAction: []InboxItem{}, NeedsSession: []InboxItem{}, NeedsSessionHidden: []HiddenCount{},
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
	slices.SortStableFunc(b.body.NeedsSession, compareSession)
	for repo, n := range b.hidden {
		b.body.NeedsSessionHidden = append(b.body.NeedsSessionHidden, HiddenCount{Repo: repo, Count: n})
	}
	slices.SortFunc(b.body.NeedsSessionHidden, func(x, y HiddenCount) int { return cmp.Compare(x.Repo, y.Repo) })
	return b.body
}

// planned places every planning issue and returns the refs it saw.
func (b *builder) planned(repos []priorities.Repo) map[ref]bool {
	seen := make(map[ref]bool)
	for _, repo := range repos {
		l := b.labels[repo.Slug]
		f := focus(repo)
		for _, is := range repo.Issues {
			seen[ref{repo.Slug, is.Number}] = true
			var names []string
			for _, key := range is.Labels {
				if name, ok := issuestate.Name(key, l); ok {
					names = append(names, name)
				}
			}
			b.place(repo.Slug, is.Number, is.Title, is.URL, is.BlockedBy, is.PrioWeight, names, inFocus(f, is))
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
			// The planning does not know the issue, so neither its milestone: it is never hidden.
			b.place(k.repo, k.nr, "", "", nil, 0, nil, true)
		}
	}
}

// place joins one issue with what the overview knows of it and puts it on its stack, if any. A
// needs_session issue outside the milestone focus (focused false) is counted, not listed.
func (b *builder) place(repo string, nr int, title, url string, blockedBy []priorities.Blocker, weight float64, names []string, focused bool) {
	l := b.labels[repo]
	it := InboxItem{Repo: repo, Number: nr, Title: title, URL: url, BlockedBy: []priorities.Blocker{}, PrioWeight: weight,
		Options: [][]string{}}
	it.BlockedBy = append(it.BlockedBy, blockedBy...)
	in := issuestate.Input{Labels: names}
	for _, bl := range blockedBy {
		in.Blockers = append(in.Blockers, forge.Blocker{Repo: bl.Repo, Issue: bl.Issue, State: "OPEN"})
	}
	b.joinQuestion(&it, &in)
	b.joinReturned(&it, &in, l)
	res := issuestate.Of(in, l)
	it.Blocked = res.Blocked
	switch res.State {
	case issuestate.NeedsAction:
		b.body.NeedsAction = append(b.body.NeedsAction, it)
	case issuestate.NeedsSession:
		if !focused {
			b.hidden[repo]++
			return
		}
		b.body.NeedsSession = append(b.body.NeedsSession, it)
	}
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

// compareSession puts unblocked issues before blocked ones, then compareItems.
func compareSession(a, b InboxItem) int {
	if a.Blocked != b.Blocked {
		if !a.Blocked {
			return -1
		}
		return 1
	}
	return compareItems(a, b)
}

// needRank orders the kinds of question: decide, then do, then the rest.
func needRank(need string) int {
	switch need {
	case protocol.NeedDecide:
		return 0
	case protocol.NeedDo:
		return 1
	}
	return 2
}

// compareItems orders by kind of need, then priority weight descending, repo and number.
func compareItems(a, b InboxItem) int {
	return cmp.Or(
		cmp.Compare(needRank(a.Need), needRank(b.Need)),
		cmp.Compare(b.PrioWeight, a.PrioWeight),
		cmp.Compare(a.Repo, b.Repo),
		cmp.Compare(a.Number, b.Number),
	)
}

// Load reads the overview, then the planning for that overview, and builds the stacks. Either
// read failing fails the whole load: half of the data would show an empty stack as if all were
// well.
func Load(ctx context.Context, labels map[string]repoconfig.Labels,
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
	return Of(repos, ov, labels), nil
}
