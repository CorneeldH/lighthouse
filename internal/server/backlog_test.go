package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/backlogjudge"
	"github.com/CorneeldH/lighthouse/internal/forge"
)

// Classification: cli-output (status and body of the backlog endpoints). These tests fail when
// the report loses a field or turns an empty list into null, the repo does not reach the
// sources, an error maps to another status than 404/409/500/503, the POST skips the 415/403
// guards, or the endpoints touch a forge.

// backlogRepo is the repo the backlog endpoints are asked for.
const backlogRepo = "o/r"

// fakeBacklog records the repos it is asked for and answers with rep, or the errors.
type fakeBacklog struct {
	mu       sync.Mutex
	asked    []string
	judged   []string
	rep      backlogjudge.Report
	viewErr  error
	judgeErr error
}

func (f *fakeBacklog) suggestions(_ context.Context, repo string) (backlogjudge.Report, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, repo)
	return f.rep, f.viewErr
}

func (f *fakeBacklog) judge(_ context.Context, repo string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.judged = append(f.judged, repo)
	return f.judgeErr
}

func (f *fakeBacklog) judgeCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.judged...)
}

// failingForge fails the test on every forge call: the backlog endpoints read no forge. Planning
// fails by name; every other method, the writes included, panics on the nil embedded Forge.
type failingForge struct {
	forge.Forge
	t *testing.T
}

func (f failingForge) Planning(context.Context) (forge.Planning, error) {
	f.t.Error("Planning called by a backlog endpoint")
	return forge.Planning{}, errors.New("no forge")
}

// backlogHandler serves f as the backlog sources, with every forge a failingForge.
func backlogHandler(t *testing.T, f *fakeBacklog) http.Handler {
	d := testDeps(failingForge{t: t}, nil)
	d.PriorityForges = map[string]forge.Forge{backlogRepo: failingForge{t: t}}
	d.BacklogSuggestions = f.suggestions
	d.BacklogJudge = f.judge
	return New(testSite(), d)
}

func getSuggestions(h http.Handler, query string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/backlog/suggestions"+query, nil)
	req.Host = rankHost
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func emptyResult() backlogjudge.Result {
	return backlogjudge.Result{Groups: []backlogjudge.Group{}, Fits: []backlogjudge.Fit{},
		NewMilestones: []backlogjudge.NewMilestone{}, Obsolete: []backlogjudge.Obsolete{}}
}

// Red when a repo without a judgment answers without generated_at, or with null lists.
func TestBacklogSuggestionsNoJudgment(t *testing.T) {
	f := &fakeBacklog{rep: backlogjudge.Report{Repo: "o/r", Suggestions: emptyResult()}}
	rec := getSuggestions(backlogHandler(t, f), "?repo=o/r")
	const want = `{"repo":"o/r","generated_at":"","running":false,"last_error":"",` +
		`"suggestions":{"groups":[],"fits":[],"new_milestones":[],"obsolete":[]}}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != want {
		t.Fatalf("got %d %s\nwant 200 %s", rec.Code, got, want)
	}
	if len(f.asked) != 1 || f.asked[0] != backlogRepo {
		t.Errorf("asked = %v, want [o/r]", f.asked)
	}
}

// Red when a field of a stored judgment is lost on the way out.
func TestBacklogSuggestionsJudgment(t *testing.T) {
	res := emptyResult()
	res.Groups = []backlogjudge.Group{{Title: "Cache", Issues: []int{1, 3}, Reason: "both"}}
	res.Fits = []backlogjudge.Fit{{Issue: 1, Milestone: 5, Reason: "fits", Basis: "strategie/S1"}}
	res.NewMilestones = []backlogjudge.NewMilestone{{Title: "New", Issues: []int{1, 3}, Reason: "new"}}
	res.Obsolete = []backlogjudge.Obsolete{{Issue: 3, Reason: "done"}}
	f := &fakeBacklog{rep: backlogjudge.Report{Repo: "o/r", GeneratedAt: "2027-01-02T09:00:00Z", Running: true,
		LastError: "boom", Suggestions: res}}
	rec := getSuggestions(backlogHandler(t, f), "?repo=o/r")
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	var got backlogjudge.Report
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", f.rep) {
		t.Errorf("report =\n%+v\nwant\n%+v", got, f.rep)
	}
}

// Red when an error of the source maps to another status.
func TestBacklogSuggestionsErrors(t *testing.T) {
	for _, c := range []struct {
		err  error
		want int
	}{
		{fmt.Errorf("%w: o/x", ErrUnknownRepo), 404},
		{fmt.Errorf("%w: o/r", ErrNoPlanning), 503},
		{errors.New("disk gone"), 500},
	} {
		rec := getSuggestions(backlogHandler(t, &fakeBacklog{viewErr: c.err}), "?repo=o/r")
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), c.err.Error()) {
			t.Errorf("%v: got %d %s, want %d naming the error", c.err, rec.Code, rec.Body, c.want)
		}
	}
	if rec := getSuggestions(backlogHandler(t, &fakeBacklog{}), ""); rec.Code != 422 {
		t.Errorf("no repo: status = %d, want 422", rec.Code)
	}
}

// Red when a started judgment is not 202 {"running":true}, or the repo does not reach the source.
func TestBacklogJudgeStarts(t *testing.T) {
	f := &fakeBacklog{}
	rec := post(backlogHandler(t, f), "/api/backlog/judge", `{"repo":"o/r"}`, okHeaders)
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 202 || got != `{"running":true}` {
		t.Fatalf("got %d %s, want 202 {\"running\":true}", rec.Code, got)
	}
	if got := f.judgeCalls(); len(got) != 1 || got[0] != backlogRepo {
		t.Errorf("judged = %v, want [o/r]", got)
	}
}

// Red when a held slot, an unknown repo or a database error maps to another status.
func TestBacklogJudgeErrors(t *testing.T) {
	for _, c := range []struct {
		err  error
		want int
		body string
	}{
		{backlogjudge.ErrBusy, 409, "a judgment is already running"},
		{fmt.Errorf("%w: o/x", ErrUnknownRepo), 404, "o/x"},
		{errors.New("database is locked"), 500, "database is locked"},
	} {
		rec := post(backlogHandler(t, &fakeBacklog{judgeErr: c.err}), "/api/backlog/judge", `{"repo":"o/r"}`, okHeaders)
		if rec.Code != c.want || !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%v: got %d %s, want %d with %q", c.err, rec.Code, rec.Body, c.want, c.body)
		}
	}
}

// Red when a cross-origin or non-JSON POST reaches the judge.
func TestBacklogJudgeGuards(t *testing.T) {
	for _, c := range []struct {
		headers map[string]string
		want    int
	}{
		{map[string]string{"Origin": "http://evil.example", "Content-Type": "application/json"}, 403},
		{map[string]string{"Origin": "http://" + rankHost, "Content-Type": "text/plain"}, 415},
	} {
		f := &fakeBacklog{}
		rec := post(backlogHandler(t, f), "/api/backlog/judge", `{"repo":"o/r"}`, c.headers)
		if rec.Code != c.want || len(f.judgeCalls()) != 0 {
			t.Errorf("%v: got %d, judged %v; want %d and no judgment", c.headers, rec.Code, f.judgeCalls(), c.want)
		}
	}
}

// Red when the backlog schemas collide with another name (New panics) or an operation is missing.
func TestNewBacklogOperations(t *testing.T) {
	rec := get(New(testSite(), testDeps(stubSource{}, nil)), "/api/openapi.json")
	body := rec.Body.String()
	for _, want := range []string{`"get-backlog-suggestions"`, `"post-backlog-judge"`, `"BacklogReport"`} {
		if !strings.Contains(body, want) {
			t.Errorf("description lacks %s", want)
		}
	}
	d := testDeps(stubSource{}, nil)
	d.BacklogJudge = nil
	if rec := getSuggestions(New(testSite(), d), "?repo=o/r"); rec.Code != 404 {
		t.Errorf("without BacklogJudge: status = %d, want 404 (endpoints left out)", rec.Code)
	}
}
