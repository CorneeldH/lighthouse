package server

import (
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
)

func TestInboxEndpointServesBody(t *testing.T) {
	c, _ := seededCache(t, seed{slug: seedSlug})
	rec := get(New(testSite(), cacheDeps(c, noRuns)), pathInbox)
	if rec.Code != 200 {
		t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
	}
	body := decode(t, rec.Body.Bytes())
	for _, key := range []string{"needs_action", "needs_session", "needs_session_hidden", "empty_milestones", "contradictions"} {
		if string(body[key]) != "[]" {
			t.Errorf("%s = %s, want []", key, body[key])
		}
	}
	got, _ := sourcesIn(t, rec)
	wantState(t, got, seedSlug, priorities.StateReady)
}

// Production change that turns it red: the inbox built without the overview of the cache, or
// with the labels of no repo, so the returned issue lands in no stack.
func TestInboxShowsTheQuestionOfTheCache(t *testing.T) {
	ov := overview.Overview{
		Questions: []overview.Question{{Repo: seedSlug, Number: 3, Title: "three", Need: "decide"}},
		Returned:  []overview.Returned{{Repo: seedSlug, Number: 5, Title: "five", Needs: "needs_session"}},
	}
	pl := priorities.Repo{Slug: seedSlug, Issues: []priorities.Issue{{Number: 3, Title: "three"}, {Number: 5, Title: "five"}}}
	c, _ := seededCache(t, seed{slug: seedSlug, ov: ov, pl: pl})
	rec := get(New(testSite(), cacheDeps(c, noRuns)), pathInbox)
	if n := listLen(t, rec.Body.Bytes(), "needs_action"); n != 1 {
		t.Errorf("needs_action = %s, want the open question", rec.Body)
	}
	if n := listLen(t, rec.Body.Bytes(), "needs_session"); n != 1 {
		t.Errorf("needs_session = %s, want the returned issue", rec.Body)
	}
}

// Production change that turns it red: the hidden parameter ignored, so the hidden repo is
// read, or every repo but the hidden one left off.
func TestInboxHiddenParamSkipsRepoCalls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fakes := map[string]*cacheForge{cacheA: {ovDelay: time.Second}, cacheB: {}}
		h, stop := liveCache([]string{cacheA, cacheB}, fakes)
		defer stop()
		getURL(h, pathInbox+"?hidden="+cacheB)
		time.Sleep(2 * time.Second)
		got, _ := sourcesIn(t, getURL(h, pathInbox+"?hidden="+cacheB))
		wantState(t, got, cacheA, priorities.StateReady)
		wantState(t, got, cacheB, priorities.StateOff)
		if n := fakes[cacheB].calls.Load(); n != 0 {
			t.Errorf("forge calls of %s = %d, want 0", cacheB, n)
		}
	})
}

// Production change that turns it red: the endpoint serving the item without the question id,
// the option texts or the rights of the cached question.
func TestInboxServesQuestionIDOptionsAndConfirm(t *testing.T) {
	ov := overview.Overview{Questions: []overview.Question{{Repo: seedSlug, Number: 3, Title: "three", Need: "do", ID: 77,
		Options: [][]string{{"Yes", "No"}}, Rights: &overview.Rights{SHA: "abc123", PR: 12}}}}
	c, _ := seededCache(t, seed{slug: seedSlug, ov: ov, pl: priorities.Repo{Slug: seedSlug}})
	rec := get(New(testSite(), cacheDeps(c, noRuns)), pathInbox)
	var body struct {
		NeedsAction []map[string]json.RawMessage `json:"needs_action"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.NeedsAction) != 1 {
		t.Fatalf("body %s: %v", rec.Body, err)
	}
	it := body.NeedsAction[0]
	got := string(it["question_id"]) + " " + string(it["options"]) + " " + string(it["confirm"])
	if want := `77 [["Yes","No"]] {"sha":"abc123","pr":12}`; got != want {
		t.Errorf("item = %s, want %s", got, want)
	}
}
