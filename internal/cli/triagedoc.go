package cli

import (
	"errors"
	"io"
)

// The states of a repo in a triage document.
const (
	triageRepoTriaged = "triaged" // the repo got its summary line
	triageRepoSkipped = "skipped" // a skip line went to errOut
)

// triageDoc is the document `triage --json` writes to stdout.
type triageDoc struct {
	DryRun  bool             `json:"dry_run"`
	Stopped string           `json:"stopped,omitempty"` // why the round stopped: the brake, a held lock, no repo
	Repos   []triageRepoDoc  `json:"repos"`
	Issues  []triageIssueDoc `json:"issues"` // the route lines of a dry run
}

// triageRepoDoc is one repo of a round; the counters are those of its summary line.
type triageRepoDoc struct {
	Repo        string `json:"repo"`             // the slug; "" for a repo that does not load
	Path        string `json:"path"`             // the path in host.toml; "" for an --issue of no repo
	State       string `json:"state"`            // triaged | skipped
	Reason      string `json:"reason,omitempty"` // why it was skipped
	Candidates  int    `json:"candidates"`
	Judgments   int    `json:"judgments"`
	Forwarded   int    `json:"forwarded"`
	Design      int    `json:"design"`
	Other       int    `json:"other"`
	Invalid     int    `json:"invalid"`
	RunningWork int    `json:"running_work"`
	Skipped     int    `json:"skipped"`
	Errors      int    `json:"errors"`
}

// triageIssueDoc is one route line of a dry run: an invariant issue has no route.
type triageIssueDoc struct {
	Repo      string `json:"repo"`
	Issue     int    `json:"issue"`
	Invariant bool   `json:"invariant"`
	Route     string `json:"route"`
}

// newTriageDoc is the document of a round before it runs; no list is nil, so each encodes as [].
func newTriageDoc(dryRun bool) *triageDoc {
	return &triageDoc{DryRun: dryRun, Repos: []triageRepoDoc{}, Issues: []triageIssueDoc{}}
}

// skip adds a repo that was skipped for err.
func (d *triageDoc) skip(slug, path string, err error) {
	d.Repos = append(d.Repos, triageRepoDoc{Repo: slug, Path: path, State: triageRepoSkipped, Reason: oneLine(err)})
}

// triaged adds a repo with the counters of its summary line.
func (d *triageDoc) triaged(slug, path string, n counts) {
	d.Repos = append(d.Repos, triageRepoDoc{Repo: slug, Path: path, State: triageRepoTriaged,
		Candidates: n.candidates, Judgments: n.judgments, Forwarded: n.forwarded, Design: n.design,
		Other: n.other, Invalid: n.invalid, RunningWork: n.work, Skipped: n.skipped, Errors: n.errors})
}

// writeTriageDoc writes doc to out with asJSON, after a round that returned err. A round that
// ran, was skipped or failed on a repo or issue (an *exitError without an error of its own, its
// reasons on errOut) gets its document; a setup error, such as host.toml or the token, none. The
// error of the round wins over that of the write.
func writeTriageDoc(out io.Writer, asJSON bool, doc *triageDoc, err error) error {
	var ee *exitError
	if !asJSON || (err != nil && (!errors.As(err, &ee) || ee.err != nil)) {
		return err
	}
	werr := writeJSON(out, doc)
	if err == nil && werr != nil {
		// exit 1 means "skipped" for triage; a failed write must not look like that
		return &exitError{code: 2, err: werr}
	}
	return err
}
