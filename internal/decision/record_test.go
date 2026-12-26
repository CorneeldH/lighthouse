package decision

import "testing"

// Red when JSON or ParseRecord drops a field (Request included) or accepts empty text.
func TestRecordRoundTrip(t *testing.T) {
	d := Decision{
		Point: PointWorkflowMerge, Object: ObjectPR(57, "abc"), Answer: AnswerYes, Decider: KindHuman,
		By: "someone", Request: "https://example.test/c/1", Advice: AnswerNo, Session: "s1", Round: "R1",
	}
	got, ok := ParseRecord(d.JSON())
	if !ok || got != d {
		t.Errorf("ParseRecord = %+v, %v; want %+v", got, ok, d)
	}
	for _, bad := range []string{"", "not json", "{}"} {
		if _, ok := ParseRecord(bad); ok {
			t.Errorf("ParseRecord(%q) ok", bad)
		}
	}
}

// Red when a record without "round" stops parsing to an empty Round.
func TestParseRecordWithoutRound(t *testing.T) {
	got, ok := ParseRecord(`{"point":"adopt","object":"o","answer":"adopt","decider":"agent"}`)
	want := Decision{Point: PointAdopt, Object: "o", Answer: AnswerAdopt, Decider: KindAgent}
	if !ok || got != want {
		t.Errorf("ParseRecord = %+v, %v; want %+v", got, ok, want)
	}
}
