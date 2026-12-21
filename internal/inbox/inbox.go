// Package inbox is the landing view of what waits on the human: the issues in the state
// needs_action and needs_session, one list each. The split is issuestate.Of, nothing else; the
// open questions and the returned issues come from the overview, the labels, blockers and
// priority weights from the planning.
package inbox

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// InboxItem is one issue in a stack. Question, Need and AnswerURL are set for an open question,
// Returned for an issue that was handed back; BlockedBy is never nil.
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
	PrioWeight int                  `json:"prio_weight"`
}

// InboxBody holds the two stacks; neither is ever nil.
type InboxBody struct {
	NeedsAction  []InboxItem `json:"needs_action"`
	NeedsSession []InboxItem `json:"needs_session"`
}

// ref is the key of an issue across the overview and the planning.
type ref struct {
	repo string
	nr   int
}

// Of builds the stacks. labels are the blocking label names per repo slug. An open question
// counts only when the overview holds it; a returned issue counts through the needs key of the
// overview, also when the planning does not know the label yet. An issue the planning does not
// know is built from the overview alone, without blockers.
func Of(repos []priorities.Repo, ov overview.Overview, labels map[string]repoconfig.Labels) InboxBody {
	questions := make(map[ref]overview.Question, len(ov.Questions))
	for _, q := range ov.Questions {
		questions[ref{q.Repo, q.Number}] = q
	}
	returned := make(map[ref]overview.Returned, len(ov.Returned))
	for _, r := range ov.Returned {
		returned[ref{r.Repo, r.Number}] = r
	}

	body := InboxBody{NeedsAction: []InboxItem{}, NeedsSession: []InboxItem{}}
	seen := make(map[ref]bool)
	place := func(it InboxItem, in issuestate.Input, l repoconfig.Labels) {
		res := issuestate.Of(in, l)
		it.Blocked = res.Blocked
		switch res.State {
		case issuestate.NeedsAction:
			body.NeedsAction = append(body.NeedsAction, it)
		case issuestate.NeedsSession:
			body.NeedsSession = append(body.NeedsSession, it)
		}
	}
	// build joins one issue with what the overview knows of it.
	build := func(repo string, nr int, title, url string, blockedBy []priorities.Blocker, weight int, names []string) (InboxItem, issuestate.Input) {
		k := ref{repo, nr}
		l := labels[repo]
		it := InboxItem{Repo: repo, Number: nr, Title: title, URL: url, BlockedBy: slices.Clone(blockedBy), PrioWeight: weight}
		if it.BlockedBy == nil {
			it.BlockedBy = []priorities.Blocker{}
		}
		in := issuestate.Input{Labels: names}
		for _, b := range blockedBy {
			in.Blockers = append(in.Blockers, forge.Blocker{Repo: b.Repo, Issue: b.Issue, State: "OPEN"})
		}
		if q, ok := questions[k]; ok {
			in.OpenQuestion = true
			it.Question, it.Need, it.AnswerURL = q.Question, q.Need, q.AnswerURL
			if it.Title == "" {
				it.Title, it.URL = q.Title, q.URL
			}
		}
		if r, ok := returned[k]; ok {
			it.Returned = r.Reason
			if name, ok := issuestate.Name(r.Needs, l); ok {
				in.Labels = append(in.Labels, name)
			}
			if it.Title == "" {
				it.Title, it.URL = r.Title, r.URL
			}
		}
		return it, in
	}

	for _, repo := range repos {
		l := labels[repo.Slug]
		for _, is := range repo.Issues {
			seen[ref{repo.Slug, is.Number}] = true
			var names []string
			for _, key := range is.Labels {
				if name, ok := issuestate.Name(key, l); ok {
					names = append(names, name)
				}
			}
			it, in := build(repo.Slug, is.Number, is.Title, is.URL, is.BlockedBy, is.PrioWeight, names)
			place(it, in, l)
		}
	}
	// Issues only the overview knows, in overview order: questions first, then returned.
	var extra []ref
	for _, q := range ov.Questions {
		extra = append(extra, ref{q.Repo, q.Number})
	}
	for _, r := range ov.Returned {
		extra = append(extra, ref{r.Repo, r.Number})
	}
	for _, k := range extra {
		if seen[k] {
			continue
		}
		seen[k] = true
		it, in := build(k.repo, k.nr, "", "", nil, 0, nil)
		place(it, in, labels[k.repo])
	}

	slices.SortStableFunc(body.NeedsAction, compareItems)
	slices.SortStableFunc(body.NeedsSession, func(a, b InboxItem) int {
		if a.Blocked != b.Blocked {
			if !a.Blocked {
				return -1
			}
			return 1
		}
		return compareItems(a, b)
	})
	return body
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
