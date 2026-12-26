package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/questionstat"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const (
	questionScoreSource = "questions-measure"
	// maxOptionLetters is how many options a letter label (a..f) can name.
	maxOptionLetters = 6
	labelOwnText     = "own_text"
)

// optionLetter is the letter a..f of text among options, "" when it is none of them.
func optionLetter(options []string, text string) string {
	for i, o := range options {
		if i < maxOptionLetters && strings.EqualFold(strings.TrimSpace(o), strings.TrimSpace(text)) {
			return string(rune('a' + i))
		}
	}
	return ""
}

// questionScores are the two scores of one item: what the agent recommended and what the human
// answered. None when the item has no recommendation or no answer, or the recommendation is no
// option a..f.
func questionScores(repo string, kind questionstat.Kind, it questionstat.Item, now time.Time) []telemetry.ScoreRecord {
	if len(it.Recommended) == 0 || it.Answer == nil {
		return nil
	}
	rec := optionLetter(it.Options, it.Recommended[0])
	if rec == "" {
		return nil
	}
	ans := optionLetter(it.Options, *it.Answer)
	if ans == "" {
		ans = labelOwnText
	}
	mk := func(name, label string, a telemetry.AnnotatorKind) telemetry.ScoreRecord {
		return telemetry.ScoreRecord{
			Origin: telemetry.Origin{Source: questionScoreSource, SourceID: repo + ":" + it.ID + ":" + name, RecordedAt: now},
			Repo:   repo, Name: name, Dimension: string(kind), Label: label,
			SubjectKind: telemetry.SubjectQuestion, SubjectID: it.ID, Annotator: a,
		}
	}
	return []telemetry.ScoreRecord{
		mk("question.recommendation", rec, telemetry.AnnotatorAgent),
		mk("question.answer", ans, telemetry.AnnotatorHuman),
	}
}

// writeQuestionScores records the scores of every item with a known kind, recommendation and
// answer. A second run adds no rows: the source_id of a score is repo:id:score. It returns the
// number of scores offered.
func writeQuestionScores(ctx context.Context, open func(context.Context) (*store.Store, error), repo string,
	items []questionstat.Item, kinds map[string]questionstat.Kind, now time.Time) (int, error) {
	if repo == "" {
		return 0, fmt.Errorf("--write-scores needs the repo name of lighthouse.toml")
	}
	var scores []telemetry.ScoreRecord
	for _, it := range items {
		if k := kinds[it.ID]; k != "" && k != questionstat.KindUnknown {
			scores = append(scores, questionScores(repo, k, it, now)...)
		}
	}
	if len(scores) == 0 {
		return 0, nil
	}
	st, err := open(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = st.Close() }()
	if err := telemetry.RecordScores(ctx, st.DB, scores); err != nil {
		return 0, err
	}
	return len(scores), nil
}
