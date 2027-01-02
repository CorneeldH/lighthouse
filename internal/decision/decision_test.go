package decision

import (
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/protocol"
)

const sha40 = "0123456789abcdef0123456789abcdef01234567"

// Red when Points() changes a name, question key, default, Settable, Object, Answers or Allowed,
// or lists classifier.
func TestPointsTable(t *testing.T) {
	pts := Points()
	if len(pts) != 11 {
		t.Fatalf("len(Points()) = %d, want 11", len(pts))
	}
	all := []DeciderKind{KindRule, KindAgent, KindHuman}
	want := []Point{
		{Name: PointWorkflowPush, Question: "decision_question_workflow_push", Object: ObjectSHA, Allowed: all, Settable: true},
		{Name: PointWorkflowMerge, Question: "decision_question_workflow_merge", Object: ObjectPRHead, Allowed: all, Default: KindRule, Settable: true},
		{Name: PointDecisionsChange, Question: "decision_question_decisions_change", Object: ObjectPRHead,
			Allowed: []DeciderKind{KindHuman}, Default: KindHuman},
		{Name: PointCIRerun, Question: "decision_question_ci_rerun", Object: ObjectJob,
			Allowed: []DeciderKind{KindRule, KindAgent, KindHuman}, Default: KindRule, Settable: true,
			Answers: []Answer{{ID: AnswerFlaky, Executes: true}, {ID: AnswerRed}, {ID: AnswerHuman}}},
		{Name: PointQuestion, Question: "decision_question_question", Object: ObjectQuestion,
			Allowed: []DeciderKind{KindAgent, KindHuman}, Default: KindHuman, Settable: true,
			Answers: []Answer{{ID: AnswerRecommended, Executes: true}, {ID: AnswerHuman}}},
		{Name: PointResume, Question: "decision_question_resume", Object: ObjectInvestigated,
			Allowed: []DeciderKind{KindAgent, KindHuman}, Default: KindHuman, Settable: true,
			Answers: []Answer{{ID: AnswerResume, Executes: true}, {ID: AnswerHuman}}},
		{Name: PointAdopt, Question: "decision_question_adopt", Object: ObjectCandidate,
			Allowed: []DeciderKind{KindAgent, KindHuman}, Default: KindHuman, Settable: true,
			Answers: []Answer{{ID: AnswerAdopt, Executes: true}, {ID: AnswerReject, Executes: true}, {ID: AnswerHuman}}},
		{Name: PointPermission, Question: "decision_question_permission", Object: ObjectPermission,
			Allowed: []DeciderKind{KindAgent, KindHuman}, Default: KindHuman, Settable: true,
			Answers: []Answer{{ID: AnswerAllow, Executes: true}, {ID: AnswerHuman}}},
		{Name: PointDesign, Question: "decision_question_design", Object: ObjectIssue,
			Allowed: []DeciderKind{KindAgent, KindHuman}, Default: KindHuman, Settable: true,
			Answers: []Answer{{ID: AnswerHeadless, Executes: true}, {ID: AnswerHuman}}},
		{Name: PointMerge, Question: "decision_question_merge", Object: ObjectPRHead,
			Allowed: []DeciderKind{KindRule, KindHuman}, Default: KindRule, Settable: true},
		{Name: PointMergeAuto, Question: "decision_question_merge_auto", Object: ObjectPRHead,
			Allowed: []DeciderKind{KindRule, KindHuman}, Default: KindHuman, Settable: true},
	}
	for i, w := range want {
		checkPoint(t, pts[i], w)
		if got, ok := Lookup(w.Name); !ok || got.Name != w.Name {
			t.Errorf("Lookup(%q) = %v, %v", w.Name, got, ok)
		}
	}
	if _, ok := Lookup("nope"); ok {
		t.Error("Lookup of an unknown point is ok")
	}
}

func checkPoint(t *testing.T, got, want Point) {
	t.Helper()
	if got.Name != want.Name || got.Question != want.Question || got.Default != want.Default ||
		got.Settable != want.Settable || got.Object != want.Object {
		t.Errorf("point = %+v, want %+v", got, want)
	}
	if !slices.Equal(got.Allowed, want.Allowed) || slices.Contains(got.Allowed, KindClassifier) {
		t.Errorf("%s Allowed = %v, want %v", got.Name, got.Allowed, want.Allowed)
	}
	wantAnswers := want.Answers
	if wantAnswers == nil {
		wantAnswers = []Answer{{ID: AnswerYes, Executes: true}, {ID: AnswerNo}}
	}
	if !slices.Equal(got.Answers, wantAnswers) {
		t.Errorf("%s Answers = %v, want %v", got.Name, got.Answers, wantAnswers)
	}
}

// Red when Rank changes the trust order of the deciders.
func TestRankOrder(t *testing.T) {
	for k, want := range map[DeciderKind]int{KindHuman: 0, KindAgent: 1, KindRule: 2, KindClassifier: -1} {
		if got := Rank(k); got != want {
			t.Errorf("Rank(%s) = %d, want %d", k, got, want)
		}
	}
}

// Red when ParseObjectPR accepts a number of 0, a missing head or another prefix.
func TestObjectPRRoundTrip(t *testing.T) {
	pr, head, ok := ParseObjectPR(ObjectPR(57, sha40))
	if pr != 57 || head != sha40 || !ok {
		t.Errorf("round trip = %d, %q, %v", pr, head, ok)
	}
	for _, bad := range []string{"pr:0@x", "pr:5", "sha:abc", "pr:x@y", "pr:5@"} {
		if _, _, ok := ParseObjectPR(bad); ok {
			t.Errorf("ParseObjectPR(%q) ok", bad)
		}
	}
	if ObjectSHAOf("abc") != "sha:abc" {
		t.Errorf("ObjectSHAOf = %q", ObjectSHAOf("abc"))
	}
}

// Red when Key or ParseKey changes the "decision:<point>:<object>" shape.
func TestKeyRoundTrip(t *testing.T) {
	obj := ObjectPR(57, sha40)
	key := Key(PointWorkflowMerge, obj)
	if key != "decision:workflow-merge:pr:57@"+sha40 {
		t.Fatalf("Key = %q", key)
	}
	point, object, ok := ParseKey(key)
	if point != PointWorkflowMerge || object != obj || !ok {
		t.Errorf("ParseKey = %q, %q, %v", point, object, ok)
	}
	if _, _, ok := ParseKey("merge:57:h"); ok {
		t.Error("ParseKey of a merge key is ok")
	}
}

// Red when ParseAnswer stops lowercasing, trimming punctuation, mapping ja/nee or splitting the reason.
func TestParseAnswer(t *testing.T) {
	cases := []struct {
		in, answer, reason string
		ok                 bool
	}{
		{"yes", AnswerYes, "", true},
		{"Ja.", AnswerYes, "", true},
		{" YES! ", AnswerYes, "", true},
		{"nee, de trigger is te ruim", AnswerNo, "de trigger is te ruim", true},
		{"no", AnswerNo, "", true},
		{"push", "", "", false},
		{"misschien", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		a, r, ok := ParseAnswer(c.in)
		if a != c.answer || r != c.reason || ok != c.ok {
			t.Errorf("ParseAnswer(%q) = %q, %q, %v; want %q, %q, %v", c.in, a, r, ok, c.answer, c.reason, c.ok)
		}
	}
	if _, r, _ := ParseAnswer("no\nbecause " + strings.Repeat("x", 3)); r != "because xxx" {
		t.Errorf("reason after newline = %q", r)
	}
}

// Red when ParseObjectJob loses a job name with colons or spaces, or accepts pr <= 0 or no job.
func TestParseObjectJobRoundTrip(t *testing.T) {
	for _, job := range []string{"build (ubuntu): a@b", "test"} {
		obj := ObjectJobOf(57, sha40, job)
		pr, head, got, ok := ParseObjectJob(obj)
		if pr != 57 || head != sha40 || got != job || !ok {
			t.Errorf("round trip of %q = %d, %q, %q, %v", obj, pr, head, got, ok)
		}
	}
	if ObjectJobOf(3, "abc", "x") != "job:3@abc:x" {
		t.Errorf("ObjectJobOf = %q", ObjectJobOf(3, "abc", "x"))
	}
	for _, bad := range []string{"job:0@abc:x", "job:5@abc", "job:5@:x", "job:5@abc:", "pr:5@abc:x", "job:x@abc:y"} {
		if _, _, _, ok := ParseObjectJob(bad); ok {
			t.Errorf("ParseObjectJob(%q) ok", bad)
		}
	}
}

// Red when ParseChoice stops reading only ids of the point, or loses the reason.
func TestParseChoice(t *testing.T) {
	p, ok := Lookup(PointCIRerun)
	if !ok {
		t.Fatal("no ci-rerun point")
	}
	cases := []struct {
		body, answer, reason string
		ok                   bool
	}{
		{"Flaky, runner timeout", "flaky", "runner timeout", true},
		{"RED.", "red", "", true},
		{"human please look", "human", "please look", true},
		{"nee", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		a, r, ok := ParseChoice(p, c.body)
		if a != c.answer || r != c.reason || ok != c.ok {
			t.Errorf("ParseChoice(%q) = %q, %q, %v", c.body, a, r, ok)
		}
	}
}

// Red when the question row changes its answers, deciders, default or heading key.
func TestPointsQuestionRow(t *testing.T) {
	p, ok := Lookup("question")
	if !ok {
		t.Fatal("Lookup(question) not found")
	}
	if p.Name != PointQuestion || p.Question != "decision_question_question" || p.Object != ObjectQuestion {
		t.Errorf("point = %+v", p)
	}
	if want := []Answer{{ID: AnswerRecommended, Executes: true}, {ID: AnswerHuman}}; !slices.Equal(p.Answers, want) {
		t.Errorf("Answers = %v, want %v", p.Answers, want)
	}
	if want := []DeciderKind{KindAgent, KindHuman}; !slices.Equal(p.Allowed, want) {
		t.Errorf("Allowed = %v, want %v", p.Allowed, want)
	}
	if p.Default != KindHuman || !p.Settable {
		t.Errorf("Default = %q, Settable = %v", p.Default, p.Settable)
	}
}

// Red when ObjectQuestionOf and ParseObjectQuestion stop being inverse or accept another shape.
func TestObjectQuestionRoundTrip(t *testing.T) {
	if id, ok := ParseObjectQuestion(ObjectQuestionOf(77)); id != 77 || !ok {
		t.Errorf("round trip = %d, %v", id, ok)
	}
	for _, bad := range []string{"question:", "question:x", "question:-1", "pr:1@a"} {
		if _, ok := ParseObjectQuestion(bad); ok {
			t.Errorf("ParseObjectQuestion(%q) is ok", bad)
		}
	}
}

// Red when the key of a question decision stops round-tripping.
func TestKeyQuestion(t *testing.T) {
	point, obj, ok := ParseKey(Key(PointQuestion, ObjectQuestionOf(77)))
	if point != "question" || obj != "question:77" || !ok {
		t.Errorf("ParseKey = %q, %q, %v", point, obj, ok)
	}
}

// Red when the resume row changes its answers, deciders, default, Settable or heading key.
func TestResumePointDefaultsToHuman(t *testing.T) {
	p, ok := Lookup(PointResume)
	if !ok {
		t.Fatal("Lookup(resume) not found")
	}
	if p.Question != "decision_question_resume" || p.Object != ObjectInvestigated {
		t.Errorf("point = %+v", p)
	}
	if want := []Answer{{ID: AnswerResume, Executes: true}, {ID: AnswerHuman}}; !slices.Equal(p.Answers, want) {
		t.Errorf("Answers = %v, want %v", p.Answers, want)
	}
	if want := []DeciderKind{KindAgent, KindHuman}; !slices.Equal(p.Allowed, want) {
		t.Errorf("Allowed = %v, want %v", p.Allowed, want)
	}
	if p.Default != KindHuman || !p.Settable {
		t.Errorf("Default = %q, Settable = %v", p.Default, p.Settable)
	}
}

// Red when ObjectInvestigatedOf changes its shape.
func TestObjectInvestigatedOf(t *testing.T) {
	if got := ObjectInvestigatedOf(77); got != "investigated:77" {
		t.Errorf("ObjectInvestigatedOf(77) = %q", got)
	}
}

// Red when the adopt row or its default changes: without a setting the point is human.
func TestAdoptPointDefaultsToHuman(t *testing.T) {
	for _, s := range []Settings{
		{},
		{Deciders: map[string]DeciderKind{PointResume: KindAgent}},
	} {
		got, err := Effective(PointAdopt, s, nil, nil)
		if got != KindHuman || err != nil {
			t.Errorf("Effective(adopt, %+v) = %q, %v", s, got, err)
		}
	}
}

// Red when ObjectCandidateOf changes shape, or the key stops separating decision issues.
func TestObjectCandidate(t *testing.T) {
	if got := ObjectCandidateOf("reflect", 7, "les-1"); got != "candidate:reflect:7:les-1" {
		t.Errorf("ObjectCandidateOf = %q", got)
	}
	if Key(PointAdopt, ObjectCandidateOf("reflect", 7, "k")) == Key(PointAdopt, ObjectCandidateOf("reflect", 9, "k")) {
		t.Error("the same key in two decision issues gives one decision.Key")
	}
	point, obj, ok := ParseKey(Key(PointAdopt, ObjectCandidateOf("reflect", 7, "k")))
	if !ok || point != "adopt" || obj != "candidate:reflect:7:k" {
		t.Errorf("ParseKey = %q, %q, %v", point, obj, ok)
	}
}

// Red when ParseObjectCandidate stops being the inverse, also for a key with a colon.
func TestParseObjectCandidateInverse(t *testing.T) {
	for _, key := range []string{"les-1", "a:b"} {
		job, issue, k, ok := ParseObjectCandidate(ObjectCandidateOf("reflect", 7, key))
		if !ok || job != "reflect" || issue != 7 || k != key {
			t.Errorf("ParseObjectCandidate(%q) = %q, %d, %q, %v", key, job, issue, k, ok)
		}
	}
}

// Red when ParseObjectCandidate accepts another shape.
func TestParseObjectCandidateRejects(t *testing.T) {
	for _, bad := range []string{"candidate:reflect:x", "candidate:reflect", "question:3", "candidate:reflect:7:", "candidate:reflect:0:k"} {
		if _, _, _, ok := ParseObjectCandidate(bad); ok {
			t.Errorf("ParseObjectCandidate(%q) ok", bad)
		}
	}
}

// Red when the design point loses its answers, its allowed deciders, its human default or Settable.
func TestPointsDesign(t *testing.T) {
	p, ok := Lookup("design")
	if !ok {
		t.Fatal("Lookup(design) is not ok")
	}
	want := Point{Name: PointDesign, Question: "decision_question_design", Object: ObjectIssue,
		Allowed: []DeciderKind{KindAgent, KindHuman}, Default: KindHuman, Settable: true,
		Answers: []Answer{{ID: AnswerHeadless, Executes: true}, {ID: AnswerHuman}}}
	checkPoint(t, p, want)
}

// Red when Base is dropped by JSON or ParseRecord, or an empty Base is written.
func TestDecisionBaseRoundTrip(t *testing.T) {
	d := Decision{Point: PointWorkflowMerge, Object: ObjectPR(57, "abc"), Answer: AnswerYes, Decider: KindHuman, Base: "0123abcd"}
	got, ok := ParseRecord(d.JSON())
	if !ok || got.Base != "0123abcd" {
		t.Errorf("ParseRecord Base = %q, %v; want 0123abcd", got.Base, ok)
	}
	d.Base = ""
	if strings.Contains(d.JSON(), `"base"`) {
		t.Errorf("empty Base is in the JSON: %s", d.JSON())
	}
}

func TestMergeQuestionHeadings(t *testing.T) {
	want := map[string]string{"nl": "Mag deze PR naar main?", "en": "May this PR go to main?"}
	for _, key := range []string{"decision_question_merge", "decision_question_merge_auto"} {
		for language, text := range want {
			if got := protocol.Heading(key, language); got != text {
				t.Errorf("Heading(%q, %q) = %q, want %q", key, language, got, text)
			}
		}
	}
}
