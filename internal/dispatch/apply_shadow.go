package dispatch

// This file writes the shadow verdict of a human decision (#812): decision.shadow, the advice the
// machine would have given at the point the human decided. The measurement is the only thing it
// does; it never decides and never fails an action.

import (
	"context"
	"strconv"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// shadowScore and shadowSource are the name and source of the score record.
const (
	shadowScore  = "decision.shadow"
	shadowSource = "lighthouse"
)

// shadowOf records the shadow verdict of the human decision d of action a. The subject is the row
// that executes the decision (executing), or, when it opens none (a no), the row that asked it
// (a.AskingRunID). No human decision, or no row to attach to, writes nothing.
func (ap applier) shadowOf(ctx context.Context, a Action, d *decision.Decision, executing int64) {
	if d == nil || d.Decider != decision.KindHuman {
		return
	}
	subject := executing
	if subject == 0 {
		subject = a.AskingRunID
	}
	if subject == 0 {
		return
	}
	ap.recordShadow(ctx, a.Repo, subject, d.Point, d.Advice)
}

// recordShadow writes decision.shadow for a human decision on subject run id, label = advice of
// the asking row; "" advice writes nothing. An error is a log line, never a failure.
func (ap applier) recordShadow(ctx context.Context, repo string, subject int64, point, advice string) {
	if advice == "" {
		return
	}
	id := strconv.FormatInt(subject, 10)
	err := telemetry.RecordScore(ctx, ap.env.DB, telemetry.ScoreRecord{
		Origin: telemetry.Origin{Source: shadowSource, SourceID: repo + ":" + id + ":" + shadowScore + ":" + point, RecordedAt: ap.env.Now()},
		Repo:   repo, Name: shadowScore, Dimension: point, Label: advice,
		SubjectKind: telemetry.SubjectRun, SubjectID: id, Annotator: telemetry.AnnotatorAgent,
	})
	if err != nil {
		ap.logf("%s: run %d: %s not recorded: %s", repo, subject, shadowScore, logLine(err.Error()))
	}
}
