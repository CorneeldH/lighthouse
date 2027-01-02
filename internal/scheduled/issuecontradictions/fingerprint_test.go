package issuecontradictions

import (
	"slices"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// corpus is a small set of open issues, fresh on every call.
func corpus() []forge.Issue {
	return []forge.Issue{
		{Number: 3, State: "open", Title: "drie", Body: "body drie", Labels: []string{"b", "a"},
			Milestone: &forge.Milestone{Number: 2, Title: "M2"}, UpdatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Comments: 1},
		{Number: 1, State: "open", Title: "een", Body: "body een", Labels: []string{"x"}},
	}
}

// decisionIssue is an open decision issue of this job: its marker names kind Name.
func decisionIssue(body string) forge.Issue {
	m := scheduled.Marker{Kind: Name, Version: 1, Run: "r", First: "2026-12-01", Scans: 1, Fingerprint: "old"}
	return forge.Issue{Number: 9, State: "open", Title: Name, Body: m.String() + "\n\n\n" + body, Labels: []string{"needs_decision"}}
}

// Classification: behaviour. Fails if Fingerprint hashes updated_at or the comment count (every
// comment would make a new run), or leaves out any of number, state, title, body, labels or
// milestone (a real change would be skipped), or depends on the order of issues or labels.
func TestFingerprint(t *testing.T) {
	base := Fingerprint(corpus())
	if len(base) != 64 {
		t.Fatalf("Fingerprint = %q, want 64 hex characters", base)
	}
	same := map[string]func([]forge.Issue) []forge.Issue{
		"updated_at": func(is []forge.Issue) []forge.Issue { is[0].UpdatedAt = time.Now(); return is },
		"comment":    func(is []forge.Issue) []forge.Issue { is[0].Comments = 7; return is },
		"issue order": func(is []forge.Issue) []forge.Issue {
			slices.Reverse(is)
			return is
		},
		"label order": func(is []forge.Issue) []forge.Issue { is[0].Labels = []string{"a", "b"}; return is },
		"decision issue": func(is []forge.Issue) []forge.Issue {
			return append(is, decisionIssue("kandidaten"))
		},
	}
	for name, change := range same {
		if got := Fingerprint(change(corpus())); got != base {
			t.Errorf("%s: Fingerprint changed, want the same", name)
		}
	}
	differ := map[string]func([]forge.Issue) []forge.Issue{
		"title":         func(is []forge.Issue) []forge.Issue { is[0].Title = "anders"; return is },
		"body":          func(is []forge.Issue) []forge.Issue { is[0].Body = "anders"; return is },
		"label added":   func(is []forge.Issue) []forge.Issue { is[1].Labels = append(is[1].Labels, "y"); return is },
		"label removed": func(is []forge.Issue) []forge.Issue { is[0].Labels = []string{"a"}; return is },
		"milestone":     func(is []forge.Issue) []forge.Issue { is[0].Milestone = &forge.Milestone{Number: 5}; return is },
		"no milestone":  func(is []forge.Issue) []forge.Issue { is[0].Milestone = nil; return is },
		"state":         func(is []forge.Issue) []forge.Issue { is[1].State = "closed"; return is },
		"number":        func(is []forge.Issue) []forge.Issue { is[1].Number = 2; return is },
		"extra issue": func(is []forge.Issue) []forge.Issue {
			return append(is, forge.Issue{Number: 4, State: "open", Title: "vier"})
		},
		"missing issue": func(is []forge.Issue) []forge.Issue { return is[:1] },
	}
	for name, change := range differ {
		if got := Fingerprint(change(corpus())); got == base {
			t.Errorf("%s: Fingerprint unchanged, want a different one", name)
		}
	}
}

// Classification: behaviour. Fails if the decision issue of the job counts for the fingerprint:
// every publish rewrites its body, so every week would run again.
func TestFingerprintIgnoresDecisionIssueBody(t *testing.T) {
	a := Fingerprint(append(corpus(), decisionIssue("eerste")))
	b := Fingerprint(append(corpus(), decisionIssue("tweede")))
	if a != b {
		t.Error("a change in the body of the decision issue changed the fingerprint")
	}
	other := decisionIssue("x")
	m := scheduled.Marker{Kind: "architecture-scan", Version: 1}
	other.Body = m.String() + "\n"
	if Fingerprint(append(corpus(), other)) == Fingerprint(corpus()) {
		t.Error("the decision issue of another job was left out; only this job's own counts as excluded")
	}
}

// Classification: behaviour. Fails if IssueFingerprint ignores a field the corpus fingerprint
// covers, or hashes updated_at or comments.
func TestIssueFingerprint(t *testing.T) {
	is := corpus()[0]
	base := IssueFingerprint(is)
	is.UpdatedAt, is.Comments = time.Now(), 9
	if IssueFingerprint(is) != base {
		t.Error("updated_at or comments changed IssueFingerprint")
	}
	is.Title = "anders"
	if IssueFingerprint(is) == base {
		t.Error("a new title left IssueFingerprint unchanged")
	}
	if IssueFingerprint(corpus()[1]) == base {
		t.Error("two different issues share an IssueFingerprint")
	}
}
