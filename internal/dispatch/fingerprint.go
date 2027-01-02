package dispatch

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

type fpItem struct {
	Issue          int         `json:"issue"`
	Status         string      `json:"status"`
	Priority       string      `json:"priority"`
	ItemUpdatedAt  time.Time   `json:"item_updated_at"`
	IssueUpdatedAt time.Time   `json:"issue_updated_at"`
	Blockers       []fpBlocker `json:"blockers"`
	PRs            []fpPR      `json:"prs"`
	// PushedQuestion is Item.PushedQuestion: a push by hand changes no board field. Zero hashes
	// as before it existed.
	PushedQuestion int64 `json:"pushed_question,omitempty"`
}

type fpBlocker struct {
	Repo     string `json:"repo"`
	Issue    int    `json:"issue"`
	State    string `json:"state"`
	MergedPR bool   `json:"merged_pr"`
}

type fpPR struct {
	Number    int    `json:"number"`
	State     string `json:"state"`
	Draft     bool   `json:"draft"`
	Mergeable string `json:"mergeable"`
	HeadSHA   string `json:"head_sha"`
	Checks    string `json:"checks"`
}

// fpAutoPR is an automatic PR as the fingerprint keeps it: an answer to its merge-auto Question
// changes only its UpdatedAt, as a new comment moves IssueUpdatedAt of an item.
type fpAutoPR struct {
	fpPR
	UpdatedAt time.Time `json:"updated_at"`
}

type fpRun struct {
	ID        int64            `json:"id"`
	Issue     int              `json:"issue"`
	StartedAt time.Time        `json:"started_at"`
	Stand     *workplace.Stand `json:"stand"` // nil: not measurable
	MergeSHA  string           `json:"merge_sha,omitempty"`
	// UnitGone is true when the run's unit was measured and is not running (#1159): the stop of a
	// unit changes no stand, so without it the tick would not look. Absent hashes as before.
	UnitGone  bool   `json:"unit_gone,omitempty"`
	PushedSHA string `json:"pushed_sha,omitempty"`
	// PRAt and PRs are of a scheduled run: its pr_at and the PRs of its branch. Empty for an
	// issue run, whose PRs are on its item, so its hash is as before they existed.
	PRAt time.Time `json:"pr_at,omitzero"`
	PRs  []fpPR    `json:"prs,omitempty"`
}

type fpClosed struct {
	Issue  int      `json:"issue"`
	Labels []string `json:"labels"`
}

type fpMarker struct {
	Key string `json:"key"` // session, created_at and reset_at: a new parking is a new key
}

// parkedOnController is a Controller item the tick parked: it carries the blocked-issue label.
func parkedOnController(pre Pre, it Item) bool {
	l := pre.Repo.Labels.BlockedIssue
	return it.Status == statusController && l != "" && slices.Contains(it.Labels, l)
}

// Fingerprint is the hex SHA-256 of what decides whether a tick has work: the board fields
// of the items, the blockers of parked items (To do, which Prepare keeps only with an own
// 🤖 Parked or an open run, the On hold remnant, and a Controller item that carries the
// blocked-issue label), the PRs of items with an open run, and the
// open runs with the stand of their session, the open pusher Vraag whose SHA origin holds
// (Item.PushedQuestion), the resume markers, the unreadable marker files,
// whether a node's markers could not be read, the end of the pause, and the closed issues that
// still carry a status label (label mode), and the open PRs no run made (Pre.AutoPRs): a new
// head, CI state or comment (UpdatedAt) of one is work for merge-auto.
// Comments are left out: a new comment moves IssueUpdatedAt. Activity and permission prompts
// are left out too: they change every tick, and Boundaries makes the tick look when their
// max_wait runs out. Lists are sorted and an empty list hashes like a nil one, so order and
// nil-ness never change the result.
func Fingerprint(pre Pre) string {
	hasRun := map[int]bool{}
	runsIn := make([]fpRun, 0, len(pre.OpenRuns))
	for _, r := range pre.OpenRuns {
		if r.Schedule == "" { // a scheduled run has no issue; it still counts as a run below
			hasRun[r.Issue] = true
		}
		f := fpRun{ID: r.ID, Issue: r.Issue, StartedAt: r.StartedAt.UTC(), MergeSHA: r.MergeSHA,
			PushedSHA: r.PushedSHA}
		if r.Schedule != "" {
			f.PRAt, f.PRs = r.PRAt.UTC(), fpPRs(pre.ScheduledPRs[r.Branch])
		}
		if stand, ok := pre.Stands[r.ID]; ok {
			f.Stand = &stand
		}
		if pre.Runs[r.ID].UnitStopped() {
			f.UnitGone = true
		}
		runsIn = append(runsIn, f)
	}
	slices.SortFunc(runsIn, func(a, b fpRun) int { return cmp.Compare(a.ID, b.ID) })

	items := make([]fpItem, 0, len(pre.Items))
	for _, it := range pre.Items {
		f := fpItem{
			Issue: it.Issue, Status: it.Status, Priority: it.Priority,
			ItemUpdatedAt: it.ItemUpdatedAt.UTC(), IssueUpdatedAt: it.IssueUpdatedAt.UTC(),
			Blockers: []fpBlocker{}, PRs: []fpPR{}, PushedQuestion: it.PushedQuestion,
		}
		if it.Status == statusToDo || it.Status == statusOnHold || parkedOnController(pre, it) {
			for _, b := range it.BlockedBy {
				f.Blockers = append(f.Blockers, fpBlocker{b.Repo, b.Issue, b.State, b.MergedPR})
			}
			slices.SortFunc(f.Blockers, func(a, b fpBlocker) int {
				return cmp.Or(cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.Issue, b.Issue))
			})
		}
		if hasRun[it.Issue] {
			f.PRs = append(f.PRs, fpPRs(it.PRs)...)
		}
		items = append(items, f)
	}
	slices.SortFunc(items, func(a, b fpItem) int { return cmp.Compare(a.Issue, b.Issue) })

	markers := make([]fpMarker, 0, len(pre.Markers))
	for _, m := range pre.Markers {
		markers = append(markers, fpMarker{m.Key()})
	}
	slices.SortFunc(markers, func(a, b fpMarker) int { return cmp.Compare(a.Key, b.Key) })

	// Both hold a parked run and the idle net, so a file or node that reads again wakes the tick.
	// Without either the hash is as before they counted.
	unreadable := slices.Sorted(slices.Values(pre.Unreadable))
	// A closed issue with a status label (label mode); without one the hash is as before they
	// counted.
	closed := fpClosedItems(pre.Closed)

	data, err := json.Marshal(struct {
		Items             []fpItem   `json:"items"`
		Runs              []fpRun    `json:"runs"`
		Markers           []fpMarker `json:"markers"`
		PauseUntil        time.Time  `json:"pause_until"`
		Unreadable        []string   `json:"unreadable,omitempty"`
		MarkersIncomplete bool       `json:"markers_incomplete,omitempty"`
		Closed            []fpClosed `json:"closed,omitempty"`
		AutoPRs           []fpAutoPR `json:"auto_prs,omitempty"`
	}{items, runsIn, markers, pre.PauseUntil.UTC(), unreadable, pre.MarkersIncomplete, closed, fpAutoPRs(pre.AutoPRs)})
	if err != nil {
		// Plain structs of strings, ints, bools and times cannot fail to marshal.
		panic("dispatch: fingerprint: " + err.Error())
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// fpClosedItems is closed as the fingerprint keeps them: issue and status labels, sorted; nil for
// none.
func fpClosedItems(closed []ClosedItem) []fpClosed {
	var out []fpClosed
	for _, c := range closed {
		out = append(out, fpClosed{c.Issue, slices.Sorted(slices.Values(c.Labels))})
	}
	slices.SortFunc(out, func(a, b fpClosed) int { return cmp.Compare(a.Issue, b.Issue) })
	return out
}

// fpAutoPRs is prs as the fingerprint keeps automatic PRs, with their UpdatedAt in UTC, sorted
// by number; nil for none.
func fpAutoPRs(prs []forge.PR) []fpAutoPR {
	var out []fpAutoPR
	for _, p := range prs {
		out = append(out, fpAutoPR{fpPR{p.Number, p.State, p.Draft, p.Mergeable, p.HeadSHA, p.Checks}, p.UpdatedAt.UTC()})
	}
	slices.SortFunc(out, func(a, b fpAutoPR) int { return cmp.Compare(a.Number, b.Number) })
	return out
}

// fpPRs is prs as the fingerprint keeps them, sorted by number; nil for none.
func fpPRs(prs []forge.PR) []fpPR {
	var out []fpPR
	for _, p := range prs {
		out = append(out, fpPR{p.Number, p.State, p.Draft, p.Mergeable, p.HeadSHA, p.Checks})
	}
	slices.SortFunc(out, func(a, b fpPR) int { return cmp.Compare(a.Number, b.Number) })
	return out
}
