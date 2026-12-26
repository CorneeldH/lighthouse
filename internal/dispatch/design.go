package dispatch

// DesignInput is what the judge of the design point reads about one issue.
type DesignInput struct {
	Repo      string
	Issue     int
	Title     string
	Body      string   // the issue body, verbatim; the judge treats it as data
	Questions []string // the judgment questions of triage gate 4c; empty in the tick
}

// DesignVerdict is the judge's verdict on one issue.
type DesignVerdict struct {
	Answer string // decision.AnswerHeadless or AnswerHuman
	Reason string
}
