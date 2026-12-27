package decision

import (
	"slices"
	"testing"
)

func adoptRow(answer string, decider DeciderKind, round string) Decision {
	return Decision{Point: PointAdopt, Object: ObjectCandidateOf("reflect", 7, "k"), Answer: answer, Decider: decider, Round: round}
}

// Red when the ceiling counts another answer, decider or round, or the limit changes.
func TestAdoptCeilingReached(t *testing.T) {
	three := []Decision{adoptRow(AnswerAdopt, KindAgent, "R1"), adoptRow(AnswerAdopt, KindAgent, "R1"), adoptRow(AnswerAdopt, KindAgent, "R1")}
	if !AdoptCeilingReached(three, "R1") {
		t.Error("three agent adopts in R1: not reached")
	}
	if AdoptCeilingReached(three, "R2") {
		t.Error("three agent adopts in R1 count for R2")
	}
	two := three[:2]
	for name, extra := range map[string]Decision{
		"reject":        adoptRow(AnswerReject, KindAgent, "R1"),
		"human":         adoptRow(AnswerHuman, KindAgent, "R1"),
		"human decider": adoptRow(AnswerAdopt, KindHuman, "R1"),
	} {
		if AdoptCeilingReached(append(slices.Clone(two), extra), "R1") {
			t.Errorf("%s counts towards the ceiling", name)
		}
	}
	other := Decision{Point: PointResume, Answer: AnswerAdopt, Decider: KindAgent, Round: "R1"}
	if AdoptCeilingReached(append(slices.Clone(two), other), "R1") {
		t.Error("another point counts towards the ceiling")
	}
}

// Red when the set of jobs with a candidate form changes.
func TestAdoptKinds(t *testing.T) {
	if got := AdoptKinds(); !slices.Equal(got, []string{"architecture-scan", "reflect"}) {
		t.Errorf("AdoptKinds() = %v", got)
	}
}
