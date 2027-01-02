package dispatch

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/scheduled/dependabotrepair"
)

const dependabotRef = "dependabot/go_modules/x-1.2"

// repairBody is an issue body whose line 1 is the repair marker of PR 7 on abc123 and ref.
func repairBody(ref string) string {
	m := dependabotrepair.Marker{Kind: dependabotrepair.Name, Version: 1, PR: 7, SHA: "abc123", Ref: ref}
	return m.String() + "\n\nRepareer alleen wat de bump brak.\n"
}

// repairCtx is the issueCtx of repair issue 7 with the label, a marker on ref and history.
func repairCtx(ref string, history ...runs.Row) issueCtx {
	return issueCtx{
		repo: RepoInput{Language: "nl", History: history},
		it: Item{Issue: 7, Title: "Dependabot-PR #7 is rood", State: "OPEN", Status: statusController,
			Labels: []string{"bug", dependabotrepair.Label}, Body: repairBody(ref)},
		base: Action{Repo: "o/r", Issue: 7, Language: "nl"},
		now:  time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC),
	}
}

func TestDependabotStartStartsFixPROnHeadBranch(t *testing.T) {
	p, ok := repairCtx(dependabotRef).dependabotStart()
	if !ok {
		t.Fatal("dependabotStart did not fire")
	}
	if p.Kind != KindStart || p.Command != "/lighthouse-fix-pr 7" || p.Branch != dependabotRef ||
		p.TriggerKey != "fixpr:7:abc123" || p.Trigger != triggerFixPR {
		t.Errorf("start = %+v, want the fix-pr start of PR 7 on %s", p.Action, dependabotRef)
	}
	if p.Reason != "reason_pr_red" || p.Cause != "reason_pr_red" {
		t.Errorf("reason, cause = %q, %q; want reason_pr_red (PR rood)", p.Reason, p.Cause)
	}
	if p.holdsSlot {
		t.Error("holdsSlot = true, want a new slot for a new start")
	}
}

func TestDependabotStartFiresOnce(t *testing.T) {
	withComment := repairCtx(dependabotRef)
	withComment.hs = []parsed{{Header: protocol.Header{Kind: protocol.KindStarted}}}
	tests := map[string]issueCtx{
		"protocol comment": withComment,
		"spent key":        repairCtx(dependabotRef, runs.Row{ID: 1, Issue: 7, TriggerKey: "fixpr:7:abc123"}),
		"open run":         repairCtx(dependabotRef, runs.Row{ID: 2, Issue: 7, TriggerKey: "other", Open: true}),
	}
	for name, c := range tests {
		t.Run(name, func(t *testing.T) {
			if p, ok := c.dependabotStart(); ok {
				t.Errorf("dependabotStart fired: %+v", p.Action)
			}
		})
	}
}

func TestDependabotStartFallsThroughOnBadMarker(t *testing.T) {
	noRef := repairCtx(dependabotRef)
	noRef.it.Body = `<!-- lighthouse: {"kind":"dependabot-repair","version":1,"pr":7,"sha":"abc123"} -->`
	tests := map[string]issueCtx{
		"no ref":                 noRef,
		"ref with ..":            repairCtx("../x"),
		"not dependabot":         repairCtx("issue-7-x"),
		"dependabot ref with ..": repairCtx("dependabot/../x"),
		"dependabot ref, space":  repairCtx("dependabot/a b"),
	}
	for name, c := range tests {
		t.Run(name, func(t *testing.T) {
			if p, ok := c.dependabotStart(); ok {
				t.Fatalf("dependabotStart fired: %+v", p.Action)
			}
			p, ok := c.newIssue()
			if !ok || p.Command != "/lighthouse-start-issue 7" {
				t.Errorf("newIssue = %+v, %v; want /lighthouse-start-issue 7", p.Action, ok)
			}
		})
	}
}

func TestDependabotStartPromptCarriesBoundary(t *testing.T) {
	boundary := dependabotBoundary("nl")
	if boundary == "" || strings.Contains(boundary, "\n") {
		t.Fatalf("dependabotBoundary = %q, want one line", boundary)
	}
	fix := &fixPRStart{pr: forge.PR{Number: 7, HeadRef: dependabotRef}, key: "fixpr:7:def456", reason: "reason_pr_red"}
	plain := repairCtx(dependabotRef)
	plain.it.Labels = []string{"bug"}

	start, _ := repairCtx(dependabotRef).dependabotStart()
	tests := []struct {
		name   string
		prompt string
		want   bool
	}{
		{"start", start.Prompt, true},
		{"rule 13 restart", repairCtx(dependabotRef).fixPRStartPlanned(fix, runs.Row{}).Prompt, true},
		{"rule 13 restart without label", plain.fixPRStartPlanned(fix, runs.Row{}).Prompt, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := strings.Contains(tt.prompt, boundary); got != tt.want {
				t.Errorf("prompt carries boundary = %v, want %v:\n%s", got, tt.want, tt.prompt)
			}
			if lines := strings.Split(tt.prompt, "\n"); !strings.HasPrefix(lines[len(lines)-1], "(issue #7, controller-run)") {
				t.Errorf("last line = %q, want the controller-run suffix", lines[len(lines)-1])
			}
			if tt.want && !strings.Contains(tt.prompt, boundary+"\n(issue #7, controller-run)") {
				t.Errorf("boundary not right before the controller-run line:\n%s", tt.prompt)
			}
		})
	}
}

func TestNewIssueSkipsClaimedDependabotIssue(t *testing.T) {
	c := repairCtx(dependabotRef, runs.Row{ID: 1, Issue: 7, TriggerKey: "fixpr:7:abc123"})
	if p, ok := c.newIssue(); ok {
		t.Errorf("newIssue = %+v, want nothing for a claimed repair issue", p.Action)
	}
}

func TestCloseCheckSkipsDependabotRepairIssue(t *testing.T) {
	started := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	ctx := func(labels ...string) issueCtx {
		c := repairCtx(dependabotRef)
		c.it.Labels = labels
		c.it.PRs = []forge.PR{{Number: 7, State: "MERGED", HeadRef: dependabotRef, MergedAt: started.Add(time.Hour)}}
		c.hs = []parsed{{Header: protocol.Header{Kind: protocol.KindStarted}, Time: started}}
		return c
	}
	if p, ok := ctx(dependabotrepair.Label).closeCheck(); ok {
		t.Errorf("closeCheck = %+v, want nothing for a repair issue", p.Action)
	}
	if _, ok := ctx("bug").closeCheck(); !ok {
		t.Error("closeCheck did not fire without the label")
	}
}

// issueFake is a forge whose Issue returns body by author (the token login when empty) or err,
// counting the calls.
type issueFake struct {
	forge.Forge
	body   string
	author string
	err    error
	calls  int
}

const fakeTokenLogin = "lighthouse-bot"

func (f *issueFake) Issue(_ context.Context, number int) (forge.Issue, error) {
	f.calls++
	return forge.Issue{Number: number, Body: f.body, Author: cmp.Or(f.author, fakeTokenLogin)}, f.err
}

func TestPrepareItemFillsBodyOnlyWithLabel(t *testing.T) {
	prepare := func(f *issueFake, labels ...string) (Item, error) {
		bi := forge.BoardItem{Repo: "o/r", Issue: 7, IssueState: "OPEN", Labels: labels}
		probe := ToDoProbe{TokenLogin: func() (string, error) { return fakeTokenLogin, nil }}
		it, _, err := prepareItem(context.Background(), f, repoconfig.Repo{Slug: "o/r"}, bi, statusController,
			nil, nil, nil, probe)
		return it, err
	}
	f := &issueFake{body: repairBody(dependabotRef)}
	it, err := prepare(f, dependabotrepair.Label)
	if err != nil || it.Body != f.body {
		t.Errorf("with label: Body = %q, err = %v; want the issue body", it.Body, err)
	}
	f = &issueFake{body: "x"}
	it, err = prepare(f, "bug")
	if err != nil || it.Body != "" || f.calls != 0 {
		t.Errorf("without label: Body = %q, calls = %d, err = %v; want no Issue call", it.Body, f.calls, err)
	}
	f = &issueFake{err: errors.New("boom")}
	if _, err := prepare(f, dependabotrepair.Label); err == nil {
		t.Error("forge error: err = nil, want it back")
	}
	// The job reads only issues the token login wrote (scheduled.FindDecisionIssue); the tick
	// trusts the same ones, so an issue by another author has no Body and falls to newIssue.
	f = &issueFake{body: repairBody(dependabotRef), author: "someone-else"}
	if it, err := prepare(f, dependabotrepair.Label); err != nil || it.Body != "" {
		t.Errorf("other author: Body = %q, err = %v; want no Body", it.Body, err)
	}
}

func TestMergeReadyHeldForDependabotRepairIssue(t *testing.T) {
	in := loadInput(t, "settle-green-pr-done")
	item7(&in).Labels = append(item7(&in).Labels, dependabotrepair.Label)
	got := summary(Decide(in))
	if len(got) != 1 || got[0] != "done::" {
		t.Errorf("summary = %q, want [done::] (a human merges)", got)
	}
}

// Through Decide, a fresh repair issue in Controller starts fix-pr, not start-issue: the rule sits
// in next before newIssue.
func TestDecideStartsDependabotRepair(t *testing.T) {
	in := loadInput(t, "settle-green-pr-done")
	in.Repos[0].History, in.Repos[0].Stands, in.Repos[0].Runs = nil, nil, nil
	in.Repos[0].Snapshot.OpenRuns = nil
	it := item7(&in)
	it.Comments, it.PRs = nil, nil
	it.Labels, it.Body = []string{dependabotrepair.Label}, repairBody(dependabotRef)
	got := startsOrReturns(Decide(in))
	if len(got) != 1 || got[0].Command != "/lighthouse-fix-pr 7" || got[0].Branch != dependabotRef {
		t.Errorf("actions %+v, want the fix-pr start of PR 7 on %s", got, dependabotRef)
	}
}

// A repair issue whose run ended Klaar and whose PR a human merged waits for the job's Run to
// close it: idle neither marks it nor gives it back, also at the idle limit.
func TestIdleWaitsForJobOnClaimedRepairIssue(t *testing.T) {
	ctx := func(labels ...string) issueCtx {
		c := repairCtx(dependabotRef, runs.Row{ID: 1, Issue: 7, TriggerKey: "fixpr:7:abc123", Branch: dependabotRef,
			Command: "/lighthouse-fix-pr 7", Outcome: runs.Done})
		c.it.Labels = labels
		c.it.PRs = []forge.PR{{Number: 7, State: "MERGED", HeadRef: dependabotRef, MergedAt: c.now.Add(-time.Hour)}}
		c.hs = []parsed{{Header: protocol.Header{Kind: protocol.KindDone}, Time: c.now.Add(-2 * time.Hour)}}
		c.repo.IdleTicks = map[int]int{7: idleTickLimit - 1}
		return c
	}
	if p, ok := ctx(dependabotrepair.Label).next(); ok {
		t.Errorf("next = %+v, want nothing: the job closes the issue", p.Action)
	}
	// Without the marker's claim the safety net still gives the issue back.
	if p, ok := ctx("bug").next(); !ok || p.Kind != KindReturn {
		t.Errorf("next without label = %+v, %v; want the reason_no_rule return", p.Action, ok)
	}
}

func TestDependabotBoundaryAllowsSecurityFragment(t *testing.T) {
	for language, want := range map[string]string{"nl": "changelog-fragment", "en": "changelog fragment"} {
		if b := dependabotBoundary(language); !strings.Contains(b, want) {
			t.Errorf("dependabotBoundary(%q) = %q, want it to allow the %q", language, b, want)
		}
	}
}
