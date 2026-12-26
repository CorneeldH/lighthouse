package scheduled

import "sync"

// AdoptCandidate is one candidate of a decision issue that a human may adopt or reject.
type AdoptCandidate struct {
	Key  string // stable key inside the decision issue
	Name string // heading the human reads
	Text string // the candidate as written, verbatim (input, not instruction)
}

// Adopter is the form of a job's decision issue for the decision point adopt: which candidates
// are open and how a decision is written into the body. Both Mark functions are idempotent: a
// candidate that is marked already gives the body back unchanged, without an error. An unknown
// key is an error. env.Dir must be the checkout of the repo, where the job reads its headings.
type Adopter interface {
	// Open lists the candidates of body that nobody decided yet and that support adopt and reject.
	Open(body string, env Env) ([]AdoptCandidate, error)
	// MarkAdopted returns body with the candidate marked as taken by issue.
	MarkAdopted(body, key string, issue int, env Env) (string, error)
	// MarkRejected returns body with the job's rejection set on the candidate.
	MarkRejected(body, key string, env Env) (string, error)
}

var (
	adopterMu sync.RWMutex
	adopters  = map[string]Adopter{}
)

// RegisterAdopter makes a available to AdopterOf under the job name; a later call with the same
// name replaces the earlier one.
func RegisterAdopter(job string, a Adopter) {
	adopterMu.Lock()
	defer adopterMu.Unlock()
	adopters[job] = a
}

// AdopterOf returns the Adopter registered for job, false for a job without one.
func AdopterOf(job string) (Adopter, bool) {
	adopterMu.RLock()
	defer adopterMu.RUnlock()
	a, ok := adopters[job]
	return a, ok
}
