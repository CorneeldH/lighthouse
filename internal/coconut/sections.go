package coconut

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/prbody"
)

// SampleMax is the most PRs one section sample holds.
const SampleMax = 5

// SectionKind names a required PR section a sample judges.
type SectionKind string

// The sections of a PR that a sample reads.
const (
	KindEvidence SectionKind = "evidence"
	KindNoIssue  SectionKind = "no-issue"
	KindFragment SectionKind = "changelog-fragment"
)

// ExtractSection is the text of one section of a PR: the Evidence table, the reason after
// `No issue:`, or the changelog fragments the PR added (read outside, passed as fragments).
// ok is false when the PR has no such section.
func ExtractSection(kind SectionKind, body string, fragments []string) (text string, ok bool) {
	switch kind {
	case KindEvidence:
		return prbody.EvidenceTable(body)
	case KindNoIssue:
		return prbody.NoIssueReason(body)
	case KindFragment:
		if len(fragments) == 0 {
			return "", false
		}
		return strings.Join(fragments, "\n\n"), true
	}
	return "", false
}

// PickSample is at most max of prs: newest merge first, evenly spaced over that order, without
// randomness. Fewer than max PRs are all returned.
func PickSample(prs []forge.PRSummary, max int) []forge.PRSummary {
	if max <= 0 || len(prs) == 0 {
		return nil
	}
	sorted := slices.Clone(prs)
	slices.SortFunc(sorted, func(a, b forge.PRSummary) int {
		return cmp.Or(b.MergedAt.Compare(a.MergedAt), cmp.Compare(b.Number, a.Number))
	})
	if len(sorted) <= max {
		return sorted
	}
	out := make([]forge.PRSummary, 0, max)
	for i := range max {
		out = append(out, sorted[i*len(sorted)/max])
	}
	return out
}

// SampleSection filters prs to those that have the section of kind in their body, then picks
// the sample: the order that keeps a rare section from being sampled away. Not for fragments:
// see WithFragments.
func SampleSection(kind SectionKind, prs []forge.PRSummary, max int) []forge.PRSummary {
	var eligible []forge.PRSummary
	for _, pr := range prs {
		if _, ok := ExtractSection(kind, pr.Body, nil); ok {
			eligible = append(eligible, pr)
		}
	}
	return PickSample(eligible, max)
}

// WithFragments walks prs newest merge first and reads the added fragments of each through read,
// until max PRs that added at least one are found; later PRs are not read, so a period of many
// PRs costs about max reads, not one per PR. A PR whose fragments cannot be read is skipped and
// counted in skipped, never treated as one without a fragment; the caller reports "N skipped".
func WithFragments(ctx context.Context, prs []forge.PRSummary, max int, read func(ctx context.Context, pr int) ([]string, error)) (eligible []forge.PRSummary, fragments map[int][]string, skipped int) {
	fragments = map[int][]string{}
	for _, pr := range PickSample(prs, len(prs)) { // the whole set in sample order: newest first
		if len(eligible) >= max {
			break
		}
		frs, err := read(ctx, pr.Number)
		if err != nil {
			skipped++
			continue
		}
		if len(frs) == 0 {
			continue
		}
		fragments[pr.Number] = frs
		eligible = append(eligible, pr)
	}
	return eligible, fragments, skipped
}

// fragmentPrefix is where changelog fragments live.
const fragmentPrefix = "changelog.d/"

// prFile is one file of the files list of a pull request, in GitHub's REST shape.
type prFile struct {
	Filename string `json:"filename"`
	Status   string `json:"status"`
	Patch    string `json:"patch"`
}

// ChangelogFragments is the content of the `changelog.d/*` files pull request pr added, read
// from the patch of the PR-files endpoint (an added file is all `+` lines). An unreadable list,
// or an added fragment without a patch, is an error: the caller skips the PR and counts it, it
// is never "no fragment". Only GitHub is supported; another forge gives an error.
func ChangelogFragments(ctx context.Context, f forge.Forge, pr int) ([]string, error) {
	if f.Kind() != "github" {
		return nil, fmt.Errorf("changelog fragments of #%d on %s: %w", pr, f.Kind(), forge.ErrReportUnsupported)
	}
	raw, err := f.API(ctx, forge.APIRequest{
		Method: http.MethodGet,
		Path:   fmt.Sprintf("repos/{owner}/{repo}/pulls/%d/files", pr),
		Fields: []forge.APIField{{Name: "per_page", Value: "100"}},
	})
	if err != nil {
		return nil, fmt.Errorf("changelog fragments of #%d: %w", pr, err)
	}
	var files []prFile
	if err := json.Unmarshal(raw, &files); err != nil {
		return nil, fmt.Errorf("changelog fragments of #%d: %w", pr, err)
	}
	var out []string
	for _, file := range files {
		if file.Status != "added" || !strings.HasPrefix(file.Filename, fragmentPrefix) {
			continue
		}
		if file.Patch == "" {
			return nil, fmt.Errorf("changelog fragments of #%d: %s: no patch to read", pr, file.Filename)
		}
		out = append(out, addedLines(file.Patch))
	}
	return out, nil
}

// addedLines is the text of a patch of a new file: its `+` lines without the marker.
func addedLines(patch string) string {
	var lines []string
	for _, l := range strings.Split(patch, "\n") {
		if strings.HasPrefix(l, "+") {
			lines = append(lines, l[1:])
		}
	}
	return strings.Join(lines, "\n")
}
