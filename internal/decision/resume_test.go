package decision

import "testing"

func rec(point, answer string, decider DeciderKind) Event {
	return Event{Decision: Decision{Point: point, Answer: answer, Decider: decider}.JSON()}
}

func agentResume() Event { return rec(PointResume, AnswerResume, KindAgent) }

func TestResumeCeiling(t *testing.T) {
	human := Event{Human: true}
	merge := Event{Merge: true}
	tests := []struct {
		name    string
		events  []Event
		count   int
		reached bool
	}{
		{"empty", nil, 0, false},
		{"one", []Event{agentResume()}, 1, false},
		{"two", []Event{agentResume(), agentResume()}, 2, true},
		{"human resets", []Event{agentResume(), agentResume(), human, agentResume()}, 1, false},
		{"merge resets", []Event{agentResume(), agentResume(), merge, agentResume()}, 1, false},
		{"answer human", []Event{rec(PointResume, AnswerHuman, KindAgent), agentResume()}, 1, false},
		{"decider human", []Event{rec(PointResume, AnswerResume, KindHuman), agentResume()}, 1, false},
		{"question loop", []Event{rec(PointQuestion, AnswerRecommended, KindAgent), agentResume(), agentResume()}, 2, true},
		{"question does not reset", []Event{agentResume(), rec(PointQuestion, AnswerRecommended, KindAgent), agentResume()}, 2, true},
		{"malformed", []Event{{Decision: "x"}, agentResume()}, 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ResumesSinceReset(tt.events); got != tt.count {
				t.Errorf("ResumesSinceReset = %d, want %d", got, tt.count)
			}
			if got := ResumeCeilingReached(tt.events); got != tt.reached {
				t.Errorf("ResumeCeilingReached = %v, want %v", got, tt.reached)
			}
		})
	}
}
