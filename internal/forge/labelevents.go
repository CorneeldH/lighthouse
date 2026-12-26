package forge

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// LabelEvent is one labeling or unlabeling of an issue: the label, whether it was added, and when.
type LabelEvent struct {
	Label string
	Added bool
	At    time.Time
}

// LabelEventer is the part of a forge that lists label events. Only GitHub has it; it sits
// beside Forge so GitLab and the shared contract suite stay as they are.
type LabelEventer interface {
	LabelEvents(ctx context.Context, number int) ([]LabelEvent, error)
}

var _ LabelEventer = (*GitHub)(nil)

// issueLabelEventsQuery reads the labelings and unlabelings of issue $nr, a page of 100.
const issueLabelEventsQuery = `query IssueLabelEvents($owner: String!, $name: String!, $nr: Int!, $after: String) {
  repository(owner: $owner, name: $name) {
    issue(number: $nr) {
      timelineItems(itemTypes: [LABELED_EVENT, UNLABELED_EVENT], first: 100, after: $after) {
        pageInfo { hasNextPage endCursor }
        nodes {
          __typename
          ... on LabeledEvent { createdAt label { name } }
          ... on UnlabeledEvent { createdAt label { name } }
        }
      }
    }
  }
}`

type ghLabelEventNode struct {
	Typename  string    `json:"__typename"`
	CreatedAt time.Time `json:"createdAt"`
	Label     struct {
		Name string `json:"name"`
	} `json:"label"`
}

type ghLabelEventTimeline struct {
	PageInfo pageInfo           `json:"pageInfo"`
	Nodes    []ghLabelEventNode `json:"nodes"`
}

// LabelEvents lists the label events of issue number, oldest first. Every page is followed; a
// failing page is an error. An issue that does not exist has no events: an empty list.
func (c *GitHub) LabelEvents(ctx context.Context, number int) ([]LabelEvent, error) {
	owner, name, err := c.ownerName()
	if err != nil {
		return nil, err
	}
	var out []LabelEvent
	var after any
	for {
		tl, err := c.labelEventsPage(ctx, issueVars(owner, name, number), after)
		if err != nil || tl == nil {
			return nil, err
		}
		for _, n := range tl.Nodes {
			out = append(out, LabelEvent{Label: n.Label.Name, Added: n.Typename == "LabeledEvent", At: n.CreatedAt})
		}
		next, done, err := nextCursor(fmt.Sprintf("label events of %s#%d", c.Repo, number), tl.PageInfo, after)
		if err != nil {
			return nil, err
		}
		if done {
			sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
			return out, nil
		}
		after = next
	}
}

// labelEventsPage reads one page of label events; nil without an error when the issue does not
// exist.
func (c *GitHub) labelEventsPage(ctx context.Context, vars map[string]any, after any) (*ghLabelEventTimeline, error) {
	vars["after"] = after
	var data struct {
		Repository *struct {
			Issue *struct {
				TimelineItems ghLabelEventTimeline `json:"timelineItems"`
			} `json:"issue"`
		} `json:"repository"`
	}
	if err := c.graphql(ctx, issueLabelEventsQuery, vars, &data); err != nil {
		if issueNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	if data.Repository == nil || data.Repository.Issue == nil {
		return nil, nil
	}
	return &data.Repository.Issue.TimelineItems, nil
}
