package issuecontradictions

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Fingerprint is the hex sha256 over the issues, sorted by number, one line each as
// IssueFingerprint hashes it. The decision issue of this job (a marker of kind Name on line 1)
// is left out: every publish rewrites it. updated_at and comments are not part of it, so a new
// comment alone starts no run.
func Fingerprint(issues []forge.Issue) string {
	var counted []forge.Issue
	for _, is := range issues {
		if !isDecisionIssue(is) {
			counted = append(counted, is)
		}
	}
	slices.SortStableFunc(counted, func(a, b forge.Issue) int { return cmp.Compare(a.Number, b.Number) })
	h := sha256.New()
	for _, is := range counted {
		h.Write([]byte(line(is)))
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// IssueFingerprint is the hex sha256 of the line of one issue:
// number|state|title|sha256(body)|sorted labels|milestone number (0 without a milestone).
func IssueFingerprint(is forge.Issue) string {
	sum := sha256.Sum256([]byte(line(is)))
	return hex.EncodeToString(sum[:])
}

// line is the fingerprint line of is. Title and labels are quoted, so a "|" or "," in them
// cannot make two issues look alike.
func line(is forge.Issue) string {
	body := sha256.Sum256([]byte(is.Body))
	labels := slices.Sorted(slices.Values(is.Labels))
	quoted := make([]string, len(labels))
	for i, l := range labels {
		quoted[i] = strconv.Quote(l)
	}
	milestone := 0
	if is.Milestone != nil {
		milestone = is.Milestone.Number
	}
	return strings.Join([]string{
		strconv.Itoa(is.Number), is.State, strconv.Quote(is.Title), hex.EncodeToString(body[:]),
		strings.Join(quoted, ","), strconv.Itoa(milestone),
	}, "|")
}

// isDecisionIssue reports whether is carries a marker of this job on line 1. It is broader on
// purpose than scheduled.FindDecisionIssue (marker, label and the token's user), which Stage,
// Gate and Finish use to find the issue to update: here anyone's issue with such a marker is left
// out of the fingerprint and refused as a candidate, so a copied marker can neither be reported
// nor start a round.
func isDecisionIssue(is forge.Issue) bool {
	m, ok := scheduled.ParseMarker(is.Body)
	return ok && m.Kind == Name
}
