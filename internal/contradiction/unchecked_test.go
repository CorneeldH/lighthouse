package contradiction

import (
	"slices"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

const gitlabReason = "gitlab: blocker-relaties niet betrouwbaar leesbaar (Free geeft een lege lijst)"

var blockerRuleKeys = []string{"blocked-without-relation", "blocked-lapsed", "relation-without-label", "wait-cycle"}

func gitlabInput() Input {
	un := map[string]string{}
	for _, k := range blockerRuleKeys {
		un[k] = gitlabReason
	}
	return Input{
		Repo: testRepo, OpenRunIssues: map[int]bool{}, Unmeasured: un,
		Issues: []Issue{
			{Number: 1, Labels: []string{lblWait}},
			{Number: 2, Blockers: []forge.Blocker{open(3)}},
			{Number: 3, MilestoneState: "closed"},
		},
	}
}

func findingRules(res Result) []string {
	var out []string
	for _, f := range res.Findings {
		out = append(out, f.Rule)
	}
	return out
}

func TestUncheckedGitlabBlockerRules(t *testing.T) {
	res := Check(gitlabInput(), testLabels)
	if got := findingRules(res); !slices.Equal(got, []string{"closed-milestone"}) {
		t.Fatalf("findings = %v, want only closed-milestone", got)
	}
	var keys []string
	for _, u := range res.Unchecked {
		keys = append(keys, u.Rule)
		if u.Repo != testRepo || u.Reason != gitlabReason {
			t.Errorf("bad unchecked %+v", u)
		}
	}
	want := []string{"blocked-lapsed", "blocked-without-relation", "relation-without-label", "wait-cycle"}
	if !slices.Equal(keys, want) {
		t.Fatalf("unchecked keys = %v, want %v", keys, want)
	}
}

func TestUncheckedOnlyKeepsFindingsEmpty(t *testing.T) {
	in := Input{Repo: testRepo, OpenRunIssues: map[int]bool{}, OffBoard: []int{5}, Issues: []Issue{{Number: 5}}}
	res := Check(in, testLabels)
	if res.Findings == nil || len(res.Findings) != 0 {
		t.Fatalf("Findings = %#v, want empty non-nil", res.Findings)
	}
	if len(res.Unchecked) != 1 {
		t.Fatalf("unchecked = %+v", res.Unchecked)
	}
}

func TestOffBoardOneUncheckedPerRepo(t *testing.T) {
	in := Input{Repo: testRepo, OpenRunIssues: map[int]bool{}, OffBoard: []int{9, 4, 6},
		Issues: []Issue{{Number: 4}, {Number: 6}, {Number: 9}}}
	res := Check(in, testLabels)
	want := []Unchecked{{Repo: testRepo, Rule: RuleOffBoard, Reason: "3 open issues staan niet op het board: 4, 6, 9"}}
	if !slices.Equal(res.Unchecked, want) {
		t.Fatalf("unchecked = %+v, want %+v", res.Unchecked, want)
	}
}

func TestOffBoardSkipsBoardRulesOnly(t *testing.T) {
	in := Input{Repo: testRepo, OpenRunIssues: map[int]bool{}, OffBoard: []int{1, 2},
		Issues: []Issue{
			// Off the board: no Status and no Blockers are known, so these would be false alarms.
			{Number: 1, Labels: []string{lblWait}},
			{Number: 2, Labels: []string{lblAction, lblWait, lblExt}, MilestoneState: "closed"},
			// On the board: every rule still measures.
			{Number: 3, Labels: []string{lblWait}},
		}}
	res := Check(in, testLabels)
	var got []string
	for _, f := range res.Findings {
		got = append(got, f.Rule+"#"+string(rune('0'+f.Issue)))
	}
	want := []string{
		"two-wait-labels#2", "action-with-block#2", "closed-milestone#2",
		"blocked-without-relation#3",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("findings = %v, want %v", got, want)
	}
}
