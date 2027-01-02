package dispatch

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/decision"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	autoNum       = 41
	autoMoved     = "fed9876cba"
	autoDepRef    = "dependabot/go/x"
	autoRelRef    = "release-bot/v1.2.0"
	autoSchedRef  = "scheduled/reflect-1"
	autoCIBot     = "ci-bot"
	autoOperator  = "lh-bot"
	autoHuman     = "owner"
	autoPRURL     = "https://github.com/o/r/pull/41"
	autoQURL      = "https://github.com/o/r/pull/41#issuecomment-1"
	autoQuestionK = KindAutoPRQuestion
)

// autoGreen is automatic PR #41 on ref by author: open, no draft, mergeable and green on autoHead.
func autoGreen(author, ref string) forge.PR {
	return forge.PR{Number: autoNum, State: "OPEN", Mergeable: "MERGEABLE", Checks: "SUCCESS", HeadSHA: autoHead,
		HeadRef: ref, Author: author, URL: autoPRURL}
}

// autoInput is a repo whose only work is automatic PR pr, with the merge-auto deciders per kind and
// the PR's trusted comments.
func autoInput(pr forge.PR, deciders map[decision.PRKind]decision.DeciderKind, comments ...Comment) Input {
	snap := Snapshot{Repo: applyRepo, TokenLogin: autoOperator, AutoPRs: []forge.PR{pr}}
	if len(comments) > 0 {
		snap.AutoPRComments = map[int][]Comment{autoNum: comments}
	}
	return Input{Now: applyNow, Repos: []RepoInput{{Snapshot: snap, Language: "nl", DefaultBranch: "main",
		AutoDeciders: deciders, Bots: decision.BotIdentities{CIBot: autoCIBot, Operator: autoOperator}}}}
}

// autoKind is the deciders map that sets only kind to decider.
func autoKind(kind decision.PRKind, decider decision.DeciderKind) map[decision.PRKind]decision.DeciderKind {
	return map[decision.PRKind]decision.DeciderKind{kind: decider}
}

// autoQuestion is the tick's merge-auto Question about #41 on head, as comment 1.
func autoQuestion(head string) Comment {
	q := Action{Decision: &decision.Decision{Point: decision.PointMergeAuto}, PR: autoNum, HeadSHA: head, Language: "nl"}
	return Comment{ID: 1, Author: autoOperator, URL: autoQURL, Body: renderDecisionsQuestion(q)}
}

// autoReply is a trusted human comment after the Question.
func autoReply(body string) Comment { return Comment{ID: 2, Author: autoHuman, Body: body} }

// autoHumanYes is the Decision a human yes to the Question on head carries.
func autoHumanYes(head, answer string) decision.Decision {
	return decision.Decision{Point: decision.PointMergeAuto, Object: decision.ObjectPR(autoNum, head), Answer: answer,
		Decider: decision.KindHuman, By: autoHuman, Request: autoQURL}
}

// autoActions is what Decide plans about automatic PRs.
func autoActions(in Input) []Action {
	var out []Action
	for _, a := range Decide(in) {
		if a.Kind == KindMergeAuto || a.Kind == autoQuestionK {
			out = append(out, a)
		}
	}
	return out
}

// onlyAuto is the one automatic-PR action of in, failing the test when there is not exactly one.
func onlyAuto(t *testing.T, in Input) Action {
	t.Helper()
	got := autoActions(in)
	if len(got) != 1 {
		t.Fatalf("auto actions = %+v, want exactly one", got)
	}
	return got[0]
}

// noAuto fails the test when Decide plans any action at all for in (a repo without issues).
func noAuto(t *testing.T, what string, in Input) {
	t.Helper()
	if got := Decide(in); len(got) != 0 {
		t.Errorf("%s: got %q, want nothing", what, summary(got))
	}
}

// Without a [decisions.merge-auto.<kind>] for the PR's kind tick merges no automatic PR and asks
// nothing, even under a trusted yes: the setting read after the fetch is the gate, not the list the
// precheck collected. Red when a kind without an entry defaults to a Question or a merge.
func TestAutoPRNoSettingNoMerge(t *testing.T) {
	t.Parallel()
	pr := autoGreen(autoDepBot, autoDepRef)
	noAuto(t, "no deciders", autoInput(pr, nil))
	noAuto(t, "no deciders, answered yes", autoInput(pr, nil, autoQuestion(autoHead), autoReply("ja")))
	noAuto(t, "only release set", autoInput(pr, autoKind(decision.KindRelease, decision.KindRule)))
}

// With decider human tick asks the merge-auto Question on the head it saw, waits while it is open,
// and after a trusted yes plans KindMergeAuto on exactly that head; apply merges that head, posts
// the Decision on the PR and stores it, after which the head is spent. Red when the Question or
// the merge loses its head, the yes is not read, or a stored decision is asked again.
func TestAutoPRHumanAsksThenMergesOnSeenHead(t *testing.T) {
	t.Parallel()
	pr := autoGreen(autoDepBot, autoDepRef)
	human := autoKind(decision.KindDependabot, decision.KindHuman)
	q := onlyAuto(t, autoInput(pr, human))
	wantQ := autoView{autoQuestionK, autoNum, autoHead, autoDepRef, decision.KindDependabot, decision.Decision{
		Point: decision.PointMergeAuto, Object: decision.ObjectPR(autoNum, autoHead), Decider: decision.KindHuman}}
	if viewOf(q) != wantQ {
		t.Fatalf("question = %+v, want the merge-auto Question %+v", viewOf(q), wantQ)
	}
	noAuto(t, "open Question", autoInput(pr, human, autoQuestion(autoHead)))
	noAuto(t, "unreadable reply", autoInput(pr, human, autoQuestion(autoHead), autoReply("misschien")))

	in := autoInput(pr, human, autoQuestion(autoHead), autoReply("ja"))
	m := onlyAuto(t, in)
	if want := (autoView{KindMergeAuto, autoNum, autoHead, autoDepRef, decision.KindDependabot,
		autoHumanYes(autoHead, decision.AnswerYes)}); viewOf(m) != want {
		t.Fatalf("merge = %+v, want %+v", viewOf(m), want)
	}
	h, af, _ := applyAuto(t, autoHead, m)
	if !reflect.DeepEqual(af.merges, []string{"41 " + autoHead}) || len(af.changeBodies) != 1 {
		t.Errorf("merges = %q, posts = %q; want the merge of 41 on the seen head after one Decision", af.merges, af.changeBodies)
	}
	stored, ok := storedAt(t, h)
	if !ok || stored.Decision != *m.Decision || stored.Kind != string(decision.KindDependabot) {
		t.Fatalf("pr_decisions = %+v, %v; want the yes of kind dependabot", stored, ok)
	}
	in.Repos[0].PRDecisions = map[PRKey]store.PRDecision{{PR: autoNum, Head: autoHead}: stored}
	noAuto(t, "stored decision on this head", in)
}

// A yes to an older head does not hold: the PR moved, so tick asks again on the new head and
// merges nothing; and apply, which measures the head right before the merge, refuses a merge
// whose head moved since Decide. Red when the answer's head is not compared with the head now, or
// apply merges (or posts) without measuring.
func TestAutoPRHeadMovedNewDecision(t *testing.T) {
	t.Parallel()
	pr := autoGreen(autoDepBot, autoDepRef)
	pr.HeadSHA = autoMoved
	a := onlyAuto(t, autoInput(pr, autoKind(decision.KindDependabot, decision.KindHuman), autoQuestion(autoHead), autoReply("ja")))
	if a.Kind != autoQuestionK || a.HeadSHA != autoMoved || a.Decision.Object != decision.ObjectPR(autoNum, autoMoved) {
		t.Fatalf("got %+v, want a new Question on %s", a, autoMoved)
	}

	m := Action{Kind: KindMergeAuto, Repo: applyRepo, PR: autoNum, HeadSHA: autoHead, Branch: autoDepRef, Language: "nl",
		AutoKind: decision.KindDependabot, Decision: new(autoHumanYes(autoHead, decision.AnswerYes))}
	h, af, res := applyAuto(t, autoMoved, m)
	if len(af.merges) != 0 || len(af.changeBodies) != 0 || len(res.Deferred) != 1 {
		t.Errorf("merges %q, posts %q, deferred %q; want nothing but one deferral", af.merges, af.changeBodies, res.Deferred)
	}
	if _, ok := storedAt(t, h); ok {
		t.Error("a decision was stored for a head that moved")
	}
}

// A PR from a fork never reaches the decision point, whatever its author, branch and settings.
// Red when the fork check is dropped from the classification.
func TestAutoPRForkNeverDecided(t *testing.T) {
	t.Parallel()
	pr := autoGreen(autoDepBot, autoDepRef)
	pr.CrossRepo = true
	for _, d := range []decision.DeciderKind{decision.KindRule, decision.KindHuman} {
		noAuto(t, "fork "+string(d), autoInput(pr, autoKind(decision.KindDependabot, d), autoQuestion(autoHead), autoReply("ja")))
	}
}

// With decider rule a release PR that is green on the measured head merges on that head with a
// rule yes; red, pending or unmeasured on [merge] ordered_paths, it does not. Red when the rule
// skips the green check or the order gate, or carries another decider.
func TestAutoPRRuleMergesGreenRelease(t *testing.T) {
	t.Parallel()
	pr := autoGreen(autoCIBot, autoRelRef)
	rule := autoKind(decision.KindRelease, decision.KindRule)
	m := onlyAuto(t, autoInput(pr, rule))
	want := decision.Decision{Point: decision.PointMergeAuto, Object: decision.ObjectPR(autoNum, autoHead),
		Answer: decision.AnswerYes, Decider: decision.KindRule}
	if m.Kind != KindMergeAuto || m.HeadSHA != autoHead || m.AutoKind != decision.KindRelease || m.Decision == nil || *m.Decision != want {
		t.Fatalf("got %+v, want the rule merge %+v", m, want)
	}
	for name, change := range map[string]func(*forge.PR){
		"red":       func(p *forge.PR) { p.Checks = "FAILURE" },
		"pending":   func(p *forge.PR) { p.Checks = "PENDING" },
		"conflict":  func(p *forge.PR) { p.Mergeable = "CONFLICTING" },
		"unordered": func(p *forge.PR) { p.OrderUnknown = true },
		"roborev":   func(p *forge.PR) { p.Roborev = forge.RoborevOpen },
	} {
		p := pr
		change(&p)
		noAuto(t, name, autoInput(p, rule))
	}
}

// A PR of a scheduled run is never merge-auto: here the run closed failed because its branch
// changed after the push, and the PR still stands under the operator's name on that branch; nor
// is a PR the open scheduled run still holds. Red when Decide trusts the collected list alone.
func TestAutoPRScheduledRunPRNotDecided(t *testing.T) {
	t.Parallel()
	pr := autoGreen(autoOperator, autoSchedRef)
	rule := autoKind(decision.KindScheduled, decision.KindRule)
	in := autoInput(pr, rule)
	in.Repos[0].History = []runs.Row{{ID: 3, Schedule: "reflect", Branch: autoSchedRef, Outcome: runs.Failed,
		Reason: "branch changed after push"}}
	noAuto(t, "closed scheduled run", in)

	in = autoInput(pr, rule)
	in.Repos[0].Snapshot.ScheduledPRs = map[string][]forge.PR{autoSchedRef: {pr}}
	for _, a := range Decide(in) {
		if a.Kind == KindMergeAuto || a.Kind == autoQuestionK {
			t.Errorf("PR of an open scheduled run: %+v, want no merge-auto", a)
		}
	}
}

// A PR that widens [decisions] goes to a human even when its kind's decider is rule, and merges
// after a human yes on its head; a widening the tick could not measure waits. Red when the rule
// merges a widening PR.
func TestAutoPRWideningAsksHuman(t *testing.T) {
	t.Parallel()
	pr := autoGreen(autoDepBot, autoDepRef)
	pr.WidensDecisions = true
	rule := autoKind(decision.KindDependabot, decision.KindRule)
	if a := onlyAuto(t, autoInput(pr, rule)); a.Kind != autoQuestionK || a.Decision.Decider != decision.KindHuman {
		t.Fatalf("got %+v, want the human Question", a)
	}
	m := onlyAuto(t, autoInput(pr, rule, autoQuestion(autoHead), autoReply("ja")))
	if m.Kind != KindMergeAuto || m.Decision.Decider != decision.KindHuman || m.Decision.By != autoHuman {
		t.Errorf("got %+v, want the merge on the human yes", m)
	}
	unknown := autoGreen(autoDepBot, autoDepRef)
	unknown.WideningUnknown = true
	noAuto(t, "widening unknown", autoInput(unknown, rule))
}

// While [decisions] cannot be read nothing is decided about an automatic PR: no rule merge, no
// Question, no merge on a human yes. Red when the auto path ignores DecisionsErr.
func TestAutoPRDecisionsDownPlansNothing(t *testing.T) {
	t.Parallel()
	pr := autoGreen(autoDepBot, autoDepRef)
	for _, d := range []decision.DeciderKind{decision.KindRule, decision.KindHuman} {
		for _, in := range []Input{autoInput(pr, autoKind(decision.KindDependabot, d)),
			autoInput(pr, autoKind(decision.KindDependabot, d), autoQuestion(autoHead), autoReply("ja"))} {
			in.Repos[0].DecisionsErr = "decisions: origin/main does not resolve"
			noAuto(t, "decisions down "+string(d), in)
		}
	}
}

// The Decision apply posts on the PR is the #417 comment: it parses back with point merge-auto and
// object pr:<n>@<head>, and the same record lands in pr_decisions under the PR's kind. Red when
// the comment goes to the issue endpoint, or renders another point or object.
func TestAutoPRDecisionCommentFormat(t *testing.T) {
	t.Parallel()
	m := onlyAuto(t, autoInput(autoGreen(autoCIBot, autoRelRef), autoKind(decision.KindRelease, decision.KindRule)))
	h, af, _ := applyAuto(t, autoHead, m)
	if len(af.changeBodies) != 1 || len(af.bodies) != 0 {
		t.Fatalf("PR posts %q, issue posts %q; want one Decision on the PR", af.changeBodies, af.bodies)
	}
	d := parsedDecision(t, af.changeBodies[0])
	want := decision.Decision{Point: decision.PointMergeAuto, Object: "pr:41@" + autoHead, Answer: decision.AnswerYes,
		Decider: decision.KindRule}
	if d != want {
		t.Errorf("comment %q parses to %+v, want %+v", af.changeBodies[0], d, want)
	}
	if stored, ok := storedAt(t, h); !ok || stored.Point != decision.PointMergeAuto || stored.Kind != string(decision.KindRelease) || stored.Decision != d {
		t.Errorf("pr_decisions = %+v, %v; want %+v of kind release", stored, ok, d)
	}
}

// A human no records the no on that head (Decision on the PR, pr_decisions) and merges nothing; no
// fix-pr run starts for a PR that is not the tick's. Red when a no merges or is asked again.
func TestAutoPRHumanNoRecordsOnly(t *testing.T) {
	t.Parallel()
	in := autoInput(autoGreen(autoDepBot, autoDepRef), autoKind(decision.KindDependabot, decision.KindHuman),
		autoQuestion(autoHead), autoReply("nee"))
	m := onlyAuto(t, in)
	if want := autoHumanYes(autoHead, decision.AnswerNo); m.Kind != KindMergeAuto || m.Decision == nil || *m.Decision != want {
		t.Fatalf("got %+v, want the record of the no %+v", m, want)
	}
	h, af, _ := applyAuto(t, autoHead, m)
	if len(af.merges) != 0 || len(af.changeBodies) != 1 {
		t.Errorf("merges %q, posts %q; want the Decision only", af.merges, af.changeBodies)
	}
	if _, ok := storedAt(t, h); !ok {
		t.Error("the no was not stored")
	}
}

// The Question apply posts goes on the PR, and Decide finds it again as the tick's own open
// Question on that head. Red when the Question goes to the issue endpoint or loses its head.
func TestAutoPRQuestionPostedOnPR(t *testing.T) {
	t.Parallel()
	q := onlyAuto(t, autoInput(autoGreen(autoDepBot, autoDepRef), autoKind(decision.KindDependabot, decision.KindHuman)))
	_, af, _ := applyAuto(t, autoHead, q)
	if len(af.changeBodies) != 1 || len(af.bodies) != 0 {
		t.Fatalf("PR posts %q, issue posts %q; want the Question on the PR", af.changeBodies, af.bodies)
	}
	posted := Comment{ID: 1, Author: autoOperator, Body: af.changeBodies[0]}
	noAuto(t, "posted Question", autoInput(autoGreen(autoDepBot, autoDepRef), autoKind(decision.KindDependabot, decision.KindHuman), posted))
}

// autoForge is the apply fake with the PR endpoints merge-auto uses: BranchPRs gives PR #41 at
// head, CreateChangeComment records the body posted on the PR.
type autoForge struct {
	*fakeForge
	head         string
	changeBodies []string
}

func (f *autoForge) BranchPRs(_ context.Context, branch string) ([]forge.PR, error) {
	f.log.add("BranchPRs")
	return []forge.PR{{Number: autoNum, State: "OPEN", HeadSHA: f.head, HeadRef: branch}}, nil
}

func (f *autoForge) CreateChangeComment(_ context.Context, _ int, body string) (protocol.Comment, error) {
	f.log.add("CreateChangeComment")
	f.changeBodies = append(f.changeBodies, body)
	return protocol.Comment{ID: 900, Body: body}, nil
}

// newAutoHarness is the apply harness whose forge holds PR #41 at head.
func newAutoHarness(t *testing.T, head string) (*harness, *autoForge) {
	t.Helper()
	h := newHarness(t)
	af := &autoForge{fakeForge: h.poster(applyRepo), head: head}
	h.env.Forge = func(string) forge.Forge { return af }
	return h, af
}

// applyAuto applies a on a harness whose forge holds PR #41 at head.
func applyAuto(t *testing.T, head string, a Action) (*harness, *autoForge, Result) {
	t.Helper()
	h, af := newAutoHarness(t, head)
	res, err := Apply(context.Background(), h.env, []Action{a})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	return h, af, res
}

// storedAt is the pr_decisions row of #41 at autoHead; ok false without one.
func storedAt(t *testing.T, h *harness) (store.PRDecision, bool) {
	t.Helper()
	d, ok, err := store.GetPRDecision(context.Background(), h.db, applyRepo, autoNum, autoHead)
	if err != nil {
		t.Fatal(err)
	}
	return d, ok
}

// parsedDecision is the record of the 🤖 Decision comment body, failing the test when it is none.
func parsedDecision(t *testing.T, body string) decision.Decision {
	t.Helper()
	h, ok := protocol.ParseHeader(body)
	d, parsed := decision.ParseComment(h)
	if !ok || !parsed {
		t.Fatalf("comment %q is no Decision", body)
	}
	return d
}

// autoView is the part of an automatic-PR action the tests compare.
type autoView struct {
	Kind     Kind
	PR       int
	Head     string
	Branch   string
	AutoKind decision.PRKind
	Decision decision.Decision
}

// viewOf is the autoView of a.
func viewOf(a Action) autoView {
	v := autoView{Kind: a.Kind, PR: a.PR, Head: a.HeadSHA, Branch: a.Branch, AutoKind: a.AutoKind}
	if a.Decision != nil {
		v.Decision = *a.Decision
	}
	return v
}

// autoRuleYes is the KindMergeAuto Decide plans for a green release PR under decider rule.
func autoRuleYes(t *testing.T) Action {
	t.Helper()
	return onlyAuto(t, autoInput(autoGreen(autoCIBot, autoRelRef), autoKind(decision.KindRelease, decision.KindRule)))
}

// applyAutoErr is applyAuto with MergePR failing with mergeErr; the Apply error is returned, not fatal.
func applyAutoErr(t *testing.T, h *harness, af *autoForge, a Action, mergeErr error) (Result, error) {
	t.Helper()
	af.mergeErr = mergeErr
	return Apply(context.Background(), h.env, []Action{a})
}

// A yes whose merge fails transiently posts and stores nothing, so the next tick plans it again
// and its merge posts the Decision once. Red when the Decision is posted or the head spent before
// the merge went through.
func TestAutoPRYesTransientMergeErrorRetries(t *testing.T) {
	t.Parallel()
	m := autoRuleYes(t)
	h, af := newAutoHarness(t, autoHead)
	if _, err := applyAutoErr(t, h, af, m, errors.New("status 502")); err == nil || !strings.Contains(err.Error(), "merge: status 502") {
		t.Fatalf("Apply: %v, want the merge error", err)
	}
	if _, ok := storedAt(t, h); ok || len(af.changeBodies) != 0 {
		t.Fatalf("after a 502: stored %v, posts %q; want neither", ok, af.changeBodies)
	}
	if _, err := applyAutoErr(t, h, af, autoRuleYes(t), nil); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if _, ok := storedAt(t, h); !ok || len(af.changeBodies) != 1 || len(af.merges) != 2 {
		t.Errorf("after the retry: stored %v, posts %q, merges %q; want one Decision after the second merge", ok, af.changeBodies, af.merges)
	}
}

// A yes whose merge the forge reports as moved (head or base) is a deferral that names both and
// spends nothing. Red when ErrHeadMoved spends the head or says only "head moved".
func TestAutoPRYesHeadMovedOnMergeRetries(t *testing.T) {
	t.Parallel()
	h, af := newAutoHarness(t, autoHead)
	res, err := applyAutoErr(t, h, af, autoRuleYes(t), forge.ErrHeadMoved)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if want := []string{"o/r PR #41: merge-auto of PR #41 skipped: head or base moved"}; !reflect.DeepEqual(res.Deferred, want) {
		t.Errorf("Deferred = %q, want %q", res.Deferred, want)
	}
	if _, ok := storedAt(t, h); ok || len(af.changeBodies) != 0 {
		t.Errorf("stored %v, posts %q; want neither", ok, af.changeBodies)
	}
}

// A yes whose merge the forge refuses spends the head, as a refused own merge does: the Decision
// is posted and stored, and Decide plans nothing more on that head. Red when a refusal is retried.
func TestAutoPRYesMergeRefusedSpendsHead(t *testing.T) {
	t.Parallel()
	h, af := newAutoHarness(t, autoHead)
	if _, err := applyAutoErr(t, h, af, autoRuleYes(t), &forge.MergeRefused{Message: "Required status check is expected"}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	stored, ok := storedAt(t, h)
	if !ok || len(af.changeBodies) != 1 {
		t.Fatalf("stored %v, posts %q; want the Decision posted and stored", ok, af.changeBodies)
	}
	in := autoInput(autoGreen(autoCIBot, autoRelRef), autoKind(decision.KindRelease, decision.KindRule))
	in.Repos[0].PRDecisions = map[PRKey]store.PRDecision{{PR: autoNum, Head: autoHead}: stored}
	noAuto(t, "refused head", in)
}

// A human no takes no [merge] ordered_paths claim: a later PR that touches those paths still
// merges in the same tick. Red when the no goes through orderGate.
func TestAutoPRHumanNoTakesNoOrderClaim(t *testing.T) {
	t.Parallel()
	no := autoGreen(autoDepBot, autoDepRef)
	no.OrderTouch = true
	in := autoInput(no, autoKind(decision.KindDependabot, decision.KindHuman), autoQuestion(autoHead), autoReply("nee"))
	in.Repos[0].AutoDeciders[decision.KindRelease] = decision.KindRule
	rel := autoGreen(autoCIBot, autoRelRef)
	rel.Number, rel.OrderTouch = autoNum+1, true
	in.Repos[0].Snapshot.AutoPRs = append(in.Repos[0].Snapshot.AutoPRs, rel)
	got := autoActions(in)
	if len(got) != 2 || got[0].Decision.Answer != decision.AnswerNo || got[1].PR != autoNum+1 || got[1].Decision.Answer != decision.AnswerYes {
		t.Errorf("got %q, want the no of #41 and the merge of #42", summary(got))
	}
}

// A release PR takes part only through its own setting: without one, or with human, tick never
// merges it by rule (chore-merge.yml is the merger there); human only asks. Red when release
// falls back to rule, or a rule on another kind reaches the release PR.
func TestReleaseKindDefaultHuman(t *testing.T) {
	t.Parallel()
	pr := autoGreen(autoCIBot, autoRelRef)
	noAuto(t, "no setting", autoInput(pr, nil))
	noAuto(t, "rule on dependabot only", autoInput(pr, autoKind(decision.KindDependabot, decision.KindRule)))
	q := onlyAuto(t, autoInput(pr, autoKind(decision.KindRelease, decision.KindHuman)))
	if q.Kind != autoQuestionK || q.AutoKind != decision.KindRelease {
		t.Errorf("got %+v, want a Question on the release PR", q)
	}
}

// A pins PR is never merged by a rule: even a rule that slipped into the deciders (settings
// refuse it) does not exist as a path here, so a green pins PR only asks a human. Red when pins
// is treated like the other kinds.
func TestPinsKindRejectsRule(t *testing.T) {
	t.Parallel()
	pr := autoGreen(autoCIBot, "pins/refresh-1")
	q := onlyAuto(t, autoInput(pr, autoKind(decision.KindPins, decision.KindHuman)))
	if q.Kind != autoQuestionK || q.AutoKind != decision.KindPins {
		t.Errorf("got %+v, want a Question on the pins PR", q)
	}
	noAuto(t, "no setting", autoInput(pr, nil))
}

// Dependabot and scheduled PRs with rule merge when green on the measured head, and not when
// red. Red when the rule is limited to release or skips the measured-head check.
func TestDependabotRuleMergesGreen(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		kind decision.PRKind
		pr   forge.PR
	}{
		"dependabot": {decision.KindDependabot, autoGreen(autoDepBot, autoDepRef)},
		"scheduled":  {decision.KindScheduled, autoGreen(autoOperator, autoSchedRef)},
	} {
		rule := autoKind(c.kind, decision.KindRule)
		m := onlyAuto(t, autoInput(c.pr, rule))
		if m.Kind != KindMergeAuto || m.HeadSHA != autoHead || m.AutoKind != c.kind ||
			m.Decision == nil || m.Decision.Decider != decision.KindRule || m.Decision.Answer != decision.AnswerYes {
			t.Errorf("%s: got %+v, want a rule yes on %s", name, m, autoHead)
		}
		red := c.pr
		red.Checks = "FAILURE"
		noAuto(t, name+" red", autoInput(red, rule))
	}
}

// A Dependabot PR of a scoped npm package has "@" in its branch, which the tick neither measures
// for widening nor for [merge] ordered_paths: even under rule and green it is never decided, nor is
// a PR whose head is no commit SHA. Red when ready() drops the branch or SHA check.
func TestAutoPRUnmeasurableBranchNotDecided(t *testing.T) {
	t.Parallel()
	rule := autoKind(decision.KindDependabot, decision.KindRule)
	noAuto(t, "scoped npm branch", autoInput(autoGreen(autoDepBot, "dependabot/npm_and_yarn/@types/node-20.1.0"), rule))
	bad := autoGreen(autoDepBot, autoDepRef)
	bad.HeadSHA = "not-a-sha"
	noAuto(t, "head no SHA", autoInput(bad, rule))
}
