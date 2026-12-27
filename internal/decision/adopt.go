package decision

// AdoptCeiling is the number of agent adopt decisions allowed in one round.
const AdoptCeiling = 3

// AdoptKinds are the scheduled jobs that have a candidate form, sorted. The list lives here so
// settings validation needs no import of scheduled.
func AdoptKinds() []string { return []string{"architecture-scan", "reflect"} }

// AdoptCeilingReached reports whether the agent has adopted AdoptCeiling candidates in round.
// rows are the decoded runs.decision records of one decision issue; decision reads no database.
func AdoptCeilingReached(rows []Decision, round string) bool {
	n := 0
	for _, d := range rows {
		if d.Point == PointAdopt && d.Answer == AnswerAdopt && d.Decider == KindAgent && d.Round == round {
			n++
		}
	}
	return n >= AdoptCeiling
}
