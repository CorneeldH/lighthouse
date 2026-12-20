package report

import "time"

// Doc is the language-neutral, machine-readable form of a Report: the same sections the
// markdown render shows, read from the same Report. Empty lists are empty, never nil.
type Doc struct {
	Kind      Kind         `json:"kind"`
	Label     string       `json:"label"`
	Repo      string       `json:"repo"`
	Since     time.Time    `json:"since"`
	Until     time.Time    `json:"until"`
	At        time.Time    `json:"at"`
	Merged    []MergedDoc  `json:"merged"`
	Closed    []ClosedDoc  `json:"closed"`
	OpenPRs   []OpenPRDoc  `json:"open_prs"`
	Roadmap   []RoadmapDoc `json:"roadmap"`
	Scheduled ScheduledDoc `json:"scheduled"`
}

// MergedDoc is one merged pull request.
type MergedDoc struct {
	Number   int       `json:"number"`
	Title    string    `json:"title"`
	URL      string    `json:"url"`
	MergedAt time.Time `json:"merged_at"`
}

// ClosedDoc is one issue closed in the period.
type ClosedDoc struct {
	Number   int       `json:"number"`
	Title    string    `json:"title"`
	URL      string    `json:"url"`
	ClosedAt time.Time `json:"closed_at"`
}

// OpenPRDoc is one open pull request with its Status.
type OpenPRDoc struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Status Status `json:"status"`
}

// IssueDoc is one issue of a roadmap group.
type IssueDoc struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
}

// MilestoneDoc names the milestone of a roadmap group.
type MilestoneDoc struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
}

// RoadmapDoc is the issues that got one milestone in the period.
type RoadmapDoc struct {
	Milestone MilestoneDoc `json:"milestone"`
	Issues    []IssueDoc   `json:"issues"`
}

// ScheduledDoc is the failed scheduled runs; Note is "" or why the database was not read.
type ScheduledDoc struct {
	Failures []ScheduledFailureDoc `json:"failures"`
	Note     string                `json:"note"`
}

// ScheduledFailureDoc is one failed scheduled run.
type ScheduledFailureDoc struct {
	Schedule string `json:"schedule"`
	Slot     string `json:"slot"`
	Reason   string `json:"reason"`
	EndedAt  string `json:"ended_at"`
}

// Doc returns the machine-readable form of r.
func (r Report) Doc() Doc {
	d := Doc{
		Kind: r.Period.Kind, Label: r.Period.Label, Repo: r.Repo,
		Since: r.Period.Since, Until: r.Period.Until, At: r.At,
		Merged:    make([]MergedDoc, 0, len(r.Merged)),
		Closed:    make([]ClosedDoc, 0, len(r.Closed)),
		OpenPRs:   make([]OpenPRDoc, 0, len(r.OpenPRs)),
		Roadmap:   make([]RoadmapDoc, 0, len(r.Roadmap)),
		Scheduled: ScheduledDoc{Failures: make([]ScheduledFailureDoc, 0, len(r.Scheduled.Failures)), Note: r.Scheduled.Note},
	}
	for _, p := range r.Merged {
		d.Merged = append(d.Merged, MergedDoc{Number: p.Number, Title: p.Title, URL: p.URL, MergedAt: p.MergedAt})
	}
	for _, i := range r.Closed {
		d.Closed = append(d.Closed, ClosedDoc{Number: i.Number, Title: i.Title, URL: i.URL, ClosedAt: i.ClosedAt})
	}
	for _, p := range r.OpenPRs {
		d.OpenPRs = append(d.OpenPRs, OpenPRDoc{Number: p.Number, Title: p.Title, URL: p.URL, Status: PRStatus(p)})
	}
	for _, g := range r.Roadmap {
		rd := RoadmapDoc{Milestone: MilestoneDoc{Number: g.Milestone.Number, Title: g.Milestone.Title, URL: g.Milestone.URL}, Issues: make([]IssueDoc, 0, len(g.Issues))}
		for _, i := range g.Issues {
			rd.Issues = append(rd.Issues, IssueDoc{Number: i.Number, Title: i.Title, URL: i.URL})
		}
		d.Roadmap = append(d.Roadmap, rd)
	}
	for _, f := range r.Scheduled.Failures {
		d.Scheduled.Failures = append(d.Scheduled.Failures, ScheduledFailureDoc(f))
	}
	return d
}
