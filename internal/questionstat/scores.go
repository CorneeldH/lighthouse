package questionstat

// This file holds the question scores (#877): question.recommendation (what the agent
// recommended) and question.answer (what the human chose) of one answered sub-question. The
// dispatcher writes them when it resumes on an answer, `questions measure --write-scores` for the
// history; both build them here, so one sub-question is never scored twice.

import (
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// ScoreSource is the source of every question score; with ScoreSourceID it is the unique key.
const ScoreSource = "lighthouse"

// The names of the two question scores.
const (
	ScoreRecommendation = "question.recommendation"
	ScoreAnswer         = "question.answer"
)

const (
	// maxOptionLetters is how many options a letter label (a..f) can name.
	maxOptionLetters = 6
	labelOwnText     = "own_text"
	labelNone        = "none"
)

// ItemScore is the labels of one answered sub-question: Recommendation the letter of the
// recommended option or none, Answer the letter chosen or own_text.
type ItemScore struct {
	ItemID         string `json:"item_id"`
	Recommendation string `json:"recommendation"`
	Answer         string `json:"answer"`
}

// optionLetter is the letter a..f of text among options, "" when it is none of them.
func optionLetter(options []string, text string) string {
	for i, o := range options {
		if i < maxOptionLetters && strings.EqualFold(strings.TrimSpace(o), strings.TrimSpace(text)) {
			return string(rune('a' + i))
		}
	}
	return ""
}

// ScoreOf is the labels of it, false for an item without an answer, or whose recommendation is
// no option a..f.
func ScoreOf(it Item) (ItemScore, bool) {
	if it.Answer == nil {
		return ItemScore{}, false
	}
	rec := labelNone
	if len(it.Recommended) > 0 {
		if rec = optionLetter(it.Options, it.Recommended[0]); rec == "" {
			return ItemScore{}, false
		}
	}
	ans := optionLetter(it.Options, *it.Answer)
	if ans == "" {
		ans = labelOwnText
	}
	return ItemScore{ItemID: it.ID, Recommendation: rec, Answer: ans}, true
}

// Records is the two score records of s in repo, dimension kind, recorded at now.
func (s ItemScore) Records(repo string, kind Kind, now time.Time) []telemetry.ScoreRecord {
	mk := func(name, label string, a telemetry.AnnotatorKind) telemetry.ScoreRecord {
		return telemetry.ScoreRecord{
			Origin: telemetry.Origin{Source: ScoreSource, SourceID: ScoreSourceID(repo, s.ItemID, name), RecordedAt: now},
			Repo:   repo, Name: name, Dimension: string(kind), Label: label,
			SubjectKind: telemetry.SubjectQuestion, SubjectID: s.ItemID, Annotator: a,
		}
	}
	return []telemetry.ScoreRecord{
		mk(ScoreRecommendation, s.Recommendation, telemetry.AnnotatorAgent),
		mk(ScoreAnswer, s.Answer, telemetry.AnnotatorHuman),
	}
}

// HeaderKind is the kind the header field kind of a Question names; "" when it is absent, mixed
// (a header cannot tell the kind of each sub-question) or no kind.
func HeaderKind(v string) Kind {
	switch k := Kind(v); k {
	case KindTechnical, KindInteraction, KindModel:
		return k
	}
	return ""
}

// AnsweredScores is the kind of the Question in body (comment commentID) and the labels of each
// sub-question answer names; none when body is no Question or its header names no single kind.
func AnsweredScores(commentID int64, body, answer string) (Kind, []ItemScore) {
	fields, ok := protocol.ParseQuestion(body)
	kind := HeaderKind(fields.Kind)
	if !ok || kind == "" {
		return "", nil
	}
	if protocol.IsAgentComment(answer) {
		return "", nil // the score question.answer is the human's choice
	}
	var out []ItemScore
	for _, it := range answeredItems(commentID, fields.Questions, answer) {
		if s, ok := ScoreOf(it); ok {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return "", nil
	}
	return kind, out
}
