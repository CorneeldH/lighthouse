package secretscan

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

const (
	zeros = "0000000000000000000000000000000000000000"
	shaA  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	shaB  = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	shaC  = "cccccccccccccccccccccccccccccccccccccccc"
)

func TestParseRefLines(t *testing.T) {
	in := "refs/heads/a " + shaA + " refs/heads/a " + zeros + "\n\n  \nrefs/heads/b " + shaB + " refs/heads/b\n"
	got, err := ParseRefLines(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	want := []RefLine{
		{"refs/heads/a", shaA, "refs/heads/a", zeros},
		{"refs/heads/b", shaB, "refs/heads/b", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func known(shas ...string) func(string) bool {
	return func(s string) bool {
		for _, k := range shas {
			if k == s {
				return true
			}
		}
		return false
	}
}

func TestClassify(t *testing.T) {
	cp := "refs/entire/checkpoints/v1/ab"
	tests := []struct {
		name       string
		lines      []RefLine
		checkpoint bool
		has        func(string) bool
		want       Route
		blocked    bool
	}{
		{"deletion skipped", []RefLine{{"(delete)", zeros, "refs/heads/x", shaA}}, false, known(shaA), Route{}, false},
		{"deletion beside normal ref", []RefLine{
			{"(delete)", zeros, "refs/heads/gone", shaA},
			{"refs/heads/x", shaB, "refs/heads/x", shaC}}, false, known(shaA, shaC),
			Route{Tips: []string{shaB}, Excludes: []string{"^" + shaC}, Labels: []string{"refs/heads/x -> refs/heads/x"}}, false},
		{"checkpoint ref", []RefLine{{cp, shaA, cp, zeros}}, true, known(),
			Route{Checkpoints: map[string]string{cp: shaA}}, false},
		{"checkpoint ref on wrong remote", []RefLine{{cp, shaA, cp, zeros}}, false, known(), Route{}, true},
		{"entire branch ok on checkpoint remote", []RefLine{{"refs/heads/entire/x", shaA, "refs/heads/entire/x", zeros}}, true, known(),
			Route{Tips: []string{shaA}, Labels: []string{"refs/heads/entire/x -> refs/heads/entire/x"}}, false},
		{"entire branch blocked", []RefLine{{"refs/heads/entire/x", shaA, "refs/heads/entire/x", zeros}}, false, known(), Route{}, true},
		{"entire only on remote side", []RefLine{{"refs/heads/main", shaA, "refs/heads/entire/x", zeros}}, false, known(), Route{}, true},
		{"duplicate local sha once", []RefLine{
			{"refs/heads/a", shaA, "refs/heads/a", zeros},
			{"refs/heads/b", shaA, "refs/heads/b", zeros}}, false, known(),
			Route{Tips: []string{shaA}, Labels: []string{"refs/heads/a -> refs/heads/a", "refs/heads/b -> refs/heads/b"}}, false},
		{"unknown remote sha no exclude", []RefLine{{"refs/heads/a", shaA, "refs/heads/a", shaB}}, false, known(),
			Route{Tips: []string{shaA}, Labels: []string{"refs/heads/a -> refs/heads/a"}}, false},
		{"zero remote sha no exclude", []RefLine{{"refs/heads/a", shaA, "refs/heads/a", zeros}}, false, known(zeros),
			Route{Tips: []string{shaA}, Labels: []string{"refs/heads/a -> refs/heads/a"}}, false},
		{"missing remote ref labelled ?", []RefLine{{"refs/heads/a", shaA, "", ""}}, false, known(),
			Route{Tips: []string{shaA}, Labels: []string{"refs/heads/a -> ?"}}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Classify(tc.lines, tc.checkpoint, "origin", "https://example.test/r.git", tc.has)
			if tc.blocked {
				var b *Blocked
				if !errors.As(err, &b) {
					t.Fatalf("want *Blocked, got %v", err)
				}
				if !strings.HasPrefix(b.Msg, "pre-push: BLOCKED — ") || !strings.Contains(b.Msg, "is not the checkpoint remote.") ||
					!strings.Contains(b.Msg, "\n          Checkpoints hold agent transcripts; they go only to the private checkpoint remote.") {
					t.Fatalf("message: %q", b.Msg)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Checkpoints) == 0 {
				got.Checkpoints = nil
			}
			if len(tc.want.Checkpoints) == 0 {
				tc.want.Checkpoints = nil
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestClassifyBlockedMessage(t *testing.T) {
	_, err := Classify([]RefLine{{"refs/entire/x", shaA, "refs/entire/x", zeros}}, false, "origin", "u", known())
	want := "pre-push: BLOCKED — refs/entire/x -> refs/entire/x is an entire ref, and 'origin' (u) is not the checkpoint remote.\n" +
		"          Checkpoints hold agent transcripts; they go only to the private checkpoint remote."
	if err == nil || err.Error() != want {
		t.Fatalf("got %v", err)
	}
}
