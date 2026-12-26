package decision

// ResumeCeiling is the number of agent resume decisions per issue allowed without a human
// answer or a merge in between.
const ResumeCeiling = 2

// Event is one row of the decision history of an issue. Decision is the runs.decision JSON;
// Human marks a row that is a human answer, Merge a row of a merge.
type Event struct {
	Decision string
	Human    bool
	Merge    bool
}

// ResumesSinceReset counts the agent resume decisions since the last human or merge event.
// Events run from old to new. Other points never count and never reset the count.
func ResumesSinceReset(events []Event) int {
	n := 0
	for _, e := range events {
		if e.Human || e.Merge {
			n = 0
			continue
		}
		d, ok := ParseRecord(e.Decision)
		if ok && d.Point == PointResume && d.Answer == AnswerResume && d.Decider == KindAgent {
			n++
		}
	}
	return n
}

// ResumeCeilingReached reports whether the ceiling of resume decisions is reached.
func ResumeCeilingReached(events []Event) bool {
	return ResumesSinceReset(events) >= ResumeCeiling
}
