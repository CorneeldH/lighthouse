package priorities

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/overview"
)

const (
	srcSlug     = "o/src"
	srcStatus   = "In progress"
	srcNoToken  = "no token"
	errOverview = "overview down"
	errPlanning = "planning down"
	// noBuilt marks a row whose built_at must be empty.
	noBuilt = time.Duration(-1)
)

var srcNow = time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)

// ovPart is an overview part of srcSlug: with data built age ago when has, and err as the
// result of the last build.
func ovPart(has bool, age time.Duration, err error) Part[overview.Overview] {
	p := Part[overview.Overview]{Err: err}
	if has {
		p.Has, p.BuiltAt = true, srcNow.Add(-age)
		p.Val = overview.Overview{
			Questions: []overview.Question{{Repo: srcSlug, Number: 1}},
			Returned:  []overview.Returned{},
			Statuses:  []overview.IssueStatus{{Repo: srcSlug, Issue: 2, Status: srcStatus}},
		}
	}
	return p
}

// planPart is a planning part of srcSlug, as ovPart.
func planPart(has bool, age time.Duration, err error) Part[Repo] {
	p := Part[Repo]{Err: err}
	if has {
		p.Has, p.BuiltAt = true, srcNow.Add(-age)
		p.Val = Repo{Slug: srcSlug, Issues: []Issue{{Number: 2}}, Milestones: []Milestone{}}
	}
	return p
}

// assembleCase is one row: the input of srcSlug, and per endpoint what Assemble must give.
type assembleCase struct {
	name       string
	kind       Endpoint
	in         RepoInput
	state      string
	errHas     []string // substrings of Error; nil means Error is empty
	refreshing bool
	built      time.Duration // age of built_at, noBuilt for empty
	inRepos    bool          // the repo is in repos, with the Status joined
	inOverview bool          // its question is in the overview (for Priorities only with the planning)
}

func wanted(ov Part[overview.Overview], pl Part[Repo]) RepoInput {
	return RepoInput{Slug: srcSlug, Wanted: true, Overview: ov, Planning: pl}
}

func assembleCases() []assembleCase {
	down, pdown := errors.New(errOverview), errors.New(errPlanning)
	both := wanted(ovPart(true, 10*time.Second, nil), planPart(true, 20*time.Second, nil))
	ovOnly := wanted(ovPart(true, 10*time.Second, nil), planPart(false, 0, nil))
	plOnly := wanted(ovPart(false, 0, nil), planPart(true, 10*time.Second, nil))
	off := both
	off.Wanted = false
	unopen := RepoInput{Slug: srcSlug, Wanted: true, Unopenable: srcNoToken}
	ovFailNoData := wanted(ovPart(false, 0, down), planPart(true, 10*time.Second, nil))
	ovFailOld := wanted(ovPart(true, 10*time.Second, down), planPart(true, 20*time.Second, nil))
	plFail := wanted(ovPart(true, 10*time.Second, nil), planPart(false, 0, pdown))
	bothFail := wanted(ovPart(false, 0, down), planPart(false, 0, pdown))
	none := wanted(ovPart(false, 0, nil), planPart(false, 0, nil))
	ovStale := wanted(ovPart(true, 151*time.Second, nil), planPart(true, 20*time.Second, nil))
	ovFresh := wanted(ovPart(true, 149*time.Second, nil), planPart(true, 20*time.Second, nil))
	plStale := wanted(ovPart(true, 10*time.Second, nil), planPart(true, 361*time.Second, nil))
	plFresh := wanted(ovPart(true, 10*time.Second, nil), planPart(true, 359*time.Second, nil))
	ovOnlyStale := wanted(ovPart(true, 151*time.Second, nil), planPart(false, 0, nil))
	staleFailed := wanted(ovPart(true, 151*time.Second, down), planPart(true, 20*time.Second, nil))
	return []assembleCase{
		{"off priorities", ForPriorities, off, StateOff, nil, false, noBuilt, false, false},
		{"off inbox", ForInbox, off, StateOff, nil, false, noBuilt, false, false},
		{"unopenable", ForPriorities, unopen, StateFailed, []string{srcNoToken}, false, noBuilt, false, false},
		{"unopenable inbox", ForInbox, unopen, StateFailed, []string{srcNoToken}, false, noBuilt, false, false},
		{"overview failed without data priorities", ForPriorities, ovFailNoData, StateFailed, []string{errOverview}, false, noBuilt, false, false},
		{"overview failed without data inbox", ForInbox, ovFailNoData, StateFailed, []string{errOverview}, false, noBuilt, false, false},
		{"overview failed with old data priorities", ForPriorities, ovFailOld, StateFailed, []string{errOverview}, false, 20 * time.Second, true, true},
		{"overview failed with old data inbox", ForInbox, ovFailOld, StateFailed, []string{errOverview}, false, 20 * time.Second, true, true},
		{"planning failed priorities", ForPriorities, plFail, StateFailed, []string{errPlanning}, false, noBuilt, false, false},
		{"planning failed inbox", ForInbox, plFail, StateFailed, []string{errPlanning}, false, 10 * time.Second, false, true},
		{"both failed", ForInbox, bothFail, StateFailed, []string{errOverview, errPlanning}, false, noBuilt, false, false},
		{"loading without data", ForInbox, none, StateLoading, nil, false, noBuilt, false, false},
		{"loading planning only priorities", ForPriorities, plOnly, StateLoading, nil, false, noBuilt, false, false},
		{"loading planning only inbox", ForInbox, plOnly, StateLoading, nil, false, noBuilt, false, false},
		{"loading overview only priorities", ForPriorities, ovOnly, StateLoading, nil, false, noBuilt, false, false},
		{"loading overview only inbox", ForInbox, ovOnly, StateLoading, nil, false, 10 * time.Second, false, true},
		{"ready priorities", ForPriorities, both, StateReady, nil, false, 20 * time.Second, true, true},
		{"ready inbox", ForInbox, both, StateReady, nil, false, 20 * time.Second, true, true},
		{"overview 151 s refreshing", ForPriorities, ovStale, StateReady, nil, true, 151 * time.Second, true, true},
		{"overview 149 s not refreshing", ForPriorities, ovFresh, StateReady, nil, false, 149 * time.Second, true, true},
		{"planning 361 s refreshing", ForInbox, plStale, StateReady, nil, true, 361 * time.Second, true, true},
		{"planning 359 s not refreshing", ForInbox, plFresh, StateReady, nil, false, 359 * time.Second, true, true},
		{"overview only stale priorities shows nothing", ForPriorities, ovOnlyStale, StateLoading, nil, false, noBuilt, false, false},
		{"overview only stale inbox refreshing", ForInbox, ovOnlyStale, StateLoading, nil, true, 151 * time.Second, false, true},
		{"stale but last build failed", ForInbox, staleFailed, StateFailed, []string{errOverview}, false, 151 * time.Second, true, true},
	}
}

// Production change that turns it red: any deviation from the two tables of the spec (a state
// row in another order, a threshold of 149 s or 152 s, built_at as the newer of the two,
// Priorities showing a repo without overview, refreshing after a failed build).
func TestAssembleSourcesTable(t *testing.T) {
	for _, c := range assembleCases() {
		t.Run(c.name, func(t *testing.T) {
			repos, ov, srcs := Assemble(srcNow, c.kind, DefaultStaleAfter, []RepoInput{c.in})
			if len(srcs) != 1 {
				t.Fatalf("sources = %+v, want one", srcs)
			}
			checkSource(t, c, srcs[0])
			checkData(t, c, repos, ov)
		})
	}
}

func checkSource(t *testing.T, c assembleCase, s SourceStatus) {
	t.Helper()
	if s.Slug != srcSlug || s.State != c.state || s.Refreshing != c.refreshing {
		t.Errorf("source = %+v, want state %s refreshing %v", s, c.state, c.refreshing)
	}
	if c.errHas == nil && s.Error != "" {
		t.Errorf("error = %q, want empty", s.Error)
	}
	for _, sub := range c.errHas {
		if !strings.Contains(s.Error, sub) {
			t.Errorf("error = %q, want it to contain %q", s.Error, sub)
		}
	}
	checkBuiltAt(t, c.built, s.BuiltAt)
}

// checkBuiltAt fails unless got is empty for noBuilt, or age before srcNow otherwise.
func checkBuiltAt(t *testing.T, age time.Duration, got *time.Time) {
	t.Helper()
	if age == noBuilt {
		if got != nil {
			t.Errorf("built_at = %v, want empty", got)
		}
		return
	}
	if want := srcNow.Add(-age); got == nil || !got.Equal(want) {
		t.Errorf("built_at = %v, want %v", got, want)
	}
}

func checkData(t *testing.T, c assembleCase, repos []Repo, ov overview.Overview) {
	t.Helper()
	if got := len(repos) == 1; got != c.inRepos {
		t.Errorf("repos = %+v, want the repo: %v", repos, c.inRepos)
	}
	if c.inRepos && repos[0].Issues[0].Status != srcStatus {
		t.Errorf("status = %q, want %q joined from the overview", repos[0].Issues[0].Status, srcStatus)
	}
	if got := len(ov.Questions) == 1; got != c.inOverview {
		t.Errorf("overview = %+v, want the question: %v", ov, c.inOverview)
	}
}

// Production change that turns it red: Assemble comparing with the default thresholds instead
// of the ones it is given, so a cache with longer intervals shows its repos refreshing early.
func TestAssembleUsesGivenThresholds(t *testing.T) {
	in := []RepoInput{wanted(ovPart(true, 200*time.Second, nil), planPart(true, 400*time.Second, nil))}
	long := StaleAfter{Overview: 360 * time.Second, Planning: 600 * time.Second}
	if _, _, srcs := Assemble(srcNow, ForPriorities, long, in); srcs[0].Refreshing {
		t.Errorf("source = %+v, want not refreshing under %+v", srcs[0], long)
	}
	short := StaleAfter{Overview: 360 * time.Second, Planning: 399 * time.Second}
	if _, _, srcs := Assemble(srcNow, ForPriorities, short, in); !srcs[0].Refreshing {
		t.Errorf("source = %+v, want refreshing: planning past %v", srcs[0], short.Planning)
	}
}

// Production change that turns it red: sources or repos in another order than the input, for
// example sorted by slug.
func TestAssembleKeepsInputOrder(t *testing.T) {
	slugs := []string{"z/last", "a/first", "m/mid"}
	in := make([]RepoInput, 0, len(slugs))
	for _, s := range slugs {
		in = append(in, RepoInput{Slug: s, Wanted: true,
			Overview: Part[overview.Overview]{Has: true, BuiltAt: srcNow},
			Planning: Part[Repo]{Has: true, BuiltAt: srcNow, Val: Repo{Slug: s, Issues: []Issue{}, Milestones: []Milestone{}}}})
	}
	repos, _, srcs := Assemble(srcNow, ForPriorities, DefaultStaleAfter, in)
	for k, s := range slugs {
		if srcs[k].Slug != s || repos[k].Slug != s {
			t.Fatalf("order: sources %+v repos %+v, want %v", srcs, repos, slugs)
		}
	}
}

// Production change that turns it red: a nil list in the result (an overview from
// overview.BuildRepo may hold nil Statuses or Returned), which JSON shows as null.
func TestAssembleListsAreNeverNil(t *testing.T) {
	in := []RepoInput{{Slug: srcSlug, Wanted: true,
		Overview: Part[overview.Overview]{Has: true, BuiltAt: srcNow},
		Planning: Part[Repo]{Has: true, BuiltAt: srcNow, Val: Repo{Slug: srcSlug}}}}
	repos, ov, srcs := Assemble(srcNow, ForInbox, DefaultStaleAfter, in)
	b, err := json.Marshal(map[string]any{"repos": repos, "q": ov.Questions, "r": ov.Returned, "s": ov.Statuses, "src": srcs})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "null") {
		t.Fatalf("json = %s, want no null", b)
	}
	_, _, none := Assemble(srcNow, ForInbox, DefaultStaleAfter, nil)
	if none == nil {
		t.Fatal("sources = nil, want []")
	}
}
