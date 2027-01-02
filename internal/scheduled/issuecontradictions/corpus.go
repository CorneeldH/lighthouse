package issuecontradictions

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/contradiction"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// The corpus is input for the agent and never authority: the agent can edit it, so nothing
// after the session reads it. Check and Finish read the forge again, cut the same way.

const (
	// corpusPath is where Stage writes the open issues for the agent.
	corpusPath = ".lighthouse/run/issue-contradictions-corpus.json"
	// resultPath is the one file the agent writes.
	resultPath = "issue-contradictions-result.json"
	stagingDir = ".lighthouse/run"
	// maxIssueBody is the cut, in characters, of the body of every issue.
	maxIssueBody = 2000
	// maxComments is how many comments of an issue the corpus keeps, the last ones.
	maxComments = 3
	// maxCommentBody is the cut, in characters, of every comment.
	maxCommentBody = 1000
	// maxCorpus is the limit of the whole corpus in bytes.
	maxCorpus = 400000
)

// corpusIssue is one open issue as the agent reads it.
type corpusIssue struct {
	Number    int      `json:"number"`
	Title     string   `json:"title"`
	Labels    []string `json:"labels"`
	Milestone string   `json:"milestone,omitempty"`
	Body      string   `json:"body"`
	// Comments are the last maxComments comments, oldest first.
	Comments []string `json:"comments"`
}

// corpusDoc is what the headless skill reads instead of the forge.
type corpusDoc struct {
	// Excluded are the rule keys of the fixed rules (package contradiction): the agent reports
	// none of them. It is the first field, so it is on top of the file.
	Excluded []string `json:"excluded_rules"`
	// Truncated is "afgekapt: N issues" when the last N issues did not fit, else empty.
	Truncated string        `json:"truncated,omitempty"`
	Issues    []corpusIssue `json:"issues"`
}

// cut keeps the first n characters of s; a cut text ends in an ellipsis within those n.
func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	if n <= 0 {
		return ""
	}
	return string([]rune(s)[:n-1]) + "…"
}

// corpusIssueOf reads the comments of is and cuts it as the corpus shows it. Check reads an
// issue again through it, so a quote is held against the same text the agent saw.
func corpusIssueOf(ctx context.Context, f forge.Forge, is forge.Issue) (corpusIssue, error) {
	ci := corpusIssue{Number: is.Number, Title: is.Title, Labels: append([]string{}, is.Labels...),
		Body: cut(is.Body, maxIssueBody), Comments: []string{}}
	if is.Milestone != nil {
		ci.Milestone = is.Milestone.Title
	}
	// The count of the list saves a call per issue without comments.
	if is.Comments == 0 {
		return ci, nil
	}
	cs, err := f.Comments(ctx, is.Number)
	if err != nil {
		return ci, fmt.Errorf("comments of #%d: %w", is.Number, err)
	}
	for _, c := range cs[max(0, len(cs)-maxComments):] {
		ci.Comments = append(ci.Comments, cut(c.Body, maxCommentBody))
	}
	return ci, nil
}

// truncatedLine is the line of the corpus that says n issues did not fit.
func truncatedLine(n int) string { return "afgekapt: " + strconv.Itoa(n) + " issues" } // lighthouse: allow-language

func render(c corpusDoc) ([]byte, error) {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// buildCorpus reads the open issues of f, lowest number first, without the decision issues of
// this job (label l.NeedsSession), into the corpus of at most maxCorpus bytes: the last issues
// drop first, and the corpus then says how many. issues are the forge issues the corpus holds.
func buildCorpus(ctx context.Context, f forge.Forge, l repoconfig.Labels) ([]byte, map[int]forge.Issue, error) {
	if f == nil {
		return nil, nil, fmt.Errorf("%s: the repo has no forge", Name)
	}
	decisions, err := scheduled.FindDecisionIssue(ctx, f, Name, l.NeedsSession, "open")
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", Name, err)
	}
	listed, err := f.ListIssues(ctx, forge.IssueFilter{State: "open"})
	if err != nil {
		return nil, nil, fmt.Errorf("%s: list open issues: %w", Name, err)
	}
	var open []forge.Issue
	for _, is := range listed {
		if is.State == "open" && !slices.ContainsFunc(decisions, func(d forge.Issue) bool { return d.Number == is.Number }) {
			open = append(open, is)
		}
	}
	slices.SortStableFunc(open, func(a, b forge.Issue) int { return cmp.Compare(a.Number, b.Number) })
	return fill(ctx, f, open)
}

// fill adds the issues of open to the corpus while they fit, then renders it.
func fill(ctx context.Context, f forge.Forge, open []forge.Issue) ([]byte, map[int]forge.Issue, error) {
	c := corpusDoc{Excluded: contradiction.RuleKeys(), Issues: []corpusIssue{}}
	items, err := fitting(ctx, f, open, c)
	if err != nil {
		return nil, nil, err
	}
	c.Issues = items
	return shrink(c, open)
}

// fitting are the corpus issues of open, in order, that fit under maxCorpus by estimate: the
// header measured with the longest truncated line, each issue as it is indented in the
// document. The comments of an issue that does not fit are never read.
func fitting(ctx context.Context, f forge.Forge, open []forge.Issue, c corpusDoc) ([]corpusIssue, error) {
	c.Truncated = truncatedLine(len(open))
	head, err := render(c)
	if err != nil {
		return nil, err
	}
	size := len(head)
	items := []corpusIssue{}
	for _, is := range open {
		ci, err := corpusIssueOf(ctx, f, is)
		if err != nil {
			return nil, err
		}
		b, err := json.MarshalIndent(ci, "    ", "  ")
		if err != nil {
			return nil, err
		}
		// ",\n    " before every item.
		if size += len(b) + 6; size > maxCorpus {
			break
		}
		items = append(items, ci)
	}
	return items, nil
}

// shrink renders c, dropping its last issues until the whole fits maxCorpus, should the
// estimate of fitting be short; issues are the forge issues of open that stay.
func shrink(c corpusDoc, open []forge.Issue) ([]byte, map[int]forge.Issue, error) {
	for {
		c.Truncated = ""
		if dropped := len(open) - len(c.Issues); dropped > 0 {
			c.Truncated = truncatedLine(dropped)
		}
		b, err := render(c)
		if err != nil {
			return nil, nil, err
		}
		if len(b) <= maxCorpus {
			issues := make(map[int]forge.Issue, len(c.Issues))
			for _, is := range open[:len(c.Issues)] {
				issues[is.Number] = is
			}
			return b, issues, nil
		}
		if len(c.Issues) == 0 {
			return nil, nil, fmt.Errorf("corpus is %d bytes without issues, the limit is %d", len(b), maxCorpus)
		}
		c.Issues = c.Issues[:len(c.Issues)-1]
	}
}
