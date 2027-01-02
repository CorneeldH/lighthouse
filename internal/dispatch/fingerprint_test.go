package dispatch

import (
	"slices"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

func onHoldPre(b forge.Blocker) Pre {
	return Pre{Items: []Item{{Issue: 1, Status: "On hold", BlockedBy: []forge.Blocker{b}}}}
}

func TestFingerprintChangesOnMergedBlocker(t *testing.T) {
	t.Parallel()
	open := forge.Blocker{Repo: "o/r", Issue: 5, State: "OPEN"}
	base := Fingerprint(onHoldPre(open))

	merged := open
	merged.MergedPR = true
	if Fingerprint(onHoldPre(merged)) == base {
		t.Error("fingerprint unchanged after blocker got a merged PR")
	}
	closed := open
	closed.State = "CLOSED"
	if Fingerprint(onHoldPre(closed)) == base {
		t.Error("fingerprint unchanged after blocker closed")
	}
}

func TestFingerprintChangesOnGreenCheck(t *testing.T) {
	t.Parallel()
	mk := func(checks string, withRun bool) Pre {
		p := Pre{Items: []Item{{Issue: 1, Status: "Controller", PRs: []forge.PR{{Number: 9, State: "OPEN", Checks: checks}}}}}
		if withRun {
			p.OpenRuns = []runs.OpenRun{{ID: 1, Issue: 1, StartedAt: time.Unix(100, 0)}}
		}
		return p
	}
	if Fingerprint(mk("PENDING", true)) == Fingerprint(mk("SUCCESS", true)) {
		t.Error("item with open run: checks change not seen")
	}
	if Fingerprint(mk("PENDING", false)) != Fingerprint(mk("SUCCESS", false)) {
		t.Error("item without open run: checks change should not count")
	}
}

func TestFingerprintIgnoresOrder(t *testing.T) {
	t.Parallel()
	t0 := time.Unix(100, 0)
	pre := Pre{
		Items: []Item{
			{Issue: 1, Status: "On hold", BlockedBy: []forge.Blocker{{Repo: "o/r", Issue: 5}, {Repo: "o/r", Issue: 6}}},
			{Issue: 2, Status: "Controller", PRs: []forge.PR{{Number: 7}, {Number: 8}}},
		},
		OpenRuns: []runs.OpenRun{{ID: 1, Issue: 2, StartedAt: t0}, {ID: 2, Issue: 1, StartedAt: t0}},
	}
	rev := Pre{
		Items: []Item{
			{Issue: 2, Status: "Controller", PRs: []forge.PR{{Number: 8}, {Number: 7}}},
			{Issue: 1, Status: "On hold", BlockedBy: []forge.Blocker{{Repo: "o/r", Issue: 6}, {Repo: "o/r", Issue: 5}}},
		},
		OpenRuns: slices.Clone(pre.OpenRuns),
	}
	slices.Reverse(rev.OpenRuns)
	if Fingerprint(pre) != Fingerprint(rev) {
		t.Error("fingerprint depends on order")
	}
}

func TestFingerprintEmptyAndNilAgree(t *testing.T) {
	t.Parallel()
	a := Pre{Items: []Item{{Issue: 1, Status: "Controller"}}}
	b := Pre{Items: []Item{{Issue: 1, Status: "Controller", BlockedBy: []forge.Blocker{}, PRs: []forge.PR{}}}, OpenRuns: []runs.OpenRun{}}
	if Fingerprint(a) != Fingerprint(b) {
		t.Error("nil and empty lists hash differently")
	}
}

func TestFingerprintIgnoresComments(t *testing.T) {
	t.Parallel()
	a := Pre{Items: []Item{{Issue: 1, Status: "Controller"}}}
	b := Pre{Items: []Item{{Issue: 1, Status: "Controller", Comments: []Comment{{ID: 1, Body: "x"}}}}}
	if Fingerprint(a) != Fingerprint(b) {
		t.Error("comments changed the fingerprint")
	}
}

func TestFingerprintIgnoresBlockersOutsideOnHold(t *testing.T) {
	t.Parallel()
	mk := func(merged bool) Pre {
		return Pre{Items: []Item{{Issue: 1, Status: "Controller", BlockedBy: []forge.Blocker{{Repo: "o/r", Issue: 5, MergedPR: merged}}}}}
	}
	if Fingerprint(mk(false)) != Fingerprint(mk(true)) {
		t.Error("blocker of a Controller item changed the fingerprint")
	}
}

func TestFingerprintEveryInputCounts(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	base := func() Pre {
		return Pre{
			Items: []Item{{
				Issue: 1, Status: "Controller", Priority: "P1", ItemUpdatedAt: t0, IssueUpdatedAt: t0,
				PRs: []forge.PR{{Number: 9, State: "OPEN", Checks: "PENDING"}},
			}},
			OpenRuns: []runs.OpenRun{{ID: 1, Issue: 1, StartedAt: t0}},
		}
	}
	tests := []struct {
		name   string
		change func(*Pre)
	}{
		{"status", func(p *Pre) { p.Items[0].Status = "On hold" }},
		{"priority", func(p *Pre) { p.Items[0].Priority = "P2" }},
		{"item_updated_at", func(p *Pre) { p.Items[0].ItemUpdatedAt = t0.Add(time.Second) }},
		{"issue_updated_at", func(p *Pre) { p.Items[0].IssueUpdatedAt = t0.Add(time.Second) }},
		{"extra item", func(p *Pre) { p.Items = append(p.Items, Item{Issue: 2, Status: "Controller"}) }},
		{"extra open run", func(p *Pre) { p.OpenRuns = append(p.OpenRuns, runs.OpenRun{ID: 2, Issue: 3, StartedAt: t0}) }},
		{"removed open run", func(p *Pre) { p.OpenRuns = nil }},
		{"open run id", func(p *Pre) { p.OpenRuns[0].ID = 2 }},
		{"open run started_at", func(p *Pre) { p.OpenRuns[0].StartedAt = t0.Add(time.Second) }},
		{"open run issue", func(p *Pre) { p.OpenRuns[0].Issue = 2 }},
		{"pr state", func(p *Pre) { p.Items[0].PRs[0].State = "MERGED" }},
		{"pr draft", func(p *Pre) { p.Items[0].PRs[0].Draft = true }},
		{"pr mergeable", func(p *Pre) { p.Items[0].PRs[0].Mergeable = "CONFLICTING" }},
		{"pr head_sha", func(p *Pre) { p.Items[0].PRs[0].HeadSHA = "abc" }},
	}
	want := Fingerprint(base())
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := base()
			tc.change(&p)
			if Fingerprint(p) == want {
				t.Errorf("changing %s left the fingerprint unchanged", tc.name)
			}
		})
	}
}

func TestFingerprintStands(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	mk := func(stands map[int64]workplace.Stand) Pre {
		return Pre{
			Items:    []Item{{Issue: 1, Status: "Controller"}},
			OpenRuns: []runs.OpenRun{{ID: 1, Issue: 1, StartedAt: t0}},
			Stands:   stands,
		}
	}
	working := Fingerprint(mk(map[int64]workplace.Stand{1: workplace.Working}))
	for name, stands := range map[string]map[int64]workplace.Stand{
		"done":           {1: workplace.Done},
		"waiting":        {1: workplace.Waiting},
		"not measurable": nil,
	} {
		if Fingerprint(mk(stands)) == working {
			t.Errorf("stand %s hashes like working", name)
		}
	}
	if Fingerprint(mk(map[int64]workplace.Stand{1: workplace.Working, 9: workplace.Done})) != working {
		t.Error("the stand of a run that is not open changed the fingerprint")
	}
}

// Activity and a permission note do not change the fingerprint: they change every tick, and
// the boundaries make the tick look at them in time. A parking does, through the markers.
func TestFingerprintIgnoresActivity(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	mk := func(states map[int64]RunState) Pre {
		return Pre{
			Items:    []Item{{Issue: 1, Status: "Controller"}},
			OpenRuns: []runs.OpenRun{{ID: 1, Issue: 1, StartedAt: t0}},
			Runs:     states,
		}
	}
	base := Fingerprint(mk(map[int64]RunState{1: {}}))
	for name, state := range map[string]RunState{
		"not measured": {},
		"last event":   {Transcript: &workplace.Transcript{LastEvent: t0.Add(time.Minute)}},
		"permission":   {Permission: &Permission{At: t0.Add(time.Minute), Tool: "Write"}},
		"session at":   {SessionAt: t0.Add(time.Minute)},
		"gone":         {Gone: true},
	} {
		states := map[int64]RunState{1: state}
		if name == "not measured" {
			states = nil
		}
		if Fingerprint(mk(states)) != base {
			t.Errorf("%s changed the fingerprint", name)
		}
	}
}

// The markers and the pause flag decide whether a tick has work: a marker whose reset_at
// passed hands its run back, and a pause that ends opens the starts again. Order is no change.
func TestFingerprintMarkersAndPause(t *testing.T) {
	t.Parallel()
	mk := func(session, created, reset string) park.Marker {
		return park.Marker{SessionID: session, Controller: true, CreatedAt: created, ResetAt: reset}
	}
	a := mk("a", "2026-10-31T10:00:00Z", "2026-10-31T15:00:00Z")
	b := mk("b", "2026-10-31T10:00:00Z", "2026-10-31T15:00:00Z")
	until := time.Date(2026, 10, 31, 21, 0, 0, 0, time.UTC)
	base := Fingerprint(Pre{Markers: []park.Marker{a, b}, PauseUntil: until})

	if got := Fingerprint(Pre{Markers: []park.Marker{b, a}, PauseUntil: until}); got != base {
		t.Error("marker order changed the fingerprint")
	}
	for name, pre := range map[string]Pre{
		"extra marker":     {Markers: []park.Marker{a, b, mk("c", "2026-10-31T10:00:00Z", "2026-10-31T15:00:00Z")}, PauseUntil: until},
		"other reset_at":   {Markers: []park.Marker{a, mk("b", "2026-10-31T10:00:00Z", "2026-10-31T16:00:00Z")}, PauseUntil: until},
		"other created_at": {Markers: []park.Marker{a, mk("b", "2026-10-31T11:00:00Z", "2026-10-31T15:00:00Z")}, PauseUntil: until},
		"other pause":      {Markers: []park.Marker{a, b}, PauseUntil: until.Add(time.Hour)},
		"no pause":         {Markers: []park.Marker{a, b}},
	} {
		if Fingerprint(pre) == base {
			t.Errorf("%s: fingerprint unchanged", name)
		}
	}
}

// An unreadable marker file and a node whose markers could not be read hold a parked run and the
// idle net: once either clears, the tick must gather to see whether the marker is really gone.
// The order of the unreadable sessions is no change, and none hashes like a Pre without the field.
func TestFingerprintUnreadableMarkers(t *testing.T) {
	t.Parallel()
	base := Fingerprint(Pre{Unreadable: []string{"a", "b"}})
	if got := Fingerprint(Pre{Unreadable: []string{"b", "a"}}); got != base {
		t.Error("unreadable order changed the fingerprint")
	}
	if Fingerprint(Pre{Unreadable: []string{}}) != Fingerprint(Pre{}) {
		t.Error("an empty unreadable list hashes unlike a nil one")
	}
	for name, pre := range map[string]Pre{
		"unreadable cleared": {},
		"other unreadable":   {Unreadable: []string{"a"}},
		"markers incomplete": {Unreadable: []string{"a", "b"}, MarkersIncomplete: true},
	} {
		if Fingerprint(pre) == base {
			t.Errorf("%s: fingerprint unchanged", name)
		}
	}
}

// A refused merge is noted on the open run; the note must wake the tick, and an empty note must
// hash like a run from before the field existed.
func TestFingerprintChangesOnMergeSHA(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	mk := func(sha string) Pre {
		return Pre{
			Items:    []Item{{Issue: 1, Status: "Controller"}},
			OpenRuns: []runs.OpenRun{{ID: 1, Issue: 1, StartedAt: t0, MergeSHA: sha}},
		}
	}
	if Fingerprint(mk("")) == Fingerprint(mk("abc1234")) {
		t.Error("a merge note on the open run did not change the fingerprint")
	}
	if Fingerprint(mk("abc1234")) == Fingerprint(mk("def5678")) {
		t.Error("a different merge sha hashed the same")
	}
}

// The pusher marks its row when it pushed; the mark changes the rules of the row, so it must
// wake the tick.
func TestFingerprintChangesOnPushedSHA(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	mk := func(sha string) Pre {
		return Pre{
			Items:    []Item{{Issue: 1, Status: "Controller"}},
			OpenRuns: []runs.OpenRun{{ID: 1, Issue: 1, StartedAt: t0, PushedSHA: sha}},
		}
	}
	if Fingerprint(mk("")) == Fingerprint(mk("3f2a1bc")) {
		t.Error("a pushed mark on the open run did not change the fingerprint")
	}
}

// Fails if the PR of an open scheduled run, or its pr_at, stays out of the fingerprint: a PR that
// turns green or red without a board change would wait for the stale gather, and so would the
// first tick after the PR opened.
func TestFingerprintScheduledRun(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 10, 31, 10, 0, 0, 0, time.UTC)
	branch := "scheduled/x-20261031T0400-1"
	mk := func(checks string, prAt time.Time) Pre {
		return Pre{
			OpenRuns:     []runs.OpenRun{{ID: 1, Schedule: "x", Branch: branch, StartedAt: t0, PRAt: prAt}},
			ScheduledPRs: map[string][]forge.PR{branch: {{Number: 9, State: "OPEN", Checks: checks}}},
		}
	}
	if Fingerprint(mk("PENDING", t0)) == Fingerprint(mk("SUCCESS", t0)) {
		t.Error("checks of the scheduled run's PR changed, the fingerprint did not")
	}
	if Fingerprint(mk("PENDING", time.Time{})) == Fingerprint(mk("PENDING", t0)) {
		t.Error("pr_at of the scheduled run changed, the fingerprint did not")
	}
	// An issue run hashes as before the fields existed.
	issue := Pre{OpenRuns: []runs.OpenRun{{ID: 1, Issue: 1, StartedAt: t0}}}
	withNil := issue
	withNil.ScheduledPRs = map[string][]forge.PR{}
	if Fingerprint(issue) != Fingerprint(withNil) {
		t.Error("an empty ScheduledPRs changed the fingerprint")
	}
}

// A To do item that Prepare kept (the tick parked it) hashes its blockers like the On hold
// remnant did: a blocker that closes, or gets a merged PR, changes the fingerprint, so the tick
// gathers and unparks. Hashing the blockers of On hold items only turns this red.
func TestFingerprintIncludesParkedToDoBlockers(t *testing.T) {
	t.Parallel()
	mk := func(b forge.Blocker) Pre {
		return Pre{Items: []Item{{Issue: 1, Status: "To do", BlockedBy: []forge.Blocker{b}}}}
	}
	open := forge.Blocker{Repo: "x/y", Issue: 5, State: "OPEN"}
	closed, merged := open, open
	closed.State, merged.MergedPR = "CLOSED", true
	if Fingerprint(mk(closed)) == Fingerprint(mk(open)) {
		t.Error("fingerprint unchanged after the blocker of a parked To do item closed")
	}
	if Fingerprint(mk(merged)) == Fingerprint(mk(open)) {
		t.Error("fingerprint unchanged after the blocker of a parked To do item got a merged PR")
	}
}

// controllerPre is one Controller item with one blocker, merged or not; labels are the item's labels.
func controllerPre(merged bool, labels ...string) Pre {
	pre := Pre{Items: []Item{{Issue: 1, Status: "Controller", Labels: labels,
		BlockedBy: []forge.Blocker{{Repo: "x/y", Issue: 5, State: "OPEN", MergedPR: merged}}}}}
	pre.Repo.Labels = testLabels
	return pre
}

// A Controller item the tick parked (it carries the blocked-issue label) hashes its blockers: the
// blocker that gets a merged PR must wake the tick, or the unpark never comes.
func TestFingerprintChangesWhenBlockerOfParkedControllerItemCloses(t *testing.T) {
	t.Parallel()
	if Fingerprint(controllerPre(false, testLabels.BlockedIssue)) == Fingerprint(controllerPre(true, testLabels.BlockedIssue)) {
		t.Error("fingerprint unchanged after the blocker of a parked Controller item got a merged PR")
	}
}

// A Controller item without the label is no parked work: its blockers stay out of the hash, so the
// tick does not wake more often than before.
func TestFingerprintIgnoresBlockersOfPlainControllerItem(t *testing.T) {
	t.Parallel()
	if Fingerprint(controllerPre(false, "bug")) != Fingerprint(controllerPre(true, "bug")) {
		t.Error("blocker of a plain Controller item changed the fingerprint")
	}
}

// A manual push changes no board field: without PushedQuestion in the fingerprint the tick would
// skip the repo and never see it. Zero hashes as before the field existed.
func TestFingerprintChangesWithPushedQuestion(t *testing.T) {
	t.Parallel()
	mk := func(id int64) Pre { return Pre{Items: []Item{{Issue: 1, Status: "Controller", PushedQuestion: id}}} }
	if Fingerprint(mk(0)) == Fingerprint(mk(70)) {
		t.Error("PushedQuestion 70 did not change the fingerprint")
	}
	if Fingerprint(mk(70)) == Fingerprint(mk(71)) {
		t.Error("another PushedQuestion hashed the same")
	}
}
