package dispatch

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
)

// SnapshotVersion is the version of the snapshot JSON; ReadSnapshot refuses any other.
const SnapshotVersion = 1

// Snapshot is what one tick knows about one repo: its board items in Controller or On hold, in
// To do with an own 🤖 Parked, or with an open run, with their PRs and trusted comments, and its open runs.
type Snapshot struct {
	Version    int            `json:"version"`
	Repo       string         `json:"repo"`
	TokenLogin string         `json:"token_login"`
	GatheredAt time.Time      `json:"gathered_at"`
	Items      []Item         `json:"items"` // sorted by issue
	OpenRuns   []runs.OpenRun `json:"open_runs"`
	// ScheduledPRs are the PRs of the branch of each open scheduled run, by branch: a scheduled
	// run has no board item to carry them.
	ScheduledPRs map[string][]forge.PR `json:"scheduled_prs,omitempty"`
	// AutoPRs are the open PRs no run made (Pre.AutoPRs), by number: the candidates of merge-auto.
	// AutoPRComments are the trusted comments of each of them that could merge, by number.
	AutoPRs        []forge.PR        `json:"auto_prs,omitempty"`
	AutoPRComments map[int][]Comment `json:"auto_pr_comments,omitempty"`
}

// Item is one board item of the repo that Prepare keeps: Controller, On hold, To do with an own
// 🤖 Parked, or any status with an open run.
type Item struct {
	Issue    int    `json:"issue"`
	Title    string `json:"title"`
	State    string `json:"state"`
	ItemID   string `json:"item_id"`
	Status   string `json:"status"`   // "Controller", "On hold" or "To do"; any with an open run
	Priority string `json:"priority"` // option name, "" when unset
	// PrioWeight is the priority weight of #445 (milestone rank and blockers); 0 for none.
	PrioWeight float64 `json:"prio_weight,omitempty"`
	// OpenMilestone: the issue has a milestone that is open (milestone work).
	OpenMilestone bool `json:"open_milestone,omitempty"`
	// RepoMilestones: the repo has at least one open milestone.
	RepoMilestones bool            `json:"repo_milestones,omitempty"`
	ItemUpdatedAt  time.Time       `json:"item_updated_at"`
	IssueUpdatedAt time.Time       `json:"issue_updated_at"`
	Labels         []string        `json:"labels,omitempty"` // label names of the issue
	BlockedBy      []forge.Blocker `json:"blocked_by"`
	PRs            []forge.PR      `json:"prs"`      // closing PRs plus PRs on the open run's branch, by number
	Comments       []Comment       `json:"comments"` // trusted authors only, oldest first
	// Body is the issue body, read only for an issue with the dependabot-repair label: its
	// marker names the PR, head SHA and branch the repair starts on.
	Body string `json:"body,omitempty"`
	// PushedQuestion is the id of the open pusher Vraag (the last turn, unanswered) whose SHA
	// origin already holds on its branch: a push by hand. 0 otherwise. Prepare reads it only for
	// an item in Controller whose last run is a push row closed on a question.
	PushedQuestion int64 `json:"pushed_question,omitempty"`
}

// Comment is an issue comment by a trusted author.
type Comment struct {
	ID        int64  `json:"id"`
	Author    string `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
	URL       string `json:"url"`
	Rocket    bool   `json:"rocket"` // a 🚀 from the token login
}

// ProtocolComments returns the comments in the shape protocol.Classify reads. Only the
// token's 🚀 counts, so Rockets is 1 when Rocket is set and 0 otherwise.
func (i Item) ProtocolComments() []protocol.Comment {
	out := make([]protocol.Comment, 0, len(i.Comments))
	for _, c := range i.Comments {
		pc := protocol.Comment{ID: c.ID, Author: c.Author, Body: c.Body, CreatedAt: c.CreatedAt, URL: c.URL}
		if c.Rocket {
			pc.Rockets = 1
		}
		out = append(out, pc)
	}
	return out
}

// ReadSnapshot reads a snapshot file, refusing one with another Version.
func ReadSnapshot(path string) (Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Snapshot{}, fmt.Errorf("dispatch: read snapshot: %w", err)
	}
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return Snapshot{}, fmt.Errorf("dispatch: decode snapshot %s: %w", path, err)
	}
	if s.Version != SnapshotVersion {
		return Snapshot{}, fmt.Errorf("dispatch: snapshot %s has version %d, want %d", path, s.Version, SnapshotVersion)
	}
	return s, nil
}
