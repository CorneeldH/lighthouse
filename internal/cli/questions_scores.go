package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/CorneeldH/lighthouse/internal/questionstat"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// questionScores are the two scores of one item, written only when it has an answer, as
// questionstat.ScoreOf labels them; the dispatcher writes the same rows on a resume.
func questionScores(repo string, kind questionstat.Kind, it questionstat.Item, now time.Time) []telemetry.ScoreRecord {
	s, ok := questionstat.ScoreOf(it)
	if !ok {
		return nil
	}
	return s.Records(repo, kind, now)
}

// writeQuestionScores records the scores of every controller item (a Question of this repo; a
// transcript item may belong to another repo and is never written) with a known kind and an
// answer. A second run adds no rows: the source_id of a score is repo:id:score, and a row that
// exists is not changed, so a new classification does not change its dimension. It returns the
// number of scores offered.
func writeQuestionScores(ctx context.Context, open func(context.Context) (*store.Store, error), repo string,
	items []questionstat.Item, kinds map[string]questionstat.Kind, now time.Time) (int, error) {
	if repo == "" {
		return 0, fmt.Errorf("--write-scores needs the repo name of lighthouse.toml")
	}
	var scores []telemetry.ScoreRecord
	for _, it := range items {
		if k := kinds[it.ID]; it.Source == questionstat.SourceController && k != "" && k != questionstat.KindUnknown {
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
