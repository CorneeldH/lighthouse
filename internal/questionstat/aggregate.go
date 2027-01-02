package questionstat

import (
	"context"
	"strings"
)

// Outcome is what the human answer is, against the recommendation of one sub-question.
type Outcome string

const (
	OutcomeRecommended      Outcome = "recommended"
	OutcomeOtherOption      Outcome = "other_option"
	OutcomeOwnText          Outcome = "own_text"
	OutcomeNoRecommendation Outcome = "no_recommendation"
	OutcomeNoAnswer         Outcome = "no_answer"
	// OutcomeAgentAnswer: the answer comes recognisably from an agent; it is no choice of a human
	// and counts in no total.
	OutcomeAgentAnswer Outcome = "agent_answer"
)

// Outcomes lists every Outcome in a fixed order, for rendering.
var Outcomes = []Outcome{OutcomeRecommended, OutcomeOtherOption, OutcomeOwnText, OutcomeNoRecommendation, OutcomeNoAnswer, OutcomeAgentAnswer}

// Verdict says whether the data support a decision right by default for a kind.
type Verdict string

const (
	VerdictSupported    Verdict = "supported"
	VerdictNotSupported Verdict = "not_supported"
	VerdictTooFewData   Verdict = "too_few_data"
)

const (
	// minSubQuestions is the least number of sub-questions with a recommendation and an answer.
	minSubQuestions = 20
	// thresholdPercent is the share of those that must agree with the recommendation.
	thresholdPercent = 90
)

// KindReport holds the counts of one kind: no question or option text.
type KindReport struct {
	Counts map[Outcome]int
	// Agreed is recommended plus the own_text answers a sample verdict reads as agreeing.
	Agreed int
	// Verdict is empty for KindUnknown.
	Verdict Verdict
}

// Total is the number of sub-questions with a recommendation and an answer: the denominator.
func (k KindReport) Total() int {
	return k.Counts[OutcomeRecommended] + k.Counts[OutcomeOtherOption] + k.Counts[OutcomeOwnText]
}

// OwnTextRow refers to one own_text answer by its row number (1-based, in input order) and its
// Item.ID, so a report can point at it without the text.
type OwnTextRow struct {
	Row  int
	ID   string
	Kind Kind
	// Sampled is true when the sample file holds a verdict for ID; Agree is that verdict.
	Sampled bool
	Agree   bool
}

// Report is the result of Aggregate. Kinds holds an entry for every Kind, KindUnknown included.
type Report struct {
	Kinds   map[Kind]KindReport
	OwnText []OwnTextRow
}

// Aggregate classifies every item with c and counts the Outcomes per kind. A classifier error or
// a value that is no kind puts the item under KindUnknown. sample maps Item.ID to the human
// verdict on an own_text answer (true: agrees with the recommendation).
func Aggregate(items []Item, c Classifier, sample map[string]bool) Report {
	r := Report{Kinds: map[Kind]KindReport{}}
	for _, k := range []Kind{KindTechnical, KindInteraction, KindModel, KindUnknown} {
		r.Kinds[k] = KindReport{Counts: map[Outcome]int{}}
	}
	for _, it := range items {
		kind := classifyKind(c, it)
		out := outcomeOf(it)
		kr := r.Kinds[kind]
		kr.Counts[out]++
		switch out {
		case OutcomeRecommended:
			kr.Agreed++
		case OutcomeOwnText:
			agree, sampled := sample[it.ID]
			r.OwnText = append(r.OwnText, OwnTextRow{Row: len(r.OwnText) + 1, ID: it.ID, Kind: kind, Sampled: sampled, Agree: agree})
			if agree {
				kr.Agreed++
			}
		}
		r.Kinds[kind] = kr
	}
	for _, k := range []Kind{KindTechnical, KindInteraction, KindModel} {
		kr := r.Kinds[k]
		kr.Verdict = verdictOf(kr)
		r.Kinds[k] = kr
	}
	return r
}

func classifyKind(c Classifier, it Item) Kind {
	if c == nil {
		return knownKind(it.Kind)
	}
	k, err := c.Classify(context.Background(), it)
	if err != nil {
		return KindUnknown
	}
	return knownKind(k)
}

func knownKind(k Kind) Kind {
	switch k {
	case KindTechnical, KindInteraction, KindModel:
		return k
	}
	return KindUnknown
}

func outcomeOf(it Item) Outcome {
	if it.ByAgent {
		return OutcomeAgentAnswer
	}
	if len(it.Recommended) == 0 {
		return OutcomeNoRecommendation
	}
	if it.Answer == nil {
		return OutcomeNoAnswer
	}
	if sameText(*it.Answer, it.Recommended[0]) {
		return OutcomeRecommended
	}
	for _, o := range it.Options {
		if sameText(*it.Answer, o) {
			return OutcomeOtherOption
		}
	}
	return OutcomeOwnText
}

func sameText(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

// verdictOf compares in integers: the exact 90% boundary is supported.
func verdictOf(k KindReport) Verdict {
	total := k.Total()
	switch {
	case total < minSubQuestions:
		return VerdictTooFewData
	case k.Agreed*100 >= thresholdPercent*total:
		return VerdictSupported
	}
	return VerdictNotSupported
}
