package decision

import (
	"slices"
	"strings"
	"testing"
)

const sha40 = "0123456789abcdef0123456789abcdef01234567"

// Red when Points() changes a name, question key, default or Settable, or lists classifier.
func TestPointsTable(t *testing.T) {
	pts := Points()
	if len(pts) != 3 {
		t.Fatalf("len(Points()) = %d, want 3", len(pts))
	}
	want := []struct {
		name, question string
		def            DeciderKind
		settable       bool
	}{
		{PointWorkflowPush, "decision_question_workflow_push", "", true},
		{PointWorkflowMerge, "decision_question_workflow_merge", KindRule, true},
		{PointDecisionsChange, "decision_question_decisions_change", KindHuman, false},
	}
	for i, w := range want {
		p := pts[i]
		if p.Name != w.name || p.Question != w.question || p.Default != w.def || p.Settable != w.settable {
			t.Errorf("point %d = %+v, want %+v", i, p, w)
		}
		if slices.Contains(p.Allowed, KindClassifier) {
			t.Errorf("%s allows classifier", p.Name)
		}
		if got, ok := Lookup(w.name); !ok || got.Name != w.name {
			t.Errorf("Lookup(%q) = %v, %v", w.name, got, ok)
		}
	}
	if _, ok := Lookup("nope"); ok {
		t.Error("Lookup of an unknown point is ok")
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
