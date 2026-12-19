package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

func renderTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// renderMilestoneRef is a milestone as it nests in an issue or PR: nil for none.
func renderMilestoneRef(m *forge.Milestone) any {
	if m == nil {
		return nil
	}
	return map[string]any{"number": m.Number, "title": m.Title, "description": m.Description}
}

func renderLabels(labels []string) []any {
	out := make([]any, len(labels))
	for i, l := range labels {
		out[i] = l
	}
	return out
}

// renderIssue is the JSON shape of an issue.
func renderIssue(i forge.Issue) map[string]any {
	return map[string]any{
		"number": i.Number, "title": i.Title, "body": i.Body, "state": i.State,
		"labels": renderLabels(i.Labels), "milestone": renderMilestoneRef(i.Milestone),
		"url": i.URL, "created_at": renderTime(i.CreatedAt), "author": i.Author,
		"closed_at": renderTime(i.ClosedAt), "state_reason": i.StateReason,
	}
}

// renderChange is the JSON shape of a pull request or merge request; state is open, closed or
// merged. merged_at is null until it is merged.
func renderChange(c forge.Change) map[string]any {
	var mergedAt any
	if !c.MergedAt.IsZero() {
		mergedAt = renderTime(c.MergedAt)
	}
	return map[string]any{
		"merged_at": mergedAt,
		"number":    c.Number, "title": c.Title, "body": c.Body, "state": c.State,
		"labels": renderLabels(c.Labels), "milestone": renderMilestoneRef(c.Milestone),
		"url": c.URL, "created_at": renderTime(c.CreatedAt), "author": c.Author,
		"draft": c.Draft, "mergeable": c.Mergeable, "head_ref": c.HeadRef, "base_ref": c.BaseRef,
	}
}

// renderCommentBase is what a comment shows inside an issue or PR.
func renderCommentBase(c protocol.Comment) map[string]any {
	return map[string]any{"author": c.Author, "body": c.Body, "created_at": c.CreatedAt}
}

func renderComments(cs []protocol.Comment) []any {
	out := make([]any, len(cs))
	for i, c := range cs {
		out[i] = renderCommentBase(c)
	}
	return out
}

// keyID and keyURL are the keys the write commands add to what a read command shows.
const (
	keyID  = "id"
	keyURL = "url"
)

// renderPostedComment is one comment as a write command prints it. renderComment is taken by
// roborev.go, hence the name.
func renderPostedComment(c protocol.Comment) map[string]any {
	out := renderCommentBase(c)
	out[keyID], out[keyURL] = c.ID, c.URL
	return out
}

// renderAdvisory is a private report as a write command prints it.
func renderAdvisory(a forge.Advisory) map[string]any {
	return map[string]any{keyID: a.ID, keyURL: a.URL}
}

// renderLabel is a created label as a write command prints it.
func renderLabel(name string) map[string]any {
	return map[string]any{"name": name}
}

// renderVisibility is the visibility of the repository as `visibility --json` prints it.
func renderVisibility(v string) map[string]any {
	return map[string]any{"visibility": v}
}

// renderBlocker is one blocker of an issue: state is open or closed.
func renderBlocker(b forge.Blocker) map[string]any {
	return map[string]any{"number": b.Issue, "state": strings.ToLower(b.State), "repo": b.Repo, "merged_pr": b.MergedPR}
}

// renderIssueChange is one pull or merge request around an issue; state is lower case.
func renderIssueChange(c forge.IssueChange) map[string]any {
	return map[string]any{"number": c.Number, "state": strings.ToLower(c.State), "head_ref": c.HeadRef,
		"cross_repo": c.CrossRepo, "repo": c.Repo, "body": c.Body, "closes": c.Closes}
}

func renderMilestone(m forge.Milestone) map[string]any {
	return map[string]any{"number": m.Number, "title": m.Title, "description": m.Description, "state": m.State,
		"open_issues": m.OpenIssues, "closed_issues": m.ClosedIssues}
}

// renderMilestoneWithURL is renderMilestone plus the web URL; only the write commands use it,
// so the output of the read commands stays as it was.
func renderMilestoneWithURL(m forge.Milestone) map[string]any {
	out := renderMilestone(m)
	out[keyURL] = m.URL
	return out
}

// renderList renders every item of items with render.
func renderList[T any](items []T, render func(T) map[string]any) []any {
	out := make([]any, len(items))
	for i, it := range items {
		out[i] = render(it)
	}
	return out
}

// pickField follows path (names joined by dots) into v. A scalar comes back as text, anything
// else as JSON. A null on the way, or at the end, is the empty string; a name that is not
// there is an error.
func pickField(v any, path string) (string, error) {
	cur := v
	for _, name := range strings.Split(path, ".") {
		if cur == nil {
			return "", nil
		}
		m, ok := cur.(map[string]any)
		if !ok {
			return "", fmt.Errorf("unknown field %q", path)
		}
		next, ok := m[name]
		if !ok {
			return "", fmt.Errorf("unknown field %q", path)
		}
		cur = next
	}
	switch s := cur.(type) {
	case nil:
		return "", nil
	case string:
		return s, nil
	case int:
		return strconv.Itoa(s), nil
	}
	b, err := json.Marshal(cur)
	return string(b), err
}

// forgeResult is what a read command prints.
type forgeResult struct {
	value any    // a map, or a []any of maps for a list
	field string // "" prints JSON
}

// render prints the result: JSON, or with a field the field of the value, or of every item of a
// list, one per line.
func (r forgeResult) render() (string, error) {
	if r.field == "" {
		b, err := json.MarshalIndent(r.value, "", "  ")
		return string(b) + "\n", err
	}
	items := []any{r.value}
	if list, ok := r.value.([]any); ok {
		items = list
	}
	var sb strings.Builder
	for _, it := range items {
		s, err := pickField(it, r.field)
		if err != nil {
			return "", err
		}
		sb.WriteString(s + "\n")
	}
	return sb.String(), nil
}
