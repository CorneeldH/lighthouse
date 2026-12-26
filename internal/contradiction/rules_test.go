package contradiction

import (
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

var testLabels = repoconfig.Labels{
	BlockedIssue: "blocked_issue", BlockedExternal: "blocked_external", NeedsAction: "needs_action",
}

func open(n int) forge.Blocker   { return forge.Blocker{Repo: "o/r", Issue: n, State: "OPEN"} }
func closed(n int) forge.Blocker { return forge.Blocker{Repo: "o/r", Issue: n, State: "CLOSED"} }
func merged(n int) forge.Blocker {
	return forge.Blocker{Repo: "o/r", Issue: n, State: "CLOSED", MergedPR: true}
}

func TestRules(t *testing.T) {
	tests := []struct {
		name     string
		issue    Issue
		openRuns map[int]bool
		rule     string // "" = no finding
		fix      string // substring
		fixExact string
	}{
		{name: "blocked-without-relation violates", issue: Issue{Number: 7, Labels: []string{"blocked_issue"}},
			rule: "blocked-without-relation", fixExact: "lighthouse forge issue edit 7 --remove-label blocked_issue"},
		{name: "blocked with active relation is fine", issue: Issue{Number: 7, Labels: []string{"blocked_issue"}, Blockers: []forge.Blocker{open(3)}}},
		{name: "blocked-lapsed closed without merge", issue: Issue{Number: 7, Labels: []string{"blocked_issue"}, Blockers: []forge.Blocker{closed(3)}},
			rule: "blocked-lapsed", fixExact: "lighthouse forge issue edit 7 --remove-label blocked_issue"},
		{name: "blocked-lapsed closed with merged PR", issue: Issue{Number: 7, Labels: []string{"blocked_issue"}, Blockers: []forge.Blocker{merged(3)}},
			rule: "blocked-lapsed", fixExact: "lighthouse forge issue edit 7 --remove-label blocked_issue"},
		{name: "relation-without-label violates", issue: Issue{Number: 7, Blockers: []forge.Blocker{open(3)}},
			rule: "relation-without-label", fixExact: "lighthouse forge issue edit 7 --add-label blocked_issue"},
		{name: "relation with wait label is fine", issue: Issue{Number: 7, Labels: []string{"blocked_issue"}, Blockers: []forge.Blocker{open(3)}}},
		{name: "relation with ext label is fine", issue: Issue{Number: 7, Labels: []string{"blocked_external"}, Blockers: []forge.Blocker{open(3)}}},
		{name: "lapsed relation without label is fine", issue: Issue{Number: 7, Blockers: []forge.Blocker{closed(3), merged(4)}}},
		{name: "sole active blocker on Controller is allowed (#1004)", issue: Issue{Number: 7, Blockers: []forge.Blocker{{Repo: "o/r", Issue: 3, State: "OPEN", Status: "Controller"}}}},
		{name: "sole active blocker with open run is allowed (#1004)", issue: Issue{Number: 7, Blockers: []forge.Blocker{open(3)}}, openRuns: map[int]bool{3: true}},
		{name: "two active blockers one on Controller still violates", issue: Issue{Number: 7, Blockers: []forge.Blocker{{Repo: "o/r", Issue: 3, State: "OPEN", Status: "Controller"}, open(4)}},
			rule: "relation-without-label", fixExact: "lighthouse forge issue edit 7 --add-label blocked_issue"},
		{name: "two-wait-labels with active blocker", issue: Issue{Number: 7, Labels: []string{"blocked_issue", "blocked_external"}, Blockers: []forge.Blocker{open(3)}},
			rule: "two-wait-labels", fix: "--add-label blocked_issue --remove-label blocked_external"},
		{name: "two-wait-labels without active blocker", issue: Issue{Number: 7, Labels: []string{"blocked_issue", "blocked_external"}, Blockers: []forge.Blocker{closed(3)}},
			rule: "two-wait-labels", fixExact: "lighthouse forge issue edit 7 --remove-label blocked_issue"},
		{name: "only ext label is fine", issue: Issue{Number: 7, Labels: []string{"blocked_external"}}},
		{name: "action-with-block wait", issue: Issue{Number: 7, Labels: []string{"needs_action", "blocked_issue"}, Blockers: []forge.Blocker{open(3)}},
			rule: "action-with-block", fixExact: "lighthouse state label 7 blocked_issue"},
		{name: "action-with-block ext", issue: Issue{Number: 7, Labels: []string{"needs_action", "blocked_external"}},
			rule: "action-with-block", fixExact: "lighthouse state label 7 blocked_issue"},
		{name: "action alone is fine", issue: Issue{Number: 7, Labels: []string{"needs_action"}}},
		{name: "closed-milestone violates", issue: Issue{Number: 7, MilestoneState: "closed"},
			rule: "closed-milestone", fix: "--milestone <open milestone>"},
		{name: "open milestone is fine", issue: Issue{Number: 7, MilestoneState: "open"}},
		{name: "no milestone is fine", issue: Issue{Number: 7, MilestoneState: ""}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := Check(Input{Repo: "o/r", Issues: []Issue{tc.issue}, OpenRunIssues: tc.openRuns}, testLabels)
			if tc.rule == "" {
				if len(res.Findings) != 0 {
					t.Fatalf("want no findings, got %+v", res.Findings)
				}
				return
			}
			var got []Finding
			for _, f := range res.Findings {
				if f.Rule == tc.rule {
					got = append(got, f)
				}
			}
			if len(got) != 1 {
				t.Fatalf("want one %s finding, got %+v", tc.rule, res.Findings)
			}
			f := got[0]
			if f.Issue != 7 || f.Repo != "o/r" || f.Reason == "" {
				t.Errorf("bad finding %+v", f)
			}
			if tc.fixExact != "" && f.Fix != tc.fixExact {
				t.Errorf("Fix = %q, want %q", f.Fix, tc.fixExact)
			}
			if tc.fix != "" && !strings.Contains(f.Fix, tc.fix) {
				t.Errorf("Fix = %q, want it to contain %q", f.Fix, tc.fix)
			}
		})
	}
}

func TestCheckOrderAndNeverNil(t *testing.T) {
	res := Check(Input{Repo: "o/r"}, testLabels)
	if res.Findings == nil || res.Unchecked == nil {
		t.Fatal("Findings and Unchecked must never be nil")
	}
	res = Check(Input{Repo: "o/r", Issues: []Issue{
		{Number: 9, MilestoneState: "closed"},
		{Number: 2, Labels: []string{"blocked_issue", "needs_action"}},
	}}, testLabels)
	var order []string
	for _, f := range res.Findings {
		order = append(order, f.Rule+"#"+string(rune('0'+f.Issue)))
	}
	want := "blocked-without-relation#2 action-with-block#2 closed-milestone#9"
	if strings.Join(order, " ") != want {
		t.Errorf("order = %v, want %s", order, want)
	}
}

func TestEmptyLabelNameNeverPresent(t *testing.T) {
	l := repoconfig.Labels{}
	res := Check(Input{Repo: "o/r", Issues: []Issue{{Number: 1, Labels: []string{""}}}}, l)
	if len(res.Findings) != 0 {
		t.Fatalf("empty label name must not count as present: %+v", res.Findings)
	}
}

func TestUnmeasuredGivesUncheckedNotFindings(t *testing.T) {
	in := Input{Repo: "o/r",
		Issues:     []Issue{{Number: 7, Labels: []string{"blocked_issue"}}},
		Unmeasured: map[string]string{"blocked-without-relation": "gitlab: niet leesbaar"}}
	res := Check(in, testLabels)
	if len(res.Findings) != 0 {
		t.Fatalf("unmeasured rule must not give findings: %+v", res.Findings)
	}
	if len(res.Unchecked) != 1 || res.Unchecked[0] != (Unchecked{Repo: "o/r", Rule: "blocked-without-relation", Reason: "gitlab: niet leesbaar"}) {
		t.Fatalf("unchecked = %+v", res.Unchecked)
	}
}
