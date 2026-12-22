package inbox

import (
	"cmp"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// milestones fills the third group: open milestones without an open issue and with at least one
// done, sorted by repo, then number.
func (b *builder) milestones(repos []priorities.Repo) {
	for _, repo := range repos {
		for _, m := range repo.Milestones {
			if m.Open == 0 && m.Done >= 1 {
				b.body.EmptyMilestones = append(b.body.EmptyMilestones, InboxMilestone{
					Repo: repo.Slug, Number: m.Number, Title: m.Title, URL: m.URL, DoD: dodPoints(m.Description),
				})
			}
		}
	}
	slices.SortStableFunc(b.body.EmptyMilestones, func(a, c InboxMilestone) int {
		return cmp.Or(cmp.Compare(a.Repo, c.Repo), cmp.Compare(a.Number, c.Number))
	})
}

// isHeading reports whether line is a markdown heading: one to six #, then a space.
func isHeading(line string) bool {
	rest := strings.TrimLeft(line, "#")
	n := len(line) - len(rest)
	return n >= 1 && n <= 6 && strings.HasPrefix(rest, " ")
}

// dodPoints returns the bullets under the Definition of Done heading of a milestone
// description, without list marker and checkbox. Never nil.
func dodPoints(description string) []string {
	points := []string{}
	variants := protocol.Variants("milestone_dod")
	in := false
	for _, raw := range strings.Split(description, "\n") {
		line := strings.TrimSpace(raw)
		if isHeading(line) {
			in = slices.Contains(variants, strings.TrimSpace(strings.TrimLeft(line, "#")))
			continue
		}
		if !in {
			continue
		}
		rest, ok := strings.CutPrefix(line, "- ")
		if !ok {
			rest, ok = strings.CutPrefix(line, "* ")
		}
		if !ok {
			continue
		}
		if rest = stripCheckbox(rest); rest != "" {
			points = append(points, rest)
		}
	}
	return points
}

// stripCheckbox trims text and removes a leading markdown checkbox, also when nothing follows it.
func stripCheckbox(text string) string {
	text = strings.TrimSpace(text)
	for _, box := range []string{"[ ]", "[x]", "[X]"} {
		if text == box {
			return ""
		}
		if rest, ok := strings.CutPrefix(text, box+" "); ok {
			return strings.TrimSpace(rest)
		}
	}
	return text
}
