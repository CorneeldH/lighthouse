package questionstat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

type fakeClassifier struct {
	kinds map[string]Kind
	err   map[string]bool
}

func (f fakeClassifier) Classify(_ context.Context, it Item) (Kind, error) {
	if f.err[it.ID] {
		return "", errors.New("boom")
	}
	return f.kinds[it.ID], nil
}

func str(s string) *string { return &s }

// mk builds an item with options a, b; recommended a; the answer given.
func mk(id string, answer *string) Item {
	return Item{ID: id, Question: "SECRET question", Options: []string{"a", "b"}, Recommended: []string{"a"}, Answer: answer}
}

// batch makes agree items that pick the recommendation and total-agree that pick the other option.
func batch(agree, total int) ([]Item, fakeClassifier) {
	fc := fakeClassifier{kinds: map[string]Kind{}, err: map[string]bool{}}
	var items []Item
	for i := range total {
		ans := "a"
		if i >= agree {
			ans = "b"
		}
		it := mk(fmt.Sprintf("i%d", i), str(ans))
		fc.kinds[it.ID] = KindTechnical
		items = append(items, it)
	}
	return items, fc
}

func TestVerdictThresholds(t *testing.T) {
	cases := []struct {
		agree, total int
		want         Verdict
	}{
		{19, 19, VerdictTooFewData},
		{18, 20, VerdictSupported},
		{17, 20, VerdictNotSupported},
		{18, 19, VerdictTooFewData},
		{20, 20, VerdictSupported},
	}
	for _, c := range cases {
		items, fc := batch(c.agree, c.total)
		r := Aggregate(items, fc, nil)
		if got := r.Kinds[KindTechnical].Verdict; got != c.want {
			t.Errorf("%d/%d: verdict %q, want %q", c.agree, c.total, got, c.want)
		}
	}
}

func TestUnknownKindNotCounted(t *testing.T) {
	items, fc := batch(20, 20)
	extra := mk("err", str("a"))
	weird := mk("weird", str("a"))
	fc.err["err"] = true
	fc.kinds["weird"] = Kind("nonsense")
	items = append(items, extra, weird)
	r := Aggregate(items, fc, nil)
	if got := r.Kinds[KindTechnical].Total(); got != 20 {
		t.Errorf("technical total %d, want 20", got)
	}
	u := r.Kinds[KindUnknown]
	if u.Counts[OutcomeRecommended] != 2 {
		t.Errorf("unknown recommended %d, want 2", u.Counts[OutcomeRecommended])
	}
	if u.Verdict != "" {
		t.Errorf("unknown has verdict %q", u.Verdict)
	}
}

func ownTextItems(n int) ([]Item, fakeClassifier) {
	items, fc := batch(18, 18)
	for i := range n {
		it := mk(fmt.Sprintf("own%d", i), str("something else entirely"))
		fc.kinds[it.ID] = KindTechnical
		items = append(items, it)
	}
	return items, fc
}

func TestOwnTextNotAgreementWithoutSample(t *testing.T) {
	items, fc := ownTextItems(2) // 18 of 20
	r := Aggregate(items, fc, nil)
	k := r.Kinds[KindTechnical]
	if k.Counts[OutcomeOwnText] != 2 || k.Agreed != 18 || k.Verdict != VerdictNotSupported && k.Verdict != VerdictSupported {
		t.Fatalf("unexpected %+v", k)
	}
	if k.Verdict != VerdictSupported { // 18/20 exactly
		t.Fatalf("want supported at 18/20, got %q", k.Verdict)
	}
	items, fc = ownTextItems(3) // 18 of 21 = 85.7%
	if got := Aggregate(items, fc, map[string]bool{"own0": false}).Kinds[KindTechnical].Verdict; got != VerdictNotSupported {
		t.Errorf("disagree sample: %q, want not_supported", got)
	}
}

func TestOwnTextAgreementWithSample(t *testing.T) {
	items, fc := ownTextItems(3) // 18 of 21 without sample
	sample := map[string]bool{"own0": true, "own1": true}
	r := Aggregate(items, fc, sample)
	k := r.Kinds[KindTechnical]
	if k.Agreed != 20 || k.Verdict != VerdictSupported { // 20/21 = 95%
		t.Fatalf("got %+v", k)
	}
	if len(r.OwnText) != 3 {
		t.Fatalf("own text rows %d, want 3", len(r.OwnText))
	}
	for i, row := range r.OwnText {
		if row.Row != i+1 {
			t.Errorf("row %d numbered %d", i, row.Row)
		}
	}
	if !r.OwnText[0].Sampled || !r.OwnText[0].Agree || r.OwnText[2].Sampled {
		t.Errorf("sample flags wrong: %+v", r.OwnText)
	}
}

func TestOutcomesNoRecommendationNoAnswer(t *testing.T) {
	fc := fakeClassifier{kinds: map[string]Kind{"n": KindModel, "m": KindModel, "o": KindModel}}
	noRec := mk("n", str("a"))
	noRec.Recommended = nil
	noAns := mk("m", nil)
	other := mk("o", str("B"))
	r := Aggregate([]Item{noRec, noAns, other}, fc, nil)
	k := r.Kinds[KindModel]
	if k.Counts[OutcomeNoRecommendation] != 1 || k.Counts[OutcomeNoAnswer] != 1 || k.Counts[OutcomeOtherOption] != 1 {
		t.Fatalf("counts %+v", k.Counts)
	}
	if k.Total() != 1 || k.Verdict != VerdictTooFewData {
		t.Errorf("total %d verdict %q", k.Total(), k.Verdict)
	}
}

func TestReportHoldsNoQuestionText(t *testing.T) {
	items, fc := ownTextItems(1)
	r := Aggregate(items, fc, nil)
	if s := fmt.Sprintf("%+v", r); strings.Contains(s, "SECRET") || strings.Contains(s, "something else") {
		t.Errorf("report leaks text: %s", s)
	}
}

func TestPromptOf(t *testing.T) {
	p := PromptOf(Item{Question: "Which db?", Options: []string{"pg", "sqlite"}})
	for _, want := range []string{"Which db?", "pg", "sqlite", "technical|interaction|model"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if PromptVersion != "v1" || !strings.Contains(Prompt, PromptVersion) {
		t.Error("prompt version")
	}
}
