package inbox

import (
	"reflect"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
)

// Production change that turns it red: a wrong heading match, a section that does not stop at
// the next heading, a bullet kind or checkbox not stripped, a bare checkbox kept as a point, or nil instead of an empty list.
func TestDoDPoints(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"h3 section", "### Definition of Done\n\n- [ ] A\n- [x] B\n* C\n\nprose\n\n### Next\n- D", []string{"A", "B", "C"}},
		{"h2 section", "## Definition of Done\n- A", []string{"A"}},
		{"capital X and indent", "## Definition of Done\n  - [X] A", []string{"A"}},
		{"issue ref is no heading", "## Definition of Done\n- A\n#12 follows\n- B", []string{"A", "B"}},
		{"bare checkbox is skipped", "## Definition of Done\n- [x]\n- [ ]\n- [ ] \n- A", []string{"A"}},
		{"no heading", "- A\n- B", []string{}},
		{"empty", "", []string{}},
		{"heading without bullets", "### Definition of Done\n\njust prose", []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := dodPoints(tc.in); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("dodPoints = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func msCount(nr int, open, done int, desc string) priorities.Milestone {
	return priorities.Milestone{Number: nr, Title: "M", Description: desc, Open: open, Done: done, URL: "u", Closed: []priorities.ClosedIssue{}}
}

// Production change that turns it red: a wrong rule on Open/Done, no sorting, or a lost field.
func TestOfEmptyMilestones(t *testing.T) {
	repos := []priorities.Repo{
		{Slug: "z/b", Milestones: []priorities.Milestone{msCount(9, 0, 1, "")}},
		{Slug: "a/a", Milestones: []priorities.Milestone{
			msCount(5, 0, 2, "### Definition of Done\n- X"),
			msCount(3, 1, 2, ""),
			msCount(4, 0, 0, ""),
			msCount(2, 0, 3, ""),
		}},
	}
	got := Of(repos, overview.Overview{}, nil, Options{}).EmptyMilestones
	want := []InboxMilestone{
		{Repo: "a/a", Number: 2, Title: "M", URL: "u", DoD: []string{}},
		{Repo: "a/a", Number: 5, Title: "M", URL: "u", DoD: []string{"X"}},
		{Repo: "z/b", Number: 9, Title: "M", URL: "u", DoD: []string{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("EmptyMilestones = %+v, want %+v", got, want)
	}
}

// Production change that turns it red: remembering a milestone once it has an open issue again,
// or once it is gone from the planning.
func TestOfEmptyMilestoneDisappears(t *testing.T) {
	in := func(m ...priorities.Milestone) []priorities.Repo {
		return []priorities.Repo{{Slug: slug, Milestones: m}}
	}
	if got := Of(in(msCount(1, 0, 1, "")), overview.Overview{}, nil, Options{}).EmptyMilestones; len(got) != 1 {
		t.Fatalf("precondition: want 1, got %+v", got)
	}
	if got := Of(in(msCount(1, 1, 1, "")), overview.Overview{}, nil, Options{}).EmptyMilestones; len(got) != 0 {
		t.Errorf("with an open issue: %+v", got)
	}
	if got := Of(in(), overview.Overview{}, nil, Options{}).EmptyMilestones; len(got) != 0 {
		t.Errorf("without the milestone: %+v", got)
	}
}
