package backlogjudge

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func testInput() Input {
	var in Input
	for n := 1; n <= 6; n++ {
		in.Issues = append(in.Issues, IssueRef{Number: n, Title: "issue"})
	}
	in.Milestones = []MilestoneRef{{Number: 31, Title: "Serve"}}
	in.IDs = map[string]bool{"tenet A": true}
	return in
}

func validResult() Result {
	return Result{
		Groups:        []Group{{Title: "pair", Issues: []int{1, 2}, Reason: "same area"}},
		Fits:          []Fit{{Issue: 3, Milestone: 31, Reason: "fits", Basis: "tenet A"}},
		NewMilestones: []NewMilestone{{Title: "new", Issues: []int{4, 5}, Reason: "together"}},
		Obsolete:      []Obsolete{{Issue: 6, Reason: "done elsewhere"}},
	}
}

func envelope(t *testing.T, r Result) []byte {
	t.Helper()
	out, err := json.Marshal(map[string]any{"is_error": false, "structured_output": r})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDecodeValid(t *testing.T) {
	want := validResult()
	got, err := Decode(envelope(t, want), testInput())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestDecodeEmptyListsNeverNil(t *testing.T) {
	out := []byte(`{"is_error":false,"structured_output":{}}`)
	got, err := Decode(out, testInput())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	if string(b) != `{"groups":[],"fits":[],"new_milestones":[],"obsolete":[]}` {
		t.Fatalf("got %s", b)
	}
}

func manyGroups(n int) []Group {
	g := make([]Group, n)
	for i := range g {
		g[i] = Group{Title: "t", Issues: []int{1, 2}, Reason: "r"}
	}
	return g
}

func TestDecodeRejects(t *testing.T) {
	long := func(n int) string { return strings.Repeat("x", n) }
	cases := []struct {
		name   string
		mutate func(*Result)
		want   string
	}{
		{"unknown issue", func(r *Result) { r.Groups[0].Issues = []int{1, 99} }, "group 1: issue 99 is not in the backlog"},
		{"unknown milestone", func(r *Result) { r.Fits[0].Milestone = 99 }, "fit 1: milestone 99 is not open"},
		{"unknown fit issue", func(r *Result) { r.Fits[0].Issue = 99 }, "fit 1: issue 99 is not in the backlog"},
		{"unknown obsolete issue", func(r *Result) { r.Obsolete[0].Issue = 99 }, "obsolete 1: issue 99 is not in the backlog"},
		{"empty reason", func(r *Result) { r.Groups[0].Reason = "" }, "group 1: reason is empty"},
		{"newline in reason", func(r *Result) { r.Obsolete[0].Reason = "a\nb" }, "obsolete 1: reason has a newline"},
		{"long reason", func(r *Result) { r.Fits[0].Reason = long(301) }, "fit 1: reason is longer than 300"},
		{"long title", func(r *Result) { r.Groups[0].Title = long(121) }, "group 1: title is longer than 120"},
		{"empty title", func(r *Result) { r.NewMilestones[0].Title = " " }, "new milestone 1: title is empty"},
		{"group of one", func(r *Result) { r.Groups[0].Issues = []int{1} }, "group 1: needs at least two different issues"},
		{"unknown basis", func(r *Result) { r.Fits[0].Basis = "tenet Z" }, "fit 1: basis \"tenet Z\" is not a known ID"},
		{"26 groups", func(r *Result) { r.Groups = manyGroups(26) }, "too many groups"},
		{"duplicate number", func(r *Result) { r.Groups[0].Issues = []int{1, 1} }, "group 1: needs at least two different issues"},
		{"new milestone of one", func(r *Result) { r.NewMilestones[0].Issues = []int{4} }, "new milestone 1: needs at least two different issues"},
		{"101 fits", func(r *Result) { r.Fits = make([]Fit, 101) }, "too many fits"},
		{"11 new milestones", func(r *Result) { r.NewMilestones = make([]NewMilestone, 11) }, "too many new milestones"},
		{"101 obsolete", func(r *Result) { r.Obsolete = make([]Obsolete, 101) }, "too many obsolete issues"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := validResult()
			c.mutate(&r)
			_, err := Decode(envelope(t, r), testInput())
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			if !strings.HasPrefix(err.Error(), "backlog judgment: ") {
				t.Fatalf("err = %v, want prefix", err)
			}
		})
	}
}

func TestDecodeRejectsEnvelope(t *testing.T) {
	cases := map[string]string{
		"is_error":       `{"is_error":true,"structured_output":{}}`,
		"no structured":  `{"is_error":false}`,
		"not json":       `nope`,
		"unknown field":  `{"is_error":false,"structured_output":{"groups":[],"extra":1}}`,
		"unknown nested": `{"is_error":false,"structured_output":{"obsolete":[{"issue":6,"reason":"r","x":1}]}}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode([]byte(raw), testInput()); err == nil {
				t.Fatal("want error")
			}
		})
	}
}

func TestFilterDropsGone(t *testing.T) {
	r := validResult()
	r.Groups[0].Issues = []int{1, 2}
	r.Fits = append(r.Fits, Fit{Issue: 2, Milestone: 31, Reason: "r"}, Fit{Issue: 1, Milestone: 40, Reason: "r"})
	r.Obsolete = append(r.Obsolete, Obsolete{Issue: 2, Reason: "r"})
	open := map[int]bool{1: true, 3: true, 4: true, 5: true, 6: true}
	got := Filter(r, open, map[int]bool{31: true})
	if len(got.Groups) != 0 {
		t.Fatalf("groups = %+v", got.Groups)
	}
	if len(got.Fits) != 1 || got.Fits[0].Issue != 3 {
		t.Fatalf("fits = %+v", got.Fits)
	}
	if len(got.NewMilestones) != 1 || len(got.Obsolete) != 1 || got.Obsolete[0].Issue != 6 {
		t.Fatalf("got %+v", got)
	}
}

func TestFilterKeepsRemainingIssuesAndNonNil(t *testing.T) {
	r := Result{Groups: []Group{{Title: "t", Issues: []int{1, 2, 3}, Reason: "r"}}}
	got := Filter(r, map[int]bool{1: true, 3: true}, nil)
	if !reflect.DeepEqual(got.Groups[0].Issues, []int{1, 3}) {
		t.Fatalf("issues = %v", got.Groups[0].Issues)
	}
	if got.Fits == nil || got.NewMilestones == nil || got.Obsolete == nil {
		t.Fatalf("nil list in %+v", got)
	}
}
