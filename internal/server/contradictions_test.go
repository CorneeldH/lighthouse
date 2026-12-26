package server

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/contradiction"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// Classification: io (forge) and http-output. These tests fail when GET /api/inbox shows a
// contradiction the forge no longer has, shows an empty stack for a repo it could not read, or
// shows an issue the tick parked itself.

const (
	contrBot       = "lh-bot"
	contrStatusCtl = "Controller"
	contrClosedRul = "closed-milestone"
	contrIssueNr   = 7
)

// contrForge serves one open issue. closed puts it in a closed milestone (the rule
// closed-milestone); parked adds a Geparkeerd comment of the token login. board serves the issue
// on Controller with the blocked_issue label and one open blocker.
type contrForge struct {
	forge.Forge
	mu        sync.Mutex
	closed    bool
	parked    bool
	planErr   error
	boardErr  error
	withBoard bool
}

func (f *contrForge) Kind() string { return "github" }

func (f *contrForge) Login(context.Context) (string, error) { return contrBot, nil }

func (f *contrForge) set(fn func(*contrForge)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *contrForge) Planning(context.Context) (forge.Planning, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.planErr != nil {
		return forge.Planning{}, f.planErr
	}
	is := forge.PlanIssue{Number: contrIssueNr}
	if f.closed {
		is.Milestone = &forge.Milestone{Number: 1, State: "closed"}
	}
	if f.withBoard {
		is.Labels = []string{repoconfig.DefaultLabels().BlockedIssue}
	}
	return forge.Planning{Issues: []forge.PlanIssue{is}}, nil
}

func (f *contrForge) BoardItems(context.Context) ([]forge.BoardItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.boardErr != nil {
		return nil, f.boardErr
	}
	return []forge.BoardItem{{Repo: seedSlug, Issue: contrIssueNr, IssueState: "OPEN", Status: contrStatusCtl,
		BlockedBy: []forge.Blocker{{Repo: seedSlug, Issue: 3, State: "OPEN"}}}}, nil
}

func (f *contrForge) Comments(context.Context, int) ([]protocol.Comment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.parked {
		return nil, nil
	}
	return []protocol.Comment{{ID: 1, Author: contrBot, Body: "🤖 Geparkeerd\nblocked_by: o/r#3"}}, nil
}

// contrCache is a RepoCache over f whose contradictions have not been built yet. The rules
// about the open runs are measured, through an empty runs database.
func contrCache(t *testing.T, f *contrForge) *RepoCache {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "runs.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	src := overview.RepoSource{Slug: seedSlug, Src: f, Labels: repoconfig.DefaultLabels(), Board: f.withBoard}
	return NewRepoCache([]overview.RepoSource{src}, nil, RepoCacheOptions{DB: st.DB})
}

// contrBuild builds the contradictions of the one repo of c once.
func contrBuild(c *RepoCache) { c.repos[seedSlug].contradictions.refresh(context.Background()) }

// inboxStack is the contradictions stack of GET /api/inbox.
func inboxStack(t *testing.T, c *RepoCache) ([]contradiction.Finding, []contradiction.Unchecked) {
	t.Helper()
	rec := get(New(testSite(), cacheDeps(c, noRuns)), pathInbox)
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	var body struct {
		Findings  []contradiction.Finding   `json:"contradictions"`
		Unchecked []contradiction.Unchecked `json:"contradictions_unchecked"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	if body.Findings == nil || body.Unchecked == nil {
		t.Fatalf("a nil list in %s", rec.Body)
	}
	return body.Findings, body.Unchecked
}

func findingRules(fs []contradiction.Finding) []string {
	out := []string{}
	for _, f := range fs {
		out = append(out, f.Rule)
	}
	return out
}

// Production change that turns it red: the body keeping the first build, or no finding at all.
func TestInboxContradictionsFollowTheForge(t *testing.T) {
	f := &contrForge{closed: true}
	c := contrCache(t, f)
	contrBuild(c)
	findings, _ := inboxStack(t, c)
	if want := []string{contrClosedRul}; !reflect.DeepEqual(findingRules(findings), want) {
		t.Fatalf("findings = %v, want %v", findingRules(findings), want)
	}
	f.set(func(f *contrForge) { f.closed = false })
	contrBuild(c)
	if findings, _ = inboxStack(t, c); len(findings) != 0 {
		t.Errorf("after the fix findings = %v, want none", findingRules(findings))
	}
}

// Production change that turns it red: a repo that is not built or failed giving an empty stack.
func TestInboxContradictionsUncheckedWithoutSnapshot(t *testing.T) {
	cases := []struct {
		name   string
		build  bool
		err    error
		reason string
	}{
		{"not built yet", false, nil, "nog niet gelezen"},
		{"build failed", true, errors.New("forge down"), "lezing mislukt"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := contrCache(t, &contrForge{closed: true, planErr: tc.err})
			if tc.build {
				contrBuild(c)
			}
			findings, unchecked := inboxStack(t, c)
			want := []contradiction.Unchecked{{Repo: seedSlug, Rule: "all", Reason: tc.reason}}
			if len(findings) != 0 || !reflect.DeepEqual(unchecked, want) {
				t.Errorf("findings %v, unchecked %v; want none and %v", findings, unchecked, want)
			}
		})
	}
}

// Production change that turns it red: OwnParked not wired to the server source, so the issue
// the tick parked on Controller is reported as an active status with a block.
func TestInboxContradictionsSkipIssueParkedByTick(t *testing.T) {
	cases := []struct {
		name   string
		parked bool
		want   []string
	}{
		{"parked by the tick", true, []string{}},
		{"not parked", false, []string{"active-status-with-block"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := contrCache(t, &contrForge{withBoard: true, parked: tc.parked})
			contrBuild(c)
			findings, _ := inboxStack(t, c)
			if got := findingRules(findings); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("findings = %v, want %v", got, tc.want)
			}
		})
	}
}

// Production change that turns it red: reading the board of a repo without one, which fails the
// whole build.
func TestInboxContradictionsRepoWithoutBoard(t *testing.T) {
	c := contrCache(t, &contrForge{closed: true, boardErr: errors.New("no board")})
	contrBuild(c)
	findings, unchecked := inboxStack(t, c)
	if want := []string{contrClosedRul}; !reflect.DeepEqual(findingRules(findings), want) {
		t.Errorf("findings = %v, want %v", findingRules(findings), want)
	}
	for _, u := range unchecked {
		if u.Reason == "lezing mislukt" {
			t.Errorf("unchecked %v: the repo without a board must still load", u)
		}
	}
}

// Production change that turns it red: a good but old snapshot, whose last build failed, still
// shown after the threshold.
func TestInboxContradictionsStaleAndFailingIsUnchecked(t *testing.T) {
	f := &contrForge{closed: true}
	c := contrCache(t, f)
	contrBuild(c)
	f.set(func(f *contrForge) { f.planErr = errors.New("forge down") })
	contrBuild(c)
	if findings, _ := inboxStack(t, c); len(findings) != 1 {
		t.Fatalf("fresh snapshot with a failing build: findings = %v, want the old one", findingRules(findings))
	}
	r := c.repos[seedSlug].contradictions
	r.mu.Lock()
	r.snap.BuiltAt = time.Now().Add(-time.Hour)
	r.mu.Unlock()
	findings, unchecked := inboxStack(t, c)
	want := []contradiction.Unchecked{{Repo: seedSlug, Rule: "all", Reason: "lezing mislukt"}}
	if len(findings) != 0 || !reflect.DeepEqual(unchecked, want) {
		t.Errorf("findings %v, unchecked %v; want none and %v", findings, unchecked, want)
	}
}
