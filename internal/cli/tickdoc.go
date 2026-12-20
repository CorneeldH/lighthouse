package cli

import (
	"io"
	"maps"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// The states of a repo in a tick document.
const (
	tickRepoGathered = "gathered" // the full gather ran
	tickRepoChecked  = "checked"  // the precheck passed; the repo was not due
	tickRepoSkipped  = "skipped"  // a skip line went to errOut
)

// tickDoc is the document `tick --json` writes to stdout.
type tickDoc struct {
	Busy        bool          `json:"busy"` // tick.lock was held; nothing else is set
	Repos       []tickRepoDoc `json:"repos"`
	Started     int           `json:"started"`
	NotAccepted []string      `json:"not_accepted"` // "<repo>#<n>"
	Deferred    []deferredDoc `json:"deferred"`
	Failed      []failedDoc   `json:"failed"` // apply errors only; plan, fault and save failures that also exit 1 are not listed
}

// tickRepoDoc is one repo of host.toml in a tick document.
type tickRepoDoc struct {
	Repo   string `json:"repo"`             // the slug; "" for a repo that does not load
	Path   string `json:"path"`             // the path in host.toml
	State  string `json:"state"`            // gathered | checked | skipped
	Reason string `json:"reason,omitempty"` // why it was skipped
}

// failedDoc is one repo with a failed action in a tick document.
type failedDoc struct {
	Repo  string `json:"repo"`
	Error string `json:"error"`
}

// newTickRepoDoc is the state of the loaded repo l after its gather: skipped on err, otherwise
// gathered or only checked.
func newTickRepoDoc(l repoconfig.Loaded, gathered bool, err error) tickRepoDoc {
	doc := tickRepoDoc{Repo: l.Repo.Slug, Path: l.Path, State: tickRepoChecked}
	switch {
	case err != nil:
		doc.State, doc.Reason = tickRepoSkipped, oneLine(err)
	case gathered:
		doc.State = tickRepoGathered
	}
	return doc
}

// newTickDoc is what the tick did over repos with the result of its apply; no list is nil, so
// each encodes as [].
func newTickDoc(repos []tickRepoDoc, res dispatch.Result) tickDoc {
	doc := tickDoc{
		Repos:       append([]tickRepoDoc{}, repos...),
		Started:     res.Started,
		NotAccepted: append([]string{}, res.NotAccepted...),
		Deferred:    newDeferredDocs(res.DeferredActions),
		Failed:      []failedDoc{},
	}
	for _, slug := range slices.Sorted(maps.Keys(res.Failed)) {
		if err := res.Failed[slug]; err != nil {
			doc.Failed = append(doc.Failed, failedDoc{Repo: slug, Error: oneLine(err)})
		}
	}
	return doc
}

// writeTickDoc writes doc to out with asJSON; without it, nothing.
func writeTickDoc(out io.Writer, asJSON bool, doc tickDoc) error {
	if !asJSON {
		return nil
	}
	return writeJSON(out, doc)
}
