// Package priorities builds the data of the prioritisation view: per repository the open
// issues with milestone, open blockers and board Status, and the open milestones with counts.
package priorities

import (
	"context"
	"fmt"
	"os"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/prioweight"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

// keyBlockedExternal is the `[labels]` key of the label that carries a wait date.
const keyBlockedExternal = "blocked_external"

// Source is one repository to read: its slug, its forge and its blocking label names.
type Source struct {
	Slug   string
	Src    forge.Forge
	Labels repoconfig.Labels
}

// MilestoneRef is the milestone an issue belongs to. State is "open" or "closed".
type MilestoneRef struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	State  string `json:"state"`
	URL    string `json:"url"`
}

// Blocker is an open issue that blocks another; Repo is the repo of the blocker, which can
// differ from the repo of the blocked issue.
type Blocker struct {
	Repo  string `json:"repo"`
	Issue int    `json:"issue"`
}

// Issue is one open issue. Status is its board Status, "" when it has none. Labels are the
// `[labels]` keys of its blocking and human labels (for example "needs_session",
// "blocked_external"), in issuestate.Keys order; never nil. OpenQuestion is true when the issue
// has an open question for the human.
type Issue struct {
	Number    int           `json:"number"`
	Title     string        `json:"title"`
	URL       string        `json:"url"`
	Milestone *MilestoneRef `json:"milestone,omitempty"`
	BlockedBy []Blocker     `json:"blocked_by"`
	Status    string        `json:"status"`
	Labels    []string      `json:"labels"`
	// LabelNames are the full forge label names of the issue, in forge order; never nil.
	LabelNames []string `json:"label_names"`
	// OpenQuestion is true when the overview holds a question for this issue.
	OpenQuestion bool `json:"open_question"`
	// QuestionNeed is the kind of that question, "decide" or "do"; "" without a question.
	QuestionNeed string `json:"question_need"`
	// PrioWeight is the priority weight of the issue (rule of #445), see package prioweight.
	PrioWeight float64 `json:"prio_weight"`
	// Factor is the own milestone factor of the issue, 0 without a ranked milestone.
	Factor int `json:"factor"`
	// OpenPR is true when the issue stands in Status Controller and has an open PR on its branch.
	OpenPR bool `json:"open_pr"`
	// Wait is the trusted wait date of a blocked_external issue; nil without one, then absent
	// from the JSON.
	Wait *Wait `json:"wait,omitempty"`
}

// Wait is the current trusted wait date of a blocked_external issue. Form is "until" or
// "check_on", Date is YYYY-MM-DD.
type Wait struct {
	Form string `json:"form"`
	Date string `json:"date"`
}

// ClosedIssue is an issue of a milestone that counts as done.
type ClosedIssue struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
}

// Milestone is an open milestone with the size of its work.
type Milestone struct {
	Number      int    `json:"number"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Open        int    `json:"open"`
	Done        int    `json:"done"`
	URL         string `json:"url"`
	// Closed are the issues behind Done; never nil.
	Closed []ClosedIssue `json:"closed"`
}

// Repo is the planning of one repository; neither list is ever nil.
type Repo struct {
	Slug string `json:"slug"`
	// SearchURL is the issue search of the forge with a {q} placeholder; "" without a link.
	SearchURL  string      `json:"search_url"`
	Issues     []Issue     `json:"issues"`
	Milestones []Milestone `json:"milestones"`
}

// Run is a dispatch run as the view shows it next to an issue.
type Run struct {
	Repo  string `json:"repo"`
	Issue int    `json:"issue"`
	State string `json:"state"`
	Phase string `json:"phase"`
}

// Waiting is an issue the dispatcher parked because it waits on others, as the view shows it.
// On is "issue" or "pr"; Numbers are the issues or PRs it waits on, never nil.
type Waiting struct {
	Repo    string `json:"repo"`
	Issue   int    `json:"issue"`
	On      string `json:"on"`
	Numbers []int  `json:"numbers"`
}

// Result is what the prioritisation endpoint returns; no list is ever nil. Sources is the
// state of every configured repo, in configuration order (see Assemble).
type Result struct {
	Repos   []Repo         `json:"repos"`
	Runs    []Run          `json:"runs"`
	Waiting []Waiting      `json:"waiting"`
	Sources []SourceStatus `json:"sources"`
}

// Build reads Planning of every source at once (overview.EachRepo: each with its own deadline),
// in the order given, and joins the board Status and the open questions from ov in memory: it
// never reads a board. Without sources it returns forge.ErrNotConfigured. The first repo that
// fails in time fails the whole build, naming the repo, and cancels the others; there is no
// partial result.
func Build(ctx context.Context, srcs []Source, ov overview.Overview) ([]Repo, error) {
	if len(srcs) == 0 {
		return nil, forge.ErrNotConfigured
	}
	return overview.EachRepo(ctx, srcs, func(ctx context.Context, s Source) (Repo, error) {
		r, err := Plan(ctx, s)
		if err != nil {
			return Repo{}, err
		}
		return Join(r, ov), nil
	})
}

// Plan reads Planning of one source: no Status and no open question on any issue, the weights
// applied. Join adds those from an overview. A failure names the repo.
func Plan(ctx context.Context, s Source) (Repo, error) {
	p, err := s.Src.Planning(ctx)
	if err != nil {
		return Repo{}, fmt.Errorf("%s: %w", s.Slug, err)
	}
	r := Repo{Slug: s.Slug, Issues: make([]Issue, 0, len(p.Issues)), Milestones: make([]Milestone, 0, len(p.Milestones))}
	for _, pi := range p.Issues {
		r.Issues = append(r.Issues, planIssue(pi, s.Labels))
	}
	if l, ok := s.Src.(forge.SearchLinker); ok {
		r.SearchURL = l.SearchURL()
	}
	fillWaits(ctx, s, &r)
	for _, m := range p.Milestones {
		r.Milestones = append(r.Milestones, planMilestone(m))
	}
	applyWeights(&r)
	return r, nil
}

// fillWaits sets Wait on every issue of r that carries blocked_external. It reads the comments
// of those issues only. A failed read leaves Wait nil for that issue, with one log line: the
// serve token may not read collaborator permissions, and the view must not fail on that.
func fillWaits(ctx context.Context, s Source, r *Repo) {
	var trust *waitdate.Trust
	for k := range r.Issues {
		i := &r.Issues[k]
		if !slices.Contains(i.Labels, keyBlockedExternal) {
			continue
		}
		if trust == nil {
			trust = waitdate.NewTrust(s.Src)
		}
		w, err := issueWait(ctx, s.Src, i.Number, trust)
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "lighthouse: wait date %s#%d: %v\n", s.Slug, i.Number, err)
			continue
		}
		i.Wait = w
	}
}

func issueWait(ctx context.Context, f forge.Forge, nr int, trust *waitdate.Trust) (*Wait, error) {
	trusted, err := waitdate.TrustedComments(ctx, f, nr, trust)
	if err != nil {
		return nil, err
	}
	w, _, ok := waitdate.Current(trusted)
	if !ok || w.Form == waitdate.FormNone {
		return nil, nil
	}
	return &Wait{Form: string(w.Form), Date: w.Date}, nil
}

func planIssue(pi forge.PlanIssue, l repoconfig.Labels) Issue {
	i := Issue{Number: pi.Number, Title: pi.Title, URL: pi.URL, BlockedBy: make([]Blocker, 0, len(pi.BlockedBy)), Labels: marks(pi.Labels, l), LabelNames: append([]string{}, pi.Labels...)}
	if m := pi.Milestone; m != nil {
		i.Milestone = &MilestoneRef{Number: m.Number, Title: m.Title, State: m.State, URL: m.URL}
	}
	for _, b := range pi.BlockedBy {
		i.BlockedBy = append(i.BlockedBy, Blocker{Repo: b.Repo, Issue: b.Issue})
	}
	return i
}

func planMilestone(m forge.MilestoneCount) Milestone {
	closed := make([]ClosedIssue, 0, len(m.Closed))
	for _, c := range m.Closed {
		closed = append(closed, ClosedIssue{Number: c.Number, Title: c.Title, URL: c.URL})
	}
	return Milestone{Number: m.Number, Title: m.Title, Description: m.Description,
		URL: m.URL, Open: m.Open, Done: m.Done, Closed: closed}
}

// Join returns a copy of r with the board Status from ov.Statuses and the open question from
// ov.Questions on its issues; only items of r.Slug count. It does not change r.
func Join(r Repo, ov overview.Overview) Repo {
	status := make(map[int]overview.IssueStatus, len(ov.Statuses))
	for _, s := range ov.Statuses {
		if s.Repo == r.Slug {
			status[s.Issue] = s
		}
	}
	asked := make(map[int]string, len(ov.Questions))
	for _, q := range ov.Questions {
		if q.Repo == r.Slug {
			asked[q.Number] = q.Need
		}
	}
	out := r
	out.Issues = slices.Clone(r.Issues)
	for k := range out.Issues {
		i := &out.Issues[k]
		i.Status, i.OpenPR = status[i.Number].Status, status[i.Number].OpenPR
		i.QuestionNeed, i.OpenQuestion = asked[i.Number]
	}
	return out
}

// applyWeights sets PrioWeight and Factor on every issue of r from the ranks in the milestone
// descriptions of r. Build and WithDescription both use it. A blocker from another repo is left
// out: the weight counts issues of one repo. It writes into r.Issues, so the caller must pass a
// copy it owns (WithDescription does).
func applyWeights(r *Repo) {
	ranks := make(map[int]int, len(r.Milestones))
	for _, m := range r.Milestones {
		if rank, ok := ParseRank(m.Description); ok {
			ranks[m.Number] = rank
		}
	}
	factors := prioweight.Factors(ranks)
	in := make([]prioweight.Issue, 0, len(r.Issues))
	for _, i := range r.Issues {
		pi := prioweight.Issue{Number: i.Number, External: slices.Contains(i.Labels, "blocked_external")}
		if i.Milestone != nil {
			pi.Milestone = i.Milestone.Number
		}
		for _, b := range i.BlockedBy {
			if b.Repo == r.Slug {
				pi.BlockedBy = append(pi.BlockedBy, b.Issue)
			}
		}
		in = append(in, pi)
	}
	weights := prioweight.Compute(in, factors)
	for k := range r.Issues {
		i := &r.Issues[k]
		i.PrioWeight = weights[i.Number]
		i.Factor = 0
		if i.Milestone != nil {
			i.Factor = factors[i.Milestone.Number]
		}
	}
}

// marks is the keys of issuestate.Marks, never nil. Planning lists only open issues, so a
// closed issue never reaches it and carries no labels.
func marks(names []string, l repoconfig.Labels) []string {
	if m := issuestate.Marks(names, l); m != nil {
		return m
	}
	return []string{}
}
