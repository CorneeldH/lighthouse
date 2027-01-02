package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/inboxact"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
)

// Classification: cli-output (status and body of the inbox action endpoints, and what
// /api/inbox shows after them). These tests fail when a route skips the 415/403 guard before the
// action, maps a refusal to anything but 422 with its reason, passes the wrong request on, or
// leaves the answered or done item in the cached inbox.

const (
	pathAnswer = "/api/inbox/answer"
	pathDone   = "/api/inbox/done"
	actURL     = "https://x/7#c81"
	// The open question of the seeded inbox: issue 7, comment 80.
	answerBody = `{"repo":"o/r","issue":7,"question_id":80,"choice":[1,0],"confirm":true}`
	doneQBody  = `{"repo":"o/r","issue":7,"question_id":80}`
	doneBody   = `{"repo":"o/r","issue":9}`
	refusedMsg = "de Vraag op #7 is al beantwoord"
)

// doneCall is one call of the done action.
type doneCall struct {
	repo string
	nr   int
	qid  int64
}

// fakeActs is the answer and done actions; each call returns res and err.
type fakeActs struct {
	mu      sync.Mutex
	res     inboxact.Result
	err     error
	answers []inboxact.AnswerRequest
	repos   []string
	dones   []doneCall
}

func (f *fakeActs) answer(_ context.Context, repo string, req inboxact.AnswerRequest) (inboxact.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers, f.repos = append(f.answers, req), append(f.repos, repo)
	return f.res, f.err
}

func (f *fakeActs) done(_ context.Context, repo string, nr int, qid int64) (inboxact.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dones = append(f.dones, doneCall{repo, nr, qid})
	return f.res, f.err
}

func (f *fakeActs) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.answers) + len(f.dones)
}

// refusal is the error and result inboxact gives for a refused action.
func (f *fakeActs) refuse(reason string) *fakeActs {
	f.res, f.err = inboxact.Result{Reason: reason}, &inboxact.Refusal{Reason: reason}
	return f
}

// inboxSeed is the cache of o/r with an open question on 7 and a needs_action label on 9.
func inboxSeed(t *testing.T) *RepoCache {
	t.Helper()
	ov := overview.Overview{Questions: []overview.Question{{Repo: seedSlug, Number: 7, Title: "seven", Need: "do", ID: 80}}}
	pl := priorities.Repo{Slug: seedSlug, Issues: []priorities.Issue{
		{Number: 7, Title: "seven", Labels: []string{}},
		// The check_on date is today of the test clock (see cacheDeps), so #9 shows despite its block label.
		{Number: 9, Title: "nine", Labels: []string{"needs_action", "blocked_external"},
			Wait: &priorities.Wait{Form: "check_on", Date: testToday}},
	}}
	c, _ := seededCache(t, seed{slug: seedSlug, ov: ov, pl: pl})
	return c
}

func actsHandler(t *testing.T, acts *fakeActs) http.Handler {
	t.Helper()
	d := cacheDeps(inboxSeed(t), noRuns)
	d.AnswerInbox, d.DoneInbox = acts.answer, acts.done
	return New(testSite(), d)
}

func post(h http.Handler, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Host = rankHost
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// actionNumbers is the issue numbers of the needs_action stack of /api/inbox.
func actionNumbers(t *testing.T, h http.Handler) []int {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, pathInbox, nil)
	req.Host = rankHost
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var body struct {
		NeedsAction []struct {
			Number int `json:"number"`
		} `json:"needs_action"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	out := []int{}
	for _, it := range body.NeedsAction {
		out = append(out, it.Number)
	}
	return out
}

func TestInboxActionRefusals(t *testing.T) {
	notJSON := map[string]string{"Origin": "http://" + rankHost, "Content-Type": "text/plain"}
	evil := map[string]string{"Origin": "http://evil.example", "Content-Type": "application/json"}
	other := errors.New("forge down")
	tests := []struct {
		name, path, body string
		headers          map[string]string
		acts             *fakeActs
		want             int
		called           bool
		contain          string
	}{
		{"answer not json", pathAnswer, answerBody, notJSON, &fakeActs{}, 415, false, ""},
		{"answer foreign origin", pathAnswer, answerBody, evil, &fakeActs{}, 403, false, ""},
		{"answer without question id", pathAnswer, `{"repo":"o/r","issue":7}`, okHeaders, &fakeActs{}, 422, false, ""},
		{"answer refused", pathAnswer, answerBody, okHeaders, (&fakeActs{}).refuse(refusedMsg), 422, true, refusedMsg},
		{"answer forge error", pathAnswer, answerBody, okHeaders, &fakeActs{err: other}, 500, true, "forge down"},
		{"done not json", pathDone, doneBody, notJSON, &fakeActs{}, 415, false, ""},
		{"done foreign origin", pathDone, doneBody, evil, &fakeActs{}, 403, false, ""},
		{"done issue zero", pathDone, `{"repo":"o/r","issue":0}`, okHeaders, &fakeActs{}, 422, false, ""},
		{"done refused", pathDone, doneBody, okHeaders, (&fakeActs{}).refuse(refusedMsg), 422, true, refusedMsg},
		{"done forge error", pathDone, doneBody, okHeaders, &fakeActs{err: other}, 500, true, "forge down"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := actsHandler(t, tt.acts)
			rec := post(h, tt.path, tt.body, tt.headers)
			if rec.Code != tt.want || !strings.Contains(rec.Body.String(), tt.contain) {
				t.Errorf("status = %d, body %s, want %d containing %q", rec.Code, rec.Body, tt.want, tt.contain)
			}
			if got := tt.acts.calls() > 0; got != tt.called {
				t.Errorf("action called = %v, want %v", got, tt.called)
			}
			// Nothing was written, so the inbox still shows both items.
			if got := actionNumbers(t, h); !reflect.DeepEqual(got, []int{7, 9}) {
				t.Errorf("needs_action after %s = %v, want [7 9]", tt.name, got)
			}
		})
	}
}

func TestInboxAnswerPostsAndDropsTheQuestion(t *testing.T) {
	acts := &fakeActs{res: inboxact.Result{Posted: true, URL: actURL}}
	h := actsHandler(t, acts)
	rec := post(h, pathAnswer, answerBody, okHeaders)
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != `{"posted":true,"url":"`+actURL+`"}` {
		t.Fatalf("got %d %s, want 200 posted with the url", rec.Code, got)
	}
	want := inboxact.AnswerRequest{Issue: 7, QuestionID: 80, Choice: []int{1, 0}, Confirm: true}
	if len(acts.answers) != 1 || !reflect.DeepEqual(acts.answers[0], want) || acts.repos[0] != seedSlug {
		t.Errorf("answers = %+v in %v, want %+v in o/r", acts.answers, acts.repos, want)
	}
	if got := actionNumbers(t, h); !reflect.DeepEqual(got, []int{9}) {
		t.Errorf("needs_action after the answer = %v, want [9]", got)
	}
}

func TestInboxAnswerFreeText(t *testing.T) {
	acts := &fakeActs{res: inboxact.Result{Posted: true}}
	rec := post(actsHandler(t, acts), pathAnswer, `{"repo":"o/r","issue":7,"question_id":80,"free":"use 8080"}`, okHeaders)
	want := inboxact.AnswerRequest{Issue: 7, QuestionID: 80, Free: "use 8080"}
	if rec.Code != 200 || len(acts.answers) != 1 || !reflect.DeepEqual(acts.answers[0], want) {
		t.Errorf("got %d %s, answers %+v, want 200 and %+v", rec.Code, rec.Body, acts.answers, want)
	}
}

func TestInboxDonePostsAndDropsTheItem(t *testing.T) {
	tests := []struct {
		name, body string
		call       doneCall
		left       []int
	}{
		{"question done", doneQBody, doneCall{seedSlug, 7, 80}, []int{9}},
		{"label done", doneBody, doneCall{seedSlug, 9, 0}, []int{7}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			acts := &fakeActs{res: inboxact.Result{Posted: true}}
			h := actsHandler(t, acts)
			rec := post(h, pathDone, tt.body, okHeaders)
			if got := strings.TrimSpace(rec.Body.String()); rec.Code != 200 || got != `{"posted":true,"url":""}` {
				t.Fatalf("got %d %s, want 200 posted", rec.Code, got)
			}
			if len(acts.dones) != 1 || acts.dones[0] != tt.call {
				t.Errorf("dones = %+v, want [%+v]", acts.dones, tt.call)
			}
			if got := actionNumbers(t, h); !reflect.DeepEqual(got, tt.left) {
				t.Errorf("needs_action after done = %v, want %v", got, tt.left)
			}
		})
	}
}

// Production change that turns it red: the label patch dropping every label, so the
// blocked_external of the issue is lost from the cached planning.
func TestInboxDoneKeepsOtherLabels(t *testing.T) {
	c := inboxSeed(t)
	d := cacheDeps(c, noRuns)
	acts := &fakeActs{res: inboxact.Result{Posted: true}}
	d.AnswerInbox, d.DoneInbox = acts.answer, acts.done
	post(New(testSite(), d), pathDone, doneBody, okHeaders)
	var labels []string
	c.PatchPlanning(seedSlug, func(r priorities.Repo) priorities.Repo {
		labels = r.Issues[1].Labels
		return r
	})
	if !reflect.DeepEqual(labels, []string{"blocked_external"}) {
		t.Errorf("labels of #9 = %v, want [blocked_external]", labels)
	}
}

func TestInboxActionsAbsentWithoutDeps(t *testing.T) {
	d := cacheDeps(inboxSeed(t), noRuns)
	d.AnswerInbox, d.DoneInbox = nil, nil
	h := New(testSite(), d)
	for _, p := range []string{pathAnswer, pathDone} {
		if rec := post(h, p, doneBody, okHeaders); rec.Code != 404 && rec.Code != 405 {
			t.Errorf("POST %s = %d, want 404 or 405", p, rec.Code)
		}
	}
}

func TestInboxAnswerRole(t *testing.T) {
	tests := []struct {
		name string
		role func(context.Context) InboxRole
		want string
	}{
		{"no role", func(context.Context) InboxRole {
			return InboxRole{Login: "bot", Reason: "bot mag geen Vragen beantwoorden"}
		}, `{"ok":false,"login":"bot","reason":"bot mag geen Vragen beantwoorden"}`},
		{"role", func(context.Context) InboxRole { return InboxRole{OK: true, Login: "alice"} },
			`{"ok":true,"login":"alice","reason":""}`},
		{"off", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := cacheDeps(inboxSeed(t), noRuns)
			d.AnswerRole = tt.role
			rec := get(New(testSite(), d), pathInbox)
			if got := string(decode(t, rec.Body.Bytes())["answer_role"]); got != tt.want {
				t.Errorf("answer_role = %s, want %s", got, tt.want)
			}
		})
	}
}
