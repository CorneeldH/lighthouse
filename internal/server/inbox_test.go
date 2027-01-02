package server

import (
	"encoding/json"
	"fmt"
	"net/http"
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
	for _, key := range []string{"needs_action", "needs_session", "empty_milestones", "contradictions"} {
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

// waitingIssue is a needs_action issue with a block label and a check_on date of testToday.
func waitingIssue() priorities.Repo {
	return priorities.Repo{Slug: seedSlug, Issues: []priorities.Issue{{Number: 4, Title: "four", PrioWeight: 2,
		Labels: []string{"needs_action", "blocked_external"}, Wait: &priorities.Wait{Form: "check_on", Date: testToday}}}}
}

// Production change that turns it red: the endpoint taking today from time.Now instead of the
// server clock, or passing no today at all, so a reached check_on date never shows.
func TestInboxTakesTodayFromTheServerClock(t *testing.T) {
	for _, c := range []struct {
		day   int
		shown int
	}{{1, 0}, {2, 1}} {
		cache, _ := seededCache(t, seed{slug: seedSlug, pl: waitingIssue()})
		d := cacheDeps(cache, noRuns)
		d.Now = func() time.Time { return time.Date(2027, 1, c.day, 12, 0, 0, 0, time.Local) }
		rec := get(New(testSite(), d), pathInbox)
		if n := listLen(t, rec.Body.Bytes(), "needs_action"); n != c.shown {
			t.Errorf("day %d: needs_action = %s, want %d items", c.day, rec.Body, c.shown)
		}
		if got, want := string(decode(t, rec.Body.Bytes())["needs_action_blocked"]), fmt.Sprint(1-c.shown); got != want {
			t.Errorf("day %d: needs_action_blocked = %s, want %s", c.day, got, want)
		}
	}
}

// Production change that turns it red: ignoring the milestone or priority parameter, reading
// yes as no, or accepting another value.
func TestInboxFilterParams(t *testing.T) {
	ov := overview.Overview{Questions: []overview.Question{{Repo: seedSlug, Number: 3, Title: "three", Need: "decide"}}}
	pl := priorities.Repo{Slug: seedSlug, Issues: []priorities.Issue{{Number: 3, Title: "three", PrioWeight: 2}}}
	cache, _ := seededCache(t, seed{slug: seedSlug, ov: ov, pl: pl})
	h := New(testSite(), cacheDeps(cache, noRuns))
	for query, want := range map[string]int{"": 1, "?priority=yes": 1, "?priority=no": 0, "?milestone=yes": 0, "?milestone=no": 1} {
		if n := listLen(t, getURL(h, pathInbox+query).Body.Bytes(), "needs_action"); n != want {
			t.Errorf("%s: needs_action has %d items, want %d", query, n, want)
		}
	}
	for _, query := range []string{"?milestone=maybe", "?priority=YES"} {
		if rec := getURL(h, pathInbox+query); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", query, rec.Code)
		}
	}
}
