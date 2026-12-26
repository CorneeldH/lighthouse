package scopedrift

import (
	"context"
	"strconv"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

const (
	scoreSource      = "scope"
	scorePrefix      = "scope."
	nameUnmeasurable = scorePrefix + "unmeasurable"

	labelNoPlan         = "no_plan"
	labelUnreadablePlan = "unreadable_plan"
	labelNoPR           = "no_pr"
	labelNoSession      = "no_session"
)

// Trajectory is what Measure needs of one trajectory. Branch is the one
// non-empty sessions.branch of its sessions; with several, the most recent one
// that has a merged PR as HeadRef; no merged PR means no_pr.
type Trajectory struct {
	ID          int64
	Repo        string
	Issue       int
	PlanPath    string
	Branch      string
	SessionKeys []string
}

// Deps are the readers Measure calls; each says with ok or found that its
// input is missing, which is not an error.
type Deps struct {
	PlanTexts   func(ctx context.Context, t Trajectory) (texts []string, ok bool, err error)
	PRFiles     func(ctx context.Context, branch string) (files []string, pr int, ok bool, err error)
	Signals     func(ctx context.Context, t Trajectory) (perSession []reading.ScopeSignals, found, wanted int, err error)
	IsGenerated func(string) bool
	// Now stamps the records; nil means time.Now.
	Now func() time.Time
}

// Measure turns one trajectory into score records: one scope.unmeasurable
// with the reason when a part is missing, otherwise the four numeric scores.
func Measure(ctx context.Context, d Deps, t Trajectory) ([]telemetry.ScoreRecord, error) {
	texts, ok, err := d.PlanTexts(ctx, t)
	if err != nil {
		return nil, err
	}
	if !ok {
		label := labelNoPlan
		if t.PlanPath != "" {
			label = labelUnreadablePlan
		}
		return []telemetry.ScoreRecord{unmeasurable(d, t, label)}, nil
	}
	files, _, ok, err := d.PRFiles(ctx, t.Branch)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []telemetry.ScoreRecord{unmeasurable(d, t, labelNoPR)}, nil
	}
	signals, found, _, err := d.Signals(ctx, t)
	if err != nil {
		return nil, err
	}
	if found == 0 {
		return []telemetry.ScoreRecord{unmeasurable(d, t, labelNoSession)}, nil
	}
	outside := Outside(files, PlanPaths(texts...), Options{IsGenerated: d.IsGenerated})
	handoffs, issues, candidates := sumSignals(signals)
	return []telemetry.ScoreRecord{
		numeric(d, t, "files_outside_plan", len(outside)),
		numeric(d, t, "handoffs", handoffs),
		numeric(d, t, "new_issues", issues),
		numeric(d, t, "ignore_candidates", candidates),
	}, nil
}

// sumSignals totals handoffs and new issues over all sessions; an ignore mark
// counts only in a session that itself has neither.
func sumSignals(signals []reading.ScopeSignals) (handoffs, issues, candidates int) {
	for _, s := range signals {
		handoffs += s.Handoffs
		issues += s.NewIssues
		if s.Handoffs+s.NewIssues == 0 {
			candidates += s.IgnoreMarks
		}
	}
	return handoffs, issues, candidates
}

func record(d Deps, t Trajectory, name, sourceID string) telemetry.ScoreRecord {
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	return telemetry.ScoreRecord{
		Origin:      telemetry.Origin{Source: scoreSource, SourceID: sourceID, RecordedAt: now()},
		Repo:        t.Repo,
		Name:        name,
		SubjectKind: telemetry.SubjectTrajectory,
		SubjectID:   strconv.FormatInt(t.ID, 10),
		Annotator:   telemetry.AnnotatorCode,
	}
}

func sourceID(t Trajectory, name string) string {
	return t.Repo + ":" + strconv.Itoa(t.Issue) + ":" + name
}

func numeric(d Deps, t Trajectory, short string, n int) telemetry.ScoreRecord {
	name := scorePrefix + short
	r := record(d, t, name, sourceID(t, name))
	v := float64(n)
	r.Value = &v
	return r
}

func unmeasurable(d Deps, t Trajectory, label string) telemetry.ScoreRecord {
	r := record(d, t, nameUnmeasurable, sourceID(t, nameUnmeasurable)+":"+label)
	r.Label = label
	return r
}
