package priorities

import (
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/overview"
)

// Endpoint is the view Assemble builds for: what it shows of a repo differs per view.
type Endpoint int

const (
	// ForPriorities shows a repo only with both an overview and a planning.
	ForPriorities Endpoint = iota
	// ForInbox also shows the overview of a repo whose planning has no data yet.
	ForInbox
)

// The states of a source, the first matching row of the spec table: off (not asked for),
// failed (the last overview or planning build failed, or the repo does not open), loading
// (the overview or the planning has no good data yet), ready.
const (
	StateOff     = "off"
	StateFailed  = "failed"
	StateLoading = "loading"
	StateReady   = "ready"
)

// The default thresholds of StaleAfter: the default build interval plus the build timeout of
// the server (RefreshInterval + BuildTimeout and PrioritiesInterval + BuildTimeout).
const (
	OverviewStaleAfter = 150 * time.Second
	PlanningStaleAfter = 360 * time.Second
)

// StaleAfter is the age beyond which shown data is refreshing, per kind: the build interval of
// the cache plus its build timeout. DefaultStaleAfter holds the defaults.
type StaleAfter struct {
	Overview, Planning time.Duration
	// Contradictions is the age beyond which a failing contradictions stack is no longer shown.
	Contradictions time.Duration
}

// DefaultStaleAfter is StaleAfter for the default intervals of the server.
var DefaultStaleAfter = StaleAfter{Overview: OverviewStaleAfter, Planning: PlanningStaleAfter, Contradictions: PlanningStaleAfter}

// Part is what a cache holds of one kind of data of a repo: the last good value (Has, and
// BuiltAt the start of its build) and the error of the last build when it failed.
type Part[T any] struct {
	Val     T
	Has     bool
	BuiltAt time.Time
	Err     error
}

// RepoInput is one repo for Assemble. Unopenable is the reason the repo does not open, ""
// when it does; such a repo has no parts.
type RepoInput struct {
	Slug       string
	Wanted     bool
	Unopenable string
	Overview   Part[overview.Overview]
	Planning   Part[Repo]
}

// SourceStatus is the state of one repo as an endpoint shows it. BuiltAt is the start of the
// build the shown data comes from (the older of two), empty when nothing of the repo is shown.
type SourceStatus struct {
	Slug       string     `json:"slug"`
	State      string     `json:"state" enum:"off,failed,loading,ready"`
	Refreshing bool       `json:"refreshing"`
	BuiltAt    *time.Time `json:"built_at,omitempty"`
	Error      string     `json:"error,omitempty"`
}

// Assemble applies the two tables of the spec to in, in that order: per repo its source status,
// refreshing past the thresholds of stale, and the data the endpoint kind shows. A planning is shown only with an overview, joined with
// it; the Inbox also shows an overview without a planning. No list is ever nil.
func Assemble(now time.Time, kind Endpoint, stale StaleAfter, in []RepoInput) (repos []Repo, ov overview.Overview, sources []SourceStatus) {
	repos, sources = []Repo{}, make([]SourceStatus, 0, len(in))
	ov = overview.Overview{Questions: []overview.Question{}, Returned: []overview.Returned{}, Statuses: []overview.IssueStatus{}}
	for _, r := range in {
		showOv, showPlan := r.shown(kind)
		if showPlan {
			repos = append(repos, nonNilRepo(Join(r.Planning.Val, r.Overview.Val)))
		}
		if showOv {
			ov = addOverview(ov, r.Overview.Val)
		}
		s := SourceStatus{Slug: r.Slug, BuiltAt: r.builtAt(showOv, showPlan)}
		s.State, s.Error = r.state()
		s.Refreshing = s.State != StateFailed && r.stale(now, stale, showOv, showPlan)
		sources = append(sources, s)
	}
	return repos, ov, sources
}

// state is the first matching row of the state table, with the error of a failed repo.
func (r RepoInput) state() (state, reason string) {
	switch {
	case !r.Wanted:
		return StateOff, ""
	case r.Unopenable != "":
		return StateFailed, r.Unopenable
	case r.Overview.Err != nil || r.Planning.Err != nil:
		return StateFailed, errText(r.Overview.Err, r.Planning.Err)
	case !r.Overview.Has || !r.Planning.Has:
		return StateLoading, ""
	}
	return StateReady, ""
}

// errText joins the messages of the errors that are set.
func errText(errs ...error) string {
	var msgs []string
	for _, err := range errs {
		if err != nil {
			msgs = append(msgs, err.Error())
		}
	}
	return strings.Join(msgs, "; ")
}

// shown reports whether the endpoint kind shows the overview and the planning of r.
func (r RepoInput) shown(kind Endpoint) (showOv, showPlan bool) {
	if !r.Wanted || !r.Overview.Has {
		return false, false
	}
	showPlan = r.Planning.Has
	return showPlan || kind == ForInbox, showPlan
}

// builtAt is the start of the oldest build of the shown data, nil when nothing is shown.
func (r RepoInput) builtAt(showOv, showPlan bool) *time.Time {
	if !showOv {
		return nil
	}
	t := r.Overview.BuiltAt
	if showPlan && r.Planning.BuiltAt.Before(t) {
		t = r.Planning.BuiltAt
	}
	return &t
}

// stale reports whether shown data is older than its threshold in after.
func (r RepoInput) stale(now time.Time, after StaleAfter, showOv, showPlan bool) bool {
	return showOv && now.Sub(r.Overview.BuiltAt) > after.Overview ||
		showPlan && now.Sub(r.Planning.BuiltAt) > after.Planning
}

// addOverview appends the lists of o to all.
func addOverview(all, o overview.Overview) overview.Overview {
	all.Questions = append(all.Questions, o.Questions...)
	all.Returned = append(all.Returned, o.Returned...)
	all.Statuses = append(all.Statuses, o.Statuses...)
	return all
}

// nonNilRepo replaces a nil list of r by an empty one.
func nonNilRepo(r Repo) Repo {
	if r.Issues == nil {
		r.Issues = []Issue{}
	}
	if r.Milestones == nil {
		r.Milestones = []Milestone{}
	}
	return r
}
