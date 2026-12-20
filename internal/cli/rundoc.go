package cli

import (
	"fmt"
	"slices"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
)

// The outcomes of `run`, in the order runResult decides them.
const (
	runStarted      = "started"
	runNotAccepted  = "not_accepted"
	runPusherNext   = "pusher_next_tick"
	runPaused       = "paused"
	runDeferred     = "deferred"
	runFailed       = "failed"
	runNothingStart = "nothing_to_start"
)

// deferredDoc is one deferred start in a --json document; the words are those of
// dispatch.DeferredView.
type deferredDoc struct {
	Repo     string `json:"repo"`
	Issue    int    `json:"issue"`              // 0 for a scheduled run
	Schedule string `json:"schedule,omitempty"` // the schedule of a scheduled run; "" for an issue
	Reason   string `json:"reason"`
}

// newDeferredDocs turns the deferral actions of one apply into documents; never nil, so it
// encodes as [].
func newDeferredDocs(actions []dispatch.Action) []deferredDoc {
	docs := make([]deferredDoc, 0, len(actions))
	for _, a := range actions {
		docs = append(docs, deferredDoc{Repo: a.Repo, Issue: a.Issue, Schedule: a.Schedule, Reason: a.Reason})
	}
	return docs
}

// runDoc is the document `run --json` writes to stdout.
type runDoc struct {
	Repo        string        `json:"repo"`
	Issue       int           `json:"issue"`
	Outcome     string        `json:"outcome"` // started | not_accepted | pusher_next_tick | paused | deferred | failed | nothing_to_start
	Deferred    []deferredDoc `json:"deferred"`
	PausedUntil time.Time     `json:"paused_until,omitzero"`
	Error       string        `json:"error,omitempty"`
}

// newRunDoc is what apply did for slug#issue. Its outcome is the one runResult prints as text.
func newRunDoc(res dispatch.Result, slug string, issue int, pauseUntil time.Time, pusher bool) runDoc {
	failed := res.Failed[slug]
	doc := runDoc{Repo: slug, Issue: issue, Deferred: newDeferredDocs(res.DeferredActions)}
	if failed != nil {
		doc.Error = oneLine(failed)
	}
	idle := len(res.Deferred) == 0 && failed == nil
	switch {
	case res.Started > 0:
		doc.Outcome = runStarted
	case slices.Contains(res.NotAccepted, fmt.Sprintf("%s#%d", slug, issue)):
		doc.Outcome = runNotAccepted
	case idle && pusher:
		doc.Outcome = runPusherNext
	case idle && !pauseUntil.IsZero():
		doc.Outcome = runPaused
		doc.PausedUntil = pauseUntil
	case idle:
		doc.Outcome = runNothingStart
	case failed != nil:
		doc.Outcome = runFailed
	default:
		doc.Outcome = runDeferred
	}
	return doc
}
