package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// labelIssuesQuery reads one page of 100 issues in the states $states. $since is left out for the
// open issues: it filters on updatedAt, and an old open issue that carries a status label must
// stay in the list.
const labelIssuesQuery = `query LabelIssues($owner: String!, $name: String!, $states: [IssueState!], $since: DateTime, $after: String) {
  repository(owner: $owner, name: $name) {
    issues(first: 100, after: $after, states: $states, filterBy: {since: $since}) {
      pageInfo { hasNextPage endCursor }
      nodes {
        number title state updatedAt
        labels(first: 100) { pageInfo { hasNextPage } nodes { name } }
        blockedBy(first: 1) { totalCount }
        closedByPullRequestsReferences(first: 50, includeClosedPrs: true) {
          pageInfo { hasNextPage }
          nodes { number state isDraft mergedAt closedAt url headRefName headRefOid baseRefName isCrossRepository baseRepository { nameWithOwner } }
        }
      }
    }
  }
}`

// labelStatusNames are the board status names of the status labels, in the order of
// repoconfig.Labels.Status.
var labelStatusNames = []string{"To do", "In progress", "Controller"}

type labelIssue struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	State     string    `json:"state"`
	UpdatedAt time.Time `json:"updatedAt"`
	Labels    struct {
		PageInfo pageInfo `json:"pageInfo"`
		Nodes    []struct {
			Name string `json:"name"`
		} `json:"nodes"`
	} `json:"labels"`
	BlockedBy struct {
		TotalCount int `json:"totalCount"`
	} `json:"blockedBy"`
	ClosedBy struct {
		PageInfo pageInfo      `json:"pageInfo"`
		Nodes    []labelPullQL `json:"nodes"`
	} `json:"closedByPullRequestsReferences"`
}

// labelPullQL is a pull request node of labelIssuesQuery.
type labelPullQL struct {
	Number            int       `json:"number"`
	State             string    `json:"state"`
	IsDraft           bool      `json:"isDraft"`
	MergedAt          time.Time `json:"mergedAt"`
	ClosedAt          time.Time `json:"closedAt"`
	URL               string    `json:"url"`
	HeadRefName       string    `json:"headRefName"`
	HeadRefOid        string    `json:"headRefOid"`
	BaseRefName       string    `json:"baseRefName"`
	IsCrossRepository bool      `json:"isCrossRepository"`
	BaseRepository    *struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"baseRepository"`
}

// pull translates n into the REST shape that complete reads. GraphQL has no name for the head
// repository of a fork, so a cross-repository PR gets a placeholder that differs from the base.
func (n labelPullQL) pull() restPull {
	p := restPull{Number: n.Number, State: strings.ToLower(n.State), Draft: n.IsDraft, MergedAt: n.MergedAt,
		ClosedAt: n.ClosedAt, HTMLURL: n.URL}
	if p.State == "merged" {
		p.State = "closed"
	}
	p.Head.SHA, p.Head.Ref, p.Base.Ref = n.HeadRefOid, n.HeadRefName, n.BaseRefName
	if n.BaseRepository != nil {
		p.Base.Repo = &restRepo{FullName: n.BaseRepository.NameWithOwner}
		p.Head.Repo = p.Base.Repo
	}
	if n.IsCrossRepository {
		p.Head.Repo = &restRepo{FullName: "(fork)"}
	}
	return p
}

// labelStatus is the Status and StatusName of an issue in label mode, see labelStatusOf.
func (c *GitHub) labelStatus(state string, labels []string) (status, name string) {
	return labelStatusOf(c.LabelStatus, state, labels)
}

// labelStatusOf is the Status and StatusName of an issue in label mode: a closed issue is Done
// whatever its labels, one status label is that status, none is "", and two or more are
// unknown with the label names together as StatusName.
func labelStatusOf(names *repoconfig.Labels, state string, labels []string) (status, name string) {
	if strings.EqualFold(state, "closed") {
		return "Done", "Done"
	}
	var found, have []string
	for i, l := range names.Status() {
		if spelled, ok := repoconfig.FoldIndex(labels, l); ok {
			found, have = append(found, labelStatusNames[i]), append(have, spelled)
		}
	}
	switch len(found) {
	case 0:
		return "", ""
	case 1:
		return found[0], found[0]
	}
	name = strings.Join(have, ", ")
	return UnknownStatusPrefix + name, name
}

// labelItem is the BoardItem of an issue in label mode, without blockers and closing PRs.
func (c *GitHub) labelItem(number int, title, state string, updated time.Time, labels []string) BoardItem {
	it := BoardItem{ItemID: strconv.Itoa(number), ItemUpdatedAt: updated, Repo: c.Repo, Issue: number, Title: title,
		IssueState: strings.ToUpper(state), IssueUpdatedAt: updated, Labels: labels}
	it.Status, it.StatusName = c.labelStatus(state, labels)
	return it
}

// labelIssues lists the issues in state ("OPEN" or "CLOSED"), following every page. A closed
// list holds only the issues updated within closedWindow.
func (c *GitHub) labelIssues(ctx context.Context, state string) ([]labelIssue, error) {
	owner, name, err := c.ownerName()
	if err != nil {
		return nil, err
	}
	vars := map[string]any{"owner": owner, "name": name, "states": []string{state}}
	cutoff := time.Time{}
	if state == "CLOSED" {
		cutoff = time.Now().Add(-closedWindow).UTC()
		vars["since"] = cutoff.Format(time.RFC3339)
	}
	var out []labelIssue
	for {
		var data struct {
			Repository struct {
				Issues struct {
					PageInfo pageInfo     `json:"pageInfo"`
					Nodes    []labelIssue `json:"nodes"`
				} `json:"issues"`
			} `json:"repository"`
		}
		if err := c.graphql(ctx, labelIssuesQuery, vars, &data); err != nil {
			return nil, err
		}
		for _, is := range data.Repository.Issues.Nodes {
			// The server filters on since too; this keeps the window whatever it answers.
			if !is.UpdatedAt.Before(cutoff) {
				out = append(out, is)
			}
		}
		next, done, err := nextCursor("issues ("+state+")", data.Repository.Issues.PageInfo, vars["after"])
		if err != nil {
			return nil, err
		}
		if done {
			return out, nil
		}
		vars["after"] = next
	}
}

// labelBoardItems is BoardItems in label mode: every open issue and every issue closed within
// closedWindow, with the status of its labels. A list that cannot be read completely is an
// error and gives no items. Unlike board mode, a closed issue gets no blockers (blockers=0), and
// no item carries a Priority.
func (c *GitHub) labelBoardItems(ctx context.Context, full bool) ([]BoardItem, error) {
	if err := c.configured(); err != nil {
		return nil, err
	}
	var issues []labelIssue
	for _, state := range []string{"OPEN", "CLOSED"} {
		page, err := c.labelIssues(ctx, state)
		if err != nil {
			return nil, err
		}
		issues = append(issues, page...)
	}
	merged := map[issueKey]bool{}
	for _, is := range issues {
		for _, n := range is.ClosedBy.Nodes {
			if !n.MergedAt.IsZero() {
				merged[issueKey{c.Repo, is.Number}] = true
			}
		}
	}
	out := make([]BoardItem, 0, len(issues))
	for _, is := range issues {
		it, total, pulls, err := c.labelNode(is)
		if err != nil {
			return nil, err
		}
		if full {
			if err := c.complete(ctx, &it, total, pulls, merged); err != nil {
				return nil, fmt.Errorf("forge: board item %s: %w", it.ItemID, err)
			}
		}
		out = append(out, it)
	}
	return out, nil
}

// labelNode is the item of one GraphQL issue node, with the number of its blockers (0 for a
// closed issue, which starts no run) and its closing pull requests. A nested list that does not
// fit in its page is an error.
func (c *GitHub) labelNode(is labelIssue) (it BoardItem, blockers int, pulls []restPull, err error) {
	if is.Labels.PageInfo.HasNextPage {
		return it, 0, nil, fmt.Errorf("forge: issue %d: %w", is.Number, truncated("labels", len(is.Labels.Nodes)))
	}
	if is.ClosedBy.PageInfo.HasNextPage {
		return it, 0, nil, fmt.Errorf("forge: issue %d: %w", is.Number, truncated("closedByPullRequestsReferences", len(is.ClosedBy.Nodes)))
	}
	names := make([]string, 0, len(is.Labels.Nodes))
	for _, l := range is.Labels.Nodes {
		names = append(names, l.Name)
	}
	it = c.labelItem(is.Number, is.Title, is.State, is.UpdatedAt, names)
	if !strings.EqualFold(is.State, "CLOSED") {
		blockers = is.BlockedBy.TotalCount
	}
	for _, n := range is.ClosedBy.Nodes {
		pulls = append(pulls, n.pull())
	}
	return it, blockers, pulls, nil
}

// labelIssueItem is IssueItem in label mode: the item of any existing issue, ok always true. A
// deleted issue (404 or 410) is ErrIssueNotFound.
func (c *GitHub) labelIssueItem(ctx context.Context, number int) (BoardItem, bool, error) {
	it, err := c.readIssue(ctx, number)
	if err != nil {
		var se *httpStatusError
		if errors.As(err, &se) && (se.Code == http.StatusNotFound || se.Code == http.StatusGone) {
			return BoardItem{}, false, fmt.Errorf("forge: issue %s#%d: %w", c.Repo, number, ErrIssueNotFound)
		}
		return BoardItem{}, false, err
	}
	issue := it.issue()
	return c.labelItem(number, issue.Title, issue.State, issue.UpdatedAt, issue.Labels), true, nil
}

// labelAddToBoard is AddToBoard in label mode: an issue is always on the board, so it writes
// nothing and returns the item of the issue.
func (c *GitHub) labelAddToBoard(ctx context.Context, number int) (BoardItem, error) {
	it, _, err := c.labelIssueItem(ctx, number)
	return it, err
}

// labelSetStatus is SetStatus in label mode: it reads the labels of the issue, works out the
// edit with Labels.StatusEdit and writes the whole label set in one PUT. Done removes every
// status label and does not close the issue. A status without a label is an error before any
// request.
func (c *GitHub) labelSetStatus(ctx context.Context, item BoardItem, status string) error {
	if err := c.configured(); err != nil {
		return err
	}
	if _, _, err := c.LabelStatus.StatusEdit(nil, status); err != nil {
		return err
	}
	if item.Issue == 0 {
		return fmt.Errorf("forge: no issue to set the status of")
	}
	current, err := c.readIssue(ctx, item.Issue)
	if err != nil {
		return err
	}
	have := current.issue().Labels
	add, remove, err := c.LabelStatus.StatusEdit(have, status)
	if err != nil {
		return err
	}
	if len(add) == 0 && len(remove) == 0 {
		return nil
	}
	set := slices.DeleteFunc(slices.Clone(have), func(l string) bool { return slices.Contains(remove, l) })
	set = append(set, add...)
	url := fmt.Sprintf("%s/repos/%s/issues/%d/labels", c.BaseURL, c.Repo, item.Issue)
	_, err = c.do(ctx, http.MethodPut, url, map[string]any{"labels": set}, nil)
	return err
}
