package contradiction

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

const (
	ruleActive = "active-status-with-block"
	stateOpen  = "OPEN"
	testRepo   = "o/r"
	lblWait    = "blocked_issue"
	lblExt     = "blocked_external"
	lblAction  = "needs_action"
)

var testLabels = repoconfig.Labels{
	BlockedIssue: "blocked_issue", BlockedExternal: "blocked_external", NeedsAction: "needs_action",
}

func open(n int) forge.Blocker   { return forge.Blocker{Repo: testRepo, Issue: n, State: stateOpen} }
func closed(n int) forge.Blocker { return forge.Blocker{Repo: testRepo, Issue: n, State: "CLOSED"} }
func merged(n int) forge.Blocker {
	return forge.Blocker{Repo: testRepo, Issue: n, State: "CLOSED", MergedPR: true}
}

type ruleCase struct {
	name     string
	issue    Issue
	openRuns map[int]bool
	rule     string // "" = no finding
	fix      string // substring
	fixExact string
}

func runRuleCases(t *testing.T, tests []ruleCase) {
	t.Helper()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { checkRuleCase(t, tc) })
	}
}

func checkRuleCase(t *testing.T, tc ruleCase) {
	if tc.openRuns == nil {
		tc.openRuns = map[int]bool{} // read, and empty
	}
	res := Check(Input{Repo: testRepo, Issues: []Issue{tc.issue}, OpenRunIssues: tc.openRuns}, testLabels)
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
	checkFinding(t, tc, got[0])
}

func checkFinding(t *testing.T, tc ruleCase, f Finding) {
	if f.Issue != 7 || f.Repo != testRepo || f.Reason == "" {
		t.Errorf("bad finding %+v", f)
	}
	if tc.fixExact != "" && f.Fix != tc.fixExact {
		t.Errorf("Fix = %q, want %q", f.Fix, tc.fixExact)
	}
	if tc.fix != "" && !strings.Contains(f.Fix, tc.fix) {
		t.Errorf("Fix = %q, want it to contain %q", f.Fix, tc.fix)
	}
}

func TestRulesBlocked(t *testing.T) {
	runRuleCases(t, []ruleCase{
		{name: "blocked-without-relation violates", issue: Issue{Number: 7, Labels: []string{lblWait}},
			rule: "blocked-without-relation", fixExact: "lighthouse forge issue edit 7 --remove-label blocked_issue"},
		{name: "blocked with active relation is fine", issue: Issue{Number: 7, Labels: []string{lblWait}, Blockers: []forge.Blocker{open(3)}}},
		{name: "blocked-lapsed closed without merge", issue: Issue{Number: 7, Labels: []string{lblWait}, Blockers: []forge.Blocker{closed(3)}},
			rule: "blocked-lapsed", fixExact: "lighthouse forge issue edit 7 --remove-label blocked_issue"},
		{name: "blocked-lapsed closed with merged PR", issue: Issue{Number: 7, Labels: []string{lblWait}, Blockers: []forge.Blocker{merged(3)}},
			rule: "blocked-lapsed", fixExact: "lighthouse forge issue edit 7 --remove-label blocked_issue"},
	})
}

func TestRulesRelation(t *testing.T) {
	runRuleCases(t, []ruleCase{
		{name: "relation-without-label violates", issue: Issue{Number: 7, Blockers: []forge.Blocker{open(3)}},
			rule: "relation-without-label", fixExact: "lighthouse forge issue edit 7 --add-label blocked_issue"},
		{name: "relation with wait label is fine", issue: Issue{Number: 7, Labels: []string{lblWait}, Blockers: []forge.Blocker{open(3)}}},
		{name: "relation with ext label is fine", issue: Issue{Number: 7, Labels: []string{lblExt}, Blockers: []forge.Blocker{open(3)}}},
		{name: "lapsed relation without label is fine", issue: Issue{Number: 7, Blockers: []forge.Blocker{closed(3), merged(4)}}},
		{name: "sole active blocker on Controller is allowed (#1004)", issue: Issue{Number: 7, Blockers: []forge.Blocker{{Repo: testRepo, Issue: 3, State: stateOpen, Status: statusController}}}},
		{name: "sole active blocker with open run is allowed (#1004)", issue: Issue{Number: 7, Blockers: []forge.Blocker{open(3)}}, openRuns: map[int]bool{3: true}},
		{name: "two active blockers one on Controller still violates", issue: Issue{Number: 7, Blockers: []forge.Blocker{{Repo: testRepo, Issue: 3, State: stateOpen, Status: statusController}, open(4)}},
			rule: "relation-without-label", fixExact: "lighthouse forge issue edit 7 --add-label blocked_issue"},
		{name: "two-wait-labels with active blocker", issue: Issue{Number: 7, Labels: []string{lblWait, lblExt}, Blockers: []forge.Blocker{open(3)}},
			rule: "two-wait-labels", fix: "--add-label blocked_issue --remove-label blocked_external"},
		{name: "two-wait-labels without active blocker", issue: Issue{Number: 7, Labels: []string{lblWait, lblExt}, Blockers: []forge.Blocker{closed(3)}},
			rule: "two-wait-labels", fixExact: "lighthouse forge issue edit 7 --remove-label blocked_issue"},
		{name: "only ext label is fine", issue: Issue{Number: 7, Labels: []string{lblExt}}},
	})
}

func onController(repo string, n int) forge.Blocker {
	return forge.Blocker{Repo: repo, Issue: n, State: stateOpen, Status: statusController}
}

const toDoFix = `lighthouse forge issue status 7 "To do"`

func TestActiveStatusWithBlock(t *testing.T) {
	runRuleCases(t, []ruleCase{
		{name: "In progress with wait label", issue: Issue{Number: 7, Status: statusInProgress, Labels: []string{lblWait}, Blockers: []forge.Blocker{open(3)}},
			rule: ruleActive, fixExact: toDoFix},
		{name: "In progress with unlabelled active blocker", issue: Issue{Number: 7, Status: statusInProgress, Blockers: []forge.Blocker{open(3)}},
			rule: ruleActive, fixExact: toDoFix},
		{name: "To do with block is fine", issue: Issue{Number: 7, Status: "To do", Labels: []string{lblWait}, Blockers: []forge.Blocker{open(3)}}},
		{name: "In progress without block is fine", issue: Issue{Number: 7, Status: statusInProgress, Blockers: []forge.Blocker{closed(3)}}},
	})
}

func TestActiveStatusControllerPark(t *testing.T) {
	wait := []string{lblWait}
	runRuleCases(t, []ruleCase{
		{name: "half park reported", issue: Issue{Number: 7, Status: statusController, Labels: wait, Blockers: []forge.Blocker{open(3)}},
			rule: ruleActive, fixExact: toDoFix},
		{name: "full park is fine", issue: Issue{Number: 7, Status: statusController, Labels: wait, ParkedByTick: true, Blockers: []forge.Blocker{open(3)}}},
		{name: "wait label beats the exception", issue: Issue{Number: 7, Status: statusController, Labels: wait, Blockers: []forge.Blocker{onController(testRepo, 3)}},
			rule: ruleActive, fixExact: toDoFix},
	})
}

func TestSoleActiveException(t *testing.T) {
	runRuleCases(t, []ruleCase{
		{name: "blocker on Controller in another repo", issue: Issue{Number: 7, Status: statusController, Blockers: []forge.Blocker{onController("o/other", 3)}}},
		{name: "blocker on Controller in this repo", issue: Issue{Number: 7, Status: statusController, Blockers: []forge.Blocker{onController(testRepo, 3)}}},
		{name: "blocker with open run", issue: Issue{Number: 7, Status: statusController, Blockers: []forge.Blocker{open(3)}}, openRuns: map[int]bool{3: true}},
		{name: "open run in another repo does not count", issue: Issue{Number: 7, Status: statusController, Blockers: []forge.Blocker{{Repo: "o/other", Issue: 3, State: stateOpen}}}, openRuns: map[int]bool{3: true},
			rule: ruleActive, fixExact: toDoFix},
		{name: "two active blockers", issue: Issue{Number: 7, Status: statusController, Blockers: []forge.Blocker{onController(testRepo, 3), open(4)}},
			rule: ruleActive, fixExact: toDoFix},
	})
}

func TestOpenRunsUnreadable(t *testing.T) {
	in := Input{Repo: testRepo, Issues: []Issue{{Number: 7, Status: statusInProgress, Labels: []string{lblWait}, Blockers: []forge.Blocker{open(3)}},
		{Number: 8, Blockers: []forge.Blocker{open(3)}}}}
	res := Check(in, testLabels)
	if len(res.Findings) != 0 {
		t.Fatalf("unreadable open runs must not give findings: %+v", res.Findings)
	}
	want := []Unchecked{
		{Repo: testRepo, Rule: ruleActive, Reason: "open runs niet te lezen"},
		{Repo: testRepo, Rule: "relation-without-label", Reason: "open runs niet te lezen"},
	}
	if !slices.Equal(res.Unchecked, want) {
		t.Fatalf("unchecked = %+v, want %+v", res.Unchecked, want)
	}
}

func TestRulesActionAndMilestone(t *testing.T) {
	runRuleCases(t, []ruleCase{
		{name: "action-with-block wait", issue: Issue{Number: 7, Labels: []string{lblAction, lblWait}, Blockers: []forge.Blocker{open(3)}},
			rule: "action-with-block", fixExact: "lighthouse state label 7 blocked_issue"},
		{name: "action-with-block ext", issue: Issue{Number: 7, Labels: []string{lblAction, lblExt}},
			rule: "action-with-block", fixExact: "lighthouse state label 7 blocked_external"},
		{name: "action alone is fine", issue: Issue{Number: 7, Labels: []string{lblAction}}},
		{name: "closed-milestone violates", issue: Issue{Number: 7, MilestoneState: "closed"},
			rule: "closed-milestone", fix: "--milestone <open milestone>"},
		{name: "open milestone is fine", issue: Issue{Number: 7, MilestoneState: "open"}},
		{name: "no milestone is fine", issue: Issue{Number: 7, MilestoneState: ""}},
	})
}

func TestCheckOrderAndNeverNil(t *testing.T) {
	res := Check(Input{Repo: testRepo}, testLabels)
	if res.Findings == nil || res.Unchecked == nil {
		t.Fatal("Findings and Unchecked must never be nil")
	}
	res = Check(Input{Repo: testRepo, Issues: []Issue{
		{Number: 9, MilestoneState: "closed"},
		{Number: 2, Labels: []string{lblWait, lblAction}},
	}}, testLabels)
	var order []string
	for _, f := range res.Findings {
		order = append(order, fmt.Sprintf("%s#%d", f.Rule, f.Issue))
	}
	want := "blocked-without-relation#2 action-with-block#2 closed-milestone#9"
	if strings.Join(order, " ") != want {
		t.Errorf("order = %v, want %s", order, want)
	}
}

func TestEmptyLabelNameNeverPresent(t *testing.T) {
	l := repoconfig.Labels{}
	res := Check(Input{Repo: testRepo, Issues: []Issue{{Number: 1, Labels: []string{""}}}}, l)
	if len(res.Findings) != 0 {
		t.Fatalf("empty label name must not count as present: %+v", res.Findings)
	}
}

func TestUnmeasuredGivesUncheckedNotFindings(t *testing.T) {
	in := Input{Repo: testRepo, OpenRunIssues: map[int]bool{},
		Issues: []Issue{{Number: 7, Labels: []string{lblWait}}},
		Unmeasured: map[string]string{
			"wait-cycle":               "gitlab: niet leesbaar",
			"blocked-without-relation": "gitlab: niet leesbaar",
			"unknown-rule":             "reden",
		}}
	res := Check(in, testLabels)
	if len(res.Findings) != 0 {
		t.Fatalf("unmeasured rule must not give findings: %+v", res.Findings)
	}
	want := []Unchecked{
		{Repo: testRepo, Rule: "blocked-without-relation", Reason: "gitlab: niet leesbaar"},
		{Repo: testRepo, Rule: "unknown-rule", Reason: "reden"},
		{Repo: testRepo, Rule: "wait-cycle", Reason: "gitlab: niet leesbaar"},
	}
	if !slices.Equal(res.Unchecked, want) {
		t.Fatalf("unchecked = %+v, want %+v", res.Unchecked, want)
	}
}

// `lighthouse state label` takes a key (issuestate.Keys), never a configured label name.
func TestActionWithBlockFixNamesKeyNotLabel(t *testing.T) {
	const wait, ext, action = "wacht-issue", "wacht-extern", "actie"
	const toIssue = "lighthouse state label 7 blocked_issue"
	l := repoconfig.Labels{BlockedIssue: wait, BlockedExternal: ext, NeedsAction: action}
	tests := []struct {
		labels []string
		want   string
	}{
		{[]string{action, ext}, "lighthouse state label 7 blocked_external"},
		{[]string{action, wait}, toIssue},
		{[]string{action, wait, ext}, toIssue},
	}
	for _, tc := range tests {
		res := Check(Input{Repo: testRepo, OpenRunIssues: map[int]bool{}, Issues: []Issue{{Number: 7, Labels: tc.labels}}}, l)
		if f := findingOf(res, keyActionWithBlock); f == nil || f.Fix != tc.want {
			t.Errorf("labels %v: finding %+v, want Fix %q", tc.labels, f, tc.want)
		}
	}
}

func findingOf(res Result, rule string) *Finding {
	for i := range res.Findings {
		if res.Findings[i].Rule == rule {
			return &res.Findings[i]
		}
	}
	return nil
}

// Without known blockers (off the board, GitLab) two-wait-labels cannot tell which label goes:
// the finding stays, the fix is empty.
func TestTwoWaitLabelsUnknownBlockersNoFix(t *testing.T) {
	is := Issue{Number: 7, Labels: []string{lblWait, lblExt}}
	tests := []struct {
		name string
		in   Input
	}{
		{"off board", Input{OffBoard: []int{7}}},
		{"gitlab", Input{Unmeasured: map[string]string{keyBlockedWithoutRelation: reasonGitLab, keyBlockedLapsed: reasonGitLab,
			keyRelationWithoutLabel: reasonGitLab, keyWaitCycle: reasonGitLab}}},
	}
	for _, tc := range tests {
		tc.in.Repo, tc.in.OpenRunIssues, tc.in.Issues = testRepo, map[int]bool{}, []Issue{is}
		if f := findingOf(Check(tc.in, testLabels), keyTwoWaitLabels); f == nil || f.Fix != "" {
			t.Errorf("%s: finding %+v, want one with an empty Fix", tc.name, f)
		}
	}
}

// Every key in boardRules, runRules and blockerRules names a rule: a typo would silently skip it.
func TestRuleSetsNameRules(t *testing.T) {
	known := map[string]bool{}
	for _, r := range rules {
		known[r.key] = true
	}
	var keys []string
	for k := range boardRules {
		keys = append(keys, k)
	}
	for _, k := range slices.Concat(keys, runRules, blockerRules) {
		if !known[k] {
			t.Errorf("rule set names %q, which is no rule", k)
		}
	}
}
