package contradiction

import (
	"context"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

const (
	forgeKindGitLab = "gitlab"
	stateOpenBoard  = "OPEN"
	reasonNoBoard   = "geen board"
	reasonGitLab    = "gitlab: blocker-relaties niet betrouwbaar leesbaar (Free geeft een lege lijst)"
)

// blockerRules are the rules that read the blocked_by relations.
var blockerRules = []string{keyBlockedWithoutRelation, keyBlockedLapsed, keyRelationWithoutLabel, keyWaitCycle}

// Source is one repo to read: the forge and what the read needs besides it.
type Source struct {
	Slug   string
	Forge  forge.Forge
	Labels repoconfig.Labels
	// Board is false for a repo without a board: BoardItems would fail, so LoadRepo skips it.
	Board bool
	// OpenRuns returns the issues with an open run in this repo; nil when the runs are not readable.
	OpenRuns func(ctx context.Context) (map[int]bool, error)
	// OwnParked reports whether the tick parked issue itself; nil: ParkedByTick stays false.
	OwnParked func(ctx context.Context, issue int, updatedAt time.Time) (bool, error)
}

// Load reads every source and checks it. A read error of one repo fails the whole call with the
// slug in front: no partial result.
func Load(ctx context.Context, srcs []Source) (Result, error) {
	out := Result{Findings: []Finding{}, Unchecked: []Unchecked{}}
	for _, s := range srcs {
		res, err := LoadRepo(ctx, s)
		if err != nil {
			return Result{}, err
		}
		out.Findings = append(out.Findings, res.Findings...)
		out.Unchecked = append(out.Unchecked, res.Unchecked...)
	}
	return out, nil
}

// LoadRepo reads and checks one repo: one BoardItems (when the repo has a board) and one Planning.
func LoadRepo(ctx context.Context, s Source) (Result, error) {
	in, err := loadInput(ctx, s)
	if err != nil {
		return Result{}, fmt.Errorf("%s: %w", s.Slug, err)
	}
	return Check(in, s.Labels), nil
}

func loadInput(ctx context.Context, s Source) (Input, error) {
	plan, err := s.Forge.Planning(ctx)
	if err != nil {
		return Input{}, err
	}
	board, status, err := boardByIssue(ctx, s)
	if err != nil {
		return Input{}, err
	}
	in := Input{Repo: s.Slug, Unmeasured: unmeasuredRules(s)}
	for _, pi := range plan.Issues {
		is := Issue{Number: pi.Number, Labels: pi.Labels}
		if pi.Milestone != nil {
			is.MilestoneState = pi.Milestone.State
		}
		if s.Board {
			bi, ok := board[pi.Number]
			if !ok {
				in.OffBoard = append(in.OffBoard, pi.Number)
			}
			is.Status, is.Blockers = bi.EffectiveStatus(), status.Blockers(bi.BlockedBy)
			if err := markParked(ctx, s, &is, bi); err != nil {
				return Input{}, err
			}
		}
		in.Issues = append(in.Issues, is)
	}
	in.OpenRunIssues, err = openRuns(ctx, s, in.Issues)
	return in, err
}

// boardByIssue maps the open issues of the repo on the board; the board is shared and also shows
// other repos and closed items. status holds the status of every item, of any repo, so each
// blocker carries its own status (the exception of #1004). Without a board it reads nothing.
func boardByIssue(ctx context.Context, s Source) (map[int]forge.BoardItem, issuestate.BlockerStatus, error) {
	out := map[int]forge.BoardItem{}
	if !s.Board {
		return out, nil, nil
	}
	items, err := s.Forge.BoardItems(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, bi := range items {
		if bi.Repo == s.Slug && bi.Issue > 0 && bi.IssueState == stateOpenBoard {
			out[bi.Issue] = bi
		}
	}
	return out, issuestate.NewBlockerStatus(items), nil
}

// unmeasuredRules are the rules this source cannot measure.
func unmeasuredRules(s Source) map[string]string {
	out := map[string]string{}
	if s.Forge.Kind() == forgeKindGitLab {
		for _, k := range blockerRules {
			out[k] = reasonGitLab
		}
	}
	if !s.Board {
		for k := range boardRules {
			out[k] = reasonNoBoard
		}
	}
	return out
}

// markParked sets ParkedByTick for an issue on Controller with a block: the only issue whose
// verdict depends on it, so the only one that costs a Comments read.
func markParked(ctx context.Context, s Source, is *Issue, bi forge.BoardItem) error {
	if s.OwnParked == nil || is.Status != statusController || !hasBlock(*is, s.Labels) {
		return nil
	}
	own, err := s.OwnParked(ctx, is.Number, bi.IssueUpdatedAt)
	if err != nil {
		return fmt.Errorf("#%d: %w", is.Number, err)
	}
	is.ParkedByTick = own
	return nil
}

func hasBlock(is Issue, l repoconfig.Labels) bool {
	for _, name := range []string{l.BlockedIssue, l.BlockedExternal} {
		for _, have := range is.Labels {
			if name != "" && have == name {
				return true
			}
		}
	}
	return len(issuestate.ActiveBlockers(is.Blockers)) > 0
}

// openRuns reads the open runs only when an issue has an active blocker, the one case the rules
// consult them; otherwise it returns an empty set. nil means the runs are not readable.
func openRuns(ctx context.Context, s Source, issues []Issue) (map[int]bool, error) {
	needed := false
	for _, is := range issues {
		needed = needed || len(issuestate.ActiveBlockers(is.Blockers)) > 0
	}
	if !needed {
		return map[int]bool{}, nil
	}
	if s.OpenRuns == nil {
		return nil, nil
	}
	runs, err := s.OpenRuns(ctx)
	if err != nil {
		return nil, fmt.Errorf("open runs: %w", err)
	}
	return runs, nil
}
