package dispatch

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	autoDepBot = "dependabot[bot]"
	autoHead   = "abc1234def"
)

// autoNode is an open, green, mergeable PR node of OpenPullNodes on ref by author.
func autoNode(n int, ref, author string, extra map[string]any) map[string]any {
	node := map[string]any{"number": n, "state": "OPEN", "mergeable": "MERGEABLE", "headRefOid": autoHead,
		"headRefName": ref, "author": author, "statusCheckRollup": map[string]any{"state": "SUCCESS"}}
	for k, v := range extra {
		node[k] = v
	}
	return node
}

// A Dependabot PR without a run is an automatic PR; the PR of an item, a PR on the branch of a
// runs row (open or closed), a draft and a fork PR are not. Red when CollectAutoPRs keeps any of
// them, or drops the Dependabot PR.
func TestPrepareCollectsAutoPRs(t *testing.T) {
	t.Parallel()
	srv, c := client(t)
	srv.OpenPullNodes = []map[string]any{
		autoNode(41, "dependabot/go/x", autoDepBot, nil),
		autoNode(42, "issue-7-x", "owner", nil),
		autoNode(43, "scheduled/reflect-1", "lh-bot", nil),
		autoNode(44, "issue-9-y", "owner", nil),
		autoNode(45, "dependabot/go/draft", autoDepBot, map[string]any{"isDraft": true}),
		autoNode(46, "dependabot/go/fork", autoDepBot, map[string]any{"isCrossRepository": true}),
	}
	pre := Pre{Repo: testRepo, Items: []Item{{Issue: 7, PRs: []forge.PR{{Number: 42, HeadRef: "issue-7-x"}}}}}
	history := []runs.Row{
		{ID: 1, Schedule: "reflect", Branch: "scheduled/reflect-1", Outcome: runs.Done},
		{ID: 2, Issue: 9, Branch: "issue-9-y", Open: true},
	}
	got, err := CollectAutoPRs(context.Background(), c, pre, history)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Number != 41 || got[0].Author != autoDepBot || got[0].Checks != "SUCCESS" {
		t.Fatalf("AutoPRs = %+v, want only the green Dependabot PR #41", got)
	}
}

// A new head or CI state of an automatic PR changes the fingerprint, so tick does not skip the
// repo; without automatic PRs the hash is as before they counted. Red when Fingerprint leaves
// Pre.AutoPRs out.
func TestFingerprintCoversAutoPR(t *testing.T) {
	t.Parallel()
	base := Pre{Repo: testRepo}
	pr := forge.PR{Number: 41, State: "OPEN", Mergeable: "MERGEABLE", HeadSHA: autoHead, Checks: "PENDING"}
	with := func(p forge.PR) string { pre := base; pre.AutoPRs = []forge.PR{p}; return Fingerprint(pre) }
	first := with(pr)
	if first == Fingerprint(base) {
		t.Error("an automatic PR does not change the fingerprint")
	}
	moved, green := pr, pr
	moved.HeadSHA, green.Checks = "fff9999", "SUCCESS"
	if with(moved) == first || with(green) == first {
		t.Error("a new head or CI state of an automatic PR keeps the fingerprint")
	}
	commented := pr
	commented.UpdatedAt = time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	if with(commented) == first {
		t.Error("a comment on an automatic PR (UpdatedAt only) keeps the fingerprint: its answer waits for the stale gather")
	}
	empty := base
	empty.AutoPRs = []forge.PR{}
	if Fingerprint(empty) != Fingerprint(base) {
		t.Error("an empty AutoPRs changes the fingerprint")
	}
}

// autoPRSnapshot completes a Pre with one green automatic PR #41 whose comments are the tick's
// merge-auto Question (by lh-bot, about #41 at autoHead) and the answers after it.
func autoPRSnapshot(t *testing.T, answers ...map[string]any) Snapshot {
	t.Helper()
	return autoPRSnapshotAsked(t, "lh-bot", 41, autoHead, answers...)
}

// autoPRSnapshotAsked is autoPRSnapshot with a merge-auto Question by asker about PR pr at head.
func autoPRSnapshotAsked(t *testing.T, asker string, pr int, head string, answers ...map[string]any) Snapshot {
	t.Helper()
	srv, c := client(t)
	srv.Roles = map[string]string{"owner": "admin", "lh-bot": "admin", "stranger": "read"}
	q := Action{Decision: &decision.Decision{Point: decision.PointMergeAuto}, PR: pr, HeadSHA: head, Language: "nl"}
	srv.Comments = map[int][]map[string]any{41: append([]map[string]any{comment(1, asker, renderDecisionsQuestion(q))}, answers...)}
	auto := forge.PR{Number: 41, State: "OPEN", Mergeable: "MERGEABLE", Checks: "SUCCESS", HeadSHA: autoHead, HeadRef: "dependabot/go/x",
		Author: autoDepBot}
	pre := Pre{Repo: testRepo, AutoPRs: []forge.PR{auto}}
	snap, err := Complete(context.Background(), c, pre, NewTrust(c, defaultAllowed), "lh-bot", &bytes.Buffer{}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// A yes of a trusted user on the merge-auto Question of a PR counts; one of a user without an
// allowed role does not, nor does one of the token login. Red when the PR comments skip the
// trust filter, or the answer route reads no PR comments.
func TestPRAnswerTrusted(t *testing.T) {
	t.Parallel()
	snap := autoPRSnapshot(t, comment(2, "stranger", "ja"), comment(3, "lh-bot", "ja"))
	if _, _, ok := AutoPRAnswer(snap, snap.AutoPRs[0]); ok {
		t.Error("an untrusted yes, or one of the token login, counts")
	}
	snap = autoPRSnapshot(t, comment(2, "stranger", "nee"), comment(3, "owner", "ja, prima"))
	d, reason, ok := AutoPRAnswer(snap, snap.AutoPRs[0])
	want := decision.Decision{Point: decision.PointMergeAuto, Object: decision.ObjectPR(41, autoHead), Answer: decision.AnswerYes,
		Decider: decision.KindHuman, By: "owner", Request: "https://github.com/o/r/issues/7#issuecomment-1"}
	if !ok || d != want || reason != "prima" {
		t.Errorf("AutoPRAnswer = %+v, %q, %v; want %+v, prima", d, reason, ok, want)
	}
}

// A trusted yes counts only under the tick's own Question about this PR on a usable head: a
// Question posted by someone else, one about another PR, or one whose head is no SHA binds no
// answer. Red when autoPRQuestion drops the author, pr or head check.
func TestPRAnswerNeedsOwnQuestionOnThisPR(t *testing.T) {
	t.Parallel()
	for _, q := range []struct {
		asker string
		pr    int
		head  string
	}{{"owner", 41, autoHead}, {"lh-bot", 99, autoHead}, {"lh-bot", 41, "not-a-sha"}} {
		snap := autoPRSnapshotAsked(t, q.asker, q.pr, q.head, comment(2, "owner", "ja"))
		if d, _, ok := AutoPRAnswer(snap, snap.AutoPRs[0]); ok {
			t.Errorf("Question %+v: answer %+v counts, want none", q, d)
		}
	}
}

// RepoInput goes to JSON (the decide input); a PR decision keyed by PR and head must survive it.
// Red when PRKey has no text form: encoding/json refuses a struct map key.
func TestPRDecisionsRoundTripJSON(t *testing.T) {
	t.Parallel()
	in := RepoInput{PRDecisions: map[PRKey]store.PRDecision{{PR: 41, Head: autoHead}: {PR: 41, Head: autoHead}}}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var back RepoInput
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if _, ok := back.PRDecisions[PRKey{PR: 41, Head: autoHead}]; !ok {
		t.Errorf("PRDecisions after JSON = %+v, want the key 41@%s", back.PRDecisions, autoHead)
	}
}
